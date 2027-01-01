package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// genericResult maps the arguments of a generic call to its result. For a
// callee whose return type is one of its own type parameters Type, the result is
// one of the arguments passed to parameters of type Type (or to a rest parameter
// of type Type[]): a function generic in Type cannot make a new Type value. A cast to
// Type inside the callee breaks this; the exit check of the caller still runs.
func (prover *prover) genericResult(
	node, declaration *shimast.Node,
	calleeName string,
	arguments []value,
) (value, bool) {
	typeParameter := ownTypeParameter(prover.analyzer, declaration, declaration.Type())
	if typeParameter == nil || !prover.analyzer.givesOnlyArguments(declaration) {
		return unknownValue(), false
	}

	sort, found := prover.analyzer.sortOfType(node)
	if !found {
		return unknownValue(), false
	}

	sources, known := prover.genericSources(declaration, typeParameter, sort, arguments)
	if !known || len(sources) == settings.EmptyLength {
		return unknownValue(), false
	}

	result := prover.freshVariable(sort)

	options := make([]smt.Term, settings.EmptyLength, len(sources))
	for _, source := range sources {
		options = append(options, smt.Equal(result, source))
	}

	prover.hypotheses = append(prover.hypotheses, smt.Or(options...))
	prover.hypothesisText = append(
		prover.hypothesisText,
		calleeName+"(...): one of its arguments of type "+typeParameter.Name(),
	)

	return scalarValue(result), true
}

// genericSources returns the arguments a generic call can return, or false
// when the type parameter also flows in another way.
func (prover *prover) genericSources(
	declaration *shimast.Node,
	typeParameter *shimast.Symbol,
	sort smt.Sort,
	arguments []value,
) ([]smt.Term, bool) {
	var sources []smt.Term

	givers := prover.analyzer.typeParametersGiving(declaration, typeParameter)

	for index, parameter := range argumentParameters(declaration) {
		parameterType := parameter.AsParameterDeclaration().Type
		if parameterType == nil || !slices.ContainsFunc(slices.Collect(maps.Keys(givers)),
			func(giver *shimast.Symbol) bool { return mentionsTypeParameter(prover.analyzer, parameterType, giver) }) {
			continue
		}

		passed, known := genericArguments(prover.analyzer, declaration, parameter, givers, arguments, index)
		terms, scalar := scalarTerms(passed, sort)

		if !known || !scalar {
			return nil, false
		}

		sources = append(sources, terms...)
	}

	return sources, true
}

// typeParametersGiving are the type parameters of a declaration whose values can give one of a
// type parameter: itself, and each one whose constraint names one of them. It is true for one
// whose values are such values, Other extends Type, and false for one that can only hold them,
// Other extends { value: Type }.
func (analyzer *Analyzer) typeParametersGiving(
	declaration *shimast.Node, typeParameter *shimast.Symbol,
) map[*shimast.Symbol]bool {
	givers := map[*shimast.Symbol]bool{typeParameter: true}

	// Each round finds one more or is the last one.
	for range declaration.TypeParameters() {
		for _, parameter := range declaration.TypeParameters() {
			constraint := parameter.AsTypeParameterDeclaration().Constraint
			if _, found := givers[parameter.Symbol()]; !found && analyzer.namesGiver(constraint, givers) {
				givers[parameter.Symbol()] = givers[ownTypeParameter(analyzer, declaration, constraint)]
			}
		}
	}

	return givers
}

// namesGiver reports whether a constraint names one of the type parameters. The name of a member,
// as in keyof Type, is no value of the type.
func (analyzer *Analyzer) namesGiver(constraint *shimast.Node, givers map[*shimast.Symbol]bool) bool {
	if constraint == nil || isKeyof(constraint) {
		return false
	}

	for giver := range givers {
		if mentionsTypeParameter(analyzer, constraint, giver) {
			return true
		}
	}

	return false
}

