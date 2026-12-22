// Package collect runs connectors on a schedule and keeps the last accepted
// result of each. One slow, failing or crashing source never affects another.
package collect

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/GoreeCloud/overview/internal/observation"
)

const (
	maxParallel = 4
	maxBackoff  = time.Hour
)

// State describes how far a source's data can be trusted right now.
type State string

const (
	Waiting     State = "waiting"     // No answer yet.
	Current     State = "current"     // Read in full, recently.
	Partial     State = "partial"     // Read recently, but not in full.
	Delayed     State = "delayed"     // The last attempt failed. Older data is still recent.
	Stale       State = "stale"       // The data is too old to rely on.
	Denied      State = "denied"      // Access was refused. Earlier data was removed.
	Unavailable State = "unavailable" // Failed, and there is no earlier data.
)

type Source struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Scope       string               `json:"scope"`
	State       State                `json:"state"`
	Detail      string               `json:"detail,omitempty"`
	LastSuccess time.Time            `json:"last_success,omitzero"`
	LastAttempt time.Time            `json:"last_attempt,omitzero"`
	NextAttempt time.Time            `json:"next_attempt,omitzero"`
	Kinds       []observation.Kind   `json:"kinds"`
	Entities    []observation.Entity `json:"entities"`
}

type View struct {
	Schema      int       `json:"schema"`
	GeneratedAt time.Time `json:"generated_at"`
	Sources     []Source  `json:"sources"`
}

type source struct {
	connector observation.Connector
	about     observation.Descriptor
	running   chan struct{} // Holds one token while Collect is running.

	mu          sync.Mutex
	batch       observation.Batch
	err         error
	failures    int
	lastSuccess time.Time
	lastAttempt time.Time
	nextAttempt time.Time
}

type Hub struct {
	sources []*source
	slots   chan struct{}
	now     func() time.Time
}

func New(now func() time.Time, connectors ...observation.Connector) (*Hub, error) {
	h := &Hub{slots: make(chan struct{}, maxParallel), now: func() time.Time { return now().UTC() }}
	seen := map[string]bool{}
	for _, c := range connectors {
		about := c.Describe()
		if err := about.Validate(); err != nil {
			return nil, err
		}
		if seen[about.ID] {
			return nil, fmt.Errorf("connector %q is listed twice", about.ID)
		}
		seen[about.ID] = true
		h.sources = append(h.sources, &source{connector: c, about: about, running: make(chan struct{}, 1)})
	}
	return h, nil
}

// Run collects from every source until ctx ends.
func (h *Hub) Run(ctx context.Context) {
	var all sync.WaitGroup
	for _, s := range h.sources {
		all.Add(1)
		go func() {
			defer all.Done()
			for {
				wait := h.attempt(ctx, s)
				select {
				case <-ctx.Done():
					return
				case <-time.After(wait):
				}
			}
		}()
	}
	all.Wait()
}

// attempt collects once and returns how long to wait before the next one.
func (h *Hub) attempt(ctx context.Context, s *source) time.Duration {
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	case <-ctx.Done():
		return 0
	}
	batch, err := s.collect(ctx)
	if ctx.Err() != nil {
		return 0
	}
	now := h.now()
	if err == nil {
		err = s.about.Check(batch, now)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastAttempt, s.err = now, err
	wait := s.about.Every
	if err == nil {
		s.batch, s.lastSuccess, s.failures = batch, now, 0
	} else {
		s.failures++
		if errors.Is(err, observation.ErrDenied) {
			// Access was withdrawn, so what it once allowed must go too.
			s.batch, s.lastSuccess = observation.Batch{}, time.Time{}
		}
		wait = backoff(s.about.Every, s.failures)
		var limited observation.RateLimited
		if errors.As(err, &limited) {
			wait = max(wait, limited.RetryAt.Sub(now))
		}
	}
	// Spread requests so that sources do not all wake together.
	wait += time.Duration(rand.Int64N(int64(wait)/10 + 1))
	s.nextAttempt = now.Add(wait)
	return wait
}

func backoff(every time.Duration, failures int) time.Duration {
	wait := every
	for i := 1; i < failures && wait < maxBackoff; i++ {
		wait *= 2
	}
	return max(every, min(wait, maxBackoff))
}

type outcome struct {
	batch observation.Batch
	err   error
}

// collect enforces the deadline even on a connector that ignores its context,
// and never starts a second read while the first is still going.
func (s *source) collect(ctx context.Context) (observation.Batch, error) {
	select {
	case s.running <- struct{}{}:
	default:
		return observation.Batch{}, observation.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, s.about.Timeout)
	defer cancel()
	done := make(chan outcome, 1)
	go func() {
		o := outcome{err: observation.ErrUnavailable}
		// Free the source before handing over the result, or a prompt next
		// attempt would find it still busy.
		defer func() {
			if recover() != nil {
				o = outcome{err: observation.ErrUnavailable}
			}
			<-s.running
			done <- o
		}()
		o.batch, o.err = s.connector.Collect(ctx)
	}()
	select {
	case o := <-done:
		return o.batch, o.err
	case <-ctx.Done():
		return observation.Batch{}, observation.ErrUnavailable
	}
}

// View is a consistent copy of each source. Freshness is worked out when it is
// read, so data goes stale even if collection stops completely.
func (h *Hub) View() View {
	now := h.now()
	v := View{Schema: 1, GeneratedAt: now.UTC(), Sources: []Source{}}
	for _, s := range h.sources {
		s.mu.Lock()
		out := Source{
			ID: s.about.ID, Name: s.about.Name, Scope: s.about.Scope, Kinds: s.about.Kinds,
			LastSuccess: s.lastSuccess, LastAttempt: s.lastAttempt, NextAttempt: s.nextAttempt,
			// Batches are replaced, never edited, so sharing the slice is safe.
			Entities: s.batch.Entities,
		}
		out.State, out.Detail = s.state(now)
		s.mu.Unlock()
		if out.Entities == nil {
			out.Entities = []observation.Entity{}
		}
		v.Sources = append(v.Sources, out)
	}
	return v
}

func (s *source) state(now time.Time) (State, string) {
	hasData := !s.lastSuccess.IsZero()
	switch {
	case s.lastAttempt.IsZero():
		return Waiting, ""
	case errors.Is(s.err, observation.ErrDenied):
		return Denied, "Access was refused, so nothing from this source is kept."
	case !hasData:
		return Unavailable, explain(s.err)
	case now.Sub(s.lastSuccess) > s.about.StaleAfter:
		if s.err == nil {
			return Stale, "No recent update."
		}
		return Stale, explain(s.err)
	case s.err != nil:
		return Delayed, explain(s.err)
	case s.batch.Partial != "":
		return Partial, s.batch.Partial
	}
	return Current, ""
}

// explain never repeats a connector's own error text, which could hold an
// address or a credential.
func explain(err error) string {
	var limited observation.RateLimited
	switch {
	case errors.As(err, &limited):
		return "The source's request limit was reached."
	case errors.Is(err, observation.ErrInvalid):
		return "The source sent data that Overview did not accept."
	}
	return "The source did not respond as expected."
}
