package smt_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// The names of the constants and of the relation of the Horn tests.
const (
	seenName      = "seen"
	lastName      = "last"
	elementName   = "element"
	invariantName = "Invariant"
	seenNextName  = "seenNext"
	lastNextName  = "lastNext"
	indexName     = "index"
	lengthName    = "length"
	knownName     = "lastIsPositiveOrZero"
	knownNextName = "lastNextIsPositiveOrZero"
	negativeOne   = -1
	zeroNumber    = 0
	// The clauses of abstractLoop: the start, one iteration and the query.
	startClause = 0
	stepClause  = 1
	queryClause = 2
	// The position of the constraint of seenNext in the step clause.
	seenNextConstraint = 1
	// The conjuncts of the condition of TestConjunctsAndRelax.
	comparisonConjunct = 1
	equalityConjunct   = 2
	firstRelation      = 0
	firstPremise       = 0
)

// positiveOrZero is Number.isFinite(value) && value >= 0.
func positiveOrZero(value smt.Term) smt.Term {
	return smt.And(smt.IsFinite(value), smt.Compare(settings.GreaterOrEqual, value, smt.Number(zeroNumber)))
}

func booleanVariable(name string) smt.Term { return smt.Variable(name, smt.Boolean) }

func floatVariable(name string) smt.Term { return smt.Variable(name, smt.Float) }

// abstractLoop is the loop
//
//	let seen = false; let last = -1;
//	for (const element of values) { if (PositiveOrZeroNumber(element)) { seen = true; last = element; } }
//
// with the property seen => PositiveOrZeroNumber(last), over the predicate
// abstraction the prover builds: the relation holds the boolean state and the
// truth of the predicate PositiveOrZeroNumber(last), never the number itself.
func abstractLoop() *smt.HornQuery {
	seen, last, element := booleanVariable(seenName), floatVariable(lastName), floatVariable(elementName)
	seenNext, lastNext := booleanVariable(seenNextName), floatVariable(lastNextName)
	known, knownNext := booleanVariable(knownName), booleanVariable(knownNextName)
	invariant := func(arguments ...smt.Term) smt.Application {
		return smt.Application{Relation: invariantName, Arguments: arguments}
	}
	taken := positiveOrZero(element)

	return &smt.HornQuery{
		Declarations: []smt.Declaration{
			{Name: seenName, Sort: smt.Boolean},
			{Name: lastName, Sort: smt.Float},
			{Name: elementName, Sort: smt.Float},
			{Name: seenNextName, Sort: smt.Boolean},
			{Name: lastNextName, Sort: smt.Float},
			{Name: knownName, Sort: smt.Boolean},
			{Name: knownNextName, Sort: smt.Boolean},
		},
		Relations: []smt.Relation{{Name: invariantName, Sorts: []smt.Sort{smt.Boolean, smt.Boolean}}},
		Clauses: []smt.Clause{
			{
				Premises: nil,
				Constraints: []smt.Term{
					smt.Not(seen), smt.Equal(last, smt.Number(negativeOne)), smt.Equal(known, positiveOrZero(last)),
				},
				Head: &smt.Application{Relation: invariantName, Arguments: []smt.Term{seen, known}},
			},
			{
				Premises: []smt.Application{invariant(seen, known)},
				Constraints: []smt.Term{
					smt.Equal(known, positiveOrZero(last)),
					smt.Equal(seenNext, smt.IfThenElse(taken, smt.BooleanLiteral(true), seen)),
					smt.Equal(lastNext, smt.IfThenElse(taken, element, last)),
					smt.Equal(knownNext, positiveOrZero(lastNext)),
				},
				Head: &smt.Application{Relation: invariantName, Arguments: []smt.Term{seenNext, knownNext}},
			},
			{
				Premises:    []smt.Application{invariant(seen, known)},
				Constraints: []smt.Term{smt.Equal(known, positiveOrZero(last)), seen, smt.Not(positiveOrZero(last))},
				Head:        nil,
			},
		},
	}
}

func checkHorn(test *testing.T, solver *smt.Solver, query *smt.HornQuery) smt.Result {
	test.Helper()

	result, checkError := solver.CheckHorn(query)
	if checkError != nil {
		test.Fatal(checkError)
	}

	return result
}

