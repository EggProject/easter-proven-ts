package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// inferredArguments are the type parameters of a callee that the arguments of a call
// say, as TypeScript infers them, but with the conditions that it drops. The union
// of all that is passed for a type parameter stands for it. One that is passed in a
// way that is not followed is left out.
func (prover *prover) inferredArguments(
	call, callee *shimast.Node, parameters []*shimast.Node,
) map[*shimast.Symbol]*shape {
	return prover.inferredWith(call, callee, parameters, prover.passedType)
}

// inferredWith is inferredArguments with the types that typeOf gives for the arguments.
func (prover *prover) inferredWith(
	call, callee *shimast.Node, parameters []*shimast.Node, typeOf func(argument *shimast.Node) *shape,
) map[*shimast.Symbol]*shape {
	inference, taken := newTypeInference(prover.analyzer, parameters), newTypeInference(prover.analyzer, parameters)
	inference.taken, taken.taken, inference.typeOf = taken, inference, typeOf

	for index, parameter := range argumentParameters(callee) {
		if parameter.Type() != nil && inference.namesAny(parameter.Type()) {
			prover.inferFrom(inference, parameter, passedFor(call, parameter, index))
		}
	}

	return inference.arguments()
}

// inferFrom compares all that a parameter gets with its annotation.
func (prover *prover) inferFrom(inference *typeInference, parameter *shimast.Node, passed []*shimast.Node) {
	if !all(passed, func(argument *shimast.Node) bool {
		return prover.infersFrom(inference, parameter, argument)
	}) {
		inference.giveUp(parameter.Type())
	}
}

// infersFrom compares one argument with the annotation of the parameter that gets it.
func (prover *prover) infersFrom(inference *typeInference, parameter, passed *shimast.Node) bool {
	written := parameter.Type()

	switch {
	case isSpread(passed):
		return false
	case prover.analyzer.isNewEmpty(passed) || mayBeLeftOut(parameter) && prover.isUndefined(passed):
		inference.addNothing(written)

		return true
	case isRestParameter(parameter):
		element := prover.analyzer.writtenArrayOf(written).element

		return element != nil && inference.from(element, inference.typeOf(passed))
	default:
		return inference.from(written, inference.typeOf(passed))
	}
}

// passedType is partType with the types of a function that a name stands for.
func (prover *prover) passedType(argument *shimast.Node) *shape {
	if prover.analyzer.functionValue(argument) != nil {
		return prover.analyzer.shownFunctions(prover.analyzer.checker.GetTypeAtLocation(argument))
	}

	return prover.partType(argument)
}

// annotatedType is passedType with what the annotation of a variable says of a number or a text. It
// holds for every value of the variable.
func (prover *prover) annotatedType(argument *shimast.Node) *shape {
	analyzer, named := prover.analyzer, skipOuter(argument)
	if named.Kind != shimast.KindIdentifier {
		return prover.passedType(argument)
	}

	shown := analyzer.checker.GetTypeAtLocation(named)
	if symbol := analyzer.valueSymbol(named); symbol != nil && !mayBeObject(shown) {
		if declaration := symbol.ValueDeclaration(); declaration != nil && declaration.Type() != nil &&
			(declaration.Kind == shimast.KindParameter || declaration.Kind == shimast.KindVariableDeclaration) {
			return analyzer.shapeOf(declaration.Type())
		}
	}

	return prover.passedType(argument)
}

func mayBeLeftOut(parameter *shimast.Node) bool {
	return parameter.QuestionToken() != nil || parameter.Initializer() != nil
}

// isUndefined reports whether an argument is always undefined: an optional parameter gets
// nothing then.
func (prover *prover) isUndefined(argument *shimast.Node) bool {
	found := prover.partType(argument)

	return found != nil && found.kind == shapeLiteral && found.literal == undefinedText
}

// passedFor are the arguments of a call that a parameter can get: those from a spread on
// when one stands before it.
func passedFor(call, parameter *shimast.Node, index int) []*shimast.Node {
	arguments := argumentsOf(call)

	if spread := slices.IndexFunc(arguments, isSpread); spread != notFound && spread <= index {
		return arguments[spread:]
	}

	switch {
	case index >= len(arguments):
		return nil
	case isRestParameter(parameter):
		return arguments[index:]
	default:
		return arguments[index : index+singleArgument]
	}
}

