// Package web serves the dashboard and its read-only API to this computer.
package web

import (
	"bytes"
	"embed"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/GoreeCloud/overview/internal/collect"
)

//go:embed static
var static embed.FS

type asset struct{ file, kind string }

// Only these paths exist. Nothing is served from disk or by pattern.
var assets = map[string]asset{
	"/":              {"index.html", "text/html; charset=utf-8"},
	"/app.js":        {"app.js", "text/javascript; charset=utf-8"},
	"/app.css":       {"app.css", "text/css; charset=utf-8"},
	"/gc-tokens.css": {"gc-tokens.css", "text/css; charset=utf-8"},
	"/icon.svg":      {"icon.svg", "image/svg+xml"},
}

const policy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

type reply struct {
	Sample bool `json:"sample"`
	collect.View
}

// Handler answers GET and HEAD for requests addressed to one of hosts.
// Checking the host stops a website from reaching this server through a
// domain name that it points at this computer.
func Handler(view func() collect.View, sample bool, hosts ...string) http.Handler {
	allowed := map[string]bool{}
	for _, h := range hosts {
		allowed[h] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		if !allowed[strings.ToLower(r.Host)] {
			http.Error(w, "wrong address", http.StatusMisdirectedRequest)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			http.Error(w, "read only", http.StatusMethodNotAllowed)
			return
		}
		if r.URL.Path == "/api/v1/overview" {
			// Browsers send this header. Other sites have no reason to ask.
			if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
				http.Error(w, "not allowed", http.StatusForbidden)
				return
			}
			var body bytes.Buffer
			if err := json.NewEncoder(&body).Encode(reply{sample, view()}); err != nil {
				http.Error(w, "unavailable", http.StatusInternalServerError)
				return
			}
			h.Set("Content-Type", "application/json")
			_, _ = w.Write(body.Bytes())
			return
		}
		a, ok := assets[r.URL.Path]
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		body, err := static.ReadFile("static/" + a.file)
		if err != nil {
			http.Error(w, "unavailable", http.StatusInternalServerError)
			return
		}
		h.Set("Content-Type", a.kind)
		_, _ = w.Write(body)
	})
}
