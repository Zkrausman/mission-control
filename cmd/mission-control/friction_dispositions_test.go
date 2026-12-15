package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func privateFrictionTestDir(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Chmod(root, 0o700); err != nil {
		t.Fatal(err)
	}
	return root
}

func syntheticFrictionJSONL(id, createdAt string) string {
	return fmt.Sprintf(`{"id":%q,"created_at":%q,"status":"open","service":"Synthetic","title":"Fixture %s","intent":"Test disposition joins","details":"Synthetic only","workaround":"Retry separately"}`,
		id, createdAt, id)
}

func TestFrictionInboxFiltersBeforePresentationCapAndPaginatesHistory(t *testing.T) {
	root := privateFrictionTestDir(t)
	reportsPath := filepath.Join(root, "reports.jsonl")
	dispositionsPath := filepath.Join(root, frictionDispositionFileName)
	var source strings.Builder
	dispositions := make(map[string]frictionDisposition, 100)
	for i := 1; i <= 100; i++ {
		id := fmt.Sprintf("fr-%08x", i)
		if i > 1 {
			source.WriteByte('\n')
		}
		source.WriteString(syntheticFrictionJSONL(id, "2026-12-14T16:30:00Z"))
		dispositions[id] = frictionDisposition{ReportID: id, Disposition: "tracked_in_linear", Reference: "FLEET-999999", Verified: true}
	}
	olderID := "fr-000000ff"
	source.WriteByte('\n')
	source.WriteString(syntheticFrictionJSONL(olderID, "2026-12-14T15:30:00Z"))
	if err := os.WriteFile(reportsPath, []byte(source.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeFrictionDispositionFile(root, dispositions); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(reportsPath)
	if err != nil {
		t.Fatal(err)
	}

	triage := readFrictionInboxView(reportsPath, dispositionsPath, "triage", frictionCursor{})
	if triage.State != "ready" || triage.View != "triage" || triage.Count != 1 || triage.Reports[0].ID != olderID || triage.Reports[0].Disposition != "" || triage.HasMore {
		t.Fatalf("triage view failed to filter before the cap: state=%s count=%d more=%t first=%+v", triage.State, triage.Count, triage.HasMore, triage.Reports)
	}

	history := readFrictionInboxView(reportsPath, dispositionsPath, "all", frictionCursor{})
	if history.Count != frictionReportsMaxItems || !history.HasMore || history.NextCursor == "" {
		t.Fatalf("first history page = count %d, has_more=%t", history.Count, history.HasMore)
	}
	for _, report := range history.Reports {
		if report.Disposition != "tracked_in_linear" || report.Status != "open" {
			t.Fatalf("tracked open issue lost its separate disposition: %+v", report)
		}
	}
	cursor, err := decodeFrictionCursor(history.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	lastPage := readFrictionInboxView(reportsPath, dispositionsPath, "all", cursor)
	if lastPage.Count != 1 || lastPage.Reports[0].ID != olderID || lastPage.Reports[0].Disposition != "" || lastPage.HasMore {
		t.Fatalf("last history page = %+v", lastPage)
	}
	if again := readFrictionInboxView(reportsPath, dispositionsPath, "triage", frictionCursor{}); again.Count != 1 || again.Reports[0].ID != olderID {
		t.Fatalf("repeat join changed triage result: %+v", again)
	}
	after, err := os.ReadFile(reportsPath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("read-only join changed append-only source: err=%v", err)
	}
}

func TestFrictionInboxKeepsUnknownVisibleAndPartialOnCorruptOrTruncatedSources(t *testing.T) {
	root := privateFrictionTestDir(t)
	reportsPath := filepath.Join(root, "reports.jsonl")
	dispositionsPath := filepath.Join(root, frictionDispositionFileName)
	if err := os.WriteFile(reportsPath, []byte(syntheticFrictionJSONL("fr-00000001", "2026-12-14T16:30:00Z")), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := readFrictionInboxView(reportsPath, dispositionsPath, "triage", frictionCursor{})
	if missing.State != "ready" || missing.DispositionsState != "empty" || missing.Count != 1 || missing.Reports[0].Disposition != "" {
		t.Fatalf("missing disposition hid an unknown report: %+v", missing)
	}
	if err := os.WriteFile(dispositionsPath, []byte(`{"broken":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	corrupt := readFrictionInboxView(reportsPath, dispositionsPath, "triage", frictionCursor{})
	if corrupt.State != "partial" || corrupt.DispositionsState != "unavailable" || corrupt.Count != 1 || corrupt.Reports[0].Disposition != "" {
		t.Fatalf("corrupt disposition store implied triage completion: %+v", corrupt)
	}
	if err := os.Remove(dispositionsPath); err != nil {
		t.Fatal(err)
	}

	var source strings.Builder
	dispositions := make(map[string]frictionDisposition, frictionReportsMaxLines)
	for i := 0; i <= frictionReportsMaxLines; i++ {
		if i > 0 {
			source.WriteByte('\n')
		}
		id := fmt.Sprintf("fr-%08x", i+1000)
		source.WriteString(syntheticFrictionJSONL(id, "2026-12-14T16:30:00Z"))
		if i > 0 {
			dispositions[id] = frictionDisposition{ReportID: id, Disposition: "no_action_needed"}
		}
	}
	if err := os.WriteFile(reportsPath, []byte(source.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeFrictionDispositionFile(root, dispositions); err != nil {
		t.Fatal(err)
	}
	truncated := readFrictionInboxView(reportsPath, dispositionsPath, "triage", frictionCursor{})
	if truncated.State != "partial" || truncated.Count != 0 || truncated.Omitted == 0 || truncated.DispositionsState != "ready" {
		t.Fatalf("truncated source looked caught up: %+v", truncated)
	}
}

func TestFrictionDispositionImportDryRunIdempotenceAndConflict(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	inputPath := filepath.Join(privateFrictionTestDir(t), "vetted-dispositions.json")
	data := `{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"tracked_in_linear","reference":"FLEET-999999","verified":true},{"report_id":"fr-00000002","disposition":"no_action_needed"}]}`
	if err := os.WriteFile(inputPath, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	summary, err := importFrictionDispositions(stateDir, inputPath, true)
	if err != nil || summary.Added != 2 || summary.Unchanged != 0 {
		t.Fatalf("dry-run summary=%+v err=%v", summary, err)
	}
	storePath := filepath.Join(stateDir, frictionDispositionFileName)
	if _, err := os.Stat(storePath); !os.IsNotExist(err) {
		t.Fatalf("dry-run wrote the store: %v", err)
	}
	summary, err = importFrictionDispositions(stateDir, inputPath, false)
	if err != nil || summary.Added != 2 || summary.Unchanged != 0 {
		t.Fatalf("import summary=%+v err=%v", summary, err)
	}
	before, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatal(err)
	}
	summary, err = importFrictionDispositions(stateDir, inputPath, false)
	if err != nil || summary.Added != 0 || summary.Unchanged != 2 {
		t.Fatalf("repeat import summary=%+v err=%v", summary, err)
	}
	after, err := os.ReadFile(storePath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("idempotent import changed store: err=%v", err)
	}
	conflictPath := filepath.Join(privateFrictionTestDir(t), "conflicting-dispositions.json")
	conflict := `{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"duplicate"}]}`
	if err := os.WriteFile(conflictPath, []byte(conflict), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := importFrictionDispositions(stateDir, conflictPath, false); err == nil {
		t.Fatal("conflicting import unexpectedly succeeded")
	}
	final, err := os.ReadFile(storePath)
	if err != nil || !bytes.Equal(before, final) {
		t.Fatalf("conflicting import changed store: err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(stateDir, "reports.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("import consulted or created raw reports file: %v", err)
	}
}

func TestFrictionDispositionImportValidatesMergedCapacityForPreviewAndApply(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	inputDir := privateFrictionTestDir(t)
	storePath := filepath.Join(stateDir, frictionDispositionFileName)
	current := make(map[string]frictionDisposition, frictionDispositionsMaxItems)
	for i := 1; i <= frictionDispositionsMaxItems; i++ {
		id := fmt.Sprintf("fr-%08x", i)
		current[id] = frictionDisposition{ReportID: id, Disposition: "no_action_needed"}
	}
	if err := writeFrictionDispositionFile(stateDir, current); err != nil {
		t.Fatalf("write near-limit current ledger: %v", err)
	}
	before, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatal(err)
	}
	nextID := fmt.Sprintf("fr-%08x", frictionDispositionsMaxItems+1)
	incoming := map[string]frictionDisposition{
		nextID: {ReportID: nextID, Disposition: "no_action_needed"},
	}
	incomingData, err := encodeFrictionDispositionFile(incoming)
	if err != nil {
		t.Fatal(err)
	}
	inputPath := filepath.Join(inputDir, "vetted-dispositions.json")
	if err := os.WriteFile(inputPath, incomingData, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := decodeFrictionDispositionFile(incomingData); err != nil {
		t.Fatalf("incoming ledger should be individually valid: %v", err)
	}

	for _, dryRun := range []bool{true, false} {
		if _, err := importFrictionDispositions(stateDir, inputPath, dryRun); err == nil {
			t.Fatalf("import dryRun=%t accepted merged ledger over the %d-record limit", dryRun, frictionDispositionsMaxItems)
		}
		after, err := os.ReadFile(storePath)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("rejected import dryRun=%t changed the original ledger: %v", dryRun, err)
		}
	}
}

func TestFrictionDispositionImportVerifiedTrackedToResolvedTransition(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	storePath := filepath.Join(stateDir, frictionDispositionFileName)
	initial := map[string]frictionDisposition{
		"fr-00000001": {ReportID: "fr-00000001", Disposition: "tracked_in_linear", Reference: "FLEET-321", Verified: true},
		"fr-00000002": {ReportID: "fr-00000002", Disposition: "no_action_needed"},
	}
	if err := writeFrictionDispositionFile(stateDir, initial); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatal(err)
	}
	writeImport := func(name, data string) string {
		t.Helper()
		path := filepath.Join(privateFrictionTestDir(t), name)
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	mergedFix := "0123456789abcdef0123456789abcdef01234567"
	transition := `{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"resolved","reference":"` + mergedFix + `","verified":true},{"report_id":"fr-00000003","disposition":"no_action_needed"}]}`
	transitionPath := writeImport("resolved.json", transition)
	preview, err := importFrictionDispositions(stateDir, transitionPath, true)
	if err != nil || preview.Added != 1 || preview.Updated != 1 || preview.Unchanged != 0 {
		t.Fatalf("transition preview=%+v err=%v", preview, err)
	}
	unchanged, err := os.ReadFile(storePath)
	if err != nil || !bytes.Equal(before, unchanged) {
		t.Fatalf("transition preview changed sidecar: %v", err)
	}
	unverifiedPath := writeImport("unverified.json", `{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"resolved","reference":"`+mergedFix+`"}]}`)
	if _, err := importFrictionDispositions(stateDir, unverifiedPath, false); err == nil {
		t.Fatal("unverified tracked-to-resolved transition unexpectedly succeeded")
	}
	unrelatedPath := writeImport("unrelated.json", `{"version":1,"dispositions":[{"report_id":"fr-00000002","disposition":"resolved","reference":"`+mergedFix+`","verified":true}]}`)
	if _, err := importFrictionDispositions(stateDir, unrelatedPath, false); err == nil {
		t.Fatal("unrelated no-action-to-resolved change unexpectedly succeeded")
	}
	unchanged, err = os.ReadFile(storePath)
	if err != nil || !bytes.Equal(before, unchanged) {
		t.Fatalf("rejected transition changed sidecar: %v", err)
	}
	updated, err := importFrictionDispositions(stateDir, transitionPath, false)
	if err != nil || updated.Added != 1 || updated.Updated != 1 || updated.Unchanged != 0 {
		t.Fatalf("transition import=%+v err=%v", updated, err)
	}
	storeData, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatal(err)
	}
	_, records, err := decodeFrictionDispositionFile(storeData)
	if err != nil || records["fr-00000001"].Disposition != "resolved" || records["fr-00000001"].Reference != mergedFix || records["fr-00000002"].Disposition != "no_action_needed" || records["fr-00000003"].Disposition != "no_action_needed" {
		t.Fatalf("transition did not preserve/update expected records: records=%+v err=%v", records, err)
	}
	repeated, err := importFrictionDispositions(stateDir, transitionPath, false)
	if err != nil || repeated.Added != 0 || repeated.Updated != 0 || repeated.Unchanged != 2 {
		t.Fatalf("repeat transition=%+v err=%v", repeated, err)
	}
	repeatedData, err := os.ReadFile(storePath)
	if err != nil || !bytes.Equal(storeData, repeatedData) {
		t.Fatalf("idempotent resolved import rewrote sidecar: %v", err)
	}
}

func TestFrictionDispositionImportRejectsInvalidRecordsWithoutWriting(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	inputPath := filepath.Join(privateFrictionTestDir(t), "invalid-dispositions.json")
	invalid := `{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"resolved","reference":"FLEET-999999","verified":true}]}`
	if err := os.WriteFile(inputPath, []byte(invalid), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := importFrictionDispositions(stateDir, inputPath, false); err == nil {
		t.Fatal("invalid resolved reference unexpectedly imported")
	}
	if _, err := os.Stat(filepath.Join(stateDir, frictionDispositionFileName)); !os.IsNotExist(err) {
		t.Fatalf("invalid import wrote the store: %v", err)
	}
	if _, _, err := decodeFrictionDispositionFile([]byte(`{"version":1,"dispositions":[],"private":"extra"}`)); err == nil {
		t.Fatal("unknown import fields were accepted")
	}
}

func TestLocalImportDispositionsCommandUsesOnlyPrivateSidecar(t *testing.T) {
	temp, err := os.MkdirTemp("", "mc-473-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(temp) })
	stateDir := filepath.Join(temp, "state")
	snapshotPath := filepath.Join(temp, "snapshot.json")
	binaryPath := filepath.Join(temp, "synthetic-binary")
	inputPath := filepath.Join(temp, "vetted-dispositions.json")
	if err := os.WriteFile(snapshotPath, []byte(snapshotA), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binaryPath, []byte("synthetic pinned binary"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := initializeLocal(stateDir, snapshotPath, binaryPath, localConfig{Version: 1, Revision: "unknown", Addr: "127.0.0.1:8080"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inputPath, []byte(`{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"no_action_needed"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	storePath := filepath.Join(stateDir, frictionDispositionFileName)
	args := []string{"import-dispositions", "--state-dir", stateDir, "--file", inputPath, "--dry-run"}
	if err := runLocal(args); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(storePath); !os.IsNotExist(err) {
		t.Fatalf("CLI preview wrote disposition store: %v", err)
	}
	args = []string{"import-dispositions", "--state-dir", stateDir, "--file", inputPath}
	if err := runLocal(args); err != nil {
		t.Fatal(err)
	}
	store, err := readPrivate(storePath, frictionDispositionsMaxBytes)
	if err != nil {
		t.Fatal(err)
	}
	_, records, err := decodeFrictionDispositionFile(store)
	if err != nil || records["fr-00000001"].Disposition != "no_action_needed" {
		t.Fatalf("CLI disposition store = %+v, err=%v", records, err)
	}
	if _, err := os.Stat(filepath.Join(stateDir, "reports.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("CLI importer read or created append-only source path: %v", err)
	}
}

func TestParseFrictionInboxQueryAndStableCursor(t *testing.T) {
	request := httptest.NewRequest("GET", frictionReportsRoute+"?view=all&service=Brain&workaround=present", nil)
	view, cursor, filter, err := parseFrictionInboxQuery(request)
	if err != nil || view != "all" || cursor.Set || filter.Service != "Brain" || !filter.HasWorkaround {
		t.Fatalf("query parse view=%s cursor=%+v filter=%+v err=%v", view, cursor, filter, err)
	}
	for _, query := range []string{"?view=all&view=triage", "?unknown=1", "?view=other", "?cursor=not-base64", "?service=Other", "?service=Gelt&service=Brain", "?workaround=missing"} {
		request := httptest.NewRequest("GET", frictionReportsRoute+query, nil)
		if _, _, _, err := parseFrictionInboxQuery(request); err == nil {
			t.Errorf("accepted invalid query %s", query)
		}
	}
	createdAt, err := time.Parse(time.RFC3339, "2026-12-14T16:30:00Z")
	if err != nil {
		t.Fatal(err)
	}
	report := frictionReport{ID: "fr-00000001", CreatedAt: createdAt}
	decoded, err := decodeFrictionCursor(encodeFrictionCursor(report))
	if err != nil || !decoded.Set || decoded.ID != report.ID || !decoded.CreatedAt.Equal(createdAt) {
		t.Fatalf("cursor round trip = %+v, err=%v", decoded, err)
	}
}

func TestFrictionInboxServiceAndWorkaroundFiltersApplyBeforeCap(t *testing.T) {
	root := privateFrictionTestDir(t)
	reportsPath := filepath.Join(root, "reports.jsonl")
	dispositionsPath := filepath.Join(root, frictionDispositionFileName)
	var source strings.Builder
	for i := 1; i <= 720; i++ {
		if i > 1 {
			source.WriteByte('\n')
		}
		service, workaround := "Brain", ""
		if i%2 == 0 {
			service = "Gelt"
		}
		if i%3 == 0 {
			workaround = "Retry safely"
		}
		id := fmt.Sprintf("fr-%08x", i)
		source.WriteString(fmt.Sprintf(`{"id":%q,"created_at":"2026-12-14T16:30:00Z","status":"open","service":%q,"title":"Fixture %d","intent":"Synthetic","details":"No private data","workaround":%q}`, id, service, i, workaround))
	}
	if err := os.WriteFile(reportsPath, []byte(source.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	handler := frictionInboxHandler(http.NotFoundHandler(), reportsPath, dispositionsPath, []string{"dashboard.example.ts.net:8443"}, "owner@example.test")
	request := func(query string) frictionInboxView {
		req := httptest.NewRequest("GET", "http://dashboard.example.ts.net:8443"+frictionReportsRoute+query, nil)
		req.Host = "dashboard.example.ts.net:8443"
		req.RemoteAddr = "127.0.0.1:9000"
		req.Header.Set("Tailscale-User-Login", "owner@example.test")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("filtered GET status=%d body=%q", rec.Code, rec.Body.String())
		}
		var got frictionInboxView
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	first := request("?view=all&service=Gelt&workaround=present")
	if first.Count != frictionReportsMaxItems || !first.HasMore || first.NextCursor == "" {
		t.Fatalf("first filtered page = count %d, more=%t", first.Count, first.HasMore)
	}
	for _, report := range first.Reports {
		if report.Service != "Gelt" || strings.TrimSpace(report.Workaround) == "" {
			t.Fatalf("filter leaked unmatched report: %+v", report)
		}
	}
	second := request("?view=all&service=Gelt&workaround=present&cursor=" + first.NextCursor)
	if second.Count == 0 || second.Count > 100 || second.HasMore {
		t.Fatalf("second filtered page = count %d, more=%t", second.Count, second.HasMore)
	}
	for _, report := range second.Reports {
		if report.Service != "Gelt" || strings.TrimSpace(report.Workaround) == "" {
			t.Fatalf("filtered cursor page leaked unmatched report: %+v", report)
		}
	}
}

func TestFrictionDispositionStoreRejectsDuplicateIDs(t *testing.T) {
	duplicate := frictionDisposition{ReportID: "fr-00000001", Disposition: "no_action_needed"}
	data, err := json.Marshal(frictionDispositionFile{Version: 1, Dispositions: []frictionDisposition{duplicate, duplicate}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := decodeFrictionDispositionFile(data); err == nil {
		t.Fatal("duplicate report IDs were accepted")
	}
}
