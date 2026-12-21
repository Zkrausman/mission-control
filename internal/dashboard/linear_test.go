package dashboard

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLinearSnapshotView(t *testing.T) {
	const raw = `{"version":"1","linear":{"complete":true,"observed_at":"2025-01-01T00:00:00Z","tickets":[{"id":"FLEET-515","title":"Test ]\"\n<svg onload=alert(1)>","status":"Todo","parentId":"FLEET-500","labels":["Needs-Human"],"blockedBy":["FLEET-513"]}]}}`
	s, err := DecodeSnapshot([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	combined, err := CombineSnapshots([]Snapshot{s}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(combined)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "/api/view?refresh=1", nil))
	var view View
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &view) != nil || view.Snapshot.Linear == nil || len(view.Snapshot.Linear.Tickets) != 1 {
		t.Fatal("missing Linear observation")
	}
	ticket := view.Snapshot.Linear.Tickets[0]
	if ticket.ParentID != "FLEET-500" || ticket.BlockedBy[0] != "FLEET-513" || ticket.Labels[0] != "Needs-Human" || !view.Stale {
		t.Fatal("lost relation, gate or age")
	}
	if _, err := CombineSnapshots([]Snapshot{s, s}, time.Now()); err == nil {
		t.Fatal("accepted conflicting feeds")
	}
	for _, path := range []string{"/ticket-panel.js", "/tickets.js", "/tickets.css", "/vendor/pele-flow.js"} {
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Errorf("missing %s", path)
		}
	}
	s.Linear.Tickets[0].Title = "token=privatefixture"
	if s.Validate(time.Now()) == nil {
		t.Fatal("accepted credential-like title")
	}
}
