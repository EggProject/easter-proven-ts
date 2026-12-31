package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A function of the program that gives back a part of what it gets, or that puts such parts into a list
// it gets, says the same about each of its calls. So its code is read once, with its own parameters as
// the values that the paths begin at, and a call puts its arguments in their place. This is a summary of
// the function (https://research.cs.wisc.edu/wpis/abstracts/popl95.abs.html).

// helperPath is what is known about a function.
type helperPath struct {
	// path begins at a parameter of the function. It is nil when nothing with parts is there.
	path *structuralPath
	// isKnown says that no other value can be there.
	isKnown bool
}

// helperAt is the only function that a call can run, when it stands in no other function and its code
// has ended when the call has: the variables around it are then the same for each call.
func (found *structures) helperAt(call *shimast.Node) *graphRun {
	if call.Kind != shimast.KindCallExpression {
		return nil
	}

	runs := found.edges.runsAt(call)
	if len(runs) != singleMember || !areKnown(runs) {
		return nil
	}

	code := runs[settings.FirstElement].code
	if found.analyzer.codeCalled(call, skipOuter(call.Expression())) != code || !found.givesResultsAtOnce(code) ||
		outerFunction(code) != nil {
		return nil
	}

	return &runs[settings.FirstElement]
}

// ofHelper is the path to what a function of the program gives back, or nil.
func (search *stepSearch) ofHelper(call *shimast.Node) *structuralPath {
	run := search.found.helperAt(call)
	if run == nil {
		return nil
	}

	result := search.found.resultOf(run.code)
	if !result.isKnown {
		return nil
	}

	return search.composed(run, result.path)
}

// composed puts the argument of a call in the place of the parameter at which a path begins.
func (search *stepSearch) composed(run *graphRun, path *structuralPath) *structuralPath {
	argument := search.found.argumentOf(*run, path.root.ValueDeclaration())
	if argument.value == nil {
		return nil
	}

	given := search.of(argument.value)
	if given == nil {
		return nil
	}

	// What the function reads when, and how often, is not asked.
	return &structuralPath{
		root: given.root, held: given.held, names: withNames(given.names, path.names...), through: given.through,
		isLower: given.isLower || path.isLower, isRead: false, times: settings.EmptyLength,
	}
}

// parametersAsRoots is a search for the parts of the parameters of a function.
func (found *structures) parametersAsRoots(function *shimast.Node) *stepSearch {
	own := parametersOf(function)

	search := found.stepsFrom(func(symbol *shimast.Symbol) bool {
		declaration := symbol.ValueDeclaration()

		return slices.Contains(own, declaration) && !takesOtherValues(declaration) && !found.getsOtherValues(symbol)
	})
	// The call can stand in a new list, where undefined is lower than less.
	search.isInList = true

	return search
}

// resultOf is what a function gives back.
func (found *structures) resultOf(function *shimast.Node) helperPath {
	if known, isKnown := found.results[function]; isKnown {
		return known
	}

	unknown := helperPath{path: nil, isKnown: false}
	// A function that gives back what it gets from itself is not followed.
	found.results[function] = unknown

	search := found.parametersAsRoots(function)
	results := resultsIn(function)
	withParts := slices.DeleteFunc(slices.Clone(results), found.hasNoParts)

	path := joined(withParts, search.of, (*structuralPath).or)
	if path == nil || path.root == nil || path.held != nil {
		return unknown
	}

	given := *path
	if len(withParts) < len(results) || found.mayGiveNothing(function) {
		given.isLower = path.isLower && !search.mayBeList(path.root) &&
			found.isObjectAt(path.root.ValueDeclaration().Name())
	}

	found.results[function] = helperPath{path: &given, isKnown: true}

	return found.results[function]
}

// mayGiveNothing reports whether the end of a function can be reached without a return: the compiler
// says nothing about it when the type of the result has undefined.
func (found *structures) mayGiveNothing(function *shimast.Node) bool {
	const open = shimchecker.TypeFlagsUndefined | shimchecker.TypeFlagsVoid | shimchecker.TypeFlagsAny |
		shimchecker.TypeFlagsUnknown

	if function.Body().Kind != shimast.KindBlock {
		return false
	}

	return function.Type() == nil || slices.ContainsFunc(
		found.analyzer.unionParts(found.analyzer.checker.GetTypeFromTypeNode(function.Type())),
		func(part *shimchecker.Type) bool { return part.Flags()&open != noFlags })
}

// growthInHelper is a call that gives the list which a mention names to a helper that puts something into
// it, or nil.
func (found *structures) growthInHelper(mention *shimast.Node) *listGrowth {
	argument := withOuter(mention)
	if argument.Parent.Kind != shimast.KindCallExpression || argument.Parent.Expression() == argument {
		return nil
	}

	run := found.helperAt(argument.Parent)
	if run == nil {
		return nil
	}

	parameter := found.analyzer.parameterGiven(argument.Parent, run.code, argument)
	if parameter == nil || !found.isFilled(parameter) {
		return nil
	}

	return &listGrowth{
		place: run.site, values: nil, run: run, parameter: parameter, isAssigned: false, isRepeated: false,
	}
}

