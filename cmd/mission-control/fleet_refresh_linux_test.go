//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mission-control/internal/dashboard"
	"mission-control/internal/fleetrefresh"
)

type fleetFixtureReader struct {
	fixture    map[string]json.RawMessage
	now        time.Time
	fail       string
	invalid    bool
	unknown    bool
	incomplete bool
}

func newFleetFixtureReader(t *testing.T, now time.Time) *fleetFixtureReader {
	t.Helper()
	data, err := os.ReadFile("../../internal/fleetrefresh/testdata/github.json")
	if err != nil {
		t.Fatal(err)
	}
	r := &fleetFixtureReader{now: now}
	if err := json.Unmarshal(data, &r.fixture); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *fleetFixtureReader) Get(_ context.Context, route, projection string, dst any) error {
	if projection == "" || r.fail != "" && strings.Contains(route, r.fail) {
		return fmt.Errorf("unavailable")
	}
	parts := strings.SplitN(strings.TrimPrefix(route, "repos/"), "/", 3)
	if len(parts) < 2 || parts[0] != "example" {
		return fmt.Errorf("unexpected route")
	}
	repo := parts[0] + "/" + parts[1]
	suffix := ""
	if len(parts) == 3 {
		suffix = parts[2]
	}
	key := "repository"
	switch {
	case strings.HasPrefix(suffix, "git/ref/heads/"):
		key = "ref"
	case strings.HasPrefix(suffix, "actions/runs?"):
		key = "runs"
	case strings.HasPrefix(suffix, "pulls?state=open"):
		key = "open"
	case strings.HasPrefix(suffix, "pulls?state=closed"):
		key = "closed"
	case strings.HasPrefix(suffix, "pulls/") && strings.Contains(suffix, "/reviews?"):
		key = "reviews"
	case suffix != "":
		return fmt.Errorf("unexpected route")
	}
	raw := string(r.fixture[key])
	raw = strings.NewReplacer("__REPO__", repo, "__HEAD__", strings.Repeat("a", 40),
		"__OBSERVED__", r.now.Add(-time.Minute).UTC().Format(time.RFC3339)).Replace(raw)
	if parts[1] == "beta" && key == "repository" {
		raw = strings.Replace(raw, `"private":false`, `"private":true`, 1)
		raw = strings.Replace(raw, `"visibility":"public"`, `"visibility":"private"`, 1)
	}
	if r.invalid && key == "runs" && parts[1] == "beta" {
		raw = `{}`
	}
	if r.unknown && key == "runs" {
		raw = strings.Replace(raw, `"workflow_id":11`, `"workflow_id":{"future":true}`, 1)
		raw = strings.Replace(raw, `"status":"completed"`, `"status":"future_status"`, 1)
	}
	if r.incomplete && key == "runs" {
		raw = strings.Replace(raw, `"total_count":1`, `"total_count":12`, 1)
	}
	return json.Unmarshal([]byte(raw), dst)
}

func fleetFixtureState(t *testing.T) (string, []byte, []fleetrefresh.Source) {
	t.Helper()
	original, err := os.ReadFile("../../fixtures/fleet-refresh-baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, localSnapshotFile), original, 0o600); err != nil {
		t.Fatal(err)
	}
	sources, err := fleetrefresh.ParseSources([]string{"Gelt=example/alpha", "Brain=example/beta", "Mission Control=example/gamma"})
	if err != nil {
		t.Fatal(err)
	}
	return root, original, sources
}

