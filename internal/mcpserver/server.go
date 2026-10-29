// Package mcpserver provides MCP server initialization and transports.
package mcpserver

import (
	"log/slog"

	"github.com/mhpenta/starterB/internal/config"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewServer constructs an MCP server ready for application-specific tools.
// No application tools are included in the starter.
func NewServer(cfg config.MCP, logger *slog.Logger) *mcp.Server {
	if logger == nil {
		logger = slog.Default()
	}
	return mcp.NewServer(
		&mcp.Implementation{
			Name:        cfg.Name,
			Title:       cfg.Title,
			Description: cfg.Description,
			Version:     cfg.Version,
			WebsiteURL:  cfg.WebsiteURL,
		},
		&mcp.ServerOptions{
			Logger:       logger,
			Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
		},
	)
}