// TestHornScriptQuantifiesEachClause pins the CHC encoding: Spacer is the
// engine, the seeds are pinned, a character is a code unit, the relation is
// declared with declare-fun, each clause is universally closed over exactly the
// constants it mentions, in declaration order, and a query clause implies false.
func TestHornScriptQuantifiesEachClause(test *testing.T) {
	test.Parallel()

	script := (&smt.Solver{Path: "", Rlimit: settings.HornTestResourceLimit}).HornScript(abstractLoop())

	for _, want := range []string{
		"(set-option :fp.engine spacer)\n",
		"(set-option :rlimit 50000000)\n",
		"(set-option :fp.spacer.random_seed 0)\n",
		settings.StringEncodingOption,
		"(declare-fun Invariant (" + smt.Boolean.SMT() + settings.Space + smt.Boolean.SMT() + ") Bool)\n",
		"(assert (forall ((seen Bool) (last (_ FloatingPoint 11 53)) (lastIsPositiveOrZero Bool)) " +
			"(=> (and (not seen) (= last (fp #b1 #b01111111111 " +
			"#b0000000000000000000000000000000000000000000000000000))",
		"(Invariant seenNext lastNextIsPositiveOrZero))))\n",
		" false)))\n",
		"(check-sat)\n(get-info :reason-unknown)\n",
	} {
		if !strings.Contains(script, want) {
			test.Errorf("the script does not contain %q:\n%s", want, script)
		}
	}

	if strings.Contains(script, "declare-const") {
		test.Errorf("a Horn script quantifies its constants instead of declaring them:\n%s", script)
	}
}

// TestSpacerFindsAnImplicationOverPredicates shows why the prover gives
// Spacer the predicate abstraction: over the truth of
// PositiveOrZeroNumber(last) and the boolean seen, Spacer finds the invariant
// seen => PositiveOrZeroNumber(last), which no conjunction of the candidates
// (Houdini) expresses.
func TestSpacerFindsAnImplicationOverPredicates(test *testing.T) {
	test.Parallel()

	result := checkHorn(
		test,
		&smt.Solver{Path: newSolver(test).Path, Rlimit: settings.HornTestResourceLimit},
		abstractLoop(),
	)
	if result.Status != smt.Proved {
		test.Fatalf("want an invariant (sat), got %+v", result)
	}
}

// TestSpacerReportsAReachableQuery checks that unsat, a derivation of false,
// is not a proof: without the guard, seen can be true while last is -1.
func TestSpacerReportsAReachableQuery(test *testing.T) {
	test.Parallel()

	query := abstractLoop()
	query.Clauses[stepClause].Constraints[seenNextConstraint] = smt.Equal(
		booleanVariable(seenNextName), smt.BooleanLiteral(true),
	)

	result := checkHorn(test, &smt.Solver{Path: newSolver(test).Path, Rlimit: settings.HornTestResourceLimit}, query)
	if result.Status != smt.Disproved {
		test.Fatalf("want a derivation of false (unsat), got %+v", result)
	}
}

// TestSpacerAnswersUnknownOverFloatingPointState documents why the relation
// never takes a number: with the number last itself as an argument, the
// pinned z3 answers unknown within the resource limit.
func TestSpacerAnswersUnknownOverFloatingPointState(test *testing.T) {
	test.Parallel()

	seen, last := booleanVariable(seenName), floatVariable(lastName)
	query := abstractLoop()
	query.Relations[firstRelation].Sorts = []smt.Sort{smt.Boolean, smt.Float}
	query.Clauses[startClause].Head.Arguments = []smt.Term{seen, last}
	query.Clauses[stepClause].Premises[firstPremise].Arguments = []smt.Term{seen, last}
	query.Clauses[stepClause].Head.Arguments = []smt.Term{booleanVariable(seenNextName), floatVariable(lastNextName)}
	query.Clauses[queryClause].Premises[firstPremise].Arguments = []smt.Term{seen, last}

	result := checkHorn(
		test,
		&smt.Solver{Path: newSolver(test).Path, Rlimit: settings.FloatingHornTestResourceLimit},
		query,
	)
	if result.Status != smt.Unknown {
		test.Fatalf("want unknown over Float64 state, got %+v", result)
	}
}

// TestSubstituteReplacesWholeSymbolsOutsideStrings checks that substitution
// replaces a constant as a whole symbol and leaves string literals alone.
func TestSubstituteReplacesWholeSymbolsOutsideStrings(test *testing.T) {
	test.Parallel()

	term := smt.And(
		smt.Equal(smt.Variable("variable1", smt.String), smt.StringLiteral("variable1 (variable12)")),
		smt.Not(smt.Variable("variable12", smt.Boolean)),
	)
	replaced := smt.Substitute(term, map[string]smt.Term{"variable1": smt.Variable("variable7", smt.String)})

	want := `(and (= variable7 "variable1 (variable12)") (not variable12))`
	if replaced.Text != want {
		test.Errorf("got %s, want %s", replaced.Text, want)
	}

	symbols := smt.Symbols(term)
	if strings.Join(symbols, " ") != "and = variable1 not variable12" {
		test.Errorf("symbols outside string literals: got %v", symbols)
	}
}

