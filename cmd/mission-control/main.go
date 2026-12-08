package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"mission-control/internal/dashboard"
	"mission-control/internal/githubmeta"
	"mission-control/internal/localmetrics"
)

const maxSnapshotBytes = 1 << 20

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return usageError()
	}
	switch args[0] {
	case "validate":
		flags := flag.NewFlagSet("validate", flag.ContinueOnError)
		var paths snapshotFlags
		flags.Var(&paths, "snapshot", "explicit snapshot path (repeat up to five times)")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || len(paths) == 0 {
			return fmt.Errorf("usage: mission-control validate --snapshot FILE")
		}
		snapshot, err := dashboard.ReadSnapshots(paths, maxSnapshotBytes)
		if err != nil {
			return err
		}
		fmt.Printf("valid snapshot: %d projects, %d evidence records, %d reviews, %d tasks\n", len(snapshot.Projects), len(snapshot.Evidence), len(snapshot.Reviews), len(snapshot.Tasks))
		return nil
	case "serve":
		flags := flag.NewFlagSet("serve", flag.ContinueOnError)
		var paths snapshotFlags
		flags.Var(&paths, "snapshot", "explicit snapshot path (repeat up to five times)")
		addr := flags.String("addr", "127.0.0.1:8080", "loopback listen address")
		enableMetrics := flags.Bool("system-metrics", false, "opt in to aggregate local OS pressure readings")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || len(paths) == 0 {
			return fmt.Errorf("usage: mission-control serve --snapshot FILE [--addr 127.0.0.1:8080]")
		}
		if err := requireLoopback(*addr); err != nil {
			return err
		}
		snapshot, err := dashboard.ReadSnapshots(paths, maxSnapshotBytes)
		if err != nil {
			return err
		}
		listener, err := net.Listen("tcp", *addr)
		if err != nil {
			return fmt.Errorf("listen on %s: %w", *addr, err)
		}
		defer listener.Close()

		metrics := localmetrics.Disabled
		if *enableMetrics {
			metrics = localmetrics.New().Read
		}
		server := &http.Server{
			Handler:           loopbackHostOnly(dashboard.NewStoreHandlerWithMetrics(dashboard.NewStore(snapshot, func() (dashboard.Snapshot, error) { return dashboard.ReadSnapshots(paths, maxSnapshotBytes) }, time.Now), metrics)),
			ReadHeaderTimeout: 5 * time.Second,
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		go func() {
			<-ctx.Done()
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = server.Shutdown(shutdownCtx)
		}()
		fmt.Printf("Mission Control is serving the supplied snapshot at http://%s (loopback only)\n", listener.Addr())
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve dashboard: %w", err)
		}
		return nil
	case "github-snapshot":
		flags := flag.NewFlagSet("github-snapshot", flag.ContinueOnError)
		var repositories repositoryFlags
		flags.Var(&repositories, "repository", "explicit public GitHub repository in owner/name form (repeat up to five times)")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || len(repositories) == 0 {
			return fmt.Errorf("usage: mission-control github-snapshot --repository OWNER/NAME [--repository OWNER/NAME ...]")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		snapshot, err := githubmeta.NewClient().Fetch(ctx, repositories)
		if err != nil {
			return err
		}
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(snapshot); err != nil {
			return fmt.Errorf("write snapshot to stdout: %w", err)
		}
		return nil
	default:
		return usageError()
	}
}

func requireLoopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("invalid listen address %q: %w", addr, err)
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("listen address must use a loopback IP (127.0.0.1 or ::1)")
	}
	return nil
}

func usageError() error {
	return fmt.Errorf("usage: mission-control <serve|validate|github-snapshot> [options]")
}

type repositoryFlags []string

func (r *repositoryFlags) String() string { return strings.Join(*r, ",") }

func (r *repositoryFlags) Set(value string) error {
	*r = append(*r, value)
	return nil
}

type snapshotFlags []string

func (s *snapshotFlags) String() string { return strings.Join(*s, ",") }
func (s *snapshotFlags) Set(value string) error {
	if value == "" || len(*s) >= dashboard.MaxInputSnapshots {
		return fmt.Errorf("supply 1-%d explicit nonempty snapshot paths", dashboard.MaxInputSnapshots)
	}
	*s = append(*s, value)
	return nil
}

// Restrict incoming HTTP authorities to loopback, including when the caller
// provides a custom address. The server never accepts network hostnames.
func loopbackHostOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			http.Error(w, "loopback host required", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
