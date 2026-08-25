package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mhpenta/starterB/internal/app"
	"github.com/mhpenta/starterB/internal/auth"
	"github.com/mhpenta/starterB/internal/config"
	httphandlers "github.com/mhpenta/starterB/internal/handlers/http"
	"github.com/mhpenta/starterB/internal/mcpserver"
	"github.com/mhpenta/starterB/internal/observability"
	"github.com/mhpenta/starterB/internal/routes"
	"github.com/mhpenta/starterB/internal/service"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jessevdk/go-flags"
	"github.com/rs/cors"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/crypto/acme/autocert"
)

const (
	readHeaderTimeout  = 10 * time.Second
	shutdownTimeout    = 30 * time.Second
	maxRequestBodySize = 1 << 20 // 1 MB
)

// Options defines command-line options for the application
type Options struct {
	ConfigPath   string `short:"c" long:"config" description:"Path to configuration file" default:"config.toml"`
	Verbose      bool   `short:"v" long:"verbose" description:"Show verbose debug information"`
	MCP          bool   `long:"mcp" description:"Run the MCP server instead of the web application"`
	MCPTransport string `long:"mcp-transport" description:"MCP transport: stdio or http" default:"stdio"`
	MCPHost      string `long:"mcp-host" description:"MCP HTTP listen host" default:"127.0.0.1"`
	MCPPort      string `long:"mcp-port" description:"MCP HTTP listen port" default:"8081"`
}

func main() {
	var opts Options
	if _, err := flags.Parse(&opts); err != nil {
		var flagsErr *flags.Error
		if errors.As(err, &flagsErr) && flagsErr.Type == flags.ErrHelp {
			os.Exit(0)
		}
		// go-flags already printed the parse error
		os.Exit(1)
	}

	logger := newLogger(opts.Verbose)
	slog.SetDefault(logger)

	cfg, err := config.Load(opts.ConfigPath)
	if err != nil {
		logger.Error("Error loading config", "error", err)
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(
		context.Background(),
		syscall.SIGINT,
		syscall.SIGTERM)
	defer cancel()

	if err := run(ctx, logger, cfg, opts); err != nil {
		logger.Error("Error running application", "error", err)
		os.Exit(1)
	}
}

// newLogger creates the application logger. Verbose mode enables debug-level output.
func newLogger(verbose bool) *slog.Logger {
	level := slog.LevelInfo
	if verbose {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
}

func run(ctx context.Context, logger *slog.Logger, cfg *config.Config, opts Options) error {
	shutdownTracing, tracingEnabled, err := observability.InitTracing(
		ctx,
		"starter-b",
		cfg.App.Environment,
	)
	if err != nil {
		return fmt.Errorf("initialize tracing: %w", err)
	}
	if tracingEnabled {
		logger.Info("OTLP tracing enabled")
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTracing(shutdownCtx); err != nil {
			logger.Error("Could not flush traces", "error", err)
		}
	}()

	a, err := app.New(ctx, logger, cfg)
	if err != nil {
		return fmt.Errorf("app initialization error: %w", err)
	}
	defer func(a *app.Application) {
		err := a.Close()
		if err != nil {
			logger.Error("Error closing application", "error", err)
		}
	}(a)

	svc := service.New(a.DB, a.Logger)
	authProvider := auth.NewMockProvider()
	if opts.MCP {
		mcpServer, err := mcpserver.NewServer(svc, a.Logger)
		if err != nil {
			return fmt.Errorf("initialize MCP server: %w", err)
		}
		return mcpserver.Run(ctx, a.Logger, mcpServer, authProvider, mcpserver.TransportConfig{
			Transport: opts.MCPTransport,
			Host:      opts.MCPHost,
			Port:      opts.MCPPort,
		})
	}

	httpHandlers := httphandlers.New(svc, a.Logger, a.DBConn)
	return runServer(ctx, cfg.Server, a, httpHandlers, authProvider)
}

// runServer starts the server using the given configuration and initializes routes
func runServer(
	ctx context.Context,
	serverCfg config.Server,
	a *app.Application,
	httpHandlers *httphandlers.HTTPHandlers,
	authProvider auth.Servicer) error {

	httpMetrics, metricsHandler := observability.NewHTTPMetrics()
	rateLimiter := httphandlers.NewClientRateLimiter(
		serverCfg.RateLimitRequestsPerSecond,
		serverCfg.RateLimitBurst,
	)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	// Note: chi's RealIP middleware is deprecated (trusts spoofable X-Forwarded-For
	// headers). If running behind a trusted proxy, derive the client IP from the
	// proxy's header explicitly instead.
	r.Use(requestLogger(a.Logger))
	r.Use(httpMetrics.Middleware)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(time.Duration(serverCfg.TaskTimeOutInSeconds) * time.Second)) // Use the longest timeout for all routes by default

	corsHandler := cors.New(cors.Options{
		AllowedOrigins: serverCfg.AllowedCorsURLs,
		AllowedMethods: []string{"GET", "POST", "DELETE", "PUT", "OPTIONS"},
		AllowedHeaders: []string{"Accept", "Authorization", "Content-Type"},
	})
	r.Get("/healthz", httpHandlers.HealthHandler())
	r.Get("/readyz", httpHandlers.ReadinessHandler())
	r.Handle("/metrics", metricsHandler)
	r.Group(func(r chi.Router) {
		r.Use(rateLimiter.Middleware)
		routes.RegisterRoutes(r, httpHandlers, authProvider)
	})

	wrappedHandler := http.MaxBytesHandler(
		otelhttp.NewHandler(corsHandler.Handler(r), "http.server"),
		maxRequestBodySize,
	)

	server := &http.Server{
		Addr:              ":" + serverCfg.Port,
		Handler:           wrappedHandler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       time.Duration(serverCfg.ReadTimeoutInSeconds) * time.Second,
		WriteTimeout:      time.Duration(serverCfg.WriteTimeoutInSeconds) * time.Second,
		IdleTimeout:       time.Duration(serverCfg.IdleTimeoutInSeconds) * time.Second,
	}

	servers := []managedServer{{name: "HTTP server", server: server}}
	if serverCfg.EnableHTTPS {
		certManager := autocert.Manager{
			Prompt:     autocert.AcceptTOS,
			Cache:      autocert.DirCache("certs"),
			HostPolicy: autocert.HostWhitelist(serverCfg.ServerDomain),
		}

		server.Addr = ":" + serverCfg.HTTPSPort
		server.TLSConfig = certManager.TLSConfig()
		server.TLSConfig.MinVersion = tls.VersionTLS12

		redirectServer := &http.Server{
			Addr:              ":" + serverCfg.Port,
			Handler:           certManager.HTTPHandler(nil),
			ReadHeaderTimeout: readHeaderTimeout,
			ReadTimeout:       time.Duration(serverCfg.ReadTimeoutInSeconds) * time.Second,
			WriteTimeout:      time.Duration(serverCfg.WriteTimeoutInSeconds) * time.Second,
			IdleTimeout:       time.Duration(serverCfg.IdleTimeoutInSeconds) * time.Second,
		}
		servers = []managedServer{
			{name: "HTTPS server", server: server, useTLS: true},
			{name: "HTTP redirect server", server: redirectServer},
		}
	}

	return runManagedServers(ctx, a.Logger, servers)
}

// requestLogger logs each request through the application's structured logger.
func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			next.ServeHTTP(ww, r)

			attributes := []any{
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"duration", time.Since(start),
				"remote", r.RemoteAddr,
				"request_id", middleware.GetReqID(r.Context()),
			}
			spanContext := trace.SpanContextFromContext(r.Context())
			if spanContext.IsValid() {
				attributes = append(attributes,
					"trace_id", spanContext.TraceID().String(),
					"span_id", spanContext.SpanID().String(),
				)
			}
			logger.Info("request", attributes...)
		})
	}
}

