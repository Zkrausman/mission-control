package dashboard

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"mission-control/internal/localmetrics"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHandlerServesDashboardAndSnapshotWithSafetyHeaders(t *testing.T) {
	snapshot, err := DecodeSnapshot([]byte(validSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(snapshot)

	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/", nil))
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "Mission Control") {
		t.Fatalf("GET / status=%d body=%q", page.Code, page.Body.String())
	}
	if page.Header().Get("Content-Security-Policy") == "" || page.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing safety headers: %#v", page.Header())
	}

	api := httptest.NewRecorder()
	handler.ServeHTTP(api, httptest.NewRequest(http.MethodGet, "/api/snapshot", nil))
	if api.Code != http.StatusOK || api.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("GET /api/snapshot status=%d headers=%#v", api.Code, api.Header())
	}
	var got Snapshot
	if err := json.Unmarshal(api.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Evidence) != 1 || got.Evidence[0].Status != "unknown" {
		t.Fatalf("unexpected API snapshot: %#v", got)
	}

	post := httptest.NewRecorder()
	handler.ServeHTTP(post, httptest.NewRequest(http.MethodPost, "/api/snapshot", strings.NewReader(`{}`)))
	if post.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/snapshot status=%d, want 405", post.Code)
	}
}

func TestHandlerDoesNotExposeArbitraryPaths(t *testing.T) {
	snapshot, err := DecodeSnapshot([]byte(validSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	NewHandler(snapshot).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/not-a-real-file", nil))
	if response.Code != http.StatusNotFound {
		t.Fatalf("unexpected status for unknown path: %d", response.Code)
	}
}

func TestSystemMetricsDefaultDisabled(t *testing.T) {
	handler := NewHandler(Snapshot{Version: "1"})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/system-metrics", nil))
	var sample localmetrics.Sample
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &sample) != nil || sample.Enabled || sample.CPU.Percent != nil || sample.GPU.Percent != nil {
		t.Fatalf("default metrics: %s", response.Body.String())
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/system-metrics", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("metrics POST status %d", rec.Code)
	}
}

func TestPWAResourcesAndNoStore(t *testing.T) {
	handler := NewHandler(Snapshot{Version: "1"})
	for _, path := range []string{"/", "/api/view", "/api/snapshot", "/api/system-metrics"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s status=%d cache=%q", path, rec.Code, rec.Header().Get("Cache-Control"))
		}
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/manifest+json" {
		t.Fatalf("manifest response %d %v", rec.Code, rec.Header())
	}
	var manifest struct {
		Display    string `json:"display"`
		StartURL   string `json:"start_url"`
		Scope      string `json:"scope"`
		ThemeColor string `json:"theme_color"`
		Icons      []struct {
			Src     string `json:"src"`
			Sizes   string `json:"sizes"`
			Purpose string `json:"purpose"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Display != "standalone" || manifest.StartURL != "/" || manifest.Scope != "/" || manifest.ThemeColor == "" || len(manifest.Icons) != 5 {
		t.Fatalf("bad manifest %+v", manifest)
	}
	purposes := map[string]bool{}
	for _, icon := range manifest.Icons {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, icon.Src, nil))
		if icon.Sizes == "any" {
			if rec.Code != http.StatusOK || icon.Purpose != "any" || !strings.Contains(rec.Header().Get("Content-Type"), "svg+xml") || !strings.Contains(rec.Body.String(), `viewBox="0 0 512 512"`) {
				t.Fatal("invalid SVG icon")
			}
			purposes["any:any"] = true
			continue
		}
		data := append([]byte(nil), rec.Body.Bytes()...)
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if rec.Code != http.StatusOK || err != nil || cfg.Width != cfg.Height || fmt.Sprintf("%dx%d", cfg.Width, cfg.Height) != icon.Sizes {
			t.Fatalf("bad icon %s: %v %v", icon.Src, cfg, err)
		}
		purposes[icon.Purpose+":"+icon.Sizes] = true
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if icon.Purpose == "maskable" {
			center := float64(cfg.Width) / 2
			radius := float64(cfg.Width) * .4
			for y := 0; y < cfg.Height; y++ {
				for x := 0; x < cfg.Width; x++ {
					rr, gg, bb, aa := img.At(x, y).RGBA()
					if aa != 0xffff {
						t.Fatal("maskable image is not opaque")
					}
					dx, dy := float64(x)+.5-center, float64(y)+.5-center
					if dx*dx+dy*dy > radius*radius && (rr != 32*257 || gg != 31*257 || bb != 33*257) {
						t.Fatal("maskable foreground outside safe circle")
					}
				}
			}
		} else {
			_, _, _, a := img.At(0, 0).RGBA()
			if a != 0 {
				t.Fatal("normal rounded icon corner is not transparent")
			}
		}

	}
	for _, p := range []string{"any:192x192", "any:512x512", "maskable:192x192", "maskable:512x512", "any:any"} {
		if !purposes[p] {
			t.Fatal("missing " + p)
		}
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/icons/apple-touch-icon.png", nil))
	cfg, err := png.DecodeConfig(rec.Body)
	if rec.Code != 200 || err != nil || cfg.Width != 180 || cfg.Height != 180 {
		t.Fatal("invalid apple touch icon")
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon.ico", nil))
	if rec.Code != 200 || rec.Body.Len() < 6 || rec.Body.Bytes()[2] != 1 || rec.Body.Bytes()[4] != 3 {
		t.Fatal("invalid multi-size favicon")
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sw.js", nil))
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-cache" || !strings.Contains(rec.Header().Get("Content-Type"), "javascript") {
		t.Fatal("invalid service worker headers")
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/offline.html", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "No private snapshot, metrics or decisions are available offline") || strings.Contains(rec.Body.String(), "/api/") {
		t.Fatal("offline document not data-free")
	}
}

func TestHealthIsPassiveAndContainsNoObservations(t *testing.T) {
	calls := 0
	now := time.Now()
	store := NewStore(Snapshot{Version: "1", Projects: []Project{{ID: "demo", Name: "Synthetic private observation"}}}, func() (Snapshot, error) { calls++; return Snapshot{}, nil }, func() time.Time { return now })
	handler := NewStoreHandlerWithMetrics(store, func() localmetrics.Sample { calls++; return localmetrics.Disabled() })
	now = now.Add(2 * time.Second)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || rec.Body.String() != "{\"status\":\"available\"}\n" || calls != 0 {
		t.Fatalf("unexpected health response: %d %s, calls=%d", rec.Code, rec.Body.String(), calls)
	}
	if store.View().Snapshot.Projects[0].ID != "demo" {
		t.Fatal("passive health changed snapshot")
	}
}
