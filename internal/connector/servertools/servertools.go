// Package servertools shows the server reports that GoreeCloud Server Tools
// writes to a private folder. It only reads those files. It has no connection
// to a server, to Docker or to any service, so it cannot control them.
package servertools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/GoreeCloud/overview/internal/observation"
)

const (
	maxFile  = 256 << 10
	maxHosts = 100
	// Server Tools reports resources every 15 minutes, and containers and
	// services every hour. These are its own limits for a usable report.
	maxAge       = 30 * time.Minute
	maxDetailAge = 2 * time.Hour
	clockSkew    = 5 * time.Minute
	// The first warning levels in its storage and memory policies.
	diskWarning   = 80
	memoryWarning = 85
)

var slot = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

type Connector struct {
	dir string
	now func() time.Time
}

func New(dir string) *Connector { return &Connector{dir: dir, now: time.Now} }

func (c *Connector) Describe() observation.Descriptor {
	return observation.Descriptor{
		ID: "servers", Name: "Server Tools",
		Scope: "Report files on this computer: memory, disk, and numbers of containers and services. No container names, logs or control.",
		Kinds: []observation.Kind{{Name: "server", Label: "Servers", Metrics: []observation.Metric{
			{Name: "disk-used", Label: "Disk used", Type: observation.Percent, Volatile: true},
			{Name: "memory-used", Label: "Memory used", Type: observation.Percent, Volatile: true},
			{Name: "containers-running", Label: "Containers running", Type: observation.Count},
			{Name: "containers-stopped", Label: "Containers stopped", Type: observation.Count},
			{Name: "services-failed", Label: "Services failed", Type: observation.Count},
			{Name: "last-report", Label: "Last report", Type: observation.Time, Volatile: true},
		}}},
		Every: 2 * time.Minute, StaleAfter: 10 * time.Minute, Timeout: 10 * time.Second,
	}
}

// resources is the part of a Server Tools resource report used here.
type resources struct {
	Schema          int       `json:"schema_version"`
	Scope           string    `json:"scope"`
	Slot            string    `json:"slot"`
	ObservedAt      time.Time `json:"observed_at"`
	Crosscheck      string    `json:"capacity_crosscheck"`
	MemoryAvailable *int64    `json:"memory_available_bytes"`
	MemoryTotal     *int64    `json:"memory_total_bytes"`
	DiskPercent     *int64    `json:"root_use_percent"`
}

func (r resources) valid(now time.Time) bool {
	return r.Schema == 1 && r.Scope == "local_root_and_memory" && slot.MatchString(r.Slot) && past(r.ObservedAt, now) &&
		r.MemoryAvailable != nil && r.MemoryTotal != nil && r.DiskPercent != nil &&
		*r.MemoryTotal > 0 && *r.MemoryTotal < 1<<55 && *r.MemoryAvailable >= 0 && *r.MemoryAvailable <= *r.MemoryTotal &&
		*r.DiskPercent >= 0 && *r.DiskPercent <= 100
}

// details is the part of an extended report used here.
type details struct {
	Schema     int       `json:"schema"`
	Kind       string    `json:"kind"`
	Slot       string    `json:"slot"`
	ObservedAt time.Time `json:"observed_at"`
	Sections   struct {
		Docker struct {
			State string `json:"state"`
			Data  struct {
				Installed  bool              `json:"installed"`
				Runtime    string            `json:"local_runtime"`
				Containers map[string]*int64 `json:"containers"`
			} `json:"data"`
		} `json:"docker"`
		Services struct {
			Data struct {
				Failed *int64 `json:"failed"`
			} `json:"data"`
		} `json:"system_services"`
	} `json:"sections"`
}

func (d details) valid(now time.Time) bool {
	if d.Schema != 1 || d.Kind != "extended-inventory-preview" || !slot.MatchString(d.Slot) || !past(d.ObservedAt, now) {
		return false
	}
	if n := d.Sections.Services.Data.Failed; n != nil && *n < 0 {
		return false
	}
	docker := d.Sections.Docker.Data
	for _, n := range docker.Containers {
		if n == nil || *n < 0 || *n > 1<<31 {
			return false
		}
	}
	return docker.Runtime != "observed" || docker.Containers["running"] != nil
}

