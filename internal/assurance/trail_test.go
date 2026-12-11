package assurance

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func checkpoint(raw, clock string) string {
	return fmt.Sprintf(`{"as_of":%q,"input_sha256":%q,"input":%s}`, clock, pin(raw), raw)
}
func bundle(points ...string) string {
	return `{"schema":1,"checkpoints":[` + strings.Join(points, ",") + `]}`
}
func TestTrailRetainsIntermediateConditions(t *testing.T) {
	start := "2026-01-03T00:00:00Z"
	a := envelope(row("trust-continuity", "merged-source", start))
	old := envelope(row("trust-continuity", "merged-source", "2026-01-02T23:59:59Z"))
	conflicting := envelope(strings.Replace(row("trust-continuity", "blocked", start), strings.Repeat("a", 64), strings.Repeat("b", 64), 1))
	raw := bundle(checkpoint(a, start), checkpoint(envelope(), "2026-01-03T01:00:00Z"), checkpoint(old, "2026-01-03T02:00:00Z"), checkpoint(conflicting, "2026-01-03T03:00:00Z"), checkpoint(a, "2026-01-03T04:00:00Z"))
	r, e := Trail([]byte(raw), pin(raw))
	if e != nil || r.CheckpointCount != 5 || len(r.Capabilities) != 7 || !r.TrailDigestMatched || !r.AllNestedDigestsMatched {
		t.Fatal(e, r)
	}
	c := r.Capabilities[2]
	if c.Points[1].State != "missing" || !c.Points[2].ReappearedAfterGap || !c.Points[2].HistoricalTimestampRegression || !c.Points[3].HistoricalSameTimeConflict || !c.Points[4].HistoricalSameTimeConflict || !c.ReviewHistoryObserved || c.ReviewCheckpoints != 4 {
		t.Fatal(c)
	}
	d, e := ComparePair([]byte(pair(a, a)), pin(a), pin(a), start, "2026-01-03T04:00:00Z")
	if e != nil || d.Changes[2].ReviewRequired {
		t.Fatal("endpoint comparison should not see intermediate events", e, d)
	}
	if r.SourceAuthenticated || r.ClockAuthenticated || r.HistoryAuthenticated || r.HistoryCompletenessVerified || r.EvidenceVerified || r.ProductionAuthorized {
		t.Fatal("overstated assurance")
	}
	b, _ := json.Marshal(r)
	for _, x := range []string{pin(raw), pin(a), strings.Repeat("a", 64), strings.Repeat("b", 64)} {
		if strings.Contains(string(b), x) {
			t.Fatal("raw digest leaked")
		}
	}
}
func TestTrailMaximumAndNoReview(t *testing.T) {
	rows := []string{}
	for _, c := range catalog {
		rows = append(rows, row(c.ID, "merged-source", now))
	}
	a := envelope(rows...)
	points := []string{}
	for i := 0; i < MaxCheckpoints; i++ {
		points = append(points, checkpoint(a, fmt.Sprintf("2026-01-03T%02d:00:00Z", i)))
	}
	raw := bundle(points...)
	r, e := Trail([]byte(raw), pin(raw))
	if e != nil || r.CheckpointCount != MaxCheckpoints || r.CapabilitiesWithReviewHistory != 0 || r.ProductionAuthorized {
		t.Fatal(r, e)
	}
	tooMany := bundle(append(points, checkpoint(a, "2026-01-03T08:00:00Z"))...)
	if _, e := Trail([]byte(tooMany), pin(tooMany)); e == nil {
		t.Fatal("nine otherwise valid checkpoints admitted")
	}
}
func TestTrailRefuses(t *testing.T) {
	a := envelope()
	p := checkpoint(a, now)
	q := checkpoint(a, later)
	good := bundle(p, q)
	for _, raw := range []string{
		bundle(), bundle(p), bundle(q, p), bundle(p, p),
		bundle(p, strings.Replace(q, pin(a), strings.Repeat("0", 64), 1)),
		bundle(p, strings.Replace(q, `"input":`, `"Input":`, 1)),
		bundle(p, strings.Replace(q, `"as_of":`, `"as_of":"bad","as_of":`, 1)),
		bundle(p, strings.Replace(q, `"input":`+a, `"input":null`, 1)),
		bundle(p, checkpoint(envelope(row("trust-continuity", "local-tested", "2026-01-05T00:00:00Z")), later)),
		bundle(strings.Repeat(p+",", MaxCheckpoints) + q),
		good + "{}", good + strings.Repeat(" ", MaxTrailInput), good + string([]byte{255}),
	} {
		if _, e := Trail([]byte(raw), pin(raw)); e == nil {
			t.Fatal("invalid trail admitted")
		}
	}
	if _, e := Trail([]byte(good), strings.Repeat("0", 64)); e == nil {
		t.Fatal("wrong retained digest admitted")
	}
}
