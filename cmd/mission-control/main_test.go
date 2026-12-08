package main

import "testing"

func TestRequireLoopback(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8080", "[::1]:8080"} {
		if err := requireLoopback(addr); err != nil {
			t.Errorf("requireLoopback(%q): %v", addr, err)
		}
	}
	for _, addr := range []string{"0.0.0.0:8080", "192.0.2.10:8080", "localhost:8080", "not-an-address"} {
		if err := requireLoopback(addr); err == nil {
			t.Errorf("requireLoopback(%q) accepted non-loopback address", addr)
		}
	}
}
