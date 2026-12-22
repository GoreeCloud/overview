// Package assurancefile shows a reviewed Assurance Lens file in the dashboard.
// It reuses the Lens checks, including the separately kept SHA-256.
package assurancefile

import (
	"context"
	"io"
	"os"
	"time"

	"github.com/GoreeCloud/overview/internal/assurance"
	"github.com/GoreeCloud/overview/internal/observation"
)

type Connector struct {
	path, pin string
	now       func() time.Time
}

func New(path, pin string) *Connector { return &Connector{path: path, pin: pin, now: time.Now} }

func (c *Connector) Describe() observation.Descriptor {
	return observation.Descriptor{
		ID: "assurance", Name: "Assurance Lens",
		Scope: "One reviewed file on this computer. Its stages are reported by the reviewer, not verified here.",
		Kinds: []observation.Kind{{Name: "capability", Label: "Capabilities", Metrics: []observation.Metric{
			{Name: "owner", Label: "Owner", Type: observation.Text},
			{Name: "stage", Label: "Reported stage", Type: observation.Text},
		}}},
		Every: time.Minute, StaleAfter: 5 * time.Minute, Timeout: 5 * time.Second,
	}
}

var names = map[string]string{
	"continuity-witness": "Continuity Witness", "recovery-passport": "Recovery Passport",
	"trust-continuity": "Trust Continuity", "privacy-decision-receipt": "Privacy Decision Receipt",
	"family-continuity": "Family Continuity", "offline-assurance": "Offline Assurance",
	"build-concordance": "Build Concordance",
}

var stages = map[string]string{
	"proposed": "Proposed", "local-tested": "Tested locally", "hosted-tested-draft": "Draft, tested in CI",
	"merged-source": "Merged", "blocked": "Blocked",
}

func (c *Connector) Collect(context.Context) (observation.Batch, error) {
	info, err := os.Stat(c.path)
	if err != nil {
		return observation.Batch{}, observation.ErrUnavailable
	}
	if !info.Mode().IsRegular() {
		return observation.Batch{}, observation.ErrInvalid
	}
	f, err := os.Open(c.path)
	if err != nil {
		return observation.Batch{}, observation.ErrUnavailable
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, assurance.MaxInput+1))
	if err != nil {
		return observation.Batch{}, observation.ErrUnavailable
	}
	report, err := assurance.Project(raw, c.pin, c.now().UTC().Format(time.RFC3339))
	if err != nil {
		return observation.Batch{}, observation.ErrInvalid
	}
	var batch observation.Batch
	for _, i := range report.Indicators {
		e := observation.Entity{
			ID: i.Capability, Kind: "capability", Name: names[i.Capability],
			Values: map[string]observation.Value{"owner": observation.TextOf(i.Owner)},
		}
		if i.State == "missing" {
			e.Status, e.Reason = observation.Unknown, "Not in the reviewed file"
			batch.Entities = append(batch.Entities, e)
			continue
		}
		e.ObservedAt, err = time.Parse(time.RFC3339, i.ObservedAt)
		if err != nil {
			return observation.Batch{}, observation.ErrInvalid
		}
		e.Values["stage"] = observation.TextOf(stages[i.ReportedStage])
		switch {
		case i.ReportedStage == "blocked":
			e.Status, e.Reason = observation.Attention, "Reported as blocked"
		case i.State == "stale":
			e.Status, e.Reason = observation.Attention, "Last reviewed more than 24 hours ago"
		}
		batch.Entities = append(batch.Entities, e)
	}
	return batch, nil
}
