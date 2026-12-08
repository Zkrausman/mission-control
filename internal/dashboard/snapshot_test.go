package dashboard

import (
	"os"
	"strings"
	"testing"
	"time"
)

const validSnapshot = `{"version":"1","projects":[{"id":"demo","name":"Demo Project"}],"evidence":[{"id":"check-1","project_id":"demo","kind":"ci","name":"Build","status":"unknown","provenance":{"source":"Fixture"}}],"reviews":[],"tasks":[]}`

func TestDecodeSnapshotAcceptsBoundedGenericSnapshot(t *testing.T) {
	snapshot, err := DecodeSnapshot([]byte(validSnapshot))
	if err != nil {
		t.Fatalf("DecodeSnapshot() error = %v", err)
	}
	if len(snapshot.Projects) != 1 || snapshot.Evidence[0].Status != "unknown" {
		t.Fatalf("unexpected decoded snapshot: %#v", snapshot)
	}
}

func TestDecodeSnapshotRejectsUnknownFieldsAndTrailingJSON(t *testing.T) {
	tests := []struct {
		name string
		data string
	}{
		{name: "unknown field", data: strings.Replace(validSnapshot, `"version":"1"`, `"version":"1","command":"echo unsafe"`, 1)},
		{name: "trailing value", data: validSnapshot + `{}`},
		{name: "malformed json", data: `{"version":`},
		{name: "invalid utf8", data: validSnapshot + string([]byte{0xff})},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := DecodeSnapshot([]byte(test.data)); err == nil {
				t.Fatal("DecodeSnapshot() accepted invalid data")
			}
		})
	}
}

func TestValidateRejectsUnknownProjectDuplicateIDsAndBadEnums(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Snapshot)
	}{
		{name: "unknown project", change: func(s *Snapshot) { s.Evidence[0].ProjectID = "missing" }},
		{name: "duplicate IDs", change: func(s *Snapshot) {
			s.Reviews = []Review{{ID: "check-1", ProjectID: "demo", Title: "Review", Status: "pending", Provenance: Provenance{Source: "Fixture"}}}
		}},
		{name: "invalid evidence status", change: func(s *Snapshot) { s.Evidence[0].Status = "probably good" }},
		{name: "invalid timestamp", change: func(s *Snapshot) { s.Evidence[0].ObservedAt = "yesterday" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot, err := DecodeSnapshot([]byte(validSnapshot))
			if err != nil {
				t.Fatal(err)
			}
			test.change(&snapshot)
			if err := snapshot.Validate(time.Now()); err == nil {
				t.Fatal("Validate() accepted invalid snapshot")
			}
		})
	}
}

func TestValidateRejectsLocalPathsAndCredentialLikeText(t *testing.T) {
	for _, name := range []string{"/home/person/private-project", "example ghp_12345678901234567890"} {
		snapshot, err := DecodeSnapshot([]byte(validSnapshot))
		if err != nil {
			t.Fatal(err)
		}
		snapshot.Projects[0].Description = name
		if err := snapshot.Validate(time.Now()); err == nil {
			t.Errorf("Validate() accepted unsafe-looking text %q", name)
		}
	}
}

func TestValidateRejectsFutureTimeAndUnboundedCollections(t *testing.T) {
	snapshot, err := DecodeSnapshot([]byte(validSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	snapshot.GeneratedAt = time.Now().Add(10 * time.Minute).Format(time.RFC3339)
	if err := snapshot.Validate(time.Now()); err == nil {
		t.Fatal("accepted future generated_at")
	}

	snapshot.GeneratedAt = ""
	snapshot.Projects = make([]Project, MaxProjects+1)
	if err := snapshot.Validate(time.Now()); err == nil {
		t.Fatal("accepted too many projects")
	}
}

func TestReadSnapshotEnforcesByteLimit(t *testing.T) {
	path := t.TempDir() + "/snapshot.json"
	if err := os.WriteFile(path, []byte(validSnapshot), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSnapshot(path, int64(len(validSnapshot)-1)); err == nil {
		t.Fatal("ReadSnapshot() accepted oversized file")
	}
}
