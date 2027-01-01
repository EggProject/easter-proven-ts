package smt

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/internal/testenvironment"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The numbers of the questions: a loop counts up, and last goes down from ten.
const (
	ten  = 10
	half = 0.5
	// integersOfAQuery is how many numbers every query says to be safe integers.
	integersOfAQuery = 3
	plus             = "+"
)

// counted are the constants of the questions about a loop.
type counted struct{ last, count, limit, isCounted, one Term }

func newCounted() counted {
	return counted{
		last: Variable("last", Float), count: Variable("count", Float), limit: Variable("limit", Float),
		isCounted: Variable("isCounted", Boolean), one: Number(singleTerm),
	}
}

func (names *counted) plus(number Term) Term { return Arithmetic(plus, number, names.one) }

func (names *counted) minus(number Term) Term {
	return Arithmetic(settings.Subtraction, number, names.one)
}

// query asks whether the hypotheses imply the goal, for safe integers.
func (names *counted) query(goal Term, hypotheses ...Term) *Query {
	integers := []Term{IsSafeInteger(names.last), IsSafeInteger(names.count), IsSafeInteger(names.limit)}

	return &Query{
		Declarations: []Declaration{
			{Name: names.last.Text, Sort: Float},
			{Name: names.count.Text, Sort: Float},
			{Name: names.limit.Text, Sort: Float},
			{Name: names.isCounted.Text, Sort: Boolean},
		},
		Hypotheses: slices.Concat(integers, hypotheses), Goal: goal, Observe: nil,
	}
}

// comparisons are goals whose sums are read in every way that there is.
func (names *counted) comparisons() []Term {
	remaining := Arithmetic(settings.Subtraction, Number(ten), names.count)
	nextRemaining := Arithmetic(settings.Subtraction, Number(ten), names.plus(names.count))
	chosen := IfThenElse(names.isCounted, names.plus(names.last), names.last)
	maybeMissing := IfThenElse(names.isCounted, Number(math.NaN()), names.last)
	difference := Arithmetic(settings.Subtraction, names.last, names.count)

	return []Term{
		And(
			Compare(settings.LessOrEqual, names.last, remaining),
			Compare(settings.LessOrEqual, names.minus(names.last), nextRemaining),
			Compare(settings.GreaterOrEqual, names.minus(names.last), nextRemaining),
		),
		And(
			Compare(settings.LessThan, names.count, names.limit),
			Compare(settings.LessOrEqual, names.plus(names.count), names.limit),
			Compare(settings.GreaterThan, names.limit, names.minus(names.count)),
		),
		And(
			Compare(settings.LessOrEqual, chosen, names.plus(names.count)),
			Compare(settings.LessOrEqual, names.last, names.count),
			Compare(strictEqual, names.plus(maybeMissing), names.plus(names.count)),
		),
		And(
			Compare(settings.LessOrEqual, names.plus(names.count), Number(ten)),
			Compare(settings.GreaterOrEqual, names.plus(names.count), Negate(names.plus(names.last))),
		),
		And(
			Compare(
				settings.LessThan, Arithmetic(settings.Subtraction, names.plus(names.count), names.count), names.one,
			),
		),
		And(
			Compare(settings.LessOrEqual, Arithmetic(plus, difference, names.count), names.limit),
		),
	}
}

// TestTheFactsAboutSumsHold asks z3 for numbers that break a fact that stands in for the
// circuits of the sums, among all numbers of half precision, where 2^11 is what 2^53 is for a
// double.
func TestTheFactsAboutSumsHold(test *testing.T) {
	test.Parallel()

	names := newCounted()
	for index, goal := range names.comparisons() {
		test.Run(strconv.Itoa(index), func(test *testing.T) {
			test.Parallel()

			output := counterexampleOfFacts(test, &names, goal)
			if output != noCounterexample {
				test.Errorf("a fact about the sums of %s is false: %s", goal.Text, output)
			}
		})
	}
}

