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
	before, err := os.Lstat(path)
	if path == "" || os.IsNotExist(err) {
		return View{State: "disconnected"}
	}
	if err != nil || !regular(before) {
		return invalid
	}
	f, err := openRegular(path)
	if err != nil {
		return invalid
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !regular(info) || !os.SameFile(before, info) {
		return invalid
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil || len(data) > MaxBytes {
		return invalid
	}
	return project(data, now.UTC())
}

func regular(info os.FileInfo) bool {
	return info.Mode().IsRegular() && info.Size() >= 0 && info.Size() <= MaxBytes
}
