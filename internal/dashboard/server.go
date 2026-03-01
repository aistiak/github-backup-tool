package dashboard

import (
	"context"
	"fmt"
	"html/template"
	"net/http"

	"github.com/aistiak/github-backup-tool/internal/setup"
	"github.com/aistiak/github-backup-tool/internal/state"
)

// Server wraps http.Server and manages setup vs normal mode routing.
type Server struct {
	httpServer *http.Server
	hub        *Hub
	tmpl       *template.Template
	st         *state.SyncState
	setupMode  bool
	cfgPath    string
	mux        *http.ServeMux
}

// NewServer creates a Server. When setupMode is true, only setup routes are
// registered; normal mode routes are added after wizard completion.
func NewServer(port int, st *state.SyncState, hub *Hub, tmpl *template.Template, cfgPath string, setupMode bool) *Server {
	s := &Server{
		hub:       hub,
		tmpl:      tmpl,
		st:        st,
		setupMode: setupMode,
		cfgPath:   cfgPath,
	}
	s.mux = http.NewServeMux()
	s.httpServer = &http.Server{
		Addr:    fmt.Sprintf(":%d", port),
		Handler: s.mux,
	}
	s.registerRoutes()
	return s
}

// registerRoutes sets up the mux based on current mode.
func (s *Server) registerRoutes() {
	// Reset mux
	s.mux = http.NewServeMux()
	s.httpServer.Handler = s.mux

	// Static assets always available
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", StaticFileServer()))

	if s.setupMode {
		// Setup mode: all routes → /setup
		submitHandler := setup.SubmitHandler(s.tmpl, s.cfgPath, s.onSetupComplete)
		s.mux.Handle("GET /setup", setup.SetupHandler(s.tmpl))
		s.mux.Handle("POST /setup", submitHandler)
		s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/setup", http.StatusFound)
		})
		return
	}

	// Normal mode
	s.mux.Handle("GET /", DashboardHandler(s.tmpl, s.st))
	s.mux.Handle("GET /events", SSEHandler(s.hub))
	s.mux.Handle("GET /partials/repos", ReposPartialHandler(s.tmpl, s.st))
}

// onSetupComplete is called by the POST /setup handler after config is written.
// It transitions from setup mode to normal mode in-process.
func (s *Server) onSetupComplete(backupDir string) error {
	s.setupMode = false
	s.registerRoutes()
	return nil
}

// Start begins listening and serving. It returns when the server is shut down.
func (s *Server) Start(ctx context.Context) error {
	go func() {
		<-ctx.Done()
		s.httpServer.Shutdown(context.Background())
	}()
	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// Addr returns the server's listen address.
func (s *Server) Addr() string {
	return s.httpServer.Addr
}
