package analyze

import (
	"cmp"
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/predicate"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// signaturesGap compares a function with a function type. Which overload answers a call through
// the type depends on types without a condition, which are not compared here: all of them have to
// fulfil the type, or the function behind them.
func (comparison *functionComparison) signaturesGap(source, asked *shape) string {
	source = comparison.analyzer.calledAs(source)
	if source == nil {
		return comparison.unknownGap(asked)
	}

	if gap := comparison.staticsGap(source, asked); gap != "" {
		return gap
	}

	return firstGap(calledSignatures(asked), func(wanted *shape) string {
		return comparison.overloadsGap(source, wanted)
	})
}

// overloadsGap compares a function with one signature that it can be called with.
func (comparison *functionComparison) overloadsGap(source, wanted *shape) string {
	if behind := implementationOf(source); behind != nil && comparison.signatureGap(behind, wanted) == "" {
		return ""
	}

	return firstGap(calledSignatures(source), func(given *shape) string {
		if isConstructed(given.signature) != isConstructed(wanted.signature) || !comparison.canAnswer(given, wanted) {
			return ""
		}

		return comparison.signatureGap(given, wanted)
	})
}

// staticsGap compares the static members of two classes.
func (comparison *functionComparison) staticsGap(source, asked *shape) string {
	return firstGap(comparison.analyzer.staticFields(asked), func(declared *field) string {
		given := fieldNamed(comparison.analyzer.staticFields(source), declared.name)
		if given == nil {
			return comparison.unknownGap(declared.shape)
		}

		return comparison.staticGap(given, declared)
	})
}

// staticGap compares two static members. Code that takes the other class can also write one that
// is no function.
func (comparison *functionComparison) staticGap(given, declared *field) string {
	gap := comparison.functionGap(given.shape, declared.shape)
	if gap == "" && comparison.analyzer.hasNoFunctionWithin(declared.shape) {
		gap = comparison.valueGap(given.shape, declared.shape)
		if gap == "" && !declared.readonly {
			gap = comparison.valueGap(declared.shape, given.shape)
		}
	}

	return gap
}

// canAnswer reports whether a signature can be the one that TypeScript resolves for what a function
// type passes: an overload for a number never answers a call with an object.
func (comparison *functionComparison) canAnswer(source, asked *shape) bool {
	given := askedParameters(asked)

	for index, parameter := range askedParameters(source) {
		if parameter.Type() == nil || isRestParameter(parameter) {
			continue
		}

		passed, found := comparison.analyzer.positionShape(asked, given, index)
		wanted := comparison.analyzer.shapeWithin(source.scope, parameter.Type())

		if found && !comparison.isOpenRelation(passed) && !comparison.isOpenRelation(wanted) &&
			!canStandFor(passed, wanted) {
			return false
		}
	}

	return true
}

// isOpenRelation reports whether one look at a type does not say which values it has.
func (comparison *functionComparison) isOpenRelation(current *shape) bool {
	return current.kind == shapeUnion || comparison.analyzer.isUnknownRelation(current)
}

// calledSignatures are the signatures that a function can be called with: without the one of the
// implementation, when it has overloads.
func calledSignatures(function *shape) []*shape {
	signatures := functionsIn(function)
	if len(signatures) <= singleMember {
		return signatures
	}

	return slices.DeleteFunc(slices.Clone(signatures), func(signature *shape) bool {
		return signature.signature.Body() != nil
	})
}

// implementationOf is the one among the signatures of a function with overloads that has the body,
// or nil.
func implementationOf(function *shape) *shape {
	signatures := functionsIn(function)

	index := slices.IndexFunc(signatures, func(signature *shape) bool { return signature.signature.Body() != nil })
	if index == notFound {
		return nil
	}

	return signatures[index]
}

// signatureGap compares one function with one signature.
func (comparison *functionComparison) signatureGap(source, asked *shape) string {
	analyzer := comparison.analyzer

	if source.signature == asked.signature && source.scope == asked.scope {
		return ""
	}

	if !isConstructed(source.signature) && throwerOf(source.signature) != nothingThrown &&
		!analyzer.isRejecting(asked.signature.Parent.Symbol()) {
		// Its callers through the type could give it anything, and it throws that.
		return parameterGap + nodeText(sourceFileOf(source.signature), source.signature)
	}

	needed, known := analyzer.neededParameters(source.signature)
	if !known {
		return typeGap
	}

	given := askedParameters(asked)
	source = analyzer.boundTo(source, needed, given, asked)

	if isInherited(source, asked) {
		return comparison.resultGap(source, asked)
	}

	gap := cmp.Or(comparison.parametersGap(source, asked, needed, given), comparison.receiverGap(source, asked))
	if gap != "" {
		return gap
	}

	return comparison.resultGap(source, asked)
}

// isInherited reports whether two signatures are one method that two types have. Its body is proven for
// every type that this can stand for, so a parameter of the type this takes what either of them passes.
func isInherited(source, asked *shape) bool {
	return source.signature == asked.signature && maps.Equal(source.scope.standing(), asked.scope.standing())
}

func (comparison *functionComparison) parametersGap(source, asked *shape, needed, given []*shimast.Node) string {
	for index, parameter := range needed {
		if parameter.Type() != nil && comparison.parameterGapAt(source, asked, parameter, given, index) != "" {
			return parameterGap + nodeText(sourceFileOf(parameter), parameter.Name())
		}
	}

	return ""
}

// receiverGap is parametersGap for the object that a function gets as this. TypeScript compares it only
// when both functions state its type.
func (comparison *functionComparison) receiverGap(source, asked *shape) string {
	stated := statedThis(source.signature)
	if stated == nil {
		return ""
	}

	passed := unresolvedShape()
	if given := statedThis(asked.signature); given != nil {
		passed = comparison.analyzer.shapeWithin(asked.scope, given.Type())
	}

	gap := comparison.lentGap(passed, takenArgument{
		wanted: comparison.analyzer.shapeWithin(source.scope, stated.Type()), function: source, caller: asked,
		parameter: stated, index: receiverPosition,
	})
	if gap == "" {
		return ""
	}

	return "the type of this"
}

// neededParameters are the parameters of a function. A class without a constructor has those of the
// class that it extends.
func (analyzer *Analyzer) neededParameters(function *shimast.Node) ([]*shimast.Node, bool) {
	parameters, known := signatureParameters(function)
	if !known {
		inherited, isConstructor := analyzer.inheritedConstructor(function)
		if !isConstructor {
			return nil, false
		}

		if inherited != nil {
			parameters = inherited.Parameters()
		}
	}

	return slices.DeleteFunc(slices.Clone(parameters), isThisParameter), true
}

// inheritedConstructor is the constructor that makes the objects of a class, which can stand in a class
// that this one extends, or nil when none is written. It reports false for what makes no objects.
func (analyzer *Analyzer) inheritedConstructor(class *shimast.Node) (*shimast.Node, bool) {
	signatures := shimchecker.Checker_getSignaturesOfType(
		analyzer.checker, shimchecker.Checker_getTypeOfSymbol(analyzer.checker, class.Symbol()),
		shimchecker.SignatureKindConstruct)
	if len(signatures) == settings.EmptyLength {
		return nil, false
	}

	if declaration := signatures[settings.FirstElement].Declaration(); declaration != nil && !isClassLike(declaration) {
		return declaration, true
	}

	return nil, true
}

func askedParameters(asked *shape) []*shimast.Node {
	parameters, _ := signatureParameters(asked.signature)

	return slices.DeleteFunc(slices.Clone(parameters), isThisParameter)
}

// parameterGapAt compares what a caller through the type gives at a position with what the
// parameter of the function there asks for.
func (comparison *functionComparison) parameterGapAt(
	source, asked *shape, parameter *shimast.Node, given []*shimast.Node, index int,
) string {
	analyzer := comparison.analyzer
	taken := takenArgument{
		wanted:   analyzer.shapeWithin(source.scope, parameter.Type()),
		function: source, caller: asked, parameter: parameter, index: index,
	}

	if isRestParameter(parameter) {
		return comparison.restGap(asked, taken, given)
	}

	passed, found := analyzer.positionShape(asked, given, index)
	if !found {
		return ""
	}

	return comparison.lentGap(passed, taken)
}

// restGap is the gap for a rest parameter: for the whole list when the caller passes one, and
// otherwise for the arguments that it takes one by one.
func (comparison *functionComparison) restGap(asked *shape, taken takenArgument, given []*shimast.Node) string {
	if taken.index < len(given) && isRestParameter(given[taken.index]) {
		passed := comparison.analyzer.shapeWithin(asked.scope, given[taken.index].Type())
		if passed.kind == shapeArray && taken.wanted.kind == shapeArray {
			// The list itself is made for the call, so nobody else holds it.
			passed, taken.wanted = passed.element(), taken.wanted.element()
		}

		return comparison.lentGap(passed, taken)
	}

	if !taken.wanted.isList() {
		return comparison.unknownGap(taken.wanted)
	}

	return comparison.listedGap(asked, taken, given)
}

// listedGap is restGap for the arguments that a rest parameter takes one by one.
func (comparison *functionComparison) listedGap(asked *shape, taken takenArgument, given []*shimast.Node) string {
	list, first := taken.wanted, taken.index

	for position := first; position < len(given); position++ {
		passed, _ := comparison.analyzer.positionShape(asked, given, position)
		taken.wanted, taken.index = elementAt(list, position-first), position

		if gap := comparison.lentGap(passed, taken); gap != "" {
			return gap
		}
	}

	return ""
}

// takenArgument is what a function takes at a position.
type takenArgument struct {
	wanted, function, caller *shape
	parameter                *shimast.Node
	index                    int
}

// lentGap is valueGap for an argument, which the function can also write: a parameter with a weaker
// type writes a value that breaks a condition of the object that the caller still holds.
func (comparison *functionComparison) lentGap(passed *shape, taken takenArgument) string {
	if comparison.lacksMember(passed, taken.wanted) {
		return typeGap
	}

	gap := comparison.valueGap(passed, taken.wanted)
	if gap != "" && !comparison.fitsAlternative(passed, taken.function, taken.parameter) {
		return gap
	}

	analyzer := comparison.analyzer
	if holdsNoObject(passed) || analyzer.keepsConditions(taken.wanted, passed) || analyzer.isFollowedCallback(taken) ||
		analyzer.leavesArgument(taken.function.signature, taken.index) {
		return ""
	}

	return typeGap
}

// lacksMember reports whether an object does not have what a parameter reads from it. TypeScript allows
// that for a method, whose parameters it compares in both directions.
func (comparison *functionComparison) lacksMember(passed, wanted *shape) bool {
	passed, wanted = comparison.analyzer.structureOf(passed), comparison.analyzer.structureOf(wanted)
	if passed == nil || passed.kind != shapeObject || wanted.kind != shapeObject || passed.indexed != nil {
		return false
	}

	return slices.ContainsFunc(wanted.fields, func(read *field) bool {
		_, exists := passed.field(read.name)

		return !read.optional && !exists
	})
}

// isFollowedCallback reports whether a function of the project is the callback of a method of the
// standard library. The ownership rules follow what its body does with the arguments.
func (analyzer *Analyzer) isFollowedCallback(taken takenArgument) bool {
	function, caller := taken.function.signature, taken.caller.signature

	return analyzer.ownership && !isClassLike(function) && function.Body() != nil &&
		analyzer.isProjectFile(sourceFileOf(function)) &&
		isStandardLibraryFile(sourceFileOf(caller)) && caller.Parent.Kind == shimast.KindParameter
}

// leavesArgument reports whether the body of a function is seen to leave an argument as it is, and
// to hold it nowhere.
func (analyzer *Analyzer) leavesArgument(function *shimast.Node, index int) bool {
	if isStandardDeclaration(function) {
		// What a function that only reads gives back can still be its argument.
		return isReading(standardFunctionOf(function)) && isVoidResult(function.Type())
	}

	if isClassLike(function) || function.Body() == nil || !analyzer.ownership ||
		!analyzer.isProjectFile(sourceFileOf(function)) {
		return false
	}

	effects := analyzer.effectsOf(function)
	if index == receiverPosition {
		return !effects.disturbed.receiver.changed && effects.receiver.staysInCall()
	}

	return !effects.disturbed.at(index).changed && effects.at(index).staysInCall()
}

func isVoidResult(result *shimast.Node) bool {
	return result != nil && result.Kind == shimast.KindVoidKeyword
}

// elementAt is the type of an element of a list.
func elementAt(list *shape, index int) *shape {
	if list.kind == shapeTuple && index < len(list.members) {
		return list.members[index]
	}

	return list.element()
}

// positionShape is the type of the argument that a function type passes at a position. It reports
// false when it passes none.
func (analyzer *Analyzer) positionShape(function *shape, parameters []*shimast.Node, index int) (*shape, bool) {
	last := len(parameters) - singleMember

	switch {
	case last < settings.FirstElement || index > last && !isRestParameter(parameters[last]):
		return nil, false
	case index > last || isRestParameter(parameters[index]):
		list := analyzer.shapeWithin(function.scope, parameters[last].Type())
		if !list.isList() || len(list.members) == settings.EmptyLength {
			return unresolvedShape(), true
		}

		return elementAt(list, index-last), true
	case isLibraryIndex(parameters[index]):
		return analyzer.shownIndex(), true
	default:
		return analyzer.shapeWithin(function.scope, parameters[index].Type()), true
	}
}

// isLibraryIndex reports whether a parameter is the one in which the standard library passes the
// index of an element: of an array, which counts up from 0, or of an iterator
// (https://tc39.es/ecma262/#sec-array.prototype.foreach).
func isLibraryIndex(parameter *shimast.Node) bool {
	return parameter.Parent.Kind == shimast.KindFunctionType && isStandardLibraryFile(sourceFileOf(parameter)) &&
		parameter.Type().Kind == shimast.KindNumberKeyword &&
		slices.Contains([]string{"index", "currentIndex", "k"}, declarationName(parameter))
}

// shownIndex is the type of an index. The declarations of the standard library call it a number.
func (analyzer *Analyzer) shownIndex() *shape {
	const name = "index of an element"

	condition, parseError := predicate.Parse(settings.IndexCondition, predicate.BaseNumber)

	return analyzer.scalarShape(&Contract{
		DefinitionError: parseError, Predicate: condition, Name: name, Primitive: settings.NumberName,
	})
}

// resultGap compares what the two functions return. A caller through the type void uses nothing.
func (comparison *functionComparison) resultGap(source, asked *shape) string {
	if claimed := predicateOf(asked.signature); claimed != nil {
		return comparison.claimGap(source, asked, claimed)
	}

	wanted, known := comparison.analyzer.functionResult(asked)
	if !known || wanted.void {
		return ""
	}

	given, known := comparison.analyzer.functionResult(source)
	if !known && source.signature.Body() != nil {
		// A function without an annotation of its result is an error of its own.
		return ""
	}

	if comparison.fitsResult(source, asked, given, wanted) ||
		comparison.givesArgument(source, asked, wanted) {
		return ""
	}

	return resultGap
}

// fitsResult reports whether the type of a result fulfils the one that is asked for. A function that
// gives something else for its type parameter never gives what another type parameter stands for.
func (comparison *functionComparison) fitsResult(source, asked, given, wanted *shape) bool {
	if comparison.givesAnother(source) {
		if ownTypeParameter(comparison.analyzer, asked.signature, asked.signature.Type()) != nil {
			return false
		}

		given = unresolvedShape()
	}

	return comparison.valueGap(given, wanted) == "" || comparison.fitsAlternative(given, asked, asked.signature)
}

// givesAnother reports whether the result of a generic function has the type of its type parameter, and the
// function can give something else than it got of that type.
func (comparison *functionComparison) givesAnother(source *shape) bool {
	return !isClassLike(source.signature) &&
		ownTypeParameter(comparison.analyzer, source.signature, source.signature.Type()) != nil &&
		!comparison.analyzer.givesOnlyArguments(source.signature)
}

// givesArgument reports whether a function gives back one of its arguments, and the one that it gets
// through a type fulfils the result of that type.
func (comparison *functionComparison) givesArgument(source, asked, wanted *shape) bool {
	analyzer, function := comparison.analyzer, source.signature
	if isClassLike(function) || function.Body() == nil || isAsynchronous(function) || isGenerator(function) {
		return false
	}

	returned := returnedExpressions(function)

	index := slices.IndexFunc(askedParameters(source), func(parameter *shimast.Node) bool {
		return analyzer.keepsItsArgument(parameter, function) && all(returned, func(one *shimast.Node) bool {
			return analyzer.valueSymbol(skipOuter(one)) == parameter.Symbol()
		})
	})
	if len(returned) == settings.EmptyLength || index == notFound {
		return false
	}

	passed, found := analyzer.positionShape(asked, askedParameters(asked), index)

	return found && comparison.valueGap(passed, wanted) == ""
}

// keepsItsArgument reports whether a parameter is always the argument that the function got.
func (analyzer *Analyzer) keepsItsArgument(parameter, function *shimast.Node) bool {
	return !isRestParameter(parameter) && parameter.Initializer() == nil &&
		!analyzer.assignedAnywhere(function)[declarationName(parameter)]
}

// claimGap compares two type predicates. What one says about the values it accepts has to hold for
// the other one, and so has what it says about those that it refuses.
func (comparison *functionComparison) claimGap(source, asked *shape, claimed *shimast.Node) string {
	analyzer, given := comparison.analyzer, predicateOf(source.signature)
	if claimed.AsTypePredicateNode().Type == nil {
		if given != nil {
			return ""
		}

		return resultGap
	}

	if given == nil || given.AsTypePredicateNode().Type == nil {
		return resultGap
	}

	first := analyzer.shapeWithin(source.scope, given.AsTypePredicateNode().Type)
	second := analyzer.shapeWithin(asked.scope, claimed.AsTypePredicateNode().Type)

	if comparison.valueGap(first, second) != "" || comparison.valueGap(second, first) != "" {
		return resultGap
	}

	return ""
}

// fitsAlternative reports whether a value fits one member of the union that a parameter or the result
// of a function has. A member that the plugin cannot check, such as PromiseLike, hides the others.
func (comparison *functionComparison) fitsAlternative(given, function *shape, annotated *shimast.Node) bool {
	if given == nil || annotated == nil || isClassLike(annotated) || annotated.Type() == nil {
		return false
	}

	written := withoutTypeParentheses(annotated.Type())
	if written.Kind != shimast.KindUnionType {
		return false
	}

	return slices.ContainsFunc(written.AsUnionTypeNode().Types.Nodes, func(member *shimast.Node) bool {
		wanted := comparison.analyzer.shapeWithin(function.scope, member)
		isKnown := wanted.promised != nil || !comparison.analyzer.isUnknownRelation(wanted)

		return isKnown && canStandFor(given, wanted) && comparison.valueGap(given, wanted) == ""
	})
}

// boundTo is a generic function whose type parameters stand for what the function type passes,
// where the type parameter is the whole type of a parameter.
func (analyzer *Analyzer) boundTo(source *shape, needed, given []*shimast.Node, asked *shape) *shape {
	if len(source.signature.TypeParameters()) == settings.EmptyLength {
		return source
	}

	bound := *source

	for index, parameter := range needed {
		symbol := analyzer.ownTypeParameter(source.signature, parameter)
		if passed, found := analyzer.positionShape(asked, given, index); found && symbol != nil {
			bound.scope = bound.scope.inner(symbol, passed)
		}
	}

	return &bound
}

// ownTypeParameter is the type parameter of a function that is the whole type of a parameter, or nil.
func (analyzer *Analyzer) ownTypeParameter(function, parameter *shimast.Node) *shimast.Symbol {
	if parameter.Type() == nil || parameter.Type().Kind != shimast.KindTypeReference {
		return nil
	}

	symbol := resolveTypeSymbol(analyzer.checker, parameter.Type().AsTypeReferenceNode().TypeName)
	isOwn := func(own *shimast.Node) bool { return own.Symbol() == symbol }

	if symbol == nil || !slices.ContainsFunc(function.TypeParameters(), isOwn) {
		return nil
	}

	return symbol
}
