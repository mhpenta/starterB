package main

import (
	"context"
	"errors"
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

	"github.com/jessevdk/go-flags"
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

	// Configuration has not been read yet, so start with an auto-detected
	// logger and rebuild it once the configured format and level are known.
	logger := newLogger(config.Log{}, opts.Verbose)
	slog.SetDefault(logger)

	cfg, err := config.Load(opts.ConfigPath)
	if err != nil {
		logger.Error("Error loading config", "error", err)
		os.Exit(1)
	}

	logger = newLogger(cfg.Log, opts.Verbose)
	slog.SetDefault(logger)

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

// newLogger builds the application logger from the Log configuration.
// Verbose mode forces debug-level output. Config validation guarantees the
// format and level parse, so parse failures fall back to auto/info.
func newLogger(cfg config.Log, verbose bool) *slog.Logger {
	format, err := logging.ParseFormat(cfg.Format)
	if err != nil {
		format = logging.FormatAuto
	}
	level, err := logging.ParseLevel(cfg.Level)
	if err != nil {
		level = slog.LevelInfo
	}
	if verbose {
		level = slog.LevelDebug
	}
	return logging.New(logging.Options{
		Format: format,
		Level:  level,
	})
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

	if opts.MCP {
		mcpServer := mcpserver.NewServer(a.Logger)
		authProvider := auth.NewMockProvider()
		return mcpserver.Run(ctx, a.Logger, mcpServer, authProvider, mcpserver.TransportConfig{
			Transport: opts.MCPTransport,
			Host:      opts.MCPHost,
			Port:      opts.MCPPort,
		})
	}

	httpServer, err := server.New(cfg.Server, server.Dependencies{
		Logger:         a.Logger,
		Handlers:       httphandlers.New(a.Logger, a.DBConn),
		TraceProjectID: cfg.Log.GCPProjectID,
	})
	if err != nil {
		return fmt.Errorf("initialize HTTP server: %w", err)
	}
	return httpServer.Run(ctx)
}
