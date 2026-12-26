package main

import (
	"slices"
	"testing"

	"github.com/samchon/ttsc/packages/ttsc/driver"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/analyze"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// reportedAs is a diagnostic of a code with a message.
func reportedAs(code diagnostic.Code, message string) driver.Diagnostic {
	reported := analyze.ConfigurationDiagnostic(message)
	reported.Code = int32(code)
	reported.Severity = code.Severity()

	return reported
}

// TestOnlySolverFailuresAreDropped verifies that a program without a solver
// leaves out only the obligations that the solver did not answer: the warning at
// an await stays when the awaited expression has the words of such a failure.
func TestOnlySolverFailuresAreDropped(test *testing.T) {
	test.Parallel()

	kept := withoutSolverFailures([]driver.Diagnostic{
		reportedAs(diagnostic.Unproven, "Contract not proven.\n  reason:      the solver failed: no path"),
		reportedAs(diagnostic.UnsettledPromise, "Not proven.\n  awaited:   report(\"the solver failed\")"),
	})

	codes := make([]int32, settings.EmptyLength, len(kept))
	for _, reported := range kept {
		codes = append(codes, reported.Code)
	}

	if expected := []int32{int32(diagnostic.UnsettledPromise)}; !slices.Equal(codes, expected) {
		test.Errorf("got the codes %v, want %v", codes, expected)
	}
}

// TestEnvelopeKeepsTheSeverity verifies that an error stays an error in the
// envelope of a transform: only the category error makes ttsc fail a build.
func TestEnvelopeKeepsTheSeverity(test *testing.T) {
	test.Parallel()

	written := envelopeDiagnostics([]driver.Diagnostic{
		reportedAs(diagnostic.Disproved, "Contract violated."),
		reportedAs(diagnostic.UnsettledPromise, "Not proven."),
	})

	categories := make([]string, settings.EmptyLength, len(written))
	for _, one := range written {
		categories = append(categories, one.Category)
	}

	if expected := []string{"error", "warning"}; !slices.Equal(categories, expected) {
		test.Errorf("got the categories %v, want %v", categories, expected)
	}
}
