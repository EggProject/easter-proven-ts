package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Code whose body the plugin does not see can put a function of its own in the
// place of a method of every object it reaches. So a call of the method can run
// a function that nobody sees (givenMember), as soon as an object of its type
// crosses the border to such code, in one direction or the other. Which object
// it is does not matter.
//
// A function whose type alone is known, such as a parameter or the method of an
// interface, is one of the project unless the project got a function from
// outside as a value. Every function of the project is read, so only then do
// the calls through a type count (collectTypedCalls). Then the calls of the
// method keep their meaning, and the object may not have two holders
// (isMethodReplaced): who gave it away cannot use it any more.

// crossing is a type of which an object crosses the border to code that is not
// visible. Outward, the object comes from the project, so a part whose type
// hides what it is can have any method. Inward, such a part is nothing of the
// project yet: what the project writes into it is found where it is written.
type crossing struct {
	current *shimchecker.Type
	outward bool
	// uncertain is set when the code can also be one of the project.
	uncertain bool
}

// collectCrossing marks the methods of what a node gives to code that is not
// visible, or gets from it.
func (analyzer *Analyzer) collectCrossing(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindCallExpression, shimast.KindNewExpression, shimast.KindTaggedTemplateExpression:
		analyzer.collectCrossingCall(node)
	case shimast.KindJsxElement, shimast.KindJsxSelfClosingElement, shimast.KindJsxFragment:
		// The framework holds what an element holds, and gives it to a component.
		analyzer.sendsOut(elementValues(node), true)
	case shimast.KindIdentifier:
		analyzer.collectOutsideName(node)
	case shimast.KindAsExpression, shimast.KindTypeAssertionExpression:
		analyzer.assertedFromOutside(node)
	case shimast.KindThrowStatement:
		analyzer.collectThrown(skipOuter(node.Expression()))
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		analyzer.collectCrossingWrite(node)
	case shimast.KindClassDeclaration, shimast.KindClassExpression:
		analyzer.collectCrossingClass(node)
	default:
	}
}

// collectOutsideName handles a name that stands for a value from outside.
func (analyzer *Analyzer) collectOutsideName(name *shimast.Node) {
	if symbol := analyzer.valueSymbol(name); symbol != nil && analyzer.comesFromOutside(symbol) {
		analyzer.bringsGetters(analyzer.checker.GetTypeAtLocation(name))
		analyzer.comesIn(name)
		analyzer.bringsName(name)
	}
}

// assertedFromOutside handles a type assertion that gives a value from outside a
// type of the project: window as unknown as Tools.
func (analyzer *Analyzer) assertedFromOutside(asserted *shimast.Node) {
	source := skipOuter(asserted)
	if analyzer.isForeignOrHidden(source) && !analyzer.isFreshFromLibrary(source) {
		analyzer.comesIn(asserted)
		analyzer.bringsIn(analyzer.checker.GetTypeAtLocation(asserted))
	}
}

// collectCrossingCall handles a call that can run code that is not visible: it
// gets the arguments and gives the result. The object of a method is not among
// them: a function that is not visible does with it what the functions of the
// project do that name their this (detachedReceiver).
func (analyzer *Analyzer) collectCrossingCall(node *shimast.Node) {
	switch {
	case !analyzer.runsUnseen(node):
	case analyzer.isTyped(node):
		index := analyzer.effects.members
		index.typedCalls = append(index.typedCalls, node)
	default:
		uncertain := analyzer.declaredInStandardLibrary(node) && !analyzer.storesOutside(node)
		analyzer.sendsOut(writtenValues(node), uncertain)
		analyzer.collectBrought(node)

		if node.Kind != shimast.KindNewExpression && !analyzer.declaredInStandardLibrary(node) {
			analyzer.comesIn(node)
			analyzer.bringsIn(analyzer.checker.GetTypeAtLocation(node))
		}
	}
}

