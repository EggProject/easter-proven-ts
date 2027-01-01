package smt

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The positions of the arguments of a choice and of an operation on two numbers, whose
// first argument is the rounding mode.
const (
	firstBranch  = 1
	secondBranch = 2
	leftOperand  = 1
	rightOperand = 2
)

// truthOf is the value of a condition, open when the facts do not decide it.
func (search *evidence) truthOf(known *facts, text string) truth {
	if found := known.truthOf(text); found != open {
		return found
	}

	if found, isFound := known.found().truths[text]; isFound || search.isOver() {
		return found
	}

	result := search.truthOfTerm(known, text)
	if search.steps >= settings.EmptyLength {
		known.found().truths[text] = result
	}

	return result
}

func (search *evidence) truthOfTerm(known *facts, text string) truth {
	head, arguments := search.partsOf(text)

	switch head {
	case "":
		return literalTruth(text)
	case listNot:
		return search.truthOf(known, arguments[settings.FirstArgument]).negated()
	case listAnd:
		return search.truthOfAll(known, arguments, holds)
	case listOr:
		return search.truthOfAll(known, arguments, fails)
	case listChoice:
		return search.truthOfBranches(known, arguments)
	case listSame:
		return search.truthOfSame(known, arguments)
	default:
		return search.truthAboutNumber(known, head, arguments)
	}
}

func literalTruth(text string) truth {
	switch text {
	case settings.TrueText:
		return holds
	case settings.FalseText:
		return fails
	default:
		return open
	}
}

// truthOfAll is the value of a conjunction or a disjunction: neutral when all its parts
// are, and the other value when one part has it.
func (search *evidence) truthOfAll(known *facts, parts []string, neutral truth) truth {
	result := neutral

	for _, part := range parts {
		value := search.truthOf(known, part)
		if value == neutral.negated() {
			return value
		}

		if value == open {
			result = open
		}
	}

	return result
}

func (search *evidence) truthOfBranches(known *facts, arguments []string) truth {
	condition := search.truthOf(known, arguments[settings.FirstArgument])
	if condition == fails {
		return search.truthOf(known, arguments[secondBranch])
	}

	result := search.truthOf(known, arguments[firstBranch])
	if condition == holds || result == search.truthOf(known, arguments[secondBranch]) {
		return result
	}

	return open
}

// truthOfSame is the value of an equality. Two numbers with one range can still differ, so
// only conditions, equal texts and numbers that are never equal are decided.
func (search *evidence) truthOfSame(known *facts, sides []string) truth {
	left, right := sides[settings.FirstArgument], sides[settings.SecondArgument]
	first, second := search.truthOf(known, left), search.truthOf(known, right)

	switch {
	case left == right:
		return holds
	case first == open || second == open:
		if search.compare(known, left, right).within(less|greater) == holds {
			return fails
		}

		return open
	case first == second:
		return holds
	default:
		return fails
	}
}

func (search *evidence) truthAboutNumber(known *facts, head string, arguments []string) truth {
	if holding, isComparison := search.comparisons[head]; isComparison {
		left, right := arguments[settings.FirstArgument], arguments[settings.SecondArgument]
		if head == floatEqual && search.isRounded(known, left, right) {
			return holds
		}

		return search.compare(known, left, right).within(holding)
	}

	switch head {
	case floatIsNaN:
		return search.rangeOf(known, arguments[settings.FirstArgument]).kinds().within(unordered)
	case floatIsInfinite:
		return search.rangeOf(known, arguments[settings.FirstArgument]).truthOfInfinite()
	case floatIsNegative:
		return search.rangeOf(known, arguments[settings.FirstArgument]).truthOfNegative()
	default:
		return open
	}
}

// isRounded reports whether the left side rounds the right one to an integer that it
// already is.
func (search *evidence) isRounded(known *facts, left, right string) bool {
	head, arguments := search.partsOf(left)
	if head != roundToIntegral || arguments[len(arguments)-singleTerm] != right {
		return false
	}

	value := search.rangeOf(known, right)

	return value.isIntegral && !value.mayBeNaN
}

