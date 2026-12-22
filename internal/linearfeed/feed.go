// Package linearfeed builds a private candidate from one read-only Linear query.
// The dashboard server never calls it.
package linearfeed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"mission-control/internal/dashboard"
)

const query = `query Fleet($after: String, $since: DateTimeOrDuration!) {
 issues(first: 20, after: $after, filter: {
   team: {key: {eq: "FLEET"}}
   or: [{state: {type: {nin: ["completed","canceled","duplicate"]}}},
        {state: {type: {eq: "completed"}}, completedAt: {gte: $since}}]
 }) {
   pageInfo {hasNextPage endCursor}
   nodes {
     identifier title updatedAt completedAt state {name type} parent {identifier}
     labels(first: 32) {pageInfo {hasNextPage} nodes {name}}
     inverseRelations(first: 32) {
       pageInfo {hasNextPage}
       nodes {type issue {identifier state {type}}}
     }
   }
 }
}`

type connection[T any] struct {
	Nodes    []T
	PageInfo struct {
		HasNextPage *bool
		EndCursor   string
	}
}

func (c connection[T]) complete() bool {
	return c.Nodes != nil && c.PageInfo.HasNextPage != nil && !*c.PageInfo.HasNextPage
}

type identity struct{ Identifier string }
type state struct{ Name, Type string }
type issue struct {
	Identifier, Title, UpdatedAt, CompletedAt string
	State                                     state
	Parent                                    *identity
	Labels                                    connection[struct{ Name string }]
	InverseRelations                          connection[struct {
		Type  string
		Issue struct {
			Identifier string
			State      state
		}
	}]
}

func closed(kind string) bool {
	return kind == "completed" || kind == "canceled" || kind == "duplicate"
}

func (i issue) ticket() (dashboard.LinearTicket, bool) {
	t := dashboard.LinearTicket{ID: i.Identifier, Title: i.Title, UpdatedAt: i.UpdatedAt, CompletedAt: i.CompletedAt, Status: i.State.Name,
		Completed: i.State.Type == "completed", Labels: []string{}, BlockedBy: []string{}}
	if !i.Labels.complete() || !i.InverseRelations.complete() || i.State.Type == "" || i.UpdatedAt == "" {
		return t, false
	}
	if i.Parent != nil {
		t.ParentID = i.Parent.Identifier
	}
	for _, label := range i.Labels.Nodes {
		t.Labels = append(t.Labels, label.Name)
	}
	for _, rel := range i.InverseRelations.Nodes {
		if rel.Type == "" {
			return t, false
		}
		if rel.Type != "blocks" {
			continue
		}
		if rel.Issue.State.Type == "" || rel.Issue.Identifier == "" {
			return t, false
		}
		if !closed(rel.Issue.State.Type) {
			t.BlockedBy = append(t.BlockedBy, rel.Issue.Identifier)
		}
	}
	return t, true
}

func (r reader) collect(ctx context.Context, key string, now time.Time) (*dashboard.LinearSnapshot, bool) {
	out := &dashboard.LinearSnapshot{Status: "ok", Complete: true, ObservedAt: now.Format(time.RFC3339), Tickets: []dashboard.LinearTicket{}}
	var after *string
	seen := map[string]bool{}
	since := now.Add(-7 * 24 * time.Hour).Format(time.RFC3339)
	for page := 0; page < 16; page++ {
		data, ok := r.page(ctx, key, after, since)
		var result struct {
			Errors []json.RawMessage
			Data   struct{ Issues connection[issue] }
		}
		if !ok || json.Unmarshal(data, &result) != nil || len(result.Errors) > 0 {
			return nil, false
		}
		issues := result.Data.Issues
		if issues.Nodes == nil || len(issues.Nodes) > 20 || len(out.Tickets)+len(issues.Nodes) > dashboard.MaxRecords {
			return nil, false
		}
		for _, node := range issues.Nodes {
			// Null or absent completion times stay missing on legacy observations.
			if node.CompletedAt != "" {
				at, err := time.Parse(time.RFC3339Nano, node.CompletedAt)
				if err != nil || at.After(now) {
					return nil, false
				}
			}
			t, valid := node.ticket()
			if !valid {
				return nil, false
			}
			out.Tickets = append(out.Tickets, t)
		}
		if issues.complete() {
			return out, true
		}
		cursor := issues.PageInfo.EndCursor
		if issues.PageInfo.HasNextPage == nil || cursor == "" || len(cursor) > 1024 || seen[cursor] {
			return nil, false
		}
		seen[cursor] = true
		after = &cursor
	}
	return nil, false
}

func Refresh(ctx context.Context, base dashboard.Snapshot, key string, now time.Time, limit int) (dashboard.Snapshot, error) {
	r := reader{client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, wait: pause}
	return r.refresh(ctx, base, strings.TrimSpace(key), now, limit)
}

func (r reader) refresh(ctx context.Context, base dashboard.Snapshot, key string, now time.Time, limit int) (dashboard.Snapshot, error) {
	previous := dashboard.LinearSnapshot{Tickets: []dashboard.LinearTicket{}}
	if base.Linear != nil {
		previous = *base.Linear
	}
	previous.Complete = false
	previous.Status = "unconfigured"
	base.Linear = &previous
	if key == "" {
		return base, nil
	}
	if base.Synthetic {
		return dashboard.Snapshot{}, errors.New("cannot mix synthetic and Linear data")
	}
	previous.Status = "stale"
	// Check the serialized allowlist too, in case a provider echoes the key.
	encoded, _ := json.Marshal(key)
	containsKey := func(data []byte) bool { return bytes.Contains(data, encoded[1:len(encoded)-1]) }
	old, _ := json.Marshal(base)
	if containsKey(old) {
		return dashboard.Snapshot{}, errors.New("unsafe baseline")
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if next, ok := r.collect(ctx, key, now); ok {
		candidate := base
		candidate.Linear = next
		data, err := json.MarshalIndent(candidate, "", "  ")
		if err == nil && len(data)+1 <= limit && !containsKey(data) && candidate.Validate(now) == nil {
			return candidate, nil
		}
	}
	return base, nil
}
