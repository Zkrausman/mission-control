package dashboard

import (
	"testing"
	"time"
)

func TestMilestoneHistoryAndDependencyValidation(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	at := now.Format(time.RFC3339)
	p := Provenance{Source: "Synthetic owner"}
	a := Milestone{ID: "release", ProjectID: "demo", Title: "Release", Status: "open", ObservedAt: at, DueAt: now.AddDate(0, 0, 5).Format(time.RFC3339), DependsOn: []string{"review"}, Provenance: p, History: []TaskEvent{{Timestamp: at, Status: "open", Provenance: p}}}
	b := Milestone{ID: "review", ProjectID: "demo", Title: "Review", Status: "done", Provenance: p}
	snapshot := Snapshot{Version: "1", Projects: []Project{{ID: "demo", Name: "Demo"}}, Milestones: []Milestone{a, b}}
	if err := snapshot.Validate(now); err != nil {
		t.Fatal(err)
	}
	snapshot.Milestones[1].DependsOn = []string{"release"}
	if err := snapshot.Validate(now); err == nil {
		t.Fatal("accepted cycle")
	}
	snapshot.Milestones[1].DependsOn = nil
	snapshot.Milestones[0].DependsOn = []string{"missing"}
	if err := snapshot.Validate(now); err == nil {
		t.Fatal("accepted missing dependency")
	}
	snapshot.Milestones[0].DependsOn = []string{"review", "review"}
	if err := snapshot.Validate(now); err == nil {
		t.Fatal("accepted duplicate dependency")
	}
	snapshot.Milestones[0].DependsOn = []string{"review"}
	snapshot.Milestones[0].Status = "done"
	if err := snapshot.Validate(now); err == nil {
		t.Fatal("accepted contradictory history")
	}
}
