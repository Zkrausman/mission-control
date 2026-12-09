package dashboard

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

const previewIndexTest = `<!doctype html><meta name="mc-style-nonce" content="MISSION_CONTROL_STYLE_NONCE"><script type="module" src="./assets/index-example.js"></script>`

func requestPreview(h http.Handler, method, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w
}
func cspNonce(w *httptest.ResponseRecorder) string {
	match := regexp.MustCompile(`'nonce-([^']+)'`).FindStringSubmatch(w.Header().Get("Content-Security-Policy"))
	if len(match) != 2 {
		return ""
	}
	return match[1]
}
func TestReactPreviewRoute(t *testing.T) {
	files := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte(previewIndexTest)}, "assets/index-example.js": &fstest.MapFile{Data: []byte("export {};")}, "preview-manifest.webmanifest": &fstest.MapFile{Data: []byte("{}")}, "preview-sw.js": &fstest.MapFile{Data: []byte("// generic worker")}, "preview-offline.html": &fstest.MapFile{Data: []byte("<p>Unavailable</p>")}, "assets/inter-example.woff2": &fstest.MapFile{Data: []byte("generic font fixture")}, "preview-font-licenses/inter.txt": &fstest.MapFile{Data: []byte("generic license fixture")}}
	files["preview-icons/icon-192.png"] = &fstest.MapFile{Data: []byte{137, 80, 78, 71}}
	files["preview-icons/favicon.ico"] = &fstest.MapFile{Data: []byte{0, 0, 1, 0}}
	h := securityHeaders(reactPreviewHandler(files))
	w := requestPreview(h, http.MethodGet, reactPreviewPrefix)
	nonce := cspNonce(w)
	if w.Code != 200 || nonce == "" || !strings.Contains(w.Body.String(), `content="`+nonce+`"`) || strings.Contains(w.Body.String(), previewNoncePlaceholder) || strings.Contains(w.Header().Get("Content-Security-Policy"), "unsafe-inline") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("preview shell or strict style nonce mismatch")
	}
	w2 := requestPreview(h, http.MethodGet, reactPreviewPrefix+"index.html")
	if cspNonce(w2) == nonce || cspNonce(w2) == "" {
		t.Fatal("nonce reused")
	}
	for _, path := range []string{"assets/index-example.js", "preview-manifest.webmanifest", "preview-sw.js", "preview-offline.html", "assets/inter-example.woff2", "preview-font-licenses/inter.txt"} {
		w := requestPreview(h, http.MethodGet, reactPreviewPrefix+path)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("asset serving failed: %s", path)
		}
	}
	icon := requestPreview(h, http.MethodGet, reactPreviewPrefix+"preview-icons/icon-192.png")
	ico := requestPreview(h, http.MethodGet, reactPreviewPrefix+"preview-icons/favicon.ico")
	if icon.Code != 200 || icon.Header().Get("Content-Type") != "image/png" || ico.Code != 200 || ico.Header().Get("Content-Type") != "image/vnd.microsoft.icon" {
		t.Fatal("preview icon types unavailable")
	}
	font := requestPreview(h, http.MethodGet, reactPreviewPrefix+"assets/inter-example.woff2")
	if font.Header().Get("Content-Type") != "font/woff2" || !strings.Contains(w2.Header().Get("Content-Security-Policy"), "font-src 'self'") {
		t.Fatal("font serving or same-origin font policy mismatch")
	}
	w = requestPreview(h, http.MethodHead, reactPreviewPrefix+"preview-sw.js")
	if w.Code != 200 || w.Body.Len() != 0 {
		t.Fatal("HEAD returned content")
	}
	for _, path := range []string{"assets/", "preview-icons/", "unknown.html", "missing.js", "preview-icons/mission-control.svg", "preview-icons/icon-192-maskable.png", "preview-icons/icon-512-maskable.png"} {
		if w := requestPreview(h, http.MethodGet, reactPreviewPrefix+path); w.Code != 404 {
			t.Fatal("unexpected preview resource")
		}
	}
	if w := requestPreview(h, http.MethodPost, reactPreviewPrefix); w.Code != 405 {
		t.Fatal("non-read method accepted")
	}
	if w := requestPreview(securityHeaders(reactPreviewHandler(fstest.MapFS{})), http.MethodGet, reactPreviewPrefix); w.Code != 404 {
		t.Fatal("unstaged preview should be unavailable")
	}
}
func TestEmbeddedReactPreviewWhenStaged(t *testing.T) {
	if os.Getenv("MC_TEST_PREVIEW_EMBED") != "1" {
		t.Skip("production preview artifact not staged for this test")
	}
	static, err := fs.Sub(staticFiles, "static/react-preview")
	if err != nil {
		t.Fatal(err)
	}
	h := securityHeaders(reactPreviewHandler(static))
	w := requestPreview(h, http.MethodGet, reactPreviewPrefix)
	if w.Code != 200 || cspNonce(w) == "" {
		t.Fatal("staged index unavailable")
	}
	re := regexp.MustCompile(`(?:src|href)="\./(assets/[^"]+)"`)
	matches := re.FindAllStringSubmatch(w.Body.String(), -1)
	if len(matches) == 0 {
		t.Fatal("staged index has no relative bundle references")
	}
	for _, m := range matches {
		if w := requestPreview(h, http.MethodGet, reactPreviewPrefix+m[1]); w.Code != 200 {
			t.Fatal("staged bundle reference unavailable")
		}
	}
	entries, err := fs.ReadDir(static, "assets")
	if err != nil {
		t.Fatal(err)
	}
	fonts := 0
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".woff2") {
			fonts++
			w := requestPreview(h, http.MethodGet, reactPreviewPrefix+"assets/"+entry.Name())
			if w.Code != 200 || w.Header().Get("Content-Type") != "font/woff2" {
				t.Fatal("approved font asset unavailable")
			}
		}
	}
	if fonts != 3 {
		t.Fatal("missing staged licensed fonts")
	}
	for name := range previewPublicFiles {
		if w := requestPreview(h, http.MethodGet, reactPreviewPrefix+name); w.Code != 200 {
			t.Fatal("staged public asset missing")
		}
	}
}

func TestReactPreviewServedAlongsideRoot(t *testing.T) {
	h := NewHandler(Snapshot{Version: SchemaVersion})
	root := requestPreview(h, http.MethodGet, "/")
	if root.Code != 200 || strings.Contains(root.Header().Get("Content-Security-Policy"), "'nonce-") {
		t.Fatal("legacy root CSP changed")
	}
	w := requestPreview(h, http.MethodGet, reactPreviewPrefix)
	if os.Getenv("MC_TEST_PREVIEW_EMBED") == "1" {
		if w.Code != 200 || cspNonce(w) == "" {
			t.Fatal("staged preview unavailable via dashboard")
		}
	} else if w.Code != 404 {
		t.Fatal("unstaged preview should be unavailable")
	}
	w = requestPreview(h, http.MethodPost, reactPreviewPrefix)
	if w.Code != 405 {
		t.Fatal("non-read preview method accepted")
	}
}