// scalarTerms returns the terms of values, or false when one of them is not
// a known value of the sort.
func scalarTerms(values []value, sort smt.Sort) ([]smt.Term, bool) {
	terms := make([]smt.Term, settings.EmptyLength, len(values))
	for _, argument := range values {
		if !argument.isScalar() || argument.term.Sort != sort {
			return nil, false
		}

		terms = append(terms, argument.term)
	}

	return terms, true
}

// genericArguments returns the arguments passed to a parameter of type Type or
// to a rest parameter of type Type[], or false when Type flows in through a
// callback, an object or an array: the possible results are not known then.
func genericArguments(
	analyzer *Analyzer,
	declaration, parameter *shimast.Node,
	givers map[*shimast.Symbol]bool,
	arguments []value,
	index int,
) ([]value, bool) {
	parameterType := parameter.AsParameterDeclaration().Type

	if parameter.AsParameterDeclaration().DotDotDotToken == nil {
		if !givers[ownTypeParameter(analyzer, declaration, parameterType)] {
			return nil, false
		}

		if index >= len(arguments) {
			return nil, false
		}

		return arguments[index : index+singleArgument], true
	}

	if parameterType.Kind == shimast.KindArrayType &&
		givers[ownTypeParameter(analyzer, declaration, parameterType.AsArrayTypeNode().ElementType)] {
		return arguments[min(index, len(arguments)):], true
	}

	return nil, false
}

