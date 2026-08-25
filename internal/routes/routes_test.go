package routes

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/mhpenta/starterA/internal/auth"
	"github.com/mhpenta/starterA/internal/database/repo"
	httphandlers "github.com/mhpenta/starterA/internal/handlers/http"
	"github.com/mhpenta/starterA/internal/service"
)

type routeUserStore struct {
	service.UserStore
}

func (routeUserStore) ListUsers(context.Context, repo.ListUsersParams) ([]repo.User, error) {
	return []repo.User{}, nil
}

func TestUserRoutesRequireAuthentication(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handlers := httphandlers.New(service.New(routeUserStore{}, logger), logger, nil)
	router := chi.NewRouter()
	RegisterRoutes(router, handlers, auth.NewMockProvider())

	unauthorized := httptest.NewRecorder()
	router.ServeHTTP(
		unauthorized,
		httptest.NewRequest(http.MethodGet, "/api/users", nil),
	)
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d, want %d", unauthorized.Code, http.StatusUnauthorized)
	}

	authorizedRequest := httptest.NewRequest(http.MethodGet, "/api/users", nil)
	authorizedRequest.Header.Set(auth.AuthHeader, auth.BearerPrefix+"test-token-1")
	authorized := httptest.NewRecorder()
	router.ServeHTTP(authorized, authorizedRequest)
	if authorized.Code != http.StatusOK {
		t.Fatalf("authorized status = %d, want %d", authorized.Code, http.StatusOK)
	}
}

func TestHomeRouteRemainsPublic(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handlers := httphandlers.New(service.New(routeUserStore{}, logger), logger, nil)
	router := chi.NewRouter()
	RegisterRoutes(router, handlers, auth.NewMockProvider())

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
}
