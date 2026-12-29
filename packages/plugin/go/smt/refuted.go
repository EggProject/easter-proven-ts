package smt

import (
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Refuted reports for each goal whether values were found with which all hypotheses of a
// query hold and the goal does not. z3 needs millions of steps to find such values, because
// it searches the single bits of every sum. Most goals that do not hold already fail for
// small numbers or at the ends of the ranges, so these are tried first, a fixed number of
// times and in a fixed order. A goal that is not refuted here can still be wrong.
func Refuted(query *Query, goals []Term) []bool {
	search := newEvidence(query, goals)
	known := search.stated(query.Hypotheses)
	refuted := make([]bool, len(goals))

	if known.impossible {
		return refuted
	}

	tries := newLocalSearch(search, choicesOf(known, query.Declarations), query.Hypotheses)
	asked := tries.conditions(goals)

	for range settings.RefutingTries + settings.RefutingTriesOfAHypothesis*len(query.Hypotheses) {
		if len(tries.failing) == settings.EmptyLength && tries.trial().refute(goals, refuted) {
			break
		}

		tries.next(&asked[tries.openGoal(refuted)])
	}

	return refuted
}

// localSearch looks for values with which all hypotheses hold. A step gives one constant
// of a hypothesis that does not hold another value, and is mostly taken back when it makes
// more of them fail: some of these steps stay, because values that depend on each other
// change only one after the other. A random choice alone does not find the values, because the hypotheses
// tie most constants to others: the counter after a round is the one before it plus 1.
type localSearch struct {
	random       *rand.Rand
	search       *evidence
	computations map[string]trialOperation
	choices      map[string]*choice
	// constants are the values of now.
	constants map[string]any
	// calculated are the constants that a hypothesis defines: they get no value of their own.
	calculated calculations
	// users are the positions of the hypotheses that mention a constant.
	users      map[string][]int
	hypotheses []triedCondition
	// failing are the positions of the hypotheses that do not hold, in their order.
	failing []int
}

// triedCondition is a condition with the constants that it mentions.
type triedCondition struct {
	text      string
	constants []string
}

func newLocalSearch(search *evidence, choices []choice, hypotheses []Term) *localSearch {
	result := &localSearch{
		//nolint:gosec // the same question tries the same values
		random: rand.New(rand.NewPCG(settings.Zero, settings.Zero)),
		search: search, computations: trialOperations(), choices: map[string]*choice{},
		constants: map[string]any{}, calculated: calculationsOf(search, hypotheses), users: map[string][]int{},
		hypotheses: nil, failing: nil,
	}

	for _, current := range result.guessed(choices) {
		result.choices[current.name] = current
		result.constants[current.name] = current.values[settings.FirstElement]
	}

	result.hypotheses = result.conditions(hypotheses)
	attempt := result.trial()

	for index := range result.hypotheses {
		for _, name := range result.hypotheses[index].constants {
			result.users[name] = append(result.users[name], index)
		}

		if !attempt.holds(&result.hypotheses[index]) {
			result.failing = append(result.failing, index)
		}
	}

	return result
}

func (current *localSearch) conditions(terms []Term) []triedCondition {
	result := make([]triedCondition, settings.EmptyLength, len(terms))

	for _, term := range terms {
		result = append(result, triedCondition{text: term.Text, constants: current.constantsOf(term)})
	}

	return result
}

// guessed are the choices of the constants that no hypothesis defines.
func (current *localSearch) guessed(choices []choice) []*choice {
	var result []*choice

	for index := range choices {
		if current.calculated[choices[index].name] == nil {
			result = append(result, &choices[index])
		}
	}

	return result
}

// constantsOf are the constants whose values decide a term, in the order of their names.
func (current *localSearch) constantsOf(term Term) []string {
	symbols := current.calculated.symbolsOf(term)
	constants := slices.DeleteFunc(symbols, func(symbol string) bool { return !current.isConstant(symbol) })
	slices.Sort(constants)

	return slices.Compact(constants)
}

// trial computes with the values of now.
func (current *localSearch) trial() *trial {
	return &trial{
		search:       current.search,
		computations: current.computations,
		constants:    current.constants,
		calculated:   current.calculated,
		values:       map[string]any{},
	}
}

// openGoal is one of the goals that are not refuted. A goal that holds must not keep the search
// from the others.
func (current *localSearch) openGoal(refuted []bool) int {
	index := current.random.IntN(len(refuted))
	for refuted[index] {
		index = (index + singleTerm) % len(refuted)
	}

	return index
}

// next tries one step, for which only the hypotheses with the changed constant are computed
// again. From values with which all hypotheses hold, every step is kept, because another
// part of the values can refute the goal.
func (current *localSearch) next(goal *triedCondition) {
	// One of so many steps that make more hypotheses fail stays.
	const keptWhenWorse = 6

	change := current.change(goal)
	if change == nil {
		return
	}

	before := current.constants[change.name]
	current.constants[change.name] = change.value

	attempt, users := current.trial(), current.users[change.name]
	failing := slices.DeleteFunc(slices.Clone(current.failing), func(index int) bool {
		_, isUser := slices.BinarySearch(users, index)

		return isUser
	})

	for _, index := range users {
		if !attempt.holds(&current.hypotheses[index]) {
			failing = append(failing, index)
		}
	}

	isWorse := len(failing) > len(current.failing) && len(current.failing) > settings.EmptyLength
	if isWorse && current.random.IntN(keptWhenWorse) != settings.FirstElement {
		current.constants[change.name] = before

		return
	}

	slices.Sort(failing)
	current.failing = failing
}

// changedConstant is a constant with its new value.
type changedConstant struct {
	value any
	name  string
}

// change is the next step, or nil when there is no constant to change.
func (current *localSearch) change(goal *triedCondition) *changedConstant {
	asked, wanted := goal, false
	if len(current.failing) > settings.EmptyLength {
		asked, wanted = &current.hypotheses[current.failing[current.random.IntN(len(current.failing))]], true
	}

	if current.isLucky() {
		if repaired := current.repair(asked.text, wanted); repaired != nil {
			return repaired
		}
	}

	if len(asked.constants) == settings.EmptyLength {
		return nil
	}

	name := asked.constants[current.random.IntN(len(asked.constants))]
	values := current.choices[name].values

	return &changedConstant{name: name, value: values[current.random.IntN(len(values))]}
}

func (current *localSearch) isLucky() bool {
	const coin = 2

	return current.random.IntN(coin) == settings.FirstElement
}

func (current *localSearch) isConstant(text string) bool { return current.choices[text] != nil }

// repair is a change after which a condition can have the wanted value, or nil. For a
// comparison with a constant it takes the value of the other side or the number next to it.
func (current *localSearch) repair(text string, wanted bool) *changedConstant {
	head, arguments := current.search.partsOf(text)

	switch head {
	case "":
		if current.isConstant(text) {
			return &changedConstant{name: text, value: wanted}
		}

		return nil
	case listNot:
		return current.repair(arguments[settings.FirstArgument], !wanted)
	case listAnd, listOr:
		return current.repairOne(arguments, wanted)
	case listChoice:
		return current.repair(current.trial().chosen(text), wanted)
	default:
		return current.repairComparison(arguments)
	}
}

// repairOne changes the first of some conditions that does not have the wanted value.
func (current *localSearch) repairOne(conditions []string, wanted bool) *changedConstant {
	index := slices.IndexFunc(conditions, func(text string) bool { return current.trial().value(text) != any(wanted) })
	if index < settings.FirstElement {
		return nil
	}

	return current.repair(conditions[index], wanted)
}

// repairComparison gives one side the value of the other one, or a neighbour of it.
func (current *localSearch) repairComparison(sides []string) *changedConstant {
	if len(sides) != singleTerm+singleTerm {
		return nil
	}

	left, right := current.trial().
		chosen(sides[settings.FirstArgument]),
		current.trial().
			chosen(sides[settings.SecondArgument])
	if !current.isConstant(left) || current.isConstant(right) && current.isRather(right, left) {
		left, right = right, left
	}

	if !current.isConstant(left) {
		return nil
	}

	return &changedConstant{name: left, value: current.near(current.trial().value(right))}
}

// isRather reports whether a constant is changed rather than another one: mostly the one
// that fewer hypotheses mention, because its change makes fewer of them fail.
func (current *localSearch) isRather(name, other string) bool {
	const sometimes = 6

	return (len(current.users[name]) < len(current.users[other])) !=
		(current.random.IntN(sometimes) == settings.FirstElement)
}

// near is a value, or for a number also one of those that are 1 away.
func (current *localSearch) near(value any) any {
	number, isNumber := value.(float64)

	switch {
	case !isNumber || current.isLucky():
		return value
	case current.isLucky():
		return number + singleTerm
	default:
		return number - singleTerm
	}
}

// choice are the values that are tried for a constant.
type choice struct {
	name   string
	values []any
}

// choicesOf are the values that the facts allow for each constant.
func choicesOf(known *facts, declarations []Declaration) []choice {
	const longText = 1000

	result := make([]choice, settings.EmptyLength, len(declarations))

	for _, declaration := range declarations {
		var values []any

		switch declaration.Sort {
		case Float:
			values = known.rangeOf(declaration.Name).samples()
		case String:
			values = []any{"", "a", "0", settings.Space, "ab", strings.Repeat(settings.Space, longText)}
		case Boolean:
			values = known.truthOf(declaration.Name).samples()
		default:
		}

		result = append(result, choice{name: declaration.Name, values: values})
	}

	return result
}

func (known truth) samples() []any {
	switch known {
	case holds:
		return []any{true}
	case fails:
		return []any{false}
	case open:
		return []any{true, false}
	default:
		return nil
	}
}

// samples are the numbers of a range that are tried: small ones, both ends and their
// neighbours, and the numbers where a sum no longer reaches the next one.
func (known numberRange) samples() []any {
	const half, two, three = 0.5, 2, 3

	numbers := slices.DeleteFunc([]float64{
		settings.Zero, singleTerm, two, three, -singleTerm, half, known.low, known.high, known.low + singleTerm,
		known.high - singleTerm, exactIntegerBound, -exactIntegerBound, math.MaxFloat64, -math.MaxFloat64,
	}, func(number float64) bool {
		return !known.contains(number) || known.isIntegral && !isWhole(number)
	})

	slices.Sort(numbers)

	if known.mayBeNaN {
		numbers = append(numbers, math.NaN())
	}

	result := make([]any, settings.EmptyLength, len(numbers))
	for _, number := range slices.Compact(numbers) {
		result = append(result, number)
	}

	return result
}

// trial computes terms for chosen values of the constants. A value is a float64, a string,
// a bool or an int, which is an integer of SMT-LIB2, and nil when it is not known.
type trial struct {
	search       *evidence
	computations map[string]trialOperation
	constants    map[string]any
	calculated   calculations
	values       map[string]any
}

// holds reports whether a condition holds. One whose value is not known does not.
func (attempt *trial) holds(condition *triedCondition) bool {
	return attempt.value(condition.text) == any(true)
}

// refute notes the goals that do not hold, and reports whether none is left.
func (attempt *trial) refute(goals []Term, refuted []bool) bool {
	for index, goal := range goals {
		refuted[index] = refuted[index] || attempt.value(goal.Text) == any(false)
	}

	return !slices.Contains(refuted, false)
}

func (attempt *trial) value(text string) any {
	if known, found := attempt.constants[text]; found {
		return known
	}

	if known, found := attempt.values[text]; found {
		return known
	}

	var result any

	if found := attempt.calculated[text]; found != nil {
		result = found.compute(attempt.valuesOf(found.terms))
	} else {
		result = attempt.read(text)
	}

	attempt.values[text] = result

	return result
}

// valuesOf are the values of some terms.
func (attempt *trial) valuesOf(terms []Term) []any {
	values := make([]any, settings.EmptyLength, len(terms))
	for index := range terms {
		values = append(values, attempt.value(terms[index].Text))
	}

	return values
}

// read is the value of a term that is no constant with a value.
func (attempt *trial) read(text string) any {
	head, arguments := attempt.search.partsOf(text)

	switch head {
	case "":
		return literalValue(text)
	case listChoice:
		return attempt.branch(arguments)
	case listAnd:
		return attempt.joined(arguments, true)
	case listOr:
		return attempt.joined(arguments, false)
	default:
		return attempt.computed(head, arguments)
	}
}

// literalValue is a constant of the language, or nil for one that the trial does not know.
func literalValue(text string) any {
	if text == settings.TrueText || text == settings.FalseText {
		return text == settings.TrueText
	}

	number, parseError := strconv.Atoi(text)
	if parseError == nil {
		return number
	}

	content, isText := strings.CutPrefix(text, `"`)
	content, isClosed := strings.CutSuffix(content, `"`)

	if isText && isClosed && !strings.ContainsAny(content, `"\`) {
		return content
	}

	return nil
}

// chosen is the branch that a choice takes, repeated, and otherwise the term itself.
func (attempt *trial) chosen(text string) string {
	for {
		head, arguments := attempt.search.partsOf(text)
		if head != listChoice {
			return text
		}

		text = arguments[secondBranch]
		if attempt.value(arguments[settings.FirstArgument]) == any(true) {
			text = arguments[firstBranch]
		}
	}
}

func (attempt *trial) branch(arguments []string) any {
	switch attempt.value(arguments[settings.FirstArgument]) {
	case true:
		return attempt.value(arguments[firstBranch])
	case false:
		return attempt.value(arguments[secondBranch])
	default:
		return nil
	}
}

// joined is a conjunction or a disjunction: neutral when all its parts are, and the other
// value when one part has it.
func (attempt *trial) joined(arguments []string, neutral any) any {
	result := neutral

	for _, argument := range arguments {
		value := attempt.value(argument)
		if value == nil {
			result = nil
		} else if value != neutral {
			return value
		}
	}

	return result
}

// computed is the result of an operation, or nil when an argument or the operation is not
// known.
func (attempt *trial) computed(head string, arguments []string) any {
	if operation := attempt.search.operations[head]; operation.stated > singleTerm && head != convertedInteger {
		return statedNumber(operation.compute(arguments, nil))
	}

	if isRoundingMode(arguments[settings.FirstArgument]) {
		head, arguments = withMode(head, arguments[settings.FirstArgument]), arguments[singleTerm:]
	}

	compute, found := attempt.computations[head]
	if !found {
		return nil
	}

	known := make([]any, settings.EmptyLength, len(arguments))

	for _, argument := range arguments {
		value := attempt.value(argument)
		if value == nil {
			return nil
		}

		known = append(known, value)
	}

	return compute(known)
}

func isRoundingMode(text string) bool {
	return slices.Contains([]string{roundToNearest, roundToZero, roundDown, roundUp}, text)
}

// statedNumber is the number of a range that has only one.
func statedNumber(stated numberRange) any {
	switch {
	case stated.kinds() == unordered:
		return math.NaN()
	case stated.low == stated.high:
		return stated.low
	default:
		return nil
	}
}
