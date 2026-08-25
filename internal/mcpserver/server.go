// Package mcpserver exposes Starter B's user service through the Model Context
// Protocol without coupling MCP handlers to the database implementation.
package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/mhpenta/starterB/internal/database/repo"
	"github.com/mhpenta/starterB/internal/service"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// ServerName is the stable, programmatic MCP server name.
	ServerName = "starter-b"
	// ServerVersion is the MCP server implementation version.
	ServerVersion = "0.1.0"
)

// UserService is the transport-independent business behavior exposed as MCP
// tools. *service.Service satisfies this interface.
type UserService interface {
	CreateUser(context.Context, *service.CreateUserInput) (*repo.User, error)
	GetUsers(context.Context, int64, int64) ([]repo.User, error)
	GetUser(context.Context, int64) (*repo.User, error)
	UpdateUser(context.Context, int64, *service.UpdateUserInput) (*repo.User, error)
	DeleteUser(context.Context, int64) error
}

var _ UserService = (*service.Service)(nil)

// NewServer constructs an MCP server with Starter B's typed user tools.
func NewServer(users UserService, logger *slog.Logger) (*mcp.Server, error) {
	if users == nil {
		return nil, errors.New("user service is required")
	}
	if logger == nil {
		logger = slog.Default()
	}

	server := mcp.NewServer(
		&mcp.Implementation{
			Name:        ServerName,
			Title:       "Starter B",
			Description: "Starter B user management MCP server",
			Version:     ServerVersion,
			WebsiteURL:  "https://github.com/mhpenta/starterB",
		},
		&mcp.ServerOptions{
			Instructions: "Use these tools to list, create, retrieve, update, and delete Starter B users.",
			Logger:       logger,
		},
	)

	registerUserTools(server, users)
	return server, nil
}

type listUsersInput struct {
	Limit  int64 `json:"limit,omitempty" jsonschema:"Maximum users to return (default 100, maximum 1000)."`
	Offset int64 `json:"offset,omitempty" jsonschema:"Number of users to skip (default 0)."`
}

type listUsersOutput struct {
	Users []repo.User `json:"users" jsonschema:"Users matching the requested page."`
	Count int         `json:"count" jsonschema:"Number of users returned in this page."`
}

type userIDInput struct {
	ID int64 `json:"id" jsonschema:"Database ID of the user; must be greater than zero."`
}

type createUserInput struct {
	Username string `json:"username" jsonschema:"Unique username between 3 and 64 characters."`
	Email    string `json:"email" jsonschema:"Unique, valid email address."`
}

type updateUserInput struct {
	ID       int64  `json:"id" jsonschema:"Database ID of the user; must be greater than zero."`
	Username string `json:"username" jsonschema:"Replacement unique username between 3 and 64 characters."`
	Email    string `json:"email" jsonschema:"Replacement unique, valid email address."`
}

type userOutput struct {
	User repo.User `json:"user" jsonschema:"The resulting user record."`
}

type deleteUserOutput struct {
	ID      int64 `json:"id" jsonschema:"Database ID of the deleted user."`
	Deleted bool  `json:"deleted" jsonschema:"True when the user was deleted."`
}

func registerUserTools(server *mcp.Server, users UserService) {
	closedWorld := false
	nonDestructive := false
	destructive := true

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_users",
		Description: "List Starter B users with limit/offset pagination.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "List users",
			ReadOnlyHint:    true,
			DestructiveHint: &nonDestructive,
			IdempotentHint:  true,
			OpenWorldHint:   &closedWorld,
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input listUsersInput) (*mcp.CallToolResult, listUsersOutput, error) {
		if input.Limit == 0 {
			input.Limit = 100
		}
		if input.Limit < 0 || input.Limit > 1000 {
			return nil, listUsersOutput{}, fmt.Errorf("limit must be between 1 and 1000")
		}
		if input.Offset < 0 {
			return nil, listUsersOutput{}, fmt.Errorf("offset must be zero or greater")
		}

		result, err := users.GetUsers(ctx, input.Limit, input.Offset)
		if err != nil {
			return nil, listUsersOutput{}, fmt.Errorf("list users: %w", err)
		}
		return nil, listUsersOutput{Users: result, Count: len(result)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_user",
		Description: "Get one Starter B user by database ID.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Get user",
			ReadOnlyHint:    true,
			DestructiveHint: &nonDestructive,
			IdempotentHint:  true,
			OpenWorldHint:   &closedWorld,
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input userIDInput) (*mcp.CallToolResult, userOutput, error) {
		if err := validateUserID(input.ID); err != nil {
			return nil, userOutput{}, err
		}
		user, err := users.GetUser(ctx, input.ID)
		if err != nil {
			return nil, userOutput{}, fmt.Errorf("get user: %w", err)
		}
		return nil, userOutput{User: *user}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "create_user",
		Description: "Create a Starter B user with a unique username and email address.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Create user",
			DestructiveHint: &nonDestructive,
			OpenWorldHint:   &closedWorld,
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input createUserInput) (*mcp.CallToolResult, userOutput, error) {
		user, err := users.CreateUser(ctx, &service.CreateUserInput{
			Username: input.Username,
			Email:    input.Email,
		})
		if err != nil {
			return nil, userOutput{}, fmt.Errorf("create user: %w", err)
		}
		return nil, userOutput{User: *user}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_user",
		Description: "Replace a Starter B user's username and email address.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Update user",
			DestructiveHint: &destructive,
			OpenWorldHint:   &closedWorld,
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input updateUserInput) (*mcp.CallToolResult, userOutput, error) {
		if err := validateUserID(input.ID); err != nil {
			return nil, userOutput{}, err
		}
		user, err := users.UpdateUser(ctx, input.ID, &service.UpdateUserInput{
			Username: input.Username,
			Email:    input.Email,
		})
		if err != nil {
			return nil, userOutput{}, fmt.Errorf("update user: %w", err)
		}
		return nil, userOutput{User: *user}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "delete_user",
		Description: "Permanently delete a Starter B user by database ID.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Delete user",
			DestructiveHint: &destructive,
			OpenWorldHint:   &closedWorld,
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input userIDInput) (*mcp.CallToolResult, deleteUserOutput, error) {
		if err := validateUserID(input.ID); err != nil {
			return nil, deleteUserOutput{}, err
		}
		if err := users.DeleteUser(ctx, input.ID); err != nil {
			return nil, deleteUserOutput{}, fmt.Errorf("delete user: %w", err)
		}
		return nil, deleteUserOutput{ID: input.ID, Deleted: true}, nil
	})
}

func validateUserID(id int64) error {
	if id <= 0 {
		return errors.New("id must be greater than zero")
	}
	return nil
}
