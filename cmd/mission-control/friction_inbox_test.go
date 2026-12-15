package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"mission-control/internal/dashboard"
)

const syntheticFrictionRecord = `{"id":"fr-1234abcd","created_at":"2026-12-14T16:30:00Z","status":"open","service":"Mission Control","title":"Refresh fails","intent":"Check report inbox","details":"token=top-secret AWS_SECRET_ACCESS_KEY=aws-value tskey-auth-0123456789abcdef Authorization: Bearer sample-bearer-value-2026 Proxy-Authorization: Basic c2FtcGxlLWJhc2ljLWNlcnQ= path=/home/alice/private/work.txt alice@example.test https://example.test/path?token=secret-value","workaround":"Retry once","meta":{"cwd":"/private/worktree","thread_id":"thread-private","commit":"deadbeef","mem_avail_gib":7.5}}`

func TestReadFrictionInboxStatesAndRedaction(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "fleet-feedback", "reports.jsonl")
	if got := readFrictionInbox(path); got.State != "empty" || len(got.Reports) != 0 {
		t.Fatalf("missing inbox = %#v", got)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	data := syntheticFrictionRecord + "\n{broken json}\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	got := readFrictionInbox(path)
	if got.State != "partial" || got.Count != 1 || got.Skipped != 1 || len(got.Reports) != 1 {
		t.Fatalf("parsed inbox = %#v", got)
	}
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	body := string(encoded)
	for _, forbidden := range []string{"top-secret", "secret-value", "aws-value", "0123456789abcdef", "sample-bearer-value-2026", "c2FtcGxlLWJhc2ljLWNlcnQ=", "/home/alice", "alice@example.test", "private/worktree", "thread-private", "deadbeef", "mem_avail_gib", "token=", "https://"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("response leaked %q: %s", forbidden, body)
		}
	}
	for _, expected := range []string{"Refresh fails", "Check report inbox", "Retry once", "[redacted credential]", "[local path omitted]", "[address omitted]", "[link omitted]"} {
		if !strings.Contains(body, expected) {
			t.Errorf("response omitted %q: %s", expected, body)
		}
	}
}

func TestDecodeFrictionInboxCapsVisibleReports(t *testing.T) {
	var lines strings.Builder
	for i := 0; i < frictionReportsMaxItems+1; i++ {
		if i > 0 {
			lines.WriteByte('\n')
		}
		id := fmt.Sprintf("fr-%08x", i)
		lines.WriteString(`{"id":"` + id + `","created_at":"2026-12-14T16:30:00Z","status":"open","service":"Other","title":"Synthetic","intent":"Test","details":"Fixture"}`)
	}
	got := decodeFrictionInbox([]byte(lines.String()))
	if got.State != "partial" || got.Count != frictionReportsMaxItems || got.Omitted != 1 || got.Skipped != 0 {
		t.Fatalf("bounded inbox = %#v", got)
	}
}

