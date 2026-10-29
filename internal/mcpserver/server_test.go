package mcpserver

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/mhpenta/starterB/internal/config"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestServerStartsWithoutApplicationTools(t *testing.T) {
	ctx := context.Background()
	cfg := testServerConfig()
	server := NewServer(cfg, nil)
	ct, st := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, st, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "starter-test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	info := cs.InitializeResult().ServerInfo
	if info.Name != cfg.Name || info.Title != cfg.Title || info.Description != cfg.Description ||
		info.Version != cfg.Version || info.WebsiteURL != cfg.WebsiteURL {
		t.Fatalf("server info = %+v, want configured identity %+v", info, cfg)
	}
	result, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Tools) != 0 {
		t.Fatalf("tool count=%d, want 0", len(result.Tools))
	}
}

func testServerConfig() config.MCP {
	return config.MCP{
		Name:        "example-service",
		Title:       "Example Service",
		Description: "Example MCP service",
		Version:     "2.3.4",
		WebsiteURL:  "https://example.com",
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
