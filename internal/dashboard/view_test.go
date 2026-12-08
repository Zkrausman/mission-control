package dashboard

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRevisionStatusesRequireFullMatchingHead(t *testing.T) {
	s := Snapshot{Projects: []Project{{ID: "demo", HeadSHA: strings.Repeat("a", 40)}}}
	for _, status := range []string{"passed", "failed", "running", "pending", "skipped", "neutral", "cancelled", "unknown"} {
		s.Evidence = append(s.Evidence, Evidence{ID: status, ProjectID: "demo", HeadSHA: strings.Repeat("a", 40), Status: status})
	}
	s.Evidence = append(s.Evidence, Evidence{ID: "old", ProjectID: "demo", HeadSHA: strings.Repeat("b", 40), Status: "passed"}, Evidence{ID: "missing", ProjectID: "demo", Status: "passed"})
	got := RevisionStatuses(s)
	for _, e := range s.Evidence {
		expect := e.Status
		if e.ID == "old" || e.ID == "missing" {
			expect = "unknown"
		}
		if got[e.ID].CurrentStatus != expect {
			t.Errorf("%s: got %+v want %s", e.ID, got[e.ID], expect)
		}
	}
	if got["old"].Relation != "historical" || got["missing"].Relation != "unknown" {
		t.Fatal("incorrect relation")
	}
}

func TestRefreshRetainsLastGoodAndRecovers(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	original := Snapshot{Version: "1", GeneratedAt: now.Format(time.RFC3339)}
	next := original
	next.Projects = []Project{{ID: "sample", Name: "Synthetic"}}
	count := 0
	store := NewStore(original, func() (Snapshot, error) {
		count++
		if count == 1 {
			return Snapshot{}, errors.New("invalid")
		}
		return next, nil
	}, func() time.Time { return now })
	now = now.Add(2 * time.Second)
	store.Refresh()
	got := store.View()
	if got.RefreshState != "failed" || !got.Stale || got.LastGoodAt != original.GeneratedAt {
		t.Fatalf("failed view: %+v", got)
	}
	store.Refresh()
	if count != 1 {
		t.Fatal("unbounded immediate retries")
	}
	now = now.Add(2 * time.Second)
	store.Refresh()
	got = store.View()
	if got.RefreshState != "ready" || got.Stale || len(got.Snapshot.Projects) != 1 || count != 2 {
		t.Fatalf("recovery: %+v", got)
	}
	handler := NewStoreHandler(store)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/view", nil))
	var view View
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &view) != nil || view.LastGoodAt != got.LastGoodAt {
		t.Fatalf("API view: %s", response.Body.String())
	}
}

func TestHistoryRequiresOrderedConsistentOwnerEvidence(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	p := Provenance{Source: "Synthetic owner"}
	start := now.Add(-time.Hour).Format(time.RFC3339)
	latest := now.Format(time.RFC3339)
	task := Task{ID: "task", ProjectID: "demo", Title: "Task", Status: "stalled", UpdatedAt: latest, Provenance: p, History: []TaskEvent{{Timestamp: start, Status: "open", Provenance: p}, {Timestamp: latest, Status: "stalled", Provenance: p}}}
	snapshot := Snapshot{Version: "1", Projects: []Project{{ID: "demo", Name: "Demo"}}, Tasks: []Task{task}}
	if err := snapshot.Validate(now); err != nil {
		t.Fatal(err)
	}
	snapshot.Tasks[0].Status = "done"
	if err := snapshot.Validate(now); err == nil {
		t.Fatal("accepted contradictory history")
	}
	snapshot.Tasks[0].Status = "stalled"
	snapshot.Tasks[0].History[1].Timestamp = start
	if err := snapshot.Validate(now); err == nil {
		t.Fatal("accepted unordered history")
	}
}

func TestRefreshOnlyOneReadInFlight(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	snapshot := Snapshot{Version: "1", GeneratedAt: now.Format(time.RFC3339)}
	entered, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	store := NewStore(snapshot, func() (Snapshot, error) { close(entered); <-release; return snapshot, nil }, func() time.Time { return now })
	now = now.Add(2 * time.Second)
	go func() { store.Refresh(); close(finished) }()
	<-entered
	store.Refresh()
	if view := store.View(); view.RefreshState != "refreshing" || !view.Stale {
		t.Fatalf("concurrent refresh: %+v", view)
	}
	close(release)
	<-finished
	if view := store.View(); view.RefreshState != "ready" || view.Stale {
		t.Fatalf("completed refresh: %+v", view)
	}
}

func BenchmarkRevisionStatusesBounded(b *testing.B) {
	snapshot := Snapshot{Projects: []Project{{ID: "demo", HeadSHA: strings.Repeat("a", 40)}}}
	for i := 0; i < MaxRecords; i++ {
		snapshot.Evidence = append(snapshot.Evidence, Evidence{ID: fmt.Sprintf("check-%d", i), ProjectID: "demo", HeadSHA: strings.Repeat("a", 40), Status: "passed"})
	}
	b.ResetTimer()
	for range b.N {
		_ = RevisionStatuses(snapshot)
	}
}