func past(t, now time.Time) bool { return !t.IsZero() && !t.After(now.Add(clockSkew)) }

// reports holds the newest usable report for each server.
type reports struct {
	now       time.Time
	known     map[string]bool
	resources map[string]resources
	details   map[string]details
}

func (all *reports) addResources(r resources) error {
	if !r.valid(all.now) {
		return observation.ErrInvalid
	}
	all.known[r.Slot] = true
	if r.ObservedAt.After(all.resources[r.Slot].ObservedAt) {
		all.resources[r.Slot] = r
	}
	return nil
}

func (all *reports) addDetails(d details) error {
	if !d.valid(all.now) {
		return observation.ErrInvalid
	}
	all.known[d.Slot] = true
	if d.ObservedAt.After(all.details[d.Slot].ObservedAt) {
		all.details[d.Slot] = d
	}
	return nil
}

// Every server has its own two reports. The one that coordinates also has
// combined reports, which can name a server without having heard from it.
func (all *reports) load(dir string) (found bool, err error) {
	var own resources
	var fleet struct {
		Schema int    `json:"schema_version"`
		Kind   string `json:"kind"`
		Hosts  []struct {
			Slot        string     `json:"slot"`
			Observation *resources `json:"observation"`
		} `json:"hosts"`
	}
	var ownDetails details
	var fleetDetails struct {
		Schema int    `json:"schema"`
		Kind   string `json:"kind"`
		Hosts  []struct {
			Slot        string   `json:"slot"`
			Observation *details `json:"observation"`
		} `json:"hosts"`
	}
	for _, file := range []struct {
		name string
		into any
		use  func() error
	}{
		{"current.json", &own, func() error { return all.addResources(own) }},
		{"extended-current.json", &ownDetails, func() error { return all.addDetails(ownDetails) }},
		{"fleet-current.json", &fleet, func() error {
			if fleet.Schema != 1 || fleet.Kind != "private-fleet-inventory" || len(fleet.Hosts) > maxHosts {
				return observation.ErrInvalid
			}
			for _, h := range fleet.Hosts {
				if !slot.MatchString(h.Slot) || (h.Observation != nil && h.Observation.Slot != h.Slot) {
					return observation.ErrInvalid
				}
				all.known[h.Slot] = true
				if h.Observation != nil {
					if err := all.addResources(*h.Observation); err != nil {
						return err
					}
				}
			}
			return nil
		}},
		{"extended-fleet-current.json", &fleetDetails, func() error {
			if fleetDetails.Schema != 1 || fleetDetails.Kind != "extended-fleet-preview" || len(fleetDetails.Hosts) > maxHosts {
				return observation.ErrInvalid
			}
			for _, h := range fleetDetails.Hosts {
				if !slot.MatchString(h.Slot) || (h.Observation != nil && h.Observation.Slot != h.Slot) {
					return observation.ErrInvalid
				}
				all.known[h.Slot] = true
				if h.Observation != nil {
					if err := all.addDetails(*h.Observation); err != nil {
						return err
					}
				}
			}
			return nil
		}},
	} {
		err := read(filepath.Join(dir, file.name), file.into)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err == nil {
			err = file.use()
		}
		if err != nil {
			return false, err
		}
		found = true
	}
	return found, nil
}

