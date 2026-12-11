package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

func TestCLI(t *testing.T) {
	raw := `{"schema":1,"observations":[]}`
	args := []string{"assurance", fmt.Sprintf("%x", sha256.Sum256([]byte(raw))), "2026-01-01T00:00:00Z"}
	var out bytes.Buffer
	if e := execute(args, strings.NewReader(raw), &out); e != nil || !strings.Contains(out.String(), `"production_authorized":false`) {
		t.Fatal(e)
	}
	out.Reset()
	if e := execute(append(args, "--apply"), strings.NewReader(raw), &out); e == nil || out.Len() != 0 {
		t.Fatal("unexpected command admitted")
	}
	if e := execute(args, strings.NewReader(raw+strings.Repeat(" ", 20000)), &out); e == nil || out.Len() != 0 {
		t.Fatal("oversize accepted")
	}
}

func TestDeltaCLI(t *testing.T) {
	raw := `{"schema":1,"observations":[]}`
	pin := fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
	pair := `{"prior":` + raw + `,"current":` + raw + `}`
	args := []string{"assurance-delta", pin, pin, "2026-01-01T00:00:00Z", "2026-01-02T00:00:00Z"}
	var out bytes.Buffer
	if e := execute(args, strings.NewReader(pair), &out); e != nil || !strings.Contains(out.String(), `"review_required_count":7`) {
		t.Fatal(e)
	}
	out.Reset()
	args[2] = strings.Repeat("0", 64)
	if e := execute(args, strings.NewReader(pair), &out); e == nil || out.Len() != 0 {
		t.Fatal("wrong pin admitted")
	}
}

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

func TestBriefCLI(t *testing.T) {
	raw := `{"schema":1,"observations":[]}`
	pin := fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
	pair := `{"prior":` + raw + `,"current":` + raw + `}`
	args := []string{"assurance-brief", pin, pin, "2026-01-01T00:00:00Z", "2026-01-02T00:00:00Z"}
	var out bytes.Buffer
	if e := execute(args, strings.NewReader(pair), &out); e != nil || !strings.HasPrefix(out.String(), "# GoreeCloud Assurance Brief") {
		t.Fatal(e)
	}
	if e := execute(args, strings.NewReader(pair), shortWriter{}); e == nil {
		t.Fatal("short write accepted")
	}
	out.Reset()
	if e := execute(append(args, "--apply"), strings.NewReader(pair), &out); e == nil || out.Len() != 0 {
		t.Fatal("invalid command admitted")
	}
	if e := execute(args, strings.NewReader(pair+strings.Repeat(" ", 34000)), &out); e == nil || out.Len() != 0 {
		t.Fatal("oversize input rendered")
	}
}

func TestTrailCLI(t *testing.T) {
	raw := `{"schema":1,"observations":[]}`
	nested := fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
	trail := fmt.Sprintf(`{"schema":1,"checkpoints":[{"as_of":"2026-01-01T00:00:00Z","input_sha256":%q,"input":%s},{"as_of":"2026-01-02T00:00:00Z","input_sha256":%q,"input":%s}]}`, nested, raw, nested, raw)
	pin := fmt.Sprintf("%x", sha256.Sum256([]byte(trail)))
	args := []string{"assurance-trail", pin}
	var out bytes.Buffer
	if e := execute(args, strings.NewReader(trail), &out); e != nil || !strings.Contains(out.String(), `"capabilities_with_review_history":7`) {
		t.Fatal(e)
	}
	if e := execute(args, strings.NewReader(trail), shortWriter{}); e == nil {
		t.Fatal("short write accepted")
	}
	out.Reset()
	if e := execute(args, strings.NewReader(trail+" "), &out); e == nil || out.Len() != 0 {
		t.Fatal("wrong pin accepted")
	}
}
