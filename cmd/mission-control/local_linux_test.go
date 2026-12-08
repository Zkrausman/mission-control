//go:build linux

package main

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalStopWaitsForWorkerLockAfterAcknowledgement(t *testing.T) {
	root, err := os.MkdirTemp("", "mc-stop-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	lock, err := localLock(root, "worker.lock", true)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", filepath.Join(root, localSocketFile))
	if err != nil {
		lock.Close()
		t.Fatal(err)
	}
	cfg := localConfig{Revision: "unknown", BinarySHA256: "synthetic-pin", Addr: "127.0.0.1:8080"}
	ready := localStatus{State: "running", Revision: cfg.Revision, BinarySHA256: cfg.BinarySHA256, Addr: cfg.Addr}
	done := make(chan struct{})
	go func() {
		defer close(done)
		closing := false
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(time.Second))
			line, err := bufio.NewReader(conn).ReadString('\n')
			if err == nil && !closing {
				_ = json.NewEncoder(conn).Encode(ready)
				if line == "stop\n" {
					closing = true
					go func() { time.Sleep(200 * time.Millisecond); listener.Close(); lock.Close() }()
				}
			}
			// During shutdown a status request can connect but get EOF.
			conn.Close()
		}
	}()
	if err := localStop(root, cfg); err != nil {
		listener.Close()
		lock.Close()
		<-done
		t.Fatalf("stop failed during shutdown: %v", err)
	}
	<-done
}
