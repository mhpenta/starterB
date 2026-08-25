package httphandlers

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/mhpenta/starterA/internal/database/repo"
	"github.com/mhpenta/starterA/internal/service"
)

type handlerUserStore struct {
	service.UserStore
	createUser func(context.Context, repo.CreateUserParams) (repo.User, error)
	deleteUser func(context.Context, int64) (int64, error)
	listUsers  func(context.Context, repo.ListUsersParams) ([]repo.User, error)
}

func (s handlerUserStore) CreateUser(ctx context.Context, arg repo.CreateUserParams) (repo.User, error) {
	return s.createUser(ctx, arg)
}

func (s handlerUserStore) DeleteUser(ctx context.Context, id int64) (int64, error) {
	return s.deleteUser(ctx, id)
}

func (s handlerUserStore) ListUsers(ctx context.Context, arg repo.ListUsersParams) ([]repo.User, error) {
	return s.listUsers(ctx, arg)
}

func testHandlers(store service.UserStore) *HTTPHandlers {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(service.New(store, logger), logger, nil)
}

func TestCreateUserHandlerReturnsConflict(t *testing.T) {
	store := handlerUserStore{
		createUser: func(context.Context, repo.CreateUserParams) (repo.User, error) {
			return repo.User{}, errors.New("UNIQUE constraint failed: users.email")
		},
	}
	handlers := testHandlers(store)
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/users",
		strings.NewReader(`{"username":"marc","email":"marc@example.com"}`),
	)
	response := httptest.NewRecorder()

	handlers.CreateUserHandler().ServeHTTP(response, request)

	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusConflict)
	}
}

func TestDeleteUserHandlerReturnsNotFoundWhenNoRowExists(t *testing.T) {
	store := handlerUserStore{
		deleteUser: func(context.Context, int64) (int64, error) { return 0, nil },
	}
	handlers := testHandlers(store)
	router := chi.NewRouter()
	router.Delete("/api/users/{id}", handlers.DeleteUserHandler())
	response := httptest.NewRecorder()

	router.ServeHTTP(
		response,
		httptest.NewRequest(http.MethodDelete, "/api/users/42", nil),
	)

	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
	}
}

func TestGetUsersHandlerCapsLimit(t *testing.T) {
	var received repo.ListUsersParams
	store := handlerUserStore{
		listUsers: func(_ context.Context, arg repo.ListUsersParams) ([]repo.User, error) {
			received = arg
			return []repo.User{}, nil
		},
	}
	handlers := testHandlers(store)
	response := httptest.NewRecorder()

	handlers.GetUsersHandler().ServeHTTP(
		response,
		httptest.NewRequest(http.MethodGet, "/api/users?limit=999999", nil),
	)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if received.Limit != maxListLimit {
		t.Fatalf("limit = %d, want %d", received.Limit, maxListLimit)
	}
}

func TestCreateUserHandlerRejectsOversizedBody(t *testing.T) {
	handlers := testHandlers(handlerUserStore{})
	body := `{"username":"` + strings.Repeat("x", maxBodyBytes) + `","email":"marc@example.com"}`
	response := httptest.NewRecorder()

	handlers.CreateUserHandler().ServeHTTP(
		response,
		httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(body)),
	)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusRequestEntityTooLarge)
	}
}