func (c *Connector) Collect(context.Context) (observation.Batch, error) {
	all := &reports{now: c.now().UTC(), known: map[string]bool{}, resources: map[string]resources{}, details: map[string]details{}}
	found, err := all.load(c.dir)
	if err != nil {
		return observation.Batch{}, err
	}
	if !found {
		return observation.Batch{}, observation.ErrUnavailable
	}
	names := make([]string, 0, len(all.known))
	for name := range all.known {
		names = append(names, name)
	}
	slices.Sort(names)
	var batch observation.Batch
	var missing []string
	for _, name := range names {
		batch.Entities = append(batch.Entities, all.server(name))
		if all.now.Sub(all.details[name].ObservedAt) > maxDetailAge {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		more := ""
		if len(missing) > 3 {
			more = fmt.Sprintf(" and %d more", len(missing)-3)
			missing = missing[:3]
		}
		batch.Partial = "No recent container and service numbers for " + strings.Join(missing, ", ") + more + "."
	}
	return batch, nil
}

func (all *reports) server(name string) observation.Entity {
	e := observation.Entity{ID: name, Kind: "server", Name: name, Values: map[string]observation.Value{}}
	r, reported := all.resources[name]
	if !reported {
		e.Status, e.Reason = observation.Unknown, "No usable report"
		return e
	}
	e.ObservedAt = r.ObservedAt.UTC()
	e.Values["last-report"] = observation.TimeOf(r.ObservedAt)
	if all.now.Sub(r.ObservedAt) > maxAge {
		// Old numbers would look like current ones, so only the time is shown.
		e.Status, e.Reason = observation.Unknown, "No report in the last 30 minutes"
		return e
	}
	memory := (*r.MemoryTotal - *r.MemoryAvailable) * 100 / *r.MemoryTotal
	e.Values["disk-used"] = observation.PercentOf(*r.DiskPercent)
	e.Values["memory-used"] = observation.PercentOf(memory)

	var problems, gaps []string
	if *r.DiskPercent >= diskWarning {
		problems = append(problems, "Disk is nearly full")
	}
	if memory > memoryWarning {
		problems = append(problems, "Memory is nearly full")
	}
	if r.Crosscheck != "matched" {
		gaps = append(gaps, "Disk and memory were not confirmed by a second tool")
	}
	if d := all.details[name]; all.now.Sub(d.ObservedAt) > maxDetailAge {
		gaps = append(gaps, "Container and service numbers are missing")
	} else {
		if failed := d.Sections.Services.Data.Failed; failed == nil {
			gaps = append(gaps, "Services were not checked")
		} else {
			e.Values["services-failed"] = observation.CountOf(*failed)
			if *failed > 0 {
				problems = append(problems, "A service has failed")
			}
		}
		switch docker := d.Sections.Docker; {
		case docker.Data.Runtime == "observed":
			count := func(states ...string) (n int64) {
				for _, s := range states {
					if v := docker.Data.Containers[s]; v != nil {
						n += *v
					}
				}
				return n
			}
			e.Values["containers-running"] = observation.CountOf(count("running"))
			e.Values["containers-stopped"] = observation.CountOf(count("created", "exited", "paused", "dead", "removing", "restarting"))
			if count("restarting", "dead") > 0 {
				problems = append(problems, "A container is restarting or dead")
			}
		case docker.State == "observed" && !docker.Data.Installed:
			// No Docker on this server, so there is nothing to count.
		case docker.State == "observed":
			problems = append(problems, "Docker is installed but not answering")
		default:
			gaps = append(gaps, "Containers were not checked")
		}
	}
	switch {
	case len(problems) > 0:
		e.Status, e.Reason = observation.Attention, strings.Join(problems, ". ")
	case len(gaps) > 0:
		// No known problem, but not enough was checked to call it healthy.
		e.Status, e.Reason = observation.Unknown, strings.Join(gaps, ". ")
	default:
		e.Status = observation.OK
	}
	return e
}

// read accepts only a private, regular file, as Server Tools writes it.
func read(path string, into any) error {
	private := func(info os.FileInfo) bool {
		return info.Mode().IsRegular() && info.Mode().Perm()&0o077 == 0 && info.Size() <= maxFile
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err != nil {
		return observation.ErrUnavailable
	}
	if !private(info) {
		return observation.ErrInvalid
	}
	f, err := os.Open(path)
	if err != nil {
		return observation.ErrUnavailable
	}
	defer f.Close()
	// Server Tools may have replaced the file since it was checked.
	if info, err = f.Stat(); err != nil || !private(info) {
		return observation.ErrInvalid
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return observation.ErrUnavailable
	}
	if len(raw) > maxFile || json.Unmarshal(raw, into) != nil {
		return observation.ErrInvalid
	}
	return nil
}
