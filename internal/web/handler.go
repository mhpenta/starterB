package web

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/mhpenta/starterB/internal/config"
)

type ReadinessChecker interface {
	PingContext(context.Context) error
}

// Handler handles HTTP-specific request/response logic.
type Handler struct {
	App              config.App
	Logger           *slog.Logger
	ReadinessChecker ReadinessChecker
}

// New creates a new Handler instance.
func New(
	app config.App,
	logger *slog.Logger,
	readinessChecker ReadinessChecker,
) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		App:              app,
		Logger:           logger,
		ReadinessChecker: readinessChecker,
	}
}

// respond sends a JSON response with the given status code and data
func (h *Handler) respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if data != nil {
		if err := json.NewEncoder(w).Encode(data); err != nil {
			h.Logger.Error("Failed to encode response", "error", err)
		}
	}
}
