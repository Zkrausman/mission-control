package dashboard

import (
	"testing"
	"time"
)

func TestDecisionObservationsAndApprovalSurfaces(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	makeSnapshot := func() Snapshot {
		return Snapshot{Version: "1", Projects: []Project{{ID: "demo", Name: "Synthetic"}}, Decisions: []Decision{{ID: "ask-1", ProjectID: "demo", Title: "Review rollout", Rationale: "Owner decision needed", Scope: "Scheduling only", Status: "pending", ObservedAt: now.Format(time.RFC3339), Provenance: Provenance{Source: "Synthetic owner"}}}}
	}
	for _, status := range []string{"pending", "approved", "declined", "completed"} {
		s := makeSnapshot()
		s.Decisions[0].Status = status
		if err := s.Validate(now); err != nil {
			t.Errorf("%s: %v", status, err)
		}
	}
	for _, link := range []string{"https://github.com/example/atlas-service/pull/1", "https://github.com/example/atlas-service/actions/runs/123"} {
		s := makeSnapshot()
		s.Decisions[0].ApprovalURL = link
		if err := s.Validate(now); err != nil {
			t.Errorf("official link: %v", err)
		}
	}
	for _, link := range []string{"https://example.invalid/approval", "http://github.com/example/atlas-service/pull/1", "https://github.com/example/atlas-service/pull/1/files", "https://github.com/example/atlas-service/pull/1?x=1", "https://github.com/example/atlas-service/actions/runs/123#review", "https://github.com/example/atlas-service/pull/0", "https://github.com/example/atlas-service/issues/1"} {
		s := makeSnapshot()
		s.Decisions[0].ApprovalURL = link
		if err := s.Validate(now); err == nil {
			t.Errorf("accepted unsupported link %q", link)
		}
	}
	s := makeSnapshot()
	s.Decisions[0].Rationale = ""
	if err := s.Validate(now); err == nil {
		t.Fatal("accepted missing rationale")
	}
	s = makeSnapshot()
	s.Decisions[0].Status = "approve_now"
	if err := s.Validate(now); err == nil {
		t.Fatal("accepted invalid status")
	}
	s = makeSnapshot()
	s.Decisions = append(s.Decisions, s.Decisions[0])
	if err := s.Validate(now); err == nil {
		t.Fatal("accepted duplicate decision")
	}
	s = makeSnapshot()
	s.Decisions = make([]Decision, MaxDecisions+1)
	if err := s.Validate(now); err == nil {
		t.Fatal("accepted unbounded decisions")
	}
}
