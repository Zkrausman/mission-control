//go:build linux

package main

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

const localSocketFile = "control.sock"
const localLogFile = "server.log"

type localStatus struct {
	State        string `json:"state"`
	Revision     string `json:"revision"`
	BinarySHA256 string `json:"binary_sha256"`
	Addr         string `json:"addr"`
}

func runLocal(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: mission-control local <init|start|status|stop|replace|rollback|refresh-snapshot|refresh-linear|import-dispositions|migrate-friction|sync-friction|rollback-friction-store|serve-private>")
	}
	action := args[0]
	flags := flag.NewFlagSet("local "+action, flag.ContinueOnError)
	state := flags.String("state-dir", defaultLocalState(), "private local state directory")
	input := ""
	addr := "127.0.0.1:8080"
	metrics := false
	knowledgeInput := ""
	deliveryInput := ""
	dryRun := false
	apply := false
	expectedRevision := ""
	expectedBinarySHA256 := ""
	expectedStoreID := ""
	autoSyncFriction := false
	expectedListen := ""
	expectedAuthority := ""
	geltHealthInput := ""
	var authorities proxyAuthorityFlags
	var fleetProjects fleetSourceFlags
	previewFleet := false
	switch action {
	case "init":
		flags.StringVar(&input, "snapshot", "", "explicit validated snapshot input")
		flags.StringVar(&addr, "addr", addr, "fixed loopback listen address")
		flags.BoolVar(&metrics, "system-metrics", false, "opt in to local aggregate metrics")
		flags.StringVar(&knowledgeInput, "knowledge-usage", "", "explicit aggregate knowledge-usage/v1 file (disabled by default)")
		flags.StringVar(&deliveryInput, "delivery-evidence", "", "explicit delivery evidence aggregates file")
		flags.StringVar(&geltHealthInput, "gelt-health", "", "explicit sanitized Gelt health/v1 summary file")
		flags.Var(&authorities, "proxy-authority", "trusted exact local reverse proxy authority")
	case "replace":
		flags.StringVar(&input, "snapshot", "", "explicit replacement snapshot")
	case "refresh-linear":
		flags.BoolVar(&previewFleet, "preview", false, "print the private candidate without replacing the snapshot")
	case "refresh-snapshot":
		flags.Var(&fleetProjects, "project", "approved NAME=OWNER/REPOSITORY mapping, repeated for Gelt, Brain and Mission Control")
		flags.BoolVar(&previewFleet, "preview", false, "print the private candidate without replacing the snapshot")
	case "import-dispositions":
		flags.StringVar(&input, "file", "", "owner-private friction disposition import file")
		flags.BoolVar(&dryRun, "dry-run", false, "preview import without writing the disposition store")
	case "migrate-friction":
		flags.StringVar(&input, "reports", localFrictionReportsPath(), "append-only local friction report source")
		flags.BoolVar(&dryRun, "dry-run", false, "preview full-source migration without writing the store")
	case "sync-friction":
		flags.StringVar(&input, "reports", localFrictionReportsPath(), "append-only local friction report source")
		flags.BoolVar(&dryRun, "dry-run", false, "preview a full-source sync without writing the store")
	case "rollback-friction-store":
		flags.BoolVar(&apply, "apply", false, "replay dispositions and switch back to the legacy sidecar")
	case "serve-private":
		flags.StringVar(&expectedRevision, "revision", "", "required clean source revision pin")
		flags.StringVar(&expectedBinarySHA256, "binary-sha256", "", "required binary checksum pin")
		flags.StringVar(&expectedStoreID, "store-id", "", "required friction SQLite store identity pin")
		flags.BoolVar(&autoSyncFriction, "auto-sync-friction", false, "sync the provisioned friction store while serving")
		flags.StringVar(&expectedListen, "expected-listen", "", "required fixed loopback address pin for automatic sync")
		flags.StringVar(&expectedAuthority, "expected-proxy-authority", "", "required exact tailnet authority pin for automatic sync")
	case "start", "status", "stop", "rollback", "worker":
	default:
		return fmt.Errorf("unknown local operation")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 || *state == "" {
		return fmt.Errorf("invalid local operation arguments")
	}
	root, err := filepath.Abs(*state)
	if err != nil {
		return err
	}
	if len(filepath.Join(root, localSocketFile)) >= 108 {
		return fmt.Errorf("state path too long for local control socket")
	}
	if action == "init" {
		if input == "" {
			return fmt.Errorf("local init requires --snapshot")
		}
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		knowledge, err := knowledgePath(knowledgeInput)
		if err != nil {
			return err
		}
		deliveryPath, err := deliveryEvidencePath(deliveryInput)
		if err != nil {
			return err
		}
		geltPath, err := geltHealthPath(geltHealthInput)
		if err != nil {
			return err
		}
		rev, mod := localRevision()
		cfg := localConfig{Version: 1, Revision: rev, Modified: mod, Addr: addr, ProxyAuthorities: authorities, SystemMetrics: metrics, KnowledgeUsagePath: knowledge, DeliveryEvidencePath: deliveryPath, GeltHealthPath: geltPath}
		if err := initializeLocal(root, input, exe, cfg); err != nil {
			return err
		}
		fmt.Println("Initialized private local state; binary and snapshot pinned")
		return nil
	}
	cfg, err := loadLocalConfig(root)
	if err != nil {
		return err
	}
	if action == "refresh-linear" {
		return runReviewedRefresh(root, previewFleet, refreshLinear)
	}
	if action == "refresh-snapshot" {
		return runFleetRefresh(root, fleetProjects, previewFleet)
	}
	if action == "worker" {
		return runLocalWorker(root, cfg, false, "", "", "", false)
	}
	if action == "serve-private" {
		if err := validatePrivateServicePin(root, cfg, expectedRevision, expectedBinarySHA256, expectedStoreID); err != nil {
			return err
		}
		if autoSyncFriction {
			if err := validatePrivateSyncConfig(cfg, expectedListen, expectedAuthority); err != nil {
				return err
			}
		} else if expectedListen != "" || expectedAuthority != "" {
			return fmt.Errorf("service address and authority pins require auto-sync-friction")
		}
		return runLocalWorker(root, cfg, true, expectedRevision, expectedBinarySHA256, expectedStoreID, autoSyncFriction)
	}
	lock, err := localLock(root, "management.lock", false)
	if err != nil {
		return err
	}
	defer lock.Close()
	switch action {
	case "start":
		return localStart(root, cfg)
	case "status":
		status, err := controlRequest(root, cfg, "status")
		if isStopped(err) {
			stopped, lockErr := workerStopped(root)
			if lockErr != nil {
				return lockErr
			}
			if !stopped {
				return fmt.Errorf("worker lock held but control socket unavailable")
			}
			status = localStatus{State: "stopped", Revision: cfg.Revision, BinarySHA256: cfg.BinarySHA256, Addr: cfg.Addr}
		} else if err != nil {
			return err
		}
		return printStatus(status)
	case "stop":
		return localStop(root, cfg)
	case "replace":
		if input == "" {
			return fmt.Errorf("local replace requires --snapshot")
		}
		data, err := snapshotBytes(input)
		if err != nil {
			return err
		}
		if err := replaceSnapshot(root, data); err != nil {
			return err
		}
		fmt.Println("Validated snapshot installed; refresh dashboard to read it")
		return nil
	case "rollback":
		if err := rollbackSnapshot(root); err != nil {
			return err
		}
		fmt.Println("Previous validated snapshot restored; refresh dashboard to read it")
		return nil
	case "import-dispositions":
		if input == "" {
			return fmt.Errorf("local import-dispositions requires --file")
		}
		// The management lock acquired above serializes sidecar read/merge/write
		// across local importer invocations.
		_, marked, markerErr := readFrictionStorageMode(root)
		if markerErr != nil {
			return markerErr
		}
		var summary frictionDispositionImportSummary
		if marked {
			summary, err = importFrictionDispositionsSQLite(root, input, dryRun)
		} else {
			summary, err = importFrictionDispositions(root, input, dryRun)
		}
		if err != nil {
			return err
		}
		writeFrictionDispositionImportSummary(os.Stdout, summary, dryRun)
		return nil
	case "migrate-friction":
		if input == "" {
			return fmt.Errorf("local migrate-friction requires --reports")
		}
		if !dryRun {
			workerLock, err := lockWorkerForFrictionStoreChange(root)
			if err != nil {
				return err
			}
			defer workerLock.Close()
		}
		summary, err := migrateFrictionSQLite(root, input, localFrictionDispositionsPath(root), dryRun)
		if err != nil {
			return err
		}
		writeFrictionSQLiteImportSummary(os.Stdout, summary, dryRun)
		return nil
	case "sync-friction":
		if input == "" {
			return fmt.Errorf("local sync-friction requires --reports")
		}
		summary, err := syncFrictionSQLite(root, input, dryRun)
		if err != nil {
			return err
		}
		writeFrictionSQLiteImportSummary(os.Stdout, summary, dryRun)
		return nil
	case "rollback-friction-store":
		if apply {
			workerLock, err := lockWorkerForFrictionStoreChange(root)
			if err != nil {
				return err
			}
			defer workerLock.Close()
		}
		count, err := rollbackFrictionSQLite(root, localFrictionReportsPath(), apply)
		if err != nil {
			return err
		}
		if apply {
			fmt.Fprintf(os.Stdout, "Replayed %d disposition records; SQLite database retained\n", count)
		} else {
			fmt.Fprintf(os.Stdout, "Preview: %d disposition records would be replayed; no store changed\n", count)
		}
		return nil
	}
	return fmt.Errorf("unknown local operation")
}

