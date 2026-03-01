package dashboard

import (
	"fmt"
	"html/template"
	"net/http"
	"time"

	"github.com/aistiak/github-backup-tool/internal/state"
)

type dashboardData struct {
	Repos  []state.Repository
	AuthOk bool
}

// DashboardHandler serves the full dashboard HTML page.
func DashboardHandler(tmpl *template.Template, st *state.SyncState) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st.RLock()
		repos := make([]state.Repository, len(st.Repos))
		copy(repos, st.Repos)
		authOk := st.AuthOk
		st.RUnlock()

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := tmpl.ExecuteTemplate(w, "index.html", dashboardData{Repos: repos, AuthOk: authOk}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
}

// ReposPartialHandler serves the repo table rows partial for HTMX polling fallback.
func ReposPartialHandler(tmpl *template.Template, st *state.SyncState) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st.RLock()
		repos := make([]state.Repository, len(st.Repos))
		copy(repos, st.Repos)
		st.RUnlock()

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		for _, repo := range repos {
			if err := tmpl.ExecuteTemplate(w, "repo-row.html", repo); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
	})
}

// SSEHandler serves the GET /events SSE stream.
func SSEHandler(hub *Hub) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming not supported", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")

		// Send connected event immediately
		fmt.Fprintf(w, "event: connected\ndata: {}\n\n")
		flusher.Flush()

		ch := hub.Subscribe()
		defer hub.Unsubscribe(ch)

		heartbeat := time.NewTicker(25 * time.Second)
		defer heartbeat.Stop()

		for {
			select {
			case <-r.Context().Done():
				return
			case <-heartbeat.C:
				fmt.Fprintf(w, ": heartbeat\n\n")
				flusher.Flush()
			case e, ok := <-ch:
				if !ok {
					return
				}
				data, err := marshalEvent(e)
				if err != nil {
					continue
				}
				w.Write(data)
				flusher.Flush()
			}
		}
	})
}
