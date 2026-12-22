package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/GoreeCloud/overview/internal/observation"
)

var now = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func start(t *testing.T, answer http.HandlerFunc) *Connector {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/users/Example-Org/repos" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		answer(w, r)
	}))
	t.Cleanup(s.Close)
	c, err := New("Example-Org")
	if err != nil {
		t.Fatal(err)
	}
	c.base, c.now = s.URL, func() time.Time { return now }
	return c
}

func rows(from, n int) string {
	list := []string{}
	for i := from; i < from+n; i++ {
		list = append(list, fmt.Sprintf(`{"id":%d,"name":"repo-%d","private":false,"archived":true,"language":"Go","open_issues_count":3,"pushed_at":"2026-01-01T00:00:00Z","description":"must not be kept","clone_url":"https://evil.example"}`, i, i))
	}
	return "[" + strings.Join(list, ",") + "]"
}

func TestCollectKeepsOnlyDeclaredFields(t *testing.T) {
	c := start(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "1" {
			fmt.Fprint(w, rows(1, 100))
			return
		}
		fmt.Fprint(w, rows(100, 2)) // Repeats number 100, as a shifting list can.
	})
	b, err := c.Collect(context.Background())
	if err != nil || len(b.Entities) != 101 || b.Partial != "" {
		t.Fatal(err, len(b.Entities), b.Partial)
	}
	if err := c.Describe().Validate(); err != nil {
		t.Fatal(err)
	}
	if err := c.Describe().Check(b, now); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(b.Entities[0])
	want := `{"id":"repository/1","kind":"repository","name":"repo-1","link":"https://github.com/Example-Org/repo-1","observed_at":"2026-01-02T03:04:05Z","values":{"archived":true,"language":"Go","last-push":"2026-01-01T00:00:00Z","open-items":3}}`
	if string(out) != want {
		t.Fatal(string(out))
	}
}

func TestEmptyRepositoryAndPageLimit(t *testing.T) {
	c := start(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `[{"id":1,"name":"new","private":false,"language":null,"pushed_at":null}]`)
	})
	b, err := c.Collect(context.Background())
	if err != nil || len(b.Entities) != 1 || len(b.Entities[0].Values) != 2 || c.Describe().Check(b, now) != nil {
		t.Fatal(err, b)
	}
	calls := 0
	c = start(t, func(w http.ResponseWriter, _ *http.Request) { calls++; fmt.Fprint(w, rows(calls*100, 100)) })
	b, err = c.Collect(context.Background())
	if err != nil || calls != maxPages || len(b.Entities) != maxPages*pageSize || b.Partial == "" {
		t.Fatal(err, calls, len(b.Entities), b.Partial)
	}
}

func TestRefusedAnswers(t *testing.T) {
	for name, body := range map[string]string{
		"private repository": `[{"id":1,"name":"a","private":true}]`,
		"visibility missing": `[{"id":1,"name":"a"}]`,
		"unsafe name":        `[{"id":1,"name":"../a","private":false}]`,
		"no ID":              `[{"name":"a","private":false}]`,
		"not a list":         `{"message":"hello"}`,
		"null":               `null`,
		"cut short":          `[{"id":1`,
		"too many rows":      rows(1, 101),
		"too large":          "[]" + strings.Repeat(" ", maxBody),
	} {
		c := start(t, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, body) })
		if b, err := c.Collect(context.Background()); !errors.Is(err, observation.ErrInvalid) || len(b.Entities) != 0 {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestFailures(t *testing.T) {
	limited := func(at time.Time) func(error) bool {
		return func(err error) bool {
			var l observation.RateLimited
			return errors.As(err, &l) && l.RetryAt.Equal(at)
		}
	}
	is := func(want error) func(error) bool { return func(err error) bool { return errors.Is(err, want) } }
	for _, x := range []struct {
		name   string
		status int
		header map[string]string
		want   func(error) bool
	}{
		{"unauthorized", 401, nil, is(observation.ErrDenied)},
		{"forbidden", 403, map[string]string{"X-RateLimit-Remaining": "12"}, is(observation.ErrDenied)},
		{"no such account", 404, nil, is(observation.ErrDenied)},
		{"server error", 502, nil, is(observation.ErrUnavailable)},
		{"hourly limit", 403, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": fmt.Sprint(now.Add(40 * time.Minute).Unix())}, limited(now.Add(40 * time.Minute))},
		{"retry after", 429, map[string]string{"Retry-After": "90"}, limited(now.Add(90 * time.Second))},
		{"no hint", 429, nil, limited(now.Add(time.Minute))},
		{"absurd wait", 429, map[string]string{"Retry-After": "2000000000"}, limited(now.Add(2 * time.Hour))},
	} {
		c := start(t, func(w http.ResponseWriter, _ *http.Request) {
			for k, v := range x.header {
				w.Header().Set(k, v)
			}
			w.WriteHeader(x.status)
		})
		if b, err := c.Collect(context.Background()); !x.want(err) || len(b.Entities) != 0 {
			t.Errorf("%s: %v", x.name, err)
		}
	}
	// A failure on a later page must not look like a complete, shorter list.
	c := start(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			w.WriteHeader(500)
			return
		}
		fmt.Fprint(w, rows(1, 100))
	})
	if b, err := c.Collect(context.Background()); err == nil || len(b.Entities) != 0 {
		t.Error("an interrupted list was accepted")
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the redirect was followed")
		fmt.Fprint(w, rows(1, 1))
	}))
	defer other.Close()
	c := start(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, http.StatusFound) })
	if _, err := c.Collect(context.Background()); !errors.Is(err, observation.ErrUnavailable) {
		t.Error(err)
	}
}

func TestAccountNames(t *testing.T) {
	for _, bad := range []string{"", "-a", "a-", "a/b", "a?x=1", "..", "a b", strings.Repeat("a", 40)} {
		if _, err := New(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