func validatePrivateServicePin(root string, cfg localConfig, revision, binarySHA256, storeID string) error {
	revisionBytes, revisionErr := hex.DecodeString(revision)
	hashBytes, hashErr := hex.DecodeString(binarySHA256)
	if revisionErr != nil || len(revisionBytes) != 20 || hashErr != nil || len(hashBytes) != 32 || !validFrictionStoreID(storeID) || cfg.Modified || cfg.Revision != revision || cfg.BinarySHA256 != binarySHA256 || !hasTailscaleServeAuthority(cfg.ProxyAuthorities) {
		return fmt.Errorf("private service revision or binary pin mismatch")
	}
	marker, marked, err := readFrictionStorageMode(root)
	if err != nil || !marked || marker.StoreID != storeID {
		return fmt.Errorf("private service friction store pin mismatch")
	}
	return nil
}

func validatePrivateSyncConfig(cfg localConfig, listen, authority string) error {
	if listen == "" || cfg.Addr != listen || requireLoopback(listen) != nil {
		return fmt.Errorf("private service loopback address pin mismatch")
	}
	_, port, err := net.SplitHostPort(listen)
	if err != nil || !validPort(port) || len(cfg.ProxyAuthorities) != 1 || cfg.ProxyAuthorities[0] != authority || !validTailscaleServeAuthority(authority) {
		return fmt.Errorf("private service tailnet authority pin mismatch")
	}
	return nil
}

