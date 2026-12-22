package history

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/GoreeCloud/overview/internal/observation"
)

var start = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func about() observation.Descriptor {
	return observation.Descriptor{ID: "test", Name: "Test", Scope: "Test only.", Subject: "alice", LinkHost: "example.org",
		Kinds: []observation.Kind{{Name: "thing", Label: "Things", Metrics: []observation.Metric{
			{Name: "size", Label: "Size", Type: observation.Count}, {Name: "note", Label: "Note", Type: observation.Text},
			{Name: "seen", Label: "Seen", Type: observation.Time}, {Name: "on", Label: "On", Type: observation.Flag}, {Name: "load", Label: "Load", Type: observation.Percent, Volatile: true}}}},
		Every: time.Minute, StaleAfter: time.Hour, Timeout: time.Second}
}

func thing(id string, size int64) observation.Entity {
	return observation.Entity{ID: id, Kind: "thing", Name: "Thing " + id, Link: "https://example.org/" + id, ObservedAt: start,
		Values: map[string]observation.Value{"size": observation.CountOf(size), "note": observation.TextOf("fine <&>"),
			"seen": observation.TimeOf(start), "on": observation.FlagOf(true), "load": observation.PercentOf(size % 100)}}
}

func batch(e ...observation.Entity) observation.Batch { return observation.Batch{Entities: e} }

func summary(changes []Change) string {
	var out []string
	for _, c := range changes {
		line := fmt.Sprint(c.ID, " ", c.What)
		if c.Metric != "" {
			b, _ := json.Marshal(c.Before)
			a, _ := json.Marshal(c.After)
			line += fmt.Sprintf(" %s %s>%s", c.Metric, b, a)
		}
		out = append(out, line)
	}
	return strings.Join(out, "; ")
}

func TestNextFindsChanges(t *testing.T) {
	r := Record{}.Next(about(), batch(thing("a", 1), thing("b", 1), thing("c", 1)), start)
	if len(r.Changes) != 0 {
		t.Fatal("the first read was reported as changes:", summary(r.Changes))
	}
	later := thing("b", 2)
	later.Name, later.Status, later.Reason = "Renamed", observation.Attention, "Look"
	later.ObservedAt = start.Add(time.Hour) // Reading again is not a change.
	delete(later.Values, "note")
	same := thing("a", 1)
	same.ObservedAt = start.Add(time.Hour)
	next := r.Next(about(), batch(same, later, thing("d", 1)), start.Add(time.Hour))
	want := `b changed name "Thing b">"Renamed"; b changed status "Not assessed">"Needs attention"; b changed note "fine <&>">null; b changed size 1>2; d added; c removed`
	got := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&").Replace(summary(next.Changes))
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if len(r.Changes) != 0 || len(r.Batch.Entities) != 3 {
		t.Fatal("the earlier record was altered")
	}
	last := next.Next(about(), batch(same, later), start.Add(2*time.Hour))
	if !strings.HasPrefix(summary(last.Changes), "d removed; b changed name") {
		t.Fatal("changes are not newest first:", summary(last.Changes))
	}
}

func TestIncompleteReadIsNotARemoval(t *testing.T) {
	r := Record{}.Next(about(), batch(thing("a", 1), thing("b", 1)), start)
	partial := batch(thing("a", 1))
	partial.Partial = "One page missing."
	r = r.Next(about(), partial, start.Add(time.Hour))
	r = r.Next(about(), partial, start.Add(2*time.Hour))
	if len(r.Changes) != 0 || len(r.Batch.Entities) != 1 || len(r.Unseen) != 1 {
		t.Fatal(summary(r.Changes), len(r.Batch.Entities), len(r.Unseen))
	}
	if back := r.Next(about(), batch(thing("a", 1), thing("b", 5)), start.Add(3*time.Hour)); summary(back.Changes) != "b changed size 1>5" || len(back.Unseen) != 0 {
		t.Fatal(summary(back.Changes))
	}
	if gone := r.Next(about(), batch(thing("a", 1)), start.Add(3*time.Hour)); summary(gone.Changes) != "b removed" {
		t.Fatal(summary(gone.Changes))
	}
}

