package dashboard

import (
	"embed"
	"html/template"
	"io/fs"
	"net/http"
)

//go:embed web/static web/templates
var webFiles embed.FS

// StaticFileServer returns an http.Handler serving files from web/static.
func StaticFileServer() http.Handler {
	sub, err := fs.Sub(webFiles, "web/static")
	if err != nil {
		panic("dashboard: cannot sub web/static: " + err.Error())
	}
	return http.FileServer(http.FS(sub))
}

// ParseTemplates parses all HTML templates from web/templates.
func ParseTemplates() (*template.Template, error) {
	return template.New("").ParseFS(webFiles,
		"web/templates/*.html",
		"web/templates/partials/*.html",
	)
}
