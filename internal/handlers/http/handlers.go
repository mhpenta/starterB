package httphandlers

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/mhpenta/starterB/internal/service"
)

type ReadinessChecker interface {
	PingContext(context.Context) error
}

// HTTPHandlers handles HTTP-specific request/response logic
type HTTPHandlers struct {
	Service          *service.Service
	Logger           *slog.Logger
	ReadinessChecker ReadinessChecker
}

// New creates a new HTTPHandlers instance
func New(
	svc *service.Service,
	logger *slog.Logger,
	readinessChecker ReadinessChecker,
) *HTTPHandlers {
	if logger == nil {
		logger = slog.Default()
	}
	return &HTTPHandlers{
		Service:          svc,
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

// respondError sends a JSON error response
func (h *HTTPHandlers) respondError(w http.ResponseWriter, status int, message string) {
	h.respond(w, status, map[string]string{"error": message})
}

// badRequest logs and returns a 400 Bad Request response
func (h *HTTPHandlers) badRequest(w http.ResponseWriter, err error) {
	var maxBytesError *http.MaxBytesError
	if errors.As(err, &maxBytesError) {
		h.respondError(w, http.StatusRequestEntityTooLarge, "Request body too large")
		return
	}
	h.Logger.Warn("Bad request", "error", err)
	h.respondError(w, http.StatusBadRequest, "Invalid request")
}

// notFound returns a 404 Not Found response
func (h *HTTPHandlers) notFound(w http.ResponseWriter) {
	h.respondError(w, http.StatusNotFound, "Resource not found")
}

// conflict returns a 409 Conflict response without exposing database details.
func (h *HTTPHandlers) conflict(w http.ResponseWriter) {
	h.respondError(w, http.StatusConflict, "Username or email already exists")
}

// serverError logs and returns a 500 Internal Server Error response
func (h *HTTPHandlers) serverError(w http.ResponseWriter, err error) {
	h.Logger.Error("Server error", "error", err)
	h.respondError(w, http.StatusInternalServerError, "Internal server error")
}
