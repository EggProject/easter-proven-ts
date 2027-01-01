package smt

import (
	"math"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// trialOperation computes a result from the known values of the arguments, without the
// rounding mode. It is nil when the arguments are not of the kind that it knows.
type trialOperation func(arguments []any) any

// ofOne is an operation on one value.
func ofOne[Value, Result any](compute func(operand Value) Result) trialOperation {
	return func(arguments []any) any {
		if len(arguments) != singleTerm {
			return nil
		}

		operand, isOfKind := arguments[settings.FirstArgument].(Value)
		if !isOfKind {
			return nil
		}

		return compute(operand)
	}
}

// ofTwo is an operation on two values of one kind.
func ofTwo[Value, Result any](compute func(left, right Value) Result) trialOperation {
	return func(arguments []any) any {
		if len(arguments) != singleTerm+singleTerm {
			return nil
		}

		left, isLeftOfKind := arguments[settings.FirstArgument].(Value)
		right, isRightOfKind := arguments[settings.SecondArgument].(Value)

		if !isLeftOfKind || !isRightOfKind {
			return nil
		}

		return compute(left, right)
	}
}

// trialOperations are the operations that a trial computes, each under its name and the
// rounding mode, when it has one. An operation that is missing has no value, so a question
// that needs it goes to z3. Go rounds as IEEE 754 says, which is what the terms mean.
func trialOperations() map[string]trialOperation {
	operations := map[string]trialOperation{
		listNot:  ofOne(func(operand bool) bool { return !operand }),
		listSame: sameValues,
		"str.++": joinedTexts,
		// A text of the trials has only characters of one byte.
		"str.len": ofOne(func(text string) int { return len(text) }),
		"to_real": ofOne(func(number int) int { return number }),
		"+":       ofTwo(func(left, right int) int { return left + right }),
		"-":       integerDifference,

		withMode(floatAdd, roundToNearest):         ofTwo(func(left, right float64) float64 { return left + right }),
		withMode(floatSubtract, roundToNearest):    ofTwo(func(left, right float64) float64 { return left - right }),
		withMode(floatMultiply, roundToNearest):    ofTwo(func(left, right float64) float64 { return left * right }),
		withMode(floatDivide, roundToNearest):      ofTwo(func(left, right float64) float64 { return left / right }),
		withMode(floatSquareRoot, roundToNearest):  ofOne(math.Sqrt),
		withMode(convertedInteger, roundToNearest): ofOne(func(number int) float64 { return float64(number) }),
		floatNegate:     ofOne(func(operand float64) float64 { return -operand }),
		floatMagnitude:  ofOne(math.Abs),
		floatIsNaN:      ofOne(math.IsNaN),
		floatIsZero:     ofOne(func(operand float64) bool { return operand == settings.Zero }),
		floatIsInfinite: ofOne(func(operand float64) bool { return math.IsInf(operand, settings.EitherSign) }),
		floatIsNegative: ofOne(func(operand float64) bool { return math.Signbit(operand) && !math.IsNaN(operand) }),
	}

	for mode, round := range roundings() {
		operations[withMode(roundToIntegral, mode)] = ofOne(round)
	}

	for name, holding := range comparisonOutcomes() {
		operations[name] = ofTwo(func(left, right float64) bool { return outcomeOf(left, right)&holding != noOutcome })
	}

	for name, holding := range map[string]outcomes{
		settings.LessThan: less, settings.LessOrEqual: less | equal,
		settings.GreaterThan: greater, settings.GreaterOrEqual: greater | equal,
	} {
		operations[name] = ofTwo(func(left, right int) bool { return outcomeOf(left, right)&holding != noOutcome })
	}

	return operations
}

func withMode(operation, mode string) string { return operation + settings.Space + mode }

func outcomeOf[Number int | float64](left, right Number) outcomes {
	switch {
	case left < right:
		return less
	case left > right:
		return greater
	case left == right:
		return equal
	default:
		return unordered
	}
}

// sameValues is the equality of SMT-LIB2: NaN is NaN, and the two zeros differ.
func sameValues(arguments []any) any {
	if len(arguments) != singleTerm+singleTerm {
		return nil
	}

	left, right := arguments[settings.FirstArgument], arguments[settings.SecondArgument]
	first, isLeftNumber := left.(float64)
	second, isRightNumber := right.(float64)

	if isLeftNumber && isRightNumber {
		return math.IsNaN(first) && math.IsNaN(second) || math.Float64bits(first) == math.Float64bits(second)
	}

	return left == right
}

func joinedTexts(arguments []any) any {
	var result strings.Builder

	for _, argument := range arguments {
		text, isText := argument.(string)
		if !isText {
			return nil
		}

		result.WriteString(text)
	}

	return result.String()
}

// integerDifference is a difference, or for one argument its negation.
func integerDifference(arguments []any) any {
	if negated := ofOne(func(operand int) int { return -operand })(arguments); negated != nil {
		return negated
	}

	return ofTwo(func(left, right int) int { return left - right })(arguments)
}
