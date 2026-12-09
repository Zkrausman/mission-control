package dashboard

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"io/fs"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

const reactPreviewPrefix = "/react-preview/"
const previewNoncePlaceholder = "MISSION_CONTROL_STYLE_NONCE"
const previewIndexCSP = "default-src 'self'; style-src 'self' 'nonce-%s'; script-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; manifest-src 'self'; worker-src 'self'; base-uri 'none'; frame-ancestors 'none'"

var previewBundleName = regexp.MustCompile(`^assets/[A-Za-z0-9_-]{1,96}\.(js|css)$`)
var previewFontName = regexp.MustCompile(`^assets/(inter|space-grotesk|jetbrains-mono)-[A-Za-z0-9_-]{1,80}\.woff2$`)
var previewPublicFiles = map[string]string{
	"preview-icons/mission-control.svg":        "image/svg+xml",
	"preview-icons/favicon.ico":                "image/vnd.microsoft.icon",
	"preview-font-licenses/inter.txt":          "text/plain; charset=utf-8",
	"preview-font-licenses/space-grotesk.txt":  "text/plain; charset=utf-8",
	"preview-font-licenses/jetbrains-mono.txt": "text/plain; charset=utf-8",
	"preview-manifest.webmanifest":             "application/manifest+json",
	"preview-sw.js":                            "text/javascript; charset=utf-8",
	"preview-offline.html":                     "text/html; charset=utf-8",
	"preview-offline.css":                      "text/css; charset=utf-8",
	"preview-icons/icon-192.png":               "image/png",
	"preview-icons/icon-512.png":               "image/png",
	"preview-icons/icon-192-maskable.png":      "image/png",
	"preview-icons/icon-512-maskable.png":      "image/png",
	"preview-icons/apple-touch-icon.png":       "image/png",
}

func previewType(name string) string {
	if v, ok := previewPublicFiles[name]; ok {
		return v
	}
	if previewFontName.MatchString(name) {
		return "font/woff2"
	}
	if !previewBundleName.MatchString(name) {
		return ""
	}
	if strings.HasSuffix(name, ".js") {
		return "text/javascript; charset=utf-8"
	}
	return "text/css; charset=utf-8"
}

// reactPreviewHandler serves an optional compile-time staged production bundle.
// No runtime filesystem path, directory listing, API data cache, or fallback
// to the root cockpit is introduced. Existing outer HTTP authority checks
// and securityHeaders still apply to this route.
func reactPreviewHandler(assets fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !strings.HasPrefix(r.URL.Path, reactPreviewPrefix) {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, reactPreviewPrefix)
		index := name == "" || name == "index.html"
		ct := previewType(name)
		if index {
			name = "index.html"
			ct = "text/html; charset=utf-8"
		}
		if ct == "" {
			http.NotFound(w, r)
			return
		}
		// All resources are compiled from a staged, bounded static artifact.
		// Don't serve isolated assets from an incomplete installation.
		shell, err := fs.ReadFile(assets, "index.html")
		if err != nil || bytes.Count(shell, []byte(previewNoncePlaceholder)) != 1 {
			http.NotFound(w, r)
			return
		}
		var data []byte
		if index {
			random := make([]byte, 18)
			if _, err := rand.Read(random); err != nil {
				http.Error(w, "Preview unavailable", http.StatusServiceUnavailable)
				return
			}
			nonce := base64.RawStdEncoding.EncodeToString(random)
			data = bytes.Replace(shell, []byte(previewNoncePlaceholder), []byte(nonce), 1)
			w.Header().Set("Content-Security-Policy", strings.Replace(previewIndexCSP, "%s", nonce, 1))
		} else {
			data, err = fs.ReadFile(assets, name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		if r.Method == http.MethodHead {
			return
		}
		_, _ = w.Write(data)
	})
}
