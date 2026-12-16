//go:build linux

package main

import (
	"context"
	"errors"
	"log"
	"os"
	"sync/atomic"
	"time"
)

const (
	frictionSyncPoll  = 5 * time.Second
	frictionSyncAudit = 5 * time.Minute
	frictionSyncRetry = 30 * time.Second
)

// Only metadata is used to schedule syncs. The sync itself verifies the full
// source prefix and commits the report rows and checkpoint in one transaction.
type frictionSourceStamp struct{ info os.FileInfo }

func frictionSourceStampAt(path string) (frictionSourceStamp, error) {
	if path == "" || !safeFrictionPathParents(path) {
		return frictionSourceStamp{}, errors.New("friction source unavailable")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || !privateOwner(info) {
		return frictionSourceStamp{}, errors.New("friction source unavailable")
	}
	return frictionSourceStamp{info}, nil
}

func (s frictionSourceStamp) equal(other frictionSourceStamp) bool {
	if s.info == nil || other.info == nil {
		return s.info == nil && other.info == nil
	}
	return os.SameFile(s.info, other.info) && s.info.Size() == other.info.Size() && s.info.ModTime().Equal(other.info.ModTime())
}

type frictionSyncTracker struct {
	stamp      frictionSourceStamp
	lastAudit  time.Time
	retryAt    time.Time
	retryDelay time.Duration
	healthy    atomic.Bool
	source     func() (frictionSourceStamp, error)
	sync       func(context.Context) (frictionSQLiteImportSummary, error)
}

// step is called serially. A failed or racing import hides inbox data until a
// successful retry. No migration or legacy fallback is attempted here.
func (t *frictionSyncTracker) step(ctx context.Context, clock func() time.Time) {
	now := clock()
	if ctx.Err() != nil || (!t.retryAt.IsZero() && now.Before(t.retryAt)) {
		return
	}
	before, err := t.source()
	if err == nil && t.healthy.Load() && t.stamp.equal(before) && now.Sub(t.lastAudit) < frictionSyncAudit {
		return
	}
	// Never present the old inbox as current while a changed source is being
	// checked, or while a failed import is awaiting retry.
	t.healthy.Store(false)
	if err == nil {
		var summary frictionSQLiteImportSummary
		summary, err = t.sync(ctx)
		if err == nil {
			var after frictionSourceStamp
			after, err = t.source()
			if err == nil && (!before.equal(after) || summary.PendingAppend) {
				err = errors.New("friction source changed during sync")
			}
		}
	}
	if err != nil {
		t.healthy.Store(false)
		if t.retryDelay == 0 {
			t.retryDelay = frictionSyncPoll
		} else {
			t.retryDelay *= 2
			if t.retryDelay > frictionSyncRetry {
				t.retryDelay = frictionSyncRetry
			}
		}
		t.retryAt = clock().Add(t.retryDelay)
		return
	}
	t.stamp, t.lastAudit = before, clock()
	t.retryAt, t.retryDelay = time.Time{}, 0
	t.healthy.Store(true)
}

type frictionServiceSync struct {
	*frictionSyncTracker
	done chan struct{}
}

func startFrictionServiceSync(ctx context.Context, root, reports, storeID string) *frictionServiceSync {
	tracker := &frictionSyncTracker{
		source: func() (frictionSourceStamp, error) { return frictionSourceStampAt(reports) },
		sync: func(ctx context.Context) (frictionSQLiteImportSummary, error) {
			return syncFrictionSQLiteContext(ctx, root, reports, false, storeID)
		},
	}
	monitor := &frictionServiceSync{frictionSyncTracker: tracker, done: make(chan struct{})}
	go func() {
		defer close(monitor.done)
		ticker := time.NewTicker(frictionSyncPoll)
		defer ticker.Stop()
		failed := false
		for {
			tracker.step(ctx, time.Now)
			healthy := tracker.healthy.Load()
			if !healthy && !failed && ctx.Err() == nil {
				log.Print("private friction sync unavailable; retrying")
			}
			failed = !healthy
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return monitor
}
