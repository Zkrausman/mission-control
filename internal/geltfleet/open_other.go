//go:build !unix

package geltfleet

import "os"

func openRegular(path string) (*os.File, error) { return nil, os.ErrInvalid }
