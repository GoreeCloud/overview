// Package history works out what changed between two reads of a source, and can
// keep the result on disk between restarts.
package history

import (
	"slices"
	"time"

	"github.com/GoreeCloud/overview/internal/observation"
)

const (
	MaxAge     = 90 * 24 * time.Hour
	MaxChanges = 1000 // For each source.
)

type What string

const (
	Added   What = "added"
	Removed What = "removed"
	Changed What = "changed"
)

// Change is one difference. Metric is a declared value, or "name" or "status"
// for the item itself. It is empty when an item was added or removed.
type Change struct {
	At     time.Time          `json:"at"`
	Kind   string             `json:"kind"`
	ID     string             `json:"id"`
	Name   string             `json:"name"`
	What   What               `json:"what"`
	Metric string             `json:"metric,omitempty"`
	Before *observation.Value `json:"before,omitempty"`
	After  *observation.Value `json:"after,omitempty"`
}

// Record is everything known about one source. A zero At means nothing yet.
type Record struct {
	At    time.Time
	Batch observation.Batch
	// Unseen holds items that an incomplete read did not mention. They may
	// still exist, so they are neither shown nor reported as removed.
	Unseen  []observation.Entity
	Changes []Change // Newest first.
}

// Next returns the record after a new accepted read. It does not alter r.
func (r Record) Next(d observation.Descriptor, batch observation.Batch, at time.Time) Record {
	next := Record{At: at, Batch: batch}
	known := map[string]observation.Entity{}
	for _, list := range [][]observation.Entity{r.Batch.Entities, r.Unseen} {
		for _, e := range list {
			known[e.ID] = e
		}
	}
	var fresh []Change
	for _, e := range batch.Entities {
		old, existed := known[e.ID]
		delete(known, e.ID)
		switch {
		case r.At.IsZero():
			// The first read is the starting point, not a list of additions.
		case !existed:
			fresh = append(fresh, Change{At: at, Kind: e.Kind, ID: e.ID, Name: e.Name, What: Added})
		default:
			fresh = append(fresh, compare(d, old, e, at)...)
		}
	}
	for _, list := range [][]observation.Entity{r.Batch.Entities, r.Unseen} {
		for _, e := range list {
			if _, gone := known[e.ID]; !gone {
				continue
			}
			if batch.Partial != "" {
				next.Unseen = append(next.Unseen, e)
			} else {
				fresh = append(fresh, Change{At: at, Kind: e.Kind, ID: e.ID, Name: e.Name, What: Removed})
			}
		}
	}
	if len(next.Unseen) > observation.MaxEntities {
		next.Unseen = next.Unseen[:observation.MaxEntities]
	}
	next.Changes = trim(append(fresh, r.Changes...), at)
	return next
}

func compare(d observation.Descriptor, old, e observation.Entity, at time.Time) []Change {
	var out []Change
	add := func(metric string, before, after *observation.Value) {
		out = append(out, Change{At: at, Kind: e.Kind, ID: e.ID, Name: e.Name, What: Changed, Metric: metric, Before: before, After: after})
	}
	text := func(s string) *observation.Value { v := observation.TextOf(s); return &v }
	if old.Name != e.Name {
		add("name", text(old.Name), text(e.Name))
	}
	if old.Status != e.Status {
		add("status", text(statusText(old.Status)), text(statusText(e.Status)))
	}
	var metrics []string
	for m := range old.Values {
		metrics = append(metrics, m)
	}
	for m := range e.Values {
		if _, both := old.Values[m]; !both {
			metrics = append(metrics, m)
		}
	}
	slices.Sort(metrics)
	for _, m := range metrics {
		before, had := old.Values[m]
		after, has := e.Values[m]
		if d.Volatile(e.Kind, m) || (had && has && before.Equal(after)) {
			continue
		}
		var b, a *observation.Value
		if had {
			b = &before
		}
		if has {
			a = &after
		}
		add(m, b, a)
	}
	return out
}

func statusText(s observation.Status) string {
	switch s {
	case observation.OK:
		return "OK"
	case observation.Attention:
		return "Needs attention"
	case observation.Unknown:
		return "Unknown"
	}
	return "Not assessed"
}

func trim(changes []Change, now time.Time) []Change {
	oldest := now.Add(-MaxAge)
	kept := make([]Change, 0, min(len(changes), MaxChanges))
	for _, c := range changes {
		if len(kept) == MaxChanges {
			break
		}
		if !c.At.Before(oldest) {
			kept = append(kept, c)
		}
	}
	return kept
}