type managedServer struct {
	name   string
	server *http.Server
	useTLS bool
}

func (s managedServer) listen(logger *slog.Logger) error {
	logger.Info("Starting "+s.name, "addr", s.server.Addr)

	var err error
	if s.useTLS {
		err = s.server.ListenAndServeTLS("", "")
	} else {
		err = s.server.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("could not start %s: %w", s.name, err)
	}
	return nil
}

func runManagedServers(ctx context.Context, logger *slog.Logger, servers []managedServer) error {
	errChan := make(chan error, len(servers))
	for _, current := range servers {
		go func() {
			errChan <- current.listen(logger)
		}()
	}

	received := 0
	var allErrors []error
	select {
	case <-ctx.Done():
		logger.Info("Shutdown signal received, stopping servers")
	case err := <-errChan:
		received++
		if err != nil {
			allErrors = append(allErrors, err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	for _, current := range servers {
		if err := current.server.Shutdown(shutdownCtx); err != nil {
			allErrors = append(allErrors, fmt.Errorf("shut down %s: %w", current.name, err))
			if closeErr := current.server.Close(); closeErr != nil && !errors.Is(closeErr, http.ErrServerClosed) {
				allErrors = append(allErrors, fmt.Errorf("close %s: %w", current.name, closeErr))
			}
		}
	}

	for received < len(servers) {
		if err := <-errChan; err != nil {
			allErrors = append(allErrors, err)
		}
		received++
	}

	return errors.Join(allErrors...)
}
