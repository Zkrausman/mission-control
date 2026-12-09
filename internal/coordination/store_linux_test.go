//go:build linux

package coordination

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestPrivateLedgerPersistsAndReadIsNonMutating(t *testing.T) {
	root := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	s := NewStore(root)
	now := fixtureTime
	if v := s.ReadView(now); v.State != "disabled" {
		t.Fatalf("absent: %+v", v)
	}
	for _, name := range []string{ledgerName, lockName} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatal("read created state")
		}
	}
	if _, err := s.Init(now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(Operation{Action: "enqueue", ID: "test", Label: "Synthetic build"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(Operation{Action: "reserve", ID: "test", Lease: time.Minute}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(Operation{Action: "start", ID: "test"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(Operation{Action: "finish", ID: "test", Outcome: "completed"}, now); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ledgerName)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if v := NewStore(root).ReadView(now); v.State != "ready" || len(v.History) != 1 || v.History[0].State != "completed" {
		t.Fatalf("history not persistent: %+v", v)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("read changed ledger")
	}
	if _, err := s.Init(now); err == nil {
		t.Fatal("init replaced ledger")
	}
	for _, name := range []string{ledgerName, lockName} {
		info, err := os.Stat(filepath.Join(root, name))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatal("nonprivate state file")
		}
	}
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	if v := s.ReadView(now); v.State != "unavailable" || len(v.History) != 0 {
		t.Fatal("nonprivate ledger displayed")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o750); err != nil {
		t.Fatal(err)
	}
	if v := s.ReadView(now); v.State != "unavailable" {
		t.Fatal("nonprivate root accepted")
	}
	if err := os.Chmod(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if v := s.ReadView(now); v.State != "unavailable" || len(v.History) != 0 {
		t.Fatal("invalid ledger displayed")
	}
}
func TestConcurrentMutationRequiresManualRetry(t *testing.T) {
	root := filepath.Join(t.TempDir(), "state")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	s := NewStore(root)
	now := fixtureTime
	if _, err := s.Init(now); err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(root, lockName), os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apply(Operation{Action: "enqueue", ID: "one", Label: "Synthetic"}, now); err == nil {
		t.Fatal("concurrent mutation accepted")
	}
	if v := s.ReadView(now); v.State != "ready" || len(v.Queue) != 0 {
		t.Fatal("busy mutation changed ledger")
	}
}
