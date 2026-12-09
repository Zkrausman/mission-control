// Package coordination records cooperative local job observations. It has no
// execution, process inspection, scheduling or approval authority.
package coordination

import (
	"fmt"
	"regexp"
	"sort"
	"time"
)

const MaxJobs = 100
const MaxEvents = 16
const MaxBytes = 256 << 10
const MaxRequestedMiB = 1024 * 1024
const MaxLease = 120 * time.Minute

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
var labelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,79}$`)

type Event struct {
	At         time.Time  `json:"at"`
	State      string     `json:"state"`
	LeaseUntil *time.Time `json:"lease_until,omitempty"`
}
type Job struct {
	ID           string  `json:"id"`
	Label        string  `json:"label"`
	RequestedMiB *uint32 `json:"requested_mib,omitempty"`
	Events       []Event `json:"events"`
}
type Ledger struct {
	Version   int       `json:"version"`
	UpdatedAt time.Time `json:"updated_at"`
	Jobs      []Job     `json:"jobs"`
}
type Operation struct {
	Action, ID, Label, Outcome string
	RequestedMiB               *uint32
	Lease                      time.Duration
}
type JobView struct {
	Job
	State      string     `json:"state"`
	LeaseUntil *time.Time `json:"lease_until,omitempty"`
	LeaseStale bool       `json:"lease_stale"`
}
type View struct {
	State     string     `json:"state"`
	ReadAt    time.Time  `json:"read_at"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
	Active    *JobView   `json:"active,omitempty"`
	Queue     []JobView  `json:"queue"`
	History   []JobView  `json:"history"`
	Reason    string     `json:"reason,omitempty"`
}

func New(now time.Time) Ledger { return Ledger{Version: 1, UpdatedAt: now.UTC(), Jobs: []Job{}} }
func last(j Job) Event         { return j.Events[len(j.Events)-1] }
func active(s string) bool     { return s == "reserved" || s == "running" }
func terminal(s string) bool   { return s == "completed" || s == "failed" || s == "cancelled" }
func transition(from, to string) bool {
	switch from {
	case "queued":
		return to == "reserved" || to == "cancelled"
	case "reserved":
		return to == "reserved" || to == "running" || to == "cancelled"
	case "running":
		return to == "running" || terminal(to)
	}
	return false
}
func (l Ledger) Validate(now time.Time) error {
	if l.Version != 1 || l.UpdatedAt.IsZero() || l.UpdatedAt.After(now.Add(5*time.Minute)) || len(l.Jobs) > MaxJobs {
		return fmt.Errorf("invalid coordination ledger header")
	}
	ids := map[string]bool{}
	activeCount := 0
	var previousQueued, latest time.Time
	for _, j := range l.Jobs {
		if !idPattern.MatchString(j.ID) || !labelPattern.MatchString(j.Label) || ids[j.ID] || len(j.Events) == 0 || len(j.Events) > MaxEvents {
			return fmt.Errorf("invalid or duplicate job record")
		}
		ids[j.ID] = true
		if j.Events[0].At.Before(previousQueued) {
			return fmt.Errorf("invalid queue order")
		}
		previousQueued = j.Events[0].At
		if j.RequestedMiB != nil && (*j.RequestedMiB == 0 || *j.RequestedMiB > MaxRequestedMiB) {
			return fmt.Errorf("invalid requested memory estimate")
		}
		for i, e := range j.Events {
			if e.At.IsZero() || e.At.After(l.UpdatedAt) {
				return fmt.Errorf("invalid event timestamp")
			}
			if i == 0 {
				if e.State != "queued" {
					return fmt.Errorf("job must begin with queued request")
				}
			} else if e.At.Before(j.Events[i-1].At) || !transition(j.Events[i-1].State, e.State) {
				return fmt.Errorf("invalid job event transition")
			}
			if e.At.After(latest) {
				latest = e.At
			}
			if active(e.State) {
				if e.LeaseUntil == nil || !e.LeaseUntil.After(e.At) || e.LeaseUntil.Sub(e.At) > MaxLease {
					return fmt.Errorf("invalid reservation lease")
				}
				if i > 0 && j.Events[i-1].State == "reserved" && e.State == "running" && !e.LeaseUntil.Equal(*j.Events[i-1].LeaseUntil) {
					return fmt.Errorf("start must retain reserved lease")
				}
			} else if e.LeaseUntil != nil {
				return fmt.Errorf("only active reservations have leases")
			}
		}
		if active(last(j).State) {
			if len(j.Events) >= MaxEvents {
				return fmt.Errorf("active reservation requires final observation capacity")
			}
			activeCount++
		}
	}
	if len(l.Jobs) > 0 && !latest.Equal(l.UpdatedAt) {
		return fmt.Errorf("ledger update must match latest observation")
	}
	if activeCount > 1 {
		return fmt.Errorf("multiple active reservations")
	}
	return nil
}

