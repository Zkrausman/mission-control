package dashboard

import (
	"encoding/json"
	"net/http"

	"mission-control/internal/knowledgeusage"
)

// WithKnowledgeReadOnly extends an existing handler at one fixed path. The
// caller keeps the existing HTTP authority guard outside this handler.
func WithKnowledgeReadOnly(next http.Handler, read func() knowledgeusage.View) http.Handler {
	endpoint := http.NewServeMux()
	endpoint.HandleFunc("GET /api/knowledge-usage", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodHead {
			return
		}
		_ = json.NewEncoder(w).Encode(read())
	})
	protected := securityHeaders(endpoint)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/knowledge-usage" {
			protected.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
