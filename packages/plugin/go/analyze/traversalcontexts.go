package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The code of a function does with a list what its parameters say, so the answer about one call
// is none about a call that gives other values. growthSearch keeps the answers by the function
// and by what the parameters stand for (https://arxiv.org/pdf/1403.3996).

// contextLimit is the number of calls with different values for which the code of one function is
// searched. Behind it the parameters can stand for every value.
const contextLimit = 8

// contextArgument is what a parameter stands for in one call.
type contextArgument struct {
	// value is the expression of the argument, or nil when it is not known or a primitive value
	// without a name.
	value *shimast.Node
	// context is the number of the call in whose code the expression names a parameter, or 0.
	context int
	// isLater says that the value is one of a later call (isOfLaterCall).
	isLater bool
}

// parameterMeaning is what one parameter stands for in the code of a called function: an argument, or
// nil when it can stand for every value, and whether that is a value of a later call.
type parameterMeaning struct {
	parameter *shimast.Symbol
	argument  *shimast.Node
	isLater   bool
}

// lend gives the parameters of a called function their meaning, and returns what they stood for before.
// Only what changes is written down, as the trail of Prolog does it
// (https://arxiv.org/abs/cs/0601003): a copy of all parameters at every call made the
// work grow with the square of the depth of the calls.
func (growth *growthSearch) lend(meanings []parameterMeaning) []parameterMeaning {
	before := make([]parameterMeaning, settings.EmptyLength, len(meanings))

	for _, meaning := range meanings {
		symbol := meaning.parameter
		before = append(before, parameterMeaning{
			parameter: symbol, argument: growth.lent[symbol], isLater: growth.laterValues[symbol],
		})
		growth.mean(meaning)
	}

	slices.Reverse(before)

	return before
}

// mean writes down what one parameter stands for.
func (growth *growthSearch) mean(meaning parameterMeaning) {
	if meaning.argument == nil {
		delete(growth.lent, meaning.parameter)
	} else {
		growth.lent[meaning.parameter] = meaning.argument
	}

	if meaning.isLater {
		growth.laterValues[meaning.parameter] = true
	} else {
		delete(growth.laterValues, meaning.parameter)
	}
}

// inFunction searches the code of a function that is called, with its parameters
// standing for the arguments.
func (growth *growthSearch) inFunction(call, function *shimast.Node) {
	if growth.running[function] && growth.analyzer.structures.keepsList(growth.held) {
		return
	}

	meanings, arguments := growth.lentTo(call, function)

	growth.inContext(function, meanings, arguments, func() {
		wasLater := growth.isLaterCall
		growth.isLaterCall = wasLater || growth.isAroundTraversal(function)

		defer func() { growth.isLaterCall = wasLater }()

		if function.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags {
			growth.inSettled(call)
		}

		growth.inParameters(function)
		growth.inCode(function.Body())
	})
}

// inHidden searches the code of a function that runs because a value has it. Its parameters can
// stand for every value. An earlier call can have made this function: a variable that such code
// names from outside is then the one of the earlier call, and its list can be the one that is
// read now.
func (growth *growthSearch) inHidden(function *shimast.Node, search func()) {
	wasHidden := growth.isHidden
	growth.isHidden = true

	var meanings []parameterMeaning

	if shimast.IsFunctionLike(function) {
		for _, parameter := range function.Parameters() {
			symbol := parameter.Symbol()
			meanings = append(meanings, parameterMeaning{
				parameter: symbol, argument: nil, isLater: growth.laterValues[symbol],
			})
		}
	}

	growth.inContext(function, meanings, nil, search)

	growth.isHidden = wasHidden
}

// inContext searches the code of a function for one meaning of its parameters, once.
func (growth *growthSearch) inContext(
	function *shimast.Node, meanings []parameterMeaning, arguments []contextArgument, search func(),
) {
	if !growth.entersWith(function, arguments) {
		return
	}

	before, context, wasRunning := growth.lend(meanings), growth.context, growth.running[function]
	growth.contexts++
	growth.context, growth.running[function] = growth.contexts, true

	search()

	growth.context, growth.running[function] = context, wasRunning
	growth.lend(before)
}

// enters reports whether the code of a class still has to be searched, and records that it was.
func (growth *growthSearch) enters(class *shimast.Node) bool {
	return growth.entersWith(class, nil)
}

// entersWith reports whether code still has to be searched for some arguments, and records that
// it was. Arguments that are all unknown are the same as none.
func (growth *growthSearch) entersWith(code *shimast.Node, arguments []contextArgument) bool {
	searched := growth.functions
	if growth.isHidden {
		searched = growth.hidden
	}

	if !slices.ContainsFunc(arguments, func(argument contextArgument) bool { return argument.value != nil }) {
		arguments = nil
	}

	// An answer for parameters that can stand for every value holds for each call.
	if slices.ContainsFunc(searched[code], func(known []contextArgument) bool {
		return known == nil || slices.Equal(known, arguments)
	}) {
		return false
	}

	searched[code] = append(searched[code], arguments)

	return true
}

