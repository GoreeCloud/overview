package assurance

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"unicode/utf8"
)

const MaxCheckpoints = 8
const MaxTrailInput = MaxCheckpoints*MaxInput + 2048

type TrailPoint struct {
	Checkpoint                    int      `json:"checkpoint"`
	State                         string   `json:"state"`
	ReportedStage                 string   `json:"reported_stage,omitempty"`
	Transition                    string   `json:"transition"`
	ReappearedAfterGap            bool     `json:"reappeared_after_gap"`
	HistoricalTimestampRegression bool     `json:"historical_timestamp_regression"`
	HistoricalSameTimeConflict    bool     `json:"historical_same_time_conflict"`
	ReviewRequired                bool     `json:"review_required"`
	ReviewReasons                 []string `json:"review_reasons"`
}
type CapabilityTrail struct {
	Capability            string       `json:"capability"`
	Owner                 string       `json:"owner"`
	Points                []TrailPoint `json:"points"`
	ReviewCheckpoints     int          `json:"review_checkpoints"`
	ReviewHistoryObserved bool         `json:"review_history_observed"`
}
type TrailReport struct {
	Schema                        int               `json:"schema"`
	Kind                          string            `json:"kind"`
	CheckpointCount               int               `json:"checkpoint_count"`
	ReviewClocks                  []string          `json:"review_clocks"`
	Capabilities                  []CapabilityTrail `json:"capabilities"`
	CapabilitiesWithReviewHistory int               `json:"capabilities_with_review_history"`
	TrailDigestMatched            bool              `json:"trail_digest_matched"`
	AllNestedDigestsMatched       bool              `json:"all_nested_digests_matched"`
	SourceAuthenticated           bool              `json:"source_authenticated"`
	ClockAuthenticated            bool              `json:"clock_authenticated"`
	HistoryAuthenticated          bool              `json:"history_authenticated"`
	HistoryCompletenessVerified   bool              `json:"history_completeness_verified"`
	EvidenceVerified              bool              `json:"evidence_verified"`
	ProductionAuthorized          bool              `json:"production_authorized"`
}

// Trail compares a caller-supplied, exactly pinned ordered review bundle.
// The outer pin binds membership, order and clocks; each nested input
// must also match its declared digest. No underlying evidence is fetched.
func Trail(raw []byte, pin string) (TrailReport, error) {
	if len(raw) == 0 || len(raw) > MaxTrailInput || !utf8.Valid(raw) || !digest.MatchString(pin) {
		return TrailReport{}, refused
	}
	h := sha256.Sum256(raw)
	if hex.EncodeToString(h[:]) != pin {
		return TrailReport{}, refused
	}
	outer, e := object(raw, "schema", "checkpoints")
	if e != nil || string(bytes.TrimSpace(outer["schema"])) != "1" {
		return TrailReport{}, refused
	}
	var rows []json.RawMessage
	if json.Unmarshal(outer["checkpoints"], &rows) != nil || len(rows) < 2 || len(rows) > MaxCheckpoints {
		return TrailReport{}, refused
	}
	reports := make([]Report, 0, len(rows))
	for _, r := range rows {
		m, e := object(r, "as_of", "input_sha256", "input")
		if e != nil {
			return TrailReport{}, refused
		}
		clock, e := str(m["as_of"])
		if e != nil {
			return TrailReport{}, refused
		}
		nestedPin, e := str(m["input_sha256"])
		if e != nil {
			return TrailReport{}, refused
		}
		report, e := Project(m["input"], nestedPin, clock)
		if e != nil {
			return TrailReport{}, refused
		}
		if len(reports) > 0 && clock <= reports[len(reports)-1].AsOf {
			return TrailReport{}, refused
		}
		reports = append(reports, report)
	}
	result := TrailReport{Schema: 1, Kind: "goreecloud-assurance-trail", CheckpointCount: len(reports), TrailDigestMatched: true, AllNestedDigestsMatched: true}
	// Reuse Delta's exact adjacent comparison. Keep the small bounded prior
	// observation set so gaps cannot erase earlier timestamps or conflicts.
	deltas := make([]Delta, 0, len(reports)-1)
	for i, r := range reports {
		result.ReviewClocks = append(result.ReviewClocks, r.AsOf)
		if i > 0 {
			deltas = append(deltas, compareReports(reports[i-1], r))
		}
	}
	for j, c := range catalog {
		series := CapabilityTrail{Capability: c.ID, Owner: c.Owner}
		for i, r := range reports {
			b := r.Indicators[j]
			point := TrailPoint{Checkpoint: i + 1, State: b.State, ReportedStage: b.ReportedStage, Transition: "initial-observation", ReviewReasons: []string{}}
			reason := func(s string) { point.ReviewReasons = append(point.ReviewReasons, s) }
			switch b.State {
			case "missing":
				reason("current observation missing")
			case "stale":
				reason("current observation stale")
			}
			if b.ReportedStage == "blocked" {
				reason("reported stage blocked")
			}
			if i > 0 {
				change := deltas[i-1].Changes[j]
				point.Transition = change.Transition
				if change.StageChanged {
					reason("reported stage changed")
				}
				if change.EvidenceReferenceChanged {
					reason("evidence reference changed")
				}
				if change.Transition == "observation-appeared" {
					reason("new observation")
				}
				if b.State != "missing" {
					for k := 0; k < i; k++ {
						a := reports[k].Indicators[j]
						if a.State == "missing" {
							continue
						}
						if reports[i-1].Indicators[j].State == "missing" {
							point.ReappearedAfterGap = true
						}
						if b.ObservedAt < a.ObservedAt {
							point.HistoricalTimestampRegression = true
						}
						if b.ObservedAt == a.ObservedAt && (b.ReportedStage != a.ReportedStage || b.EvidenceSHA256 != a.EvidenceSHA256) {
							point.HistoricalSameTimeConflict = true
						}
					}
				}
			}
			if point.ReappearedAfterGap {
				reason("observation reappeared after gap")
			}
			if point.HistoricalTimestampRegression {
				reason("timestamp precedes an earlier submitted observation")
			}
			if point.HistoricalSameTimeConflict {
				reason("conflicts with earlier submitted observation at same timestamp")
			}
			point.ReviewRequired = len(point.ReviewReasons) > 0
			if point.ReviewRequired {
				series.ReviewCheckpoints++
			}
			series.Points = append(series.Points, point)
		}
		series.ReviewHistoryObserved = series.ReviewCheckpoints > 0
		if series.ReviewHistoryObserved {
			result.CapabilitiesWithReviewHistory++
		}
		result.Capabilities = append(result.Capabilities, series)
	}
	return result, nil
}
