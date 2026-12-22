package dashboard

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRunwayCompletionThroughView(t *testing.T) {
	const raw = `{"version":"1","linear":{"complete":true,"observed_at":"2026-12-21T12:00:00Z","tickets":[{"id":"FLEET-1","title":"Fixture","status":"Done","completedAt":"2026-12-20T11:00:00Z","updatedAt":"2026-12-21T10:00:00Z","labels":[],"blockedBy":[]}]}}`
	snapshot, err := DecodeSnapshot([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(snapshot)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "/api/view", nil))
	var view View
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.Snapshot.Linear == nil || len(view.Snapshot.Linear.Tickets) != 1 || view.Snapshot.Linear.Tickets[0].CompletedAt != "2026-12-20T11:00:00Z" {
		t.Fatal("missing completion time")
	}
	if _, err := DecodeSnapshot([]byte(strings.Replace(raw, "2026-12-20T11:00:00Z", "yesterday", 1))); err == nil {
		t.Fatal("invalid completion accepted")
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "/runway.js", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "renderRunway") {
		t.Fatal("missing embedded runway module")
	}
}
