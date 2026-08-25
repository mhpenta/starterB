package mcpserver

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"sort"
	"testing"
	"time"

	"github.com/mhpenta/starterB/internal/database/repo"
	"github.com/mhpenta/starterB/internal/service"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestUserToolsEndToEnd(t *testing.T) {
	ctx := context.Background()
	server, err := NewServer(newFakeUserService(), discardLogger())
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("connect server: %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })

	client := mcp.NewClient(&mcp.Implementation{Name: "starter-b-test", Version: "1.0.0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("connect client: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })

	tools, err := clientSession.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	wantTools := []string{"create_user", "delete_user", "get_user", "list_users", "update_user"}
	gotTools := make([]string, 0, len(tools.Tools))
	for _, tool := range tools.Tools {
		gotTools = append(gotTools, tool.Name)
		if tool.InputSchema == nil || tool.OutputSchema == nil {
			t.Errorf("tool %q should advertise input and output schemas", tool.Name)
		}
		if tool.Annotations == nil || tool.Annotations.OpenWorldHint == nil || *tool.Annotations.OpenWorldHint {
			t.Errorf("tool %q should declare a closed-world annotation", tool.Name)
		}
	}
	sort.Strings(gotTools)
	if !equalStrings(gotTools, wantTools) {
		t.Fatalf("tool names = %v, want %v", gotTools, wantTools)
	}

	created := callTool[userOutput](t, ctx, clientSession, "create_user", map[string]any{
		"username": "marc",
		"email":    "marc@example.com",
	})
	if created.User.ID != 1 || created.User.Username != "marc" {
		t.Fatalf("created user = %+v", created.User)
	}

	listed := callTool[listUsersOutput](t, ctx, clientSession, "list_users", map[string]any{})
	if listed.Count != 1 || len(listed.Users) != 1 || listed.Users[0].ID != created.User.ID {
		t.Fatalf("listed users = %+v", listed)
	}

	fetched := callTool[userOutput](t, ctx, clientSession, "get_user", map[string]any{"id": created.User.ID})
	if fetched.User.Email != "marc@example.com" {
		t.Fatalf("fetched user = %+v", fetched.User)
	}

	updated := callTool[userOutput](t, ctx, clientSession, "update_user", map[string]any{
		"id":       created.User.ID,
		"username": "marcp",
		"email":    "marcp@example.com",
	})
	if updated.User.Username != "marcp" || updated.User.Email != "marcp@example.com" {
		t.Fatalf("updated user = %+v", updated.User)
	}

	deleted := callTool[deleteUserOutput](t, ctx, clientSession, "delete_user", map[string]any{"id": created.User.ID})
	if !deleted.Deleted || deleted.ID != created.User.ID {
		t.Fatalf("delete result = %+v", deleted)
	}

	missing, err := clientSession.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_user",
		Arguments: map[string]any{"id": created.User.ID},
	})
	if err != nil {
		t.Fatalf("missing user returned protocol error: %v", err)
	}
	if !missing.IsError {
		t.Fatal("missing user should be returned as a tool error")
	}
}

func TestUserToolValidationErrorsAreToolErrors(t *testing.T) {
	ctx := context.Background()
	server, err := NewServer(newFakeUserService(), discardLogger())
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("connect server: %v", err)
	}
	t.Cleanup(func() { _ = serverSession.Close() })
	clientSession, err := mcp.NewClient(
		&mcp.Implementation{Name: "starter-b-test", Version: "1.0.0"},
		nil,
	).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("connect client: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })

	for _, test := range []struct {
		name      string
		tool      string
		arguments map[string]any
	}{
		{name: "invalid id", tool: "get_user", arguments: map[string]any{"id": 0}},
		{name: "invalid limit", tool: "list_users", arguments: map[string]any{"limit": 1001}},
		{name: "invalid offset", tool: "list_users", arguments: map[string]any{"offset": -1}},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := clientSession.CallTool(ctx, &mcp.CallToolParams{Name: test.tool, Arguments: test.arguments})
			if err != nil {
				t.Fatalf("CallTool returned protocol error: %v", err)
			}
			if !result.IsError {
				t.Fatal("expected tool error")
			}
		})
	}
}

func callTool[T any](t *testing.T, ctx context.Context, client *mcp.ClientSession, name string, arguments map[string]any) T {
	t.Helper()
	result, err := client.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("call %s: %v", name, err)
	}
	if result.IsError {
		t.Fatalf("call %s returned tool error: %+v", name, result.Content)
	}
	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("marshal %s output: %v", name, err)
	}
	var output T
	if err := json.Unmarshal(data, &output); err != nil {
		t.Fatalf("decode %s output: %v", name, err)
	}
	return output
}

type fakeUserService struct {
	nextID int64
	users  map[int64]repo.User
}

func newFakeUserService() *fakeUserService {
	return &fakeUserService{nextID: 1, users: make(map[int64]repo.User)}
}

func (s *fakeUserService) CreateUser(_ context.Context, input *service.CreateUserInput) (*repo.User, error) {
	now := time.Now().UTC().Truncate(time.Second)
	user := repo.User{ID: s.nextID, Username: input.Username, Email: input.Email, CreatedAt: now, UpdatedAt: now}
	s.nextID++
	s.users[user.ID] = user
	return &user, nil
}

func (s *fakeUserService) GetUsers(_ context.Context, limit, offset int64) ([]repo.User, error) {
	ids := make([]int, 0, len(s.users))
	for id := range s.users {
		ids = append(ids, int(id))
	}
	sort.Ints(ids)
	users := make([]repo.User, 0, len(ids))
	for _, id := range ids {
		users = append(users, s.users[int64(id)])
	}
	if offset >= int64(len(users)) {
		return []repo.User{}, nil
	}
	users = users[offset:]
	if int64(len(users)) > limit {
		users = users[:limit]
	}
	return users, nil
}

func (s *fakeUserService) GetUser(_ context.Context, id int64) (*repo.User, error) {
	user, ok := s.users[id]
	if !ok {
		return nil, service.ErrUserNotFound
	}
	return &user, nil
}

func (s *fakeUserService) UpdateUser(_ context.Context, id int64, input *service.UpdateUserInput) (*repo.User, error) {
	user, ok := s.users[id]
	if !ok {
		return nil, service.ErrUserNotFound
	}
	user.Username = input.Username
	user.Email = input.Email
	user.UpdatedAt = user.UpdatedAt.Add(time.Second)
	s.users[id] = user
	return &user, nil
}

func (s *fakeUserService) DeleteUser(_ context.Context, id int64) error {
	if _, ok := s.users[id]; !ok {
		return service.ErrUserNotFound
	}
	delete(s.users, id)
	return nil
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
