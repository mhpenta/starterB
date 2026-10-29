package ui

import (
	"fmt"

	g "maragu.dev/gomponents"
	components "maragu.dev/gomponents/components"
	h "maragu.dev/gomponents/html"
)

const stylesheet = `
:root {
  color-scheme: dark;
  font-family: Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
  background: #111827;
  color: #f9fafb;
}

* { box-sizing: border-box; }
body { margin: 0; background: #111827; color: #f9fafb; }
a { color: #93c5fd; text-decoration: none; }
a:hover { color: #bfdbfe; }
a:focus-visible { outline: 2px solid #60a5fa; outline-offset: 4px; }
.app-shell { display: flex; min-height: 100vh; flex-direction: column; }
.container { width: min(100% - 2rem, 72rem); margin-inline: auto; }
.site-header, .site-footer { background: #1f2937; border-color: #374151; }
.site-header { border-bottom: 1px solid #374151; padding-block: 1rem; }
.site-footer { border-top: 1px solid #374151; padding-block: 1rem; color: #9ca3af; text-align: center; }
.header-content { display: flex; align-items: center; justify-content: space-between; gap: 1rem; }
.brand { color: #60a5fa; font-size: 1.25rem; font-weight: 700; }
.main-content { flex: 1; padding-block: 3rem; }
.content { width: min(100%, 42rem); margin-inline: auto; }
.content h1 { margin: 0 0 1rem; font-size: clamp(2rem, 6vw, 3rem); line-height: 1.1; }
.lede { margin: 0 0 2rem; color: #d1d5db; font-size: 1.125rem; line-height: 1.7; }
.card { padding: 1.5rem; border: 1px solid #374151; border-radius: .75rem; background: #1f2937; box-shadow: 0 20px 35px rgb(0 0 0 / 20%); }
.card h2 { margin: 0 0 .75rem; font-size: 1.25rem; }
.card p { margin: 0 0 1rem; color: #d1d5db; line-height: 1.7; }
`

// PageData contains the data needed to render a complete page.
type PageData struct {
	Title       string
	Description string
}

// HomeData contains the data needed to render the home page.
type HomeData struct {
	Title                 string
	Description           string
	BackgroundInformation string
	DocumentationURL      string
	Year                  int
}

// Page renders a complete HTML page with the given content.
func Page(pageData PageData, content g.Node) g.Node {
	return components.HTML5(components.HTML5Props{
		Title: pageData.Title,
		Head: []g.Node{
			h.Meta(g.Attr("name", "description"), g.Attr("content", pageData.Description)),
			h.StyleEl(g.Raw(stylesheet)),
		},
		Body: []g.Node{content},
	})
}

// MainContent renders the content of the home page.
func MainContent(homeData HomeData) g.Node {
	return h.Div(
		h.Class("app-shell"),
		SimpleHeader(homeData.Title, homeData.DocumentationURL),
		h.Main(
			h.Class("container main-content"),
			h.Div(
				h.Class("content"),
				h.H1(g.Text(homeData.Title)),
				h.P(h.Class("lede"), g.Text(homeData.Description)),
				h.Div(
					h.Class("card"),
					h.H2(g.Text("About")),
					h.P(g.Text(homeData.BackgroundInformation)),
					g.If(homeData.DocumentationURL != "", h.A(h.Href(homeData.DocumentationURL), g.Text("Documentation →"))),
				),
			),
		),
		SimpleFooter(homeData.Year, homeData.Title),
	)
}

// SimpleHeader renders the site header.
func SimpleHeader(title, documentationURL string) g.Node {
	return h.Header(
		h.Class("site-header"),
		h.Div(
			h.Class("container header-content"),
			h.A(h.Href("/"), h.Class("brand"), g.Text(title)),
			g.If(documentationURL != "", h.Nav(
				h.A(h.Href(documentationURL), g.Text("Docs")),
			)),
		),
	)
}

// SimpleFooter renders the site footer.
func SimpleFooter(year int, title string) g.Node {
	return h.Footer(
		h.Class("site-footer"),
		h.Div(
			h.Class("container"),
			h.Small(g.Text(fmt.Sprintf("© %d %s", year, title))),
		),
	)
}
