package linearfeed

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"mission-control/internal/dashboard"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

const key = "fixture-only-auth"

var now = time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

func fixture(t *testing.T) dashboard.Snapshot {
	t.Helper()
	data, err := os.ReadFile("../../fixtures/linear-fleet.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := dashboard.DecodeSnapshot(data)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func response(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestFleetExport(t *testing.T) {
	expected := fixture(t)
	// The older dashboard fixture predates completion timestamps.
	expected.Linear.Tickets[len(expected.Linear.Tickets)-1].CompletedAt = "2026-12-16T09:15:00.123Z"
	base := expected
	base.Linear = nil
	calls := 0
	client := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		calls++
		var payload struct {
			Query     string
			Variables struct {
				After *string
				Since string
			}
		}
		if req.URL.String() != endpoint || req.Method != "POST" || req.Header.Get("Authorization") != key ||
			json.NewDecoder(req.Body).Decode(&payload) != nil || payload.Query != query || !strings.Contains(payload.Query, "identifier title updatedAt completedAt state") || !strings.HasPrefix(query, "query Fleet") || strings.Contains(query, "mutation") || payload.Variables.Since != "2026-12-11T12:00:00Z" {
			t.Fatal("unexpected request")
		}
		if calls == 1 {
			if payload.Variables.After != nil {
				t.Fatal("unexpected cursor")
			}
			return response(200, `{"data":{"issues":{"nodes":[],"pageInfo":{"hasNextPage":true,"endCursor":"next"}}}}`), nil
		}
		if calls != 2 || payload.Variables.After == nil || *payload.Variables.After != "next" {
			t.Fatal("missing cursor")
		}
		data, err := os.ReadFile("testdata/issues.json")
		if err != nil {
			t.Fatal(err)
		}
		return response(200, string(data)), nil
	})}
	got, err := (reader{client, pause}).refresh(context.Background(), base, key, now, 1<<20)
	if err != nil || !reflect.DeepEqual(got, expected) {
		t.Fatal("export differs from Pele fixture")
	}
}

func TestDoneCompletionWire(t *testing.T) {
	data, err := os.ReadFile("testdata/issues.json")
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Replace(string(data), `"name":"Merged"`, `"name":"Done"`, 1)
	const field = `"completedAt":"2026-12-16T09:15:00.123Z",`
	for _, tc := range []struct{ name, replacement, want string }{
		{"recorded", field, "2026-12-16T09:15:00.123Z"},
		{"null", `"completedAt":null,`, ""},
		{"legacy", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
				return response(200, strings.Replace(body, field, tc.replacement, 1)), nil
			})}
			got, err := (reader{client, pause}).refresh(t.Context(), fixture(t), key, now, 1<<20)
			if err != nil || got.Linear == nil || !got.Linear.Complete || got.Linear.Status != "ok" {
				t.Fatal("expected complete fixture")
			}
			wire, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			s, err := dashboard.DecodeSnapshot(wire)
			if err != nil || s.Linear == nil || len(s.Linear.Tickets) == 0 {
				t.Fatal("invalid snapshot round trip")
			}
			done := s.Linear.Tickets[len(s.Linear.Tickets)-1]
			if done.Status != "Done" || !done.Completed || done.CompletedAt != tc.want || done.UpdatedAt != "2026-12-18T12:00:00Z" {
				t.Fatal("completion and update times must remain independent")
			}
		})
	}
}

func TestFailurePreservesObservation(t *testing.T) {
	base := fixture(t)
	for _, tc := range []struct {
		name        string
		code, calls int
		body        string
	}{
		{"rate", 429, 3, key}, {"unavailable", 503, 3, key}, {"internal", 500, 3, key}, {"timeout", 0, 3, ""},
		{"forbidden", 403, 1, key}, {"partial", 200, 1, `{"errors":[{"message":"private"}],"data":{"issues":{"nodes":[],"pageInfo":{"hasNextPage":false}}}}`},
		{"missing", 200, 1, "{}"}, {"oversize", 200, 1, strings.Repeat(" ", maxResponse+1)},
		{"loop", 200, 2, `{"data":{"issues":{"nodes":[],"pageInfo":{"hasNextPage":true,"endCursor":"same"}}}}`},
		{"bad completion", 200, 1, ""}, {"future completion", 200, 1, ""},
		{"nested", 200, 1, ""}, {"echo", 200, 1, ""}, {"credential", 200, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls, waits := 0, 0
			client := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
				calls++
				if tc.code == 0 {
					return nil, context.DeadlineExceeded
				}
				body := tc.body
				if body == "" {
					data, err := os.ReadFile("testdata/issues.json")
					if err != nil {
						t.Fatal(err)
					}
					body = string(data)
					switch tc.name {
					case "bad completion":
						body = strings.Replace(body, "2026-12-16T09:15:00.123Z", "yesterday", 1)
					case "future completion":
						body = strings.Replace(body, "2026-12-16T09:15:00.123Z", "2026-12-19T00:00:00Z", 1)
					case "nested":
						body = strings.Replace(body, `"hasNextPage":false`, `"hasNextPage":true`, 1)
					case "echo":
						body = strings.Replace(body, "Ticket 515", key, 1)
					case "credential":
						body = strings.Replace(body, "Ticket 515", "lin_api_privatefixture", 1)
					}
				}
				resp := response(tc.code, body)
				if tc.code == 429 || tc.code == 503 {
					resp.Header.Set("Retry-After", "2")
				}
				return resp, nil
			})}
			wait := func(_ context.Context, d time.Duration) bool {
				if (tc.code == 429 || tc.code == 503) && d < 2*time.Second {
					t.Fatal("early retry")
				}
				if d < (250 * time.Millisecond << waits) {
					t.Fatal("no backoff")
				}
				waits++
				return true
			}
			got, err := (reader{client, wait}).refresh(context.Background(), base, key, now.Add(time.Hour), 1<<20)
			if err != nil || calls != tc.calls || got.Linear.Status != "stale" || got.Linear.Complete || !base.Linear.Complete ||
				got.GeneratedAt != base.GeneratedAt || got.Linear.ObservedAt != base.Linear.ObservedAt || !reflect.DeepEqual(got.Linear.Tickets, base.Linear.Tickets) {
				t.Fatal("lost observation or wrong retry count", calls)
			}
		})
	}
}

func TestUnconfigured(t *testing.T) {
	base := fixture(t)
	got, err := Refresh(context.Background(), base, " ", now, 1<<20)
	if err != nil || got.Linear.Status != "unconfigured" || got.Linear.Complete || got.Linear.ObservedAt != base.Linear.ObservedAt {
		t.Fatal("wrong fallback")
	}
	if d, ok := retryDelay(now.Add(5*time.Second).Format(http.TimeFormat), now, 0); !ok || d != 5*time.Second {
		t.Fatal("HTTP date")
	}
	if _, ok := retryDelay("9999999999999999", now, 0); ok {
		t.Fatal("excessive cooldown")
	}
}
