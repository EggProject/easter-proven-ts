package analyze

import (
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
)

// structureObligation asks every caller of a function for a value without a cycle.
type structureObligation struct {
	parameter *shimast.Node
	names     []string
	isCounted bool
}

// ask records that the value of a parameter must have no cycle over some fields.
func (found *structures) ask(parameter *shimast.Node, names []string, isCounted bool) {
	key := found.analyzer.location(sourceFileOf(parameter), parameter) + "\x00" + strconv.Itoa(parameter.Pos()) +
		"\x00" + strconv.FormatBool(isCounted) + keyOf(names)
	if found.known[key] != nil {
		return
	}

	obligation := &structureObligation{parameter: parameter, names: names, isCounted: isCounted}
	found.known[key] = obligation
	found.asked = append(found.asked, obligation)
}

// codeOf is the code of the call graph that a parameter belongs to.
func codeWith(parameter *shimast.Node) *shimast.Node {
	if parameter.Parent.Kind == shimast.KindConstructor {
		return parameter.Parent.Parent
	}

	return parameter.Parent
}

// settle proves the obligations for every call in the program, and reports the calls for
// which it fails. A caller can ask its own callers in turn.
func (found *structures) settle() {
	for ; found.settled < len(found.asked); found.settled++ {
		obligation := found.asked[found.settled]
		found.settleDefault(obligation)

		for _, run := range found.edges.callersOf(codeWith(obligation.parameter)) {
			found.settleCall(obligation, run)
		}
	}
}

// settleDefault proves the obligation for the value that a call without an argument gives.
func (found *structures) settleDefault(obligation *structureObligation) {
	value := obligation.parameter.Initializer()
	if value == nil {
		return
	}

	if cycle := found.cycleIn(value, obligation.names, obligation.isCounted); cycle != nil {
		found.reportArgument(obligation, value, cycle)
	}
}

// givenArgument is the expression that a call gives to a parameter. A list stands for its
// elements when isElement is set.
type givenArgument struct {
	value *shimast.Node
	// isKnown is false when the call graph does not say what the parameter gets.
	isKnown bool
	// isOutside says that code of another program calls the function.
	isOutside bool
}

// argumentOf finds what an edge of the call graph gives to a parameter.
func (found *structures) argumentOf(run codeRun, parameter *shimast.Node) givenArgument {
	position := slices.Index(parametersOf(parameter.Parent), parameter)

	switch {
	case run.direct && found.makesList(run):
		return givenArgument{value: nil, isKnown: true, isOutside: false}
	case run.direct:
		return found.directArgument(run, position)
	}

	if given := found.callbackCall(run.site); given != nil && found.isCallback(given, run.code) &&
		position == given.position {
		return givenArgument{value: given.list, isKnown: true, isOutside: false}
	}

	return givenArgument{
		value: nil, isKnown: false,
		isOutside: found.callsPackage(run.site) && found.isVisible(parameter.Parent),
	}
}

// makesList reports whether a class runs because a method of an array makes a new list with
// it: the constructor gets a length then, which has no parts
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-arrayspeciescreate).
func (found *structures) makesList(run codeRun) bool {
	if !isClass(run.code) || run.site.Kind != shimast.KindCallExpression {
		return false
	}

	callee := skipOuter(run.site.Expression())

	return callee.Kind == shimast.KindPropertyAccessExpression && found.isPlainArray(callee.Expression())
}

// callsPackage reports whether a call runs a function that a package declares: it can call
// a function that it gets, as every other code outside of the program can.
func (found *structures) callsPackage(site *shimast.Node) bool {
	if site.Kind != shimast.KindCallExpression && site.Kind != shimast.KindNewExpression {
		return false
	}

	callee := skipOuter(site.Expression())
	if callee.Kind == shimast.KindPropertyAccessExpression {
		callee = callee.Name()
	}

	symbol := found.analyzer.valueSymbol(callee)

	return symbol != nil && symbol.ValueDeclaration() != nil && isDeclaredOutside(symbol) &&
		!isStandardLibraryFile(sourceFileOf(symbol.ValueDeclaration()))
}

