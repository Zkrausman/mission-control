package dashboard

import (
	"mission-control/internal/coordination"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCoordinationEndpointReadOnlyAndNoStore(t *testing.T) {
	calls := 0
	now := time.Now()
	next := NewHandler(Snapshot{Version: "1"})
	handler := WithCoordinationReadOnly(next, func() coordination.View { calls++; return coordination.New(now).View(now) })
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/coordination", nil))
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Security-Policy") == "" || !strings.Contains(rec.Body.String(), "\"state\":\"ready\"") || calls != 1 {
		t.Fatalf("read response: %d %s calls=%d", rec.Code, rec.Body.String(), calls)
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(method, "/api/coordination", nil))
		if rec.Code != 405 || calls != 1 {
			t.Fatal("non-read method accepted")
		}
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/api/coordination", nil))
	if rec.Code != 200 || calls != 1 {
		t.Fatal("HEAD read ledger")
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/snapshot", nil))
	if rec.Code != 200 || calls != 1 {
		t.Fatal("fleet read changed")
	}
	rec = httptest.NewRecorder()
	next.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/coordination", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "\"state\":\"disabled\"") {
		t.Fatal("direct serve not marked disabled")
	}
}
