package dashboard

import (
	"embed"
	"html"
	"io/fs"
	"net/http"
	"strings"
)

// WHY defaultAPI: Vite's relative base ("./") resolves ./api/v1 under the
// dashboard mount path (e.g. /ui/api/v1) while the secure handler is mounted
// at /api/v1; the Go handler injects "" as the absolute root prefix.
// The API client appends "/api/v1/<operation>" to this prefix.
const defaultAPI = ""

// dist contains the static Vite build committed alongside the Go code.
// WHY embed: existing Go users need neither Node nor a frontend build
// step (05 Technische Wahl); no CDN, telemetry or external fonts.
//
//go:embed dist
var dist embed.FS

// NewHandler serves the embedded dashboard under any freely chosen
// base path (e.g. "/", "/ui/", "/marketdata/"). Returns an error if
// the embedded assets are absent.
func NewHandler(basePath string) (http.Handler, error) {
	return NewHandlerWithOptions(basePath, Options{APIBase: defaultAPI})
}

// Options configures the embedded handler for a host application.
// WHY: the host owns the API root and the CSRF token issued to its UI;
// static assets alone cannot know either (05/A7).
type Options struct {
	APIBase   string
	CSRFToken string
}

// NewHandlerWithOptions allows an embedder to mount the API under another root.
func NewHandlerWithOptions(basePath string, opts Options) (http.Handler, error) {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, err
	}
	base := "/" + strings.Trim(strings.TrimSpace(basePath), "/")
	if base == "/" {
		base = ""
	}
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		// WHY strict CSP: assets are local; no external scripts, fonts,
		// connect-src beyond the local API or telemetry (05).
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; "+
				"img-src 'self' data: blob:; connect-src 'self'; font-src 'self'; "+
				"object-src 'none'; base-uri 'none'; frame-ancestors 'self'")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if base != "" {
			if r.URL.Path == base {
				http.Redirect(w, r, base+"/", http.StatusMovedPermanently)
				return
			}
			if !strings.HasPrefix(r.URL.Path, base+"/") {
				http.NotFound(w, r)
				return
			}
			r2 := r.Clone(r.Context())
			r2.URL.Path = strings.TrimPrefix(r.URL.Path, base)
			r = r2
		}
		clean := strings.TrimPrefix(r.URL.Path, "/")
		if clean == "" || clean == "index.html" {
			serveIndex(w, r, sub, opts)
			return
		}
		if _, err := fs.Stat(sub, clean); err != nil {
			// SPA deep link: index only, never an arbitrary file.
			serveIndex(w, r, sub, opts)
			return
		}
		fileServer.ServeHTTP(w, r)
	}), nil
}

func serveIndex(w http.ResponseWriter, r *http.Request, sub fs.FS, opts Options) {
	data, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		http.Error(w, "embedded index missing", http.StatusInternalServerError)
		return
	}
	// WHY inert markup: no inline script, so CSP script-src 'self' stays
	// strict while the browser auto-mount learns API root and CSRF token.
	attr := `<html lang="de" data-api-base="` + html.EscapeString(opts.APIBase) + `">`
	data = []byte(strings.Replace(string(data), `<html lang="de">`, attr, 1))
	if opts.CSRFToken != "" {
		meta := `<meta name="md-csrf" content="` + html.EscapeString(opts.CSRFToken) + `" />`
		data = []byte(strings.Replace(string(data), `</head>`, meta+"\n  </head>", 1))
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}