func TestReadFrictionInboxBoundsAndSymlinks(t *testing.T) {
	root := t.TempDir()
	oversized := filepath.Join(root, "large.jsonl")
	if err := os.WriteFile(oversized, []byte(strings.Repeat("x", frictionReportsMaxBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readFrictionInbox(oversized); got.State != "unavailable" || len(got.Reports) != 0 {
		t.Fatalf("oversized inbox = %#v", got)
	}

	target := filepath.Join(root, "target.jsonl")
	if err := os.WriteFile(target, []byte(syntheticFrictionRecord+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "linked.jsonl")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if got := readFrictionInbox(link); got.State != "unavailable" || len(got.Reports) != 0 {
		t.Fatalf("symlink inbox = %#v", got)
	}
}

func TestSanitizeFrictionTextKeepsEllipsisInsideRuneLimit(t *testing.T) {
	got := sanitizeFrictionText(strings.Repeat("🙂", frictionFieldMaxRunes+10), frictionFieldMaxRunes)
	if count := utf8.RuneCountInString(got); count != frictionFieldMaxRunes {
		t.Fatalf("truncated field has %d runes, want %d", count, frictionFieldMaxRunes)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("truncated field missing final ellipsis")
	}
}

func TestBoundedBufferCapsWritesWithoutPromotedReadFrom(t *testing.T) {
	buffer := &boundedBuffer{limit: 4}
	if _, ok := any(buffer).(io.ReaderFrom); ok {
		t.Fatal("bounded buffer unexpectedly exposes ReaderFrom")
	}
	n, err := buffer.Write([]byte("12345"))
	if err == nil || n != 0 || !buffer.overflow || len(buffer.Bytes()) > buffer.limit {
		t.Fatalf("oversized write n=%d err=%v overflow=%t bytes=%d", n, err, buffer.overflow, len(buffer.Bytes()))
	}
}

func TestFrictionInboxRequiresExactOwnerThroughConfiguredLoopbackProxy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reports.jsonl")
	if err := os.WriteFile(path, []byte(syntheticFrictionRecord+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	calledNext := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calledNext++
		http.NotFound(w, r)
	})
	handler := frictionInboxHandler(next, path, []string{"dashboard.example.ts.net:8443"}, "owner@example.test")

	request := func(host, remote, owner string, duplicate bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "http://"+host+frictionReportsRoute, nil)
		req.Host = host
		req.RemoteAddr = remote
		if owner != "" {
			req.Header.Add("Tailscale-User-Login", owner)
		}
		if duplicate {
			req.Header.Add("Tailscale-User-Login", owner)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	allowed := request("dashboard.example.ts.net:8443", "127.0.0.1:9000", "owner@example.test", false)
	if allowed.Code != http.StatusOK || !strings.Contains(allowed.Body.String(), `"state":"ready"`) || allowed.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("owner proxy response = %d %q", allowed.Code, allowed.Body.String())
	}

	for name, rec := range map[string]*httptest.ResponseRecorder{
		"direct loopback host": request("127.0.0.1:8080", "127.0.0.1:9000", "owner@example.test", false),
		"wrong proxy host":     request("other.example.ts.net:8443", "127.0.0.1:9000", "owner@example.test", false),
		"non-Tailscale proxy":  request("dashboard.example.com:8443", "127.0.0.1:9000", "owner@example.test", false),
		"non-loopback peer":    request("dashboard.example.ts.net:8443", "192.0.2.5:9000", "owner@example.test", false),
		"wrong owner":          request("dashboard.example.ts.net:8443", "127.0.0.1:9000", "other@example.test", false),
		"missing identity":     request("dashboard.example.ts.net:8443", "127.0.0.1:9000", "", false),
		"duplicate identity":   request("dashboard.example.ts.net:8443", "127.0.0.1:9000", "owner@example.test", true),
	} {
		if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "Refresh fails") {
			t.Errorf("%s = %d %q", name, rec.Code, rec.Body.String())
		}
	}
	if calledNext != 0 {
		t.Fatalf("friction route fell through %d times", calledNext)
	}

	noOwner := frictionInboxHandler(next, path, []string{"dashboard.example.ts.net:8443"}, "")
	req := httptest.NewRequest(http.MethodGet, "http://dashboard.example.ts.net:8443"+frictionReportsRoute, nil)
	req.Host = "dashboard.example.ts.net:8443"
	req.RemoteAddr = "127.0.0.1:9000"
	req.Header.Set("Tailscale-User-Login", "owner@example.test")
	rec := httptest.NewRecorder()
	noOwner.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "Refresh fails") {
		t.Fatalf("missing owner profile response = %d %q", rec.Code, rec.Body.String())
	}
}

func TestFrictionInboxDoesNotReadForUnsupportedMethodOrQuery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.jsonl")
	handler := frictionInboxHandler(http.NotFoundHandler(), path, []string{"dashboard.example.ts.net:8443"}, "owner@example.test")
	for _, tc := range []struct {
		method string
		query  string
		want   int
	}{{http.MethodPost, "", http.StatusMethodNotAllowed}, {http.MethodGet, "?download=1", http.StatusBadRequest}} {
		req := httptest.NewRequest(tc.method, "http://dashboard.example.ts.net:8443"+frictionReportsRoute+tc.query, nil)
		req.Host = "dashboard.example.ts.net:8443"
		req.RemoteAddr = "127.0.0.1:9000"
		req.Header.Set("Tailscale-User-Login", "owner@example.test")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s%s = %d, want %d", tc.method, tc.query, rec.Code, tc.want)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("unsupported request created report file; stat error=%v", err)
	}
}

func TestFrictionInboxComposedDashboardEndpoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reports.jsonl")
	if err := os.WriteFile(path, []byte(syntheticFrictionRecord+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	authority := "dashboard.example.ts.net:8443"
	listener, server, err := newDashboardServerWithLoader(func() (dashboard.Snapshot, error) {
		return dashboard.Snapshot{}, nil
	}, "127.0.0.1:0", false, []string{authority})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	server.Handler = knowledgeUsageHandler(server.Handler, "", []string{authority})
	server.Handler = deliveryEvidenceHandler(server.Handler, "", []string{authority})
	server.Handler = frictionInboxHandler(server.Handler, path, []string{authority}, "owner@example.test")
	req := httptest.NewRequest(http.MethodGet, "https://"+authority+frictionReportsRoute, nil)
	req.Host = authority
	req.RemoteAddr = "127.0.0.1:9000"
	req.Header.Set("Tailscale-User-Login", "owner@example.test")
	rec := httptest.NewRecorder()
	server.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"title":"Refresh fails"`) || strings.Contains(rec.Body.String(), "thread-private") {
		t.Fatalf("composed endpoint = %d %q", rec.Code, rec.Body.String())
	}
}

func TestParseTailscaleOwnerLogin(t *testing.T) {
	for name, input := range map[string]string{
		"numeric user id": `{"Self":{"UserID":101},"User":{"101":{"LoginName":"owner@example.test"}}}`,
		"string user id":  `{"Self":{"UserID":"101"},"User":{"101":{"LoginName":"owner@example.test"}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if got := parseTailscaleOwnerLogin([]byte(input)); got != "owner@example.test" {
				t.Fatalf("owner login = %q", got)
			}
		})
	}
	for name, input := range map[string]string{
		"malformed":     `{`,
		"missing user":  `{"Self":{"UserID":101},"User":{}}`,
		"missing login": `{"Self":{"UserID":101},"User":{"101":{"LoginName":" "}}}`,
		"zero user id":  `{"Self":{"UserID":0},"User":{"0":{"LoginName":"owner@example.test"}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if got := parseTailscaleOwnerLogin([]byte(input)); got != "" {
				t.Fatalf("invalid owner profile returned %q", got)
			}
		})
	}
}
