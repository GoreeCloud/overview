// Package demo provides invented sources that show every source state.
// Nothing here is read from a real system.
package demo

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/GoreeCloud/overview/internal/observation"
)

type source struct {
	about observation.Descriptor
	read  func(call int64) (observation.Batch, error)
	calls atomic.Int64
}

func (s *source) Describe() observation.Descriptor { return s.about }
func (s *source) Collect(context.Context) (observation.Batch, error) {
	return s.read(s.calls.Add(1))
}

// Sources returns the sample connectors. Times are relative to start.
func Sources(start time.Time) []observation.Connector {
	describe := func(id, name, scope string, kinds ...observation.Kind) observation.Descriptor {
		return observation.Descriptor{ID: id, Name: name, Scope: scope, Kinds: kinds,
			Every: time.Second, StaleAfter: time.Hour, Timeout: time.Second}
	}
	repositories := observation.Kind{Name: "repository", Label: "Repositories", Metrics: []observation.Metric{
		{Name: "last-push", Label: "Last push", Type: observation.Time},
		{Name: "open-items", Label: "Open issues and pull requests", Type: observation.Count},
		{Name: "archived", Label: "Archived", Type: observation.Flag},
	}}
	services := observation.Kind{Name: "service", Label: "Services", Metrics: []observation.Metric{
		{Name: "uptime-days", Label: "Days running", Type: observation.Count},
		{Name: "version", Label: "Version", Type: observation.Text},
	}}
	devices := observation.Kind{Name: "device", Label: "Devices", Metrics: []observation.Metric{
		{Name: "system", Label: "System", Type: observation.Text},
		{Name: "disk-used", Label: "Disk used", Type: observation.Percent, Volatile: true},
	}}

	code := func(call int64) (observation.Batch, error) {
		var b observation.Batch
		extra := map[bool]int64{true: 2}[call > 1] // So that a change can be seen.
		for i, n := range []string{"sample-atlas", "sample-beacon", "sample-cedar", "sample-drift-with-a-much-longer-repository-name"} {
			b.Entities = append(b.Entities, observation.Entity{ID: "repository/" + n, Kind: "repository", Name: n, ObservedAt: start,
				Values: map[string]observation.Value{
					"last-push":  observation.TimeOf(start.Add(-time.Duration(1+i*i*9) * time.Hour)),
					"open-items": observation.CountOf(int64(i*3) + extra*int64(i%2)), "archived": observation.FlagOf(i == 2),
				}})
		}
		return b, nil
	}
	running := func(int64) (observation.Batch, error) {
		e := func(name string, status observation.Status, reason string, days int64) observation.Entity {
			return observation.Entity{ID: "service/" + name, Kind: "service", Name: name, ObservedAt: start, Status: status, Reason: reason,
				Values: map[string]observation.Value{"uptime-days": observation.CountOf(days), "version": observation.TextOf("0.0-sample")}}
		}
		return observation.Batch{Partial: "One sample host did not answer.", Entities: []observation.Entity{
			e("sample-calendar", observation.OK, "", 12),
			e("sample-photos", observation.Attention, "Restarted 4 times today", 0),
			e("sample-notes", observation.Unknown, "No health check is set up", 31),
		}}, nil
	}
	flaky := func(call int64) (observation.Batch, error) {
		if call > 1 {
			return observation.Batch{}, observation.ErrUnavailable
		}
		return observation.Batch{Entities: []observation.Entity{{ID: "device/sample-laptop", Kind: "device", Name: "sample-laptop",
			ObservedAt: start, Values: map[string]observation.Value{"system": observation.TextOf("Linux"), "disk-used": observation.PercentOf(41)}}}}, nil
	}
	fail := func(err error) func(int64) (observation.Batch, error) {
		return func(int64) (observation.Batch, error) { return observation.Batch{}, err }
	}
	return []observation.Connector{
		&source{about: describe("sample-code", "Sample code host", "Invented repositories.", repositories), read: code},
		&source{about: describe("sample-services", "Sample services", "Invented services.", services), read: running},
		&source{about: describe("sample-network", "Sample network", "Invented devices.", devices), read: flaky},
		&source{about: describe("sample-dns", "Sample DNS", "Always refuses access.", devices), read: fail(observation.ErrDenied)},
		&source{about: describe("sample-hosting", "Sample hosting", "Never responds.", devices), read: fail(observation.ErrUnavailable)},
	}
}
