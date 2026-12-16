//go:build linux

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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

func TestFrictionSQLiteServicePinRejectsDifferentStoreIdentity(t *testing.T) {
	sourceDir := privateFrictionTestDir(t)
	reports := writeFrictionFixture(t, sourceDir, "reports.jsonl", syntheticFrictionJSONL("fr-00000001", "2026-12-15T21:00:00Z")+"\n")
	stateA, stateB := privateFrictionTestDir(t), privateFrictionTestDir(t)
	for _, stateDir := range []string{stateA, stateB} {
		if _, err := migrateFrictionSQLite(stateDir, reports, filepath.Join(stateDir, frictionDispositionFileName), false); err != nil {
			t.Fatal(err)
		}
	}
	markerA, _, err := readFrictionStorageMarkerData(stateA)
	if err != nil {
		t.Fatal(err)
	}
	markerB, _, err := readFrictionStorageMarkerData(stateB)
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
	markerBBytes, err := os.ReadFile(filepath.Join(stateB, frictionStorageMarkerName))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateA, frictionStorageMarkerName), markerBBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := localConfig{Revision: strings.Repeat("a", 40), BinarySHA256: strings.Repeat("b", 64), ProxyAuthorities: []string{"dashboard.example.ts.net:8443"}}
	if err := validatePrivateServicePin(stateA, cfg, cfg.Revision, cfg.BinarySHA256, markerB.StoreID); err != nil {
		t.Fatalf("service rejected matching synthetic marker/database pair: %v", err)
	}
	if err := validatePrivateServicePin(stateA, cfg, cfg.Revision, cfg.BinarySHA256, markerA.StoreID); err == nil {
		t.Fatal("service accepted a different store identity")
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

func TestLocalStopWaitsForWorkerLockAfterAcknowledgement(t *testing.T) {
	root, err := os.MkdirTemp("", "mc-stop-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	lock, err := localLock(root, "worker.lock", true)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", filepath.Join(root, localSocketFile))
	if err != nil {
		lock.Close()
		t.Fatal(err)
	}
	cfg := localConfig{Revision: "unknown", BinarySHA256: "synthetic-pin", Addr: "127.0.0.1:8080"}
	ready := localStatus{State: "running", Revision: cfg.Revision, BinarySHA256: cfg.BinarySHA256, Addr: cfg.Addr}
	done := make(chan struct{})
	go func() {
		defer close(done)
		closing := false
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(time.Second))
			line, err := bufio.NewReader(conn).ReadString('\n')
			if err == nil && !closing {
				_ = json.NewEncoder(conn).Encode(ready)
				if line == "stop\n" {
					closing = true
					go func() { time.Sleep(200 * time.Millisecond); listener.Close(); lock.Close() }()
				}
			}
			// During shutdown a status request can connect but get EOF.
			conn.Close()
		}
	}()
	if err := localStop(root, cfg); err != nil {
		listener.Close()
		lock.Close()
		<-done
		t.Fatalf("stop failed during shutdown: %v", err)
	}
	<-done
}
