package smt

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// How often a part of a sum counts.
const (
	added     = 1
	takenAway = -1
)

const (
	// largestParts is how large the parts of a sum are at most together, and largestLiterals its
	// literals, for the fact that every sum inside of it is below 2^53, so the exact one.
	largestParts    = 1 << 52
	largestLiterals = 1 << 51
)

// The SMT-LIB2 spellings of a negation and a choice, and where their parts stand.
const (
	negationHead   = "fp.neg"
	negatedPart    = 1
	negationLength = 2
	choiceHead     = "ite"
	chosenWhen     = 1
	chosenThen     = 2
	chosenElse     = 3
	choiceLength   = 4
)

// integerSum is one way to read a double as a sum of integers. It is the same number as the
// double under its conditions: every part is a safe integer, and every sum inside of it is at
// most 2^53 - 1. Such a sum is the exact one, because the exact sum of two integers is rounded
// only from 2^53 on, and never below that.
type integerSum struct {
	// counts says how often each part is added, also 0 times when it is taken away again, and
	// numbers are the parts by their text.
	counts  map[string]int
	numbers map[string]Term
	// choices say which side of each choice was read, parts that each part is a safe integer,
	// and sums that each sum is.
	choices, parts, sums []Term
	// constant is the sum of the literals, and literals is how large they are together.
	constant, literals int64
	// size is how many parts there are, each as often as it is added or taken away.
	size int
}

func (sum *integerSum) conditions() []Term { return slices.Concat(sum.choices, sum.parts, sum.sums) }

// names are the texts of the parts that count.
func (sum *integerSum) names() []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(sum.counts)), func(part string) bool {
		return sum.counts[part] == settings.EmptyLength
	})
}

// key names the parts of the sum without its constant.
func (sum *integerSum) key() string {
	var builder strings.Builder

	for _, part := range sum.names() {
		fmt.Fprintf(&builder, "%d %s ", sum.counts[part], part)
	}

	return builder.String()
}

// plus adds another sum, or takes it away. It reports whether the result is small enough to read.
func (sum *integerSum) plus(other *integerSum, times int) (integerSum, bool) {
	result := integerSum{
		counts: map[string]int{}, numbers: map[string]Term{},
		choices: slices.Concat(sum.choices, other.choices), parts: slices.Concat(sum.parts, other.parts),
		sums: slices.Concat(sum.sums, other.sums), constant: sum.constant + other.constant*int64(times),
		literals: sum.literals + other.literals, size: sum.size + other.size,
	}
	maps.Copy(result.counts, sum.counts)
	maps.Copy(result.numbers, sum.numbers)
	maps.Copy(result.numbers, other.numbers)

	for part, count := range other.counts {
		result.counts[part] += count * times
	}

	return result, result.size <= settings.MaximumSumParts && result.literals <= LargestSafeInteger &&
		!contradict(result.choices)
}

// contradict reports whether one of the conditions is the opposite of another one.
func contradict(conditions []Term) bool {
	return slices.ContainsFunc(conditions, func(condition Term) bool {
		opposite := Not(condition)

		return slices.ContainsFunc(conditions, func(other Term) bool { return other.Text == opposite.Text })
	})
}

// read gives the ways to read a term, and none when it is no sum of integers or has too many.
func (naming *namedSums) read(current Term) []integerSum {
	if used := current.uses.find(current.Text); used != nil {
		return naming.read(used.content)
	}

	if known, found := naming.known[current.Text]; found {
		return known
	}

	result := naming.readNew(current)
	if len(result) > settings.MaximumSumReadings {
		result = nil
	}

	naming.known[current.Text] = result

	return result
}

func (naming *namedSums) readNew(current Term) []integerSum {
	if number, isLiteral := numberIn(current.Text); isLiteral {
		return readLiteral(number)
	}

	if sum, isSum := naming.sums[current.Text]; isSum {
		readings := naming.readSum(&sum)
		for index := range readings {
			readings[index].sums = append(readings[index].sums, isSafe(current))
		}

		return readings
	}

	parts := listParts(current.Text)
	part := func(index int, sort Sort) Term { return termWith(parts[index], sort, current.uses) }

	switch {
	case len(parts) == negationLength && parts[settings.FirstElement] == negationHead:
		return combined(readLiteral(settings.Zero), naming.read(part(negatedPart, Float)), takenAway)
	case len(parts) == choiceLength && parts[settings.FirstElement] == choiceHead:
		return naming.readChoice(part(chosenWhen, Boolean), part(chosenThen, Float), part(chosenElse, Float))
	default:
		return []integerSum{{
			counts: map[string]int{current.Text: added}, numbers: map[string]Term{current.Text: current},
			choices: nil, parts: []Term{IsSafeInteger(current)}, sums: nil,
			constant: settings.Zero, literals: settings.Zero, size: singleTerm,
		}}
	}
}

