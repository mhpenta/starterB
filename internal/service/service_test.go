package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/mhpenta/starterA/internal/database/repo"
)

type stubUserStore struct {
	UserStore
	createUser func(context.Context, repo.CreateUserParams) (repo.User, error)
	deleteUser func(context.Context, int64) (int64, error)
	updateUser func(context.Context, repo.UpdateUserParams) (repo.User, error)
}

func (s stubUserStore) CreateUser(ctx context.Context, arg repo.CreateUserParams) (repo.User, error) {
	return s.createUser(ctx, arg)
}

func (s stubUserStore) DeleteUser(ctx context.Context, id int64) (int64, error) {
	return s.deleteUser(ctx, id)
}

func (s stubUserStore) UpdateUser(ctx context.Context, arg repo.UpdateUserParams) (repo.User, error) {
	return s.updateUser(ctx, arg)
}

func TestCreateUserUsesInjectedStore(t *testing.T) {
	store := stubUserStore{
		createUser: func(_ context.Context, arg repo.CreateUserParams) (repo.User, error) {
			if arg.Username != "marc" || arg.Email != "marc@example.com" {
				t.Fatalf("CreateUser argument = %#v", arg)
			}
			return repo.User{ID: 42, Username: arg.Username, Email: arg.Email}, nil
		},
	}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	svc := New(store, logger)

	user, err := svc.CreateUser(context.Background(), &CreateUserInput{
		Username: "marc",
		Email:    "marc@example.com",
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if user.ID != 42 {
		t.Fatalf("user ID = %d, want 42", user.ID)
	}
	if strings.Contains(logs.String(), "marc@example.com") {
		t.Fatal("service logs must not contain user email addresses")
	}
}

func TestValidateCreateUserInputTrimsValidFields(t *testing.T) {
	input := &CreateUserInput{
		Username: "  marc  ",
		Email:    "  marc@example.com  ",
	}

	err := validateCreateUserInput(input)
	if err != nil {
		t.Fatalf("validate create input: %v", err)
	}
	if input.Username != "marc" {
		t.Fatalf("Username = %q, want marc", input.Username)
	}
	if input.Email != "marc@example.com" {
		t.Fatalf("Email = %q, want marc@example.com", input.Email)
	}
}

func TestValidateCreateUserInputRejectsInvalidFields(t *testing.T) {
	tests := []struct {
		name  string
		input *CreateUserInput
	}{
		{name: "nil", input: nil},
		{name: "missing username", input: &CreateUserInput{Email: "marc@example.com"}},
		{name: "short username", input: &CreateUserInput{Username: "ma", Email: "marc@example.com"}},
		{name: "missing email", input: &CreateUserInput{Username: "marc"}},
		{name: "invalid email", input: &CreateUserInput{Username: "marc", Email: "not-an-email"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateCreateUserInput(tt.input)
			if !errors.Is(err, ErrInvalidUserInput) {
				t.Fatalf("err = %v, want %v", err, ErrInvalidUserInput)
			}
		})
	}
}

func TestValidateUpdateUserInputRejectsInvalidFields(t *testing.T) {
	input := &UpdateUserInput{
		Username: "marc",
		Email:    "not-an-email",
	}

	err := validateUpdateUserInput(input)
	if !errors.Is(err, ErrInvalidUserInput) {
		t.Fatalf("err = %v, want %v", err, ErrInvalidUserInput)
	}
}

func TestCreateUserReturnsConflictForUniqueConstraint(t *testing.T) {
	store := stubUserStore{
		createUser: func(context.Context, repo.CreateUserParams) (repo.User, error) {
			return repo.User{}, errors.New("UNIQUE constraint failed: users.email")
		},
	}

	_, err := New(store, slog.Default()).CreateUser(
		context.Background(),
		&CreateUserInput{Username: "marc", Email: "marc@example.com"},
	)
	if !errors.Is(err, ErrUserConflict) {
		t.Fatalf("err = %v, want %v", err, ErrUserConflict)
	}
}

func TestUpdateUserReturnsConflictForUniqueConstraint(t *testing.T) {
	store := stubUserStore{
		updateUser: func(context.Context, repo.UpdateUserParams) (repo.User, error) {
			return repo.User{}, errors.New("constraint failed: UNIQUE constraint failed: users.username (2067)")
		},
	}

	_, err := New(store, slog.Default()).UpdateUser(
		context.Background(),
		42,
		&UpdateUserInput{Username: "marc", Email: "marc@example.com"},
	)
	if !errors.Is(err, ErrUserConflict) {
		t.Fatalf("err = %v, want %v", err, ErrUserConflict)
	}
}

func TestDeleteUserReturnsNotFoundWhenNoRowsWereDeleted(t *testing.T) {
	store := stubUserStore{
		deleteUser: func(context.Context, int64) (int64, error) {
			return 0, nil
		},
	}

	err := New(store, slog.Default()).DeleteUser(context.Background(), 42)
	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("err = %v, want %v", err, ErrUserNotFound)
	}
}
