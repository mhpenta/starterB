package main

import (
	"errors"
	"os"

	"github.com/jessevdk/go-flags"
)

// Options defines command-line options for the application
type Options struct {
	ConfigPath   string `short:"c" long:"config" description:"Path to configuration file" default:"config.toml"`
	Verbose      bool   `short:"v" long:"verbose" description:"Show verbose debug information"`
	MCP          bool   `long:"mcp" description:"Run the MCP server instead of the web application"`
	MCPTransport string `long:"mcp-transport" description:"MCP transport: stdio or http" default:"stdio"`
	MCPHost      string `long:"mcp-host" description:"MCP HTTP listen host" default:"127.0.0.1"`
	MCPPort      string `long:"mcp-port" description:"MCP HTTP listen port" default:"8081"`
	Healthcheck  bool   `long:"healthcheck" description:"Check the HTTP health endpoint using the selected mode and configuration"`

	// MCPAllowNonLocalMockAuth is the explicit opt-in for serving the mock
	// auth provider's published tokens on a non-loopback address.
	MCPAllowNonLocalMockAuth bool `long:"mcp-allow-nonlocal-mock-auth" env:"MCP_ALLOW_NONLOCAL_MOCK_AUTH" description:"Development only: let MCP HTTP use the mock auth provider on a non-loopback host"`
}

func parseOptions() Options {
	var opts Options
	if _, err := flags.Parse(&opts); err != nil {
		var flagsErr *flags.Error
		if errors.As(err, &flagsErr) && flagsErr.Type == flags.ErrHelp {
			os.Exit(0)
		}
		os.Exit(1)
	}
	return opts
}
