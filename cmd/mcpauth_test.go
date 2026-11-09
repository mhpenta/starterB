package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/mhpenta/starterB/internal/mcpserver"
)

func TestNewMCPAuthProvider(t *testing.T) {
	for _, test := range []struct {
		name          string
		environment   string
		transport     string
		host          string
		allowNonLocal bool
		wantProvider  bool
		wantErr       bool
		wantWarning   bool
	}{
		{name: "stdio needs no provider", environment: "prod", transport: "stdio", host: "127.0.0.1"},
		{name: "http dev loopback", environment: "dev", transport: "http", host: "127.0.0.1", wantProvider: true},
		{name: "http dev localhost", environment: " dev ", transport: "streamable-http", host: "localhost", wantProvider: true},
		{name: "http dev IPv6 loopback", environment: "dev", transport: "http", host: "::1", wantProvider: true},
		{name: "http dev all interfaces refused", environment: "dev", transport: "http", host: "0.0.0.0", wantErr: true},
		{name: "http dev LAN address refused", environment: "dev", transport: "http", host: "192.168.1.10", wantErr: true},
		{name: "http dev all interfaces with opt-in warns", environment: "dev", transport: "http", host: "0.0.0.0", allowNonLocal: true, wantProvider: true, wantWarning: true},
		{name: "http prod refused despite opt-in", environment: "prod", transport: "http", host: "0.0.0.0", allowNonLocal: true, wantErr: true},
		{name: "http prod refused", environment: "prod", transport: "http", host: "127.0.0.1", wantErr: true},
		{name: "http unknown environment refused", environment: "staging", transport: "http", host: "127.0.0.1", wantErr: true},
		{name: "http empty environment refused", environment: "", transport: "http", host: "127.0.0.1", wantErr: true},
		{name: "unsupported transport", environment: "dev", transport: "sse", host: "127.0.0.1", wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&logs, nil))

			provider, err := newMCPAuthProvider(logger, test.environment, mcpserver.TransportConfig{
				Transport: test.transport,
				Host:      test.host,
				Port:      mcpserver.DefaultPort,
			}, test.allowNonLocal)
			if (err != nil) != test.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, test.wantErr)
			}
			if (provider != nil) != test.wantProvider {
				t.Fatalf("provider = %v, wantProvider %v", provider, test.wantProvider)
			}
			if warned := strings.Contains(logs.String(), "level=WARN"); warned != test.wantWarning {
				t.Fatalf("warned = %v, want %v; logs: %s", warned, test.wantWarning, logs.String())
			}
		})
	}
}
