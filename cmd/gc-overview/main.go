package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/GoreeCloud/overview/internal/assurance"
)

func execute(args []string, in io.Reader, out io.Writer) error {
	if len(args) == 2 && args[0] == "assurance-trail" {
		raw, e := io.ReadAll(io.LimitReader(in, assurance.MaxTrailInput+1))
		if e != nil {
			return fmt.Errorf("assurance trail unavailable")
		}
		report, e := assurance.Trail(raw, args[1])
		if e != nil {
			return e
		}
		encoded, e := json.Marshal(report)
		if e != nil {
			return e
		}
		encoded = append(encoded, '\n')
		n, e := out.Write(encoded)
		if e == nil && n != len(encoded) {
			return io.ErrShortWrite
		}
		return e
	}
	if len(args) == 5 && (args[0] == "assurance-delta" || args[0] == "assurance-brief") {
		raw, e := io.ReadAll(io.LimitReader(in, assurance.MaxPairInput+1))
		if e != nil {
			return fmt.Errorf("assurance pair unavailable")
		}
		if args[0] == "assurance-brief" {
			brief, e := assurance.Brief(raw, args[1], args[2], args[3], args[4])
			if e != nil {
				return e
			}
			n, e := io.WriteString(out, brief)
			if e == nil && n != len(brief) {
				return io.ErrShortWrite
			}
			return e
		}
		r, e := assurance.ComparePair(raw, args[1], args[2], args[3], args[4])
		if e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(r)
	}
	if len(args) != 3 || args[0] != "assurance" {
		return fmt.Errorf("usage: gc-overview assurance EXPECTED_INPUT_SHA256 AS_OF_UTC")
	}
	raw, e := io.ReadAll(io.LimitReader(in, assurance.MaxInput+1))
	if e != nil {
		return fmt.Errorf("assurance input unavailable")
	}
	r, e := assurance.Project(raw, args[1], args[2])
	if e != nil {
		return e
	}
	return json.NewEncoder(out).Encode(r)
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		if e := serve(os.Args[2:], os.Stdout); e != nil {
			fmt.Fprintln(os.Stderr, "Overview could not start:", e)
			os.Exit(2)
		}
		return
	}
	if e := execute(os.Args[1:], os.Stdin, os.Stdout); e != nil {
		fmt.Fprintln(os.Stderr, "Assurance input refused; see assurance, assurance-delta, assurance-brief or assurance-trail syntax in documentation")
		os.Exit(2)
	}
}
