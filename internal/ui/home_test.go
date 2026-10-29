package ui

import (
	"strings"
	"testing"
)

func TestHomePageUsesLocalStylesAndValidDocumentationLink(t *testing.T) {
	page := Page(
		PageData{Title: "Test", Description: "Test page"},
		MainContent(HomeData{
			Title:                 "Test",
			Description:           "Test page",
			BackgroundInformation: "Background",
			DocumentationURL:      "https://example.com/docs",
			Year:                  2026,
		}),
	)

	var output strings.Builder
	if err := page.Render(&output); err != nil {
		t.Fatalf("render page: %v", err)
	}

	html := output.String()
	if !strings.Contains(html, "<style>") {
		t.Fatal("page should embed its stylesheet")
	}
	if strings.Contains(html, "tailwindcss") || strings.Contains(html, "cdn.jsdelivr.net") {
		t.Fatal("page should not load runtime CSS from a CDN")
	}
	if !strings.Contains(html, "https://example.com/docs") {
		t.Fatal("page should link to project documentation")
	}
	if !strings.Contains(html, "© 2026 Test") {
		t.Fatal("page should render the provided footer year")
	}
}
