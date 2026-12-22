// Package observation holds the normalized, read-only records that every
// source is reduced to. A connector must declare each kind of thing and each
// value it reports. Anything undeclared is refused, so a provider that starts
// sending more cannot widen what Overview keeps.
package observation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxEntities = 5000
	maxText     = 200
	// clockSkew is how far ahead of this computer a source's clock may be.
	clockSkew = 5 * time.Minute
)

var (
	slug     = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)
	entityID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,149}$`)
)

// Type is how a value is measured and displayed.
type Type string

const (
	Count   Type = "count"
	Percent Type = "percent" // A whole number from 0 to 100.
	Time    Type = "time"
	Text    Type = "text"
	Flag    Type = "flag"
)

type Metric struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Type  Type   `json:"type"`
	// Volatile values move all the time, so they are not listed as changes.
	Volatile bool `json:"-"`
}

type Kind struct {
	Name    string   `json:"name"`
	Label   string   `json:"label"`
	Metrics []Metric `json:"metrics"`
}

// Descriptor is a connector's complete declaration of what it reads.
type Descriptor struct {
	ID    string
	Name  string
	Scope string // One plain sentence: what is read, and what is not.
	// Subject is what this source was pointed at, such as an account name. Saved
	// history is only reused for the same subject.
	Subject string
	// LinkHost is the only host entity links may point to. Empty allows none.
	LinkHost   string
	Kinds      []Kind
	Every      time.Duration
	StaleAfter time.Duration
	Timeout    time.Duration
}

// Value is one typed value. Use the constructors.
type Value struct {
	kind  Type
	count int64
	at    time.Time
	text  string
	flag  bool
}

func CountOf(n int64) Value    { return Value{kind: Count, count: n} }
func PercentOf(n int64) Value  { return Value{kind: Percent, count: n} }
func TimeOf(t time.Time) Value { return Value{kind: Time, at: t.UTC()} }
func TextOf(s string) Value    { return Value{kind: Text, text: s} }
func FlagOf(b bool) Value      { return Value{kind: Flag, flag: b} }

func (v Value) Equal(o Value) bool {
	return v.kind == o.kind && v.count == o.count && v.at.Equal(o.at) && v.text == o.text && v.flag == o.flag
}

// ParseValue reads a value that MarshalJSON wrote.
func ParseValue(t Type, raw json.RawMessage) (Value, error) {
	v := Value{kind: t}
	var err error
	switch t {
	case Count, Percent:
		err = json.Unmarshal(raw, &v.count)
	case Time:
		err = json.Unmarshal(raw, &v.at)
		v.at = v.at.UTC()
	case Text:
		err = json.Unmarshal(raw, &v.text)
	case Flag:
		err = json.Unmarshal(raw, &v.flag)
	default:
		err = errors.New("value has no type")
	}
	return v, err
}

func (v Value) MarshalJSON() ([]byte, error) {
	switch v.kind {
	case Count, Percent:
		return json.Marshal(v.count)
	case Time:
		return json.Marshal(v.at)
	case Text:
		return json.Marshal(v.text)
	case Flag:
		return json.Marshal(v.flag)
	}
	return nil, errors.New("value has no type")
}

// Status is only set when the source itself supports a judgement. An empty
// status means "not assessed", which must never be shown as healthy.
type Status string

const (
	NotAssessed Status = ""
	OK          Status = "ok"
	Attention   Status = "attention"
	Unknown     Status = "unknown"
)

type Entity struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Link   string `json:"link,omitempty"`
	Status Status `json:"status,omitempty"`
	Reason string `json:"reason,omitempty"`
	// ObservedAt is zero only for something expected but never observed.
	ObservedAt time.Time        `json:"observed_at,omitzero"`
	Values     map[string]Value `json:"values,omitempty"`
}

// Batch is everything one successful collection returned.
type Batch struct {
	Entities []Entity
	// Partial explains what is missing when a source could not be read in full.
	Partial string
}

// Connector reads one source. Collect must not change anything at the source.
type Connector interface {
	Describe() Descriptor
	Collect(context.Context) (Batch, error)
}

// Failures a connector can report. Anything else counts as ErrUnavailable.
var (
	ErrUnavailable = errors.New("source unavailable")
	ErrDenied      = errors.New("source refused access")
	ErrInvalid     = errors.New("source sent data that was not accepted")
)

// RateLimited asks for no further request before RetryAt.
type RateLimited struct{ RetryAt time.Time }

func (RateLimited) Error() string { return "source rate limit reached" }

func plain(s string) bool {
	if s == "" || len(s) > maxText || !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		// Cf covers invisible and text-direction characters used to disguise names.
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

func (d Descriptor) Validate() error {
	bad := func(what string) error { return fmt.Errorf("connector %q: invalid %s", d.ID, what) }
	switch {
	case !slug.MatchString(d.ID):
		return bad("id")
	case !plain(d.Name) || !plain(d.Scope):
		return bad("name or scope")
	case d.Every < time.Second || d.Timeout <= 0 || d.StaleAfter < d.Every:
		return bad("timing")
	case len(d.Kinds) == 0:
		return bad("kinds")
	}
	kinds := map[string]bool{}
	for _, k := range d.Kinds {
		if !slug.MatchString(k.Name) || !plain(k.Label) || kinds[k.Name] {
			return bad("kind")
		}
		kinds[k.Name] = true
		metrics := map[string]bool{}
		for _, m := range k.Metrics {
			// History uses "name" and "status" for the item itself.
			if !slug.MatchString(m.Name) || !plain(m.Label) || metrics[m.Name] || m.Name == "name" || m.Name == "status" {
				return bad("metric")
			}
			metrics[m.Name] = true
			switch m.Type {
			case Count, Percent, Time, Text, Flag:
			default:
				return bad("metric type")
			}
		}
	}
	return nil
}

// Check refuses a whole batch if any record falls outside the declaration.
func (d Descriptor) Check(b Batch, now time.Time) error {
	if len(b.Entities) > MaxEntities || (b.Partial != "" && !plain(b.Partial)) {
		return ErrInvalid
	}
	declared := map[string]map[string]Type{}
	for _, k := range d.Kinds {
		declared[k.Name] = map[string]Type{}
		for _, m := range k.Metrics {
			declared[k.Name][m.Name] = m.Type
		}
	}
	latest := now.Add(clockSkew)
	seen := map[string]bool{}
	for _, e := range b.Entities {
		metrics, known := declared[e.Kind]
		if !known || !entityID.MatchString(e.ID) || seen[e.ID] || !plain(e.Name) || !d.linkAllowed(e.Link) {
			return ErrInvalid
		}
		seen[e.ID] = true
		switch e.Status {
		case NotAssessed, OK:
			if e.Reason != "" {
				return ErrInvalid
			}
		case Attention, Unknown:
			if !plain(e.Reason) {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
		if e.ObservedAt.After(latest) || (e.ObservedAt.IsZero() && e.Status != Unknown) {
			return ErrInvalid
		}
		for name, v := range e.Values {
			want, ok := metrics[name]
			if !ok || v.kind != want {
				return ErrInvalid
			}
			if (v.kind == Text && !plain(v.text)) || ((v.kind == Count || v.kind == Percent) && v.count < 0) || (v.kind == Percent && v.count > 100) ||
				(v.kind == Time && (v.at.IsZero() || v.at.After(latest))) {
				return ErrInvalid
			}
		}
	}
	return nil
}

// Volatile reports whether a value should be left out of the list of changes.
func (d Descriptor) Volatile(kind, metric string) bool {
	for _, k := range d.Kinds {
		for _, m := range k.Metrics {
			if k.Name == kind && m.Name == metric {
				return m.Volatile
			}
		}
	}
	return false
}

func (d Descriptor) linkAllowed(link string) bool {
	if link == "" {
		return true
	}
	u, err := url.Parse(link)
	return err == nil && d.LinkHost != "" && len(link) <= 500 && u.Scheme == "https" &&
		u.Host == d.LinkHost && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}
