package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The functions of the standard library that write a member under a name they
// get, and where they get its value.
const (
	definePropertyMethod   = "defineProperty"
	definePropertiesMethod = "defineProperties"
	fromEntriesMethod      = "fromEntries"
	createMethod           = "create"
	setPrototypeMethod     = "setPrototypeOf"
	proxyClass             = "Proxy"
	revocableMethod        = "revocable"
	descriptorPosition     = 2
)

// superName is the name under which the constructor that super(...) runs can
// be replaced, and prototypeName the member that replaces it. evalFunction runs
// a text as code.
const (
	superName     = "super"
	prototypeName = "__proto__"
	evalFunction  = "eval"
)

// memberWriters are the functions that write a member under a name they get or
// change the prototype: the functions of Object and Reflect that reach
// DefinePropertyOrThrow, CreateDataPropertyOrThrow or [[SetPrototypeOf]] with
// a name or a prototype of the caller, the class Proxy, and the accessors of
// Annex B of ECMAScript, which TypeScript does not declare.
func memberWriters() []string {
	return append(sharedWriters(),
		definePropertyMethod, definePropertiesMethod, setPrototypeMethod, proxyClass, revocableMethod,
		"__defineGetter__", "__defineSetter__")
}

// sharedWriters are the functions of memberWriters whose names functions of
// packages often have: such a name alone shows no writer.
func sharedWriters() []string { return []string{fromEntriesMethod, setMethod, createMethod} }

// writerOwners are the objects of the standard library that have the functions
// of memberWriters.
func writerOwners() []string {
	return []string{"Object", "Reflect", proxyClass}
}

// codeMakers run a text as code, which can do everything.
func codeMakers() []string {
	return []string{evalFunction, "Function"}
}

// collectLibraryWrite adds the functions that a function of the standard
// library puts in the place of a member under a name it gets. What
// Object.assign, Object.create and a changed prototype give an object is
// written under its name somewhere; a changed prototype of a class also
// changes the constructor super(...) runs.
func (analyzer *Analyzer) collectLibraryWrite(node *shimast.Node) {
	name := writerName(calleeOf(node))
	if !slices.Contains(memberWriters(), name) {
		return
	}

	if !analyzer.declaredInStandardLibrary(node) {
		if analyzer.projectCallee(node) == nil &&
			(!slices.Contains(sharedWriters(), name) || isCalledOnWriter(calleeOf(node))) {
			analyzer.addUnderAnyName()
		}

		return
	}

	owner := standardFunctionOf(analyzer.checker.GetResolvedSignature(node).Declaration()).owner
	if owner == proxyConstructor || owner == objectConstructor || owner == reflectNamespace {
		analyzer.collectWrites(name, node)
	}
}

// isCalledOnWriter reports whether a function is a member of an object of
// writerOwners, whatever type an assertion gives it.
func isCalledOnWriter(callee *shimast.Node) bool {
	if !isMemberAccess(callee) {
		return false
	}

	owner := skipOuter(callee.Expression())

	return owner.Kind == shimast.KindIdentifier && slices.Contains(writerOwners(), owner.Text())
}

// collectWrites adds what a call of a function of memberWriters writes.
func (analyzer *Analyzer) collectWrites(name string, node *shimast.Node) {
	arguments := node.Arguments()

	switch {
	case slices.ContainsFunc(arguments, isSpread):
		analyzer.addUnderAnyName()
	case name == proxyClass, name == revocableMethod:
		analyzer.collectTraps(arguments)
	case name == setPrototypeMethod:
		analyzer.effects.members.add(superName, calledMember, unknownFunction())
	case name == fromEntriesMethod:
		if analyzer.holdsCallable(node) {
			analyzer.effects.members.add(anyName, calledMember, unknownFunction())
		}
	case name == createMethod && len(arguments) <= singleArgument:
	case name == definePropertiesMethod, name == createMethod:
		analyzer.collectDescriptors(arguments)
	case len(arguments) > descriptorPosition:
		analyzer.collectNamedWrite(name, arguments)
	default:
		analyzer.addUnderAnyName()
	}
}

