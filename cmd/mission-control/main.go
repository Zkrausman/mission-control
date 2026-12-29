package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"mission-control/internal/buildinfo"
	"mission-control/internal/dashboard"
	"mission-control/internal/githubmeta"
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
	case "--version", "-version", "version":
		fmt.Println("mission-control", buildinfo.String())
		return nil
	case "local":
		return runLocal(args[1:])
	case "coordination":
		return runCoordination(args[1:])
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
		knowledgeInput := flags.String("knowledge-usage", "", "explicit aggregate knowledge-usage/v1 file (disabled by default)")
		deliveryEvidenceInput := flags.String("delivery-evidence", "", "explicit delivery-evidence/v1 aggregates file (disabled by default)")
		queueView := flags.String("queue-view", "", "optional read-only fleet.runtime_queue_view.v1 file")
		geltFleet := flags.String("gelt-fleet-snapshot", "", "optional local Gelt shadow fleet export")
		geltHealthInput := flags.String("gelt-health", "", "explicit sanitized Gelt health/v1 summary file (disabled by default)")
		var proxyAuthorities proxyAuthorityFlags
		flags.Var(&proxyAuthorities, "proxy-authority", "exact DNS hostname:port of a trusted local reverse proxy (repeat up to five times)")
		if err := flags.Parse(args[1:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || len(paths) == 0 {
			return fmt.Errorf("usage: mission-control serve --snapshot FILE [--addr 127.0.0.1:8080] [--proxy-authority HOST:PORT]")
		}
		knowledge, err := knowledgePath(*knowledgeInput)
		if err != nil {
			return err
		}
		deliveryPath, err := deliveryEvidencePath(*deliveryEvidenceInput)
		if err != nil {
			return err
		}
		geltPath, err := geltHealthPath(*geltHealthInput)
		if err != nil {
			return err
		}
		listener, server, err := newDashboardServer(paths, *addr, *enableMetrics, proxyAuthorities)
		if err != nil {
			return err
		}
		defer listener.Close()
		server.Handler = knowledgeUsageHandler(server.Handler, knowledge, proxyAuthorities)
		server.Handler = deliveryEvidenceHandler(server.Handler, deliveryPath, proxyAuthorities)
		server.Handler = geltHealthHandler(server.Handler, geltPath, proxyAuthorities)
		server.Handler = allowedHTTPAuthority(dashboard.WithQueueView(server.Handler, *queueView), proxyAuthorities)
		server.Handler = geltFleetHandler(server.Handler, *geltFleet, proxyAuthorities)
		ownerLogin := ""
		if len(proxyAuthorities) > 0 {
			ownerLogin = tailscaleOwnerLogin()
		}
		readView := frictionInboxReaderForCurrentLocalState(defaultLocalState(), localFrictionReportsPath(), localFrictionDispositionPath())
		server.Handler = frictionInboxHandlerWithReader(server.Handler, proxyAuthorities, ownerLogin, readView)
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		fmt.Printf("Mission Control is serving the supplied snapshot at http://%s (loopback only)\n", listener.Addr())
		return serveContext(ctx, listener, server)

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
	return fmt.Errorf("usage: mission-control <serve|validate|github-snapshot|local|coordination|version> [options]")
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