// isFilled reports whether a function only puts values into the list of a parameter, and gives the
// list to nothing that is not known.
func (found *structures) isFilled(parameter *shimast.Node) bool {
	if parameter.Symbol() == nil || parameter.Name().Kind != shimast.KindIdentifier ||
		takesOtherValues(parameter) || !found.holdsList(parameter.Symbol()) {
		return false
	}

	filled := found.filledBy(parameter.Symbol())

	return filled.isKnown && len(filled.growths) > settings.EmptyLength &&
		!slices.ContainsFunc(filled.growths, func(growth listGrowth) bool {
			return growth.isAssigned || growth.isRepeated
		})
}

// putInto is what a function puts into the list of one of its parameters.
func (found *structures) putInto(parameter *shimast.Node) helperPath {
	if known, isKnown := found.puts[parameter]; isKnown {
		return known
	}

	unknown := helperPath{path: nil, isKnown: false}
	found.puts[parameter] = unknown

	search := found.parametersAsRoots(parameter.Parent)
	search.followed = []*shimast.Node{parameter}
	filled := &filledPath{list: parameter, path: nil, mayBeEmpty: true}

	for _, growth := range found.filledBy(parameter.Symbol()).growths {
		if !filled.with(growth, search.growing(growth, parameter)) {
			return unknown
		}
	}

	if filled.path != nil && (filled.path.root == nil || filled.path.held != nil) {
		return unknown
	}

	found.puts[parameter] = helperPath{path: filled.path, isKnown: true}

	return found.puts[parameter]
}

// byHelper is the path to what a helper puts into a list, or nil.
func (search *stepSearch) byHelper(growth listGrowth, declaration *shimast.Node) *structuralPath {
	put := search.found.putInto(growth.parameter)

	switch {
	case !put.isKnown:
		return nil
	case put.path == nil:
		return whatItHeld(declaration)
	default:
		return search.composed(growth.run, put.path)
	}
}

// accumulatesNew reports whether a call is list.reduce(callback, []) whose callback gives back the list
// that it gets, or a new one, and keeps it nowhere: the call then gives a list that nothing else holds
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.reduce).
func (analyzer *Analyzer) accumulatesNew(call *shimast.Node) bool {
	if len(call.Arguments()) != elementAndIndex || !analyzer.reducesList(call) {
		return false
	}

	callback, start := skipOuter(call.Arguments()[settings.FirstArgument]), call.Arguments()[settings.SecondArgument]

	return isFunctionExpression(callback) && isPlainFunction(callback) && analyzer.makesValue(start) &&
		analyzer.makesCollection(start) && analyzer.givesFirstBack(callback)
}

// reducesList reports whether a call runs reduce or reduceRight of the standard library for a list.
func (analyzer *Analyzer) reducesList(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())

	return callee.Kind == shimast.KindPropertyAccessExpression && isReducing(callee.Name().Text()) &&
		analyzer.callsStandardLibrary(call) &&
		analyzer.isAlwaysList(analyzer.checker.GetTypeAtLocation(callee.Expression())) &&
		analyzer.replacedOperationOf(callee.Expression(), callee.Name().Text()) == ""
}

// givesFirstBack reports whether every result of a callback is its first parameter or a new collection, and
// the callback gives the value of this parameter to nothing else.
func (analyzer *Analyzer) givesFirstBack(callback *shimast.Node) bool {
	parameters := parametersOf(callback)
	if len(parameters) == settings.EmptyLength || mentionsArguments(callback) ||
		parameters[settings.FirstElement].Name().Kind != shimast.KindIdentifier ||
		takesOtherValues(parameters[settings.FirstElement]) {
		return false
	}

	first := parameters[settings.FirstElement]
	symbol := first.Symbol()

	return !analyzer.isAssignedAnywhere(symbol) &&
		!slices.ContainsFunc(resultsIn(callback), func(result *shimast.Node) bool {
			return analyzer.namedVariable(result) != symbol && !analyzer.makesValue(result)
		}) && analyzer.staysInResults(first, resultsIn(callback))
}

// staysInResults reports whether a callback uses a parameter only in its results and in places that keep
// the value nowhere, while it runs.
func (analyzer *Analyzer) staysInResults(parameter *shimast.Node, results []*shimast.Node) bool {
	search := analyzer.newMentionSearch()

	return analyzer.everyMention(parameter.Symbol(), func(mention *shimast.Node) bool {
		return mention.Parent == parameter || slices.Contains(results, withOuter(mention)) ||
			search.useOf(mention) < returnsValue && analyzer.runsWith(mention, parameter)
	})
}

// isAccumulated reports whether a list is the one that a call of reduce makes and gives its callback.
func (analyzer *Analyzer) isAccumulated(list *shimast.Node) bool {
	symbol := analyzer.namedVariable(skipOuter(list))
	if symbol == nil || symbol.ValueDeclaration() == nil || symbol.ValueDeclaration().Kind != shimast.KindParameter {
		return false
	}

	callback := symbol.ValueDeclaration().Parent
	call := withOuter(callback).Parent

	return call.Kind == shimast.KindCallExpression && isFunctionExpression(callback) &&
		slices.Index(parametersOf(callback), symbol.ValueDeclaration()) == settings.FirstElement &&
		analyzer.accumulatesNew(call) && skipOuter(call.Arguments()[settings.FirstArgument]) == callback
}