func TestRetention(t *testing.T) {
	r := Record{}.Next(about(), batch(thing("a", 0)), start)
	r = r.Next(about(), batch(thing("a", 1)), start)
	r = r.Next(about(), batch(thing("a", 2)), start.Add(MaxAge))
	if len(r.Changes) != 2 {
		t.Fatal("a change was removed too early")
	}
	r = r.Next(about(), batch(thing("a", 3)), start.Add(MaxAge+time.Second))
	if summary(r.Changes) != "a changed size 2>3; a changed size 1>2" {
		t.Fatal(summary(r.Changes))
	}
	for i := int64(0); i < MaxChanges+10; i++ {
		r = r.Next(about(), batch(thing("a", 100+i)), start.Add(MaxAge+time.Hour))
	}
	if len(r.Changes) != MaxChanges || summary(r.Changes[:1]) != fmt.Sprintf("a changed size %d>%d", 100+MaxChanges+8, 100+MaxChanges+9) {
		t.Fatal(len(r.Changes), summary(r.Changes[:1]))
	}
}

func open(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func sample() Record {
	r := Record{}.Next(about(), batch(thing("a", 1), thing("b", 1), thing("c", 1)), start)
	never := observation.Entity{ID: "n", Kind: "thing", Name: "Never", Status: observation.Unknown, Reason: "Never seen"}
	b := batch(thing("a", 2), thing("b", 1), never)
	b.Partial = "One page missing."
	return r.Next(about(), b, start.Add(time.Hour))
}

func same(t *testing.T, got, want Record) {
	t.Helper()
	show := func(r Record) string {
		b, err := json.Marshal([]any{r.At, r.Batch, r.Unseen, r.Changes})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if show(got) != show(want) {
		t.Fatalf("got  %s\nwant %s", show(got), show(want))
	}
}

func TestSaveRestoreElsewhereAndErase(t *testing.T) {
	now := start.Add(2 * time.Hour)
	dir := filepath.Join(t.TempDir(), "data")
	s := open(t, dir)
	if r, err := s.Load(about(), now); err != nil || !r.At.IsZero() {
		t.Fatal("a new folder is not empty", err)
	}
	if err := s.Save(about(), sample()); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(s.path(about()))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal(info.Mode(), err)
	}
	// Restore a copy in another place, as from a backup.
	raw, _ := os.ReadFile(s.path(about()))
	restored := open(t, filepath.Join(t.TempDir(), "restored"))
	if err := os.WriteFile(restored.path(about()), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := restored.Load(about(), now)
	if err != nil {
		t.Fatal(err)
	}
	same(t, r, sample())
	// Loaded values must compare equal, or every restart would invent changes.
	if again := r.Next(about(), batch(thing("a", 2), thing("b", 1), thing("c", 1), r.Batch.Entities[2]), now); len(again.Changes) != len(r.Changes) {
		t.Fatal("a restart invented changes:", summary(again.Changes))
	}
	if err := s.Erase(about()); err != nil {
		t.Fatal(err)
	}
	if err := s.Erase(about()); err != nil {
		t.Fatal("erasing twice failed", err)
	}
	left, _ := os.ReadDir(dir)
	if len(left) != 1 || left[0].Name() != "lock" {
		t.Fatal("something was left behind", left)
	}
}

func TestUnusableFilesAreRefusedAndKept(t *testing.T) {
	now := start.Add(2 * time.Hour)
	s := open(t, filepath.Join(t.TempDir(), "data"))
	if err := s.Save(about(), sample()); err != nil {
		t.Fatal(err)
	}
	path := s.path(about())
	good, _ := os.ReadFile(path)
	check := func(name string, raw []byte, d observation.Descriptor, at time.Time, want string) {
		t.Helper()
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := s.Load(d, at)
		after, _ := os.ReadFile(path)
		if err == nil || !strings.Contains(err.Error(), want) || !slices.Equal(after, raw) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for i := 0; i < len(good); i += 7 {
		flipped := slices.Clone(good)
		flipped[i] ^= 1
		if err := os.WriteFile(path, flipped, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Load(about(), now); err == nil {
			t.Fatalf("damage at byte %d was not noticed", i)
		}
	}
	check("cut short", good[:len(good)/2], about(), now, "damaged")
	check("empty", nil, about(), now, "damaged")
	check("newer version", []byte(strings.Replace(string(good), `"schema":1`, `"schema":2`, 1)), about(), now, "different version")
	other := about()
	other.Subject = "bob"
	check("another account", good, other, now, `belongs to "alice", not "bob"`)
	check("clock set back", good, about(), start.Add(-24*time.Hour), "clock")
}

func TestLoadedDataIsCheckedAgain(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "data"))
	strict := about()
	strict.LinkHost = "" // Links that were once accepted no longer are.
	complete := Record{}.Next(about(), batch(thing("a", 1)), start)
	hidden := complete
	hidden.Batch, hidden.Unseen = batch(), complete.Batch.Entities
	for name, r := range map[string]Record{"shown": complete, "unseen": hidden} {
		if err := s.Save(about(), r); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Load(about(), start); err != nil {
			t.Fatal(name, err)
		}
		if _, err := s.Load(strict, start); err == nil {
			t.Error(name, "items were not checked")
		}
	}
}

func TestUndeclaredDataIsDroppedOnLoad(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "data"))
	r := Record{}.Next(about(), batch(thing("a", 1)), start)
	changed := thing("a", 2)
	changed.Values["note"] = observation.TextOf("private")
	r = r.Next(about(), batch(changed), start)
	if err := s.Save(about(), r); err != nil {
		t.Fatal(err)
	}
	less := about()
	less.Kinds[0].Metrics = less.Kinds[0].Metrics[:1]
	got, err := s.Load(less, start)
	if err != nil || len(got.Batch.Entities[0].Values) != 1 || summary(got.Changes) != "a changed size 1>2" {
		t.Fatal(err, got)
	}
	less.Kinds[0].Name = "other"
	if got, err = s.Load(less, start); err != nil || len(got.Batch.Entities) != 0 || len(got.Changes) != 0 {
		t.Fatal(err, got)
	}
}

func TestFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s := open(t, dir)
	if _, err := Open(dir); err == nil || !strings.Contains(err.Error(), "already using") {
		t.Fatal("two programs shared one folder:", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".new-1"), []byte("unfinished"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.Close()
	open(t, dir)
	if _, err := os.Stat(filepath.Join(dir, ".new-1")); !os.IsNotExist(err) {
		t.Fatal("an unfinished file was kept")
	}
	shared := t.TempDir()
	if err := os.Chmod(shared, 0o750); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{shared, file, filepath.Join(shared, "missing", "deeper")} {
		if _, err := Open(bad); err == nil {
			t.Error(bad, "was accepted")
		}
	}
}

func TestFailedSaveKeepsTheEarlierFile(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "data"))
	if err := s.Save(about(), sample()); err != nil {
		t.Fatal(err)
	}
	// A folder in the way makes the final step fail.
	d := about()
	d.ID = "blocked"
	if err := os.MkdirAll(filepath.Join(s.path(d), "inside"), 0o700); err != nil {
		t.Fatal(err)
	}
	if s.Save(d, sample()) == nil {
		t.Fatal("the failure was not reported")
	}
	if left, _ := filepath.Glob(filepath.Join(s.dir, ".new-*")); len(left) != 0 {
		t.Fatal("an unfinished file was left behind")
	}
	r, err := s.Load(about(), start.Add(2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	same(t, r, sample())
}
