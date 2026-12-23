//go:build !linux

package gelthealth

import "os"

func openRegular(path string) (*os.File, error) { return os.Open(path) }
