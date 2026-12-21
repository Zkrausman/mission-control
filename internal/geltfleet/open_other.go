//go:build !linux

package geltfleet

import "os"

func openRegular(path string) (*os.File, error) { return os.Open(path) }
