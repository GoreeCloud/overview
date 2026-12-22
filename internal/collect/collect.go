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

	"github.com/GoreeCloud/overview/internal/history"
	"github.com/GoreeCloud/overview/internal/observation"
)

const (
	maxParallel = 4
	maxBackoff  = time.Hour
	maxShown    = 100 // Changes sent for each source.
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
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Scope       string    `json:"scope"`
	State       State     `json:"state"`
	Detail      string    `json:"detail,omitempty"`
	LastSuccess time.Time `json:"last_success,omitzero"`
	LastAttempt time.Time `json:"last_attempt,omitzero"`
	NextAttempt time.Time `json:"next_attempt,omitzero"`
	// NotSaved means the last result or removal did not reach the disk.
	NotSaved bool                 `json:"not_saved,omitempty"`
	Changes  []history.Change     `json:"changes"`
	Kinds    []observation.Kind   `json:"kinds"`
	Entities []observation.Entity `json:"entities"`
}

type View struct {
	Schema int `json:"schema"`
	// Saved is false when results are forgotten once Overview stops.
	Saved       bool      `json:"saved"`
	GeneratedAt time.Time `json:"generated_at"`
	Sources     []Source  `json:"sources"`
}

type source struct {
	connector observation.Connector
	about     observation.Descriptor
	running   chan struct{} // Holds one token while Collect is running.

	mu          sync.Mutex
	record      history.Record
	notSaved    bool
	err         error
	failures    int
	lastAttempt time.Time
	nextAttempt time.Time
}

type Hub struct {
	sources []*source
	slots   chan struct{}
	now     func() time.Time
	store   *history.Store
}

// New prepares the sources. With a store, it starts from what was saved.
func New(now func() time.Time, store *history.Store, connectors ...observation.Connector) (*Hub, error) {
	h := &Hub{slots: make(chan struct{}, maxParallel), now: func() time.Time { return now().UTC() }, store: store}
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
		s := &source{connector: c, about: about, running: make(chan struct{}, 1)}
		if store != nil {
			record, err := store.Load(about, h.now())
			if err != nil {
				return nil, err
			}
			s.record, s.lastAttempt = record, record.At
		}
		h.sources = append(h.sources, s)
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
			for wait := h.firstWait(s); ; wait = h.attempt(ctx, s) {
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

// firstWait keeps repeated restarts from using up a source's request limit.
// Sources read every few minutes or more often are simply read at once.
func (h *Hub) firstWait(s *source) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.about.Every <= 5*time.Minute || s.record.At.IsZero() {
		return 0
	}
	wait := max(0, min(s.about.Every, s.record.At.Add(s.about.Every).Sub(h.now())))
	s.nextAttempt = h.now().Add(wait)
	return wait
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

	// Only this function changes the record, and never twice at once for one
	// source. The disk is used without the lock, so it cannot hold up the page.
	s.mu.Lock()
	record, notSaved := s.record, s.notSaved
	s.mu.Unlock()
	switch {
	case err == nil:
		record = record.Next(s.about, batch, now)
		if h.store != nil {
			notSaved = h.store.Save(s.about, record) != nil
		}
	case errors.Is(err, observation.ErrDenied):
		// Access was withdrawn, so what it once allowed must go too.
		record = history.Record{}
		if h.store != nil {
			notSaved = h.store.Erase(s.about) != nil
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.record, s.notSaved, s.lastAttempt, s.err = record, notSaved, now, err
	wait := s.about.Every
	if err == nil {
		s.failures = 0
	} else {
		s.failures++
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
	v := View{Schema: 1, Saved: h.store != nil, GeneratedAt: now.UTC(), Sources: []Source{}}
	for _, s := range h.sources {
		s.mu.Lock()
		out := Source{
			ID: s.about.ID, Name: s.about.Name, Scope: s.about.Scope, Kinds: s.about.Kinds,
			LastSuccess: s.record.At, LastAttempt: s.lastAttempt, NextAttempt: s.nextAttempt,
			// Records are replaced, never edited, so sharing the slices is safe.
			Entities: s.record.Batch.Entities, Changes: s.record.Changes, NotSaved: s.notSaved,
		}
		out.State, out.Detail = s.state(now)
		s.mu.Unlock()
		if out.Entities == nil {
			out.Entities = []observation.Entity{}
		}
		if out.Changes == nil {
			out.Changes = []history.Change{}
		}
		out.Changes = out.Changes[:min(len(out.Changes), maxShown)]
		v.Sources = append(v.Sources, out)
	}
	return v
}

func (s *source) state(now time.Time) (State, string) {
	hasData := !s.record.At.IsZero()
	switch {
	case s.lastAttempt.IsZero():
		return Waiting, ""
	case errors.Is(s.err, observation.ErrDenied):
		return Denied, "Access was refused, so nothing from this source is kept."
	case !hasData:
		return Unavailable, explain(s.err)
	case now.Sub(s.record.At) > s.about.StaleAfter:
		if s.err == nil {
			return Stale, "No recent update."
		}
		return Stale, explain(s.err)
	case s.err != nil:
		return Delayed, explain(s.err)
	case s.record.Batch.Partial != "":
		return Partial, s.record.Batch.Partial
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
