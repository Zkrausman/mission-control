// Package geltfleet projects an explicitly supplied local export into a public
// subset of aggregates. Paths, IDs, reasons and producer errors stay private.
package geltfleet

import (
	"io"
	"os"
	"time"
)

const MaxBytes = 4 << 20

func Read(path string, now time.Time) View {
	data, err := ReadBounded(path)
	if path == "" || os.IsNotExist(err) {
		return View{State: "disconnected"}
	}
	if err != nil {
		return invalid
	}
	return project(data, now.UTC())
}

// ReadBounded reads a local fleet export without following a final symlink.
// Only a missing initial path is reported as disconnected.
func ReadBounded(path string) ([]byte, error) {
	before, err := os.Lstat(path)
	if path == "" || os.IsNotExist(err) {
		return nil, os.ErrNotExist
	}
	if err != nil || !regular(before) {
		return nil, os.ErrInvalid
	}
	f, err := openRegular(path)
	if err != nil {
		return nil, os.ErrInvalid
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !regular(info) || !os.SameFile(before, info) {
		return nil, os.ErrInvalid
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil || len(data) > MaxBytes {
		return nil, os.ErrInvalid
	}
	return data, nil
}

func regular(info os.FileInfo) bool {
	return info.Mode().IsRegular() && info.Size() >= 0 && info.Size() <= MaxBytes
}
