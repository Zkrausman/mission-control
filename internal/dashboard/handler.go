package dashboard

import (
	"embed"
	"encoding/json"
	"io/fs"
	"mission-control/internal/localmetrics"
	"net/http"
	"time"
)

//go:embed static/*
var staticFiles embed.FS

func NewHandler(snapshot Snapshot) http.Handler {
	return NewStoreHandler(NewStore(snapshot, nil, time.Now))
}

func NewStoreHandler(store *Store) http.Handler {
	return NewStoreHandlerWithMetrics(store, localmetrics.Disabled)
}

func NewStoreHandlerWithMetrics(store *Store, metrics func() localmetrics.Sample) http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(staticFiles, "static")
	files := http.FileServer(http.FS(static))
	preview, _ := fs.Sub(static, "react-preview")
	mux.Handle("GET /react-preview/", reactPreviewHandler(preview))
	mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/", "/index.html":
			w.Header().Set("Cache-Control", "no-store")
		case "/icons/icon-192.png", "/icons/icon-512.png", "/icons/apple-touch-icon.png", "/favicon.ico":
			w.Header().Set("Cache-Control", "no-cache")
		case "/manifest.webmanifest":
			w.Header().Set("Content-Type", "application/manifest+json")
			w.Header().Set("Cache-Control", "no-cache")
		case "/sw.js":
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	}))
	// Passive reachability signal: no observations, sampling, or file reads.
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(struct {
			Status string `json:"status"`
			Build
		}{Status: "available", Build: serverBuild()})
	})
	mux.HandleFunc("GET /api/snapshot", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_ = json.NewEncoder(w).Encode(store.View().Snapshot)
	})
	mux.HandleFunc("GET /api/view", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodGet && r.URL.Query().Get("refresh") == "1" {
			store.Refresh()
		}
		// This is standalone JSON served with nosniff, never inline HTML.
		// Avoid expanding ordinary &, < and > in combined snapshots.
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(store.View())
	})
	mux.HandleFunc("GET /api/system-metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(metrics())
	})
	return WithCoordinationReadOnly(securityHeaders(mux), nil)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'; script-src 'self'; img-src 'self' data:; connect-src 'self'; manifest-src 'self'; worker-src 'self'; base-uri 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}
