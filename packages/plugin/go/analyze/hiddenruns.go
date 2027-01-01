package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScript does not say which function runs when a value of the type any or Function is called. It
// is one of those that the project gives to a place whose type does not show them, so these are
// collected once, and such a call does what each of them does.

// hiddenRuns are the functions behind the values that do not show them.
type hiddenRuns struct {
	functions []*shimast.Node
	// hasUnknown is set when such a value can also be a function that only its type is known of.
	hasUnknown bool
}

// hiddenRunSearch is the state of collectHiddenRuns.
type hiddenRunSearch struct {
	analyzer *Analyzer
	found    *hiddenRuns
	seen     map[*shimchecker.Type]bool
	compared map[typePair]bool
	added    map[*shimast.Node]bool
}

// collectHiddenRuns finds the functions that the project puts where their type is lost.
func (analyzer *Analyzer) collectHiddenRuns() *hiddenRuns {
	search := &hiddenRunSearch{
		analyzer: analyzer, found: &hiddenRuns{functions: nil, hasUnknown: false},
		seen: map[*shimchecker.Type]bool{}, compared: map[typePair]bool{}, added: map[*shimast.Node]bool{},
	}

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) {
			visitAll(file.AsNode(), search.place)
		}
	}

	return search.found
}

// place compares the type of a value with that of the place which gets it.
func (search *hiddenRunSearch) place(node *shimast.Node) {
	if !shimast.IsExpressionNode(node) || isTypeNode(node) {
		return
	}

	checker := search.analyzer.checker
	if assertedType(node) != nil {
		search.compare(checker.GetTypeAtLocation(node.Expression()), checker.GetTypeAtLocation(node))
	}

	given := checker.GetTypeAtLocation(node)
	if given == nil || given.Flags()&primitiveFlags != noFlags || search.isOnlyShown(node) {
		return
	}

	if expected := checker.GetContextualType(node, wholeContext); expected != nil {
		search.compare(given, expected)
	}
}

// isOnlyShown reports whether a value is an argument that a function of the standard library declares
// as any: console.log(run) gives it to nothing that the project calls.
func (search *hiddenRunSearch) isOnlyShown(node *shimast.Node) bool {
	call := node.Parent
	if call == nil || call.Kind != shimast.KindCallExpression || call.Expression() == node {
		return false
	}

	signature := search.analyzer.checker.GetResolvedSignature(call)
	if signature == nil || !isStandardDeclaration(signature.Declaration()) {
		return false
	}

	parameters := signature.Declaration().Parameters()
	if len(parameters) == settings.EmptyLength {
		return false
	}

	position := min(slices.Index(call.Arguments(), node), len(parameters)-singleArgument)
	declared := parameters[position].Type()

	return declared != nil && !returnsArgument(standardFunctionOf(signature.Declaration())) &&
		slices.Contains([]shimast.Kind{shimast.KindAnyKeyword, shimast.KindUnknownKeyword, shimast.KindArrayType},
			declared.Kind)
}

// returnsArgument reports whether a function of the standard library gives back what it gets as any.
func returnsArgument(function standardFunction) bool {
	return function.owner == objectConstructor || function.owner == reflectNamespace
}

// compare adds the functions of a value that the type of its place does not show.
func (search *hiddenRunSearch) compare(given, expected *shimchecker.Type) {
	pair := typePair{given, expected}
	if given == nil || expected == nil || given == expected || search.compared[pair] ||
		given.Flags()&(primitiveFlags|shimchecker.TypeFlagsAnyOrUnknown) != noFlags {
		return
	}

	search.compared[pair] = true

	if showsNothing(expected) {
		search.add(given)

		return
	}

	for _, property := range shimchecker.Checker_getPropertiesOfType(search.analyzer.checker, given) {
		if !inStandardLibrary(property) {
			search.compareProperty(property, expected)
		}
	}
}

func (search *hiddenRunSearch) compareProperty(property *shimast.Symbol, expected *shimchecker.Type) {
	held := shimchecker.Checker_getTypeOfSymbol(search.analyzer.checker, property)
	if shown := search.analyzer.checker.GetPropertyOfType(expected, property.Name()); shown != nil {
		search.compare(held, shimchecker.Checker_getTypeOfSymbol(search.analyzer.checker, shown))
	} else if expected.Flags()&shimchecker.TypeFlagsObject != noFlags {
		search.add(held)
	}
}

// showsNothing reports whether a type does not show the functions of its values: any, unknown, object
// and Function.
func showsNothing(expected *shimchecker.Type) bool {
	if expected.Flags()&(shimchecker.TypeFlagsAnyOrUnknown|shimchecker.TypeFlagsNonPrimitive) != noFlags {
		return true
	}

	return expected.Symbol() != nil && inStandardLibrary(expected.Symbol()) &&
		slices.Contains(functionOwners(), expected.Symbol().Name())
}

