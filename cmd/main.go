package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/mhpenta/starterB/internal/app"
	"github.com/mhpenta/starterB/internal/auth"
	"github.com/mhpenta/starterB/internal/config"
	"github.com/mhpenta/starterB/internal/logging"
	"github.com/mhpenta/starterB/internal/mcpserver"
	"github.com/mhpenta/starterB/internal/observability"
	"github.com/mhpenta/starterB/internal/server"
	"github.com/mhpenta/starterB/internal/shutdown"
	"github.com/mhpenta/starterB/internal/web"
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

	var logFile string
	if !opts.Healthcheck {
		logFile = "starterb.log"
	}
	logger := logging.New(logging.Options{
		Format:  cfg.Log.Format,
		Level:   cfg.Log.Level,
		Verbose: opts.Verbose,
		Color:   true,
		File:    logFile,
	})
	slog.SetDefault(logger)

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

	budget := shutdown.New(time.Duration(cfg.Server.ShutdownTimeoutInSeconds) * time.Second)
	return budget.Run(ctx, func() error { return serve(ctx, logger, cfg, opts, budget) })
}

func serve(ctx context.Context, logger *slog.Logger, cfg *config.Config, opts Options, budget *shutdown.Budget) error {
	// Resolve MCP auth first so a refused configuration fails before the
	// database is opened or migrated.
	transportCfg := mcpserver.TransportConfig{
		Transport: opts.MCPTransport,
		Host:      opts.MCPHost,
		Port:      opts.MCPPort,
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
	var a *app.App
	defer func() {
		shutdownCtx, cancel := budget.CleanupContext()
		defer cancel()
		var closing sync.WaitGroup
		if a != nil {
			closing.Go(func() {
				if err := a.Close(); err != nil {
					logger.Error("Error closing application", "error", err)
				}
			})
		}
		if err := shutdownTracing(shutdownCtx); err != nil {
			logger.Error("Could not flush traces", "error", err)
		}
		closing.Wait()
	}()

	a, err = app.New(ctx, logger, cfg)
	if err != nil {
		return fmt.Errorf("app initialization error: %w", err)
	}

	if opts.MCP {
		mcpServer := mcpserver.New(cfg.MCP, a.Logger)
		return mcpserver.Run(ctx, cfg.MCP, a.Logger, mcpServer, authProvider, transportCfg, budget)
	}

	httpServer, err := server.New(cfg.Server, server.Dependencies{
		Logger:         a.Logger,
		Handlers:       web.New(cfg.App, a.Logger, a.DB),
		TraceProjectID: cfg.Log.GCPProjectID,
	})
	if err != nil {
		return fmt.Errorf("initialize HTTP server: %w", err)
	}
	return httpServer.Run(ctx, budget)
}