// typeInference collects what is passed for the type parameters of a callee.
type typeInference struct {
	analyzer   *Analyzer
	candidates map[*shimast.Symbol][]*shape
	// unknown are the type parameters that something passed says that is not followed.
	unknown map[*shimast.Symbol]bool
	// unsaid are the type parameters of which something passed says nothing: null for
	// Item | null, and [].
	unsaid map[*shimast.Symbol]bool
	// taken is what the functions that are passed take: (item: Item) => void says Item for
	// (value: Type) => void. TypeScript infers from it when nothing else says the type.
	taken *typeInference
	// typeOf is the type of an argument.
	typeOf func(argument *shimast.Node) *shape
}

func newTypeInference(analyzer *Analyzer, parameters []*shimast.Node) *typeInference {
	inference := &typeInference{
		analyzer: analyzer, candidates: map[*shimast.Symbol][]*shape{}, unknown: map[*shimast.Symbol]bool{},
		unsaid: map[*shimast.Symbol]bool{}, taken: nil, typeOf: nil,
	}
	for _, parameter := range parameters {
		inference.candidates[parameter.Symbol()] = nil
	}

	return inference
}

// from compares the annotation of a parameter with the type of what is passed, which is
// nil when that is not known. It reports whether the plugin follows how they compare.
func (inference *typeInference) from(written *shimast.Node, passed *shape) bool {
	if !inference.namesAny(written) {
		return true
	}

	if passed == nil {
		return false
	}

	if symbol := inference.parameterNamed(written); symbol != nil {
		inference.add(symbol, passed)

		return true
	}

	if inference.isTakenByOthers(written, passed) {
		inference.addNothing(written)

		return true
	}

	return inference.fromValue(written, passed)
}

// fromValue is from for a value that says something about the annotation.
func (inference *typeInference) fromValue(written *shimast.Node, passed *shape) bool {
	isFree := inference.analyzer.isContractFree(passed, map[*shape]bool{})
	if isFree && withoutTypeParentheses(written).Kind != shimast.KindFunctionType {
		inference.addFree(written)

		return true
	}

	follows := inference.fromParts(written, passed)
	if isFree && !follows {
		inference.addFree(written)
	}

	return isFree || follows
}

// fromParts compares the parts of an annotation with those of what is passed.
func (inference *typeInference) fromParts(written *shimast.Node, passed *shape) bool {
	if written.Kind != shimast.KindUnionType && !isNullish(passed) {
		passed = inference.analyzer.withoutMembers(passed, isNullish)
	}

	switch written.Kind {
	case shimast.KindParenthesizedType:
		return inference.from(written.AsParenthesizedTypeNode().Type, passed)
	case shimast.KindUnionType:
		return inference.fromUnion(written.AsUnionTypeNode().Types.Nodes, passed)
	case shimast.KindFunctionType:
		return inference.fromFunction(written, passed)
	case shimast.KindTypeReference, shimast.KindArrayType, shimast.KindTypeOperator:
		return inference.fromReference(written, passed)
	default:
		return false
	}
}

// addFree adds what is passed when nothing in it has a condition.
func (inference *typeInference) addFree(written *shimast.Node) {
	for symbol := range inference.candidates {
		if mentionsTypeParameter(inference.analyzer, written, symbol) {
			inference.add(symbol, freeShape())
		}
	}
}

// addNothing notes a value that has no part for a type parameter in an annotation.
func (inference *typeInference) addNothing(written *shimast.Node) {
	for symbol := range inference.candidates {
		if mentionsTypeParameter(inference.analyzer, written, symbol) {
			inference.unsaid[symbol] = true
		}
	}
}

// isTakenByOthers reports whether what is passed is only null or undefined, for which a
// written union has a member of its own.
func (inference *typeInference) isTakenByOthers(written *shimast.Node, passed *shape) bool {
	return written.Kind == shimast.KindUnionType && all(flattened(passed), func(member *shape) bool {
		return inference.isWrittenNullish(written.AsUnionTypeNode().Types.Nodes, member)
	})
}

