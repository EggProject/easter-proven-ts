package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A recursion that changes its way only once has no number that falls: again in
// again ? read(name, false) : fail(name), or the type of a value that is made a text or a list first.
// But it has a truth value that falls, as false is smaller than true
// (https://web.mit.edu/6.S057/fall26/classes/12-termination-2/class12.dfy): whether the parameter is one
// of the values with which the call is reached. These truth values stand beside the sizes of the
// parameters in the size-change principle of Lee, Jones and Ben-Amram, which holds for every order
// without an endless way down
// (https://khoury.northeastern.edu/~pete/courses/Formal-methods/2008-Fall/readings/lee01sizechange.pdf).
// For one parameter they decide every circle: when no call can follow on itself, one of the calls that
// come again and again is reached with values that none of the others gives.

// endsByStates decides the size-change principle for the truth values beside the sizes of some changes,
// which stand in the order of the calls.
func endsByStates(given [][]stateChange, changesOf func() []*sizeChange) bool {
	numbers := &stateNumbers{reached: reachedValues(slices.Concat(given...)), known: map[stateSize]int{}}
	if len(numbers.reached) == settings.EmptyLength {
		return false
	}

	changes := changesOf()

	for index, states := range given {
		for _, state := range states {
			numbers.addArcs(changes[index], &state)
		}
	}

	return alwaysFalls(changes)
}

// statesOf are the changes of the parameters at each of some calls. After each call that is reported the
// rest of a recursion is proven again, so what a call does is found once for the whole program.
func (found *structures) statesOf(runs []graphRun) [][]stateChange {
	given := make([][]stateChange, len(runs))
	for index, run := range runs {
		states, isKnown := found.states[run]
		if !isKnown {
			states = found.statesGiven(run)
			found.states[run] = states
		}

		given[index] = states
	}

	return given
}

// stateNumbers gives each truth value a number of its own beside those of the sizes.
type stateNumbers struct {
	known map[stateSize]int
	// reached are the sets of values that are asked for.
	reached []testedValues
}

// addArcs adds what a call does with the truth values of two parameters.
func (numbers *stateNumbers) addArcs(change *sizeChange, state *stateChange) {
	for index, values := range numbers.reached {
		if relation := state.relation(values); relation != unrelatedSizes {
			arc := changeArc{
				from: numbers.of(stateSize{parameter: state.from, values: index}),
				into: numbers.of(stateSize{parameter: state.into, values: index}),
			}
			change.arcs[arc] = relation == fallingSize
		}
	}
}

func (numbers *stateNumbers) of(size stateSize) int {
	if _, isKnown := numbers.known[size]; !isKnown {
		// The sizes of the parameters have the numbers from 0 upwards.
		numbers.known[size] = -len(numbers.known) - singleMember
	}

	return numbers.known[size]
}

// stateSize is the question whether a parameter is one of some values, which are named by their number.
type stateSize struct {
	parameter *shimast.Symbol
	values    int
}

// reachedValues are the sets of values with which a call is reached that gives none of them on.
func reachedValues(states []stateChange) []testedValues {
	var reached []testedValues

	for _, state := range states {
		if state.relation(state.before) == fallingSize && !slices.ContainsFunc(reached, state.before.equals) {
			reached = append(reached, state.before)
		}
	}

	return reached
}

// stateChange says what a parameter can be where a call stands, and what a parameter of the called
// function gets there.
type stateChange struct {
	from, into    *shimast.Symbol
	before, after testedValues
	// isSame says that the call gives the value itself on.
	isSame bool
}

// relation is what the call does with the truth value of being one of some values.
func (state *stateChange) relation(values testedValues) sizeRelation {
	isOneBefore := !state.before.isNothing() && state.before.and(values.others()).isNothing()
	isNoneBehind := state.after.and(values).isNothing()

	switch {
	case state.isSame:
		return equalOrFallingSize
	case isOneBefore && isNoneBehind:
		return fallingSize
	case isOneBefore || isNoneBehind:
		return equalOrFallingSize
	default:
		return unrelatedSizes
	}
}

// statesGiven are the changes of the parameters at a call.
func (found *structures) statesGiven(run graphRun) []stateChange {
	search := found.newStateSearch(run)

	switch {
	case found.callsInside(run):
		return search.captured()
	case !run.direct || found.makesList(run):
		return nil
	}

	var states []stateChange

	for _, parameter := range parametersOf(run.code) {
		given, isKnown := search.givenTo(run, parameter)
		if !isKnown {
			continue
		}

		for own, before := range search.own {
			states = append(states, stateChange{
				from: own, into: parameter.Symbol(), before: before, after: given.kinds, isSame: given.parameter == own,
			})
		}
	}

	return states
}

