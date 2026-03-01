package setup

import (
	"fmt"
	"html/template"
	"net/http"
	"os"
	"strings"
)

// SetupHandler returns an http.Handler for GET /setup.
// It renders the setup wizard page with the current working directory pre-filled.
func SetupHandler(tmpl *template.Template) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cwd, _ := os.Getwd()
		data := map[string]string{"DefaultDir": cwd, "Error": ""}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := tmpl.ExecuteTemplate(w, "setup.html", data); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
}

// SubmitHandler returns an http.Handler for POST /setup.
// It validates the backup_dir form field, calls onComplete, and responds with
// HX-Redirect: / on success, or re-renders the form with an error on failure.
func SubmitHandler(tmpl *template.Template, cfgPath string, onComplete func(backupDir string) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		backupDir := strings.TrimSpace(r.FormValue("backup_dir"))
		if backupDir == "" {
			var err error
			backupDir, err = os.Getwd()
			if err != nil {
				backupDir = "."
			}
		}

		if err := ValidatePath(backupDir); err != nil {
			cwd, _ := os.Getwd()
			data := map[string]string{
				"DefaultDir": cwd,
				"Error":      fmt.Sprintf("Invalid path: %v", err),
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if tmplErr := tmpl.ExecuteTemplate(w, "setup.html", data); tmplErr != nil {
				http.Error(w, tmplErr.Error(), http.StatusInternalServerError)
			}
			return
		}

		if err := onComplete(backupDir); err != nil {
			cwd, _ := os.Getwd()
			data := map[string]string{
				"DefaultDir": cwd,
				"Error":      fmt.Sprintf("Setup failed: %v", err),
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if tmplErr := tmpl.ExecuteTemplate(w, "setup.html", data); tmplErr != nil {
				http.Error(w, tmplErr.Error(), http.StatusInternalServerError)
			}
			return
		}

		// Signal HTMX to redirect to the dashboard
		w.Header().Set("HX-Redirect", "/")
		w.WriteHeader(http.StatusOK)
	})
}