// counterexampleOfFacts is what z3 answers when it looks for numbers that break a fact about the
// sums of a goal.
func counterexampleOfFacts(test *testing.T, names *counted, goal Term) string {
	test.Helper()

	simpler := withoutSums(names.query(goal))
	if simpler == nil {
		test.Fatalf("no sum of integers is read in %s", goal.Text)
	}

	facts := distinctTerms(simpler.Hypotheses[:len(simpler.Hypotheses)-integersOfAQuery])
	script := names.withSums(goal) + "(assert (not " + written(And(facts...)) + "))(check-sat)"

	output, runError := runScript(testenvironment.Z3(test), inHalfPrecision(script))
	if runError != nil {
		test.Fatal(runError)
	}

	return strings.TrimSpace(output)
}

// withSums declares the constants of a goal, and says that those of its sums are the sums.
func (names *counted) withSums(goal Term) string {
	var script strings.Builder

	for _, declaration := range names.query(goal).Declarations {
		script.WriteString("(declare-const " + declaration.Name + settings.Space + declaration.Sort.SMT() +
			settings.CloseParenthesis)
	}

	naming := newNamedSums()
	naming.rewriter.apply(goal)

	for _, sum := range naming.declarations {
		for text, constant := range naming.constants {
			if constant.Text == sum.Name {
				script.WriteString("(define-const " + sum.Name + settings.Space + Float.SMT() +
					settings.Space + text + settings.CloseParenthesis)
			}
		}
	}

	return script.String()
}

// inHalfPrecision is a script about doubles as one about numbers of half precision, whose
// integers are exact up to 2^11 and not up to 2^53: a large number becomes one that is 2^42
// times smaller, and a small distance to a power of two stays the same.
func inHalfPrecision(script string) string {
	literal := regexp.MustCompile(`\(fp #b[01] #b[01]{11} #b[01]{52}\)`)
	smaller := literal.ReplaceAllStringFunc(script, func(text string) string {
		number, _ := numberIn(text)
		size := strconv.FormatFloat(smallerSize(math.Abs(number)), 'f', singleTerm, settings.DoubleBits)
		result := "((_ to_fp 5 11) RNE " + size + settings.CloseParenthesis

		if math.Signbit(number) {
			return "(fp.neg " + result + settings.CloseParenthesis
		}

		return result
	})

	return strings.NewReplacer(Float.SMT(), "(_ FloatingPoint 5 11)", "(_ NaN 11 53)", "(_ NaN 5 11)").Replace(smaller)
}

func smallerSize(size float64) float64 {
	const fewerBits, near = 42, 100

	power := math.Ldexp(singleTerm, int(math.Round(math.Log2(max(size, singleTerm)))))

	switch {
	case size < math.Ldexp(singleTerm, fewerBits):
		return size
	case math.Abs(size-power) < near:
		return math.Ldexp(power, -fewerBits) + (size - power)
	default:
		return math.Floor(math.Ldexp(size, -fewerBits))
	}
}

// TestComparedSumsTakeFewSteps verifies that a comparison of two sums that both change by one is
// proven with a limit that the circuits of the sums exceed, and that a wrong one still gets its
// counterexample from them.
func TestComparedSumsTakeFewSteps(test *testing.T) {
	test.Parallel()

	const limit = 3_000_000

	names := newCounted()
	remaining := Arithmetic(settings.Subtraction, Number(ten), names.count)
	nextRemaining := Arithmetic(settings.Subtraction, Number(ten), names.plus(names.count))
	goal := And(
		Compare(settings.LessOrEqual, names.minus(names.last), nextRemaining),
		Compare(settings.GreaterOrEqual, names.minus(names.last), nextRemaining),
	)
	query := names.query(
		goal,
		Compare(settings.LessOrEqual, names.last, remaining),
		Compare(settings.GreaterOrEqual, names.last, remaining),
		Compare(settings.GreaterOrEqual, names.count, Number(settings.Zero)),
		Compare(settings.LessOrEqual, names.count, Number(math.MaxUint32)),
	)
	solver := Solver{Path: testenvironment.Z3(test), Rlimit: limit, open: nil, answers: nil}

	withSums, askError := solver.ask(query)
	if askError != nil || withSums.Status != Unknown {
		test.Errorf("the circuits of the sums decide it, too: %+v %v", withSums, askError)
	}

	result, checkError := solver.Check(query)
	if checkError != nil || result.Status != Proved {
		test.Errorf("no proof: %+v %v", result, checkError)
	}

	wrong := names.query(Compare(settings.LessOrEqual, names.plus(names.last), names.count),
		Compare(settings.LessOrEqual, names.last, names.count))

	result, checkError = solver.Check(wrong)
	if checkError != nil || result.Status != Disproved {
		test.Errorf("no counterexample: %+v %v", result, checkError)
	}
}

