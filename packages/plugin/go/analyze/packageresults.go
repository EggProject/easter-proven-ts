package analyze

import (
	"cmp"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The project believes a number, text or boolean of an installed package in two places: where it
// calls a function, and where it hands one on to code that calls it. This file finds them by the
// declaration that TypeScript resolved, and not by the form of the code, so that a form that
// nobody thought of is undecided and never believed. Each place that the JavaScript of the
// package does not prove is CP200.

// packageUse is a place where the project believes the result of a function of a package.
type packageUse struct {
	node *shimast.Node
	// function is the one whose proof shows the result, or nil.
	function *packageFunction
	// packageName is the package with the types.
	packageName string
	// doubt is why no function is known whose proof would show the result.
	doubt string
	// isPromise reports whether the types promise something about an argument, as value is number does.
	isPromise bool
}

// addResult adds a call whose result is a number, text or boolean that the types of a package
// state.
func (analyzer *Analyzer) addResult(code *packageCode, call *shimast.Node) {
	signature := analyzer.checker.GetResolvedSignature(call)
	if signature == nil || !analyzer.isBelieved(signature.Declaration()) {
		return
	}

	declaration := signature.Declaration()
	if !analyzer.isScalarType(analyzer.checker.GetTypeAtLocation(call)) && !isAssertion(declaration) {
		return
	}

	imported := analyzer.importOf(code, calleeOf(call))

	switch packageName := newImportedModule("", imported.specifier).packageName; {
	case analyzer.options.Excluded(packageName):
		code.excluded[call] = packageName
	case analyzer.isOwnFunction(calleeOf(call), declaration):
		code.ownFunctions[call] = true
	case isDisbelieved(call, declaration):
		code.disbelieved[call] = true
	default:
		use := analyzer.newPackageUse(code, call, declaration, imported)
		code.uses, code.called[call] = append(code.uses, use), use.function
	}
}

// isOwnFunction reports whether a name is a constant that holds a function written in its place,
// as in const compare: Comparator = (first: number, second: number): number => first - second,
// and its declared type promises nothing about an argument.
func (analyzer *Analyzer) isOwnFunction(callee, declaration *shimast.Node) bool {
	if callee.Kind != shimast.KindIdentifier || predicateOf(declaration) != nil {
		return false
	}

	symbol := analyzer.checker.GetSymbolAtLocation(callee)
	if symbol == nil || len(symbol.Declarations()) != singleDeclaration {
		return false
	}

	constant := symbol.Declarations()[settings.FirstElement]
	if constant.Kind != shimast.KindVariableDeclaration || !isConstantDeclaration(constant) ||
		constant.Initializer() == nil {
		return false
	}

	// An assertion can give the function a type that it does not have.
	written := constant.Initializer()

	return written.Kind == shimast.KindArrowFunction || written.Kind == shimast.KindFunctionExpression
}

// addHandedOn adds a function of a package that the project gives to code which calls it by
// another type, as in amounts.map(priceOf) and priceOf.call(undefined, amount).
func (analyzer *Analyzer) addHandedOn(code *packageCode, node *shimast.Node) {
	if !isHandedOn(node) {
		return
	}

	for _, signature := range analyzer.callSignatures(analyzer.checker.GetTypeAtLocation(node)) {
		if !analyzer.isBelieved(signature.Declaration()) || !analyzer.isBelievedBehind(node, signature) {
			continue
		}

		imported := analyzer.importOf(code, node)
		if !analyzer.options.Excluded(newImportedModule("", imported.specifier).packageName) {
			code.uses = append(code.uses, analyzer.newPackageUse(code, node, signature.Declaration(), imported))
		}
	}
}

// isHandedOn reports whether a node reads a variable or a member and does more with it than to
// call it under its own type or to read a member that calls nothing.
func isHandedOn(node *shimast.Node) bool {
	if !isVariableRead(node) && !isMemberAccess(node) || isTypeNode(node) ||
		callOf(node) != nil && assertionAround(node) == nil {
		return false
	}

	place := placeOf(node)
	if !isMemberAccess(place.Parent) || place.Parent.Expression() != place {
		return true
	}

	name := accessedName(place.Parent)

	return name == nil || callsItsObject(name.Text())
}

// assertionAround is the outermost type assertion around an expression, as in
// priceOf as unknown as (amount: number) => number, or nil. Its type is the one that the code
// behind it sees.
func assertionAround(node *shimast.Node) *shimast.Node {
	var assertion *shimast.Node

	for around := node.Parent; around != nil && skipOuter(around) == node; around = around.Parent {
		if assertedType(around) != nil {
			assertion = around
		}
	}

	return assertion
}

// isVariableRead reports whether a node is the name of a variable in an expression, also as the
// short form of a field.
func isVariableRead(node *shimast.Node) bool {
	return node.Kind == shimast.KindIdentifier && (shimast.IsExpressionNode(node) ||
		node.Parent.Kind == shimast.KindShorthandPropertyAssignment && node.Parent.Name() == node)
}

// callsItsObject reports whether a member of every function calls it, or gives one that does.
func callsItsObject(name string) bool {
	return name == "call" || name == applyMethod || name == bindMethod
}

// isBelievedBehind reports whether code behind a node believes the result of a function that
// stands there. A place that keeps the type of the function loses nothing, because a call
// through it is found by its declaration.
func (analyzer *Analyzer) isBelievedBehind(node *shimast.Node, signature *shimchecker.Signature) bool {
	place := placeOf(node)
	isScalar := analyzer.isScalarType(analyzer.checker.GetReturnTypeOfSignature(signature)) ||
		isAssertion(signature.Declaration())

	if isMemberAccess(place.Parent) && place.Parent.Expression() == place {
		return isScalar
	}

	expected := analyzer.callSignatures(analyzer.typeSeenBehind(node))

	return slices.ContainsFunc(expected, func(asked *shimchecker.Signature) bool {
		if asked.Declaration() == nil {
			return isScalar
		}

		return !analyzer.isBelieved(asked.Declaration()) && !usesNoResult(asked.Declaration()) &&
			(isScalar || analyzer.isScalarType(analyzer.checker.GetReturnTypeOfSignature(asked)))
	})
}

// typeSeenBehind is the type under which the code behind a node sees its value. An assertion to any
// leaves it to the place around the assertion.
func (analyzer *Analyzer) typeSeenBehind(node *shimast.Node) *shimchecker.Type {
	assertion := assertionAround(node)
	if assertion == nil {
		return analyzer.checker.GetContextualType(placeOf(node), wholeContext)
	}

	asserted := analyzer.checker.GetTypeAtLocation(assertion)
	if asserted.Flags()&shimchecker.TypeFlagsAny != noFlags {
		return analyzer.checker.GetContextualType(placeOf(assertion), wholeContext)
	}

	return asserted
}

// usesNoResult reports whether a type of a callback gives nobody its result: it has none, or it
// is a type of the standard library, whose functions convert a result of a type such as boolean
// or string and give a result of a type parameter to their caller.
func usesNoResult(declaration *shimast.Node) bool {
	if declaration.Type() == nil {
		return false
	}

	switch declaration.Type().Kind {
	case shimast.KindVoidKeyword, shimast.KindAnyKeyword, shimast.KindUnknownKeyword:
		return true
	case shimast.KindStringKeyword, shimast.KindNumberKeyword, shimast.KindBooleanKeyword:
		return isStandardLibraryFile(sourceFileOf(declaration))
	default:
		return false
	}
}

// isBelieved reports whether a signature stands in the types of an installed package whose
// JavaScript the project runs. The types of Node.js and Bun describe the runner itself, as the
// standard library of TypeScript does: no JavaScript of a package is behind them.
func (analyzer *Analyzer) isBelieved(declaration *shimast.Node) bool {
	if declaration == nil || !analyzer.isOfForeignPackage(declaration) {
		return false
	}

	name, _ := installedPackage(string(sourceFileOf(declaration).FileName()))

	return !slices.Contains(typesOfRunners(), name)
}

// typesOfRunners are the packages with the types of Node.js and of Bun. Those of Node.js take the
// types of fetch from undici-types
// (https://github.com/DefinitelyTyped/DefinitelyTyped/blob/master/types/node/package.json,
// https://bun.com/docs/typescript).
func typesOfRunners() []string {
	return []string{typesScope + "node", "undici-types", typesScope + "bun", "bun-types"}
}

// isScalarType reports whether every value of a type is a number, text, boolean, bigint or
// symbol, or nothing, and not every one is nothing.
func (analyzer *Analyzer) isScalarType(current *shimchecker.Type) bool {
	const nothing = shimchecker.TypeFlagsVoidLike | shimchecker.TypeFlagsNull

	if current == nil {
		return false
	}

	switch flags := current.Flags(); {
	case flags&shimchecker.TypeFlagsPrimitive != noFlags:
		return flags&nothing == noFlags
	case flags&shimchecker.TypeFlagsUnion != noFlags:
		return !slices.ContainsFunc(current.Types(), func(part *shimchecker.Type) bool {
			return part.Flags()&nothing == noFlags && !analyzer.isScalarType(part)
		}) && slices.ContainsFunc(current.Types(), analyzer.isScalarType)
	case flags&shimchecker.TypeFlagsIntersection != noFlags:
		return slices.ContainsFunc(current.Types(), analyzer.isScalarType)
	case flags&shimchecker.TypeFlagsInstantiable != noFlags:
		constraint := analyzer.checker.GetBaseConstraintOfType(current)

		return constraint != current && analyzer.isScalarType(constraint)
	default:
		return false
	}
}

// isAssertion reports whether a function promises something about its argument when it returns,
// as in asserts value is string. It gives no result, and TypeScript believes the promise.
func isAssertion(declaration *shimast.Node) bool {
	predicate := predicateOf(declaration)

	return predicate != nil && predicate.AsTypePredicateNode().AssertsModifier != nil
}

// isDisbelieved reports whether nobody believes the type of the result of a call, because it is
// dropped or goes at once into a variable of the type unknown, and its declaration promises
// nothing about an argument.
func isDisbelieved(call, declaration *shimast.Node) bool {
	if isAssertion(declaration) {
		return false
	}

	placed := outerParent(call)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindExpressionStatement, shimast.KindVoidExpression:
		return true
	case shimast.KindVariableDeclaration:
		return parent.Initializer() == placed.child && parent.Type() != nil &&
			parent.Type().Kind == shimast.KindUnknownKeyword
	default:
		return false
	}
}

