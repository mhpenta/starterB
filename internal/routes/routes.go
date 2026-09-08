package routes

import (
	"github.com/go-chi/chi/v5"
	httphandlers "github.com/mhpenta/starterB/internal/handlers/http"
)

// RegisterRoutes sets up the application's user-facing routes.
func RegisterRoutes(r chi.Router, handlers *httphandlers.HTTPHandlers) {
	r.Get("/", handlers.HomeHandler())
}
