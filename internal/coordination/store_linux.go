//go:build linux

package coordination

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
	"time"
)

const ledgerName = "coordination.json"
const lockName = "coordination.lock"

func ownedPrivate(f *os.File, dir bool) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("coordination state must be owner-held")
	}
	if dir {
		if !info.IsDir() || info.Mode().Perm() != 0o700 {
			return fmt.Errorf("coordination directory must be private (0700)")
		}
	} else if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
		return fmt.Errorf("coordination file must be private regular file (0600)")
	}
	return nil
}
func (s Store) openDir() (*os.File, error) {
	fd, err := syscall.Open(s.root, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "coordination directory")
	if err := ownedPrivate(f, true); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
func openAt(dir *os.File, name string, flags int, mode uint32) (*os.File, error) {
	fd, err := syscall.Openat(int(dir.Fd()), name, flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, mode)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), name)
	if err := ownedPrivate(f, false); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
func readLedger(dir *os.File, now time.Time) (Ledger, error) {
	f, err := openAt(dir, ledgerName, syscall.O_RDONLY, 0)
	if err != nil {
		return Ledger{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil {
		return Ledger{}, err
	}
	return decode(data, now)
}
func writeLedger(dir *os.File, l Ledger, now time.Time) error {
	if err := l.Validate(now); err != nil {
		return err
	}
	data, err := json.Marshal(l)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if len(data) > MaxBytes {
		return fmt.Errorf("coordination ledger size limit reached")
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	name := ".coordination-stage-" + hex.EncodeToString(nonce[:])
	f, err := openAt(dir, name, syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer syscall.Unlinkat(int(dir.Fd()), name)
	defer f.Close()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := syscall.Renameat(int(dir.Fd()), name, int(dir.Fd()), ledgerName); err != nil {
		return err
	}
	if err := dir.Sync(); err != nil {
		return fmt.Errorf("ledger replacement durability unconfirmed; inspect local status")
	}
	return nil
}
func (s Store) mutate(initial bool, op Operation, now time.Time) (View, error) {
	dir, err := s.openDir()
	if err != nil {
		return View{}, err
	}
	defer dir.Close()
	lock, err := openAt(dir, lockName, syscall.O_RDWR|syscall.O_CREAT, 0o600)
	if err != nil {
		return View{}, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return View{}, fmt.Errorf("coordination ledger busy; retry manually")
	}
	l, err := readLedger(dir, now)
	if initial {
		if !errors.Is(err, syscall.ENOENT) {
			return View{}, fmt.Errorf("coordination ledger already exists or is unavailable")
		}
		l = New(now)
	} else {
		if err != nil {
			return View{}, fmt.Errorf("coordination ledger unavailable; initialize explicitly if absent")
		}
		l, err = l.Apply(op, now)
		if err != nil {
			return View{}, err
		}
	}
	if err := writeLedger(dir, l, now); err != nil {
		return View{}, err
	}
	return l.View(now), nil
}
func (s Store) Init(now time.Time) (View, error)                { return s.mutate(true, Operation{}, now) }
func (s Store) Apply(op Operation, now time.Time) (View, error) { return s.mutate(false, op, now) }
func (s Store) ReadView(now time.Time) View {
	dir, err := s.openDir()
	if err != nil {
		return EmptyView("unavailable", "Private coordination directory unavailable", now)
	}
	defer dir.Close()
	l, err := readLedger(dir, now)
	if errors.Is(err, syscall.ENOENT) {
		return EmptyView("disabled", "Local coordination not initialized", now)
	}
	if err != nil {
		return EmptyView("unavailable", "Private coordination ledger invalid or unavailable", now)
	}
	if l.UpdatedAt.After(now) {
		return EmptyView("unavailable", "Local observation clock uncertain; retry", now)
	}
	return l.View(now)
}
