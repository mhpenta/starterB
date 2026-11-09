package main

import (
	"fmt"
	"log/slog"
	"net"
	"strings"

	"github.com/mhpenta/starterB/internal/auth"
	"github.com/mhpenta/starterB/internal/config"
	"github.com/mhpenta/starterB/internal/mcpserver"
)

// newMCPAuthProvider returns the auth provider for the selected MCP transport.
// Stdio needs none because the client owns the child process. HTTP uses the
// mock provider, whose tokens are published in the README, so it is allowed
// only when App.Environment is exactly "dev"; any other value fails closed.
// Even in dev it stays on loopback unless allowNonLocal opts in, because a
// wider bind hands those tokens to everyone who can reach the port.
// Replace the mock with a real auth.Servicer before deploying MCP HTTP.
func newMCPAuthProvider(logger *slog.Logger, environment string, transportCfg mcpserver.TransportConfig, allowNonLocal bool) (auth.Servicer, error) {
	transport, err := mcpserver.NormalizeTransport(transportCfg.Transport)
	if err != nil {
		return nil, err
	}
	if transport != mcpserver.TransportHTTP {
		return nil, nil
	}
	if strings.TrimSpace(environment) != config.DevelopmentEnvironment {
		return nil, fmt.Errorf(
			"MCP HTTP has no production auth provider: the mock provider is only allowed when App.Environment is %q (got %q); implement auth.Servicer and wire it in cmd/mcpauth.go",
			config.DevelopmentEnvironment, environment,
		)
	}
	if !isLoopbackHost(transportCfg.Host) {
		if !allowNonLocal {
			return nil, fmt.Errorf(
				"MCP HTTP refuses to serve mock auth on non-loopback host %q: its tokens are public; bind to 127.0.0.1, or pass --mcp-allow-nonlocal-mock-auth (MCP_ALLOW_NONLOCAL_MOCK_AUTH=true) for development behind a trusted boundary such as a loopback-published container port",
				transportCfg.Host,
			)
		}
		logger.Warn("MCP HTTP is reachable beyond localhost with mock auth; anyone with a published test token can connect",
			"host", transportCfg.Host)
	}
	return auth.NewMockProvider(), nil
}

func isLoopbackHost(host string) bool {
	host = strings.TrimSpace(host)
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