func TestFleetRefreshAcceptance(t *testing.T) {
	root, original, sources := fleetFixtureState(t)
	now := time.Now().UTC().Truncate(time.Second)
	clock := func() time.Time { return now }
	reader := newFleetFixtureReader(t, now)
	baseline, err := dashboard.DecodeSnapshot(original)
	if err != nil {
		t.Fatal(err)
	}
	store := dashboard.NewStore(baseline, managedSnapshotLoader(root), clock)
	handler := dashboard.NewStoreHandler(store)
	view := func(refresh bool) dashboard.View {
		t.Helper()
		path := "/api/view"
		if refresh {
			now = now.Add(2 * time.Second)
			path += "?refresh=1"
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		var result dashboard.View
		if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &result) != nil {
			t.Fatal("invalid dashboard view")
		}
		return result
	}
	assertActive := func(want []byte) {
		t.Helper()
		got, err := readManagedSnapshot(root, localSnapshotFile)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatal("active snapshot changed unexpectedly")
		}
	}
	first := view(false)
	if !first.Stale || first.Snapshot.GeneratedAt != "2026-12-08T23:48:46Z" {
		t.Fatal("old data must be stale")
	}
	reread := view(true)
	if !reread.Stale || reread.Snapshot.GeneratedAt != first.Snapshot.GeneratedAt || reread.LastGoodAt == first.LastGoodAt {
		t.Fatal("reread must change read time without changing generation")
	}
	if err := collectFleetSnapshot(context.Background(), root, sources, reader, clock, io.Discard, nil); err != nil {
		t.Fatal(err)
	}
	assertActive(original)
	if err := collectFleetSnapshot(context.Background(), root, sources, reader, clock, nil, func([]byte) (bool, error) { return false, nil }); err == nil {
		t.Fatal("unreviewed candidate accepted")
	}
	assertActive(original)
	reader.fail = "repos/example/beta/actions/"
	if err := collectFleetSnapshot(context.Background(), root, sources, reader, clock, nil, func([]byte) (bool, error) { t.Fatal("review after failed source"); return false, nil }); err == nil {
		t.Fatal("failed source accepted")
	}
	assertActive(original)
	reader.fail = ""
	reader.invalid = true
	if err := collectFleetSnapshot(context.Background(), root, sources, reader, clock, io.Discard, nil); err == nil {
		t.Fatal("partial response accepted")
	}
	assertActive(original)
	reader.invalid = false
	var reviewed []byte
	if err := collectFleetSnapshot(context.Background(), root, sources, reader, clock, nil, func(data []byte) (bool, error) {
		reviewed = append([]byte(nil), data...)
		return true, nil
	}); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(reviewed, []byte("Unused provider text")) || bytes.Contains(reviewed, []byte("synthetic-reviewer")) ||
		bytes.Contains(reviewed, []byte("github.com/example/beta")) {
		t.Fatal("unused or private provider data escaped")
	}
	if !bytes.Contains(reviewed, []byte("https://github.com/example/alpha/pull/7")) {
		t.Fatal("public provenance missing")
	}
	assertActive(reviewed)
	previous, err := readManagedSnapshot(root, localPreviousFile)
	if err != nil || !bytes.Equal(previous, original) {
		t.Fatal("rollback checkpoint missing")
	}
	updated := view(true)
	if updated.Stale || updated.Snapshot.GeneratedAt == first.Snapshot.GeneratedAt || len(updated.Snapshot.Projects) != 4 {
		t.Fatal("valid replacement was not read")
	}
	var paper bool
	for _, p := range updated.Snapshot.Tasks {
		if p.ProjectID == "paper" && p.UpdatedAt == "2026-12-08T23:48:46Z" {
			paper = true
		}
	}
	if !paper {
		t.Fatal("existing PaperDesk projection changed")
	}
	reader.fail = "repos/example/beta/pulls"
	if err := collectFleetSnapshot(context.Background(), root, sources, reader, clock, nil, func([]byte) (bool, error) { return true, nil }); err == nil {
		t.Fatal("failed replacement accepted")
	}
	assertActive(reviewed)
	failedReread := view(true)
	if failedReread.Snapshot.GeneratedAt != updated.Snapshot.GeneratedAt {
		t.Fatal("failed collection changed generation")
	}
	if err := rollbackSnapshot(root); err != nil {
		t.Fatal(err)
	}
	assertActive(original)
}

func TestFleetRefreshUnknownFieldsAndReviewRace(t *testing.T) {
	root, original, sources := fleetFixtureState(t)
	now := time.Now().UTC().Truncate(time.Second)
	reader := newFleetFixtureReader(t, now)
	reader.unknown = true
	clock := func() time.Time { return now }
	var preview bytes.Buffer
	if err := collectFleetSnapshot(context.Background(), root, sources, reader, clock, &preview, nil); err != nil {
		t.Fatal(err)
	}
	candidate, err := dashboard.DecodeSnapshot(preview.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range candidate.Evidence {
		if e.Kind == "ci" && e.ProjectID != "paper" && e.Status != "unknown" {
			t.Fatal("unknown provider fields became a status")
		}
	}
	reader.unknown = false
	reader.incomplete = true
	preview.Reset()
	if err := collectFleetSnapshot(context.Background(), root, sources, reader, clock, &preview, nil); err != nil {
		t.Fatal(err)
	}
	candidate, err = dashboard.DecodeSnapshot(preview.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	coverage := 0
	for _, e := range candidate.Evidence {
		if e.Name == "CI coverage incomplete" && e.Status == "unknown" {
			coverage++
		}
	}
	if coverage != 3 {
		t.Fatal("bounded CI coverage was treated as complete")
	}
	reader.incomplete = false
	other := bytes.Replace(original, []byte("Sanitized status"), []byte("Updated status"), 1)
	err = collectFleetSnapshot(context.Background(), root, sources, reader, clock, nil, func([]byte) (bool, error) {
		if err := replaceSnapshot(root, other); err != nil {
			t.Fatal(err)
		}
		return true, nil
	})
	if err == nil {
		t.Fatal("concurrent replacement was overwritten")
	}
	current, err := readManagedSnapshot(root, localSnapshotFile)
	if err != nil || !bytes.Equal(current, other) {
		t.Fatal("concurrent change was not preserved")
	}
}

func collectFleetSnapshot(ctx context.Context, root string, sources []fleetrefresh.Source, reader fleetrefresh.Reader,
	clock func() time.Time, preview io.Writer, review func([]byte) (bool, error)) error {
	return collectSnapshot(ctx, root, func(ctx context.Context, baseline dashboard.Snapshot) (dashboard.Snapshot, error) {
		return fleetrefresh.Build(ctx, baseline, sources, reader, clock)
	}, preview, review)
}

func TestLinearRefreshWithoutKey(t *testing.T) {
	t.Setenv("LINEAR_API_KEY", "")
	root, original, _ := fleetFixtureState(t)
	var preview bytes.Buffer
	if err := collectSnapshot(context.Background(), root, refreshLinear, &preview, nil); err != nil {
		t.Fatal(err)
	}
	candidate, err := dashboard.DecodeSnapshot(preview.Bytes())
	if err != nil || candidate.Linear == nil || candidate.Linear.Status != "unconfigured" || candidate.Linear.Complete || candidate.Linear.ObservedAt != "" || len(candidate.Linear.Tickets) != 0 {
		t.Fatal("missing unconfigured view")
	}
	active, err := readManagedSnapshot(root, localSnapshotFile)
	if err != nil || !bytes.Equal(active, original) {
		t.Fatal("preview changed active snapshot")
	}
}
