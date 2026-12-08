package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesDashboardAndSnapshotWithSafetyHeaders(t *testing.T) {
	snapshot, err := DecodeSnapshot([]byte(validSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(snapshot)

	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/", nil))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Mission Control") {
		t.Fatalf("GET / status=%d body=%q", page.Code, page.Body.String())
	}
	if page.Header().Get("Content-Security-Policy") == "" || page.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing safety headers: %#v", page.Header())
	}

	api := httptest.NewRecorder()
	handler.ServeHTTP(api, httptest.NewRequest(http.MethodGet, "/api/snapshot", nil))
	if api.Code != http.StatusOK || api.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("GET /api/snapshot status=%d headers=%#v", api.Code, api.Header())
	}
	var got Snapshot
	if err := json.Unmarshal(api.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Evidence) != 1 || got.Evidence[0].Status != "unknown" {
		t.Fatalf("unexpected API snapshot: %#v", got)
	}

	post := httptest.NewRecorder()
	handler.ServeHTTP(post, httptest.NewRequest(http.MethodPost, "/api/snapshot", strings.NewReader(`{}`)))
	if post.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/snapshot status=%d, want 405", post.Code)
	}
}

func TestHandlerDoesNotExposeArbitraryPaths(t *testing.T) {
	snapshot, err := DecodeSnapshot([]byte(validSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	NewHandler(snapshot).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/not-a-real-file", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("unexpected status for unknown path: %d", response.Code)
	}
}