// TestSumsBeyondTheSafeIntegersAreOrdered verifies that the order of two sums follows from that
// of their parts where no bound keeps them exact, in few steps.
func TestSumsBeyondTheSafeIntegersAreOrdered(test *testing.T) {
	test.Parallel()

	const limit = 500_000

	names := newCounted()
	total, nothing := Arithmetic(plus, names.last, names.limit), Number(settings.Zero)
	query := names.query(
		And(
			Compare(settings.GreaterOrEqual, total, names.plus(names.count)),
			Compare(settings.GreaterOrEqual, names.plus(names.limit), Arithmetic(plus, names.one, names.count)),
			Compare(settings.GreaterThan, total, nothing),
			IsFinite(names.plus(names.last)),
			Not(IsNaN(total)),
		),
		Compare(settings.GreaterOrEqual, names.last, names.count),
		Compare(settings.GreaterOrEqual, names.limit, names.one),
		Compare(settings.GreaterOrEqual, names.limit, names.count),
		Compare(settings.GreaterOrEqual, names.count, nothing),
	)
	query.Hypotheses = append(
		query.Hypotheses[integersOfAQuery:],
		IsFinite(names.last), IsFinite(names.count), IsFinite(names.limit),
	)
	solver := Solver{Path: testenvironment.Z3(test), Rlimit: limit, open: nil, answers: nil}

	result, askError := solver.ask(withoutRoundings(withoutSums(query)))
	if askError != nil || result.Status != Proved {
		test.Errorf("no proof: %+v %v", result, askError)
	}
}

// TestOnlySumsOfIntegersAreRead verifies that a goal keeps its sums when nothing is known about
// them: without a comparison, with a part that is no integer, with too many parts, and with
// literals that are large together.
func TestOnlySumsOfIntegersAreRead(test *testing.T) {
	test.Parallel()

	names := newCounted()

	long := names.last
	for range settings.MaximumSumParts {
		long = Arithmetic(plus, long, names.count)
	}

	large := Arithmetic(plus, Arithmetic(plus, names.last, Number(LargestSafeInteger)), Number(LargestSafeInteger))

	choices := names.last
	for range settings.MaximumSumReadings {
		choices = IfThenElse(Compare(settings.LessThan, choices, names.count), names.plus(choices), choices)
	}

	goals := []Term{
		IsInteger(names.plus(names.last)),
		Compare(settings.LessThan, names.last, names.count),
		Compare(settings.LessThan, names.last, Arithmetic(plus, names.count, Number(half))),
		Compare(settings.LessThan, names.last, long),
		Compare(settings.LessThan, names.last, large),
		Compare(settings.LessThan, names.last, names.plus(choices)),
	}
	for index, goal := range goals {
		if simpler := withoutSums(names.query(goal)); simpler != nil {
			test.Errorf("the goal %d is read: %v", index, simpler.Hypotheses)
		}
	}
}

// TestANumberTimesOneIsTheNumber verifies that no circuit multiplies by 1.
func TestANumberTimesOneIsTheNumber(test *testing.T) {
	test.Parallel()

	price, one := Variable("price", Float), Number(singleTerm)
	for _, product := range []Term{Arithmetic(times, price, one), Arithmetic(times, one, price)} {
		if product.Text != price.Text {
			test.Errorf("%s in place of %s", product.Text, price.Text)
		}
	}
}
