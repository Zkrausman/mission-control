package dashboard

import (
	"fmt"
	"time"
)

const MaxInputSnapshots = 5

// ReadSnapshots reads only a bounded, explicit list of files. There is no
// discovery or network access. Duplicate projects/records are rejected by
// combined validation, avoiding implicit reconciliation.
func ReadSnapshots(paths []string, maxBytes int64) (Snapshot, error) {
	if len(paths) == 0 || len(paths) > MaxInputSnapshots {
		return Snapshot{}, fmt.Errorf("supply 1-%d snapshot files", MaxInputSnapshots)
	}
	inputs := make([]Snapshot, 0, len(paths))
	for i, path := range paths {
		snapshot, err := ReadSnapshot(path, maxBytes)
		if err != nil {
			return Snapshot{}, fmt.Errorf("input %d failed validation", i+1)
		}
		inputs = append(inputs, snapshot)
	}
	return CombineSnapshots(inputs, time.Now())
}

func CombineSnapshots(inputs []Snapshot, now time.Time) (Snapshot, error) {
	if len(inputs) == 0 || len(inputs) > MaxInputSnapshots {
		return Snapshot{}, fmt.Errorf("supply 1-%d snapshots", MaxInputSnapshots)
	}
	if len(inputs) == 1 {
		return inputs[0], inputs[0].Validate(now)
	}
	output := Snapshot{Version: SchemaVersion, Synthetic: inputs[0].Synthetic}
	var oldest time.Time
	missing := false
	for i, input := range inputs {
		if err := input.Validate(now); err != nil {
			return Snapshot{}, fmt.Errorf("input %d: %w", i+1, err)
		}
		if input.Synthetic != output.Synthetic {
			return Snapshot{}, fmt.Errorf("synthetic and non-synthetic inputs cannot be mixed")
		}
		at, err := time.Parse(time.RFC3339, input.GeneratedAt)
		if err != nil {
			missing = true
		} else if oldest.IsZero() || at.Before(oldest) {
			oldest = at
		}
		if input.Linear != nil {
			if output.Linear != nil {
				return Snapshot{}, fmt.Errorf("supply one fleet-wide Linear snapshot")
			}
			output.Linear = input.Linear
		}
		output.Projects = append(output.Projects, input.Projects...)
		output.Evidence = append(output.Evidence, input.Evidence...)
		output.Reviews = append(output.Reviews, input.Reviews...)
		output.Tasks = append(output.Tasks, input.Tasks...)
		output.Milestones = append(output.Milestones, input.Milestones...)
		output.Decisions = append(output.Decisions, input.Decisions...)
		output.PullRequests = append(output.PullRequests, input.PullRequests...)
	}
	if !missing && !oldest.IsZero() {
		output.GeneratedAt = oldest.UTC().Format(time.RFC3339)
	}
	return output, output.Validate(now)
}
