package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mhpenta/starterB/internal/app"
	"github.com/mhpenta/starterB/internal/auth"
	"github.com/mhpenta/starterB/internal/config"
	httphandlers "github.com/mhpenta/starterB/internal/handlers/http"
	"github.com/mhpenta/starterB/internal/logging"
	"github.com/mhpenta/starterB/internal/mcpserver"
	"github.com/mhpenta/starterB/internal/observability"
	"github.com/mhpenta/starterB/internal/server"
)

func main() {
	opts := parseOptions()
	mode := config.ModeWeb
	if opts.MCP {
		mode = config.ModeMCP
	}
	cfg, err := config.Load(opts.ConfigPath, mode)
	if err != nil {
		slog.Error("Error loading config", "error", err)
		os.Exit(1)
	}

	logger := logging.NewGlobalLogger(logging.Options{
		Format:         cfg.Log.Format,
		Level:          cfg.Log.Level,
		Verbose:        opts.Verbose,
		ColoredLogging: true,
		LogToFile:      !opts.Healthcheck,
		LogFileName:    "starterb.log",
	})

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if err := run(ctx, logger, cfg, opts); err != nil {
		logger.Error("Error running application", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger, cfg *config.Config, opts Options) error {
	if opts.Healthcheck {
		return checkHealth(ctx, cfg, opts)
	}

	// Resolve MCP auth first so a refused configuration fails before the
	// database is opened or migrated.
	transportCfg := mcpserver.TransportConfig{
		Transport:       opts.MCPTransport,
		Host:            opts.MCPHost,
		Port:            opts.MCPPort,
		ShutdownTimeout: time.Duration(cfg.Server.ShutdownTimeoutInSeconds) * time.Second,
	}
	var authProvider auth.Servicer
	if opts.MCP {
		var err error
		if authProvider, err = newMCPAuthProvider(logger, cfg.App.Environment, transportCfg, opts.MCPAllowNonLocalMockAuth); err != nil {
			return err
		}
	}

	shutdownTracing, tracingEnabled, err := observability.InitTracing(
		ctx,
		cfg.App.Name,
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

	if opts.MCP {
		mcpServer := mcpserver.NewServer(cfg.MCP, a.Logger)
		return mcpserver.Run(ctx, cfg.MCP, a.Logger, mcpServer, authProvider, transportCfg)
	}

	httpServer, err := server.New(cfg.Server, server.Dependencies{
		Logger:         a.Logger,
		Handlers:       httphandlers.New(cfg.App, a.Logger, a.DBConn),
		TraceProjectID: cfg.Log.GCPProjectID,
	})
	if err != nil {
		return fmt.Errorf("initialize HTTP server: %w", err)
	}
	return httpServer.Run(ctx)
}
