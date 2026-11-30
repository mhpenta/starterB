package web

import (
	"context"
	"net/http"
	"time"
)

const readinessTimeout = 2 * time.Second

// Health reports whether the process is running.
func (h *Handler) Health() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		h.respond(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

// Readiness reports whether required dependencies are available.
func (h *Handler) Readiness() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.ReadinessChecker == nil {
			h.respond(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), readinessTimeout)
		defer cancel()

		if err := h.ReadinessChecker.PingContext(ctx); err != nil {
			h.Logger.Warn("Readiness check failed", "error", err)
			h.respond(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}

		h.respond(w, http.StatusOK, map[string]string{"status": "ready"})
	}
}
