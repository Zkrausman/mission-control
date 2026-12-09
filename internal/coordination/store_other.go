//go:build !linux

package coordination

import (
	"fmt"
	"time"
)

func (s Store) Init(now time.Time) (View, error) {
	return View{}, fmt.Errorf("local coordination supported on Linux only")
}
func (s Store) Apply(op Operation, now time.Time) (View, error) {
	return View{}, fmt.Errorf("local coordination supported on Linux only")
}
func (s Store) ReadView(now time.Time) View {
	return EmptyView("unavailable", "Local coordination supported on Linux only", now)
}