// readSum reads a sum without the condition that it is a safe integer itself.
func (naming *namedSums) readSum(sum *namedSum) []integerSum {
	return combined(naming.read(sum.left), naming.read(sum.right), sum.rightCount)
}

// combined adds every way to read one term to every way to read another one.
func combined(left, right []integerSum, times int) []integerSum {
	var results []integerSum

	for first := range left {
		for second := range right {
			if result, isSmall := left[first].plus(&right[second], times); isSmall {
				results = append(results, result)
			}
		}
	}

	return results
}

// readChoice reads both sides of a choice, except NaN, which is no integer.
func (naming *namedSums) readChoice(condition, whenTrue, whenFalse Term) []integerSum {
	var results []integerSum

	sides := []struct{ condition, side Term }{{condition, whenTrue}, {Not(condition), whenFalse}}
	for _, current := range sides {
		if current.side.Text == Number(math.NaN()).Text {
			continue
		}

		for _, reading := range naming.read(current.side) {
			reading.choices = append(slices.Clone(reading.choices), current.condition)
			results = append(results, reading)
		}
	}

	return results
}

func readLiteral(number float64) []integerSum {
	if math.Trunc(number) != number || math.Abs(number) > LargestSafeInteger {
		return nil
	}

	return []integerSum{{
		counts: nil, numbers: nil, choices: nil, parts: nil, sums: nil,
		constant: int64(number), literals: int64(math.Abs(number)), size: settings.EmptyLength,
	}}
}

// numberIn is the number that a text made by Number denotes.
func numberIn(text string) (float64, bool) {
	if !strings.HasPrefix(text, "(fp ") && !strings.HasPrefix(text, "(_ ") {
		return settings.Zero, false
	}

	parsed, _, parseError := parseSymbolicExpression(text, settings.StartOfText)
	if parseError != nil {
		return settings.Zero, false
	}

	return floatingPointValue(parsed)
}

// isSafe says that a double is at most 2^53 - 1, and at least the negative of it.
func isSafe(operand Term) Term { return isWithin(operand, LargestSafeInteger) }

func isWithin(operand Term, limit float64) Term {
	return apply(Boolean, floatLessOrEqual, absolute(operand), Number(limit))
}

// sizeFacts say how large the sum with this reading is, which its constant stands for.
func (sum *integerSum) sizeFacts(constant Term) []Term {
	if len(sum.names()) == settings.EmptyLength {
		value := apply(Boolean, floatEqual, constant, Number(float64(sum.constant)))

		return []Term{implies(And(sum.conditions()...), value)}
	}

	var facts []Term

	if sum.literals <= largestLiterals {
		conditions := slices.Concat(sum.choices, sum.parts)
		for _, part := range slices.Sorted(maps.Keys(sum.counts)) {
			conditions = append(conditions, isWithin(sum.numbers[part], float64(largestParts/sum.size)))
		}

		facts = append(facts, implies(And(conditions...), isWithin(constant, float64(largestParts+sum.literals))))
	}

	if part := sum.only(); max(part.count, -part.count) == added {
		lowest, highest := -LargestSafeInteger-sum.constant, LargestSafeInteger-sum.constant
		if part.count == takenAway {
			lowest, highest = -highest, -lowest
		}

		conditions := append(sum.conditions(), isAtLeast(part.number, lowest), isAtMost(part.number, highest))
		facts = append(facts, implies(And(conditions...), isSafe(constant)))
	}

	return facts
}

// onlyPart is a part of a sum and how often it counts.
type onlyPart struct {
	number Term
	count  int
}

// only is the one part of a sum, which counts 0 times when the sum has none or several.
func (sum *integerSum) only() onlyPart {
	names := sum.names()
	if len(names) != singleTerm {
		return onlyPart{number: BooleanLiteral(false), count: settings.EmptyLength}
	}

	name := names[settings.FirstElement]

	return onlyPart{number: sum.numbers[name], count: sum.counts[name]}
}

// isAtMost and isAtLeast compare a safe integer with one that can lie outside of these.
func isAtMost(part Term, limit int64) Term {
	return apply(Boolean, floatLessOrEqual, part, Number(nearSafe(limit)))
}

func isAtLeast(part Term, limit int64) Term {
	return apply(Boolean, floatGreaterOrEqual, part, Number(nearSafe(limit)))
}

// nearSafe is the limit, or 2^53 with its sign when it is further away: every safe integer is
// on the same side of both.
func nearSafe(limit int64) float64 {
	return float64(min(max(limit, -LargestSafeInteger-singleTerm), LargestSafeInteger+singleTerm))
}
