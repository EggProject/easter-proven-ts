package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A list that only variables hold is a part of no object, so nothing that goes into it can close a cycle
// through it. The variables of the caller and of the functions that get the list can all fill it, in any
// order: only what they put into it has to have no cycle itself.

// variableList are the variables that hold one list.
type variableList struct {
	found   *structures
	symbols map[*shimast.Symbol]bool
	// lent are the parameters that got the list from one of the variables. What other calls give them are
	// other lists.
	lent    map[*shimast.Symbol]bool
	waiting []*shimast.Symbol
	// growths are the places that put values into the list.
	growths []*shimast.Node
	// isKnown says that nothing but the variables holds the list.
	isKnown bool
}

// heldByVariables are the variables that hold the list of one of them, or nil when something else can hold
// it too.
func (found *structures) heldByVariables(symbol *shimast.Symbol) *variableList {
	if known, isKnown := found.shared[symbol]; isKnown {
		return known
	}

	list := &variableList{
		found: found, symbols: map[*shimast.Symbol]bool{}, lent: map[*shimast.Symbol]bool{}, waiting: nil,
		growths: nil, isKnown: true,
	}
	list.add(symbol)

	for len(list.waiting) > settings.EmptyLength && list.isKnown {
		next := list.waiting[settings.FirstElement]
		list.waiting = list.waiting[singleMember:]
		list.follow(next)
	}

	if !list.isKnown {
		list = nil
	}

	found.shared[symbol] = list

	return list
}

func (list *variableList) add(symbol *shimast.Symbol) {
	switch {
	case !isDeclaredOnce(symbol) || outerFunction(symbol.ValueDeclaration()) == nil ||
		list.found.getsOtherValues(symbol):
		list.isKnown = false
	case !list.symbols[symbol]:
		list.symbols[symbol] = true
		list.waiting = append(list.waiting, symbol)
	default:
	}
}

// follow judges where a variable has its list from, and every use of the variable.
func (list *variableList) follow(symbol *shimast.Symbol) {
	declaration := symbol.ValueDeclaration()

	switch {
	case !list.found.isListOfObjects(declaration.Name()):
		list.isKnown = false
	case declaration.Kind == shimast.KindVariableDeclaration && isBlockVariable(declaration) &&
		declaration.Initializer() != nil:
		list.madeBy(declaration.Initializer())
	case declaration.Kind == shimast.KindParameter:
		list.givenTo(declaration)
	default:
		list.isKnown = false
	}

	places, isKnown := list.found.analyzer.placesNaming(symbol)
	list.isKnown = list.isKnown && isKnown

	for _, mention := range usesAmong(places) {
		if list.isKnown {
			list.used(mention)
		}
	}
}

// isListOfObjects reports whether a name stands for a list whose elements are no lists.
func (found *structures) isListOfObjects(name *shimast.Node) bool {
	return name.Kind == shimast.KindIdentifier &&
		found.analyzer.isAlwaysList(found.analyzer.checker.GetTypeAtLocation(name)) &&
		!found.newListSearch(false).holdsLists(name)
}

// madeBy follows the value from which a variable has its list: a new list, or that of another variable.
func (list *variableList) madeBy(value *shimast.Node) {
	switch {
	case value.Kind == shimast.KindCallExpression && list.found.analyzer.accumulatesNew(value):
		list.add(parametersOf(skipOuter(value.Arguments()[settings.FirstArgument]))[settings.FirstElement].Symbol())
	case list.found.analyzer.makesValue(value):
	case value.Kind == shimast.KindIdentifier:
		list.add(list.found.analyzer.valueSymbol(value))
	default:
		list.isKnown = false
	}
}

// givenTo follows what every call gives to a parameter.
func (list *variableList) givenTo(parameter *shimast.Node) {
	switch {
	case takesOtherValues(parameter) || parameter.ModifierFlags() != noFlags || mentionsArguments(parameter.Parent):
		list.isKnown = false
	case list.lent[parameter.Symbol()] || list.found.analyzer.isAccumulated(parameter.Name()):
	case list.found.isVisible(parameter.Parent):
		list.isKnown = false
	default:
		list.givenByCalls(parameter)
	}
}

func (list *variableList) givenByCalls(parameter *shimast.Node) {
	for _, run := range list.found.edges.callersOf(codeWith(parameter)) {
		argument := list.found.argumentOf(run, parameter)
		if !run.direct || argument.value == nil {
			list.isKnown = false

			return
		}

		list.madeBy(argument.value)
	}
}

