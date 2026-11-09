package main

import (
	"testing"

	"github.com/jessevdk/go-flags"
)

func TestMockAuthOptInIsOffUnlessRequested(t *testing.T) {
	for _, test := range []struct {
		name string
		env  string
		args []string
		want bool
	}{
		{name: "default is off"},
		{name: "flag opts in", args: []string{"--mcp-allow-nonlocal-mock-auth"}, want: true},
		{name: "environment opts in", env: "true", want: true},
		{name: "environment false stays off", env: "false"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.env != "" {
				t.Setenv("MCP_ALLOW_NONLOCAL_MOCK_AUTH", test.env)
			}
			var opts Options
			if _, err := flags.NewParser(&opts, flags.Default).ParseArgs(test.args); err != nil {
				t.Fatalf("parse: %v", err)
			}
			if opts.MCPAllowNonLocalMockAuth != test.want {
				t.Fatalf("MCPAllowNonLocalMockAuth = %v, want %v", opts.MCPAllowNonLocalMockAuth, test.want)
			}
		})
	}
}
