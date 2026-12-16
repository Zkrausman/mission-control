//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPrivateSystemServicePinsAndOfflineUnit(t *testing.T) {
	cfg := localConfig{Addr: "127.0.0.1:8080", ProxyAuthorities: []string{"dashboard.example.ts.net:8443"}}
	if err := validatePrivateSyncConfig(cfg, cfg.Addr, cfg.ProxyAuthorities[0]); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ listen, authority string }{
		{"", cfg.ProxyAuthorities[0]}, {"127.0.0.1:8081", cfg.ProxyAuthorities[0]},
		{"0.0.0.0:8080", cfg.ProxyAuthorities[0]}, {cfg.Addr, ""},
		{cfg.Addr, "other.example.ts.net:8443"}, {cfg.Addr, "dashboard.example.com:8443"},
	} {
		if err := validatePrivateSyncConfig(cfg, test.listen, test.authority); err == nil {
			t.Fatalf("accepted missing or mismatched pins: %+v", test)
		}
	}
	other := cfg
	other.ProxyAuthorities = append(append([]string{}, cfg.ProxyAuthorities...), "other.example.ts.net:8443")
	if validatePrivateSyncConfig(other, cfg.Addr, cfg.ProxyAuthorities[0]) == nil {
		t.Fatal("accepted an additional proxy authority")
	}
	unit, err := os.ReadFile(filepath.Join("..", "..", "deploy", "systemd", "mission-control.service.example"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(unit)
	for _, want := range []string{"User=@OWNER_USER@", "WantedBy=multi-user.target", "--auto-sync-friction", "--expected-listen=127.0.0.1:8080", "--expected-proxy-authority=@PROXY_AUTHORITY@", "--revision=@REVISION@", "--binary-sha256=@BINARY_SHA256@", "--store-id=@STORE_ID@", "ReadWritePaths=@STATE_DIR@", "KillSignal=SIGTERM", "ProtectHome=read-only"} {
		if !strings.Contains(text, want) {
			t.Errorf("unit missing %q", want)
		}
	}
	for _, forbidden := range []string{"migrate-friction", "loginctl", "tailscale serve", "Funnel", "default.target"} {
		if strings.Contains(text, forbidden) {
			t.Errorf("unit contains %q", forbidden)
		}
	}
}

// The child exits without closing SQLite, simulating a process loss after
// dirty pages have spilled to the rollback journal.
func TestFrictionServiceHotJournalHelper(t *testing.T) {
	root := os.Getenv("MC_SYNTHETIC_HOT_JOURNAL")
	if root == "" {
		return
	}
	db, err := openFrictionSQLiteFile(frictionSQLitePath(root), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"PRAGMA cache_size=8", "PRAGMA cache_spill=ON", "BEGIN IMMEDIATE", "UPDATE reports SET details=printf('%04096d', 1)"} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	os.Exit(0)
}

func TestFrictionServiceRecoversHotJournalBeforeReadOnlyOpen(t *testing.T) {
	state, sourceDir := privateFrictionTestDir(t), privateFrictionTestDir(t)
	var source strings.Builder
	for i := 1; i <= 100; i++ {
		source.WriteString(syntheticFrictionJSONL(fmt.Sprintf("fr-%08x", i), "2026-12-15T20:00:00Z") + "\n")
	}
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", source.String())
	if _, err := migrateFrictionSQLite(state, reports, filepath.Join(state, frictionDispositionFileName), false); err != nil {
		t.Fatal(err)
	}
	marker, marked, err := readFrictionStorageMarkerData(state)
	if err != nil || !marked {
		t.Fatal("missing synthetic marker", err)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestFrictionServiceHotJournalHelper$")
	child.Env = append(os.Environ(), "MC_SYNTHETIC_HOT_JOURNAL="+state)
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("synthetic interrupted writer: %v %s", err, output)
	}
	journal := frictionSQLitePath(state) + "-journal"
	header, err := os.ReadFile(journal)
	if err != nil || len(header) < 8 || string(header[:8]) != "\xd9\xd5\x05\xf9\x20\xa1\x63\xd7" {
		t.Fatal("synthetic writer did not leave a hot journal", err)
	}
	if err := recoverPrivateFrictionStore(context.Background(), state, strings.Repeat("a", 64)); err == nil {
		t.Fatal("recovery accepted an incorrect store pin")
	}
	if _, err := os.Stat(journal); err != nil {
		t.Fatal("incorrect pin changed the journal", err)
	}
	if err := recoverPrivateFrictionStore(context.Background(), state, marker.StoreID); err != nil {
		t.Fatal("pinned recovery failed", err)
	}
	store, err := openFrictionSQLite(state, true)
	if err != nil {
		t.Fatal("read-only open after recovery failed", err)
	}
	defer store.close()
	store.reportsPath = reports
	view := store.readView("all", frictionCursor{}, frictionInboxFilter{})
	if view.State != "ready" || view.Count != 100 || view.Reports[0].Details != "Synthetic only" {
		t.Fatalf("interrupted changes survived recovery: state=%s count=%d", view.State, view.Count)
	}
}

func TestFrictionSyncTrackerRetriesAndAuditsWithoutPublishingFailures(t *testing.T) {
	dir := privateFrictionTestDir(t)
	path := writeFrictionFixture(t, dir, "reports.jsonl", "synthetic\n")
	now := time.Unix(1000, 0)
	calls, fail, pending := 0, false, false
	tracker := &frictionSyncTracker{
		source: func() (frictionSourceStamp, error) { return frictionSourceStampAt(path) },
		sync: func(context.Context) (frictionSQLiteImportSummary, error) {
			calls++
			if fail {
				return frictionSQLiteImportSummary{}, errors.New("synthetic interruption")
			}
			return frictionSQLiteImportSummary{PendingAppend: pending}, nil
		},
	}
	ctx := context.Background()
	step := func(offset time.Duration) { tracker.step(ctx, func() time.Time { return now.Add(offset) }) }
	step(0)
	if !tracker.healthy.Load() || calls != 1 {
		t.Fatal("initial sync did not become healthy")
	}
	step(time.Second)
	if calls != 1 {
		t.Fatal("unchanged source caused an unnecessary sync")
	}
	if err := os.WriteFile(path, []byte("synthetic changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fail = true
	step(5 * time.Second)
	if tracker.healthy.Load() || calls != 2 {
		t.Fatal("failed sync was presented as healthy")
	}
	step(9 * time.Second)
	if calls != 2 {
		t.Fatal("retry ignored its delay")
	}
	step(10 * time.Second)
	if tracker.healthy.Load() || calls != 3 || tracker.retryDelay != 10*time.Second {
		t.Fatal("retry did not back off")
	}
	fail, pending = false, true
	step(20 * time.Second)
	if tracker.healthy.Load() || calls != 4 {
		t.Fatal("concurrent append was presented as healthy")
	}
	pending = false
	step(40 * time.Second)
	if !tracker.healthy.Load() || calls != 5 || tracker.retryDelay != 0 {
		t.Fatal("retry did not recover")
	}
	step(40*time.Second + frictionSyncAudit)
	if calls != 6 || !tracker.healthy.Load() {
		t.Fatal("periodic source audit did not run")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	step(41*time.Second + frictionSyncAudit)
	if tracker.healthy.Load() {
		t.Fatal("missing source was presented as healthy")
	}
}

func TestFrictionServiceSyncUsesOnlyProvisionedPinnedStoreAndSurvivesRestart(t *testing.T) {
	state := privateFrictionTestDir(t)
	sourceDir := privateFrictionTestDir(t)
	first := syntheticFrictionJSONL("fr-00000001", "2026-12-15T20:00:00Z") + "\n"
	second := syntheticFrictionJSONL("fr-00000002", "2026-12-15T21:00:00Z") + "\n"
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", first)
	if _, err := syncFrictionSQLiteContext(context.Background(), state, reports, false, strings.Repeat("a", 64)); err == nil {
		t.Fatal("sync created an unprovisioned store")
	}
	if _, err := migrateFrictionSQLite(state, reports, filepath.Join(state, frictionDispositionFileName), false); err != nil {
		t.Fatal(err)
	}
	marker, marked, err := readFrictionStorageMarkerData(state)
	if err != nil || !marked {
		t.Fatal("missing synthetic marker", err)
	}
	f, err := os.OpenFile(reports, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(second); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	if _, err := syncFrictionSQLiteContext(context.Background(), state, reports, false, strings.Repeat("a", 64)); err == nil {
		t.Fatal("wrong store pin accepted")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := syncFrictionSQLiteContext(canceled, state, reports, false, marker.StoreID); err == nil {
		t.Fatal("canceled sync succeeded")
	}
	// Exercise the same startup monitor twice. Canceling it must release its
	// writer connection, and reopening must retain both the append and identity.
	for i := 0; i < 2; i++ {
		ctx, stop := context.WithCancel(context.Background())
		monitor := startFrictionServiceSync(ctx, state, reports, marker.StoreID)
		deadline := time.After(5 * time.Second)
		for !monitor.healthy.Load() {
			select {
			case <-deadline:
				stop()
				<-monitor.done
				t.Fatal("startup sync did not become healthy")
			case <-time.After(time.Millisecond):
			}
		}
		stop()
		select {
		case <-monitor.done:
		case <-time.After(5 * time.Second):
			t.Fatal("sync did not stop gracefully")
		}
	}
	reader, err := openFrictionSQLite(state, true)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.close()
	reader.reportsPath = reports
	view := reader.readView("all", frictionCursor{}, frictionInboxFilter{})
	if view.State != "ready" || view.Count != 2 || view.SourcePending {
		t.Fatalf("reopened synthetic inbox: state=%s count=%d pending=%t", view.State, view.Count, view.SourcePending)
	}
}