// lentTo is what the parameters stand for in the code of a function that a call runs. A function
// that calls itself gets further values with every call, so a parameter is known there only when
// it hands on what it has got.
func (growth *growthSearch) lentTo(call, function *shimast.Node) ([]parameterMeaning, []contextArgument) {
	isFull := len(growth.functions[function])+len(growth.hidden[function]) >= contextLimit

	meanings := make([]parameterMeaning, settings.EmptyLength, len(function.Parameters()))
	arguments := make([]contextArgument, settings.EmptyLength, len(function.Parameters()))

	for _, parameter := range function.Parameters() {
		symbol, argument := parameter.Symbol(), growth.argumentGiven(call, parameter)
		if growth.running[function] && argument != nil && argument != growth.lent[symbol] || isFull {
			argument = nil
		}

		isLater := growth.isLaterArgument(call, parameter)
		meanings = append(meanings, parameterMeaning{parameter: symbol, argument: argument, isLater: isLater})
		arguments = append(arguments, growth.identified(argument).with(isLater))
	}

	return meanings, arguments
}

// with says of an argument whether it is a value of a later call. One that is not followed is none.
func (argument contextArgument) with(isLater bool) contextArgument {
	argument.isLater = isLater && argument.value != nil

	return argument
}

// isAroundTraversal reports whether a function makes the value that is read, in a variable of its own.
func (growth *growthSearch) isAroundTraversal(function *shimast.Node) bool {
	return growth.root.origin == newOrigin && !growth.root.isPath &&
		outerFunction(growth.root.symbol.ValueDeclaration()) == function
}

// isOfLaterCall reports whether an expression stands for the variable of the value that is read, but in
// a call of its function that starts while the traversal runs. That call has made a list of its own. A
// function that was written in the call around the traversal names the variable of this one.
func (growth *growthSearch) isOfLaterCall(expression *shimast.Node) bool {
	root := growth.analyzer.rootOf(expression)

	switch {
	case root.symbol == nil || root.isPath || root.isCaptured:
		return false
	case growth.lent[root.symbol] != nil:
		return growth.laterValues[root.symbol]
	default:
		return growth.isLaterCall && root.symbol == growth.root.symbol
	}
}

// isLaterArgument is isOfLaterCall for what a call gives a parameter.
func (growth *growthSearch) isLaterArgument(call, parameter *shimast.Node) bool {
	given, isKnown := growth.analyzer.valueGiven(call, parameter)

	return isKnown && given != nil && growth.isOfLaterCall(given)
}

// argumentGiven is the expression that a parameter with a name stands for in a call, or nil.
func (growth *growthSearch) argumentGiven(call, parameter *shimast.Node) *shimast.Node {
	if parameter.Symbol() == nil || parameter.Name().Kind != shimast.KindIdentifier {
		return nil
	}

	given, isKnown := growth.analyzer.valueGiven(call, parameter)
	if !isKnown || given == nil {
		return nil
	}

	return growth.resolved(given)
}

// identified is what tells an argument from others.
func (growth *growthSearch) identified(argument *shimast.Node) contextArgument {
	if argument == nil || argument.Kind != shimast.KindIdentifier &&
		growth.analyzer.arePrimitive([]*shimast.Node{argument}) {
		return contextArgument{value: nil, context: settings.FirstElement, isLater: false}
	}

	namesLent := func(part *shimast.Node) bool {
		return part.Kind == shimast.KindIdentifier && growth.lent[growth.analyzer.namedVariable(part)] != nil
	}
	if namesLent(argument) || hasPart(argument, namesLent) {
		return contextArgument{value: argument, context: growth.context, isLater: false}
	}

	return contextArgument{value: argument, context: settings.FirstElement, isLater: false}
}

// resolved is what an expression stands for that is only the name of a parameter. A new
// collection has no other name than the parameter that gets it.
func (growth *growthSearch) resolved(expression *shimast.Node) *shimast.Node {
	expression = skipOuter(expression)

	for range len(growth.lent) {
		argument := growth.lent[growth.analyzer.namedVariable(expression)]
		if argument == nil || growth.analyzer.makesCollection(argument) {
			break
		}

		expression = skipOuter(argument)
	}

	return expression
}

// rootBehind is rootOf, through the parameters of the functions that the search
// followed.
func (growth *growthSearch) rootBehind(expression *shimast.Node) holderRoot {
	return growth.analyzer.rootBehind(expression, growth.lent, func(root holderRoot) bool {
		return growth.isOfEarlierCall(root)
	})
}

// rootBehind is rootOf, through parameters that stand for arguments, up to the first variable
// that isEarlier names: it is not the one of this call.
func (analyzer *Analyzer) rootBehind(
	expression *shimast.Node, lent map[*shimast.Symbol]*shimast.Node, isEarlier func(root holderRoot) bool,
) holderRoot {
	root := analyzer.rootOf(expression)

	for range len(lent) {
		argument := lent[root.symbol]
		if argument == nil || isEarlier(root) {
			break
		}

		if analyzer.makesCollection(argument) {
			root.origin = newOrigin

			break
		}

		root = analyzer.rootOf(argument).reachedFrom(root)
	}

	return root
}

// reachedFrom is the root of an argument for the parameter that stands for it.
func (root holderRoot) reachedFrom(parameter holderRoot) holderRoot {
	root.isPath = root.isPath || parameter.isPath
	root.isCaptured = root.isCaptured || parameter.isCaptured

	return root
}

// isOnlyParameter reports whether nothing but a parameter holds the new collection that it gets,
// while a traversal runs.
func (analyzer *Analyzer) isOnlyParameter(symbol *shimast.Symbol, whole *shimast.Node) bool {
	declaration := symbol.ValueDeclaration()

	return !mentionsArguments(declaration.Parent) &&
		!slices.ContainsFunc(analyzer.usesOf(symbol), func(use *shimast.Node) bool {
			return !analyzer.keepsHolder(use, declaration) && !runsBehind(use, declaration, whole)
		})
}
