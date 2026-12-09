//go:build !linux

package main

import (
	"fmt"
	"os"
)

// Local deployment management is only supported on Linux. Keep generic
// validation tests portable, with descriptor identity and type checks.
func privateOwner(_ os.FileInfo) bool { return true }
func openPrivateFile(path string) (*os.File, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, fmt.Errorf("state file must be regular")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil || !os.SameFile(before, after) {
		f.Close()
		return nil, fmt.Errorf("state file changed during open")
	}
	return f, nil
}
