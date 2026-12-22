package collect

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/GoreeCloud/overview/internal/history"
	"github.com/GoreeCloud/overview/internal/observation"
)

func TestSavedResults(t *testing.T) {
	c := &clock{at: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	dir := filepath.Join(t.TempDir(), "data")
	var failure error
	name := "A"
	source := fake{"one", func(context.Context) (observation.Batch, error) {
		b := batch(c)
		b.Entities[0].Name = name
		return b, failure
	}}
	start := func() (*Hub, func()) {
		t.Helper()
		store, err := history.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		h, err := New(c.now, store, source)
		if err != nil {
			t.Fatal(err)
		}
		return h, func() { store.Close() }
	}
	attempt := func(h *Hub) { h.attempt(context.Background(), h.sources[0]) }

	h, stop := start()
	attempt(h)
	name = "B"
	attempt(h)
	stop()

	h, stop = start()
	v := h.View()
	if s := v.Sources[0]; !v.Saved || s.State != Current || len(s.Entities) != 1 || len(s.Changes) != 1 || s.NotSaved {
		t.Fatalf("a restart lost results: %+v", s)
	}
	c.add(11 * time.Minute)
	if s := h.View().Sources[0]; s.State != Stale {
		t.Fatal("old saved data looks current:", s.State)
	}
	failure = observation.ErrDenied
	attempt(h)
	if s := h.View().Sources[0]; s.State != Denied || len(s.Changes) != 0 || s.NotSaved {
		t.Fatalf("%+v", s)
	}
	if _, err := os.Stat(filepath.Join(dir, "one.json")); !os.IsNotExist(err) {
		t.Fatal("data from a refused source stayed on disk")
	}
	failure = nil
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	attempt(h)
	if s := h.View().Sources[0]; s.State != Current || !s.NotSaved {
		t.Fatal("a failed save was not reported")
	}
	stop()
}

type slow struct{ fake }

func (s slow) Describe() observation.Descriptor {
	d := s.fake.Describe()
	d.Every, d.StaleAfter = 15*time.Minute, time.Hour
	return d
}

func TestRestartsRespectTheInterval(t *testing.T) {
	c := &clock{at: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	quick := fake{"quick", func(context.Context) (observation.Batch, error) { return batch(c), nil }}
	late := slow{fake{"late", quick.read}}
	h := hub(t, c, quick, late)
	wait := func(i int, want time.Duration) {
		t.Helper()
		if got := h.firstWait(h.sources[i]); got != want {
			t.Fatal(got, want)
		}
	}
	wait(1, 0)
	for _, s := range h.sources {
		h.attempt(context.Background(), s)
	}
	c.add(5 * time.Minute)
	wait(0, 0)
	wait(1, 10*time.Minute)
	c.add(time.Hour)
	wait(1, 0)
	c.add(-24 * time.Hour)
	wait(1, 15*time.Minute)
}