// isWrittenNullish reports whether a type is null or undefined and a written member is, too.
func (inference *typeInference) isWrittenNullish(written []*shimast.Node, member *shape) bool {
	return isNullish(member) && slices.ContainsFunc(written, func(other *shimast.Node) bool {
		return isSameLiteral(inference.analyzer.shapeOf(other), member)
	})
}

func (inference *typeInference) add(symbol *shimast.Symbol, passed *shape) {
	inference.candidates[symbol] = inference.analyzer.appendAlike(inference.candidates[symbol], passed)
}

// fromUnion compares each member of a written union. TypeScript infers a type parameter
// that is a member itself only from what no other member takes.
func (inference *typeInference) fromUnion(written []*shimast.Node, passed *shape) bool {
	var itself, others []*shimast.Node

	for _, member := range written {
		switch {
		case inference.parameterNamed(member) != nil:
			itself = append(itself, member)
		case inference.namesAny(member):
			others = append(others, member)
		default:
		}
	}

	left := inference.analyzer.withoutMembers(passed, func(member *shape) bool {
		return inference.isWrittenNullish(written, member)
	})

	if inference.fromAny(others, passed) {
		return true
	}

	rest := inference.analyzer.withoutMembers(left, func(member *shape) bool {
		return len(itself) > settings.EmptyLength && inference.isLike(others, member)
	})

	return rest.kind == shapeNever || inference.fromAny(itself, rest)
}

// isLike reports whether one of the written members takes a member of what is passed for
// its form: the list in Item | Item[] is what Type[] is for.
func (inference *typeInference) isLike(written []*shimast.Node, passed *shape) bool {
	matches := false
	for _, member := range written {
		matches = inference.fromParts(member, passed) || matches
	}

	return matches
}

// fromAny compares every member, and reports whether one of them takes what is passed.
func (inference *typeInference) fromAny(members []*shimast.Node, passed *shape) bool {
	matches := false
	for _, member := range members {
		matches = inference.from(member, passed) || matches
	}

	return matches
}

// fromReference compares an array, a Promise, a Map or another generic type.
func (inference *typeInference) fromReference(written *shimast.Node, passed *shape) bool {
	analyzer := inference.analyzer
	if element := analyzer.writtenArrayOf(written).element; element != nil {
		return inference.from(element, analyzer.elementType(passed))
	}

	arguments, known := analyzer.argumentsLike(written, passed)
	if !known {
		arguments, known = analyzer.collectedLike(written, passed)
	}

	if !known || len(arguments) < len(written.TypeArguments()) {
		return false
	}

	return all(written.TypeArguments(), func(argument *shimast.Node) bool {
		return inference.from(argument, arguments[slices.Index(written.TypeArguments(), argument)])
	})
}

// collectedLike are the type arguments of a collection of the standard library: those of
// a Set or a Map, and the element of what is an Iterable or an ArrayLike.
func (analyzer *Analyzer) collectedLike(written *shimast.Node, passed *shape) ([]*shape, bool) {
	if written.Kind != shimast.KindTypeReference {
		return nil, false
	}

	symbol := resolveTypeSymbol(analyzer.checker, written.AsTypeReferenceNode().TypeName)
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength ||
		!isStandardLibraryFile(sourceFileOf(symbol.Declarations()[settings.FirstElement])) {
		return nil, false
	}

	switch {
	case isReadAsList(symbol.Name()):
		element := analyzer.elementOf(passed)

		return []*shape{element}, element != nil
	case symbol.Name() == setTypeName, symbol.Name() == readonlySetTypeName:
		return passed.members, passed.kind == shapeSet
	case symbol.Name() == mapTypeName, symbol.Name() == readonlyMapTypeName:
		return passed.members, passed.kind == shapeMap
	default:
		return nil, false
	}
}

// fromFunction compares what a function returns and what it takes.
func (inference *typeInference) fromFunction(written *shimast.Node, passed *shape) bool {
	return passed.kind == shapeFunction && all(functionsIn(passed), func(function *shape) bool {
		inference.fromTaken(written, function)

		result, known := inference.analyzer.resultWhenCalled(function)

		return known && inference.from(written.Type(), result)
	})
}

