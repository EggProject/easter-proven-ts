package analyze_test

import (
	"strings"
	"testing"
)

// firstOption starts every question.
const firstOption = "(set-option :produce-models true)"

// TestAQuestionHasOnlyWhatItDependsOn verifies that z3 is not asked about a parameter that
// neither the goal nor the path of a proof depends on.
func TestAQuestionHasOnlyWhatItDependsOn(test *testing.T) {
	test.Parallel()

	// amount is variable0 and rebate variable1. The ranges of the numbers alone do
	// not prove the goals, so z3 is asked.
	queries := queriesOf(test, `
export function halved(amount: PositiveOrZeroNumber, rebate: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return rebate > 1 ? amount - amount * 0.3 : amount - amount * 0.2;
}
export function doubled(amount: PositiveOrZeroNumber, rebate: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return amount - amount * 0.3;
}
`)

	halved, doubled, found := strings.Cut(strings.TrimPrefix(queries, firstOption), firstOption)
	if !found || strings.Contains(doubled, firstOption) {
		test.Fatalf("not two questions:\n%s", queries)
	}

	if !strings.Contains(halved, "variable1") {
		test.Errorf("the first question lacks rebate, on which its path depends:\n%s", halved)
	}

	if strings.Contains(doubled, "variable1") {
		test.Errorf("the second question is about rebate, on which it does not depend:\n%s", doubled)
	}
}

// TestNoFalseCounterexampleInAnUnreachableBranch verifies that what the smaller question leaves
// out can still show that no run reaches a return: the path, and a parameter without a value.
func TestNoFalseCounterexampleInAnUnreachableBranch(test *testing.T) {
	test.Parallel()

	expectMessages(test, analyzeSource(test, `
import type { NegativeNumber, PositiveNumber } from "@easter-proven-ts/types";
export function branch(amount: number, rebate: PositiveOrZeroNumber): PositiveOrZeroNumber {
  if (rebate < 0) { return amount; }
  return rebate;
}
export function uncallable(amount: number, rebate: PositiveNumber & NegativeNumber): PositiveOrZeroNumber {
  return amount;
}
`))
}
