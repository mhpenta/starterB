package httphandlers

import (
	"net/http"
	"time"

	"github.com/mhpenta/starterA/internal/ui"
)

// HomeHandler returns an HTTP handler for the home page
func (h *HTTPHandlers) HomeHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		homeData := ui.HomeData{
			Title:                 "Dark Mode App",
			Description:           "A sleek, minimal dark-themed web application",
			BackgroundInformation: "This lightweight application showcases a sophisticated dark design with high contrast and subtle elements.",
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