func hasTailscaleServeAuthority(authorities []string) bool {
	for _, authority := range authorities {
		if validTailscaleServeAuthority(authority) {
			return true
		}
	}
	return false
}

func waitForTailscaleOwnerLogin(ctx context.Context, lookup func() string, retryInterval time.Duration) (string, error) {
	if lookup == nil || retryInterval <= 0 {
		return "", errors.New("invalid tailnet identity wait configuration")
	}
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		login := lookup()
		if validTailscaleLogin(login) {
			return login, nil
		}
		timer := time.NewTimer(retryInterval)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return "", ctx.Err()
		case <-timer.C:
		}
	}
}

func printStatus(status localStatus) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(status)
}

func localLock(root, name string, nonblock bool) (*os.File, error) {
	path := filepath.Join(root, name)
	if info, err := os.Lstat(path); err == nil && (!info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0) {
		return nil, fmt.Errorf("invalid local lock file")
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	mode := syscall.LOCK_EX
	if nonblock {
		mode |= syscall.LOCK_NB
	}
	if err := syscall.Flock(int(file.Fd()), mode); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}

func workerStopped(root string) (bool, error) {
	lock, err := localLock(root, "worker.lock", true)
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	lock.Close()
	return true, nil
}

// Store switches hold the same exclusive lifetime lock used by both the
// managed worker and the direct systemd entry point. This closes the gap
// between checking that the worker is stopped and installing the marker.
func lockWorkerForFrictionStoreChange(root string) (*os.File, error) {
	lock, err := localLock(root, "worker.lock", true)
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
		return nil, fmt.Errorf("stop the private worker before switching the friction store")
	}
	if err != nil {
		return nil, err
	}
	return lock, nil
}

