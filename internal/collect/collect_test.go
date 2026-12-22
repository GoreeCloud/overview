package collect

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GoreeCloud/overview/internal/observation"
)

type fake struct {
	id   string
	read func(context.Context) (observation.Batch, error)
}

func (f fake) Describe() observation.Descriptor {
	return observation.Descriptor{ID: f.id, Name: f.id, Scope: "Test only.",
		Kinds: []observation.Kind{{Name: "thing", Label: "Things"}},
		Every: time.Minute, StaleAfter: 10 * time.Minute, Timeout: 50 * time.Millisecond}
}
func (f fake) Collect(ctx context.Context) (observation.Batch, error) { return f.read(ctx) }

type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.at }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

func batch(c *clock) observation.Batch {
	return observation.Batch{Entities: []observation.Entity{{ID: "a", Kind: "thing", Name: "A", ObservedAt: c.now()}}}
}

func hub(t *testing.T, c *clock, connectors ...observation.Connector) *Hub {
	t.Helper()
	h, err := New(c.now, nil, connectors...)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestStates(t *testing.T) {
	c := &clock{at: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	var result observation.Batch
	var failure error
	h := hub(t, c, fake{"one", func(context.Context) (observation.Batch, error) { return result, failure }})
	want := func(state State, entities int) Source {
		t.Helper()
		s := h.View().Sources[0]
		if s.State != state || len(s.Entities) != entities || s.Entities == nil {
			t.Fatalf("got %s with %d entities, want %s with %d", s.State, len(s.Entities), state, entities)
		}
		return s
	}
	step := func() time.Duration { return h.attempt(context.Background(), h.sources[0]) }

	want(Waiting, 0)
	failure = errors.New("dial https://user:hunter2@internal.example")
	step()
	if s := want(Unavailable, 0); strings.Contains(s.Detail, "hunter2") {
		t.Fatal("connector error text was exposed")
	}
	result, failure = batch(c), nil
	step()
	want(Current, 1)
	result.Partial = "One host missing."
	step()
	if want(Partial, 1).Detail != "One host missing." {
		t.Fatal("missing explanation")
	}
	failure = observation.ErrUnavailable
	step()
	want(Delayed, 1)
	c.add(10*time.Minute + time.Second)
	want(Stale, 1) // With no further attempt at all.
	failure = nil
	result.Partial = ""
	step()
	want(Current, 1)
	result.Entities = []observation.Entity{{ID: "b", Kind: "undeclared", Name: "B", ObservedAt: c.now()}}
	step()
	if s := want(Delayed, 1); s.Entities[0].ID != "a" {
		t.Fatal("refused data replaced accepted data")
	}
	failure = observation.ErrDenied
	step()
	if s := want(Denied, 0); !s.LastSuccess.IsZero() {
		t.Fatal("a refused source kept its history")
	}
}

func TestBackoffAndRateLimit(t *testing.T) {
	c := &clock{at: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	failure := error(observation.ErrUnavailable)
	h := hub(t, c, fake{"one", func(context.Context) (observation.Batch, error) { return observation.Batch{}, failure }})
	step := func() time.Duration { return h.attempt(context.Background(), h.sources[0]) }
	between := func(got, low time.Duration) {
		t.Helper()
		if got < low || got > low+low/10+1 {
			t.Fatalf("waited %s, want %s to %s", got, low, low+low/10)
		}
	}
	for _, want := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute} {
		between(step(), want)
	}
	for range 20 {
		step()
	}
	between(step(), maxBackoff)
	failure = observation.RateLimited{RetryAt: c.now().Add(90 * time.Minute)}
	between(step(), 90*time.Minute)
	failure = nil
	between(step(), time.Minute)
	if got := backoff(2*time.Hour, 5); got != 2*time.Hour {
		t.Fatal("backoff polled faster than the normal interval", got)
	}
}

func TestOneSourceCannotAffectAnother(t *testing.T) {
	c := &clock{at: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	release := make(chan struct{})
	var mu sync.Mutex
	calls := 0
	h := hub(t, c,
		fake{"crash", func(context.Context) (observation.Batch, error) { panic("boom") }},
		fake{"stuck", func(context.Context) (observation.Batch, error) {
			mu.Lock()
			calls++
			mu.Unlock()
			<-release // Ignores its deadline.
			return observation.Batch{}, nil
		}},
		fake{"good", func(context.Context) (observation.Batch, error) { return batch(c), nil }})
	for range 2 {
		for _, s := range h.sources {
			h.attempt(context.Background(), s)
		}
	}
	v := h.View()
	if v.Sources[0].State != Unavailable || v.Sources[1].State != Unavailable || v.Sources[2].State != Current {
		t.Fatal(v.Sources[0].State, v.Sources[1].State, v.Sources[2].State)
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Fatal("a stuck source was read again while still running:", calls)
	}
	close(release)
}

func TestSourceIsFreeAsSoonAsItAnswers(t *testing.T) {
	c := &clock{at: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	h := hub(t, c, fake{"good", func(context.Context) (observation.Batch, error) { return batch(c), nil }})
	for i := range 5000 {
		h.attempt(context.Background(), h.sources[0])
		if s := h.View().Sources[0]; s.State != Current {
			t.Fatalf("attempt %d: %s", i, s.State)
		}
	}
}

func TestRunStops(t *testing.T) {
	c := &clock{at: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	h := hub(t, c, fake{"good", func(context.Context) (observation.Batch, error) { return batch(c), nil }})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	for deadline := time.Now().Add(5 * time.Second); h.View().Sources[0].State != Current; {
		if time.Now().After(deadline) {
			t.Fatal("nothing was collected")
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("did not stop")
	}
}

func TestNewRefusesBadConnectors(t *testing.T) {
	c := &clock{}
	if _, err := New(c.now, nil, fake{id: "one"}, fake{id: "one"}); err == nil {
		t.Fatal("duplicate accepted")
	}
	if _, err := New(c.now, nil, fake{id: "Not Valid"}); err == nil {
		t.Fatal("invalid descriptor accepted")
	}
	if v := hub(t, c).View(); v.Sources == nil || len(v.Sources) != 0 {
		t.Fatal("no sources should give an empty list")
	}
}