func (l Ledger) Apply(op Operation, now time.Time) (Ledger, error) {
	now = now.UTC()
	if err := l.Validate(now); err != nil {
		return l, err
	}
	if now.Before(l.UpdatedAt) {
		return l, fmt.Errorf("local clock precedes last observation")
	}
	next := l
	next.Jobs = append([]Job{}, l.Jobs...)
	idx, first, held := -1, -1, -1
	for i, j := range l.Jobs {
		if j.ID == op.ID {
			idx = i
		}
		if last(j).State == "queued" && first < 0 {
			first = i
		}
		if active(last(j).State) {
			held = i
		}
	}
	if op.Action == "enqueue" {
		if idx >= 0 || len(l.Jobs) >= MaxJobs {
			return l, fmt.Errorf("duplicate job or ledger capacity reached")
		}
		if !idPattern.MatchString(op.ID) || !labelPattern.MatchString(op.Label) {
			return l, fmt.Errorf("supply a bounded generic job id and label")
		}
		if op.RequestedMiB != nil && (*op.RequestedMiB == 0 || *op.RequestedMiB > MaxRequestedMiB) {
			return l, fmt.Errorf("invalid requested memory estimate")
		}
		var estimate *uint32
		if op.RequestedMiB != nil {
			n := *op.RequestedMiB
			estimate = &n
		}
		next.Jobs = append(next.Jobs, Job{ID: op.ID, Label: op.Label, RequestedMiB: estimate, Events: []Event{{At: now, State: "queued"}}})
	} else {
		if idx < 0 {
			return l, fmt.Errorf("job not found")
		}
		j := next.Jobs[idx]
		old := last(j)
		if len(j.Events) >= MaxEvents {
			return l, fmt.Errorf("job history capacity reached")
		}
		e := Event{At: now}
		switch op.Action {
		case "reserve":
			if old.State != "queued" || first != idx || held >= 0 {
				return l, fmt.Errorf("only first queued request can reserve an unoccupied slot")
			}
			e.State = "reserved"
		case "renew":
			if !active(old.State) {
				return l, fmt.Errorf("only active reservation can be renewed")
			}
			e.State = old.State
		case "start":
			if old.State != "reserved" || !old.LeaseUntil.After(now) {
				return l, fmt.Errorf("record start only for a current reservation; renew manually if stale")
			}
			e.State = "running"
			until := *old.LeaseUntil
			e.LeaseUntil = &until
		case "finish":
			if old.State != "running" || !terminal(op.Outcome) {
				return l, fmt.Errorf("finish requires running observation and a terminal outcome")
			}
			e.State = op.Outcome
		case "cancel":
			if old.State != "queued" && old.State != "reserved" {
				return l, fmt.Errorf("cancel queued/reserved request; record terminal outcome for observed running work")
			}
			e.State = "cancelled"
		default:
			return l, fmt.Errorf("unknown coordination action")
		}
		// Reserve capacity for a terminal observation even after repeated renewals.
		if active(e.State) && len(j.Events) >= MaxEvents-1 {
			return l, fmt.Errorf("job history limit; final observation remains available")
		}
		if op.Action == "reserve" || op.Action == "renew" {
			if op.Lease < time.Minute || op.Lease > MaxLease {
				return l, fmt.Errorf("lease must be 1–120 minutes")
			}
			until := now.Add(op.Lease)
			e.LeaseUntil = &until
		}
		j.Events = append(append([]Event{}, j.Events...), e)
		next.Jobs[idx] = j
	}
	next.UpdatedAt = now
	if err := next.Validate(now); err != nil {
		return l, err
	}
	return next, nil
}

func EmptyView(state, reason string, now time.Time) View {
	return View{State: state, Reason: reason, ReadAt: now.UTC(), Queue: []JobView{}, History: []JobView{}}
}
func (l Ledger) View(now time.Time) View {
	v := EmptyView("ready", "", now)
	updated := l.UpdatedAt
	v.UpdatedAt = &updated
	for _, j := range l.Jobs {
		e := last(j)
		item := JobView{Job: j, State: e.State, LeaseUntil: e.LeaseUntil, LeaseStale: active(e.State) && !e.LeaseUntil.After(now)}
		switch {
		case active(e.State):
			v.Active = &item
		case e.State == "queued":
			v.Queue = append(v.Queue, item)
		default:
			v.History = append(v.History, item)
		}
	}
	sort.SliceStable(v.History, func(i, j int) bool { return last(v.History[i].Job).At.After(last(v.History[j].Job).At) })
	return v
}
