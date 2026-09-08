// Package mcpserver provides MCP server initialization and transports.
package mcpserver

import (
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"log/slog"
)

const (
	ServerName    = "starter-b"
	ServerVersion = "0.1.0"
)

// NewServer constructs an MCP server ready for application-specific tools.
// No application tools are included in the starter.
func NewServer(logger *slog.Logger) *mcp.Server {
	if logger == nil {
		logger = slog.Default()
	}
	return mcp.NewServer(
		&mcp.Implementation{
			Name:        ServerName,
			Title:       "Starter B",
			Description: "Starter B MCP server",
			Version:     ServerVersion,
			WebsiteURL:  "https://github.com/mhpenta/starterB",
		},
		&mcp.ServerOptions{
			Logger:       logger,
			Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
		},
	)
}
