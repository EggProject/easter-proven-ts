package configuration_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
)

// TestParseReadsOptions verifies exclude is read from this plugin's entry
// only.
func TestParseReadsOptions(test *testing.T) {
	test.Parallel()

	observed, testError := configuration.Parse(
		`[{"name":"other","config":{"exclude":["x"]}},` +
			`{"name":"@easter-proven-ts/plugin","config":{"transform":"@easter-proven-ts/plugin",` +
			`"exclude":["lodash","@acme"]}}]`,
	)
	if testError != nil {
		test.Fatal(testError)
	}

	if !slices.Equal(observed.Exclude, []string{"lodash", "@acme"}) {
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
		// The plugin runs only the z3 of its own platform package with the resource limit of
		// its source; no option chooses another binary or weakens the limit.
		`{"z3Path":"./z3","rlimit":1}`: "unknown option(s) rlimit, z3Path in the @easter-proven-ts/plugin " +
			"plugin entry; known options: exclude",
	}
	for entryConfiguration, want := range invalid {
		_, testError := configuration.Parse(`[{"name":"@easter-proven-ts/plugin","config":` + entryConfiguration + `}]`)
		if testError == nil || !strings.Contains(testError.Error(), want) {
			test.Errorf("%s: got %v, want %q", entryConfiguration, testError, want)
		}
	}

	observed, testError := configuration.Parse("")
	if testError != nil || observed.Exclude != nil {
		test.Fatalf("defaults: %+v %v", observed, testError)
	}
}
