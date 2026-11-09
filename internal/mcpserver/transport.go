package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mhpenta/starterB/internal/auth"
	"github.com/mhpenta/starterB/internal/config"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	TransportStdio = "stdio"
	TransportHTTP  = "http"

	DefaultHost = "127.0.0.1"
	DefaultPort = "8081"

	EndpointPath = "/mcp"
	HealthPath   = "/mcp/health"

	mcpMaxRequestBodySize = 1 << 20 // 1 MiB

	// DefaultShutdownTimeout bounds graceful shutdown when TransportConfig
	// leaves it unset. It sits below the 10 second grace period Docker and
	// Cloud Run allow between SIGTERM and SIGKILL.
	DefaultShutdownTimeout = 8 * time.Second
)

// TransportConfig selects and configures the MCP transport.
type TransportConfig struct {
	Transport string
	Host      string
	Port      string
	// ShutdownTimeout bounds graceful shutdown of the HTTP transport. Zero
	// means DefaultShutdownTimeout.
	ShutdownTimeout time.Duration
}

// Run starts the selected MCP transport and blocks until it stops.
func Run(
	ctx context.Context,
	identity config.MCP,
	logger *slog.Logger,
	server *mcp.Server,
	authProvider auth.Servicer,
	cfg TransportConfig,
) error {
	if server == nil {
		return errors.New("MCP server is required")
	}
	if logger == nil {
		logger = slog.Default()
	}

	transport, err := NormalizeTransport(cfg.Transport)
	if err != nil {
		return err
	}

	switch transport {
	case TransportStdio:
		logger.Info("Starting MCP server", "transport", TransportStdio)
		return RunStdio(ctx, server)
	case TransportHTTP:
		handler, err := NewHTTPHandler(identity, server, authProvider, logger)
		if err != nil {
			return err
		}
		return RunStandaloneHTTP(ctx, logger, cfg.Host, cfg.Port, handler, cfg.ShutdownTimeout)
	default:
		panic("unreachable MCP transport")
	}
}

// RunStdio serves MCP over stdin/stdout. Logs continue to use stderr so they
// cannot corrupt protocol messages.
func RunStdio(ctx context.Context, server *mcp.Server) error {
	if server == nil {
		return errors.New("MCP server is required")
	}
	err := server.Run(ctx, &mcp.StdioTransport{})
	if err == nil || errors.Is(err, io.EOF) || errors.Is(err, mcp.ErrConnectionClosed) {
		return nil
	}
	if ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		return nil
	}
	return fmt.Errorf("run MCP stdio transport: %w", err)
}

// NewHTTPHandler returns a mountable handler with an authenticated, stateless
// Streamable HTTP endpoint and a public health endpoint.
// identity must match the configuration used to construct server.
func NewHTTPHandler(identity config.MCP, server *mcp.Server, authProvider auth.Servicer, logger *slog.Logger) (http.Handler, error) {
	if server == nil {
		return nil, errors.New("MCP server is required")
	}
	if authProvider == nil {
		return nil, errors.New("auth provider is required for MCP HTTP")
	}
	if logger == nil {
		logger = slog.Default()
	}

	streamable := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return server },
		&mcp.StreamableHTTPOptions{
			Stateless:                    true,
			Logger:                       logger,
			MaxRequestBodyBytes:          mcpMaxRequestBodySize,
			PropagateRequestCancellation: true,
		},
	)

	originProtection := http.NewCrossOriginProtection()
	mcpHandler := originProtection.Handler(streamable)
	mcpHandler = auth.RequireAuth(authProvider)(mcpHandler)

	mux := http.NewServeMux()
	mux.Handle(EndpointPath, mcpHandler)
	mux.HandleFunc("GET "+HealthPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]string{
			"status":  "healthy",
			"server":  identity.Name,
			"version": identity.Version,
		}); err != nil {
			logger.Error("Could not write MCP health response", "error", err)
		}
	})
	return mux, nil
}

// RunStandaloneHTTP serves a mountable MCP handler on a dedicated address.
// After ctx is cancelled it waits up to shutdownTimeout for in-flight requests;
// zero means DefaultShutdownTimeout.
func RunStandaloneHTTP(ctx context.Context, logger *slog.Logger, host, port string, handler http.Handler, shutdownTimeout time.Duration) error {
	address, err := httpAddress(host, port)
	if err != nil {
		return err
	}
	if handler == nil {
		return errors.New("MCP HTTP handler is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	if shutdownTimeout <= 0 {
		shutdownTimeout = DefaultShutdownTimeout
	}

	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      0, // Streaming responses must not have a fixed write deadline.
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("Starting MCP server", "transport", "streamable-http", "addr", address, "endpoint", EndpointPath)
		err := server.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("could not start MCP HTTP server: %w", err)
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info("Shutdown signal received, stopping MCP server")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		if closeErr := server.Close(); closeErr != nil && !errors.Is(closeErr, http.ErrServerClosed) {
			return errors.Join(
				fmt.Errorf("shut down MCP HTTP server: %w", err),
				fmt.Errorf("close MCP HTTP server: %w", closeErr),
			)
		}
		return fmt.Errorf("shut down MCP HTTP server: %w", err)
	}
	return <-errCh
}

// NormalizeTransport maps a transport flag value to TransportStdio or
// TransportHTTP. An empty value selects stdio.
func NormalizeTransport(transport string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(transport)) {
	case "", TransportStdio:
		return TransportStdio, nil
	case TransportHTTP, "streamable-http":
		return TransportHTTP, nil
	default:
		return "", fmt.Errorf("unsupported MCP transport %q (use stdio or http)", transport)
	}
}

func httpAddress(host, port string) (string, error) {
	host = strings.TrimSpace(host)
	port = strings.TrimSpace(port)
	if host == "" {
		return "", errors.New("MCP HTTP host is required")
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return "", fmt.Errorf("invalid MCP HTTP port %q", port)
	}
	return net.JoinHostPort(host, port), nil
}