// chosen is the branch of a choice whose condition is known, repeated, and otherwise the
// term itself.
func (search *evidence) chosen(known *facts, text string) string {
	for !search.isOver() {
		head, arguments := search.partsOf(text)
		if head != listChoice {
			break
		}

		condition := search.truthOf(known, arguments[settings.FirstArgument])
		if condition == open {
			break
		}

		text = arguments[firstBranch]
		if condition == fails {
			text = arguments[secondBranch]
		}
	}

	return text
}

// rangeOf is the range of a number.
func (search *evidence) rangeOf(known *facts, text string) numberRange {
	result, isFound := known.found().ranges[text]
	if !isFound {
		result = search.rangeOfTerm(known, text)
		if search.steps >= settings.EmptyLength {
			known.found().ranges[text] = result
		}
	}

	return result
}

func (search *evidence) rangeOfTerm(known *facts, text string) numberRange {
	stored := known.rangeOf(text)

	head, arguments := search.partsOf(text)
	if head == "" || search.isOver() {
		return stored
	}

	if head != listChoice {
		return stored.met(search.computed(known, head, arguments)).met(search.ordered(known, text, head, arguments))
	}

	joined := noNumber()

	search.eachBranch(known, arguments, func(branch *facts, text string) bool {
		joined = joined.joined(search.rangeOf(branch, text))

		return true
	})

	return stored.met(joined)
}

// ordered is what the order of two numbers says about the range of a result: a difference is
// negative only when the first number is below the second one, and a middle lies between both.
func (search *evidence) ordered(known *facts, text, head string, arguments []string) numberRange {
	result := anyNumber()

	if head == floatSubtract && arguments[settings.FirstArgument] == roundToNearest {
		order := search.compare(known, arguments[leftOperand], arguments[rightOperand])
		if order&less == noOutcome {
			result.low = settings.Zero
		}

		if order&greater == noOutcome {
			result.high = settings.Zero
		}

		return result
	}

	if found := search.middleOf(known, text); found != nil {
		low, high := search.rangeOf(known, found.low), search.rangeOf(known, found.high)
		result.low, result.high = low.low, high.high
	}

	return result
}

// computed is the range of the result of an operation on numbers.
func (search *evidence) computed(known *facts, head string, arguments []string) numberRange {
	operation, found := search.operations[head]
	if !found || operation.isArithmetic && arguments[settings.FirstArgument] != roundToNearest {
		return anyNumber()
	}

	ranges := make([]numberRange, settings.EmptyLength, len(arguments))
	for _, argument := range arguments[operation.stated:] {
		ranges = append(ranges, search.rangeOf(known, argument))
	}

	return operation.compute(arguments, ranges)
}

// rangeOperation gives the range of a result.
type rangeOperation struct {
	// compute gets all arguments and the ranges of those that are numbers.
	compute func(arguments []string, ranges []numberRange) numberRange
	// stated is how many arguments stand in front of the numbers.
	stated int
	// isArithmetic says that the first argument is a rounding mode, of which only the one
	// of JavaScript is known here. The encoding of the remainder rounds in another way.
	isArithmetic bool
}

// rangeOperations are the operations on numbers whose results have a range.
func rangeOperations() map[string]rangeOperation {
	const bitsOfNumber, wordsOfName, oneMode = 3, 3, 1

	unary := func(stated int, operation func(numberRange) numberRange) rangeOperation {
		return rangeOperation{
			compute: func(_ []string, ranges []numberRange) numberRange {
				return operation(ranges[settings.FirstElement])
			},
			stated: stated, isArithmetic: stated == oneMode,
		}
	}
	binary := func(operation func(left, right numberRange) numberRange) rangeOperation {
		return rangeOperation{
			compute: func(_ []string, ranges []numberRange) numberRange {
				return operation(ranges[settings.FirstElement], ranges[settings.FirstElement+singleTerm])
			},
			stated: oneMode, isArithmetic: true,
		}
	}

	return map[string]rangeOperation{
		floatingPointLiteral: {compute: literalRange, stated: bitsOfNumber, isArithmetic: false},
		"_":                  {compute: namedNumber, stated: wordsOfName, isArithmetic: false},
		floatAdd:             binary(numberRange.sum),
		floatSubtract:        binary(numberRange.difference),
		floatMultiply:        binary(numberRange.product),
		floatDivide:          binary(numberRange.quotient),
		floatNegate:          unary(settings.EmptyLength, numberRange.negated),
		floatMagnitude:       unary(settings.EmptyLength, numberRange.magnitude),
		floatSquareRoot:      unary(oneMode, numberRange.squareRoot),
		roundToIntegral:      {compute: roundedRange, stated: oneMode, isArithmetic: false},
		convertedInteger:     {compute: convertedLength, stated: rightOperand, isArithmetic: false},
	}
}

