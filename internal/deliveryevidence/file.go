package deliveryevidence

import (
	"errors"
	"io"
	"os"
	"time"
)

// View contains only the validated aggregate or generic availability. It
// intentionally omits the configured filename and any unvalidated bytes.
type View struct {
	State     string    `json:"state"`
	ReadAt    time.Time `json:"read_at"`
	Freshness string    `json:"freshness"`
	Snapshot  *Snapshot `json:"snapshot,omitempty"`
	Reason    string    `json:"reason,omitempty"`
}

func ReadFile(path string, now time.Time) (Snapshot, error) {
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || before.Size() > MaxBytes {
		return Snapshot{}, errors.New("delivery evidence input unavailable or invalid")
	}
	f, err := openRegular(path)
	if err != nil {
		return Snapshot{}, errors.New("delivery evidence input unavailable")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(before, info) || info.Size() > MaxBytes {
		return Snapshot{}, errors.New("delivery evidence input changed or exceeds bound")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil {
		return Snapshot{}, errors.New("delivery evidence input unavailable")
	}
	return Decode(data, now)
}
func ReadView(path string, now time.Time) View {
	v := View{State: "disabled", ReadAt: now.UTC(), Freshness: "unknown", Reason: "Delivery evidence input not configured"}
	if path == "" {
		return v
	}
	s, err := ReadFile(path, now)
	if err != nil {
		v.State = "unavailable"
		v.Reason = "Configured delivery evidence input unavailable or invalid"
		return v
	}
	return View{State: "ready", ReadAt: now.UTC(), Freshness: s.Freshness(now), Snapshot: &s}
}