// storesOutside reports whether a function of the standard library stores its
// arguments in an object from outside: queue.push(value), Object.assign(window,
// value).
func (analyzer *Analyzer) storesOutside(call *shimast.Node) bool {
	callee := calleeOf(call)
	if !isMemberAccess(callee) {
		return false
	}

	if receiver := skipOuter(callee.Expression()); !analyzer.namesGlobal(receiver) {
		return analyzer.startsOutside(receiver)
	}

	values := writtenValues(call)

	return len(values) > settings.EmptyLength && analyzer.startsOutside(skipOuter(values[settings.FirstElement]))
}

// collectTypedCalls handles the calls through a type when the project got a
// function from outside.
func (analyzer *Analyzer) collectTypedCalls() {
	index := analyzer.effects.members
	if !index.bringsFunctions {
		return
	}

	for _, call := range index.typedCalls {
		analyzer.sendsOut(writtenValues(call), true)
		analyzer.crosses(crossing{
			current: analyzer.checker.GetTypeAtLocation(call), outward: false, uncertain: true,
		})
	}
}

// writtenValues are the arguments of a call that stand in the code.
func writtenValues(node *shimast.Node) []*shimast.Node {
	return slices.DeleteFunc(slices.Clone(argumentsOf(node)), func(argument *shimast.Node) bool {
		return argument == nil
	})
}

// isTyped reports whether a call shows only the type of the function it runs,
// and the function is not reached through a name that comes from outside.
func (analyzer *Analyzer) isTyped(node *shimast.Node) bool {
	if analyzer.declaredInStandardLibrary(node) || analyzer.callsOutside(node) {
		return false
	}

	return !analyzer.startsOutside(calleeOf(node))
}

// startsOutside reports whether an object is read from a name that comes from
// outside: tools in tools.inner.list.
func (analyzer *Analyzer) startsOutside(value *shimast.Node) bool {
	for isMemberAccess(value) {
		value = skipOuter(value.Expression())
	}

	if value.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := analyzer.valueSymbol(value)

	return analyzer.namesGlobal(value) || analyzer.comesFromOutside(symbol)
}

// bringsIn records that the project gets a function from outside with a value
// of a type.
func (analyzer *Analyzer) bringsIn(brought *shimchecker.Type) {
	index := analyzer.effects.members
	if !index.searchedForFunctions[brought] {
		index.searchedForFunctions[brought] = true
		index.bringsFunctions = index.bringsFunctions || analyzer.holdsFunctions(brought)
	}
}

// holdsFunctions reports whether an object of a type holds a function that the
// standard library does not declare.
func (analyzer *Analyzer) holdsFunctions(brought *shimchecker.Type) bool {
	open := []*shimchecker.Type{brought}
	search := analyzer.newTypeSearch()

	for len(open) > settings.EmptyLength {
		current := open[settings.FirstElement]
		open = open[singleArgument:]

		if hidesObject(current) || search.leaves(current) {
			continue
		}

		search.enter(current)

		if search.isEndless() || analyzer.isCallableItself(current) {
			return true
		}

		open = append(open, analyzer.broughtParts(current)...)
	}

	return false
}

// isCallableItself does not count the parts of a union or an intersection.
func (analyzer *Analyzer) isCallableItself(current *shimchecker.Type) bool {
	return current.Flags()&shimchecker.TypeFlagsUnionOrIntersection == noFlags && analyzer.canTypeBeCalled(current)
}

// broughtParts are the types of what an object holds, without the members the
// standard library declares: its functions replace no method of the project.
func (analyzer *Analyzer) broughtParts(current *shimchecker.Type) []*shimchecker.Type {
	if current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags {
		return current.Types()
	}

	parts := slices.Clone(analyzer.typeArguments(current))

	for _, indexed := range shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current) {
		parts = append(parts, indexed.ValueType())
	}

	for _, property := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, current) {
		if !isDeclaredByStandard(property) {
			parts = append(parts, shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property))
		}
	}

	return parts
}

// bringsName does it for a name that comes from outside: a function that is
// only called there is not brought in.
func (analyzer *Analyzer) bringsName(name *shimast.Node) {
	placed := outerParent(name)
	for placed.parent != nil && isMemberAccess(placed.parent) && placed.parent.Expression() == placed.child {
		placed = outerParent(placed.parent)
	}

	if placed.parent != nil && shimast.IsExpressionNode(name) && !isCalled(placed.child) {
		analyzer.bringsIn(analyzer.checker.GetTypeAtLocation(placed.child))
	}
}

