package linearfeed

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"mission-control/internal/dashboard"
)

// Use the same in-memory transport as TestFleetExport. No provider is contacted.
func refreshEdge(t *testing.T, body string) *dashboard.LinearSnapshot {
	t.Helper()
	client := &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
		return response(http.StatusOK, body), nil
	})}
	got, err := (reader{client, pause}).refresh(t.Context(), fixture(t), key, now, 1<<20)
	if err != nil || got.Linear == nil {
		t.Fatalf("missing observation: %v", err)
	}
	return got.Linear
}

func edgePage(nodes ...string) string {
	return `{"data":{"issues":{"nodes":[` + strings.Join(nodes, ",") + `],"pageInfo":{"hasNextPage":false}}}}`
}

func TestFeedCompletionAndPageEdges(t *testing.T) {
	done := func(field string) string {
		return `{"identifier":"FLEET-1","title":"Example","state":{"type":"completed","name":"Done"},
  "updatedAt":"2026-12-17T09:00:00Z",` + field + `
  "labels":{"nodes":[],"pageInfo":{"hasNextPage":false}},
  "inverseRelations":{"nodes":[],"pageInfo":{"hasNextPage":false}}}`
	}
	legacy := done("")
	page := edgePage(legacy)
	padded := page + strings.Repeat(" ", maxResponse-len(page))
	for _, tc := range []struct {
		name, body, wantTime string
		reject               bool
	}{
		{"missing", page, "", false},
		{"null", edgePage(done(`"completedAt":null,`)), "", false},
		{"exact now", edgePage(done(`"completedAt":"2026-12-18T13:00:00+01:00",`)), "2026-12-18T13:00:00+01:00", false},
		{"invalid date", edgePage(done(`"completedAt":"2026-02-30T00:00:00Z",`)), "", true},
		{"future", edgePage(done(`"completedAt":"2026-12-18T13:00:00.000000001+01:00",`)), "", true},
		{"duplicate ID", edgePage(legacy, done(`"completedAt":null,`)), "", true},
		{"at response limit", padded, "", false},
		{"over response limit", padded + " ", "", true},
		{"truncated", page[:len(page)-1], "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := refreshEdge(t, tc.body)
			if tc.reject {
				want := fixture(t).Linear
				want.Status, want.Complete = "stale", false
				if !reflect.DeepEqual(got, want) {
					t.Fatal("rejected page must retain only the prior stale observation")
				}
				return
			}
			if !got.Complete || got.Status != "ok" || len(got.Tickets) != 1 {
				t.Fatal("expected one accepted issue")
			}
			ticket := got.Tickets[0]
			if ticket.ID != "FLEET-1" || !ticket.Completed || ticket.CompletedAt != tc.wantTime || ticket.UpdatedAt != "2026-12-17T09:00:00Z" {
				t.Fatalf("unexpected completion: %+v", ticket)
			}
		})
	}
}

func TestFeedBlockerCycles(t *testing.T) {
	for _, tc := range []struct {
		name string
		ids  []string
	}{
		{"self", []string{"FLEET-1"}},
		{"mutual", []string{"FLEET-1", "FLEET-2"}},
		{"three nodes", []string{"FLEET-1", "FLEET-2", "FLEET-3"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var nodes []string
			for i, id := range tc.ids {
				blocker := tc.ids[(i+1)%len(tc.ids)]
				nodes = append(nodes, `{"identifier":"`+id+`","title":"Example","state":{"name":"Todo","type":"unstarted"},
    "updatedAt":"2026-12-17T09:00:00Z","labels":{"nodes":[],"pageInfo":{"hasNextPage":false}},
    "inverseRelations":{"nodes":[{"type":"blocks","issue":{"identifier":"`+blocker+`","state":{"type":"unstarted"}}}],"pageInfo":{"hasNextPage":false}}}`)
			}
			got := refreshEdge(t, edgePage(nodes...))
			if got.Status != "ok" || !got.Complete || len(got.Tickets) != len(tc.ids) {
				t.Fatal("cycle changed observation size or status")
			}
			for i, ticket := range got.Tickets {
				if ticket.ID != tc.ids[i] || len(ticket.BlockedBy) != 1 || ticket.BlockedBy[0] != tc.ids[(i+1)%len(tc.ids)] {
					t.Fatalf("lost blocker edge: %+v", ticket)
				}
			}
		})
	}
}
