package assurance

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

const now = "2026-01-03T00:00:00Z"

func pin(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func row(id, stage, ts string) string {
	return fmt.Sprintf(`{"capability":%q,"reported_stage":%q,"observed_at":%q,"evidence_sha256":%q}`, id, stage, ts, strings.Repeat("a", 64))
}
func envelope(rows ...string) string {
	return `{"schema":1,"observations":[` + strings.Join(rows, ",") + `]}`
}
func TestStates(t *testing.T) {
	raw := envelope(row("build-concordance", "merged-source", "2026-01-02T00:00:00Z"), row("trust-continuity", "blocked", "2026-01-01T23:59:59Z"))
	r, e := Project([]byte(raw), pin(raw), now)
	if e != nil || len(r.Indicators) != 7 || !r.InputDigestMatched {
		t.Fatal("projection refused", e)
	}
	if r.SourceAuthenticated || r.ClockAuthenticated || r.EvidenceVerified || r.ProductionAuthorized {
		t.Fatal("overstated assurance")
	}
	if r.Indicators[0].State != "missing" || r.Indicators[2].State != "stale" || r.Indicators[2].ReportedStage != "blocked" || r.Indicators[6].State != "within-window" {
		t.Fatal(r)
	}
}
func TestRefusals(t *testing.T) {
	good := row("build-concordance", "merged-source", now)
	for _, raw := range []string{
		envelope(good, good), envelope(row("private-record", "merged-source", now)),
		envelope(row("build-concordance", "production-ready", now)),
		envelope(row("build-concordance", "merged-source", "2026-01-03T00:00:01Z")),
		envelope(row("build-concordance", "merged-source", "2026-01-03T00:00:00+00:00")),
		envelope(strings.Replace(good, `"capability":`, `"Capability":`, 1)),
		envelope(strings.Replace(good, `"capability":`, `"capability":"trust-continuity","capability":`, 1)),
		envelope(strings.TrimSuffix(good, "}") + `,"secret":"never return"}`),
		envelope(strings.Replace(good, `"merged-source"`, "null", 1)),
		`{"schema":1,"schema":1,"observations":[]}`,
		`{"schema":true,"observations":[]}`,
		`{"schema":1,"observations":null}`,
		envelope(good) + " {}",
		envelope(good) + strings.Repeat(" ", MaxInput),
		envelope(good) + string([]byte{0xff}),
	} {
		if _, e := Project([]byte(raw), pin(raw), now); e == nil {
			t.Fatal("accepted invalid input")
		}
	}
	raw := envelope(good)
	if _, e := Project([]byte(raw), strings.Repeat("0", 64), now); e == nil {
		t.Fatal("accepted wrong pin")
	}
	if _, e := Project([]byte(raw), pin(raw), "bad"); e == nil {
		t.Fatal("accepted bad clock")
	}
}
func TestEmpty(t *testing.T) {
	raw := envelope()
	r, e := Project([]byte(raw), pin(raw), now)
	if e != nil {
		t.Fatal(e)
	}
	for _, i := range r.Indicators {
		if i.State != "missing" || i.ReportedStage != "" || i.EvidenceSHA256 != "" {
			t.Fatal(i)
		}
	}
}
