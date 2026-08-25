package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/mhpenta/starterB/internal/config"
	"github.com/mhpenta/starterB/internal/database"
	"github.com/mhpenta/starterB/internal/database/repo"
)

// Application is a dependency container for the application.
// It holds the shared resources used by the application.
type Application struct {
	AppCtx context.Context
	Logger *slog.Logger
	Config *config.Config
	DB     repo.Querier
	DBConn *sql.DB
}

// New creates a new Application instance with the provided dependencies
func New(appCtx context.Context, logger *slog.Logger, cfg *config.Config) (*Application, error) {

	dbConn, err := database.GetConnection(cfg.Database)
	if err != nil {
		return nil, fmt.Errorf("error getting db connection: %w", err)
	}
	if err := database.ApplyMigrations(appCtx, dbConn); err != nil {
		_ = dbConn.Close()
		return nil, fmt.Errorf("apply database migrations: %w", err)
	}

	db := repo.New(dbConn)

	return &Application{
		AppCtx: appCtx,
		Logger: logger,
		Config: cfg,
		DB:     db,
		DBConn: dbConn,
	}, nil
}

func (a *Application) Close() error {
	if a == nil {
		return nil
	}

	var allErrors []error

	if a.DBConn != nil {
		if err := a.DBConn.Close(); err != nil {
			allErrors = append(allErrors, fmt.Errorf("closing database: %w", err))
		}
		a.DBConn = nil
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
