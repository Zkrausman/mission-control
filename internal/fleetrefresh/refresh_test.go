package fleetrefresh

import (
	"strings"
	"testing"
	"time"
)

func TestFleetRefreshSources(t *testing.T) {
	for _, values := range [][]string{
		{"Gelt=example/a", "Brain=example/b"},
		{"Gelt=example/a", "Brain=example/a", "Mission Control=example/c"},
		{"Gelt=example/a", "Brain=example/b", "Other=example/c"},
		{"Gelt=example/a", "Brain=example/b", "Mission Control=https://example/c"},
	} {
		if _, err := ParseSources(values); err == nil {
			t.Fatal("invalid mappings accepted")
		}
	}
	got, err := ParseSources([]string{"Mission Control=example/c", "Brain=example/b", "Gelt=example/a"})
	if err != nil || len(got) != 3 || got[0].Project != "Gelt" || got[2].Project != "Mission Control" {
		t.Fatal("valid mappings rejected")
	}
}

func TestFleetRefreshReviewDecisions(t *testing.T) {
	now := time.Now().UTC()
	head := strings.Repeat("a", 40)
	old := strings.Repeat("b", 40)
	row := func(state, sha, login string, at time.Time) review {
		return review{State: optionalString(state), Commit: optionalString(sha), Submitted: optionalString(at.Format(time.RFC3339)), User: optionalUser{Login: optionalString(login)}}
	}
	if got := reviewStatus([]review{row("APPROVED", old, "a", now)}, head, now); got != "unknown" {
		t.Fatal(got)
	}
	if got := reviewStatus([]review{row("APPROVED", head, "a", now), row("CHANGES_REQUESTED", old, "b", now)}, head, now); got != "changes_requested" {
		t.Fatal(got)
	}
	if got := reviewStatus([]review{row("CHANGES_REQUESTED", old, "a", now.Add(-time.Minute)), row("APPROVED", head, "a", now)}, head, now); got != "approved" {
		t.Fatal(got)
	}
	if got := reviewStatus(make([]review, 100), head, now); got != "unknown" {
		t.Fatal(got)
	}
}
