package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"mission-control/internal/coordination"
	"mission-control/internal/dashboard"
)

func runCoordination(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: mission-control coordination <init|status|enqueue|reserve|start|renew|finish|cancel>")
	}
	action := args[0]
	flags := flag.NewFlagSet("coordination "+action, flag.ContinueOnError)
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	state := flags.String("state-dir", filepath.Join(home, ".local", "state", "mission-control"), "existing owner-private managed state directory")
	var id, label, outcome string
	var requested, lease uint
	switch action {
	case "init", "status":
	case "enqueue":
		flags.StringVar(&id, "id", "", "generic job identifier")
		flags.StringVar(&label, "label", "", "generic job label (not a command)")
		flags.UintVar(&requested, "requested-mib", 0, "optional estimated RAM need in MiB; 0 means unspecified")
	case "reserve", "renew":
		flags.StringVar(&id, "id", "", "generic job identifier")
		flags.UintVar(&lease, "lease-minutes", 30, "manual reservation observation validity in minutes")
	case "start", "cancel":
		flags.StringVar(&id, "id", "", "generic job identifier")
	case "finish":
		flags.StringVar(&id, "id", "", "generic job identifier")
		flags.StringVar(&outcome, "outcome", "", "observed completed, failed, or cancelled outcome")
	default:
		return fmt.Errorf("unknown coordination operation")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() != 0 || *state == "" {
		return fmt.Errorf("invalid coordination arguments")
	}
	root, err := filepath.Abs(*state)
	if err != nil {
		return err
	}
	store := coordination.NewStore(root)
	now := time.Now()
	var view coordination.View
	switch action {
	case "init":
		view, err = store.Init(now)
	case "status":
		view = store.ReadView(now)
	default:
		if id == "" {
			return fmt.Errorf("job id required")
		}
		if requested > coordination.MaxRequestedMiB || lease > 120 {
			return fmt.Errorf("reservation estimate or lease exceeds bound")
		}
		op := coordination.Operation{Action: action, ID: id, Label: label, Outcome: outcome, Lease: time.Duration(lease) * time.Minute}
		if requested > 0 {
			n := uint32(requested)
			op.RequestedMiB = &n
		}
		view, err = store.Apply(op, now)
	}
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(view)
}

// Preserve the authority gate outside the dedicated fixed-path read handler.
func managedCoordinationHandler(next http.Handler, root string, authorities []string) http.Handler {
	store := coordination.NewStore(root)
	return allowedHTTPAuthority(dashboard.WithCoordinationReadOnly(next, func() coordination.View { return store.ReadView(time.Now()) }), authorities)
}