// fromTaken compares what a function takes. One that takes fewer arguments says nothing of the
// others.
func (inference *typeInference) fromTaken(written *shimast.Node, function *shape) {
	passed, known := signatureParameters(function.signature)
	if thisParameterOf(function.signature) != nil {
		passed = passed[singleArgument:]
	}

	for index, parameter := range argumentParameters(written) {
		taking := parameterAt(passed, index)
		if !known || taking != nil {
			inference.takenBy(parameter, taking, function)
		}
	}
}

// takenBy compares a parameter of an annotation with the one of a function that is passed, or nil
// when that is not known.
func (inference *typeInference) takenBy(parameter, taking *shimast.Node, function *shape) {
	if parameter.Type() == nil || !inference.namesAny(parameter.Type()) {
		return
	}

	if taking == nil || taking.Type() == nil || isRestParameter(parameter) || isRestParameter(taking) ||
		len(function.signature.TypeParameters()) > settings.EmptyLength ||
		!inference.taken.from(parameter.Type(), inference.analyzer.shapeWithin(function.scope, taking.Type())) {
		inference.taken.giveUp(parameter.Type())
	}
}

func (inference *typeInference) giveUp(written *shimast.Node) {
	for symbol := range inference.candidates {
		if mentionsTypeParameter(inference.analyzer, written, symbol) {
			inference.unknown[symbol] = true
		}
	}
}

func (inference *typeInference) namesAny(written *shimast.Node) bool {
	for symbol := range inference.candidates {
		if mentionsTypeParameter(inference.analyzer, written, symbol) {
			return true
		}
	}

	return false
}

// parameterNamed is the type parameter of the callee that an annotation is, or nil.
func (inference *typeInference) parameterNamed(written *shimast.Node) *shimast.Symbol {
	if written.Kind != shimast.KindTypeReference {
		return nil
	}

	symbol := inference.analyzer.checker.GetSymbolAtLocation(written.AsTypeReferenceNode().TypeName)
	if _, found := inference.candidates[symbol]; found {
		return symbol
	}

	return nil
}

func (inference *typeInference) arguments() map[*shimast.Symbol]*shape {
	inferred := map[*shimast.Symbol]*shape{}

	for symbol, passed := range inference.candidates {
		switch {
		case inference.unknown[symbol]:
		case len(passed) > settings.EmptyLength:
			inferred[symbol] = inference.analyzer.unionOf(passed)
		case inference.taken.unknown[symbol]:
		case len(inference.taken.candidates[symbol]) > settings.EmptyLength:
			// What is given to all of these functions has to fit each of them.
			inferred[symbol] = inference.analyzer.intersectionOf(inference.taken.candidates[symbol])
		case inference.unsaid[symbol]:
			inferred[symbol] = freeShape()
		default:
		}
	}

	return inferred
}

// saysTypeArguments reports whether the arguments of a call say every type parameter of
// the callee that an annotation names.
func (prover *prover) saysTypeArguments(
	callee, annotation *shimast.Node, inferred map[*shimast.Symbol]*shape,
) bool {
	return all(callee.TypeParameters(), func(parameter *shimast.Node) bool {
		return inferred[parameter.Symbol()] != nil ||
			!mentionsTypeParameter(prover.analyzer, annotation, parameter.Symbol())
	})
}

// withInferredArguments are the scopes in which the type parameters of a callee stand for
// what a call passes for them. TypeScript knows no conditions, so that of a constraint
// counts as well. One that nothing says and that has no constraint has no condition.
func (analyzer *Analyzer) withInferredArguments(
	callee *shimast.Node, scopes []*typeScope, inferred map[*shimast.Symbol]*shape,
) []*typeScope {
	for _, parameter := range callee.TypeParameters() {
		stands := argumentFor(parameter, inferred)
		if stands == nil {
			continue
		}

		for index, scope := range scopes {
			scopes[index] = scope.inner(parameter.Symbol(), analyzer.allowedArgument(scope, parameter, stands))
		}
	}

	return scopes
}

// argumentFor is what a type parameter stands for, or nil for its constraint.
func argumentFor(parameter *shimast.Node, inferred map[*shimast.Symbol]*shape) *shape {
	stands := inferred[parameter.Symbol()]
	if stands == nil && parameter.AsTypeParameterDeclaration().Constraint == nil {
		return freeShape()
	}

	return stands
}