func isSpread(argument *shimast.Node) bool { return argument.Kind == shimast.KindSpreadElement }

// collectNamedWrite adds what Object.defineProperty, Reflect.defineProperty and
// Reflect.set write.
func (analyzer *Analyzer) collectNamedWrite(writer string, arguments []*shimast.Node) {
	name, known := analyzer.nameOfKey(arguments[singleArgument])
	if !known {
		name = anyName
	}

	target := analyzer.writtenInto(arguments[settings.FirstElement], name)

	if writer == definePropertyMethod {
		analyzer.collectDescriptor(target, arguments[descriptorPosition])
	} else {
		analyzer.collectValue(target, calledMember, arguments[descriptorPosition])
	}
}

// writtenMember is a member that a function of the library writes.
type writtenMember struct {
	name string
	// placed is set when the object can be one the library made.
	placed bool
	// written is set when the object is not proven to be one of the project.
	written bool
}

func (analyzer *Analyzer) writtenInto(object *shimast.Node, name string) writtenMember {
	return writtenMember{name: name, placed: analyzer.isPlacedIn(object), written: !analyzer.isOwnPlace(object)}
}

// isOwnPlace reports whether an expression is proven to be an object the
// project made: a literal, or the instance of a class that extends none from
// outside the project.
func (analyzer *Analyzer) isOwnPlace(object *shimast.Node) bool {
	object = skipOuter(object)

	switch object.Kind {
	case shimast.KindObjectLiteralExpression:
		return true
	case shimast.KindThisKeyword:
		member := functionAround(object)
		for member != nil && member.Kind == shimast.KindArrowFunction {
			member = functionAround(member)
		}

		return member != nil && isClass(member.Parent) && !isStatic(member) && !analyzer.leavesProject(member.Parent)
	default:
		return false
	}
}

// collectMove finds a function of the library that gives an object the
// members of another one, so that a function written into a class or a literal
// can stand in an object of the library.
func (analyzer *Analyzer) collectMove(node *shimast.Node) {
	arguments := node.Arguments()
	moves := false

	switch writerName(calleeOf(node)) {
	case setPrototypeMethod:
		moves = true
	case createMethod:
		moves = len(arguments) > settings.EmptyLength &&
			skipOuter(arguments[settings.FirstElement]).Kind != shimast.KindNullKeyword
	case assignMethod:
		moves = len(arguments) > settings.EmptyLength && !analyzer.isOwnPlace(arguments[settings.FirstElement])
	case "construct":
		// The third argument has the prototype of the object.
		moves = len(arguments) > descriptorPosition || slices.ContainsFunc(arguments, isSpread)
	default:
	}

	analyzer.effects.members.moves = analyzer.effects.members.moves || moves && isCalledOnWriter(calleeOf(node))
}

// writerName is the last name of a callee, or "" for another expression.
func writerName(callee *shimast.Node) string {
	switch callee.Kind {
	case shimast.KindPropertyAccessExpression:
		return callee.Name().Text()
	case shimast.KindIdentifier:
		return callee.Text()
	default:
		return ""
	}
}

// collectWriterUse finds a use of Object, Reflect or Proxy that does not show
// which of their functions is called where: const define =
// Object.defineProperty, Object[name], call(Reflect); and a text that is run as
// code.
func (analyzer *Analyzer) collectWriterUse(identifier *shimast.Node) {
	owner := slices.Contains(writerOwners(), identifier.Text())
	if !owner && !slices.Contains(codeMakers(), identifier.Text()) || isDeclarationName(identifier) {
		return
	}

	if owner && !analyzer.showsWriter(identifier) || !owner && isCalled(identifier) {
		analyzer.addUnderAnyName()
	}
}