func isStopped(err error) bool {
	return errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED)
}

func controlRequest(root string, cfg localConfig, request string) (localStatus, error) {
	conn, err := net.DialTimeout("unix", filepath.Join(root, localSocketFile), time.Second)
	if err != nil {
		return localStatus{}, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	if _, err := io.WriteString(conn, request+"\n"); err != nil {
		return localStatus{}, err
	}
	var status localStatus
	if err := json.NewDecoder(io.LimitReader(conn, 4096)).Decode(&status); err != nil {
		return status, err
	}
	if status.BinarySHA256 != cfg.BinarySHA256 || status.Revision != cfg.Revision || status.Addr != cfg.Addr || status.State != "running" {
		return status, fmt.Errorf("local worker identity did not match configured pin")
	}
	return status, nil
}

func localStart(root string, cfg localConfig) error {
	if err := verifyLocalBinary(root, cfg); err != nil {
		return err
	}
	if _, err := readManagedSnapshot(root, localSnapshotFile); err != nil {
		return fmt.Errorf("active snapshot invalid; run local rollback")
	}
	status, err := controlRequest(root, cfg, "status")
	if err == nil {
		return printStatus(status)
	}
	if !isStopped(err) {
		return err
	}
	stopped, err := workerStopped(root)
	if err != nil {
		return err
	}
	if !stopped {
		return fmt.Errorf("worker lock held but control socket unavailable")
	}
	logPath := filepath.Join(root, localLogFile)
	if info, err := os.Lstat(logPath); err == nil && (!info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0) {
		return fmt.Errorf("invalid local log file")
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	// No shell, arbitrary command or environment-supplied executable. Launch
	// only the private, checksum-verified Mission Control binary.
	cmd := exec.Command(filepath.Join(root, localBinaryFile), "local", "worker", "--state-dir", root)
	cmd.Stdin = nil
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := cmd.Process.Release(); err != nil {
		return err
	}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		status, err := controlRequest(root, cfg, "status")
		if err == nil {
			return printStatus(status)
		}
		if !isStopped(err) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("local worker did not become ready; inspect server.log")
}

func localStop(root string, cfg localConfig) error {
	status, err := controlRequest(root, cfg, "status")
	if isStopped(err) {
		stopped, lockErr := workerStopped(root)
		if lockErr != nil {
			return lockErr
		}
		if !stopped {
			return fmt.Errorf("worker lock held but control socket unavailable")
		}
		return printStatus(localStatus{State: "stopped", Revision: cfg.Revision, BinarySHA256: cfg.BinarySHA256, Addr: cfg.Addr})
	}
	if err != nil {
		return err
	}
	if _, err := controlRequest(root, cfg, "stop"); err != nil {
		stopped, lockErr := workerStopped(root)
		if lockErr != nil {
			return lockErr
		}
		if !stopped {
			return err
		}
		status.State = "stopped"
		return printStatus(status)
	}
	// The acknowledged stop may close the socket while a new status request
	// is being accepted. Wait for the lifetime lock, not a closing socket.
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		stopped, err := workerStopped(root)
		if err != nil {
			return err
		}
		if stopped {
			status.State = "stopped"
			return printStatus(status)
		}
		time.Sleep(100 * time.Millisecond)
	}

	return fmt.Errorf("local worker did not stop")
}

func runLocalWorker(root string, cfg localConfig, requireSQLite bool, expectedRevision, expectedBinarySHA256, expectedStoreID string, autoSyncFriction bool) error {
	lock, err := localLock(root, "worker.lock", true)
	if err != nil {
		return fmt.Errorf("local worker already holds lock or lock unavailable: %w", err)
	}
	defer lock.Close()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := verifyLocalBinary(root, cfg); err != nil {
		return err
	}
	if autoSyncFriction {
		revision, modified := localRevision()
		if os.Geteuid() == 0 || !requireSQLite || modified || revision != expectedRevision {
			return fmt.Errorf("private service binary revision mismatch")
		}
	}
	if _, err := readManagedSnapshot(root, localSnapshotFile); err != nil {
		return fmt.Errorf("active snapshot invalid; run local rollback")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	current, err := os.Stat(exe)
	if err != nil {
		return err
	}
	pinned, err := os.Stat(filepath.Join(root, localBinaryFile))
	if err != nil {
		return err
	}
	if !os.SameFile(current, pinned) {
		return fmt.Errorf("worker must be the pinned binary")
	}
	ownerLogin := ""
	if len(cfg.ProxyAuthorities) > 0 {
		if requireSQLite {
			ownerLogin, err = waitForTailscaleOwnerLogin(ctx, tailscaleOwnerLogin, 15*time.Second)
			if err != nil {
				return fmt.Errorf("private service stopped before tailnet identity became available")
			}
		} else {
			ownerLogin = tailscaleOwnerLogin()
		}
	}
	if autoSyncFriction {
		if err := recoverPrivateFrictionStore(ctx, root, expectedStoreID); err != nil {
			return err
		}
	}
	readView, closeFrictionReader, marker, marked, err := frictionInboxReaderForLocalState(root, localFrictionReportsPath(), localFrictionDispositionsPath(root))
	if err != nil {
		return err
	}
	defer closeFrictionReader()
	if requireSQLite && (!marked || cfg.Modified || cfg.Revision != expectedRevision || cfg.BinarySHA256 != expectedBinarySHA256 || marker.StoreID != expectedStoreID || !hasTailscaleServeAuthority(cfg.ProxyAuthorities)) {
		return fmt.Errorf("private service store or release pin mismatch")
	}
	if marked && localFrictionReportsPath() == "" {
		return fmt.Errorf("private friction report source unavailable")
	}
	listener, server, err := newDashboardServerWithLoader(managedSnapshotLoader(root), cfg.Addr, cfg.SystemMetrics, cfg.ProxyAuthorities)
	if err != nil {
		return err
	}
	defer listener.Close()
	// Keep the existing authority guard outside the optional read-only ledger.
	server.Handler = managedCoordinationHandler(server.Handler, root, cfg.ProxyAuthorities)
	socket := filepath.Join(root, localSocketFile)
	if info, err := os.Lstat(socket); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return fmt.Errorf("local control path is not a socket")
		}
		if err := os.Remove(socket); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	control, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer control.Close()
	if err := os.Chmod(socket, 0o600); err != nil {
		return err
	}
	if autoSyncFriction {
		// Check the worker, release, store, listener and tailnet identity before
		// starting any write. This only syncs an existing store.
		monitor := startFrictionServiceSync(ctx, root, localFrictionReportsPath(), expectedStoreID)
		defer func() { cancel(); <-monitor.done }()
		read := readView
		readView = func(view string, cursor frictionCursor, filter frictionInboxFilter) frictionInboxView {
			if !monitor.healthy.Load() {
				return unavailableFrictionSQLiteView(view)
			}
			result := read(view, cursor, filter)
			if !monitor.healthy.Load() {
				return unavailableFrictionSQLiteView(view)
			}
			return result
		}
	}
	server.Handler = knowledgeUsageHandler(server.Handler, cfg.KnowledgeUsagePath, cfg.ProxyAuthorities)
	server.Handler = deliveryEvidenceHandler(server.Handler, cfg.DeliveryEvidencePath, cfg.ProxyAuthorities)
	server.Handler = geltHealthHandler(server.Handler, cfg.GeltHealthPath, cfg.ProxyAuthorities)
	server.Handler = frictionInboxHandlerWithReader(server.Handler, cfg.ProxyAuthorities, ownerLogin, readView)
	status := localStatus{State: "running", Revision: cfg.Revision, BinarySHA256: cfg.BinarySHA256, Addr: cfg.Addr}
	go func() {
		for {
			conn, err := control.Accept()
			if err != nil {
				cancel()
				return
			}
			// Only a bounded pair of local lifecycle verbs over a private Unix socket.
			_ = conn.SetDeadline(time.Now().Add(time.Second))
			line, err := bufio.NewReader(io.LimitReader(conn, 32)).ReadString('\n')
			if err == nil && (line == "status\n" || line == "stop\n") {
				_ = json.NewEncoder(conn).Encode(status)
				if line == "stop\n" {
					cancel()
				}
			}
			_ = conn.Close()
		}
	}()
	fmt.Println("Private Mission Control local worker ready")
	return serveContext(ctx, listener, server)
}
