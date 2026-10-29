package httphandlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mhpenta/starterB/internal/config"
)

func TestHomeUsesConfiguredBranding(t *testing.T) {
	handler := New(config.App{
		Title: "Acme & Co", Description: "Custom description", BackgroundInformation: "Custom background",
		WebsiteURL: "https://example.com/docs",
	}, nil, nil)
	response := httptest.NewRecorder()
	handler.HomeHandler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	body := response.Body.String()
	for _, text := range []string{"<title>Acme &amp; Co</title>", "Custom description", "Custom background", "https://example.com/docs"} {
		if !strings.Contains(body, text) {
			t.Errorf("page missing %q", text)
		}
	}
	// Title, header, heading, and footer must all use the supplied name.
	if strings.Count(body, "Acme &amp; Co") != 4 || strings.Contains(body, "Starter B") {
		t.Fatalf("page branding is inconsistent: %s", body)
	}
}