// showsWriter reports whether a use of an object of writerOwners shows which
// of its functions is called.
func (analyzer *Analyzer) showsWriter(identifier *shimast.Node) bool {
	placed := outerParent(identifier)

	switch {
	case placed.parent == nil, isTypeNode(placed.parent),
		placed.parent.Kind == shimast.KindExpressionWithTypeArguments, isCalled(identifier):
		return true
	case placed.parent.Kind == shimast.KindBinaryExpression:
		return !isAssignmentOperator(placed.parent.AsBinaryExpression().OperatorToken.Kind)
	case isMemberAccess(placed.parent) && placed.parent.Expression() == placed.child:
		name, known := analyzer.accessedName(placed.parent)

		return known && !slices.Contains(memberWriters(), name) ||
			placed.parent.Kind == shimast.KindPropertyAccessExpression && isCalled(placed.parent)
	default:
		return false
	}
}

// isCalled reports whether an expression is the callee of a call or of new.
func isCalled(node *shimast.Node) bool {
	placed := outerParent(node)

	return placed.parent != nil &&
		(placed.parent.Kind == shimast.KindCallExpression || placed.parent.Kind == shimast.KindNewExpression) &&
		placed.parent.Expression() == placed.child
}

// collectGiven marks the members of an object that code outside the project
// gets: it can put a function of its own in their place.
func (analyzer *Analyzer) collectGiven(node *shimast.Node) {
	if analyzer.declaredInStandardLibrary(node) || node.Expression().Kind == shimast.KindSuperKeyword {
		return
	}

	declaration := analyzer.projectCallee(node)
	if declaration != nil && (declaration.Kind != shimast.KindFunctionDeclaration || declaration.Body() != nil) {
		return
	}

	for _, argument := range node.Arguments() {
		analyzer.givenType(analyzer.checker.GetTypeAtLocation(argument))
	}
}

// givenType marks every member that can be called and is reached through a
// type. A type is searched once for the whole project; a search that does not
// end within settings.MaximumSearchedTypes marks every member.
func (analyzer *Analyzer) givenType(given *shimchecker.Type) {
	index := analyzer.effects.members
	open := []*shimchecker.Type{given}
	searched := settings.EmptyLength

	for len(open) > settings.EmptyLength {
		current := open[settings.FirstElement]
		open = open[singleArgument:]

		if current == nil || index.given[current] || !analyzer.isReferenceType(current) {
			continue
		}

		searched++
		if searched > settings.MaximumSearchedTypes {
			index.add(anyName, calledMember, unknownFunction())

			return
		}

		index.given[current] = true
		open = append(open, analyzer.givenParts(current)...)
	}
}

// givenParts marks the members of a type of the project that can be called,
// and returns the types of what else a value of the type holds.
func (analyzer *Analyzer) givenParts(current *shimchecker.Type) []*shimchecker.Type {
	if current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags {
		return current.Types()
	}

	parts := slices.Clone(analyzer.typeArguments(current))

	for _, property := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, current) {
		// The property prototype of a class has no declaration.
		declaration := property.ValueDeclaration()
		if declaration != nil && !analyzer.isProjectFile(sourceFileOf(declaration)) {
			continue
		}

		part := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property)
		if analyzer.canTypeBeCalled(part) {
			analyzer.effects.members.add(property.Name(), calledMember, unknownFunction())
		} else {
			parts = append(parts, part)
		}
	}

	return parts
}

// addUnderAnyName adds a function nobody knows, which every member can run.
func (analyzer *Analyzer) addUnderAnyName() {
	for _, kind := range []memberKind{calledMember, getterMember, setterMember} {
		analyzer.effects.members.add(anyName, kind, unknownFunction())
	}
}

// holdsCallable reports whether an object that has members of any name can
// have a function among them.
func (analyzer *Analyzer) holdsCallable(node *shimast.Node) bool {
	members := shimchecker.Checker_getIndexInfosOfType(analyzer.checker, analyzer.checker.GetTypeAtLocation(node))
	for _, member := range members {
		if analyzer.canTypeBeCalled(member.ValueType()) {
			return true
		}
	}

	return len(members) == settings.EmptyLength
}

