package main

import (
	"strings"
	"testing"
	"time"
)

func TestParseServe(t *testing.T) {
	pin := strings.Repeat("a", 64)
	for args, want := range map[string]int{
		"":                               0,
		"--github Example":               1,
		"--github Example --servers dir": 2,
		"--sample --port 9000":           5,
		"--github Example --assurance f --assurance-sha256 " + pin: 2,
	} {
		o, err := parseServe(strings.Fields(args), time.Now())
		if err != nil || len(o.connectors) != want {
			t.Errorf("%q: %v, %d sources", args, err, len(o.connectors))
		}
	}
	for _, args := range []string{
		"--sample --github Example", "--sample --servers dir", "--sample --assurance f --assurance-sha256 " + pin,
		"--assurance f", "--assurance-sha256 " + pin, "--port 0", "--port 70000",
		"--github ../x", "--address 0.0.0.0", "extra", "--sample --data folder",
	} {
		if _, err := parseServe(strings.Fields(args), time.Now()); err == nil {
			t.Errorf("%q accepted", args)
		}
	}
}
