package routes

import (
	"github.com/go-chi/chi/v5"
	"github.com/mhpenta/starterB/internal/config"
	httphandlers "github.com/mhpenta/starterB/internal/handlers/http"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHomeRouteRemainsPublic(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handlers := httphandlers.New(config.App{}, logger, nil)
	router := chi.NewRouter()
	RegisterRoutes(router, handlers)

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
}