// callsInside reports whether a call runs a function that is written in it, for a method that calls it
// at once: what the function reads of the function around it belongs to the call that made it.
func (found *structures) callsInside(run graphRun) bool {
	return isFunctionExpression(run.code) && !run.direct && outerFunction(run.code) == bodyOwner(run.from) &&
		isInside(run.code, run.site) && found.runsAtItsPlace(run.code)
}

// stateSearch knows what the parameters of a function can be at one place of it.
type stateSearch struct {
	found *structures
	site  *shimast.Node
	// own are the parameters that nothing writes, also those of the functions around it that call it at
	// its place. Behind a test of one of them its answer holds for good.
	own map[*shimast.Symbol]testedValues
	// steps are the questions that are left: a constant can name another one twice.
	steps int
}

func (found *structures) newStateSearch(run graphRun) *stateSearch {
	search := &stateSearch{
		found: found, site: run.site, steps: settings.StateQuestionLimit, own: map[*shimast.Symbol]testedValues{},
	}

	function := bodyOwner(run.from)
	search.addParameters(function)

	for function != nil && outerFunction(function) != nil && found.runsAtItsPlace(function) {
		function = outerFunction(function)
		search.addParameters(function)
	}

	search.addConditions(function)

	return search
}

// addConditions takes over what the conditions around the place and in front of it say, up to a function.
func (search *stateSearch) addConditions(function *shimast.Node) {
	for child := search.site; child.Parent != nil && child != function; child = child.Parent {
		if child.Kind == shimast.KindFunctionDeclaration {
			// The function can be called in front of the conditions around it.
			return
		}

		search.around(child.Parent, child)
	}
}

// addParameters adds the parameters of a function that nothing writes. Each call checks their types.
func (search *stateSearch) addParameters(function *shimast.Node) {
	if function == nil || !shimast.IsFunctionLike(function) || mentionsArguments(function) {
		return
	}

	for _, parameter := range function.Parameters() {
		if search.found.isChecked(parameter.Symbol()) {
			search.own[parameter.Symbol()] = search.found.valuesOfSymbol(parameter.Symbol())
		}
	}
}

// captured are the changes at a call of a function that is written in it: it reads the same values.
func (search *stateSearch) captured() []stateChange {
	states := make([]stateChange, settings.EmptyLength, len(search.own))

	for own, values := range search.own {
		states = append(states, stateChange{from: own, into: own, before: values, after: values, isSame: true})
	}

	return states
}

// givenState is what a parameter gets.
type givenState struct {
	// parameter is the parameter of the calling function that a call gives on, or nil.
	parameter *shimast.Symbol
	kinds     testedValues
}

// givenTo is what a call gives to a parameter. A parameter with a default value never is undefined.
func (search *stateSearch) givenTo(run graphRun, parameter *shimast.Node) (givenState, bool) {
	argument := search.found.argumentOf(run, parameter)
	if parameter.Name().Kind != shimast.KindIdentifier || !argument.isKnown ||
		search.found.getsOtherValues(parameter.Symbol()) {
		return givenState{parameter: nil, kinds: everyValue()}, false
	}

	given := givenState{parameter: nil, kinds: onlyKinds(undefinedKind)}
	if argument.value != nil {
		given = givenState{parameter: search.ownNamed(argument.value), kinds: search.of(argument.value)}
	}

	if parameter.Initializer() != nil && given.kinds.kinds&undefinedKind != noKind {
		// The value stands in another function, where the names of the parameters say something else.
		inside := &stateSearch{
			found: search.found, site: search.site, steps: settings.StateQuestionLimit,
			own: map[*shimast.Symbol]testedValues{},
		}
		given.parameter = nil
		given.kinds = given.kinds.and(onlyKinds(undefinedKind).others()).or(inside.of(parameter.Initializer()))
	}

	return given, true
}

// ownNamed is the parameter that an expression names, or nil.
func (search *stateSearch) ownNamed(expression *shimast.Node) *shimast.Symbol {
	for own := range search.own {
		if search.names(own, expression) {
			return own
		}
	}

	return nil
}