// comesIn marks the methods of a value that code outside the project made.
func (analyzer *Analyzer) comesIn(value *shimast.Node) {
	if current := analyzer.checker.GetTypeAtLocation(value); !hidesObject(current) {
		analyzer.crosses(crossing{current: current, outward: false, uncertain: false})
	}
}

// collectThrown handles a value that is thrown, which any code that called the
// function can catch. A new object is held by nobody else, and an error that
// was caught is found where it is given away (behindName).
func (analyzer *Analyzer) collectThrown(value *shimast.Node) {
	if value.Kind != shimast.KindNewExpression && !analyzer.hidesType(value) {
		analyzer.sendsOut([]*shimast.Node{value}, false)
	}
}

// runsUnseen reports whether a call can run code that is not visible, or gives
// its arguments to an object that such code can hold.
func (analyzer *Analyzer) runsUnseen(node *shimast.Node) bool {
	if analyzer.declaredInStandardLibrary(node) {
		return analyzer.standardSendsOut(node)
	}

	declaration := analyzer.projectCallee(node)

	switch {
	case declaration == nil, node.Kind == shimast.KindTaggedTemplateExpression:
		return declaration == nil || !analyzer.hasVisibleBody(declaration)
	case analyzer.hasVisibleBody(declaration):
		return false
	default:
		return analyzer.functionValue(calleeOf(node)) == nil
	}
}

// hasVisibleBody reports whether a function, or the implementation of its
// overloads, has a body that is visible.
func (analyzer *Analyzer) hasVisibleBody(declaration *shimast.Node) bool {
	return declaration != nil && (analyzer.visibleBody(declaration) ||
		declaration.Symbol() != nil && slices.ContainsFunc(declaration.Symbol().Declarations(), analyzer.visibleBody))
}

// standardSendsOut reports whether a function of the standard library gives its
// arguments to code that is not visible, or stores them in an object that
// shows not what it holds: Function.prototype.call, Reflect.apply,
// Object.assign(window, value), values.push(value) of an unknown[].
func (analyzer *Analyzer) standardSendsOut(node *shimast.Node) bool {
	function := standardFunctionOf(analyzer.checker.GetResolvedSignature(node).Declaration())
	if resumesCode(function) || slices.Contains(functionOwners(), function.owner) {
		return true
	}

	if function.owner == objectConstructor || function.owner == reflectNamespace {
		arguments := argumentsOf(node)

		return len(arguments) > singleArgument &&
			analyzer.isForeignOrHidden(skipOuter(arguments[settings.FirstElement]))
	}

	callee := calleeOf(node)
	if callee == nil || callee.Kind != shimast.KindPropertyAccessExpression || isReading(function) {
		return false
	}

	return slices.ContainsFunc(
		analyzer.typeArguments(analyzer.checker.GetTypeAtLocation(callee.Expression())), hidesObject)
}

// functionObject is the global object that makes a function of a text.
const functionObject = "Function"

// functionOwners are the interfaces of the standard library that declare call,
// apply and bind.
func functionOwners() []string {
	return []string{"CallableFunction", "NewableFunction", functionObject}
}

// sendsOut marks the methods of values that code that is not visible gets, or
// can get when it is uncertain.
func (analyzer *Analyzer) sendsOut(values []*shimast.Node, uncertain bool) {
	for _, value := range values {
		analyzer.behind(spreadValue(value), func(current *shimchecker.Type) {
			analyzer.crosses(crossing{current: current, outward: true, uncertain: uncertain})
		})
	}
}

