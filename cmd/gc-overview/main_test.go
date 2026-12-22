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
