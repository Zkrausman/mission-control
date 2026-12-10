package gelthealth

import (
	"fmt"
	"io"
	"os"
	"time"
)

// ReadFile accepts one explicitly configured, bounded regular file. Only the
// validated aggregate is returned; file names and raw input stay private.
func ReadFile(path string, now time.Time) (Snapshot, error) {
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || before.Size() < 0 || before.Size() > MaxBytes {
		return Snapshot{}, fmt.Errorf("Gelt health input unavailable or invalid")
	}
	f, err := openRegular(path)
	if err != nil {
		return Snapshot{}, fmt.Errorf("Gelt health input unavailable")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(before, info) || info.Size() < 0 || info.Size() > MaxBytes {
		return Snapshot{}, fmt.Errorf("Gelt health input changed or exceeds bound")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil || len(data) > MaxBytes {
		return Snapshot{}, fmt.Errorf("Gelt health input unavailable or invalid")
	}
	return Decode(data, now)
}

func ReadView(path string, now time.Time) View {
	if path == "" {
		return EmptyView("disabled", "Gelt health input not configured", now)
	}
	snapshot, err := ReadFile(path, now)
	if err != nil {
		return EmptyView("unavailable", "Configured Gelt health summary unavailable or invalid", now)
	}
	return snapshot.View(now)
}