// collectCrossingWrite handles a value that is written into an object that is
// not of the project, or into a member whose type hides what it holds.
func (analyzer *Analyzer) collectCrossingWrite(target *shimast.Node) {
	value, written := writtenValue(target)

	switch {
	case !written || !analyzer.isForeignOrHidden(target.Expression()) && !analyzer.hidesType(target):
	case value != nil:
		analyzer.sendsOut([]*shimast.Node{value}, false)
	default:
		analyzer.crosses(crossing{
			current: analyzer.checker.GetTypeAtLocation(target), outward: true, uncertain: false,
		})
	}
}

// collectCrossingClass handles a class that gives its objects to code that is
// not visible: a decorator, or the constructor of a class it extends.
func (analyzer *Analyzer) collectCrossingClass(class *shimast.Node) {
	if class.Symbol() == nil {
		return
	}

	if slices.ContainsFunc(class.Members(), isDecorated) || analyzer.extendsUnseen(class) {
		analyzer.crosses(crossing{
			current: shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, class.Symbol()),
			outward: true, uncertain: true,
		})
	}
}

// extendsUnseen reports whether a class extends one that is neither of the
// project nor of the standard library.
func (analyzer *Analyzer) extendsUnseen(class *shimast.Node) bool {
	clauses := class.ClassLikeData().HeritageClauses
	if clauses == nil {
		return false
	}

	return slices.ContainsFunc(extendedTypes(clauses.Nodes), func(extended *shimast.Node) bool {
		current := analyzer.checker.GetTypeAtLocation(extended)

		return current == nil || current.Symbol() == nil ||
			!slices.ContainsFunc(current.Symbol().Declarations(), func(declaration *shimast.Node) bool {
				file := sourceFileOf(declaration)

				return isStandardLibraryFile(file) || analyzer.isProjectFile(file) && !isAmbient(declaration)
			})
	})
}

// comesFromOutside reports whether a name stands for a value the project does
// not make: it is declared without a value, or in a package.
func (analyzer *Analyzer) comesFromOutside(symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()

	return declaration != nil && !isStandardLibraryFile(sourceFileOf(declaration)) &&
		(!analyzer.isProjectFile(sourceFileOf(declaration)) || isAmbient(declaration))
}

// isAmbient reports whether a declaration is written with declare.
func isAmbient(declaration *shimast.Node) bool {
	return declaration.Flags&shimast.NodeFlagsAmbient != noFlags
}

// isForeignOrHidden reports whether the object an expression stands for
// belongs to code outside the project, or can belong to it because its type
// hides what it is.
func (analyzer *Analyzer) isForeignOrHidden(value *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(value)

	if value.Kind == shimast.KindThisKeyword && !analyzer.hidesType(value) {
		// Its type is a type parameter of the class that is written around it.
		return false
	}

	return hidesObject(current) || analyzer.isReferenceType(current) && analyzer.foreignType(current) ||
		analyzer.namesGlobal(value)
}

// namesGlobal reports whether an expression is an object that is there before
// the program starts, such as window. globalThis has no declaration.
func (analyzer *Analyzer) namesGlobal(value *shimast.Node) bool {
	if value.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := analyzer.valueSymbol(value)

	return symbol == nil || symbol.ValueDeclaration() == nil ||
		isStandardLibraryFile(sourceFileOf(symbol.ValueDeclaration()))
}

// crosses marks every member that can be called and is reached through a type of which an object
// crosses the border. A type is searched once for the whole project; a search
// that does not end (typeSearch) marks every member.
func (analyzer *Analyzer) crosses(first crossing) {
	index := analyzer.effects.members
	open := []crossing{first}
	search := analyzer.newTypeSearch()

	for len(open) > settings.EmptyLength {
		current := open[settings.FirstElement]
		open = open[singleArgument:]

		switch {
		case index.crossed[current], search.isNoObject(current.current):
		case search.isEndless():
			analyzer.markCrossed(anyName, first)

			return
		case hidesObject(current.current) && current.outward:
			index.replaced[anyName] = true
		case !hidesObject(current.current):
			search.enter(current.current)
			analyzer.markSearched(current)
			open = append(open, analyzer.crossingParts(current)...)
		default:
		}
	}
}

