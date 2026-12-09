package coordination

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

var fixtureTime = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func mustApply(t *testing.T, l Ledger, op Operation, at time.Time) Ledger {
	t.Helper()
	next, err := l.Apply(op, at)
	if err != nil {
		t.Fatal(err)
	}
	return next
}
func TestCooperativeFIFOAndExpiredLeaseRequireOwner(t *testing.T) {
	now := fixtureTime
	l := New(now)
	estimated := uint32(4096)
	l = mustApply(t, l, Operation{Action: "enqueue", ID: "one", Label: "Synthetic build", RequestedMiB: &estimated}, now)
	now = now.Add(time.Second)
	l = mustApply(t, l, Operation{Action: "enqueue", ID: "two", Label: "Synthetic suite"}, now)
	if _, err := l.Apply(Operation{Action: "reserve", ID: "two", Lease: time.Minute}, now); err == nil {
		t.Fatal("reserved out of queue order")
	}
	l = mustApply(t, l, Operation{Action: "reserve", ID: "one", Lease: time.Minute}, now)
	if v := l.View(now); v.Active == nil || v.Active.State != "reserved" || len(v.Queue) != 1 || v.Active.LeaseStale {
		t.Fatalf("reservation view: %+v", v)
	}
	now = now.Add(time.Minute)
	if v := l.View(now); v.Active == nil || !v.Active.LeaseStale || v.Queue[0].ID != "two" {
		t.Fatal("expired reservation disappeared or reassigned")
	}
	if _, err := l.Apply(Operation{Action: "reserve", ID: "two", Lease: time.Minute}, now); err == nil {
		t.Fatal("expired lease silently released")
	}
	if _, err := l.Apply(Operation{Action: "start", ID: "one"}, now); err == nil {
		t.Fatal("stale reservation start accepted")
	}
	l = mustApply(t, l, Operation{Action: "renew", ID: "one", Lease: time.Minute}, now)
	l = mustApply(t, l, Operation{Action: "start", ID: "one"}, now)
	now = now.Add(2 * time.Minute)
	l = mustApply(t, l, Operation{Action: "finish", ID: "one", Outcome: "completed"}, now)
	if v := l.View(now); v.Active != nil || len(v.History) != 1 || v.History[0].State != "completed" || len(v.History[0].Events) != 5 {
		t.Fatalf("history: %+v", v)
	}
	l = mustApply(t, l, Operation{Action: "reserve", ID: "two", Lease: time.Minute}, now)
	if v := l.View(now); v.Active == nil || v.Active.ID != "two" || len(v.Queue) != 0 {
		t.Fatal("next explicit reservation not recorded")
	}
}
func TestCapacityAndFinalObservationSlot(t *testing.T) {
	now := fixtureTime
	l := New(now)
	l = mustApply(t, l, Operation{Action: "enqueue", ID: "one", Label: "Synthetic task"}, now)
	if _, err := l.Apply(Operation{Action: "enqueue", ID: "one", Label: "Duplicate"}, now); err == nil {
		t.Fatal("duplicate id")
	}
	if _, err := l.Apply(Operation{Action: "reserve", ID: "one", Lease: MaxLease + time.Minute}, now); err == nil {
		t.Fatal("accepted oversized lease")
	}
	l = mustApply(t, l, Operation{Action: "reserve", ID: "one", Lease: time.Minute}, now)
	l = mustApply(t, l, Operation{Action: "start", ID: "one"}, now)
	for len(l.Jobs[0].Events) < MaxEvents-1 {
		l = mustApply(t, l, Operation{Action: "renew", ID: "one", Lease: time.Minute}, now)
	}
	if _, err := l.Apply(Operation{Action: "renew", ID: "one", Lease: time.Minute}, now); err == nil {
		t.Fatal("renewal consumed terminal slot")
	}
	l = mustApply(t, l, Operation{Action: "finish", ID: "one", Outcome: "failed"}, now)
	if len(l.Jobs[0].Events) != MaxEvents {
		t.Fatal("final receipt lost")
	}
	for i := 1; i < MaxJobs; i++ {
		l = mustApply(t, l, Operation{Action: "enqueue", ID: fmt.Sprintf("job-%d", i), Label: "Synthetic task"}, now)
	}
	if _, err := l.Apply(Operation{Action: "enqueue", ID: "overflow", Label: "Synthetic task"}, now); err == nil {
		t.Fatal("history cap exceeded")
	}
}
func TestLedgerValidationAndRoundTrip(t *testing.T) {
	l := mustApply(t, New(fixtureTime), Operation{Action: "enqueue", ID: "demo", Label: "Synthetic demo"}, fixtureTime)
	data, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := decode(data, fixtureTime)
	if err != nil || decoded.Jobs[0].ID != "demo" {
		t.Fatalf("decode %v %v", decoded, err)
	}
	if _, err := decode(append(data, []byte("{}")...), fixtureTime); err == nil {
		t.Fatal("trailing document accepted")
	}
	l.Jobs[0].Events[0].State = "running"
	if err := l.Validate(fixtureTime); err == nil {
		t.Fatal("invented running record accepted")
	}
}
