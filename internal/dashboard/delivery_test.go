package dashboard

import (
	"testing"
	"time"
)

func TestDeliveryLifecycleValidation(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	p := PullRequest{ID: "pr-1", ProjectID: "demo", Title: "Example PR", Status: "merged", OpenedAt: "2026-12-07T12:00:00Z", ReviewRequestedAt: "2026-12-07T13:00:00Z", ReviewedAt: "2026-12-07T15:00:00+01:00", MergedAt: "2026-12-07T15:00:00Z", Provenance: Provenance{Source: "Synthetic observation"}}
	base := Snapshot{Version: SchemaVersion, Projects: []Project{{ID: "demo", Name: "Demo"}}, PullRequests: []PullRequest{p}}
	if err := base.Validate(now); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*PullRequest){
		func(p *PullRequest) { p.Status = "open" },
		func(p *PullRequest) { p.ReviewedAt = "2026-12-07T13:30:00+01:00" },
		func(p *PullRequest) { p.MergedAt = "2027-01-01T00:00:00Z" },
		func(p *PullRequest) { p.ProjectID = "missing" },
	} {
		bad := base
		bad.PullRequests = []PullRequest{p}
		mutate(&bad.PullRequests[0])
		if bad.Validate(now) == nil {
			t.Fatalf("accepted inconsistent PR %+v", bad.PullRequests[0])
		}
	}
	unknown := base
	unknown.PullRequests = []PullRequest{{ID: "pr-2", ProjectID: "demo", Title: "Unknown date", Status: "merged", Provenance: p.Provenance}}
	if err := unknown.Validate(now); err != nil {
		t.Fatal(err)
	}
	e := Evidence{ID: "ci-1", ProjectID: "demo", Kind: "ci", Name: "Build", Status: "passed", QueuedAt: "2026-12-07T13:00:00Z", StartedAt: "2026-12-07T13:10:00Z", ObservedAt: "2026-12-07T13:20:00Z", Provenance: p.Provenance}
	base.Evidence = []Evidence{e}
	if err := base.Validate(now); err != nil {
		t.Fatal(err)
	}
	base.Evidence[0].StartedAt = "2026-12-07T12:59:00Z"
	if base.Validate(now) == nil {
		t.Fatal("accepted CI start before queue")
	}
}

func TestCombineDeliveryRecords(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	p := PullRequest{ID: "pr-1", ProjectID: "a", Title: "Example PR", Status: "open", Provenance: Provenance{Source: "Synthetic observation"}}
	a := Snapshot{Version: SchemaVersion, Projects: []Project{{ID: "a", Name: "Demo A"}}, PullRequests: []PullRequest{p}}
	b := Snapshot{Version: SchemaVersion, Projects: []Project{{ID: "b", Name: "Demo B"}}}
	combined, err := CombineSnapshots([]Snapshot{a, b}, now)
	if err != nil || len(combined.PullRequests) != 1 || combined.PullRequests[0] != p {
		t.Fatalf("delivery records not preserved: %+v %v", combined.PullRequests, err)
	}
}
