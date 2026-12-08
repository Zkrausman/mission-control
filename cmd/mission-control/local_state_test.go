package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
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
	cfg := localConfig{Version: 1, Revision: "unknown", Addr: "127.0.0.1:8080"}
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
