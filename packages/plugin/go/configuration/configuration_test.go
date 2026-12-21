package configuration_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
)

// TestParseReadsOptions verifies exclude and rlimit are read from this
// plugin's entry only.
func TestParseReadsOptions(test *testing.T) {
	test.Parallel()

	const configuredRlimit = 5

	observed, testError := configuration.Parse(fmt.Sprintf(
		`[{"name":"other","config":{"exclude":["x"]}},`+
			`{"name":"@easter-proven-ts/plugin","config":{"transform":"@easter-proven-ts/plugin",`+
			`"exclude":["lodash","@acme"],"rlimit":%d}}]`,
		configuredRlimit,
	))
	if testError != nil {
		test.Fatal(testError)
	}

	if !slices.Equal(observed.Exclude, []string{"lodash", "@acme"}) || observed.Rlimit != configuredRlimit {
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
		`{"exlude":["package"]}`: "unknown option(s) exlude",
		`{"exclude":"package"}`:  `"exclude" must be an array`,
		`{"exclude":[""]}`:       "empty names",
		`{"rlimit":0}`:           `"rlimit" must be a positive integer`,
		`{"rlimit":1.5}`:         `"rlimit" must be a positive integer`,
		// The plugin runs only the z3 of its own platform package; no option chooses another.
		`{"z3Path":"./z3"}`: "unknown option(s) z3Path in the @easter-proven-ts/plugin plugin entry; " +
			"known options: exclude, rlimit",
	}
	for entryConfiguration, want := range invalid {
		_, testError := configuration.Parse(`[{"name":"@easter-proven-ts/plugin","config":` + entryConfiguration + `}]`)
		if testError == nil || !strings.Contains(testError.Error(), want) {
			test.Errorf("%s: got %v, want %q", entryConfiguration, testError, want)
		}
	}

	observed, testError := configuration.Parse("")
	if testError != nil || observed.Rlimit != configuration.DefaultRlimit {
		test.Fatalf("defaults: %+v %v", observed, testError)
	}
}
