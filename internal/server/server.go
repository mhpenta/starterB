// Package server assembles the web application's HTTP handler chain and owns
// the lifecycle of the listening servers. Keeping this out of package main
// lets tests exercise the exact middleware stack that runs in production and
// keeps main.go down to configuration and mode selection.
package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/mhpenta/starterB/internal/config"
	httphandlers "github.com/mhpenta/starterB/internal/handlers/http"
	"github.com/mhpenta/starterB/internal/observability"
	"github.com/mhpenta/starterB/internal/routes"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/rs/cors"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"golang.org/x/crypto/acme/autocert"
)

const (
	readHeaderTimeout  = 10 * time.Second
	maxRequestBodySize = 1 << 20 // 1 MiB

	// DefaultShutdownTimeout bounds graceful shutdown when
	// Server.ShutdownTimeoutInSeconds is unset. It sits below the 10 second
	// grace period Docker and Cloud Run allow between SIGTERM and SIGKILL, so
	// the process still closes its database and flushes traces.
	DefaultShutdownTimeout = 8 * time.Second
)

// Dependencies are the collaborators the HTTP server needs. Handlers are required;
// Logger defaults to slog.Default().
type Dependencies struct {
	Logger   *slog.Logger
	Handlers *httphandlers.HTTPHandlers
	// TraceProjectID is the Google Cloud project used to link request logs
	// to Cloud Trace. Leave it empty outside Google Cloud.
	TraceProjectID string
}

func (d Dependencies) validate() error {
	if d.Handlers == nil {
		return errors.New("HTTP handlers are required")
	}
	return nil
}

// NewHandler builds the complete handler chain: request ID, logging, metrics,
// recovery, timeouts, CORS, tracing, body limits, health endpoints, and the
// rate-limited application routes. It is the unit tests and httptest should
// target.
func NewHandler(cfg config.Server, deps Dependencies) (http.Handler, error) {
	if err := deps.validate(); err != nil {
		return nil, err
	}
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	httpMetrics, metricsHandler := observability.NewHTTPMetrics()
	rateLimiter := httphandlers.NewClientRateLimiter(
		cfg.RateLimitRequestsPerSecond,
		cfg.RateLimitBurst,
	)

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	// Note: chi's RealIP middleware is deprecated (trusts spoofable X-Forwarded-For
	// headers). If running behind a trusted proxy, derive the client IP from the
	// proxy's header explicitly instead.
	r.Use(requestLogger(logger, deps.TraceProjectID))
	r.Use(httpMetrics.Middleware)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(time.Duration(cfg.TaskTimeOutInSeconds) * time.Second)) // Use the longest timeout for all routes by default

	r.Get("/healthz", deps.Handlers.HealthHandler())
	r.Get("/readyz", deps.Handlers.ReadinessHandler())
	r.Handle("/metrics", metricsHandler)
	r.Group(func(r chi.Router) {
		r.Use(rateLimiter.Middleware)
		routes.RegisterRoutes(r, deps.Handlers)
	})

	// rs/cors treats an empty origin list as "allow every origin", so CORS is
	// only installed when origins are configured. Without it the server sends
	// no CORS headers and browsers keep cross-origin callers out.
	var app http.Handler = r
	if origins := configuredOrigins(cfg.AllowedCorsURLs); len(origins) > 0 {
		app = cors.New(cors.Options{
			AllowedOrigins: origins,
			AllowedMethods: []string{"GET", "POST", "DELETE", "PUT", "OPTIONS"},
			AllowedHeaders: []string{"Accept", "Authorization", "Content-Type"},
		}).Handler(r)
	}

	return http.MaxBytesHandler(
		otelhttp.NewHandler(app, "http.server"),
		maxRequestBodySize,
	), nil
}

// configuredOrigins drops blank entries, which an empty environment override
// or a stray comma can produce.
func configuredOrigins(origins []string) []string {
	var configured []string
	for _, origin := range origins {
		if origin = strings.TrimSpace(origin); origin != "" {
			configured = append(configured, origin)
		}
	}
	return configured
}

