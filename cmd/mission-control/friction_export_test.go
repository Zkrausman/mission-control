package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestFrictionCSVPrefixes(t *testing.T) {
	for _, s := range []string{"=1+1", "+1", "-1", "@note", "\titem", "\ritem"} {
		if got := frictionCSVCell(s); got != "'"+s {
			t.Errorf("prefix for %q: %q", s, got)
		}
	}
	if frictionCSVCell("normal") != "normal" || frictionCSVCell("") != "" {
		t.Fatal("ordinary cells changed")
	}
}

func TestFrictionSearchAndExport(t *testing.T) {
	state := privateFrictionTestDir(t)
	var lines strings.Builder
	now := time.Now().UTC()
	const literal = "Sam's 50%_note"
	for i := 1; i <= 1003; i++ {
		days := 13
		if i == 1 {
			days = 15
		}
		raw := syntheticFrictionJSONL(fmt.Sprintf("fr-%08x", i), now.Add(-time.Duration(days)*24*time.Hour).Format(time.RFC3339Nano))
		switch i {
		case 1:
			raw = strings.Replace(raw, "Fixture fr-00000001", "=1+1", 1)
			raw = strings.Replace(raw, "Synthetic only", literal, 1)
			raw = strings.Replace(raw, "Retry separately", "", 1)
			raw = strings.TrimSuffix(raw, "}") + `,"meta":{"ignored":"private fixture"}}`
		case 2:
			raw = strings.Replace(raw, "Synthetic only", "Sam's 50XXnote", 1)
		}
		lines.WriteString(raw + "\n")
	}
	source := writeFrictionFixture(t, privateFrictionTestDir(t), "reports.jsonl", lines.String())
	sidecar := writeFrictionFixture(t, state, frictionDispositionFileName, `{"version":1,"dispositions":[{"report_id":"fr-00000003","disposition":"no_action_needed"}]}`)
	if _, err := migrateFrictionSQLite(state, source, sidecar, false); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(frictionSQLitePath(state))
	if err != nil {
		t.Fatal(err)
	}
	store, err := openFrictionSQLite(state, true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.close()
	const authority = "dashboard.example.ts.net:8443"
	handler := frictionInboxHandlerWithReader(http.NotFoundHandler(), []string{authority}, "owner@example.test", store.readView)
	request := func(query, method string, owner bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, frictionReportsRoute+"?"+query, nil)
		req.Host = authority
		req.RemoteAddr = "127.0.0.1:1000"
		if owner {
			req.Header.Set("Tailscale-User-Login", "owner@example.test")
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != want || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s: %d, headers %v", query, rec.Code, rec.Header())
		}
		if strings.Contains(rec.Body.String(), "private fixture") {
			t.Fatal("exported metadata")
		}
		if want == 200 && strings.Contains(query, "format=") && !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment;") {
			t.Fatal("missing attachment header")
		}
		return rec
	}
	read := func(q string, want int) frictionInboxView {
		t.Helper()
		var got frictionInboxView
		rec := request(q, "GET", true, 200)
		if json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.State == "unavailable" || got.Count != want || len(got.Reports) != want {
			t.Fatalf("%s: state=%s count=%d want=%d", q, got.State, got.Count, want)
		}
		return got
	}
	first := read("", 50)
	if !first.HasMore || first.NextCursor == "" {
		t.Fatal("missing next page")
	}
	if read("offset=50&limit=1", 1).Reports[0].ID != read("cursor="+first.NextCursor+"&limit=1", 1).Reports[0].ID {
		t.Fatal("inconsistent paging")
	}
	read("limit=99999", 200)
	read("offset=1002", 0)
	read("status=no_action_needed", 1)
	read("age=active&severity=hard_blocker", 0)
	read("age=stale&severity=workaround", 0)
	read("age=active&q=fr-00000002", 1)
	read("age=stale&q=fr-00000002", 0)
	q := "repo=synthetic&q=" + url.QueryEscape(literal)
	if read(q+"&age=stale&severity=hard_blocker&status=open", 1).Reports[0].ID != "fr-00000001" {
		t.Fatal("wrong literal match")
	}
	read(q+"&age=active", 0)
	read("repo=Other", 0)
	read("status=triage&view=all&q=fr-00000003", 0)
	read("repo=synthetic&severity=workaround&limit=3&offset=1", 3)
	read("q=fr-00000001&format=json&offset=1", 0)
	if read("format=json&limit=2", 2).NextCursor == "" {
		t.Fatal("limited export missing continuation")
	}
	legacy := frictionInboxHandler(http.NotFoundHandler(), source, sidecar, []string{authority}, "owner@example.test")
	sqliteHandler := handler
	handler = legacy
	read("view=triage&workaround=present", 50)
	read(q+"&age=stale", 1)
	read("format=json", 1000)
	// Both running server paths use the same 50-row default, even on JSONL.
	legacyDir := privateFrictionTestDir(t)
	direct := frictionInboxReaderForCurrentLocalState(legacyDir, source, sidecar)
	managed, closeReader, _, _, err := frictionInboxReaderForLocalState(legacyDir, source, sidecar)
	if err != nil {
		t.Fatal(err)
	}
	defer closeReader()
	for _, reader := range []func(string, frictionCursor, frictionInboxFilter) frictionInboxView{direct, managed} {
		handler = frictionInboxHandlerWithReader(http.NotFoundHandler(), []string{authority}, "owner@example.test", reader)
		page := read("view=all&workaround=present", 50)
		if !page.HasMore || page.NextCursor == "" {
			t.Fatal("missing legacy continuation")
		}
		read("view=all&workaround=present&cursor="+page.NextCursor, 50)
	}
	handler = sqliteHandler
	read("q="+url.QueryEscape(strings.Repeat("é", 128)), 0)
	for _, bad := range []string{"q=" + strings.Repeat("a", 129), "age=old", "limit=0", "offset=-1", "status=unspecified", "severity=other", "q=a&q=b", "format=xml", "q=%zz", "offset=1&cursor=" + first.NextCursor} {
		request(bad, "GET", true, 400)
	}
	for _, format := range []string{"csv", "json"} {
		request("format="+format, "GET", false, 403)
		request("format="+format, "POST", true, 405)
	}
	if got := read("format=json&limit=9999", 1000); !got.HasMore {
		t.Fatal("missing export cap")
	}
	if got := read(q+"&format=json", 1); got.Reports[0].Title != "=1+1" {
		t.Fatal("JSON changed text")
	}
	for _, tc := range []struct {
		query string
		count int
	}{{"format=csv", 1000}, {q + "&format=csv", 1}} {
		rec := request(tc.query, "GET", true, 200)
		rows, err := csv.NewReader(rec.Body).ReadAll()
		if err != nil || len(rows) != tc.count+1 {
			t.Fatalf("csv %d: %v", len(rows), err)
		}
		if tc.count == 1 && (rows[1][4] != "'=1+1" || rows[1][6] != literal) {
			t.Fatal("CSV text changed")
		}
	}
	after, err := os.ReadFile(frictionSQLitePath(state))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("read changed database")
	}
}
