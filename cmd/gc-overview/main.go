package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/GoreeCloud/overview/internal/assurance"
)

func execute(args []string, in io.Reader, out io.Writer) error {
	if len(args) == 5 && args[0] == "assurance-delta" {
		raw, e := io.ReadAll(io.LimitReader(in, assurance.MaxPairInput+1))
		if e != nil {
			return fmt.Errorf("assurance pair unavailable")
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
	if e := execute(os.Args[1:], os.Stdin, os.Stdout); e != nil {
		fmt.Fprintln(os.Stderr, "Assurance input refused; see assurance or assurance-delta syntax in documentation")
		os.Exit(2)
	}
}
