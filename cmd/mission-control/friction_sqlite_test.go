package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func writeFrictionFixture(t *testing.T, dir, name, data string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestFrictionSQLiteWholeSourceMigrationIsDryRunIdempotentAndAppendOrdered(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	reportsPath := filepath.Join(sourceDir, "reports.jsonl")
	first := strings.TrimSuffix(syntheticFrictionJSONL("fr-00000001", "2026-12-15T20:00:00Z"), "}") + `,"meta":{"private":"do-not-store"}}`
	last := syntheticFrictionJSONL("fr-00000001", "2026-12-15T19:00:00Z")
	second := syntheticFrictionJSONL("fr-00000002", "2026-12-15T18:00:00Z")
	source := first + "\nnot-json\n" + last + "\n" + second + "\n"
	if err := os.WriteFile(reportsPath, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	dispositionPath := writeFrictionFixture(t, stateDir, frictionDispositionFileName,
		`{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"tracked_in_linear","reference":"FLEET-999999","verified":true},{"report_id":"fr-00000009","disposition":"no_action_needed"}]}`)
	reportsBefore, err := os.ReadFile(reportsPath)
	if err != nil {
		t.Fatal(err)
	}

	preview, err := migrateFrictionSQLite(stateDir, reportsPath, dispositionPath, true)
	if err != nil || preview.ReportRows != 2 || preview.ReportsAdded != 2 || preview.Skipped != 1 || preview.DuplicateRows != 1 || preview.DispositionsAdded != 2 {
		t.Fatalf("whole-source preview=%+v err=%v", preview, err)
	}
	if _, err := os.Lstat(frictionSQLitePath(stateDir)); !os.IsNotExist(err) {
		t.Fatalf("dry-run created the SQLite store: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(stateDir, frictionStorageMarkerName)); !os.IsNotExist(err) {
		t.Fatalf("dry-run installed the marker: %v", err)
	}

	imported, err := migrateFrictionSQLite(stateDir, reportsPath, dispositionPath, false)
	if err != nil || imported.ReportRows != 2 || imported.ReportsAdded != 2 || imported.Skipped != 1 || imported.DuplicateRows != 1 || imported.DispositionsAdded != 2 {
		t.Fatalf("whole-source import=%+v err=%v", imported, err)
	}
	store, err := openFrictionSQLite(stateDir, true)
	if err != nil {
		t.Fatal(err)
	}
	view := store.readView("all", frictionCursor{}, frictionInboxFilter{})
	store.close()
	if view.State != "partial" || view.Count != 2 || view.Reports[0].ID != "fr-00000001" || view.Reports[0].Title != "Fixture fr-00000001" || view.Reports[0].CreatedAt.Format("15:04") != "19:00" {
		t.Fatalf("append order did not select the last valid record independent of timestamp: %+v", view)
	}
	if view.Reports[0].Disposition != "tracked_in_linear" || view.Reports[0].Status != "open" {
		t.Fatalf("report status/disposition changed during migration: %+v", view.Reports[0])
	}
	if hasMeta, err := storeReportsContainMeta(t, stateDir); err != nil || hasMeta {
		t.Fatalf("raw source metadata was persisted: present=%t err=%v", hasMeta, err)
	}

	repeat, err := migrateFrictionSQLite(stateDir, reportsPath, dispositionPath, false)
	if err != nil || repeat.ReportsAdded != 0 || repeat.ReportsUpdated != 0 || repeat.ReportsUnchanged != 2 || repeat.DispositionsAdded != 0 || repeat.DispositionsSame != 0 {
		t.Fatalf("repeat import was not idempotent: %+v err=%v", repeat, err)
	}
	newReport := syntheticFrictionJSONL("fr-00000003", "2026-12-15T22:00:00Z") + "\n"
	if err := os.WriteFile(reportsPath, append(reportsBefore, []byte(newReport)...), 0o600); err != nil {
		t.Fatal(err)
	}
	pendingStore, err := openFrictionSQLite(stateDir, true)
	if err != nil {
		t.Fatal(err)
	}
	pendingStore.reportsPath = reportsPath
	pendingView := pendingStore.readView("all", frictionCursor{}, frictionInboxFilter{})
	pendingStore.close()
	if pendingView.State != "partial" || !pendingView.SourcePending || pendingView.Count != 2 {
		t.Fatalf("append before explicit sync was not labeled partial: %+v", pendingView)
	}
	databaseBeforePreview, err := os.ReadFile(frictionSQLitePath(stateDir))
	if err != nil {
		t.Fatal(err)
	}
	latePreview, err := migrateFrictionSQLite(stateDir, reportsPath, dispositionPath, true)
	if err != nil || latePreview.ReportsAdded != 1 || latePreview.ReportRows != 3 {
		t.Fatalf("existing-store preview=%+v err=%v", latePreview, err)
	}
	databaseAfterPreview, err := os.ReadFile(frictionSQLitePath(stateDir))
	if err != nil || !bytes.Equal(databaseBeforePreview, databaseAfterPreview) {
		t.Fatalf("dry-run changed the existing database: %v", err)
	}
	synced, err := syncFrictionSQLite(stateDir, reportsPath, false)
	if err != nil || synced.ReportsAdded != 1 || synced.ReportRows != 3 {
		t.Fatalf("late append sync=%+v err=%v", synced, err)
	}
	if _, err := importFrictionDispositionsSQLite(stateDir, writeFrictionFixture(t, sourceDir, "outcome.json",
		`{"version":1,"dispositions":[{"report_id":"fr-00000003","disposition":"resolved","reference":"0123456789abcdef0123456789abcdef01234567","verified":true}]}`), false); err != nil {
		t.Fatal(err)
	}
	store, err = openFrictionSQLite(stateDir, true)
	if err != nil {
		t.Fatal(err)
	}
	view = store.readView("all", frictionCursor{}, frictionInboxFilter{})
	store.close()
	if view.Count != 3 || view.Reports[0].ID != "fr-00000003" || view.Reports[0].Disposition != "resolved" || view.SourcePending {
		t.Fatalf("late append/outcome not preserved: %+v", view)
	}
	afterReports, err := os.ReadFile(reportsPath)
	if err != nil || !bytes.Equal(afterReports, append(reportsBefore, []byte(newReport)...)) {
		t.Fatalf("append-only report source was changed: %v", err)
	}
}

func storeReportsContainMeta(t *testing.T, stateDir string) (bool, error) {
	t.Helper()
	path := frictionSQLitePath(stateDir)
	db, err := openFrictionSQLiteFile(path, true)
	if err != nil {
		return false, err
	}
	defer db.Close()
	var rows int
	err = db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='meta'`).Scan(&rows)
	return rows != 0, err
}

func TestFrictionSQLiteInterruptedTransactionRollsBackAndCanRetry(t *testing.T) {
	db, err := openFrictionMemoryStore()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	sourceDir := privateFrictionTestDir(t)
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z")+"\n")
	var summary frictionSQLiteImportSummary
	err = applyFrictionSQLiteImportWithHook(db, reports, nil, &summary, func() error { return errors.New("synthetic interruption") })
	if err == nil {
		t.Fatal("interrupted transaction unexpectedly committed")
	}
	var count int
	if err := db.QueryRow("SELECT count(*) FROM reports").Scan(&count); err != nil || count != 0 {
		t.Fatalf("interrupted transaction left report rows: count=%d err=%v", count, err)
	}
	var sourceBytes string
	if err := db.QueryRow("SELECT value FROM metadata WHERE key='source_bytes'").Scan(&sourceBytes); err != nil || sourceBytes != "0" {
		t.Fatalf("interrupted transaction changed source cursor: %q err=%v", sourceBytes, err)
	}
	err = applyFrictionSQLiteImport(db, reports, nil, &summary)
	if err != nil || summary.ReportsAdded != 1 {
		t.Fatalf("retry after interrupted import=%+v err=%v", summary, err)
	}
}

func TestFrictionSQLiteConcurrentAppendCompletingUnterminatedTailRetriesCleanly(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", syntheticFrictionJSONL("fr-00000001", "2026-12-15T20:00:00Z")+"\n")
	sidecar := filepath.Join(stateDir, frictionDispositionFileName)
	if _, err := migrateFrictionSQLite(stateDir, reports, sidecar, false); err != nil {
		t.Fatal(err)
	}
	checkpointBytes := int64(len(syntheticFrictionJSONL("fr-00000001", "2026-12-15T20:00:00Z") + "\n"))
	if err := os.WriteFile(reports, []byte(syntheticFrictionJSONL("fr-00000001", "2026-12-15T20:00:00Z")+"\n"+syntheticFrictionJSONL("fr-00000002", "2026-12-15T21:00:00Z")), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := openFrictionSQLite(stateDir, false)
	if err != nil {
		t.Fatal(err)
	}
	var checkpointSHA string
	if err := store.db.QueryRow("SELECT value FROM metadata WHERE key='source_sha256'").Scan(&checkpointSHA); err != nil {
		store.close()
		t.Fatal(err)
	}
	var summary frictionSQLiteImportSummary
	err = applyFrictionSQLiteImportWithHooks(store.db, reports, nil, &summary, nil, func() error {
		file, err := os.OpenFile(reports, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		defer file.Close()
		_, err = file.WriteString("\n" + syntheticFrictionJSONL("fr-00000003", "2026-12-15T22:00:00Z") + "\n")
		return err
	})
	store.close()
	if err == nil {
		t.Fatal("source growth after an unterminated valid tail was committed")
	}
	store, err = openFrictionSQLite(stateDir, true)
	if err != nil {
		t.Fatal(err)
	}
	var sourceBytes, sourceSHA string
	var count int
	if err := store.db.QueryRow("SELECT value FROM metadata WHERE key='source_bytes'").Scan(&sourceBytes); err != nil || sourceBytes != fmt.Sprint(checkpointBytes) {
		store.close()
		t.Fatalf("rejected append advanced source checkpoint: bytes=%q err=%v", sourceBytes, err)
	}
	if err := store.db.QueryRow("SELECT value FROM metadata WHERE key='source_sha256'").Scan(&sourceSHA); err != nil || sourceSHA != checkpointSHA {
		store.close()
		t.Fatalf("rejected append changed source checkpoint hash: hash=%q err=%v", sourceSHA, err)
	}
	if err := store.db.QueryRow("SELECT count(*) FROM reports").Scan(&count); err != nil || count != 1 {
		store.close()
		t.Fatalf("rejected append changed report rows: count=%d err=%v", count, err)
	}
	store.close()
	if synced, err := syncFrictionSQLite(stateDir, reports, false); err != nil || synced.ReportsAdded != 2 || synced.ReportRows != 3 {
		t.Fatalf("retry after append race=%+v err=%v", synced, err)
	}
}

func TestFrictionSQLiteRejectsConflictingValidStoreWithoutOverwriting(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", syntheticFrictionJSONL("fr-00000001", "2026-12-15T20:00:00Z")+"\n")
	sidecar := writeFrictionFixture(t, stateDir, frictionDispositionFileName,
		`{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"tracked_in_linear","reference":"FLEET-999999","verified":true}]}`)
	if _, err := migrateFrictionSQLite(stateDir, reports, sidecar, false); err != nil {
		t.Fatal(err)
	}
	db, err := openFrictionSQLiteFile(frictionSQLitePath(stateDir), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE dispositions SET disposition='no_action_needed',reference='',verified=0 WHERE report_id='fr-00000001'`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if err := os.Remove(filepath.Join(stateDir, frictionStorageMarkerName)); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(frictionSQLitePath(stateDir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrateFrictionSQLite(stateDir, reports, sidecar, false); err == nil {
		t.Fatal("conflicting same-schema disposition stores were merged")
	}
	after, err := os.ReadFile(frictionSQLitePath(stateDir))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("conflict changed the database: %v", err)
	}
}

func TestFrictionSQLiteMigrationFailureLeavesLegacyModeAndRetryWorks(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", strings.Repeat("x", frictionImportMaxLineBytes+1))
	if _, err := migrateFrictionSQLite(stateDir, reports, filepath.Join(stateDir, frictionDispositionFileName), false); err == nil {
		t.Fatal("oversized source line unexpectedly migrated")
	}
	for _, path := range []string{frictionSQLitePath(stateDir), filepath.Join(stateDir, frictionStorageMarkerName), filepath.Join(stateDir, ".friction-inbox.sqlite.migration-stage")} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("failed first migration left an active or staged artifact %q: %v", filepath.Base(path), err)
		}
	}
	if err := os.WriteFile(reports, []byte(syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, ".friction-inbox.sqlite.migration-stage"), []byte("interrupted private stage"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := migrateFrictionSQLite(stateDir, reports, filepath.Join(stateDir, frictionDispositionFileName), false); err != nil {
		t.Fatalf("repeated migration after interrupted stage: %v", err)
	}
}

func TestFrictionSQLiteImportsBeyondLegacyReaderLimits(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	var source strings.Builder
	longDetails := strings.Repeat("x", 1100)
	for i := 1; i <= frictionReportsMaxLines+1; i++ {
		if i > 1 {
			source.WriteByte('\n')
		}
		line := syntheticFrictionJSONL(fmt.Sprintf("fr-%08x", i), "2026-12-15T21:00:00Z")
		line = strings.Replace(line, `"details":"Synthetic only"`, `"details":"`+longDetails+`"`, 1)
		source.WriteString(line)
	}
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", source.String())
	if len(source.String()) <= frictionReportsMaxBytes {
		t.Fatalf("fixture does not exceed both legacy caps: %d bytes", len(source.String()))
	}
	result, err := migrateFrictionSQLite(stateDir, reports, filepath.Join(stateDir, frictionDispositionFileName), false)
	if err != nil || result.ReportRows != frictionReportsMaxLines+1 || result.Skipped != 0 || result.DuplicateRows != 0 {
		t.Fatalf("whole-source import obeyed legacy UI caps: rows=%d skipped=%d duplicates=%d err=%v", result.ReportRows, result.Skipped, result.DuplicateRows, err)
	}
}

func TestFrictionSQLiteConcurrentIngestionAndDispositionImport(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z")+"\n")
	if _, err := migrateFrictionSQLite(stateDir, reports, filepath.Join(stateDir, frictionDispositionFileName), false); err != nil {
		t.Fatal(err)
	}
	input := writeFrictionFixture(t, sourceDir, "disposition.json",
		`{"version":1,"dispositions":[{"report_id":"fr-00000009","disposition":"no_action_needed"}]}`)
	if err := os.WriteFile(reports, []byte(syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z")+"\n"+syntheticFrictionJSONL("fr-00000002", "2026-12-15T22:00:00Z")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var syncErr, dispositionErr error
	wg.Add(2)
	go func() { defer wg.Done(); _, syncErr = syncFrictionSQLite(stateDir, reports, false) }()
	go func() { defer wg.Done(); _, dispositionErr = importFrictionDispositionsSQLite(stateDir, input, false) }()
	wg.Wait()
	if syncErr != nil || dispositionErr != nil {
		t.Fatalf("concurrent ingestion=%v disposition=%v", syncErr, dispositionErr)
	}
	store, err := openFrictionSQLite(stateDir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.close()
	view := store.readView("all", frictionCursor{}, frictionInboxFilter{})
	if view.Count != 2 || view.DispositionsState != "ready" {
		t.Fatalf("concurrent result incomplete: %+v", view)
	}
	var unmatched int
	if err := store.db.QueryRow("SELECT count(*) FROM dispositions WHERE report_id='fr-00000009'").Scan(&unmatched); err != nil || unmatched != 1 {
		t.Fatalf("unmatched disposition was not preserved: %d err=%v", unmatched, err)
	}
}

func TestFrictionSQLiteSyncRejectsChangedPrefixAndModifiedStoredReports(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	original := syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z") + "\n"
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", original)
	if _, err := migrateFrictionSQLite(stateDir, reports, filepath.Join(stateDir, frictionDispositionFileName), false); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(reports)
	if err != nil {
		t.Fatal(err)
	}
	replaced := strings.Replace(original, "fr-00000001", "fr-00000002", 1)
	if len(replaced) != len(original) {
		t.Fatal("replacement fixture changed size")
	}
	if err := os.WriteFile(reports, []byte(replaced), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(reports, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if _, err := syncFrictionSQLite(stateDir, reports, false); err == nil {
		t.Fatal("same-sized replacement source passed the imported-prefix check")
	}
	if err := os.WriteFile(reports, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(reports, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	db, err := openFrictionSQLiteFile(frictionSQLitePath(stateDir), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE reports SET title='Modified fixture' WHERE id='fr-00000001'"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	db.Close()
	if _, err := syncFrictionSQLite(stateDir, reports, false); err == nil {
		t.Fatal("modified SQLite report row passed source-prefix comparison")
	}
	if err := openFrictionSQLiteQuery(frictionSQLitePath(stateDir), "SELECT title FROM reports WHERE id='fr-00000001'", new(string)); err != nil {
		t.Fatalf("source mismatch unexpectedly removed or recreated the candidate database: %v", err)
	}
}

func TestFrictionSQLiteAppendedDuplicateUpdatesLastValidReport(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	first := syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z") + "\n"
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", first)
	if _, err := migrateFrictionSQLite(stateDir, reports, filepath.Join(stateDir, frictionDispositionFileName), false); err != nil {
		t.Fatal(err)
	}
	update := strings.Replace(syntheticFrictionJSONL("fr-00000001", "2026-12-15T22:00:00Z"), "Fixture fr-00000001", "Updated fixture", 1) + "\n"
	if err := os.WriteFile(reports, []byte(first+update), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := syncFrictionSQLite(stateDir, reports, false)
	if err != nil || result.ReportsUpdated != 1 || result.DuplicateRows != 1 {
		t.Fatalf("appended duplicate update summary=%+v err=%v", result, err)
	}
	store, err := openFrictionSQLite(stateDir, true)
	if err != nil {
		t.Fatal(err)
	}
	store.reportsPath = reports
	view := store.readView("all", frictionCursor{}, frictionInboxFilter{})
	store.close()
	if view.Count != 1 || view.Reports[0].Title != "Updated fixture" || view.State != "partial" {
		t.Fatalf("last valid append was not selected: %+v", view)
	}
}

func TestFrictionSQLiteWrongStoreAndLostMarkerFailClosed(t *testing.T) {
	sourceDir := privateFrictionTestDir(t)
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z")+"\n")
	stateA := privateFrictionTestDir(t)
	stateB := privateFrictionTestDir(t)
	sidecarA := writeFrictionFixture(t, stateA, frictionDispositionFileName,
		`{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"tracked_in_linear","reference":"FLEET-999999","verified":true}]}`)
	sidecarB := writeFrictionFixture(t, stateB, frictionDispositionFileName,
		`{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"no_action_needed"}]}`)
	if _, err := migrateFrictionSQLite(stateA, reports, sidecarA, false); err != nil {
		t.Fatal(err)
	}
	if _, err := migrateFrictionSQLite(stateB, reports, sidecarB, false); err != nil {
		t.Fatal(err)
	}
	markerA, _, err := readFrictionStorageMarkerData(stateA)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sidecarA, []byte(`{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"no_action_needed"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	reader, closeReader, _, marked, err := frictionInboxReaderForLocalState(stateA, reports, sidecarA)
	if err != nil || !marked {
		t.Fatalf("marked SQLite view selection failed: marked=%t err=%v", marked, err)
	}
	view := reader("triage", frictionCursor{}, frictionInboxFilter{})
	closeReader()
	if view.State != "empty" || view.Count != 0 {
		t.Fatalf("marked state fell back to the stale legacy sidecar: %+v", view)
	}
	markerBBytes, err := os.ReadFile(filepath.Join(stateB, frictionStorageMarkerName))
	if err != nil {
		t.Fatal(err)
	}
	databaseB, err := os.ReadFile(frictionSQLitePath(stateB))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(frictionSQLitePath(stateA), databaseB, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := openFrictionSQLite(stateA, true); err == nil {
		t.Fatal("a same-schema database with a different disposition store identity opened")
	}
	if err := os.WriteFile(frictionSQLitePath(stateA), databaseB, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateA, frictionStorageMarkerName), markerBBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := localConfig{Revision: strings.Repeat("a", 40), BinarySHA256: strings.Repeat("b", 64), ProxyAuthorities: []string{"dashboard.example.ts.net:8443"}}
	markerB, _, err := readFrictionStorageMarkerData(stateB)
	if err != nil {
		t.Fatal(err)
	}
	if err := validatePrivateServicePin(stateA, cfg, cfg.Revision, cfg.BinarySHA256, markerB.StoreID); err != nil {
		t.Fatalf("service rejected the matching synthetic marker/database pair: %v", err)
	}
	if err := validatePrivateServicePin(stateA, cfg, cfg.Revision, cfg.BinarySHA256, markerA.StoreID); err == nil {
		t.Fatal("service accepted a different marker/database pair than its rendered store pin")
	}
	if err := os.Remove(filepath.Join(stateA, frictionStorageMarkerName)); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := frictionInboxReaderForLocalState(stateA, reports, sidecarA); err == nil {
		t.Fatal("missing marker silently selected stale legacy sidecar")
	}
	if _, _, err := readFrictionStorageMode(stateA); err == nil {
		t.Fatal("missing marker with a retained database did not fail closed")
	}
	if _, err := importFrictionDispositionsSQLite(stateA, sidecarB, false); err == nil {
		t.Fatal("disposition import silently returned to the stale sidecar")
	}
}

func TestFrictionDirectServeReaderFollowsOfflineStoreModeChanges(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z")+"\n")
	sidecar := writeFrictionFixture(t, stateDir, frictionDispositionFileName,
		`{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"tracked_in_linear","reference":"FLEET-999999","verified":true}]}`)
	reader := frictionInboxReaderForCurrentLocalState(stateDir, reports, sidecar)
	readAll := func(want string) {
		t.Helper()
		view := reader("all", frictionCursor{}, frictionInboxFilter{})
		if view.State != "ready" || view.Count != 1 || len(view.Reports) != 1 || view.Reports[0].Disposition != want {
			t.Fatalf("direct reader state=%q count=%d rows=%d; want disposition %q", view.State, view.Count, len(view.Reports), want)
		}
	}
	readAll("tracked_in_linear")
	if _, err := migrateFrictionSQLite(stateDir, reports, sidecar, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sidecar, []byte(`{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"no_action_needed"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	readAll("tracked_in_linear")
	if _, err := rollbackFrictionSQLite(stateDir, reports, true); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sidecar, []byte(`{"version":1,"dispositions":[{"report_id":"fr-00000001","disposition":"no_action_needed"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	readAll("no_action_needed")
}

func TestFrictionSQLiteRollbackReplaysUnmatchedDispositionsBeforeLegacyFallback(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z")+"\n")
	sidecar := writeFrictionFixture(t, stateDir, frictionDispositionFileName,
		`{"version":1,"dispositions":[{"report_id":"fr-00000009","disposition":"no_action_needed"}]}`)
	if _, err := migrateFrictionSQLite(stateDir, reports, sidecar, false); err != nil {
		t.Fatal(err)
	}
	if count, err := rollbackFrictionSQLite(stateDir, reports, false); err != nil || count != 1 {
		t.Fatalf("rollback preview count=%d err=%v", count, err)
	}
	marked, err := readFrictionStorageMarker(stateDir)
	if err != nil || !marked {
		t.Fatalf("preview changed mode: marked=%t err=%v", marked, err)
	}
	if count, err := rollbackFrictionSQLite(stateDir, reports, true); err != nil || count != 1 {
		t.Fatalf("rollback replay count=%d err=%v", count, err)
	}
	if marked, err := readFrictionStorageMarker(stateDir); err != nil || marked {
		t.Fatalf("rollback did not switch to legacy mode: marked=%t err=%v", marked, err)
	}
	modeMarker, present, err := readFrictionStorageMarkerData(stateDir)
	if err != nil || !present || modeMarker.Backend != "legacy" {
		t.Fatalf("rollback did not retain an explicit legacy mode marker: marker=%+v present=%t err=%v", modeMarker, present, err)
	}
	legacy, err := os.ReadFile(sidecar)
	var replay frictionDispositionFile
	if err != nil || json.Unmarshal(legacy, &replay) != nil || len(replay.Dispositions) != 1 || replay.Dispositions[0].ReportID != "fr-00000009" {
		t.Fatalf("unmatched disposition was not replayed: %v", err)
	}
	view := readFrictionInboxView(reports, sidecar, "all", frictionCursor{})
	if view.Count != 1 || view.Reports[0].ID != "fr-00000001" {
		t.Fatalf("rollback fabricated report history: %+v", view)
	}
	if _, err := os.Stat(frictionSQLitePath(stateDir)); err != nil {
		t.Fatalf("rollback discarded SQLite checkpoint: %v", err)
	}
	if _, err := migrateFrictionSQLite(stateDir, reports, sidecar, false); err != nil {
		t.Fatalf("cutover could not be repeated from the replayed legacy mode: %v", err)
	}
	if marked, err := readFrictionStorageMarker(stateDir); err != nil || !marked {
		t.Fatalf("repeat cutover did not reactivate SQLite: marked=%t err=%v", marked, err)
	}
}

func TestFrictionSQLiteRollbackPreservesAppendedReportAndOutcome(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	first := syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z") + "\n"
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", first)
	sidecar := filepath.Join(stateDir, frictionDispositionFileName)
	if _, err := migrateFrictionSQLite(stateDir, reports, sidecar, false); err != nil {
		t.Fatal(err)
	}
	second := syntheticFrictionJSONL("fr-00000002", "2026-12-15T22:00:00Z") + "\n"
	if err := os.WriteFile(reports, []byte(first+second), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := syncFrictionSQLite(stateDir, reports, false); err != nil {
		t.Fatal(err)
	}
	outcome := writeFrictionFixture(t, sourceDir, "outcome.json",
		`{"version":1,"dispositions":[{"report_id":"fr-00000002","disposition":"resolved","reference":"0123456789abcdef0123456789abcdef01234567","verified":true}]}`)
	if _, err := importFrictionDispositionsSQLite(stateDir, outcome, false); err != nil {
		t.Fatal(err)
	}
	if count, err := rollbackFrictionSQLite(stateDir, reports, false); err != nil || count != 1 {
		t.Fatalf("rollback preview count=%d err=%v", count, err)
	}
	if count, err := rollbackFrictionSQLite(stateDir, reports, true); err != nil || count != 1 {
		t.Fatalf("rollback apply count=%d err=%v", count, err)
	}
	if marked, err := readFrictionStorageMarker(stateDir); err != nil || marked {
		t.Fatalf("rollback did not switch to legacy reader: marked=%t err=%v", marked, err)
	}
	view := readFrictionInboxView(reports, sidecar, "all", frictionCursor{})
	if view.State != "ready" || view.Count != 2 || view.Reports[0].ID != "fr-00000002" || view.Reports[0].Disposition != "resolved" {
		t.Fatalf("post-cutover report or outcome was lost on rollback: %+v", view)
	}
	data, err := os.ReadFile(reports)
	if err != nil || string(data) != first+second {
		t.Fatalf("rollback changed the append-only source: %v", err)
	}
}

func TestFrictionSQLiteRollbackRefusesStaleLegacySource(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z")+"\n")
	if _, err := migrateFrictionSQLite(stateDir, reports, filepath.Join(stateDir, frictionDispositionFileName), false); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(reports); err != nil {
		t.Fatal(err)
	}
	if _, err := rollbackFrictionSQLite(stateDir, reports, false); err == nil {
		t.Fatal("rollback accepted a missing append-only source")
	}
	if marked, err := readFrictionStorageMarker(stateDir); err != nil || !marked {
		t.Fatalf("failed rollback removed the SQLite marker: marked=%t err=%v", marked, err)
	}
}

func TestFrictionSQLiteReadOnlyHandlerPreservesGETOnlyAndSanitizedShape(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", strings.TrimSuffix(syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z"), "}")+`,"meta":{"private":"meta marker"}}`+"\n")
	if _, err := migrateFrictionSQLite(stateDir, reports, filepath.Join(stateDir, frictionDispositionFileName), false); err != nil {
		t.Fatal(err)
	}
	store, err := openFrictionSQLite(stateDir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer store.close()
	handler := frictionInboxHandlerWithReader(http.NotFoundHandler(), []string{"dashboard.example.ts.net:8443"}, "owner@example.test", store.readView)
	request := httptest.NewRequest(http.MethodGet, "https://dashboard.example.ts.net:8443/api/friction-reports", nil)
	request.RemoteAddr = "127.0.0.1:2000"
	request.Header.Set("Tailscale-User-Login", "owner@example.test")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	var response frictionInboxView
	if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &response) != nil || response.Count != 1 || response.State != "ready" {
		t.Fatalf("SQLite GET returned %d %s", recorder.Code, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "meta marker") || strings.Contains(recorder.Body.String(), `"meta"`) {
		t.Fatalf("SQLite GET exposed private input: %s", recorder.Body.String())
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("SQLite response cache policy = %q", recorder.Header().Get("Cache-Control"))
	}
	request = httptest.NewRequest(http.MethodPost, "https://dashboard.example.ts.net:8443/api/friction-reports", strings.NewReader("{}"))
	request.RemoteAddr = "127.0.0.1:2000"
	request.Header.Set("Tailscale-User-Login", "owner@example.test")
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("SQLite route accepted a write method: %d", recorder.Code)
	}
}

func TestFrictionSQLiteMissingMarkedStoreFailsClosed(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	storeID, err := newFrictionStoreID()
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFrictionStorageMarker(stateDir, storeID); err != nil {
		t.Fatal(err)
	}
	if _, err := openFrictionSQLite(stateDir, true); err == nil {
		t.Fatal("marked missing store unexpectedly opened")
	}
	if _, err := migrateFrictionSQLite(stateDir, filepath.Join(stateDir, "reports.jsonl"), filepath.Join(stateDir, frictionDispositionFileName), false); err == nil {
		t.Fatal("migration recreated a store behind an existing marker")
	}
}

func TestFrictionSQLiteSourceDriftNeverLooksCurrent(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z")+"\n")
	if _, err := migrateFrictionSQLite(stateDir, reports, filepath.Join(stateDir, frictionDispositionFileName), false); err != nil {
		t.Fatal(err)
	}
	store, err := openFrictionSQLite(stateDir, true)
	if err != nil {
		t.Fatal(err)
	}
	store.reportsPath = reports
	if err := os.Remove(reports); err != nil {
		t.Fatal(err)
	}
	if view := store.readView("all", frictionCursor{}, frictionInboxFilter{}); view.State != "unavailable" || view.Count != 0 {
		t.Fatalf("missing append-only source looked current: %+v", view)
	}
	if err := os.WriteFile(reports, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if view := store.readView("all", frictionCursor{}, frictionInboxFilter{}); view.State != "unavailable" || view.Count != 0 {
		t.Fatalf("shortened append-only source looked current: %+v", view)
	}
	if err := os.WriteFile(reports, []byte(syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Second)
	if err := os.Chtimes(reports, future, future); err != nil {
		t.Fatal(err)
	}
	if view := store.readView("all", frictionCursor{}, frictionInboxFilter{}); view.State != "partial" || !view.SourcePending || view.Count != 1 {
		t.Fatalf("same-size source replacement was not marked pending: %+v", view)
	}
	store.close()
}

func TestFrictionSQLitePreviewAndMarkerRemainPrivate(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z")+"\n")
	if _, err := migrateFrictionSQLite(stateDir, reports, filepath.Join(stateDir, frictionDispositionFileName), false); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{frictionSQLitePath(stateDir), filepath.Join(stateDir, frictionStorageMarkerName)} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("private store file mode for %s = %v err=%v", filepath.Base(path), info.Mode().Perm(), err)
		}
	}
	before, err := os.ReadFile(frictionSQLitePath(stateDir))
	if err != nil {
		t.Fatal(err)
	}
	store, err := openFrictionSQLite(stateDir, true)
	if err != nil {
		t.Fatal(err)
	}
	_ = store.readView("all", frictionCursor{}, frictionInboxFilter{})
	store.close()
	after, err := os.ReadFile(frictionSQLitePath(stateDir))
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("read-only store open changed database: %v", err)
	}
	var count int
	if err := openFrictionSQLiteQuery(frictionSQLitePath(stateDir), "SELECT count(*) FROM reports", &count); err != nil || count != 1 {
		t.Fatalf("SQLite store row count=%d err=%v", count, err)
	}
}

func TestFrictionSQLiteSystemdUnitPinsReleaseAndDoesNotMigrateAtStartup(t *testing.T) {
	unit, err := os.ReadFile(filepath.Join("..", "..", "deploy", "systemd", "mission-control.service.example"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(unit)
	for _, required := range []string{
		"local serve-private",
		"--revision=@REVISION@",
		"--binary-sha256=@BINARY_SHA256@",
		"--store-id=@STORE_ID@",
		"Restart=on-failure",
		"KillSignal=SIGTERM",
		"UMask=0077",
		"NoNewPrivileges=yes",
		"ProtectSystem=strict",
	} {
		if !strings.Contains(text, required) {
			t.Fatalf("systemd unit is missing %q", required)
		}
	}
	if strings.Contains(text, "migrate-friction") || strings.Contains(text, "tailscale serve") || strings.Contains(strings.ToLower(text), "funnel") {
		t.Fatal("systemd unit migrates data or changes the private proxy boundary")
	}
}

func openFrictionSQLiteQuery(path, query string, dest ...any) error {
	db, err := openFrictionSQLiteFile(path, true)
	if err != nil {
		return err
	}
	defer db.Close()
	return db.QueryRow(query).Scan(dest...)
}

func TestFrictionSQLiteReportIDAndStatusStayStable(t *testing.T) {
	for _, raw := range []string{
		`{"id":"fr-00000001","created_at":"2026-12-15T21:00:00Z","status":"closed","title":"x","intent":"x","details":"x"}`,
		`{"id":"fr-0000000G","created_at":"2026-12-15T21:00:00Z","status":"open","title":"x","intent":"x","details":"x"}`,
	} {
		if _, err := frictionSQLiteReportFromSource([]byte(raw)); err == nil {
			t.Fatalf("accepted invalid report identity/status: %s", raw)
		}
	}
}

func TestFrictionSQLiteCliSummaryContainsCountsOnly(t *testing.T) {
	var output strings.Builder
	writeFrictionSQLiteImportSummary(&output, frictionSQLiteImportSummary{ReportRows: 4, ReportsAdded: 1, Skipped: 1, DuplicateRows: 1}, true)
	if !strings.Contains(output.String(), "Preview: 4 report rows") || !strings.Contains(output.String(), "store unchanged") || strings.Contains(output.String(), "fr-") {
		t.Fatalf("unexpected migration summary: %s", output.String())
	}
}

func TestFrictionSQLiteRequiredServicePin(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z")+"\n")
	if _, err := migrateFrictionSQLite(stateDir, reports, filepath.Join(stateDir, frictionDispositionFileName), false); err != nil {
		t.Fatal(err)
	}
	marker, marked, err := readFrictionStorageMarkerData(stateDir)
	if err != nil || !marked {
		t.Fatalf("missing store marker: marked=%t err=%v", marked, err)
	}
	good := localConfig{Revision: strings.Repeat("a", 40), BinarySHA256: strings.Repeat("b", 64), ProxyAuthorities: []string{"dashboard.example.ts.net:8443"}}
	if err := validatePrivateServicePin(stateDir, good, good.Revision, good.BinarySHA256, marker.StoreID); err != nil {
		t.Fatalf("valid service pin rejected: %v", err)
	}
	for _, test := range []struct {
		name     string
		config   localConfig
		revision string
		hash     string
		storeID  string
	}{
		{name: "revision mismatch", config: good, revision: strings.Repeat("c", 40), hash: good.BinarySHA256, storeID: marker.StoreID},
		{name: "hash mismatch", config: good, revision: good.Revision, hash: strings.Repeat("d", 64), storeID: marker.StoreID},
		{name: "store mismatch", config: good, revision: good.Revision, hash: good.BinarySHA256, storeID: strings.Repeat("c", 64)},
		{name: "modified source", config: localConfig{Revision: good.Revision, BinarySHA256: good.BinarySHA256, ProxyAuthorities: good.ProxyAuthorities, Modified: true}, revision: good.Revision, hash: good.BinarySHA256, storeID: marker.StoreID},
		{name: "unknown revision", config: localConfig{Revision: "unknown", BinarySHA256: good.BinarySHA256, ProxyAuthorities: good.ProxyAuthorities}, revision: "unknown", hash: good.BinarySHA256, storeID: marker.StoreID},
		{name: "non-tailnet authority", config: localConfig{Revision: good.Revision, BinarySHA256: good.BinarySHA256, ProxyAuthorities: []string{"localhost:8443"}}, revision: good.Revision, hash: good.BinarySHA256, storeID: marker.StoreID},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := validatePrivateServicePin(stateDir, test.config, test.revision, test.hash, test.storeID); err == nil {
				t.Fatal("invalid service pin accepted")
			}
		})
	}
}

func TestFrictionStoreSwitchHoldsWorkerLifetimeLock(t *testing.T) {
	stateDir := privateFrictionTestDir(t)
	workerLock, err := localLock(stateDir, "worker.lock", true)
	if err != nil {
		t.Fatal(err)
	}
	if held, err := lockWorkerForFrictionStoreChange(stateDir); err == nil || held != nil {
		if held != nil {
			held.Close()
		}
		workerLock.Close()
		t.Fatalf("store switch acquired the worker lock while a worker held it: lock=%v err=%v", held, err)
	}
	if err := workerLock.Close(); err != nil {
		t.Fatal(err)
	}
	storeLock, err := lockWorkerForFrictionStoreChange(stateDir)
	if err != nil {
		t.Fatalf("store switch could not reserve a stopped worker: %v", err)
	}
	defer storeLock.Close()
	if _, err := localLock(stateDir, "worker.lock", true); err == nil {
		t.Fatal("worker startup could acquire its lifetime lock during a store switch")
	}
}

func TestPrivateServiceWaitsForTailnetIdentityAndCanStop(t *testing.T) {
	calls := 0
	login, err := waitForTailscaleOwnerLogin(context.Background(), func() string {
		calls++
		if calls == 1 {
			return ""
		}
		return "owner@example.test"
	}, time.Millisecond)
	if err != nil || login != "owner@example.test" || calls != 2 {
		t.Fatalf("tailnet identity retry login=%q calls=%d err=%v", login, calls, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(5 * time.Millisecond)
		cancel()
	}()
	if _, err := waitForTailscaleOwnerLogin(ctx, func() string { return "" }, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("tailnet identity wait did not stop on SIGTERM context: %v", err)
	}
}
