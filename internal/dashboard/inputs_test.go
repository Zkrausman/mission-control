package dashboard

import (
	"testing"
	"time"
)

func TestCombineSnapshotsPreservesOldestAndRejectsAmbiguity(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	a := Snapshot{Version: "1", GeneratedAt: now.Format(time.RFC3339), Projects: []Project{{ID: "a", Name: "Example A"}}}
	b := Snapshot{Version: "1", GeneratedAt: now.Add(-48 * time.Hour).Format(time.RFC3339), Projects: []Project{{ID: "b", Name: "Example B"}}}
	merged, err := CombineSnapshots([]Snapshot{a, b}, now)
	if err != nil || len(merged.Projects) != 2 || merged.GeneratedAt != b.GeneratedAt {
		t.Fatalf("combined: %+v, %v", merged, err)
	}
	b.GeneratedAt = ""
	merged, err = CombineSnapshots([]Snapshot{a, b}, now)
	if err != nil || merged.GeneratedAt != "" {
		t.Fatalf("unknown input age must remain unknown")
	}
	if _, err := CombineSnapshots([]Snapshot{a, a}, now); err == nil {
		t.Fatal("ambiguous duplicate project accepted")
	}
	b.Synthetic = true
	if _, err := CombineSnapshots([]Snapshot{a, b}, now); err == nil {
		t.Fatal("mixed synthetic and real accepted")
	}
	if _, err := CombineSnapshots(nil, now); err == nil {
		t.Fatal("empty inputs accepted")
	}
}
