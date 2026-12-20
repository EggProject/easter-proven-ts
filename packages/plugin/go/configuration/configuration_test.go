package configuration_test

import (
	"strings"
	"testing"

	"github.com/ts-contracts/plugin/configuration"
)

// TestParseReadsOptions verifies exclude, z3Path and rlimit are read from
// this plugin's entry only.
func TestParseReadsOptions(test *testing.T) {
	test.Parallel()

	observed, testError := configuration.Parse(
		`[{"name":"other","config":{"exclude":["x"]}},` +
			`{"name":"@ts-contracts/plugin","config":{"transform":"@ts-contracts/plugin",` +
			`"exclude":["lodash","@acme"],"z3Path":"./z3","rlimit":5}}]`,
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

	invalid := map[string]string{
		`{"exlude":["x"]}`: "unknown option(s) exlude",
		`{"exclude":"x"}`:  `"exclude" must be an array`,
		`{"exclude":[""]}`: "empty names",
		`{"rlimit":0}`:     `"rlimit" must be a positive integer`,
		`{"rlimit":1.5}`:   `"rlimit" must be a positive integer`,
		`{"z3Path":""}`:    `"z3Path" must be a non-empty string`,
	}
	for entryConfiguration, want := range invalid {
		_, testError := configuration.Parse(`[{"name":"@ts-contracts/plugin","config":` + entryConfiguration + `}]`)
		if testError == nil || !strings.Contains(testError.Error(), want) {
			test.Errorf("%s: got %v, want %q", entryConfiguration, testError, want)
		}
	}

	observed, testError := configuration.Parse("")
	if testError != nil || observed.Rlimit != configuration.DefaultRlimit {
		test.Fatalf("defaults: %+v %v", observed, testError)
	}
}
