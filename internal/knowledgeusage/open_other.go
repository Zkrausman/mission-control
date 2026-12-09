//go:build !linux

package knowledgeusage

import "os"

func openRegular(path string) (*os.File, error) { return os.Open(path) }
