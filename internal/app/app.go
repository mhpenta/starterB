package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/mhpenta/starterB/internal/config"
	"github.com/mhpenta/starterB/internal/database"
)

// App is a dependency container for the application.
// It holds the shared resources used by the application.
type App struct {
	AppCtx context.Context
	Logger *slog.Logger
	Config *config.Config
	DB     *sql.DB
}

// New creates a new App instance with the provided dependencies.
func New(appCtx context.Context, logger *slog.Logger, cfg *config.Config) (*App, error) {
	db, err := database.Open(appCtx, cfg.Database.TursoConnectionString)
	if err != nil {
		return nil, fmt.Errorf("error getting db connection: %w", err)
	}
	if err := database.ApplyMigrations(appCtx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("apply database migrations: %w", err)
	}

	return &App{
		AppCtx: appCtx,
		Logger: logger,
		Config: cfg,
		DB:     db,
	}, nil
}

func (a *App) Close() error {
	if a == nil {
		return nil
	}

	var allErrors []error

	if a.DB != nil {
		if err := a.DB.Close(); err != nil {
			allErrors = append(allErrors, fmt.Errorf("closing database: %w", err))
		}
		a.DB = nil
	}

	if len(allErrors) > 0 {
		if a.Logger == nil {
			a.Logger = slog.Default()
		}
		a.Logger.Warn("error closing application", "errors", len(allErrors))
		for i, err := range allErrors {
			a.Logger.Warn("Error", "id", i, "err", err.Error())
		}

		return errors.Join(allErrors...)
	}

	return nil
}
