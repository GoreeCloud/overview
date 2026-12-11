package assurance

import (
	"unicode/utf8"
)

const MaxPairInput = 2*MaxInput + 256

type Change struct {
	Capability               string `json:"capability"`
	Owner                    string `json:"owner"`
	BeforeState              string `json:"before_state"`
	AfterState               string `json:"after_state"`
	BeforeStage              string `json:"before_stage,omitempty"`
	AfterStage               string `json:"after_stage,omitempty"`
	Transition               string `json:"transition"`
	StageChanged             bool   `json:"stage_changed"`
	EvidenceReferenceChanged bool   `json:"evidence_reference_changed"`
	ReviewRequired           bool   `json:"review_required"`
}

type Delta struct {
	Schema                  int      `json:"schema"`
	Kind                    string   `json:"kind"`
	PriorAsOf               string   `json:"prior_as_of"`
	CurrentAsOf             string   `json:"current_as_of"`
	Changes                 []Change `json:"changes"`
	ReviewRequiredCount     int      `json:"review_required_count"`
	BothInputDigestsMatched bool     `json:"both_input_digests_matched"`
	SourceAuthenticated     bool     `json:"source_authenticated"`
	ClockAuthenticated      bool     `json:"clock_authenticated"`
	EvidenceVerified        bool     `json:"evidence_verified"`
	HistoryAuthenticated    bool     `json:"history_authenticated"`
	ProductionAuthorized    bool     `json:"production_authorized"`
}

// ComparePair checks each exact nested object against its independently
// retained pin. It compares reported observations, not source history.
func ComparePair(raw []byte, priorPin, currentPin, priorClock, currentClock string) (Delta, error) {
	if len(raw) == 0 || len(raw) > MaxPairInput || !utf8.Valid(raw) {
		return Delta{}, refused
	}
	priorTime, e := instant(priorClock)
	if e != nil {
		return Delta{}, refused
	}
	currentTime, e := instant(currentClock)
	if e != nil || !currentTime.After(priorTime) {
		return Delta{}, refused
	}
	pair, e := object(raw, "prior", "current")
	if e != nil {
		return Delta{}, refused
	}
	prior, e := Project(pair["prior"], priorPin, priorClock)
	if e != nil {
		return Delta{}, refused
	}
	current, e := Project(pair["current"], currentPin, currentClock)
	if e != nil {
		return Delta{}, refused
	}
	return compareReports(prior, current), nil
}

// Only callers with freshly validated, fixed-catalog reports may use this.
func compareReports(prior, current Report) Delta {
	d := Delta{Schema: 1, Kind: "goreecloud-assurance-delta", PriorAsOf: prior.AsOf, CurrentAsOf: current.AsOf, BothInputDigestsMatched: true}
	for i, a := range prior.Indicators {
		b := current.Indicators[i]
		c := Change{Capability: a.Capability, Owner: a.Owner, BeforeState: a.State, AfterState: b.State, BeforeStage: a.ReportedStage, AfterStage: b.ReportedStage}
		switch {
		case a.State == "missing" && b.State == "missing":
			c.Transition = "still-missing"
		case b.State == "missing":
			c.Transition = "observation-missing"
		case a.State == "missing":
			c.Transition = "observation-appeared"
		default:
			c.StageChanged = a.ReportedStage != b.ReportedStage
			c.EvidenceReferenceChanged = a.EvidenceSHA256 != b.EvidenceSHA256
			switch {
			case b.ObservedAt < a.ObservedAt:
				c.Transition = "timestamp-regressed"
			case b.ObservedAt == a.ObservedAt && (c.StageChanged || c.EvidenceReferenceChanged):
				c.Transition = "same-time-conflict"
			case c.StageChanged || c.EvidenceReferenceChanged:
				c.Transition = "reported-change"
			case b.ObservedAt > a.ObservedAt:
				c.Transition = "observation-refreshed"
			default:
				c.Transition = "unchanged"
			}
		}
		// Report uncertainty independently of the transition; never promote a
		// reported stage or interpret disappearance as an improvement.
		c.ReviewRequired = b.State != "within-window" || b.ReportedStage == "blocked" ||
			c.Transition == "timestamp-regressed" || c.Transition == "same-time-conflict" ||
			c.StageChanged || c.EvidenceReferenceChanged || c.Transition == "observation-appeared"
		if c.ReviewRequired {
			d.ReviewRequiredCount++
		}
		d.Changes = append(d.Changes, c)
	}
	return d
}