// newPackageUse finds the function of a package that a call calls, or that is handed on, or why
// it is not known.
func (analyzer *Analyzer) newPackageUse(
	code *packageCode, node, declaration *shimast.Node, imported packageImport,
) *packageUse {
	types, _ := installedPackage(string(sourceFileOf(declaration).FileName()))
	use := &packageUse{
		node: node, packageName: cmp.Or(withTypesIn(types), types), function: nil, doubt: "",
		isPromise: predicateOf(declaration) != nil,
	}

	switch {
	case use.isPromise:
		use.doubt = "nothing proves what a type predicate of a package promises about its argument"
	case node.Kind == shimast.KindTaggedTemplateExpression:
		use.doubt = "the prover does not read a function that a tagged template calls"
	case imported.importing == nil:
		use.doubt = "the prover cannot tell which function of the package runs here"
	default:
		returns := analyzer.declaredResult(declaration.Type())
		if !returns.isDecidable() {
			use.doubt = "the prover does not compare the JavaScript with the declared result " +
				nodeText(sourceFileOf(declaration), declaration.Type())

			return use
		}

		use.function = analyzer.functionOfPackage(code, imported, declaration, returns)
	}

	return use
}

// declaredResult is the declared type of a result, with the alias of a package that it names, or
// that a member of a union names, followed.
func (analyzer *Analyzer) declaredResult(declared *shimast.Node) *shape {
	named := analyzer.namedResult(declared)
	if named == nil || named.Kind != shimast.KindUnionType {
		return analyzer.shapeOf(named)
	}

	written := named.AsUnionTypeNode().Types.Nodes
	members := make([]*shape, settings.EmptyLength, len(written))

	for _, member := range written {
		members = append(members, analyzer.shapeOf(analyzer.namedResult(member)))
	}

	if !all(members, (*shape).isDecidable) {
		return analyzer.shapeOf(named)
	}

	return analyzer.namedUnion(members, joinedNames(members, unionSeparator))
}

