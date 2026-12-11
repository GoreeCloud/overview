package assurance

import (
	"strings"
	"testing"
)

func TestBriefPreservesConcurrentReasonsAndRedacts(t *testing.T) {
	a := envelope(row("trust-continuity", "merged-source", now), row("build-concordance", "local-tested", now))
	b := envelope(strings.Replace(row("trust-continuity", "blocked", now), strings.Repeat("a", 64), strings.Repeat("b", 64), 1))
	text, e := Brief([]byte(pair(a, b)), pin(a), pin(b), now, "2026-01-04T00:00:01Z")
	if e != nil {
		t.Fatal(e)
	}
	for _, x := range []string{"7 of 7", "current observation stale; reported stage blocked; same-time conflict; reported stage changed; evidence reference changed", "observation-missing", "Production authorization: not granted", "History authentication: not established", "not an operational readiness report", "Prior nominated review clock: " + now, "Mandatory platform integrations: required, not qualified"} {
		if !strings.Contains(text, x) {
			t.Fatal("missing expected report field", x)
		}
	}
	for _, c := range catalog {
		if strings.Count(text, "### "+c.ID+" — "+c.Owner+"\n") != 1 {
			t.Fatal("catalog omission or duplication")
		}
	}
	for _, x := range []string{pin(a), pin(b), strings.Repeat("a", 64), strings.Repeat("b", 64)} {
		if strings.Contains(text, x) {
			t.Fatal("digest leaked")
		}
	}
	repeat, e := Brief([]byte(pair(a, b)), pin(a), pin(b), now, "2026-01-04T00:00:01Z")
	if e != nil || repeat != text {
		t.Fatal("non-deterministic output")
	}
}
func TestBriefDoesNotDeclareClearance(t *testing.T) {
	rows := []string{}
	for _, c := range catalog {
		rows = append(rows, row(c.ID, "merged-source", now))
	}
	a := envelope(rows...)
	text, e := Brief([]byte(pair(a, a)), pin(a), pin(a), now, later)
	if e != nil || !strings.Contains(text, "0 of 7") || !strings.Contains(text, "Independent qualification is still required") || !strings.Contains(text, "Production authorization: not granted") {
		t.Fatal("overstated clearance", e)
	}
}
func TestBriefRejectsUnvalidatedInputs(t *testing.T) {
	a := envelope()
	for _, raw := range []string{pair(a, a) + "{}", pair(a, strings.Replace(a, "observations", "Observations", 1)), pair(a, "null")} {
		if text, e := Brief([]byte(raw), pin(a), pin(a), now, later); e == nil || text != "" {
			t.Fatal("invalid input rendered")
		}
	}
	if text, e := Brief([]byte(pair(a, a)), pin(a), strings.Repeat("0", 64), now, later); e == nil || text != "" {
		t.Fatal("bad pin rendered")
	}
}
