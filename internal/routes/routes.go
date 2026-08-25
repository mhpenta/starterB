package routes

import (
	"github.com/go-chi/chi/v5"
	"github.com/mhpenta/starterB/internal/auth"
	httphandlers "github.com/mhpenta/starterB/internal/handlers/http"
)

// RegisterRoutes sets up all the user-facing routes for the application.
func RegisterRoutes(r chi.Router, handlers *httphandlers.HTTPHandlers, authProvider auth.Servicer) {
	// Register home route
	r.Get("/", handlers.HomeHandler())

	// Register API routes
	registerAPIRoutes(r, handlers, authProvider)
}

// registerAPIRoutes sets up all API routes
func registerAPIRoutes(r chi.Router, handlers *httphandlers.HTTPHandlers, authProvider auth.Servicer) {
	r.Route("/api", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireAuth(authProvider))
			r.Get("/users", handlers.GetUsersHandler())
			r.Post("/users", handlers.CreateUserHandler())
			r.Get("/users/{id}", handlers.GetUserHandler())
			r.Put("/users/{id}", handlers.UpdateUserHandler())
			r.Delete("/users/{id}", handlers.DeleteUserHandler())
		})
	})
}
