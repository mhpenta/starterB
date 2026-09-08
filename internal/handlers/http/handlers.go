package httphandlers

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
)

type ReadinessChecker interface {
	PingContext(context.Context) error
}

// HTTPHandlers handles HTTP-specific request/response logic
type HTTPHandlers struct {
	Logger           *slog.Logger
	ReadinessChecker ReadinessChecker
}

// New creates a new HTTPHandlers instance
func New(
	logger *slog.Logger,
	readinessChecker ReadinessChecker,
) *HTTPHandlers {
	if logger == nil {
		logger = slog.Default()
	}
	return &HTTPHandlers{
		Logger:           logger,
		ReadinessChecker: readinessChecker,
	}
}

// respond sends a JSON response with the given status code and data
func (h *HTTPHandlers) respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if data != nil {
		if err := json.NewEncoder(w).Encode(data); err != nil {
			h.Logger.Error("Failed to encode response", "error", err)
		}
	}
}
