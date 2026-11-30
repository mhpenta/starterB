package server

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mhpenta/starterB/internal/config"
	"github.com/mhpenta/starterB/internal/database"
	"github.com/mhpenta/starterB/internal/shutdown"
	"github.com/mhpenta/starterB/internal/web"
)

func testServerConfig(port string) config.Server {
	return config.Server{
		Port:                       port,
		AllowedCorsURLs:            []string{"http://localhost:3000"},
		TaskTimeOutInSeconds:       5,
		ReadTimeoutInSeconds:       5,
		WriteTimeoutInSeconds:      10,
		IdleTimeoutInSeconds:       5,
		RateLimitRequestsPerSecond: 100,
		RateLimitBurst:             100,
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// newTestHandler wires the real database, migrations, and handler
// chain against a temporary SQLite file.
func newTestHandler(t *testing.T) http.Handler {
	t.Helper()

	conn, err := database.Open(t.Context(), "file:"+filepath.Join(t.TempDir(), "e2e.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := database.ApplyMigrations(context.Background(), conn); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	logger := discardLogger()
	handler, err := NewHandler(testServerConfig("0"), Dependencies{
		Logger:   logger,
		Handlers: web.New(config.App{}, logger, conn),
	})
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	return handler
}

func TestNewHandlerRequiresDependencies(t *testing.T) {
	if _, err := NewHandler(testServerConfig("0"), Dependencies{}); err == nil {
		t.Fatal("expected error without handlers")
	}
}

func TestHTTPSRedirectListener(t *testing.T) {
	const path = "/files/a%2Fb?tag=one&tag=two%20words"
	for _, tc := range []struct {
		name, port, method, path string
		status                   int
		location                 string
	}{
		{"custom port", "9443", http.MethodGet, path, http.StatusFound, "https://app.example:9443" + path},
		{"default port", "443", http.MethodHead, "/search?", http.StatusFound, "https://app.example/search?"},
		{"POST requires HTTPS", "9443", http.MethodPost, "/", http.StatusBadRequest, ""},
		{"ACME checks the request host", "9443", http.MethodGet, "/.well-known/acme-challenge/token", http.StatusForbidden, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testServerConfig("8080")
			cfg.EnableHTTPS = true
			cfg.ServerDomain = "app.example"
			cfg.HTTPSPort = tc.port
			srv, err := New(cfg, Dependencies{Handlers: web.New(config.App{}, nil, nil)})
			if err != nil {
				t.Fatal(err)
			}

			request := httptest.NewRequest(tc.method, "http://alias.example:8080"+tc.path, nil)
			response := httptest.NewRecorder()
			srv.servers[1].server.Handler.ServeHTTP(response, request)
			if got := response.Header().Get("Location"); response.Code != tc.status || got != tc.location {
				t.Errorf("status %d, Location %q; want %d, %q", response.Code, got, tc.status, tc.location)
			}
		})
	}
}

func TestEndToEndStarterEndpoints(t *testing.T) {
	ts := httptest.NewServer(newTestHandler(t))
	t.Cleanup(ts.Close)
	for _, path := range []string{"/", "/healthz", "/readyz", "/metrics"} {
		t.Run(path, func(t *testing.T) {
			resp, err := ts.Client().Get(ts.URL + path)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			payload, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status=%d, body=%s", resp.StatusCode, payload)
			}
			if path == "/" && !strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
				t.Fatal("home should return HTML")
			}
			if path == "/metrics" && !strings.Contains(string(payload), "http_requests_total") {
				t.Fatal("missing request metrics")
			}
		})
	}
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/users"}, {"POST", "/api/users"}, {"GET", "/api/users/1"}, {"PUT", "/api/users/1"}, {"DELETE", "/api/users/1"},
	} {
		req, err := http.NewRequest(tc.method, ts.URL+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer test-token-1")
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s %s status=%d, want 404", tc.method, tc.path, resp.StatusCode)
		}
	}
}

func TestRunReturnsListenError(t *testing.T) {
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatalf("listen on test port: %v", err)
	}
	defer listener.Close()

	port := listener.Addr().(*net.TCPAddr).Port
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	logger := discardLogger()
	srv, err := New(testServerConfig(strconv.Itoa(port)), Dependencies{
		Logger:   logger,
		Handlers: web.New(config.App{}, logger, nil),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	err = srv.Run(ctx, shutdown.New(time.Second))
	if err == nil {
		t.Fatal("expected listen error, got nil")
	}
	if !strings.Contains(err.Error(), "could not start HTTP server") {
		t.Fatalf("expected HTTP startup error, got %v", err)
	}
}

func TestRunStopsOnContextCancel(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	logger := discardLogger()
	srv, err := New(testServerConfig(strconv.Itoa(port)), Dependencies{
		Logger:   logger,
		Handlers: web.New(config.App{}, logger, nil),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Run(ctx, shutdown.New(2*time.Second)) }()

	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := http.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/healthz")
		if err == nil {
			_ = resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("server never became reachable: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned error after cancel: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after context cancellation")
	}
}

func TestCORSOnlyAllowsConfiguredOrigins(t *testing.T) {
	const allowed, other = "http://localhost:3000", "https://evil.example"
	for _, tc := range []struct {
		name    string
		origins []string
		origin  string
		want    string
	}{
		{"configured origin is allowed", []string{allowed}, allowed, allowed},
		{"other origin is not allowed", []string{allowed}, other, ""},
		{"no origins configured allows none", nil, other, ""},
		{"blank entries allow none", []string{"", "  "}, other, ""},
		{"wildcard is an explicit opt-in", []string{"*"}, other, "*"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testServerConfig("0")
			cfg.AllowedCorsURLs = tc.origins
			logger := discardLogger()
			handler, err := NewHandler(cfg, Dependencies{
				Logger:   logger,
				Handlers: web.New(config.App{}, logger, nil),
			})
			if err != nil {
				t.Fatalf("NewHandler: %v", err)
			}

			request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
			request.Header.Set("Origin", tc.origin)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", response.Code)
			}
			if got := response.Header().Get("Access-Control-Allow-Origin"); got != tc.want {
				t.Fatalf("Access-Control-Allow-Origin = %q, want %q", got, tc.want)
			}
		})
	}
}
