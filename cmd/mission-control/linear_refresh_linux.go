package main

import (
	"context"
	"os"
	"time"

	"mission-control/internal/dashboard"
	"mission-control/internal/linearfeed"
)

func refreshLinear(ctx context.Context, baseline dashboard.Snapshot) (dashboard.Snapshot, error) {
	key := os.Getenv("LINEAR_API_KEY")
	return linearfeed.Refresh(ctx, baseline, key, time.Now().UTC(), maxSnapshotBytes)
}
