package main

import (
	"bytes"
	"mission-control/internal/dashboard"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const snapshotA = `{"version":"1","synthetic":true,"projects":[{"id":"a","name":"Synthetic A"}],"evidence":[],"reviews":[],"tasks":[]}`
const snapshotB = `{"version":"1","synthetic":true,"projects":[{"id":"b","name":"Synthetic B"}],"evidence":[],"reviews":[],"tasks":[]}`

func TestLocalStatePinReplaceAndRollback(t *testing.T) {
	temp := t.TempDir()
	root := filepath.Join(temp, "state")
	input := filepath.Join(temp, "input.json")
	exe := filepath.Join(temp, "test-binary")
	if err := os.WriteFile(input, []byte(snapshotA), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("synthetic binary bytes"), 0o700); err != nil {
		t.Fatal(err)
	}
	geltPath := filepath.Join(temp, "gelt-health.json")
	cfg := localConfig{Version: 1, Revision: "unknown", Addr: "127.0.0.1:8080", GeltHealthPath: geltPath}
	if err := initializeLocal(root, input, exe, cfg); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadLocalConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyLocalBinary(root, cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.GeltHealthPath != geltPath {
		t.Fatal("managed configuration lost the explicit Gelt health path")
	}
	for name, want := range map[string]os.FileMode{localBinaryFile: 0o700, localSnapshotFile: 0o600, localConfigFile: 0o600} {
		info, err := os.Stat(filepath.Join(root, name))
		if err != nil || info.Mode().Perm() != want {
			t.Fatalf("%s mode: %v, %v", name, info, err)
		}
	}
	initial, err := readManagedSnapshot(root, localSnapshotFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := replaceSnapshot(root, []byte("{")); err == nil {
		t.Fatal("accepted invalid candidate")
	}
	if current, _ := readManagedSnapshot(root, localSnapshotFile); !bytes.Equal(current, initial) {
		t.Fatal("invalid replacement changed active bytes")
	}
	if err := replaceSnapshot(root, []byte(snapshotB)); err != nil {
		t.Fatal(err)
	}
	if previous, _ := readManagedSnapshot(root, localPreviousFile); !bytes.Equal(previous, initial) {
		t.Fatal("previous snapshot not preserved")
	}
	if err := rollbackSnapshot(root); err != nil {
		t.Fatal(err)
	}
	if current, _ := readManagedSnapshot(root, localSnapshotFile); !bytes.Equal(current, initial) {
		t.Fatal("rollback did not restore initial snapshot")
	}
	if err := os.WriteFile(filepath.Join(root, localSnapshotFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := rollbackSnapshot(root); err != nil {
		t.Fatal(err)
	}
	if current, _ := readManagedSnapshot(root, localSnapshotFile); !bytes.Equal(current, []byte(snapshotB)) {
		t.Fatal("corruption fallback failed")
	}
	if err := os.WriteFile(filepath.Join(root, localBinaryFile), []byte("changed"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := verifyLocalBinary(root, cfg); err == nil {
		t.Fatal("accepted changed pinned binary")
	}
}

func TestLocalInitRefusesExistingStateOrInvalidInput(t *testing.T) {
	temp := t.TempDir()
	root := filepath.Join(temp, "state")
	input := filepath.Join(temp, "input.json")
	exe := filepath.Join(temp, "test-binary")
	_ = os.WriteFile(input, []byte("{"), 0o600)
	_ = os.WriteFile(exe, []byte("synthetic binary bytes"), 0o700)
	cfg := localConfig{Version: 1, Revision: "unknown", Addr: "127.0.0.1:8080"}
	if err := initializeLocal(root, input, exe, cfg); err == nil {
		t.Fatal("accepted invalid initial snapshot")
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("invalid initial snapshot created state")
	}
	_ = os.WriteFile(input, []byte(snapshotA), 0o600)
	if err := initializeLocal(root, input, exe, cfg); err != nil {
		t.Fatal(err)
	}
	if err := initializeLocal(root, input, exe, cfg); err == nil {
		t.Fatal("overwrote existing state")
	}
}

func TestManagedSnapshotPrivacyOnEachRefresh(t *testing.T) {
	root := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, localSnapshotFile)
	if err := os.WriteFile(path, []byte(snapshotA), 0o600); err != nil {
		t.Fatal(err)
	}
	load := managedSnapshotLoader(root)
	initial, err := load()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	store := dashboard.NewStore(initial, load, func() time.Time { return now })
	if err := os.WriteFile(path, []byte(snapshotB), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Second)
	store.Refresh()
	v := store.View()
	if v.RefreshState != "failed" || v.Snapshot.Projects[0].ID != "a" {
		t.Fatalf("nonprivate input replaced last validated snapshot: %+v", v)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o750); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Second)
	store.Refresh()
	if v := store.View(); v.RefreshState != "failed" || v.Snapshot.Projects[0].ID != "a" {
		t.Fatal("nonprivate directory accepted")
	}
	if err := os.Chmod(root, 0o700); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Second)
	store.Refresh()
	if v := store.View(); v.RefreshState != "ready" || v.Snapshot.Projects[0].ID != "b" {
		t.Fatal("valid private replacement not loaded")
	}
}
