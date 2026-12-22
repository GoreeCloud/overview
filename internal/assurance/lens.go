// Package assurance projects caller-supplied development observations.
// It does not authenticate sources or establish operational readiness.
package assurance

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"time"
	"unicode/utf8"
)

const MaxInput = 16384
const layout = "2006-01-02T15:04:05Z"

var digest = regexp.MustCompile("^[0-9a-f]{64}$")
var refused = errors.New("assurance observation refused")

type capability struct{ ID, Owner string }

var catalog = []capability{
	{"continuity-witness", "SafeExec"},
	{"recovery-passport", "Rewind"},
	{"trust-continuity", "Passwordless"},
	{"privacy-decision-receipt", "GoreeShield"},
	{"family-continuity", "Open Sync Cloud"},
	{"offline-assurance", "Headless"},
	{"build-concordance", "Server Tools"},
}

type Indicator struct {
	Capability     string `json:"capability"`
	Owner          string `json:"owner"`
	State          string `json:"state"`
	ReportedStage  string `json:"reported_stage,omitempty"`
	ObservedAt     string `json:"observed_at,omitempty"`
	EvidenceSHA256 string `json:"evidence_sha256,omitempty"`
}
type Report struct {
	Schema               int         `json:"schema"`
	Kind                 string      `json:"kind"`
	AsOf                 string      `json:"as_of"`
	Indicators           []Indicator `json:"indicators"`
	InputDigestMatched   bool        `json:"input_digest_matched"`
	SourceAuthenticated  bool        `json:"source_authenticated"`
	ClockAuthenticated   bool        `json:"clock_authenticated"`
	EvidenceVerified     bool        `json:"evidence_verified"`
	ProductionAuthorized bool        `json:"production_authorized"`
}

// object rejects duplicate keys, unknown fields, and missing members before
// decoding values; JSON aliases and nulls never supply required evidence.
func object(raw []byte, keys ...string) (map[string]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	t, e := d.Token()
	if e != nil || t != json.Delim('{') {
		return nil, refused
	}
	m := map[string]json.RawMessage{}
	allowed := map[string]bool{}
	for _, k := range keys {
		allowed[k] = true
	}
	for d.More() {
		t, e = d.Token()
		k, ok := t.(string)
		if e != nil || !ok || !allowed[k] || m[k] != nil {
			return nil, refused
		}
		var r json.RawMessage
		if d.Decode(&r) != nil || bytes.Equal(bytes.TrimSpace(r), []byte("null")) {
			return nil, refused
		}
		m[k] = r
	}
	t, e = d.Token()
	if e != nil || t != json.Delim('}') || len(m) != len(keys) {
		return nil, refused
	}
	if _, e = d.Token(); e != io.EOF {
		return nil, refused
	}
	return m, nil
}
func str(r json.RawMessage) (string, error) {
	var s string
	if json.Unmarshal(r, &s) != nil {
		return "", refused
	}
	return s, nil
}
func instant(s string) (time.Time, error) {
	t, e := time.Parse(layout, s)
	if e != nil || t.Format(layout) != s || t.Year() < 2000 || t.Year() > 9999 {
		return time.Time{}, refused
	}
	return t, nil
}

// Project checks a retained raw-input digest and a caller-supplied review
// clock. "within-window" means only arithmetic relative to that clock.
func Project(raw []byte, pin, asOf string) (Report, error) {
	if len(raw) == 0 || len(raw) > MaxInput || !utf8.Valid(raw) || !digest.MatchString(pin) {
		return Report{}, refused
	}
	h := sha256.Sum256(raw)
	if hex.EncodeToString(h[:]) != pin {
		return Report{}, refused
	}
	now, e := instant(asOf)
	if e != nil {
		return Report{}, refused
	}
	envelope, e := object(raw, "schema", "observations")
	if e != nil || string(bytes.TrimSpace(envelope["schema"])) != "1" {
		return Report{}, refused
	}
	var rows []json.RawMessage
	if json.Unmarshal(envelope["observations"], &rows) != nil || rows == nil || len(rows) > len(catalog) {
		return Report{}, refused
	}
	known := map[string]bool{}
	for _, c := range catalog {
		known[c.ID] = true
	}
	seen := map[string]Indicator{}
	for _, r := range rows {
		m, e := object(r, "capability", "reported_stage", "observed_at", "evidence_sha256")
		if e != nil {
			return Report{}, refused
		}
		id, e := str(m["capability"])
		if e != nil || !known[id] || seen[id].Capability != "" {
			return Report{}, refused
		}
		stage, e := str(m["reported_stage"])
		if e != nil {
			return Report{}, refused
		}
		switch stage {
		case "proposed", "local-tested", "hosted-tested-draft", "merged-source", "blocked":
		default:
			return Report{}, refused
		}
		ts, e := str(m["observed_at"])
		if e != nil {
			return Report{}, refused
		}
		at, e := instant(ts)
		if e != nil || at.After(now) {
			return Report{}, refused
		}
		sha, e := str(m["evidence_sha256"])
		if e != nil || !digest.MatchString(sha) {
			return Report{}, refused
		}
		state := "within-window"
		if now.Sub(at) > 24*time.Hour {
			state = "stale"
		}
		seen[id] = Indicator{Capability: id, State: state, ReportedStage: stage, ObservedAt: ts, EvidenceSHA256: sha}
	}
	report := Report{Schema: 1, Kind: "goreecloud-assurance-lens", AsOf: asOf, InputDigestMatched: true}
	for _, c := range catalog {
		i, ok := seen[c.ID]
		if !ok {
			i = Indicator{Capability: c.ID, State: "missing"}
		}
		i.Owner = c.Owner
		report.Indicators = append(report.Indicators, i)
	}
	return report, nil
}
