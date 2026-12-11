package assurance

import (
	"fmt"
	"strings"
)

// Brief renders only a freshly validated comparison, never an externally
// supplied Delta claiming that verification or authorization succeeded.
func Brief(raw []byte, priorPin, currentPin, priorClock, currentClock string) (string, error) {
	d, e := ComparePair(raw, priorPin, currentPin, priorClock, currentClock)
	if e != nil {
		return "", e
	}
	var b strings.Builder
	fmt.Fprintln(&b, "# GoreeCloud Assurance Brief")
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "Private development evidence review — not an operational readiness report.")
	fmt.Fprintln(&b)
	fmt.Fprintf(&b, "Prior nominated review clock: %s\n\nCurrent nominated review clock: %s\n\n", d.PriorAsOf, d.CurrentAsOf)
	fmt.Fprintf(&b, "Both retained input digests matched. %d of %d capabilities have explicit comparison review conditions.\n\n", d.ReviewRequiredCount, len(d.Changes))
	fmt.Fprintln(&b, "## Review conditions")
	fmt.Fprintln(&b)
	if d.ReviewRequiredCount == 0 {
		fmt.Fprintln(&b, "No explicit comparison review conditions. Independent qualification is still required.")
	}
	for _, c := range d.Changes {
		if c.ReviewRequired {
			fmt.Fprintf(&b, "- %s (%s): %s.\n", c.Capability, c.Owner, explain(c))
		}
	}
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "## Complete comparison")
	fmt.Fprintln(&b)
	for _, c := range d.Changes {
		before, after := c.BeforeStage, c.AfterStage
		if before == "" {
			before = "not reported"
		}
		if after == "" {
			after = "not reported"
		}
		fmt.Fprintf(&b, "### %s — %s\n\n", c.Capability, c.Owner)
		fmt.Fprintf(&b, "- Prior: %s; reported stage: %s.\n- Current: %s; reported stage: %s.\n- Transition: %s.\n- Review: %s.\n\n", c.BeforeState, before, c.AfterState, after, c.Transition, explain(c))
	}
	fmt.Fprintln(&b, "## Assurance limitations")
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "- Source authentication: not established.")
	fmt.Fprintln(&b, "- Clock authentication: not established.")
	fmt.Fprintln(&b, "- Underlying evidence verification: not established.")
	fmt.Fprintln(&b, "- History authentication: not established.")
	fmt.Fprintln(&b, "- Production authorization: not granted.")
	fmt.Fprintln(&b, "- Mandatory platform integrations: required, not qualified by this report.")
	fmt.Fprintln(&b, "- No maturity ranking or operational readiness score is inferred.")
	fmt.Fprintln(&b, "- Evidence references and input digests are intentionally omitted; retain the original pinned inputs privately.")
	return b.String(), nil
}

// Multiple independent reasons are preserved even if one transition has
// precedence. Only fixed strings and schema-validated catalog values enter
// the report. No arbitrary free-text notes or raw evidence references.
func explain(c Change) string {
	reasons := []string{}
	switch c.AfterState {
	case "missing":
		reasons = append(reasons, "current observation missing")
	case "stale":
		reasons = append(reasons, "current observation stale")
	}
	if c.AfterStage == "blocked" {
		reasons = append(reasons, "reported stage blocked")
	}
	switch c.Transition {
	case "timestamp-regressed":
		reasons = append(reasons, "timestamp regression")
	case "same-time-conflict":
		reasons = append(reasons, "same-time conflict")
	case "observation-appeared":
		reasons = append(reasons, "new observation")
	}
	if c.StageChanged {
		reasons = append(reasons, "reported stage changed")
	}
	if c.EvidenceReferenceChanged {
		reasons = append(reasons, "evidence reference changed")
	}
	if len(reasons) == 0 {
		return "no explicit comparison review condition; not independently qualified"
	}
	return strings.Join(reasons, "; ")
}
