package assurancefile

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GoreeCloud/overview/internal/observation"
)

var now = time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)

func write(t *testing.T, body string) *Connector {
	t.Helper()
	path := filepath.Join(t.TempDir(), "reviewed.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	c := New(path, fmt.Sprintf("%x", sha256.Sum256([]byte(body))))
	c.now = func() time.Time { return now }
	return c
}

func row(id, stage, at string) string {
	return fmt.Sprintf(`{"capability":%q,"reported_stage":%q,"observed_at":%q,"evidence_sha256":%q}`, id, stage, at, strings.Repeat("a", 64))
}

func TestCollect(t *testing.T) {
	c := write(t, `{"schema":1,"observations":[`+strings.Join([]string{
		row("continuity-witness", "merged-source", "2026-01-02T12:00:00Z"),
		row("recovery-passport", "blocked", "2026-01-02T12:00:00Z"),
		row("trust-continuity", "proposed", "2026-01-01T12:00:00Z"),
	}, ",")+`]}`)
	if err := c.Describe().Validate(); err != nil {
		t.Fatal(err)
	}
	b, err := c.Collect(context.Background())
	if err != nil || len(b.Entities) != 7 {
		t.Fatal(err, len(b.Entities))
	}
	if err := c.Describe().Check(b, now); err != nil {
		t.Fatal(err)
	}
	// A merged stage is a report, not a health result, so it stays unassessed.
	want := []observation.Status{observation.NotAssessed, observation.Attention, observation.Attention,
		observation.Unknown, observation.Unknown, observation.Unknown, observation.Unknown}
	for i, e := range b.Entities {
		if e.Status != want[i] || e.Name == "" {
			t.Errorf("%s: %q, want %q", e.ID, e.Status, want[i])
		}
	}
}

func TestRefuses(t *testing.T) {
	c := write(t, `{"schema":1,"observations":[]}`)
	if err := os.WriteFile(c.path, []byte(`{"schema":1,"observations":[ ]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Collect(context.Background()); !errors.Is(err, observation.ErrInvalid) {
		t.Error("a changed file was accepted:", err)
	}
	c.path = t.TempDir()
	if _, err := c.Collect(context.Background()); !errors.Is(err, observation.ErrInvalid) {
		t.Error("a folder was accepted:", err)
	}
	c.path = filepath.Join(c.path, "missing")
	if _, err := c.Collect(context.Background()); !errors.Is(err, observation.ErrUnavailable) {
		t.Error("a missing file was accepted:", err)
	}
}
