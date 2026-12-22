package observation

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func about() Descriptor {
	return Descriptor{ID: "test", Name: "Test", Scope: "Test only.", LinkHost: "example.org",
		Kinds: []Kind{{Name: "thing", Label: "Things", Metrics: []Metric{
			{Name: "size", Label: "Size", Type: Count}, {Name: "note", Label: "Note", Type: Text},
			{Name: "seen", Label: "Seen", Type: Time}, {Name: "on", Label: "On", Type: Flag}, {Name: "full", Label: "Full", Type: Percent}}}},
		Every: time.Minute, StaleAfter: time.Hour, Timeout: time.Second}
}

func thing() Entity {
	return Entity{ID: "thing/1", Kind: "thing", Name: "One", Link: "https://example.org/one", ObservedAt: now,
		Values: map[string]Value{"size": CountOf(1), "note": TextOf("fine"), "seen": TimeOf(now), "on": FlagOf(true), "full": PercentOf(100)}}
}

func TestCheckAcceptsDeclaredData(t *testing.T) {
	never := Entity{ID: "thing/2", Kind: "thing", Name: "Two", Status: Unknown, Reason: "Never seen"}
	if err := about().Check(Batch{Entities: []Entity{thing(), never}, Partial: "Some missing."}, now); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(thing())
	if err != nil || !strings.Contains(string(out), `"values":{"full":100,"note":"fine","on":true,"seen":"2026-01-02T03:04:05Z","size":1}`) {
		t.Fatal(string(out), err)
	}
	if out, _ = json.Marshal(never); strings.Contains(string(out), "observed_at") {
		t.Fatal("a thing never observed was given a time", string(out))
	}
}

func TestCheckRefusesTheWholeBatch(t *testing.T) {
	cases := map[string]func(*Entity){
		"undeclared kind":      func(e *Entity) { e.Kind = "secret" },
		"undeclared value":     func(e *Entity) { e.Values["token"] = TextOf("x") },
		"wrong type":           func(e *Entity) { e.Values["size"] = TextOf("1") },
		"untyped value":        func(e *Entity) { e.Values["size"] = Value{} },
		"over 100 percent":     func(e *Entity) { e.Values["full"] = PercentOf(101) },
		"negative percent":     func(e *Entity) { e.Values["full"] = PercentOf(-1) },
		"count for percent":    func(e *Entity) { e.Values["full"] = CountOf(1) },
		"negative count":       func(e *Entity) { e.Values["size"] = CountOf(-1) },
		"long text":            func(e *Entity) { e.Values["note"] = TextOf(strings.Repeat("a", 201)) },
		"line break":           func(e *Entity) { e.Values["note"] = TextOf("a\nb") },
		"text direction":       func(e *Entity) { e.Name = "safe\u202egnp.exe" },
		"invalid UTF-8":        func(e *Entity) { e.Name = "\xff" },
		"no name":              func(e *Entity) { e.Name = "" },
		"bad ID":               func(e *Entity) { e.ID = "a b" },
		"future":               func(e *Entity) { e.ObservedAt = now.Add(6 * time.Minute) },
		"future value":         func(e *Entity) { e.Values["seen"] = TimeOf(now.Add(6 * time.Minute)) },
		"no time":              func(e *Entity) { e.ObservedAt = time.Time{} },
		"unknown status":       func(e *Entity) { e.Status = "great" },
		"attention, no reason": func(e *Entity) { e.Status = Attention },
		"reason, no status":    func(e *Entity) { e.Reason = "why" },
		"script link":          func(e *Entity) { e.Link = "javascript:alert(1)" },
		"http link":            func(e *Entity) { e.Link = "http://example.org/one" },
		"other host":           func(e *Entity) { e.Link = "https://example.com/one" },
		"link with user":       func(e *Entity) { e.Link = "https://user:pass@example.org/one" },
		"link with query":      func(e *Entity) { e.Link = "https://example.org/one?token=1" },
	}
	for name, change := range cases {
		e := thing()
		change(&e)
		good := thing()
		good.ID = "thing/good"
		if about().Check(Batch{Entities: []Entity{good, e}}, now) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if about().Check(Batch{Entities: []Entity{thing(), thing()}}, now) == nil {
		t.Error("duplicate ID was accepted")
	}
	if about().Check(Batch{Entities: make([]Entity, MaxEntities+1)}, now) == nil {
		t.Error("too many entities were accepted")
	}
	d := about()
	d.LinkHost = ""
	if d.Check(Batch{Entities: []Entity{thing()}}, now) == nil {
		t.Error("a link was accepted from a source that declared none")
	}
}

func TestDescriptorValidate(t *testing.T) {
	if err := about().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Descriptor){
		"id":               func(d *Descriptor) { d.ID = "Bad ID" },
		"scope":            func(d *Descriptor) { d.Scope = "" },
		"interval":         func(d *Descriptor) { d.Every = time.Millisecond },
		"timeout":          func(d *Descriptor) { d.Timeout = 0 },
		"stale too soon":   func(d *Descriptor) { d.StaleAfter = time.Second },
		"no kinds":         func(d *Descriptor) { d.Kinds = nil },
		"duplicate kind":   func(d *Descriptor) { d.Kinds = append(d.Kinds, d.Kinds[0]) },
		"unknown type":     func(d *Descriptor) { d.Kinds[0].Metrics[0].Type = "blob" },
		"duplicate metric": func(d *Descriptor) { d.Kinds[0].Metrics[1].Name = "size" },
		"reserved name":    func(d *Descriptor) { d.Kinds[0].Metrics[1].Name = "status" },
	} {
		d := about()
		change(&d)
		if d.Validate() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