// TestConjunctsAndRelax checks the splitting and relaxing of loop
// conditions that give loop invariant candidates.
func TestConjunctsAndRelax(test *testing.T) {
	test.Parallel()

	index, length := floatVariable(indexName), floatVariable(lengthName)
	condition := smt.And(smt.Not(smt.BooleanLiteral(false)), smt.And(
		smt.Compare(settings.LessThan, index, length),
		smt.Equal(smt.StringLiteral("a (b"), smt.Variable("text", smt.String)),
	))

	conjuncts := smt.Conjuncts(condition)

	texts := make([]string, settings.EmptyLength, len(conjuncts))
	for _, conjunct := range conjuncts {
		texts = append(texts, conjunct.Text)
	}

	if strings.Join(texts, " | ") != `(not false) | (fp.lt index length) | (= "a (b" text)` {
		test.Errorf("conjuncts: got %v", texts)
	}

	relaxed, found := smt.Relax(conjuncts[comparisonConjunct])
	if !found || relaxed.Text != "(fp.leq index length)" {
		test.Errorf("relaxed: got %v %v", relaxed.Text, found)
	}

	if _, found := smt.Relax(conjuncts[equalityConjunct]); found {
		test.Errorf("an equality of strings is not relaxed")
	}
}

// longSum is a number whose text is so long that every formula has a name in place of it.
func longSum(first string) smt.Term {
	added := floatVariable("added")

	sum := smt.Arithmetic("+", floatVariable(first), added)
	for strings.HasPrefix(sum.Text, settings.OpenParenthesis) {
		sum = smt.Arithmetic("+", sum, added)
	}

	return sum
}

// TestLongFormulasShowTheirParts checks that what a formula requires, negates and calculates
// is found, with its constants, where its parts have names in place of their texts.
func TestLongFormulasShowTheirParts(test *testing.T) {
	test.Parallel()

	below := smt.Compare(settings.LessThan, longSum(indexName), longSum(lengthName))
	first, second := smt.Variable("first", smt.Boolean), smt.Variable("second", smt.Boolean)
	isLong := func(index string) smt.Term { return smt.Compare(settings.LessThan, longSum(index), longSum("limit")) }
	merged := smt.IfThenElse(
		smt.And(first, isLong("one")), smt.And(below, isLong("two")), smt.And(isLong("three"), below))

	required := smt.Required(merged)
	found := slices.IndexFunc(required, func(term smt.Term) bool { return term.Text == below.Text })

	if found < settings.FirstElement {
		test.Fatal("what both paths require is not found")
	}

	if !slices.Contains(smt.Symbols(required[found]), lengthName) {
		test.Error("the constants of what both paths require are lost")
	}

	if !smt.HasPart(smt.And(second, merged), []string{"fp.lt"}) {
		test.Error("a comparison inside of a named part is not found")
	}

	if smt.HasPart(merged, []string{"str."}) {
		test.Error("a part is found that the formula does not have")
	}

	if affirmed := smt.Affirmed(smt.Not(smt.Not(below))); affirmed.Text != below.Text {
		test.Errorf("affirmed: got %v, want %v", affirmed.Text, below.Text)
	}
}

// TestRequiredFollowsTheProgram checks that the work for what many branches behind each other
// require does not double with each of them.
func TestRequiredFollowsTheProgram(test *testing.T) {
	test.Parallel()

	const branches = 60

	path := smt.Compare(settings.LessThan, floatVariable(indexName), floatVariable(lengthName))
	start := path

	for branch := range branches {
		name := strconv.Itoa(branch)
		condition := smt.Variable("condition"+name, smt.Boolean)
		path = smt.IfThenElse(condition, smt.And(path, condition), smt.And(path, smt.Not(condition)))
	}

	if !slices.ContainsFunc(smt.Required(path), func(term smt.Term) bool { return term.Text == start.Text }) {
		test.Error("the condition in front of the branches is not found")
	}
}

// TestRequired checks that what both paths of an if-then-else require is found, and that
// nothing is that only one of them says.
func TestRequired(test *testing.T) {
	test.Parallel()

	below := smt.Compare(settings.LessThan, floatVariable(indexName), floatVariable(lengthName))
	first, second := smt.Variable("first", smt.Boolean), smt.Variable("second", smt.Boolean)
	merged := smt.IfThenElse(first, smt.And(below, second), smt.And(smt.Not(second), below))

	required := smt.Required(smt.And(first, merged))

	texts := make([]string, settings.EmptyLength, len(required))
	for _, term := range required {
		texts = append(texts, term.Text)
	}

	if expected := []string{first.Text, merged.Text, below.Text}; !slices.Equal(texts, expected) {
		test.Errorf("required: got %v, want %v", texts, expected)
	}
}