// used judges one use of a variable: it only looks at the list, puts something into it, or gives it to
// another variable.
func (list *variableList) used(mention *shimast.Node) {
	if growth := list.found.growthBy(mention); growth != nil {
		list.growths = append(list.growths, growth)
		list.isKnown = !isMethodCall(growth, fillMethod)

		return
	}

	if isWriteTarget(mention) || mention.Parent.Kind == shimast.KindShorthandPropertyAssignment {
		list.isKnown = false

		return
	}

	if list.found.onlyLooksAt(mention) {
		return
	}

	if list.found.analyzer.isAccumulated(mention) {
		list.accumulated(withOuter(mention))

		return
	}

	switch parent := mention.Parent; {
	case parent.Kind == shimast.KindVariableDeclaration:
		list.add(parent.Symbol())
	case parent.Kind == shimast.KindCallExpression && parent.Expression() != mention:
		list.handed(mention, parent)
	default:
		list.isKnown = false
	}
}

// accumulated follows the list that a callback of reduce gives back to what gets the result of the call.
func (list *variableList) accumulated(result *shimast.Node) {
	callback := outerFunction(result)
	if !slices.Contains(resultsIn(callback), result) {
		list.isKnown = false

		return
	}

	call := withOuter(withOuter(callback).Parent)
	if call.Parent.Kind == shimast.KindVariableDeclaration && call.Parent.Name().Kind == shimast.KindIdentifier {
		list.add(call.Parent.Symbol())
	} else if !list.found.onlyLooksAt(call) {
		list.isKnown = false
	}
}

// handed follows the list into the parameters of the functions that a call runs.
func (list *variableList) handed(mention, call *shimast.Node) {
	runs := list.found.edges.runsAt(call)
	list.isKnown = areKnown(runs)

	for _, run := range runs {
		parameter := list.found.analyzer.parameterGiven(call, run.code, mention)
		if !list.isKnown || parameter == nil || parameter.Name().Kind != shimast.KindIdentifier {
			list.isKnown = false

			return
		}

		if !list.symbols[parameter.Symbol()] {
			list.lent[parameter.Symbol()] = true
		}

		list.add(parameter.Symbol())
	}
}

// keptIn is the variable of the list into which a call such as batches.push(batch) puts another list, or
// nil. Whoever gets the inner list again reads it from the outer one.
func (found *structures) keptIn(list, call *shimast.Node) *shimast.Symbol {
	if !isMethodCall(call, pushMethod) && !isMethodCall(call, unshiftMethod) ||
		!slices.Contains(call.Arguments(), withOuter(list)) {
		return nil
	}

	outer := skipOuter(skipOuter(call.Expression()).Expression())
	if !found.isPlainArray(outer) {
		return nil
	}

	symbol := found.analyzer.namedVariable(outer)
	if !isDeclaredOnce(symbol) || found.getsOtherValues(symbol) || !found.isMadeAt(symbol.ValueDeclaration()) {
		return nil
	}

	return symbol
}

// isMadeAt reports whether a declaration gives a variable a new value.
func (found *structures) isMadeAt(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindVariableDeclaration && isBlockVariable(declaration) &&
		declaration.Initializer() != nil && found.analyzer.makesValue(declaration.Initializer())
}

// keeper follows the uses of a list that holds the one which the search follows. It may get further
// elements, because only the inner list may not change.
func (search *listSearch) keeper(call *shimast.Node, outer *shimast.Symbol) {
	place := skipOuter(skipOuter(call.Expression()).Expression())

	places, isKnown := search.placesOfKeeper(outer)
	if !isKnown || search.staysInPlace {
		search.stop(place, changesPartList)

		return
	}

	if search.keepers[outer] {
		return
	}

	search.keepers[outer] = true

	for _, mention := range usesAmong(places) {
		growth := search.found.growthBy(mention)
		if growth == nil || isMethodCall(growth, fillMethod) {
			search.use(mention)
		}
	}
}

// placesOfKeeper are the places that name a variable, and false when something else can have its value.
func (search *listSearch) placesOfKeeper(outer *shimast.Symbol) ([]*shimast.Node, bool) {
	declaration := outer.ValueDeclaration()
	places, isKnown := search.found.analyzer.placesNaming(outer)

	return places, isKnown && isDeclaredOnce(outer) &&
		(outerFunction(declaration) != nil || !search.found.changesModule(declaration.Name(), outer, nil))
}