// markSearched records that an object of a type crossed the border.
func (analyzer *Analyzer) markSearched(found crossing) {
	analyzer.effects.members.crossed[found] = true

	if !found.outward && !found.uncertain {
		analyzer.collectUnseen(found.current)
	}
}

// crossingParts marks the methods of a type and returns what else crosses the
// border with an object of it.
func (analyzer *Analyzer) crossingParts(whole crossing) []crossing {
	var types []*shimchecker.Type
	if whole.current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags {
		types = whole.current.Types()
	} else {
		types = slices.Concat(analyzer.typeArguments(whole.current), analyzer.crossingMembers(whole))
	}

	parts := make([]crossing, settings.EmptyLength, len(types))
	for _, current := range types {
		parts = append(parts, crossing{current: current, outward: whole.outward, uncertain: whole.uncertain})
	}

	return append(parts, analyzer.crossingSignatures(whole)...)
}

// markCrossed marks a member of an object that crossed the border.
func (analyzer *Analyzer) markCrossed(name string, whole crossing) {
	if whole.uncertain {
		analyzer.effects.members.replaced[name] = true
	} else {
		analyzer.effects.members.add(name, calledMember, givenMember())
	}
}

// crossingMembers marks the members of an object that can be called, and
// returns the types of all of them.
func (analyzer *Analyzer) crossingMembers(whole crossing) []*shimchecker.Type {
	var types []*shimchecker.Type

	for _, indexed := range shimchecker.Checker_getIndexInfosOfType(analyzer.checker, whole.current) {
		types = append(types, indexed.ValueType())
	}

	for _, property := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, whole.current) {
		if isDeclaredByPackage(property.ValueDeclaration()) {
			continue
		}

		part := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property)
		if analyzer.canTypeBeCalled(part) {
			analyzer.markCrossed(property.Name(), whole)
		}

		types = append(types, part)
	}

	return types
}

// crossingSignatures returns what crosses the border when a function that
// crossed it is called.
func (analyzer *Analyzer) crossingSignatures(whole crossing) []crossing {
	signatures := append(
		slices.Clone(shimchecker.Checker_getSignaturesOfType(
			analyzer.checker, whole.current, shimchecker.SignatureKindCall)),
		shimchecker.Checker_getSignaturesOfType(
			analyzer.checker, whole.current, shimchecker.SignatureKindConstruct)...)

	var parts []crossing

	for _, signature := range signatures {
		if !isDeclaredByPackage(signature.Declaration()) {
			parts = append(parts, crossing{
				current: shimchecker.Checker_getReturnTypeOfSignature(analyzer.checker, signature),
				outward: whole.outward, uncertain: whole.uncertain,
			})
			parts = append(parts, analyzer.crossingParameters(signature, whole)...)
		}
	}

	return parts
}

// crossingParameters returns the parameters of a function that crossed the
// border: its result goes the way of the function, its arguments the other way.
func (analyzer *Analyzer) crossingParameters(signature *shimchecker.Signature, function crossing) []crossing {
	if !function.outward && !analyzer.hasVisibleBody(signature.Declaration()) {
		// The project calls it, and each call shows what it gets.
		return nil
	}

	parts := make([]crossing, settings.EmptyLength, len(signature.Parameters()))

	for _, parameter := range signature.Parameters() {
		current := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, parameter)
		parts = append(parts, crossing{
			current: current, outward: !function.outward, uncertain: function.uncertain,
		})

		if function.outward {
			analyzer.bringsIn(current)
		}
	}

	return parts
}

// isDeclaredByStandard reports whether a member is one of the standard library,
// which replaces no method of the project.
func isDeclaredByStandard(member *shimast.Symbol) bool {
	return member.ValueDeclaration() != nil && isStandardLibraryFile(sourceFileOf(member.ValueDeclaration()))
}

// isDeclaredByPackage reports whether a member is declared by the standard
// library or by a package, whose types name no type of the project.
func isDeclaredByPackage(declaration *shimast.Node) bool {
	if declaration == nil {
		return false
	}

	file := sourceFileOf(declaration)
	_, installed := installedPackage(string(file.FileName()))

	return installed || isStandardLibraryFile(file)
}
