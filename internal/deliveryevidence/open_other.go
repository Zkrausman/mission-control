//go:build !linux

package deliveryevidence

import (
	"errors"
	"os"
)

// Fail closed where the supported Linux bounded/no-follow reader is absent.
func openRegular(path string) (*os.File, error) {
	return nil, errors.New("delivery evidence file reading unsupported on this platform")
}