// collectTraps adds the functions of the handler a Proxy gets: they run where
// a member of any name is used.
func (analyzer *Analyzer) collectTraps(arguments []*shimast.Node) {
	if len(arguments) <= singleArgument {
		return
	}

	handler := skipOuter(arguments[singleArgument])
	if handler.Kind != shimast.KindObjectLiteralExpression || len(handler.Properties()) > settings.EmptyLength {
		analyzer.addUnderAnyName()
	}
}

// collectDescriptors adds the members the second argument of
// Object.defineProperties or Object.create describes.
func (analyzer *Analyzer) collectDescriptors(arguments []*shimast.Node) {
	if len(arguments) <= singleArgument ||
		skipOuter(arguments[singleArgument]).Kind != shimast.KindObjectLiteralExpression {
		analyzer.addUnderAnyName()

		return
	}

	for _, property := range skipOuter(arguments[singleArgument]).Properties() {
		name, known := anyName, false
		if property.Kind == shimast.KindPropertyAssignment {
			name, known = analyzer.nameWritten(property.Name())
		}

		if !known {
			analyzer.addUnderAnyName()

			return
		}

		analyzer.collectDescriptor(
			analyzer.writtenInto(arguments[settings.FirstElement], name), property.Initializer())
	}
}

// collectDescriptor adds what a property descriptor makes of a member: { get,
// set } makes accessors, { value } a value.
func (analyzer *Analyzer) collectDescriptor(target writtenMember, descriptor *shimast.Node) {
	descriptor = skipOuter(descriptor)

	if descriptor.Kind != shimast.KindObjectLiteralExpression {
		for _, kind := range descriptorKinds() {
			analyzer.addWritten(target, kind, unknownFunction())
		}

		return
	}

	for _, property := range descriptor.Properties() {
		if property.Kind == shimast.KindSpreadAssignment {
			analyzer.collectDescriptor(target, property)
		} else if kind, found := descriptorKinds()[nameOfMember(property)]; found {
			analyzer.collectDescribed(target, kind, property)
		}
	}
}

// descriptorKinds are the fields of a property descriptor that hold a
// function, and what runs it.
func descriptorKinds() map[string]memberKind {
	return map[string]memberKind{"get": getterMember, "set": setterMember, "value": calledMember}
}

// collectDescribed adds what one field of a property descriptor holds.
func (analyzer *Analyzer) collectDescribed(target writtenMember, kind memberKind, property *shimast.Node) {
	switch property.Kind {
	case shimast.KindPropertyAssignment:
		analyzer.collectValue(target, kind, property.Initializer())
	case shimast.KindShorthandPropertyAssignment:
		analyzer.collectValue(target, kind, property.Name())
	case shimast.KindMethodDeclaration:
		analyzer.addWritten(target, kind, writtenFunction(property))
	default:
		analyzer.addWritten(target, kind, unknownFunction())
	}
}

// collectValue adds the function a member gets as its value.
func (analyzer *Analyzer) collectValue(target writtenMember, kind memberKind, value *shimast.Node) {
	if !analyzer.canRun(value, target.name) {
		return
	}

	member := writtenFunction(analyzer.functionValue(value))
	member.uncallable = !analyzer.holdsFunction(value)
	analyzer.addWritten(target, kind, member)
}

// addWritten adds a function that a function of the library puts into a
// member. What a getter gives runs when the member is called.
func (analyzer *Analyzer) addWritten(target writtenMember, kind memberKind, member memberFunction) {
	member.placed, member.written = target.placed, target.written
	analyzer.effects.members.add(target.name, kind, member)

	if kind == getterMember && target.name != anyName &&
		(member.declaration == nil || analyzer.givesFunction(member.declaration)) {
		given := unknownFunction()
		given.placed, given.written = target.placed, target.written
		analyzer.effects.members.add(target.name, calledMember, given)
	}
}
