package smt

import (
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// numbering gives every different term of a text a number in the order in which
// a parser finishes it, as the parser of z3 does. The name of a let is the term
// it stands for.
type numbering struct {
	numbers map[string]int
	created []string
}

func (current *numbering) of(text string, names map[string]int) int {
	parts := listParts(text)
	if len(parts) == settings.EmptyLength {
		if number, found := names[text]; found {
			return number
		}

		return current.intern(text)
	}

	head, arguments := parts[settings.FirstElement], parts[singleTerm:]
	switch head {
	case "let":
		return current.ofLet(arguments, names)
	case "!":
		number := current.of(arguments[settings.FirstElement], names)
		names[arguments[len(arguments)-singleTerm]] = number

		return number
	}

	numbers := make([]string, len(arguments))
	for index, argument := range arguments {
		numbers[index] = strconv.Itoa(current.of(argument, names))
	}

	return current.intern(listOf(head, numbers))
}

// ofLet reads the binding and the body of a let.
func (current *numbering) ofLet(arguments []string, names map[string]int) int {
	bindings, body := arguments[settings.FirstElement], arguments[singleTerm]
	name, content, _ := strings.Cut(
		strings.TrimSuffix(strings.TrimPrefix(bindings, "(("), "))"), settings.Space,
	)

	inner := maps.Clone(names)
	inner[name] = current.of(content, names)

	return current.of(body, inner)
}

func (current *numbering) intern(key string) int {
	if _, found := current.numbers[key]; !found {
		current.numbers[key] = len(current.created)
		current.created = append(current.created, key)
	}

	return current.numbers[key]
}

// pair is a term and the text it has without names.
type pair struct {
	plain string
	term  Term
}

// listOf is the text of a list.
func listOf(head string, arguments []string) string {
	return settings.OpenParenthesis + head + settings.Space +
		strings.Join(arguments, settings.Space) + settings.CloseParenthesis
}

func constant(name string, sort Sort) pair { return pair{plain: name, term: Variable(name, sort)} }

func operation(sort Sort, head string, operands ...pair) pair {
	terms, plain := make([]Term, len(operands)), make([]string, len(operands))
	for index, operand := range operands {
		terms[index], plain[index] = operand.term, operand.plain
	}

	return pair{plain: listOf(head, plain), term: apply(sort, head, terms...)}
}

// formulas makes random terms from the ones it made before.
type formulas struct {
	random *rand.Rand
	made   map[Sort][]pair
}

// The constants that a random substitution replaces.
const (
	replacedNumber = "number0"
	replacedTruth  = "truth1"
)

func newFormulas(random *rand.Rand) *formulas {
	return &formulas{random: random, made: map[Sort][]pair{
		Float:   {constant(replacedNumber, Float), constant("number1", Float)},
		String:  {constant("text0", String), constant("text1", String)},
		Boolean: {constant("truth0", Boolean), constant(replacedTruth, Boolean)},
	}}
}

// one is a term of a sort, mostly one of the newest, so that the terms grow.
func (current *formulas) one(sort Sort) pair {
	const newest, sometimes = 3, 3

	all := current.made[sort]
	if current.random.IntN(sometimes) != settings.Zero {
		all = all[max(settings.Zero, len(all)-newest):]
	}

	return all[current.random.IntN(len(all))]
}

// operations are the ways to make a term.
func (current *formulas) operations() []func() pair {
	return []func() pair{
		func() pair { return operation(Float, "fp.add RNE", current.one(Float), current.one(Float)) },
		func() pair { return operation(Boolean, "fp.lt", current.one(Float), current.one(Float)) },
		func() pair { return operation(Boolean, "and", current.one(Boolean), current.one(Boolean)) },
		func() pair { return operation(String, "str.++", current.one(String), current.one(String)) },
		func() pair { return current.choice(Float) },
		func() pair { return current.choice(String) },
		current.length,
		current.substituted,
	}
}

func (current *formulas) choice(sort Sort) pair {
	return operation(sort, "ite", current.one(Boolean), current.one(sort), current.one(sort))
}

func (current *formulas) length() pair {
	operand := current.one(String)

	return pair{plain: "((_ to_fp 11 53) RNE (to_real (str.len " + operand.plain + ")))", term: Length(operand.term)}
}

func (current *formulas) substituted() pair {
	changed, number, truth := current.one(Float), current.one(Float), current.one(Boolean)
	plain := map[string]string{replacedNumber: number.plain, replacedTruth: truth.plain}

	return pair{
		plain: scanSymbols(changed.plain, func(symbol string) string {
			if replacement, found := plain[symbol]; found {
				return replacement
			}

			return symbol
		}),
		term: Substitute(changed.term, map[string]Term{replacedNumber: number.term, replacedTruth: truth.term}),
	}
}

func (current *formulas) next() pair {
	operations := current.operations()
	made := operations[current.random.IntN(len(operations))]()
	current.made[made.term.Sort] = append(current.made[made.term.Sort], made)

	return made
}

// TestNamesKeepTheOrderOfTheParts builds random terms and compares the text of a
// query with the text without names. It has to be the same term, whose parts z3
// meets in the same order: the steps z3 needs depend on it.
func TestNamesKeepTheOrderOfTheParts(test *testing.T) {
	test.Parallel()

	named := settings.Zero

	for round := range uint64(settings.RoundsOfRandomTerms) {
		//nolint:gosec // the terms have to be the same on every run
		named += namedInRound(test, newFormulas(rand.New(rand.NewPCG(round, round))))
	}

	if named < settings.LeastTermsWithNames {
		test.Fatalf("only %d terms had a name in them", named)
	}
}

// namedInRound compares the terms of one round, and is the number of them that
// have a name in them.
func namedInRound(test *testing.T, formulas *formulas) int {
	test.Helper()

	named := settings.Zero

	for range settings.OperationsOfARound {
		made := formulas.next()
		if len(made.plain) > settings.LongestTestText {
			break
		}

		if made.term.uses != nil {
			named++
		}

		expectSameParts(test, formulas.one(Boolean), made)
		expectSameSymbols(test, made)
	}

	return named
}

// expectSameParts reads terms as the assertions of one query, in both forms.
func expectSameParts(test *testing.T, assertions ...pair) {
	test.Helper()

	terms := make([]Term, len(assertions))
	for index, assertion := range assertions {
		terms[index] = assertion.term
	}

	alone, _ := writtenWithin(terms, math.MaxInt)
	expectSamePartsWritten(test, alone, assertions)
	expectSamePartsWritten(test, writtenOnce(terms), assertions)
}

func expectSamePartsWritten(test *testing.T, texts []string, assertions []pair) {
	test.Helper()

	names := map[string]int{}

	named := numbering{numbers: map[string]int{}, created: nil}
	plain := numbering{numbers: map[string]int{}, created: nil}

	for index, assertion := range assertions {
		text := texts[index]

		if named.of(text, names) != plain.of(assertion.plain, map[string]int{}) ||
			!slices.Equal(named.created, plain.created) {
			test.Fatalf("the parts have another order\n%s\n%s", text, assertion.plain)
		}
	}
}

const twice = 2

// scriptOfPaths is a query with many paths, each of which has the conditions of all
// paths before it.
func scriptOfPaths(paths int) string {
	query := Query{Declarations: nil, Hypotheses: nil, Goal: BooleanLiteral(false), Observe: nil}
	before := BooleanLiteral(true)

	for path := range paths {
		number := strconv.Itoa(path)
		condition := apply(Boolean, "fp.lt", Variable("number", Float), Variable("limit"+number, Float))
		before = apply(Boolean, "and", before, condition)
		query.Hypotheses = append(query.Hypotheses, apply(Boolean, "=>", before, Variable("path"+number, Boolean)))
	}

	return (&Solver{Path: "", Rlimit: settings.TestResourceLimit, open: nil, answers: nil}).Script(&query)
}

// TestAScriptGrowsWithItsPaths verifies that a condition of many assertions is written
// once when the script would be too long otherwise.
func TestAScriptGrowsWithItsPaths(test *testing.T) {
	test.Parallel()

	large := len(scriptOfPaths(settings.PathsOfAScript * twice))

	small := len(scriptOfPaths(settings.PathsOfAScript))
	if small > settings.LongestScriptWithoutNames || large > small*settings.LargestTestGrowthPerDoubling {
		test.Errorf("the script has %d characters, and with twice as many paths %d", small, large)
	}
}

// TestARepeatedPartIsWrittenOnce verifies that a script that is too long has every part once, also
// one that is too short for a definition of its own, and the name of an operation in full.
func TestARepeatedPartIsWrittenOnce(test *testing.T) {
	test.Parallel()

	repeated := And(
		IsInteger(Variable("firstNumberOfTheCondition", Float)),
		IsInteger(Variable("secondNumberOfTheCondition", Float)),
	)
	formulas := make([]Term, settings.ManyTestRows)

	for index := range formulas {
		formulas[index] = implies(repeated, Variable("path"+strconv.Itoa(index), Boolean))
	}

	script := strings.Join(writtenOnce(formulas), settings.Space)
	if count := strings.Count(script, roundingHead); count != twice {
		test.Errorf("the condition of two numbers is written with %d roundings: %s", count, script)
	}
}

// TestFormulasHaveALength verifies that a definition counts once, however many formulas name it.
func TestFormulasHaveALength(test *testing.T) {
	test.Parallel()

	long := apply(Boolean, strings.Repeat("operation", settings.LongestRepeatedText), Variable("one", Boolean))
	length := len(long.uses.all[settings.FirstElement].content.Text)
	formulas := slices.Repeat([]Term{long}, twice)

	if limit := length + twice*len(long.Text); AreLonger(formulas, limit) || !AreLonger(formulas, limit-singleTerm) {
		test.Errorf("the formulas are not %d characters long", limit)
	}
}

func expectSameSymbols(test *testing.T, made pair) {
	test.Helper()

	symbols, wanted := distinct(Symbols(made.term)), distinct(Symbols(term(made.plain, made.term.Sort)))
	slices.Sort(symbols)
	slices.Sort(wanted)

	if !slices.Equal(symbols, wanted) {
		test.Fatalf("the symbols are %v and not %v", symbols, wanted)
	}
}