// literalRange is a number written as the bits of its sign, its exponent and its fraction.
func literalRange(arguments []string, _ []numberRange) numberRange {
	const binary, float64Bits = 2, 64

	digits := strings.ReplaceAll(strings.Join(arguments, ""), "#b", "")

	bits, parseError := strconv.ParseUint(digits, binary, float64Bits)
	if parseError != nil || len(digits) != float64Bits {
		return anyNumber()
	}

	return onlyNumber(math.Float64frombits(bits))
}

// namedNumber is NaN or an infinity.
func namedNumber(arguments []string, _ []numberRange) numberRange {
	switch arguments[settings.FirstArgument] {
	case "NaN":
		return onlyNaN()
	case "+oo":
		return onlyNumber(positiveInfinity())
	case "-oo":
		return onlyNumber(negativeInfinity())
	default:
		return anyNumber()
	}
}

func roundedRange(arguments []string, ranges []numberRange) numberRange {
	round, found := roundings()[arguments[settings.FirstArgument]]
	if !found {
		return anyNumber()
	}

	return ranges[settings.FirstElement].rounded(round)
}

// roundings are the modes in which JavaScript rounds a number to an integer.
func roundings() map[string]func(number float64) float64 {
	return map[string]func(number float64) float64{
		roundToZero: math.Trunc, roundDown: math.Floor, roundUp: math.Ceil,
	}
}

// convertedLength is the length of a text as a double, an integer from 0 on.
func convertedLength(arguments []string, _ []numberRange) numberRange {
	if !strings.HasPrefix(arguments[len(arguments)-singleTerm], "(to_real (str.len ") {
		return anyNumber()
	}

	return numberRange{low: settings.Zero, high: positiveInfinity(), mayBeNaN: false, isIntegral: true}
}

// compare are the possible outcomes of the comparison of two numbers.
func (search *evidence) compare(known *facts, left, right string) outcomes {
	sides := left + settings.Space + right

	result, isFound := known.found().outcomes[sides]
	if !isFound {
		result = search.compareTerms(known, left, right)
		if search.steps >= settings.EmptyLength {
			known.found().outcomes[sides] = result
		}
	}

	return result
}

func (search *evidence) compareTerms(known *facts, left, right string) outcomes {
	left, right = search.chosen(known, left), search.chosen(known, right)
	if search.isOver() {
		return everyOutcome
	}

	stored := known.orderOf(left, right) & known.orderThrough(left, right)

	if head, arguments := search.partsOf(left); head == listChoice {
		return stored & search.compareBranches(known, arguments, right)
	}

	if head, arguments := search.partsOf(right); head == listChoice {
		return stored & search.compareBranches(known, arguments, left).flipped()
	}

	first, second := search.rangeOf(known, left), search.rangeOf(known, right)
	if left == right {
		return stored & first.kinds()
	}

	return stored & first.compared(second) & search.calculated(known, left, right) &
		search.calculated(known, right, left).flipped()
}

// calculated are the possible outcomes of a comparison by the way the left side is calculated.
func (search *evidence) calculated(known *facts, left, right string) outcomes {
	return search.shifted(known, left, right) & search.comparedMiddle(known, left, right) &
		search.comparedInteger(known, left, right)
}

