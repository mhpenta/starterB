package mcpserver

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/mhpenta/starterB/internal/auth"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestHTTPHandlerAuthenticationHealthAndMCP(t *testing.T) {
	server, err := NewServer(newFakeUserService(), discardLogger())
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	handler, err := NewHTTPHandler(server, auth.NewMockProvider(), discardLogger())
	if err != nil {
		t.Fatalf("NewHTTPHandler: %v", err)
	}
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)

	healthResponse, err := http.Get(httpServer.URL + HealthPath)
	if err != nil {
		t.Fatalf("GET health: %v", err)
	}
	defer healthResponse.Body.Close()
	if healthResponse.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d, want 200", healthResponse.StatusCode)
	}
	healthBody, err := io.ReadAll(healthResponse.Body)
	if err != nil {
		t.Fatalf("read health body: %v", err)
	}
	if !strings.Contains(string(healthBody), `"server":"starter-b"`) {
		t.Fatalf("health body = %s", healthBody)
	}

	unauthorized, err := http.Post(httpServer.URL+EndpointPath, "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("POST MCP without auth: %v", err)
	}
	defer unauthorized.Body.Close()
	if unauthorized.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d, want 401", unauthorized.StatusCode)
	}

	clientHTTP := httpServer.Client()
	clientHTTP.Transport = bearerRoundTripper{base: clientHTTP.Transport, token: "test-token-1"}
	transport := &mcp.StreamableClientTransport{
		Endpoint:             httpServer.URL + EndpointPath,
		HTTPClient:           clientHTTP,
		DisableStandaloneSSE: true,
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "starter-b-http-test", Version: "1.0.0"}, nil)
	clientSession, err := client.Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatalf("connect authenticated HTTP client: %v", err)
	}
	t.Cleanup(func() { _ = clientSession.Close() })
	tools, err := clientSession.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools over HTTP: %v", err)
	}
	if len(tools.Tools) != 5 {
		t.Fatalf("HTTP tool count = %d, want 5", len(tools.Tools))
	}
}

func TestHTTPHandlerRejectsCrossOriginAndOversizedRequests(t *testing.T) {
	server, err := NewServer(newFakeUserService(), discardLogger())
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	handler, err := NewHTTPHandler(server, auth.NewMockProvider(), discardLogger())
	if err != nil {
		t.Fatalf("NewHTTPHandler: %v", err)
	}

	crossOrigin := httptest.NewRequest(http.MethodPost, EndpointPath, strings.NewReader(`{}`))
	crossOrigin.Header.Set("Authorization", "Bearer test-token-1")
	crossOrigin.Header.Set("Content-Type", "application/json")
	crossOrigin.Header.Set("Origin", "https://attacker.example")
	crossOriginResponse := httptest.NewRecorder()
	handler.ServeHTTP(crossOriginResponse, crossOrigin)
	if crossOriginResponse.Code != http.StatusForbidden {
		t.Fatalf("cross-origin status = %d, want 403", crossOriginResponse.Code)
	}

	oversized := httptest.NewRequest(
		http.MethodPost,
		EndpointPath,
		strings.NewReader(`{"padding":"`+strings.Repeat("x", mcpMaxRequestBodySize)+`"}`),
	)
	oversized.Header.Set("Authorization", "Bearer test-token-1")
	oversized.Header.Set("Content-Type", "application/json")
	oversized.Header.Set("Accept", "application/json, text/event-stream")
	oversizedResponse := httptest.NewRecorder()
	handler.ServeHTTP(oversizedResponse, oversized)
	if oversizedResponse.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized status = %d, want 413", oversizedResponse.Code)
	}
}

func TestTransportConfiguration(t *testing.T) {
	for _, test := range []struct {
		input string
		want  string
	}{
		{input: "", want: TransportStdio},
		{input: "STDIO", want: TransportStdio},
		{input: "http", want: TransportHTTP},
		{input: "streamable-http", want: TransportHTTP},
	} {
		got, err := normalizedTransport(test.input)
		if err != nil || got != test.want {
			t.Errorf("normalizedTransport(%q) = %q, %v; want %q", test.input, got, err, test.want)
		}
	}
	if _, err := normalizedTransport("sse"); err == nil {
		t.Fatal("unsupported transport should fail")
	}
	if address, err := httpAddress(DefaultHost, DefaultPort); err != nil || address != "127.0.0.1:8081" {
		t.Fatalf("httpAddress default = %q, %v", address, err)
	}
	if _, err := httpAddress("", DefaultPort); err == nil {
		t.Fatal("empty host should fail")
	}
	if _, err := httpAddress(DefaultHost, "70000"); err == nil {
		t.Fatal("invalid port should fail")
	}
}

func TestRunStandaloneHTTPReturnsListenError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	defer listener.Close()
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)

	err = RunStandaloneHTTP(context.Background(), discardLogger(), "127.0.0.1", port, http.NewServeMux())
	if err == nil || !strings.Contains(err.Error(), "could not start MCP HTTP server") {
		t.Fatalf("listen error = %v", err)
	}
}

type bearerRoundTripper struct {
	base  http.RoundTripper
	token string
}

func (r bearerRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	copy := request.Clone(request.Context())
	copy.Header.Set("Authorization", "Bearer "+r.token)
	return r.base.RoundTrip(copy)
}
