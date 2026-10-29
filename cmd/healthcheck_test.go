package main

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mhpenta/starterB/internal/config"
)

// Use the test executable as the real CLI in a subprocess: failures in main
// must exit nonzero, without exiting the parent test process.
func TestHealthcheckCLIProcess(t *testing.T) {
	if os.Getenv("STARTER_B_HEALTHCHECK_TEST") != "1" {
		return
	}
	for i, arg := range os.Args {
		if arg == "--" {
			os.Args = append([]string{"starter-b"}, os.Args[i+1:]...)
			main()
			return
		}
	}
	t.Fatal("missing CLI arguments")
}

func TestContainerProbeReplaysConfigurationAndFlags(t *testing.T) {
	xargs, err := exec.LookPath("xargs")
	if err != nil {
		t.Skip("container argument replay requires xargs")
	}
	for _, mode := range []string{"web file", "web environment", "MCP flags"} {
		t.Run(mode, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				wantPath := "/healthz"
				if mode == "MCP flags" {
					wantPath = "/mcp/health"
				}
				if r.URL.Path != wantPath {
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
			path := filepath.Join(t.TempDir(), "custom config.toml")
			filePort := port
			if mode == "web environment" {
				filePort = "1"
			}
			contents := "[Server]\nPort = \"" + filePort + "\"\n"
			if mode == "MCP flags" {
				contents += "EnableHTTPS = true\n"
			}
			if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
				t.Fatal(err)
			}
			args := []string{"-c", path}
			if mode == "MCP flags" {
				args = append(args, "--mcp", "--mcp-transport", "http", "--mcp-host", "0.0.0.0", "--mcp-port", port)
			}
			var saved bytes.Buffer
			for _, arg := range args {
				saved.WriteString(arg)
				saved.WriteByte(0)
			}
			cmd := exec.Command(xargs, "-0", os.Args[0], "-test.run=^TestHealthcheckCLIProcess$", "--", "--healthcheck")
			cmd.Env = []string{
				"STARTER_B_HEALTHCHECK_TEST=1",
				"TURSO_CONNECTION_STRING=invalid-dsn-healthcheck-must-not-open",
				"LOG_FORMAT=text",
			}
			if mode == "web environment" {
				cmd.Env = append(cmd.Env, "SERVER_PORT="+port)
			}
			cmd.Stdin = &saved
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("probe: %v\n%s", err, output)
			}
		})
	}
}

func TestHealthCheckUsesSelectedListener(t *testing.T) {
	for _, mcpMode := range []bool{false, true} {
		path := "/healthz"
		if mcpMode {
			path = "/mcp/health"
		}
		t.Run(path, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != path {
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			_, port, err := net.SplitHostPort(server.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			cfg := &config.Config{Server: config.Server{Port: port}}
			opts := Options{MCP: mcpMode, MCPTransport: "http", MCPHost: "0.0.0.0", MCPPort: port}
			if mcpMode {
				cfg.Server.Port = "1"
			} // The web listener is irrelevant.
			if err := checkHealth(context.Background(), cfg, opts); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestHealthCheckRejectsUnhealthyAndRedirects(t *testing.T) {
	for _, status := range []int{http.StatusServiceUnavailable, http.StatusFound} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "/healthy")
			w.WriteHeader(status)
		}))
		_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
		err := checkHealth(context.Background(), &config.Config{Server: config.Server{Port: port}}, Options{})
		server.Close()
		if err == nil || !strings.Contains(err.Error(), "health endpoint returned") {
			t.Fatalf("status=%d, error=%v", status, err)
		}
	}
}

func TestHTTPSHealthUsesDomainAndLocalPort(t *testing.T) {
	cfg := &config.Config{Server: config.Server{EnableHTTPS: true, ServerDomain: "example.com", HTTPSPort: "9443"}}
	endpoint, address, err := healthEndpoint(cfg, Options{})
	if err != nil || endpoint != "https://example.com:9443/healthz" || address != "127.0.0.1:9443" {
		t.Fatalf("health target = %q, %q, %v", endpoint, address, err)
	}
	if _, _, err := healthEndpoint(cfg, Options{MCP: true, MCPTransport: "stdio"}); err == nil {
		t.Fatal("stdio has no HTTP health endpoint")
	}
}