// compareBranches are the possible outcomes of the comparison of a choice with a number.
func (search *evidence) compareBranches(known *facts, arguments []string, other string) outcomes {
	joined := noOutcome

	search.eachBranch(known, arguments, func(branch *facts, text string) bool {
		joined |= search.compare(branch, text, other)

		return joined != everyOutcome
	})

	return joined
}

// shifted are the possible outcomes when the left side is a sum with the right one, or with
// a number that is compared with the right one.
func (search *evidence) shifted(known *facts, left, right string) outcomes {
	head, arguments := search.partsOf(left)
	if !slices.Contains([]string{floatAdd, floatSubtract}, head) ||
		arguments[settings.FirstArgument] != roundToNearest {
		return everyOutcome
	}

	first, second := arguments[leftOperand], arguments[rightOperand]
	distance, start := search.rangeOf(known, second), search.rangeOf(known, first)

	if head == floatSubtract {
		return search.shiftedFrom(known, first, distance.negated(), right)
	}

	return search.shiftedFrom(known, first, distance, right) & search.shiftedFrom(known, second, start, right)
}

// shiftedFrom are the possible outcomes of the comparison of start + distance with a
// number. Rounding to the nearest never turns an order around, so a sum with a positive
// distance is not below the start.
func (search *evidence) shiftedFrom(known *facts, start string, distance numberRange, other string) outcomes {
	start, other = search.chosen(known, start), search.chosen(known, other)

	if !distance.hasNumber() {
		return everyOutcome
	}

	if start == other {
		return distance.shiftedOutcomes(search.rangeOf(known, start).spacing())
	}

	order := known.orderOf(start, other) & known.orderThrough(start, other)
	if head, _ := search.partsOf(start); head != "" {
		order = search.compare(known, start, other)
	}

	base, compared := search.rangeOf(known, start), search.rangeOf(known, other)

	possible := distance.passedOutcomes(order)
	if distance.leaves(base, order) || distance.leaves(compared, order) {
		possible &^= equal
	}

	if base.isIntegral && base.isFinite() && compared.isIntegral {
		possible &= distance.integerOutcomes(order)
	}

	return possible
}

// leaves reports whether a distance is so large that a start, which stands on one side of another
// number or on it, is on this side after it. The range is the one of the start or the one of the
// other number: a sum with a start beyond the other number is not smaller than the same sum with the
// other number, because rounding to the nearest keeps the order, and that sum has left the number.
func (known numberRange) leaves(from numberRange, order outcomes) bool {
	if !from.isFinite() {
		return false
	}

	return order&less == noOutcome && known.low >= from.spacing() ||
		order&greater == noOutcome && known.high <= -from.spacing()
}

// shiftedOutcomes are the possible outcomes of the comparison of start + distance with the
// start: they differ when the distance reaches the next double, which is at most one spacing
// away.
func (known numberRange) shiftedOutcomes(spacing float64) outcomes {
	possible := known.passedOutcomes(equal | unordered)

	if known.low >= spacing || known.high <= -spacing {
		possible &^= equal
	}

	return possible
}

// passedOutcomes are the possible outcomes of the comparison of start + distance with a
// number whose order with the start is known: a sum that goes away from the number stays on
// its side of it.
func (known numberRange) passedOutcomes(order outcomes) outcomes {
	possible := everyOutcome

	if known.low >= settings.Zero && order&less == noOutcome {
		possible &^= less | equal&^order
	}

	if known.high <= settings.Zero && order&greater == noOutcome {
		possible &^= greater | equal&^order
	}

	return possible
}

// integerOutcomes are the possible outcomes of the same comparison between integers, of
// which the start is on one side of the other number and at most 1 is added in its
// direction.
func (known numberRange) integerOutcomes(order outcomes) outcomes {
	const nextInteger = 1

	switch {
	case order&(equal|greater) == noOutcome && known.high <= nextInteger:
		return everyOutcome &^ greater
	case order&(equal|less) == noOutcome && known.low >= -nextInteger:
		return everyOutcome &^ less
	default:
		return everyOutcome
	}
}
