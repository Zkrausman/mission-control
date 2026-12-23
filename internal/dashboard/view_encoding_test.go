package dashboard

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCombinedViewFitsReaderBudget(t *testing.T) {
	const limit = 7 << 20
	var paths []string
	dir := t.TempDir()
	for i := 0; i < 5; i++ {
		id := fmt.Sprintf("demo%d", i)
		s := Snapshot{Synthetic: true, Version: "1", Projects: []Project{{ID: id, Name: "Synthetic research"}}}
		prov := Provenance{Source: "demo", Reference: strings.Repeat("R&D ", 60)}
		for j := 0; j < 50; j++ {
			task := Task{ID: fmt.Sprintf("%s-%d", id, j), ProjectID: id, Title: "Synthetic task", Status: "open", Provenance: prov}
			for k := 0; k < 25; k++ {
				task.UpdatedAt = time.Date(2026, 1, 1, 0, k, 0, 0, time.UTC).Format(time.RFC3339)
				task.History = append(task.History, TaskEvent{Status: "open", Timestamp: task.UpdatedAt, Provenance: prov, Note: strings.Repeat("R&D ", 60)})
			}
			s.Tasks = append(s.Tasks, task)
		}
		var input bytes.Buffer
		enc := json.NewEncoder(&input)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(s); err != nil {
			t.Fatal(err)
		}
		if input.Len() > 1<<20 {
			t.Fatal(input.Len())
		}
		p := filepath.Join(dir, id+".json")
		if err := os.WriteFile(p, input.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	s, err := ReadSnapshots(paths, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	store := NewStore(s, nil, time.Now)
	want := store.View()
	legacy, err := json.Marshal(want)
	if err != nil || len(legacy) <= limit {
		t.Fatal("expected default HTML escaping to exceed the reader budget")
	}
	w := httptest.NewRecorder()
	NewStoreHandler(store).ServeHTTP(w, httptest.NewRequest("GET", "/api/view", nil))
	var got View
	if w.Code != 200 || w.Body.Len() > limit || json.Unmarshal(w.Body.Bytes(), &got) != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("combined view did not round trip within 7 MiB (%d bytes)", w.Body.Len())
	}
	t.Logf("default encoding %d bytes, view response %d bytes", len(legacy)+1, w.Body.Len())
}

func TestViewStandaloneJSON(t *testing.T) {
	const name = "R&D <draft> \"quoted\" \\ line\nnext\tΔ 😀 \u2028\u2029 literal \\u003c"
	s := Snapshot{Version: "1", Synthetic: true, Projects: []Project{{ID: "demo", Name: name}}}
	if err := s.Validate(time.Now()); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(s)
	for _, path := range []string{"/api/view", "/api/view?refresh=1", "/api/snapshot"} {
		t.Run(path, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
			headers := w.Header()
			if w.Code != 200 || headers.Get("Content-Type") != "application/json; charset=utf-8" ||
				headers.Get("X-Content-Type-Options") != "nosniff" || headers.Get("Cache-Control") != "no-store" ||
				!strings.Contains(headers.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
				t.Fatal("expected private standalone JSON")
			}
			if path == "/api/snapshot" {
				want, err := json.Marshal(s)
				if err != nil || !bytes.Equal(w.Body.Bytes(), append(want, '\n')) {
					t.Fatal("snapshot encoding changed")
				}
				return
			}
			var v View
			if json.Unmarshal(w.Body.Bytes(), &v) != nil || !reflect.DeepEqual(v.Snapshot, s) ||
				!strings.Contains(w.Body.String(), "R&D <draft>") || !strings.Contains(w.Body.String(), `\u2028\u2029`) {
				t.Fatal("standalone JSON changed supplied text or lost line separator escaping")
			}
		})
	}
}
