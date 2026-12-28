package dashboard

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"mission-control/internal/geltfleet"
)

// Only these fields cross the dashboard boundary. In particular, path_check
// can include a filename and halt_reason is free text in the source file.
type queuePR struct {
	Repo  string `json:"repo"`
	PR    int    `json:"pr"`
	Green *bool  `json:"ci_green"`
	Bot   string `json:"bot"`
	Path  string `json:"path_check"`
}

type queueView struct {
	Schema        string    `json:"schema"`
	Generated     time.Time `json:"generated_at"`
	Mode          string    `json:"mode"`
	Halted        *bool     `json:"merge_queue_halted"`
	Reason        *string   `json:"halt_reason"`
	Ready         *int      `json:"ready_unblocked_count"`
	PRs           []queuePR `json:"open_prs"`
	QuotaPaused   *bool     `json:"quota_paused,omitempty"`
	ContextTokens *uint64   `json:"upper_mgmt_context_tokens,omitempty"`
	CompactDue    *bool     `json:"upper_mgmt_compact_due,omitempty"`
}

// Directory and ticket entries can contain private annotations. Count array
// members without retaining their contents or depending on their shape.
type queueMember struct{}

func (*queueMember) UnmarshalJSON([]byte) error { return nil }

var redMain = regexp.MustCompile(`^RED_MAIN on Zkrausman/(Gelt|mission-control) \([0-9a-f]{0,7}\)$`)

func readQueue(path string) any {
	if path == "" {
		return map[string]string{"state": "unset"}
	}
	unavailable := map[string]string{"state": "unavailable"}
	data, err := geltfleet.ReadBounded(path)
	var v struct {
		queueView
		Rotate []queueMember `json:"unmanaged_rotate_now"`
		Stale  []queueMember `json:"stale_executing_tickets"`
	}
	if err != nil || !utf8.Valid(data) || json.Unmarshal(data, &v) != nil ||
		v.Schema != "fleet.runtime_queue_view.v1" || v.Generated.IsZero() ||
		v.Halted == nil || v.Reason == nil || v.Ready == nil || *v.Ready < 0 || v.PRs == nil {
		return unavailable
	}
	switch v.Mode {
	case "dry-run", "queue-only", "routine":
	default:
		return unavailable
	}
	if *v.Halted {
		if !redMain.MatchString(*v.Reason) {
			*v.Reason = "Reason unavailable"
		}
	} else {
		*v.Reason = ""
	}
	for i := range v.PRs {
		p := &v.PRs[i]
		if (p.Repo != "Zkrausman/Gelt" && p.Repo != "Zkrausman/mission-control") || p.PR <= 0 || p.Green == nil {
			return unavailable
		}
		switch p.Bot {
		case "not_applicable", "findings", "clean", "running", "pending":
		default:
			return unavailable
		}
		status, filename, hasFile := strings.Cut(p.Path, ":")
		switch status {
		case "protected_path", "outside_allowed_paths":
			if filename == "" {
				return unavailable
			}
			p.Path = status
		case "ok", "empty_diff", "missing_allowed_paths_contract", "no_linear_allowed_paths_contract":
			if hasFile {
				return unavailable
			}
		default:
			return unavailable
		}
	}
	return struct {
		queueView
		RotateCount int `json:"unmanaged_rotate_now_count,omitempty"`
		StaleCount  int `json:"stale_executing_tickets_count,omitempty"`
	}{v.queueView, len(v.Rotate), len(v.Stale)}
}

// WithQueueView is mounted inside the server's authority guard.
func WithQueueView(next http.Handler, path string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/queue-view", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(readQueue(path))
		}
	})
	protected := securityHeaders(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/queue-view" {
			protected.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