// namedResult is the type that the aliases of a package stand for. The plugin does not look into
// a type of a package elsewhere, because only here the JavaScript is compared with it.
func (analyzer *Analyzer) namedResult(declared *shimast.Node) *shimast.Node {
	for range settings.MaximumTypeDepth {
		alias := analyzer.simpleAlias(declared)
		if alias == nil {
			break
		}

		declared = alias.Type()
	}

	return declared
}

// simpleAlias is the declaration of the type alias without type parameters that a type names,
// or nil. The name of a condition type names none.
func (analyzer *Analyzer) simpleAlias(declared *shimast.Node) *shimast.Node {
	if declared == nil || analyzer.contractOf(declared) != nil {
		return nil
	}

	name := referencedName(declared)
	if name == nil {
		return nil
	}

	symbol := resolveTypeSymbol(analyzer.checker, name)
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength {
		return nil
	}

	alias := declarationOfType(symbol)
	if !isTypeAlias(alias) || len(alias.TypeParameters()) > settings.EmptyLength {
		return nil
	}

	return alias
}

// functionOfPackage is the function that an imported name stands for, one for all of its calls.
func (analyzer *Analyzer) functionOfPackage(
	code *packageCode, imported packageImport, declaration *shimast.Node, returns *shape,
) *packageFunction {
	name := calledName{imported: imported, declaration: declaration}
	if code.byCall[name] == nil {
		code.byCall[name] = code.add(analyzer.newPackageFunction(imported, declaration, returns))
	}

	return code.byCall[name]
}

