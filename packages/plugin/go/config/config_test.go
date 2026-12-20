package config

import (
	"strings"
	"testing"
)

// TestParseReadsOptions verifies exclude, z3Path and rlimit are read from
// this plugin's entry only.
func TestParseReadsOptions(t *testing.T) {
	o, err := Parse(`[{"name":"other","config":{"exclude":["x"]}},{"name":"@ts-contracts/plugin","config":{"transform":"@ts-contracts/plugin","exclude":["lodash","@acme"],"z3Path":"./z3","rlimit":5}}]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Exclude) != 2 || o.Z3Path != "./z3" || o.Rlimit != 5 {
		t.Fatalf("got %+v", o)
	}
	if !o.Excluded("lodash") || !o.Excluded("@acme/util") || o.Excluded("lodash-es") || o.Excluded("@acme2/x") {
		t.Fatal("exclude matching")
	}
}

// TestParseRejectsUnknownAndInvalidOptions verifies a typo such as
// "exlude" fails instead of silently analysing everything.
func TestParseRejectsUnknownAndInvalidOptions(t *testing.T) {
	bad := map[string]string{
		`{"exlude":["x"]}`:  "unknown option(s) exlude",
		`{"exclude":"x"}`:   `"exclude" must be an array`,
		`{"exclude":[""]}`:  "empty names",
		`{"rlimit":0}`:      `"rlimit" must be a positive integer`,
		`{"rlimit":1.5}`:    `"rlimit" must be a positive integer`,
		`{"z3Path":""}`:     `"z3Path" must be a non-empty string`,
	}
	for cfg, want := range bad {
		_, err := Parse(`[{"name":"@ts-contracts/plugin","config":` + cfg + `}]`)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", cfg, err, want)
		}
	}
	if o, err := Parse(""); err != nil || o.Rlimit != DefaultRlimit {
		t.Fatalf("defaults: %+v %v", o, err)
	}
}
