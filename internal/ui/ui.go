// Package ui provides the web dashboard for ChirpCat.
package ui

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"github.com/gorilla/mux"
	"github.com/electroniccats/chirpcat/internal/config"
	"github.com/electroniccats/chirpcat/internal/store"
)

// UI provides the web dashboard.
type UI struct {
	config *config.Config
	store  *store.Store
	server *http.Server
	router *mux.Router
}

//go:embed static/* templates/*
var staticFS embed.FS

// New creates a new UI server.
func New(cfg *config.Config, store *store.Store) *UI {
	return &UI{
		config: cfg,
		store:  store,
		router: mux.NewRouter(),
	}
}

// Start begins serving the UI.
func (u *UI) Start(ctx context.Context) error {
	if !u.config.UI.Enabled {
		return nil
	}

	u.setupRoutes()

	addr := u.config.UI.ListenAddress
	if addr == "" {
		addr = "0.0.0.0:8081"
	}
	u.server = &http.Server{
		Addr:    addr,
		Handler: u.router,
	}

	go func() {
		if err := u.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			// Log error
		}
	}()

	return nil
}

// Stop shuts down the UI server.
func (u *UI) Stop(ctx context.Context) error {
	if u.server != nil {
		return u.server.Shutdown(ctx)
	}
	return nil
}

// setupRoutes configures UI routes.
func (u *UI) setupRoutes() {
	// Static files
	staticContent, _ := fs.Sub(staticFS, "static")
	u.router.PathPrefix("/static/").Handler(http.StripPrefix("/static/", http.FileServer(http.FS(staticContent))))

	// API proxy (forward to main API)
	u.router.PathPrefix("/api/").Handler(http.HandlerFunc(u.proxyAPI))

	// Pages
	u.router.HandleFunc("/", u.handleIndex).Methods("GET")
	u.router.HandleFunc("/packets", u.handlePacketsPage).Methods("GET")
	u.router.HandleFunc("/targets", u.handleTargetsPage).Methods("GET")
	u.router.HandleFunc("/workers", u.handleWorkersPage).Methods("GET")
	u.router.HandleFunc("/tasks", u.handleTasksPage).Methods("GET")
	u.router.HandleFunc("/status", u.handleStatusPage).Methods("GET")

	// SSE for real-time updates
	u.router.HandleFunc("/events", u.handleSSE).Methods("GET")
}

// proxyAPI forwards API requests to the main API server.
func (u *UI) proxyAPI(w http.ResponseWriter, r *http.Request) {
	apiAddr := u.config.API.ListenAddress
	if apiAddr == "" {
		apiAddr = "0.0.0.0:8080"
	}
	target, err := url.Parse("http://" + apiAddr)
	if err != nil {
		http.Error(w, "internal proxy error", http.StatusInternalServerError)
		return
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ServeHTTP(w, r)
}

// handleIndex renders the dashboard home page.
func (u *UI) handleIndex(w http.ResponseWriter, r *http.Request) {
	u.renderPage(w, "index", map[string]interface{}{
		"Title": "Dashboard",
	})
}

// handlePacketsPage renders the live packets page.
func (u *UI) handlePacketsPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	packets, _ := u.store.GetRecentPackets(ctx, 100, time.Now())

	u.renderPage(w, "packets", map[string]interface{}{
		"Title":   "Live Packets",
		"Packets": packets,
	})
}

// handleTargetsPage renders the targets page.
func (u *UI) handleTargetsPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	targets, _ := u.store.GetTargets(ctx)

	u.renderPage(w, "targets", map[string]interface{}{
		"Title":   "Targets",
		"Targets": targets,
	})
}

// handleWorkersPage renders the workers page.
func (u *UI) handleWorkersPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	workers, _ := u.store.GetWorkers(ctx)

	u.renderPage(w, "workers", map[string]interface{}{
		"Title":   "Workers",
		"Workers": workers,
	})
}

// handleTasksPage renders the tasks page.
func (u *UI) handleTasksPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tasks, _ := u.store.GetTasks(ctx, nil)

	u.renderPage(w, "tasks", map[string]interface{}{
		"Title": "Tasks",
		"Tasks": tasks,
	})
}

// handleStatusPage renders the status page.
func (u *UI) handleStatusPage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	stats, _ := u.store.GetStats(ctx)

	u.renderPage(w, "status", map[string]interface{}{
		"Title": "System Status",
		"Stats": stats,
	})
}

// handleSSE provides Server-Sent Events for real-time updates.
func (u *UI) handleSSE(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "SSE not supported", http.StatusInternalServerError)
		return
	}

	ctx := r.Context()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Send stats update
			stats, _ := u.store.GetStats(ctx)
			data, _ := json.Marshal(stats)

			fmt.Fprintf(w, "event: stats\ndata: %s\n\n", data)
			flusher.Flush()
		}
	}
}

// renderPage renders an HTML page.
func (u *UI) renderPage(w http.ResponseWriter, name string, data map[string]interface{}) {
	// In production, use proper template rendering
	// For now, serve a simple HTML page

	w.Header().Set("Content-Type", "text/html")

	// Simple HTML template
	html := `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>ChirpCat - ` + data["Title"].(string) + `</title>
    <link rel="stylesheet" href="/static/css/style.css">
</head>
<body>
    <nav>
        <a href="/">Dashboard</a>
        <a href="/packets">Packets</a>
        <a href="/targets">Targets</a>
        <a href="/workers">Workers</a>
        <a href="/tasks">Tasks</a>
        <a href="/status">Status</a>
    </nav>
    <main id="app"></main>
    <script src="/static/js/app.js"></script>
    <script>
        // Load page data
        const pageData = ` + toJSON(data) + `;
        App.render('` + name + `', pageData);
    </script>
</body>
</html>`

	w.Write([]byte(html))
}

func toJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}


