package knowledgeusage

import (
	"fmt"
	"io"
	"os"
	"time"
)

// ReadFile reads one operator-selected bounded regular file. The normalized
// typed result is the only payload; neither filename nor raw bytes are exposed.
func ReadFile(path string, now time.Time) (Snapshot, error) {
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || before.Size() > MaxBytes {
		return Snapshot{}, fmt.Errorf("knowledge usage file unavailable or invalid")
	}
	f, err := openRegular(path)
	if err != nil {
		return Snapshot{}, fmt.Errorf("knowledge usage file unavailable")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(before, info) || info.Size() > MaxBytes {
		return Snapshot{}, fmt.Errorf("knowledge usage file changed or exceeds bound")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil {
		return Snapshot{}, fmt.Errorf("knowledge usage file read unavailable")
	}
	return Decode(data, now)
}
func ReadView(path string, now time.Time) View {
	if path == "" {
		return EmptyView("disabled", "Knowledge usage input not configured", now)
	}
	s, err := ReadFile(path, now)
	if err != nil {
		return EmptyView("unavailable", "Configured knowledge usage snapshot unavailable or invalid", now)
	}
	return s.View(now)
}