// add adds the functions that a value of a type is, holds or gives back.
func (search *hiddenRunSearch) add(current *shimchecker.Type) {
	if current == nil || search.seen[current] || current.Flags()&primitiveFlags != noFlags {
		return
	}

	search.seen[current] = true

	checker := search.analyzer.checker
	for _, signature := range slices.Concat(
		shimchecker.Checker_getSignaturesOfType(checker, current, shimchecker.SignatureKindCall),
		shimchecker.Checker_getSignaturesOfType(checker, current, shimchecker.SignatureKindConstruct),
	) {
		search.addSignature(signature)
	}

	search.addParts(current)
	search.addProperties(current)
}

func (search *hiddenRunSearch) addParts(current *shimchecker.Type) {
	parts := search.analyzer.typeArguments(current)
	if current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags {
		parts = slices.Concat(current.Types(), parts)
	}

	for _, part := range parts {
		search.add(part)
	}
}

func (search *hiddenRunSearch) addProperties(current *shimchecker.Type) {
	for _, property := range shimchecker.Checker_getPropertiesOfType(search.analyzer.checker, current) {
		if !inStandardLibrary(property) {
			search.add(shimchecker.Checker_getTypeOfSymbol(search.analyzer.checker, property))
		}
	}
}

func (search *hiddenRunSearch) addSignature(signature *shimchecker.Signature) {
	declaration := signature.Declaration()
	if declaration == nil || isStandardDeclaration(declaration) {
		return
	}

	// What a hidden function gives back is hidden, too.
	search.add(shimchecker.Checker_getReturnTypeOfSignature(search.analyzer.checker, signature))

	switch {
	case !search.analyzer.visibleBody(declaration) && !isClass(declaration):
		search.found.hasUnknown = true
	case !search.added[declaration]:
		search.added[declaration] = true
		search.found.functions = append(search.found.functions, declaration)
	default:
	}
}

// hidesCallee reports whether the type of a callee does not show the function that runs.
func (analyzer *Analyzer) hidesCallee(callee *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(callee)

	return current != nil && (current.Flags()&shimchecker.TypeFlagsAny != noFlags ||
		current.Symbol() != nil && slices.Contains(functionOwners(), current.Symbol().Name()) &&
			inStandardLibrary(current.Symbol()))
}

// hiddenCall handles a call whose callee does not show which function it is.
func (walker *ownershipWalker) hiddenCall(node, callee *shimast.Node) {
	if !walker.analyzer.hidesCallee(callee) {
		return
	}

	hidden := walker.analyzer.memberIndex().hiddenRuns()
	for _, function := range hidden.functions {
		walker.runsHidden(node, walker.analyzer.effectsOf(function))
	}

	if hidden.hasUnknown {
		walker.runsHidden(node, anyEffects())
	}
}

func (walker *ownershipWalker) runsHidden(node *shimast.Node, effects *functionEffects) {
	walker.runs(effects)
	walker.writesMeanwhile(node, effects)
}

// runsPassed handles a call of Reflect.construct, Reflect.apply, call or apply: the function that it
// gets runs.
func (walker *ownershipWalker) runsPassed(node, callee *shimast.Node) {
	declaration := walker.analyzer.checker.GetResolvedSignature(node).Declaration()

	passed := indirectCallOf(node, callee, declaration)
	if passed == nil || passed.leaves {
		return
	}

	function, class := walker.analyzer.functionValue(passed.function), walker.analyzer.projectClass(passed.function)

	switch {
	case function != nil && !passed.makes:
		walker.runsHidden(node, walker.analyzer.effectsOf(function))
	case class != nil && passed.makes:
		for _, run := range walker.analyzer.constructionFrom(class, false).runs {
			walker.runsHidden(node, walker.analyzer.effectsOf(run))
		}
	case !walker.analyzer.declaredOutside(walker.analyzer.valueSymbol(passed.function)):
		walker.runsHidden(node, anyEffects())
	default:
	}
}

// runsSpecies handles an array method that makes its result with the constructor of the class of its
// array (https://tc39.es/ecma262/#sec-arrayspeciescreate): every class of the project that extends an
// array can be that class.
func (walker *ownershipWalker) runsSpecies(node *shimast.Node, method string) {
	makers := []string{
		mapMethod, filterMethod, sliceMethod, spliceMethod, concatMethod, flatMapMethod, flatMethod,
	}
	if walker.summary == nil || !slices.Contains(makers, method) {
		return
	}

	for _, member := range walker.analyzer.memberIndex().species() {
		switch {
		case member.declaration == nil:
			walker.runsHidden(node, anyEffects())
		case walker.analyzer.makesArray(member.declaration):
			walker.runsHidden(node, walker.analyzer.effectsOf(member.declaration))
		default:
		}
	}
}

// makesArray reports whether a constructor, or a class without one, makes an array.
func (analyzer *Analyzer) makesArray(constructor *shimast.Node) bool {
	class := constructor
	if !isClass(class) {
		class = classAround(constructor)
	}

	made := shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, class.Symbol())

	return made == nil || analyzer.checker.GetPropertyOfType(made, copyWithinMethod) != nil
}
