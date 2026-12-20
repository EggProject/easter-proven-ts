package configuration

import (
	"strings"
	"testing"
)

// TestParseReadsOptions verifies exclude, z3Path and rlimit are read from
// this plugin's entry only.
func TestParseReadsOptions(test *testing.T) {
	test.Parallel()

	observed, testError := Parse(
		`[{"name":"other","config":{"exclude":["x"]}},{"name":"@ts-contracts/plugin","config":{"transform":"@ts-contracts/plugin","exclude":["lodash","@acme"],"z3Path":"./z3","rlimit":5}}]`,
	)
	if testError != nil {
		test.Fatal(testError)
	}

	if len(observed.Exclude) != 2 || observed.Z3Path != "./z3" || observed.Rlimit != 5 {
		test.Fatalf("got %+v", observed)
	}

	if !observed.Excluded("lodash") || !observed.Excluded("@acme/util") || observed.Excluded("lodash-es") ||
		observed.Excluded("@acme2/x") {
		test.Fatal("exclude matching")
	}
}

// TestParseRejectsUnknownAndInvalidOptions verifies a typo such as
// "exlude" fails instead of silently analysing everything.
func TestParseRejectsUnknownAndInvalidOptions(test *testing.T) {
	test.Parallel()

	bad := map[string]string{
		`{"exlude":["x"]}`: "unknown option(s) exlude",
		`{"exclude":"x"}`:  `"exclude" must be an array`,
		`{"exclude":[""]}`: "empty names",
		`{"rlimit":0}`:     `"rlimit" must be a positive integer`,
		`{"rlimit":1.5}`:   `"rlimit" must be a positive integer`,
		`{"z3Path":""}`:    `"z3Path" must be a non-empty string`,
	}
	for configuration, want := range bad {
		_, testError := Parse(`[{"name":"@ts-contracts/plugin","config":` + configuration + `}]`)
		if testError == nil || !strings.Contains(testError.Error(), want) {
			test.Errorf("%s: got %v, want %q", configuration, testError, want)
		}
	}

	if observed, testError := Parse(""); testError != nil || observed.Rlimit != DefaultRlimit {
		test.Fatalf("defaults: %+v %v", observed, testError)
	}
}