// ownTypeParameter returns the type parameter of declaration that typeNode
// names directly, or nil.
func ownTypeParameter(analyzer *Analyzer, declaration, typeNode *shimast.Node) *shimast.Symbol {
	if typeNode == nil || typeNode.Kind != shimast.KindTypeReference {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(typeNode.AsTypeReferenceNode().TypeName)
	if symbol == nil || symbol.Flags()&shimast.SymbolFlagsTypeParameter == noFlags {
		return nil
	}

	for _, parameter := range declaration.TypeParameters() {
		if analyzer.checker.GetSymbolAtLocation(parameter.Name()) == symbol {
			return symbol
		}
	}

	return nil
}

func mentionsTypeParameter(analyzer *Analyzer, typeNode *shimast.Node, typeParameter *shimast.Symbol) bool {
	found := false

	var visit func(node *shimast.Node)

	visit = func(node *shimast.Node) {
		if found {
			return
		}

		if node.Kind == shimast.KindTypeReference &&
			analyzer.checker.GetSymbolAtLocation(node.AsTypeReferenceNode().TypeName) == typeParameter {
			found = true

			return
		}

		node.ForEachChild(func(child *shimast.Node) bool {
			visit(child)

			return false
		})
	}
	visit(typeNode)

	return found
}

// argumentShape is the declared type of a parameter at a call. It is no type the
// plugin can check when it depends on an object that is not followed, and it is
// every type it can be when the object has one of several types.
func (prover *prover) argumentShape(parameter, call *shimast.Node) *shape {
	scopes, known := prover.callScopes(call, parameter.Parent)
	if !known && prover.isUnexplainedPackage(parameter, call) {
		return prover.analyzer.shownParameter(parameter, call)
	}

	if parameter.Type() != nil && (!known && prover.isUnexplainedArgument(parameter, call) ||
		prover.analyzer.isOpen(parameter.Type()) && prover.analyzer.hidesTypeArguments(call)) {
		return newShape(shapeUnsupported, nodeText(sourceFileOf(parameter), parameter.Type()))
	}

	return prover.analyzer.intersectionOf(prover.analyzer.shapesWithin(scopes, parameter.Type()))
}

// isUnexplainedArgument reports whether the type that a parameter has at a call cannot be told
// although it can have a condition.
func (prover *prover) isUnexplainedArgument(parameter, call *shimast.Node) bool {
	return (prover.analyzer.projectFiles.has(sourceFileOf(parameter)) || prover.isOnUnknownResult(call)) &&
		prover.isUnexplained(call, parameter.Parent, parameter.Type()) &&
		!prover.isObjectWithoutContract(calleeOf(call)) && !prover.asksForLiteral(parameter, call)
}

// isUnexplainedPackage is isUnexplainedArgument for a function that a package declares.
func (prover *prover) isUnexplainedPackage(parameter, call *shimast.Node) bool {
	file := sourceFileOf(parameter)

	return parameter.Type() != nil && !prover.analyzer.projectFiles.has(file) && !isStandardLibraryFile(file) &&
		prover.isUnexplained(call, parameter.Parent, parameter.Type()) &&
		!prover.isObjectWithoutContract(calleeOf(call)) && !prover.asksForLiteral(parameter, call)
}

// shownParameter is the type that TypeScript gives a parameter at a call, as far as it shows which
// conditions it has: memo(Price) takes what Price takes.
func (analyzer *Analyzer) shownParameter(parameter, call *shimast.Node) *shape {
	index := slices.Index(argumentParameters(parameter.Parent), parameter)
	name := nodeText(sourceFileOf(parameter), parameter.Type())

	taken := analyzer.checker.GetResolvedSignature(call).Parameters()
	if index == notFound || index >= len(taken) {
		return newShape(shapeUnsupported, name)
	}

	shown := analyzer.inferredShape(
		shimchecker.Checker_getTypeOfSymbol(analyzer.checker, taken[index]), name, inferredFrom{
			conditions: analyzer.takesContract(calleeOf(call)),
			around:     map[*shimchecker.Type]bool{}, known: map[*shimchecker.Type]*shape{},
		})
	if shown.unresolved && !shown.contractFree {
		return newShape(shapeUnsupported, name)
	}

	return shown
}

// takesContract reports whether a function, or one that it was made from, has a condition: memo(Price)
// takes what Price takes.
func (analyzer *Analyzer) takesContract(function *shimast.Node) bool {
	function = skipOuter(function)
	if function.Kind == shimast.KindIdentifier {
		if made := constantInitializer(analyzer.valueSymbol(function)); made != nil {
			return analyzer.takesContract(made)
		}
	}

	if isCall(function) && slices.ContainsFunc(function.Arguments(), analyzer.takesContract) {
		return true
	}

	return analyzer.containsContract(function) || slices.ContainsFunc(
		analyzer.declaredFunctions(analyzer.checker.GetTypeAtLocation(function)), func(declared *shape) bool {
			return slices.ContainsFunc(askedParameters(declared), func(parameter *shimast.Node) bool {
				return analyzer.containsContract(parameter.Type())
			})
		})
}

// isOnUnknownResult reports whether a method is called on an unknown result. The library takes a
// Type there, as push does, and nothing says its condition.
func (prover *prover) isOnUnknownResult(call *shimast.Node) bool {
	callee := calleeOf(call)

	return isMemberAccess(callee) && prover.isUnknownResult(callee.Expression())
}

// isUnknownResult reports whether an expression is, or is a constant that holds, what a generic
// function of the project gives, when the call does not say its type arguments in a way that is
// followed.
func (prover *prover) isUnknownResult(expression *shimast.Node) bool {
	made := skipOuter(expression)
	if made.Kind == shimast.KindIdentifier {
		if made = constantInitializer(prover.symbolOf(made)); made == nil {
			return false
		}

		made = skipOuter(made)
	}

	if outerAssertion(expression) != nil || !isCall(made) || prover.objectType(expression) != nil {
		return false
	}

	return prover.analyzer.hidesTypeArguments(made) ||
		made.Kind == shimast.KindCallExpression && prover.analyzer.projectCallee(made) != nil
}

// asksForLiteral reports whether TypeScript has worked out that a parameter takes
// only certain values at a call ("up" | "down", true, null). Such a type has no
// condition that TypeScript does not show, as number and string can have.
func (prover *prover) asksForLiteral(parameter, call *shimast.Node) bool {
	if prover.analyzer.takesArgumentType(parameter.Parent, parameter.Type()) {
		return false
	}

	index := slices.Index(argumentParameters(parameter.Parent), parameter)
	taken := prover.analyzer.checker.GetResolvedSignature(call).Parameters()

	return index != notFound && index < len(taken) &&
		onlyLiterals(shimchecker.Checker_getTypeOfSymbol(prover.analyzer.checker, taken[index]))
}

// takesArgumentType reports whether an annotation names a type parameter of its callee
// that is inferred from the argument, so that a literal there says nothing of what is
// asked for. A key of an object has no condition.
func (analyzer *Analyzer) takesArgumentType(callee, annotation *shimast.Node) bool {
	return slices.ContainsFunc(callee.TypeParameters(), func(parameter *shimast.Node) bool {
		constraint := parameter.AsTypeParameterDeclaration().Constraint

		return constraint != nil && !isKeyof(constraint) &&
			mentionsTypeParameter(analyzer, annotation, parameter.Symbol())
	})
}

func onlyLiterals(current *shimchecker.Type) bool {
	const literal = shimchecker.TypeFlagsLiteral | shimchecker.TypeFlagsUndefined | shimchecker.TypeFlagsNull |
		shimchecker.TypeFlagsVoid

	if current.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		return all(current.Types(), onlyLiterals)
	}

	return current.Flags()&literal != noFlags
}

