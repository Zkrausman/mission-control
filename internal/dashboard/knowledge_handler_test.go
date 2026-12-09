package dashboard

import (
	"mission-control/internal/knowledgeusage"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestKnowledgeEndpointNoStoreAndReadOnly(t *testing.T) {
	calls := 0
	handler := WithKnowledgeReadOnly(NewHandler(Snapshot{Version: "1"}), func() knowledgeusage.View {
		calls++
		return knowledgeusage.EmptyView("disabled", "Not configured", time.Now())
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/knowledge-usage", nil))
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Security-Policy") == "" || !strings.Contains(rec.Body.String(), "\"state\":\"disabled\"") || calls != 1 {
		t.Fatal("invalid read response")
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(method, "/api/knowledge-usage", nil))
		if rec.Code != 405 || calls != 1 {
			t.Fatal("non-read method accepted")
		}
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/api/knowledge-usage", nil))
	if rec.Code != 200 || calls != 1 {
		t.Fatal("HEAD loaded input")
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/snapshot", nil))
	if rec.Code != 200 || calls != 1 {
		t.Fatal("fleet view changed")
	}
}
