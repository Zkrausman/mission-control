package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"mission-control/internal/dashboard"
	"mission-control/internal/localmetrics"
)

func newDashboardServer(paths []string, addr string, metricsEnabled bool, authorities []string) (net.Listener, *http.Server, error) {
	return newDashboardServerWithLoader(func() (dashboard.Snapshot, error) { return dashboard.ReadSnapshots(paths, maxSnapshotBytes) }, addr, metricsEnabled, authorities)
}

// Use the identical validated source at startup and each refresh.
func newDashboardServerWithLoader(load func() (dashboard.Snapshot, error), addr string, metricsEnabled bool, authorities []string) (net.Listener, *http.Server, error) {
	if err := requireLoopback(addr); err != nil {
		return nil, nil, err
	}
	snapshot, err := load()
	if err != nil {
		return nil, nil, err
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, nil, fmt.Errorf("listen on %s: %w", addr, err)
	}
	metrics := localmetrics.Disabled
	if metricsEnabled {
		metrics = localmetrics.New().Read
	}
	store := dashboard.NewStore(snapshot, load, time.Now)
	server := &http.Server{Handler: allowedHTTPAuthority(dashboard.NewStoreHandlerWithMetrics(store, metrics), authorities), ReadHeaderTimeout: 5 * time.Second}
	return listener, server, nil
}
func serveContext(ctx context.Context, listener net.Listener, server *http.Server) error {
	done := make(chan struct{})
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := server.Shutdown(shutdownCtx); err != nil {
				_ = server.Close()
			}
		case <-done:
		}
	}()
	err := server.Serve(listener)
	close(done)
	<-shutdownDone
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