// allowedArgument is an inferred type argument with the condition of its constraint.
func (analyzer *Analyzer) allowedArgument(scope *typeScope, parameter *shimast.Node, stands *shape) *shape {
	constraint := parameter.AsTypeParameterDeclaration().Constraint
	if constraint == nil || !analyzer.containsContract(constraint) && !analyzer.isOpen(constraint) {
		return stands
	}

	return analyzer.intersectionOf([]*shape{stands, analyzer.shapeWithin(scope, constraint)})
}

// inferredInstance is the type of what new Box(item) makes: the arguments of the
// constructor say the type arguments of the class.
func (prover *prover) inferredInstance(call, class *shimast.Node) *shape {
	inferred := prover.inferredForClass(call, class, nil)

	if len(inferred) < len(class.TypeParameters()) && !prover.tellsTypeArguments(call, class) {
		return nil
	}

	return prover.analyzer.whole(func() *shape {
		return prover.analyzer.shapeInScope(
			prover.analyzer.symbolOfClass(class), class, prover.analyzer.scopeWithInferred(call, class, inferred),
		)
	})
}

// inferredForClass is what the arguments of new say of the type parameters of a class: those of
// its own constructor, or of the one that it inherits. The classes between are extending.
func (prover *prover) inferredForClass(
	call, class *shimast.Node, extending []*shimast.Node,
) map[*shimast.Symbol]*shape {
	if constructor := constructorOf(class); constructor != nil {
		return prover.inferredArguments(call, constructor, class.TypeParameters())
	}

	inferred := map[*shimast.Symbol]*shape{}
	extended := extendedOf(class)

	base := prover.analyzer.extendedClassWith(extended)
	if base == nil || base == class || slices.Contains(extending, base) {
		return inferred
	}

	inherited := prover.inferredForClass(call, base, append(extending, class))

	for _, parameter := range class.TypeParameters() {
		stands := prover.standsForInherited(parameter, extended, base, inherited)
		if len(stands) > settings.EmptyLength {
			inferred[parameter.Symbol()] = prover.analyzer.unionOf(stands)
		}
	}

	return inferred
}

// extendedClassWith is the class that the extends of a class names, or nil when it is not known
// or takes fewer type arguments.
func (analyzer *Analyzer) extendedClassWith(extended *shimast.Node) *shimast.Node {
	if extended == nil {
		return nil
	}

	base := analyzer.classNamed(extended.Expression())
	if base == nil || len(base.TypeParameters()) < len(extended.TypeArguments()) {
		return nil
	}

	return base
}

// standsForInherited are the types that a type parameter of a class stands for, by what is
// inferred for those of the class it extends.
func (prover *prover) standsForInherited(
	parameter, extended, base *shimast.Node, inherited map[*shimast.Symbol]*shape,
) []*shape {
	var stands []*shape

	for index, argument := range extended.TypeArguments() {
		passed := inherited[base.TypeParameters()[index].Symbol()]
		if passed != nil && prover.analyzer.namesParameter(argument, parameter) {
			stands = prover.analyzer.appendAlike(stands, passed)
		}
	}

	return stands
}

// namesParameter reports whether a type is only the name of a type parameter.
func (analyzer *Analyzer) namesParameter(typeNode, parameter *shimast.Node) bool {
	name := referencedName(typeNode)

	return name != nil && resolveTypeSymbol(analyzer.checker, name) == parameter.Symbol()
}

// scopeWithInferred is scopeOfUse with what the arguments of a call say.
func (analyzer *Analyzer) scopeWithInferred(
	call, class *shimast.Node, inferred map[*shimast.Symbol]*shape,
) *typeScope {
	scope := analyzer.scopeOfUse(call, class)

	for _, parameter := range class.TypeParameters() {
		symbol := parameter.Symbol()
		if stands := inferred[symbol]; stands != nil {
			scope.parameters[symbol] = analyzer.allowedArgument(scope, parameter, stands)
			delete(scope.open, symbol)
		}
	}

	scope.shapes = map[*shimast.Node]*shape{}

	return scope
}

// isReadAsList reports whether a type of the standard library is one whose elements are read, and
// of which nothing more is known.
func isReadAsList(name string) bool { return name == iterableName || name == arrayLikeName }
