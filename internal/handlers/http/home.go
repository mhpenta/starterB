package httphandlers

import (
	"net/http"
	"time"

	"github.com/mhpenta/starterB/internal/ui"
)

// HomeHandler returns an HTTP handler for the home page
func (h *HTTPHandlers) HomeHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		homeData := ui.HomeData{
			Title:                 "Starter B",
			Description:           "A production-minded Go starter with HTTP and MCP transports",
			BackgroundInformation: "Starter B combines the Starter A web stack with a ready-to-use Model Context Protocol server backed by the same service layer.",
			Year:                  time.Now().Year(),
		}

		pageData := ui.PageData{
			Title:       homeData.Title,
			Description: homeData.Description,
		}

		page := ui.Page(pageData, ui.MainContent(homeData))

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := page.Render(w); err != nil {
			h.Logger.Error("Failed to render home page", "error", err)
		}
	}
}