// shapesWithin are the shapes of an annotation in each of the scopes.
func (analyzer *Analyzer) shapesWithin(scopes []*typeScope, annotation *shimast.Node) []*shape {
	var shapes []*shape
	for _, scope := range scopes {
		shapes = analyzer.appendAlike(shapes, analyzer.shapeWithin(scope, annotation))
	}

	return shapes
}

// callScopes are what the type parameters stand for in the declaration of a
// callee at a call: the type of the object says it for those around a method, and
// the type arguments written in the call for those of the callee. It reports
// false when nothing that the plugin follows says it.
func (prover *prover) callScopes(call, callee *shimast.Node) ([]*typeScope, bool) {
	if callee.Kind == shimast.KindConstructor {
		scope, known := prover.constructorScope(call, callee)

		return []*typeScope{scope}, known
	}

	scopes := prover.methodScopes(call, callee)

	known := len(scopes) > settings.EmptyLength
	if !known {
		scopes = []*typeScope{nil}
	}

	return prover.analyzer.withCalleeConstraints(callee, prover.withWrittenArguments(call, callee, scopes)), known
}

// withCalleeConstraints are the scopes in which a type parameter of a callee that stands
// for no written type has what its constraint allows there: put<Kind extends Type>
// of a Box<PositiveNumber> takes a PositiveNumber.
func (analyzer *Analyzer) withCalleeConstraints(callee *shimast.Node, scopes []*typeScope) []*typeScope {
	for _, parameter := range callee.TypeParameters() {
		constraint := parameter.AsTypeParameterDeclaration().Constraint
		if constraint == nil || !analyzer.isOpen(constraint) {
			continue
		}

		for index := range scopes {
			scopes[index] = analyzer.withConstraintOf(scopes[index], parameter.Symbol(), constraint)
		}
	}

	return scopes
}

// withConstraintOf is a scope in which a type parameter that has no type yet stands for
// what its constraint allows.
func (analyzer *Analyzer) withConstraintOf(
	scope *typeScope, symbol *shimast.Symbol, constraint *shimast.Node,
) *typeScope {
	if scope == nil || scope.parameters[symbol] != nil {
		return scope
	}

	return scope.inner(symbol, analyzer.shapeWithin(scope, constraint))
}

// withWrittenArguments are the scopes with the type arguments that are written
// in a call. What a constructor of a package takes, such as the Iterable of a
// Map, is not proven
// (https://github.com/EggProject/easter-proven-ts/issues/36).
func (prover *prover) withWrittenArguments(call, callee *shimast.Node, scopes []*typeScope) []*typeScope {
	use := prover.analyzer.instantiationOf(call)
	if len(use.TypeArguments()) == settings.EmptyLength ||
		len(callee.TypeParameters()) < len(use.TypeArguments()) ||
		call.Kind == shimast.KindNewExpression && !prover.analyzer.projectFiles.has(sourceFileOf(callee)) {
		return scopes
	}

	written := prover.analyzer.scopeOfUse(use, callee)
	for index := range scopes {
		for _, parameter := range callee.TypeParameters() {
			argument := written.parameters[parameter.Symbol()]
			scopes[index] = prover.analyzer.withArgument(scopes[index], parameter, argument)
		}

		maps.Copy(scopes[index].open, written.open)
	}

	return scopes
}

