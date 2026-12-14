// Package api serves the console's HTTP API, its live-event WebSocket and the web app.
package api

import (
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"sync"

	"radiomesh/console/backend/internal/store"
)

// API is the console's HTTP interface.
type API struct {
	st  *store.Store
	web fs.FS

	mu      sync.Mutex
	clients map[*client]struct{}
}

// New returns an API that reads from st and serves the embedded web app.
func New(st *store.Store) *API {
	return &API{st: st, web: embeddedWeb(), clients: map[*client]struct{}{}}
}

// Handler returns the HTTP handler for the API and the web app.
func (a *API) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/hubs", a.hubs)
	mux.HandleFunc("GET /api/v1/events", a.events)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "no such API endpoint")
	})
	mux.HandleFunc("/", a.serveWeb)
	return mux
}

func (a *API) hubs(w http.ResponseWriter, _ *http.Request) {
	hubs, err := a.st.Hubs()
	if err != nil {
		log.Printf("api: list hubs: %v", err)
		writeError(w, http.StatusInternalServerError, "internal", "could not list hubs")
		return
	}
	writeJSON(w, http.StatusOK, hubs)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("api: write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "message": message})
}
