//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"mission-control/internal/dashboard"
	"mission-control/internal/fleetrefresh"
)

type fleetSourceFlags []string

func (f *fleetSourceFlags) String() string { return strings.Join(*f, ", ") }
func (f *fleetSourceFlags) Set(value string) error {
	if len(*f) >= 3 {
		return fmt.Errorf("at most three project mappings are allowed")
	}
	*f = append(*f, value)
	return nil
}

type snapshotBuilder func(context.Context, dashboard.Snapshot) (dashboard.Snapshot, error)

// collectSnapshot does not write until the exact candidate has been
// reviewed. It rechecks the active bytes under the existing management lock.
func collectSnapshot(ctx context.Context, root string, build snapshotBuilder, preview io.Writer, review func([]byte) (bool, error)) error {
	original, err := readManagedSnapshot(root, localSnapshotFile)
	if err != nil {
		return fmt.Errorf("active snapshot unavailable or invalid")
	}
	baseline, err := dashboard.DecodeSnapshot(original)
	if err != nil {
		return fmt.Errorf("active snapshot unavailable or invalid")
	}
	candidate, err := build(ctx, baseline)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(candidate, "", "  ")
	if err != nil || len(data)+1 > maxSnapshotBytes {
		return fmt.Errorf("candidate exceeds snapshot bounds")
	}
	data = append(data, '\n')
	if _, err := dashboard.DecodeSnapshot(data); err != nil {
		return fmt.Errorf("candidate failed validation")
	}
	if preview != nil {
		_, err := preview.Write(data)
		return err
	}
	if review == nil {
		return fmt.Errorf("interactive review is required")
	}
	approved, err := review(data)
	if err != nil {
		return fmt.Errorf("interactive review unavailable")
	}
	if !approved {
		return fmt.Errorf("candidate not published")
	}
	lock, err := localLock(root, "management.lock", false)
	if err != nil {
		return fmt.Errorf("management lock unavailable")
	}
	defer lock.Close()
	current, err := readManagedSnapshot(root, localSnapshotFile)
	if err != nil || !bytes.Equal(current, original) {
		return fmt.Errorf("active snapshot changed during review; collect again")
	}
	// This is the same validated atomic replace and rollback checkpoint used by
	// local replace. No service or other state is changed.
	if err := replaceSnapshot(root, data); err != nil {
		return err
	}
	return nil
}

func runFleetRefresh(root string, values []string, preview bool) error {
	sources, err := fleetrefresh.ParseSources(values)
	if err != nil {
		return err
	}
	return runReviewedRefresh(root, preview, func(ctx context.Context, baseline dashboard.Snapshot) (dashboard.Snapshot, error) {
		return fleetrefresh.Build(ctx, baseline, sources, fleetrefresh.GitHubCLI{}, time.Now)
	})
}

func runReviewedRefresh(root string, preview bool, build snapshotBuilder) error {
	var review func([]byte) (bool, error)
	if !preview {
		tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
		if err != nil {
			return fmt.Errorf("interactive terminal required; use --preview for a read-only candidate")
		}
		defer tty.Close()
		review = func(data []byte) (bool, error) {
			if _, err := fmt.Fprintln(tty, "Private candidate for review. Existing fleet signals retain their source timestamps."); err != nil {
				return false, err
			}
			if _, err := tty.Write(data); err != nil {
				return false, err
			}
			if _, err := fmt.Fprint(tty, "Type publish to replace the active snapshot, or anything else to cancel: "); err != nil {
				return false, err
			}
			answer, err := bufio.NewReader(tty).ReadString('\n')
			return strings.TrimSpace(answer) == "publish", err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var output io.Writer
	if preview {
		output = os.Stdout
	}
	if err := collectSnapshot(ctx, root, build, output, review); err != nil {
		return err
	}
	if !preview {
		fmt.Println("Validated snapshot installed; refresh the dashboard to read it. Use local rollback to restore the previous snapshot.")
	}
	return nil
}