func (found *structures) directArgument(run codeRun, position int) givenArgument {
	arguments, isKnown := found.analyzer.argumentsGiven(run.site)
	if !isKnown || restPosition(run.code) == position ||
		position < len(arguments) && arguments[position] == nil || spreadsBefore(arguments, position) {
		return givenArgument{value: nil, isKnown: false, isOutside: false}
	}

	if position >= len(arguments) {
		return givenArgument{value: nil, isKnown: true, isOutside: false}
	}

	return givenArgument{value: arguments[position], isKnown: true, isOutside: false}
}

// spreadsBefore reports whether an argument in front of a position, or at it, is a list that
// a call spreads.
func spreadsBefore(arguments []*shimast.Node, position int) bool {
	return slices.ContainsFunc(arguments[:min(position+singleArgument, len(arguments))],
		func(argument *shimast.Node) bool { return argument != nil && isSpread(argument) })
}

// isCallback reports whether the callback of a method is a code.
func (found *structures) isCallback(given *callbackCall, code *shimast.Node) bool {
	callback := skipOuter(given.callback)

	if callback == code {
		return true
	}

	if callback.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := found.analyzer.valueSymbol(callback)

	return symbol != nil && len(symbol.Declarations()) == singleDeclaration &&
		found.analyzer.functionOfSymbol(symbol) == code
}

// settleCall proves the obligation for one call. A class without a constructor gives its arguments
// to its base, and all arguments behind the others go into the list of a parameter with "...".
func (found *structures) settleCall(obligation *structureObligation, run codeRun) {
	if run.site.Kind == shimast.KindExpressionWithTypeArguments {
		found.settleDerived(obligation, run)

		return
	}

	if run.direct && obligation.parameter.AsParameterDeclaration().DotDotDotToken != nil {
		found.settleRest(obligation, run)

		return
	}

	argument := found.argumentOf(run, obligation.parameter)

	switch {
	case argument.isOutside || argument.isKnown && argument.value == nil:
	case !argument.isKnown:
		found.reportArgument(obligation, run.site, &obstacle{node: run.site, reason: unknownValueMade})
	default:
		found.settleValue(obligation, argument.value)
	}
}

// settleDerived proves the obligation for the calls that make an object of a class without a
// constructor.
func (found *structures) settleDerived(obligation *structureObligation, run codeRun) {
	for _, outer := range found.edges.callersOf(run.from) {
		outer.code = run.code
		outer.direct = outer.direct || outer.site.Kind == shimast.KindNewExpression &&
			found.classNamed(outer.site.Expression()) == run.from

		found.settleCall(obligation, outer)
	}
}

// settleRest proves the obligation for every argument that goes into a list.
func (found *structures) settleRest(obligation *structureObligation, run codeRun) {
	position := slices.Index(parametersOf(obligation.parameter.Parent), obligation.parameter)

	arguments, isKnown := found.analyzer.argumentsGiven(run.site)
	if !isKnown || spreadsBefore(arguments, position-singleArgument) {
		found.reportArgument(obligation, run.site, &obstacle{node: run.site, reason: unknownValueMade})

		return
	}

	for _, argument := range arguments[min(position, len(arguments)):] {
		if argument != nil {
			found.settleValue(obligation, withoutSpread(argument))
		}
	}
}

func withoutSpread(argument *shimast.Node) *shimast.Node {
	if isSpread(argument) {
		return argument.Expression()
	}

	return argument
}

func (found *structures) settleValue(obligation *structureObligation, value *shimast.Node) {
	if cycle := found.cycleIn(value, obligation.names, obligation.isCounted); cycle != nil {
		found.reportArgument(obligation, value, cycle)
	}
}

// reportArgument reports a call for which nothing shows that its argument has no cycle.
func (found *structures) reportArgument(obligation *structureObligation, place *shimast.Node, cycle *obstacle) {
	file := sourceFileOf(place)
	function := codeName(codeWith(obligation.parameter))

	found.analyzer.reportUnproven(file, place, &diagnostic.UnprovenReport{
		Location: found.analyzer.location(file, place), Function: enclosingName(place),
		Obligation: "argument " + parameterText(obligation.parameter) + " of " + function,
		Condition: "the value has no cycle over " + strings.Join(obligation.names, ", ") +
			": a walk along these parts ends only for such a value",
		Hypotheses: nil, Reason: found.describe(cycle), Candidate: "",
		Suggestion: "make every object with all of its parts at once, from parts that already are complete, and " +
			"change no part later",
	})
}

func parameterText(parameter *shimast.Node) string {
	return nodeText(sourceFileOf(parameter), parameter.Name())
}
