package dashboard

import (
	"encoding/json"
	"net/http"
	"time"

	"mission-control/internal/coordination"
)

// WithCoordinationReadOnly adds a fixed, read-only observation endpoint.
// The calling server must keep its existing HTTP authority boundary outside it.
func WithCoordinationReadOnly(next http.Handler, read func() coordination.View) http.Handler {
	if read == nil {
		read = func() coordination.View {
			return coordination.EmptyView("disabled", "Local coordination not initialized or not available in direct serve mode", time.Now())
		}
	}
	endpoint := http.NewServeMux()
	endpoint.HandleFunc("GET /api/coordination", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodHead {
			return
		}
		_ = json.NewEncoder(w).Encode(read())
	})
	protected := securityHeaders(endpoint)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/coordination" {
			protected.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
