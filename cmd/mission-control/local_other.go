//go:build !linux

package main

import "fmt"

func runLocal(args []string) error {
	return fmt.Errorf("local deployment management is supported on Linux; use serve directly on this OS")
}