// withArgument is a scope in which a type parameter of a callee stands for its type
// argument. put<number>() of a Box<PositiveNumber> still takes a PositiveNumber when Type is
// the constraint, because TypeScript accepts number there.
func (analyzer *Analyzer) withArgument(scope *typeScope, parameter *shimast.Node, stands *shape) *typeScope {
	constraint := parameter.AsTypeParameterDeclaration().Constraint
	if scope != nil && constraint != nil && analyzer.isOpen(constraint) {
		stands = analyzer.allowedArgument(scope, parameter, stands)
	}

	return scope.inner(parameter.Symbol(), stands)
}

// constructorScope is what the type parameters of a class stand for where an
// object of it, or of a class that extends it, is made. TypeScript infers those
// that are not written from the arguments, and no condition is among them. It
// reports false when it does not find the way from one class to the other.
func (prover *prover) constructorScope(call, constructor *shimast.Node) (*typeScope, bool) {
	use := call
	if call.Kind == shimast.KindCallExpression {
		use = extendedNode(call)
	}

	return prover.analyzer.scopeOfClass(use, constructor.Parent, nil)
}

// scopeOfClass is what the type parameters of a class stand for at a use of it,
// or of a class that extends it. The use can be nil, and stands in the scope outer.
func (analyzer *Analyzer) scopeOfClass(use, wanted *shimast.Node, outer *typeScope) (*typeScope, bool) {
	if use == nil {
		return nil, false
	}

	class := analyzer.classNamed(calleeOf(use))
	if class == nil || outer.uses(class) > settings.EmptyLength {
		return nil, false
	}

	var scope *typeScope

	analyzer.within(outer, func() { scope = analyzer.scopeOfUse(use, class) })

	if class == wanted {
		return scope, true
	}

	return analyzer.scopeOfClass(extendedOf(class), wanted, scope)
}

// isUnexplained reports whether an annotation of a callee names a type parameter
// of something around the callee, or the type this, and nothing at the call says
// what it stands for. Inside of its own declaration it stands for itself.
func (prover *prover) isUnexplained(call, callee, annotation *shimast.Node) bool {
	return prover.namesUnexplained(call, callee, annotation) ||
		!prover.analyzer.writesTypeArguments(call) && prover.hasUnexplainedConstraint(call, callee, annotation)
}

// namesUnexplained is isUnexplained for what the annotation itself names.
func (prover *prover) namesUnexplained(call, callee, annotation *shimast.Node) bool {
	accessed := calleeOf(call)
	isOfAnotherObject := isMemberAccess(accessed) && skipOuter(accessed.Expression()).Kind != shimast.KindThisKeyword

	isOfThis := isMemberAccess(accessed) && !isOfAnotherObject
	if !isOfThis && prover.analyzer.thisIn(annotation) != nil {
		return true
	}

	return prover.analyzer.namesOpen(annotation, func(declaration *shimast.Node) bool {
		return !isInside(declaration, callee) && (isOfAnotherObject || !isInside(call, declaration.Parent))
	})
}

// hasUnexplainedConstraint is isUnexplained for the constraints of the type parameters of
// the callee itself, which stand for no more than that. A constraint can name only a
// type parameter before its own here, so that this ends.
func (prover *prover) hasUnexplainedConstraint(call, callee, annotation *shimast.Node) bool {
	return slices.ContainsFunc(callee.TypeParameters(), func(parameter *shimast.Node) bool {
		constraint := parameter.AsTypeParameterDeclaration().Constraint

		return constraint != nil && !isInside(annotation, parameter) &&
			mentionsTypeParameter(prover.analyzer, annotation, parameter.Symbol()) &&
			prover.isUnexplained(call, callee, constraint)
	})
}