// reportUses reports every place whose result the JavaScript of the package neither proves nor
// refutes. A refuted one has its message at the place in the package.
func (analyzer *Analyzer) reportUses() {
	for _, use := range analyzer.packages.uses {
		doubt := packageDoubt{location: "", reason: use.doubt}
		if use.function != nil {
			doubt = use.function.undecided
		}

		if doubt.reason != "" {
			analyzer.reportUse(use, doubt)
		}
	}
}

func (analyzer *Analyzer) reportUse(use *packageUse, doubt packageDoubt) {
	file, function := sourceFileOf(use.node), moduleTopLevel
	if enclosing := enclosingFunction(use.node); enclosing != nil {
		function = functionName(enclosing)
	}

	reason := doubt.reason
	if doubt.location != "" {
		reason = doubt.location + ": " + reason
	}

	analyzer.reportUnproven(file, use.node, &diagnostic.UnprovenReport{
		Location:   analyzer.location(file, use.node),
		Function:   function,
		Obligation: "result of " + nodeText(file, use.node),
		Condition:  "the JavaScript of the package " + use.packageName + " gives what its types declare",
		Hypotheses: nil,
		Reason:     reason,
		Candidate:  "",
		Suggestion: use.suggestion(),
	})
}

// suggestion is a way to write the same without a belief.
func (use *packageUse) suggestion() string {
	switch {
	case use.isPromise:
		return "test the value itself in the project, for example with typeof"
	case use.node.Kind != shimast.KindCallExpression && use.node.Kind != shimast.KindTaggedTemplateExpression:
		return "hand on a function of the project that calls it, stores the result in a const of the type unknown " +
			"and tests it"
	default:
		return "store the result in a const of the type unknown, as in const result: unknown = " +
			"..., and test it with typeof before it is used"
	}
}
