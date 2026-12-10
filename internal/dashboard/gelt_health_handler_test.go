package dashboard

import (
	"mission-control/internal/gelthealth"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGeltHealthEndpointNoStoreAndReadOnly(t *testing.T) {
	calls := 0
	handler := WithGeltHealthReadOnly(NewHandler(Snapshot{Version: "1"}), func() gelthealth.View {
		calls++
		return gelthealth.EmptyView("disabled", "Not configured", time.Now())
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/gelt-health", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Security-Policy") == "" || !strings.Contains(rec.Body.String(), `"state":"disabled"`) || calls != 1 {
		t.Fatal("invalid read response")
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(method, "/api/gelt-health", nil))
		if rec.Code != http.StatusMethodNotAllowed || calls != 1 {
			t.Fatal("non-read method accepted")
		}
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/api/gelt-health", nil))
	if rec.Code != http.StatusOK || calls != 1 {
		t.Fatal("HEAD loaded input")
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/snapshot", nil))
	if rec.Code != http.StatusOK || calls != 1 {
		t.Fatal("fleet view changed")
	}
}
