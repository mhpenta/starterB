package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mhpenta/starterB/internal/config"
	"github.com/mhpenta/starterB/internal/mcpserver"
)

// checkHealth probes the selected server without initializing the database,
// tracing, or another listener. Containers replay their startup arguments here.
func checkHealth(ctx context.Context, cfg *config.Config, opts Options) error {
	endpoint, address, err := healthEndpoint(cfg, opts)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, address)
		},
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("health endpoint returned %s", response.Status)
	}
	return nil
}

// HTTPS uses the configured domain for certificate verification while dialing
// the local listener. It does not depend on public DNS or an HTTP redirect.
func healthEndpoint(cfg *config.Config, opts Options) (endpoint, address string, err error) {
	host, port := "127.0.0.1", cfg.Server.Port
	scheme, path, requestHost := "http", "/healthz", host
	if opts.MCP {
		if transport, err := mcpserver.NormalizeTransport(opts.MCPTransport); err != nil || transport != mcpserver.TransportHTTP {
			return "", "", fmt.Errorf("HTTP health checks require --mcp-transport http")
		}
		host, port = strings.TrimSpace(opts.MCPHost), strings.TrimSpace(opts.MCPPort)
		switch host {
		case "0.0.0.0":
			host = "127.0.0.1"
		case "::":
			host = "::1"
		}
		requestHost, path = host, mcpserver.HealthPath
	} else if cfg.Server.EnableHTTPS {
		scheme, port, requestHost = "https", cfg.Server.HTTPSPort, cfg.Server.ServerDomain
	}
	u := url.URL{Scheme: scheme, Host: net.JoinHostPort(requestHost, port), Path: path}
	return u.String(), net.JoinHostPort(host, port), nil
}
