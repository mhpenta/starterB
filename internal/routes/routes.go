package routes

import (
	"github.com/go-chi/chi/v5"
	"github.com/mhpenta/starterB/internal/web"
)

// Register sets up the application's user-facing routes.
func Register(r chi.Router, h *web.Handler) {
	r.Get("/", h.Home())
}