// Server runs one or more http.Server instances until the context is
// cancelled or a listener fails.
type Server struct {
	logger  *slog.Logger
	servers []managedServer

	// ShutdownTimeout bounds graceful shutdown. Zero means DefaultShutdownTimeout.
	ShutdownTimeout time.Duration
}

// New builds the handler chain and the listening servers described by cfg.
// With EnableHTTPS it configures Let's Encrypt via autocert plus an HTTP
// server that answers ACME challenges and redirects to HTTPS.
func New(cfg config.Server, deps Dependencies) (*Server, error) {
	handler, err := NewHandler(cfg, deps)
	if err != nil {
		return nil, err
	}
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	newHTTPServer := func(addr string, h http.Handler) *http.Server {
		return &http.Server{
			Addr:              addr,
			Handler:           h,
			ReadHeaderTimeout: readHeaderTimeout,
			ReadTimeout:       time.Duration(cfg.ReadTimeoutInSeconds) * time.Second,
			WriteTimeout:      time.Duration(cfg.WriteTimeoutInSeconds) * time.Second,
			IdleTimeout:       time.Duration(cfg.IdleTimeoutInSeconds) * time.Second,
		}
	}

	shutdownTimeout := time.Duration(cfg.ShutdownTimeoutInSeconds) * time.Second

	if !cfg.EnableHTTPS {
		return &Server{
			logger:          logger,
			servers:         []managedServer{{name: "HTTP server", server: newHTTPServer(":"+cfg.Port, handler)}},
			ShutdownTimeout: shutdownTimeout,
		}, nil
	}

	certManager := autocert.Manager{
		Prompt:     autocert.AcceptTOS,
		Cache:      autocert.DirCache("certs"),
		HostPolicy: autocert.HostWhitelist(cfg.ServerDomain),
	}

	httpsServer := newHTTPServer(":"+cfg.HTTPSPort, handler)
	httpsServer.TLSConfig = certManager.TLSConfig()
	httpsServer.TLSConfig.MinVersion = tls.VersionTLS12

	redirectServer := newHTTPServer(":"+cfg.Port, certManager.HTTPHandler(nil))

	return &Server{
		logger: logger,
		servers: []managedServer{
			{name: "HTTPS server", server: httpsServer, useTLS: true},
			{name: "HTTP redirect server", server: redirectServer},
		},
		ShutdownTimeout: shutdownTimeout,
	}, nil
}

// Run starts every server and blocks until ctx is cancelled or a server
// fails to listen. It then shuts all servers down gracefully and returns any
// errors that occurred.
func (s *Server) Run(ctx context.Context) error {
	if s == nil || len(s.servers) == 0 {
		return errors.New("no servers configured")
	}

	shutdownTimeout := s.ShutdownTimeout
	if shutdownTimeout <= 0 {
		shutdownTimeout = DefaultShutdownTimeout
	}

	errChan := make(chan error, len(s.servers))
	for _, current := range s.servers {
		go func() {
			errChan <- current.listen(s.logger)
		}()
	}

	received := 0
	var allErrors []error
	select {
	case <-ctx.Done():
		s.logger.Info("Shutdown signal received, stopping servers")
	case err := <-errChan:
		received++
		if err != nil {
			allErrors = append(allErrors, err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	for _, current := range s.servers {
		if err := current.server.Shutdown(shutdownCtx); err != nil {
			allErrors = append(allErrors, fmt.Errorf("shut down %s: %w", current.name, err))
			if closeErr := current.server.Close(); closeErr != nil && !errors.Is(closeErr, http.ErrServerClosed) {
				allErrors = append(allErrors, fmt.Errorf("close %s: %w", current.name, closeErr))
			}
		}
	}

	for received < len(s.servers) {
		if err := <-errChan; err != nil {
			allErrors = append(allErrors, err)
		}
		received++
	}

	return errors.Join(allErrors...)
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
