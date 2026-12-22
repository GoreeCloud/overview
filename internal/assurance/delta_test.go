package assurance

import (
	"strings"
	"testing"
)

const later = "2026-01-04T00:00:00Z"

func pair(a, b string) string { return `{"prior":` + a + `,"current":` + b + `}` }
func TestDeltaTransitions(t *testing.T) {
	a := envelope(row("continuity-witness", "merged-source", now), row("recovery-passport", "local-tested", now), row("trust-continuity", "local-tested", now), row("privacy-decision-receipt", "local-tested", now), row("family-continuity", "local-tested", now))
	b := envelope(row("continuity-witness", "merged-source", "2026-01-02T23:59:59Z"), row("trust-continuity", "merged-source", now), row("privacy-decision-receipt", "hosted-tested-draft", later), row("family-continuity", "local-tested", later), row("offline-assurance", "blocked", later))
	d, e := ComparePair([]byte(pair(a, b)), pin(a), pin(b), now, later)
	if e != nil || !d.BothInputDigestsMatched || len(d.Changes) != 7 {
		t.Fatal(e)
	}
	want := []string{"timestamp-regressed", "observation-missing", "same-time-conflict", "reported-change", "observation-refreshed", "observation-appeared", "still-missing"}
	for i, c := range d.Changes {
		if c.Transition != want[i] {
			t.Fatal(i, c)
		}
	}
	if !d.Changes[0].ReviewRequired || !d.Changes[1].ReviewRequired || !d.Changes[2].ReviewRequired || d.Changes[4].ReviewRequired || d.ReviewRequiredCount != 6 {
		t.Fatal(d)
	}
	if d.SourceAuthenticated || d.ClockAuthenticated || d.HistoryAuthenticated || d.EvidenceVerified || d.ProductionAuthorized {
		t.Fatal("overstated evidence")
	}
}
func TestDeltaAgingAndDigestChange(t *testing.T) {
	a := envelope(row("build-concordance", "merged-source", now))
	d, e := ComparePair([]byte(pair(a, a)), pin(a), pin(a), now, "2026-01-04T00:00:01Z")
	if e != nil || d.Changes[6].Transition != "unchanged" || d.Changes[6].AfterState != "stale" || !d.Changes[6].ReviewRequired {
		t.Fatal(d, e)
	}
	b := strings.Replace(a, strings.Repeat("a", 64), strings.Repeat("b", 64), 1)
	d, e = ComparePair([]byte(pair(a, b)), pin(a), pin(b), now, later)
	if e != nil || d.Changes[6].Transition != "same-time-conflict" || !d.Changes[6].EvidenceReferenceChanged {
		t.Fatal(d, e)
	}
}
func TestDeltaRefuses(t *testing.T) {
	a := envelope()
	b := envelope(row("trust-continuity", "local-tested", later))
	for _, r := range []string{pair(a, b) + `{}`, `{"prior":` + a + `,"prior":` + a + `,"current":` + b + `}`, `{"prior":null,"current":` + b + `}`, pair(a, b) + strings.Repeat(" ", MaxPairInput), pair(a, b) + string([]byte{255})} {
		if _, e := ComparePair([]byte(r), pin(a), pin(b), now, later); e == nil {
			t.Fatal("invalid pair admitted")
		}
	}
	for _, tc := range []struct{ ap, bp, ac, bc string }{
		{pin(a), pin(b), later, now}, {pin(a), pin(b), now, now}, {pin(b), pin(b), now, later}, {pin(a), pin(a), now, later}, {pin(a), pin(b), now, "bad"},
	} {
		if _, e := ComparePair([]byte(pair(a, b)), tc.ap, tc.bp, tc.ac, tc.bc); e == nil {
			t.Fatal("invalid pins or clocks admitted")
		}
	}
}
