package web

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/GoreeCloud/overview/internal/collect"
	"github.com/GoreeCloud/overview/internal/demo"
)

const host = "localhost:8790"

func ask(t *testing.T, method, target, to string, header ...string) *http.Response {
	t.Helper()
	hub, err := collect.New(time.Now, nil, demo.Sources(time.Now())...)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(method, target, nil)
	r.Host = to
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	Handler(hub.View, true, host).ServeHTTP(w, r)
	return w.Result()
}

func TestPagesAndAPI(t *testing.T) {
	for path := range assets {
		res := ask(t, "GET", path, host)
		if res.StatusCode != 200 || res.Header.Get("Content-Security-Policy") != policy || res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Error(path, res.Status, res.Header)
		}
	}
	res := ask(t, "GET", "/api/v1/overview", host, "Sec-Fetch-Site", "same-origin")
	var got struct {
		Sample  bool
		Schema  int
		Sources []struct{ ID, State string }
	}
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil || !got.Sample || got.Schema != 1 || len(got.Sources) != 5 || got.Sources[0].State != "waiting" {
		t.Fatal(err, got)
	}
}

func TestRefusals(t *testing.T) {
	for _, x := range []struct {
		name, method, path, host string
		header                   []string
		want                     int
	}{
		{"rebound domain", "GET", "/api/v1/overview", "evil.example:8790", nil, 421},
		{"other port", "GET", "/", "localhost:1", nil, 421},
		{"no host", "GET", "/", "", nil, 421},
		{"post", "POST", "/api/v1/overview", host, nil, 405},
		{"delete", "DELETE", "/", host, nil, 405},
		{"method override", "POST", "/", host, []string{"X-HTTP-Method-Override", "GET"}, 405},
		{"other site", "GET", "/api/v1/overview", host, []string{"Sec-Fetch-Site", "cross-site"}, 403},
		{"other local port", "GET", "/api/v1/overview", host, []string{"Sec-Fetch-Site", "same-site"}, 403},
		{"unknown path", "GET", "/static/index.html", host, nil, 404},
		{"traversal", "GET", "/../go.mod", host, nil, 404},
		{"encoded traversal", "GET", "/%2e%2e/go.mod", host, nil, 404},
	} {
		if res := ask(t, x.method, x.path, x.host, x.header...); res.StatusCode != x.want {
			t.Errorf("%s: got %d, want %d", x.name, res.StatusCode, x.want)
		}
	}
}

func TestPageIsSelfContained(t *testing.T) {
	for _, name := range []string{"index.html", "app.js", "app.css", "gc-tokens.css"} {
		body, err := static.ReadFile("static/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if regexp.MustCompile(`https?://|innerHTML|outerHTML|insertAdjacentHTML|document\.write|\beval\(|@import|url\(`).Match(body) {
			t.Error(name, "loads something external or builds markup from text")
		}
	}
	page, _ := io.ReadAll(ask(t, "GET", "/", host).Body)
	if regexp.MustCompile(`(?i)<style|<script>|\sstyle=|\son[a-z]+=`).Match(page) || !strings.Contains(string(page), `lang="en"`) {
		t.Error("the page has inline code, which its own policy blocks")
	}
}

// The tokens are an unmodified copy, so a local edit must fail here.
func TestSharedTokensAreUnmodified(t *testing.T) {
	body, _ := static.ReadFile("static/gc-tokens.css")
	if got := fmt.Sprintf("%x", sha256.Sum256(body)); got != "ce3a5dacbce5d6bd380f83e94b56fd191f5a2db45f7adb3289645c7e6e078bbc" {
		t.Fatal(got)
	}
}
