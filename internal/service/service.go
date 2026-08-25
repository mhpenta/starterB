package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"

	"github.com/mhpenta/starterA/internal/database/repo"
)

const (
	minUsernameLength = 3
	maxUsernameLength = 64
)

// UserStore is the persistence behavior used by the user service. Defining the
// interface here, where it is consumed, keeps business logic independent from
// the application container and allows other transports to reuse the service.
type UserStore interface {
	CreateUser(ctx context.Context, arg repo.CreateUserParams) (repo.User, error)
	DeleteUser(ctx context.Context, id int64) (int64, error)
	GetUser(ctx context.Context, id int64) (repo.User, error)
	ListUsers(ctx context.Context, arg repo.ListUsersParams) ([]repo.User, error)
	UpdateUser(ctx context.Context, arg repo.UpdateUserParams) (repo.User, error)
}

type Service struct {
	users  UserStore
	logger *slog.Logger
}

var (
	ErrInvalidUserInput = errors.New("invalid user input")
	ErrUserConflict     = errors.New("username or email already exists")
	ErrUserNotFound     = errors.New("user not found")
)

// New creates a Service with only the dependencies its business logic uses.
func New(users UserStore, logger *slog.Logger) *Service {
	if logger == nil {
		logger = slog.Default()
	}

	return &Service{
		users:  users,
		logger: logger,
	}
}

type CreateUserInput struct {
	Username string `json:"username"`
	Email    string `json:"email"`
}

func (s *Service) CreateUser(ctx context.Context, input *CreateUserInput) (*repo.User, error) {
	if err := validateCreateUserInput(input); err != nil {
		return nil, err
	}

	user, err := s.users.CreateUser(ctx, repo.CreateUserParams{
		Username: input.Username,
		Email:    input.Email,
	})
	if err != nil {
		if isUniqueConstraintViolation(err) {
			return nil, ErrUserConflict
		}
		s.logger.Error("Failed to create user", "error", err)
		return nil, fmt.Errorf("failed to create user: %w", err)
	}
	s.logger.Info("Created user", "user_id", user.ID)

	return &user, nil
}

func (s *Service) GetUsers(ctx context.Context, limit, offset int64) ([]repo.User, error) {
	s.logger.Debug("Fetching users", "limit", limit, "offset", offset)

	users, err := s.users.ListUsers(ctx, repo.ListUsersParams{
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		s.logger.Error("Failed to fetch users", "error", err)
		return nil, fmt.Errorf("failed to fetch users: %w", err)
	}

	return users, nil
}

func (s *Service) GetUser(ctx context.Context, id int64) (*repo.User, error) {
	s.logger.Debug("Fetching user", "id", id)

	user, err := s.users.GetUser(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		s.logger.Error("Failed to fetch user", "error", err)
		return nil, fmt.Errorf("failed to fetch user: %w", err)
	}

	return &user, nil
}

type UpdateUserInput struct {
	Username string `json:"username"`
	Email    string `json:"email"`
}

func (s *Service) UpdateUser(ctx context.Context, id int64, input *UpdateUserInput) (*repo.User, error) {
	if err := validateUpdateUserInput(input); err != nil {
		return nil, err
	}

	s.logger.Info("Updating user", "id", id)

	user, err := s.users.UpdateUser(ctx, repo.UpdateUserParams{
		ID:       id,
		Username: input.Username,
		Email:    input.Email,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		if isUniqueConstraintViolation(err) {
			return nil, ErrUserConflict
		}
		s.logger.Error("Failed to update user", "error", err)
		return nil, fmt.Errorf("failed to update user: %w", err)
	}

	return &user, nil
}

func (s *Service) DeleteUser(ctx context.Context, id int64) error {
	s.logger.Info("Deleting user", "id", id)

	rowsAffected, err := s.users.DeleteUser(ctx, id)
	if err != nil {
		s.logger.Error("Failed to delete user", "error", err)
		return fmt.Errorf("failed to delete user: %w", err)
	}
	if rowsAffected == 0 {
		return ErrUserNotFound
	}

	return nil
}

func validateCreateUserInput(input *CreateUserInput) error {
	if input == nil {
		return fmt.Errorf("%w: missing user payload", ErrInvalidUserInput)
	}

	username, email, err := validateUserFields(input.Username, input.Email)
	if err != nil {
		return err
	}

	input.Username = username
	input.Email = email
	return nil
}

func validateUpdateUserInput(input *UpdateUserInput) error {
	if input == nil {
		return fmt.Errorf("%w: missing user payload", ErrInvalidUserInput)
	}

	username, email, err := validateUserFields(input.Username, input.Email)
	if err != nil {
		return err
	}

	input.Username = username
	input.Email = email
	return nil
}

func validateUserFields(username, email string) (string, string, error) {
	username = strings.TrimSpace(username)
	email = strings.TrimSpace(email)

	if username == "" {
		return "", "", fmt.Errorf("%w: username is required", ErrInvalidUserInput)
	}
	if len(username) < minUsernameLength || len(username) > maxUsernameLength {
		return "", "", fmt.Errorf("%w: username must be between %d and %d characters", ErrInvalidUserInput, minUsernameLength, maxUsernameLength)
	}
	if email == "" {
		return "", "", fmt.Errorf("%w: email is required", ErrInvalidUserInput)
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return "", "", fmt.Errorf("%w: email is invalid", ErrInvalidUserInput)
	}

	return username, email, nil
}

// The remote libSQL client currently exposes SQLite constraint failures as
// plain errors, while local SQLite includes the same stable message plus an
// extended result code. Match the common SQLite text at this boundary and
// expose a driver-independent service error to transports.
func isUniqueConstraintViolation(err error) bool {
	return err != nil && strings.Contains(
		strings.ToLower(err.Error()),
		"unique constraint failed",
	)
}
