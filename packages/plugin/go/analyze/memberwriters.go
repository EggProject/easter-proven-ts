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
	definePropertyMethod    = "defineProperty"
	definePropertiesMethod  = "defineProperties"
	fromEntriesMethod       = "fromEntries"
	createMethod            = "create"
	setPrototypeMethod      = "setPrototypeOf"
	deletePropertyMethod    = "deleteProperty"
	proxyClass              = "Proxy"
	preventExtensionsMethod = "preventExtensions"
	revocableMethod         = "revocable"
	constructMethod         = "construct"
	descriptorPosition      = 2
)

// prototypeName is the member that replaces the constructor that super(...) runs.
// evalFunction runs a text as code.
const (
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
		getterOfLegacy, setterOfLegacy)
}

// sharedWriters are the functions of memberWriters whose names functions of
// packages often have: such a name alone shows no writer.
func sharedWriters() []string { return []string{fromEntriesMethod, setMethod, createMethod} }

// writerOwners are the objects of the standard library that have the functions
// of memberWriters.
func writerOwners() []string {
	return []string{objectTypeName, reflectObject, proxyClass}
}

// codeMakers run a text as code, which can do everything.
func codeMakers() []string {
	return []string{evalFunction, functionTypeName}
}

// collectLibraryWrite adds the functions that a function of the standard
// library puts in the place of a member under a name it gets. What
// Object.assign, Object.create and a changed prototype give an object is
// written under its name somewhere; a changed prototype of a class also
// changes the constructor super(...) runs (rebases).
func (analyzer *Analyzer) collectLibraryWrite(node *shimast.Node) {
	name := analyzer.writerOf(node)
	if !slices.Contains(memberWriters(), name) || analyzer.isForwarded(node) {
		return
	}

	if !analyzer.declaredInStandardLibrary(node) {
		analyzer.collectUnknownWrite(name, node)

		return
	}

	owner := standardFunctionOf(analyzer.checker.GetResolvedSignature(node).Declaration()).owner
	if owner == proxyConstructor || owner == objectConstructor || owner == reflectNamespace {
		analyzer.collectWrites(name, node)
	}
}

// collectUnknownWrite handles a function nobody knows with the name of one
// that writes members.
func (analyzer *Analyzer) collectUnknownWrite(name string, node *shimast.Node) {
	if analyzer.projectCallee(node) == nil &&
		(!slices.Contains(sharedWriters(), name) || isCalledOnWriter(calleeOf(node))) {
		analyzer.addUnderAnyName()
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
	if name == setPrototypeMethod && len(arguments) > settings.EmptyLength {
		analyzer.rebases(arguments[settings.FirstElement], argumentAt(arguments, singleArgument))
	}

	if slices.ContainsFunc(arguments, isSpread) {
		analyzer.addUnderAnyName()

		return
	}

	analyzer.collectWritten(name, node, arguments)
}

// argumentAt is an argument of a call, or nil when a spread can stand in its place.
func argumentAt(arguments []*shimast.Node, index int) *shimast.Node {
	if index >= len(arguments) || slices.ContainsFunc(arguments, isSpread) {
		return nil
	}

	return arguments[index]
}

// rebasing is a place where an object gets another prototype; a value that is not
// known is nil.
type rebasing struct {
	object *shimast.Node
	value  *shimast.Node
}

// rebases records that an object gets another prototype.
func (analyzer *Analyzer) rebases(object, value *shimast.Node) {
	index := analyzer.effects.members
	index.rebasings = append(index.rebasings, rebasing{object: object, value: value})
}

// rebasesByMember records the same for a write of a member of the object: __proto__, or a
// name that is not known on a class.
func (analyzer *Analyzer) rebasesByMember(object *shimast.Node, name string, value *shimast.Node) {
	if name == prototypeName || name == anyName && analyzer.isClassValue(object) &&
		(value == nil || analyzer.canRun(value, name)) {
		analyzer.rebases(object, value)
	}
}

// isClassValue reports whether TypeScript shows a class, whatever an assertion says.
func (analyzer *Analyzer) isClassValue(expression *shimast.Node) bool {
	return len(shimchecker.Checker_getSignaturesOfType(analyzer.checker,
		analyzer.checker.GetTypeAtLocation(skipOuter(expression)),
		shimchecker.SignatureKindConstruct)) > settings.EmptyLength
}

// collectRebased finds the classes that can get another constructor for super(...).
// Only a class that extends another one runs super(...), and only a prototype that is a
// constructor can run there: every other one makes super(...) throw.
func (analyzer *Analyzer) collectRebased() {
	index := analyzer.effects.members

	for _, current := range index.rebasings {
		if (current.value == nil || analyzer.canBeConstructor(current.value)) &&
			analyzer.canBeConstructor(current.object) && !analyzer.isOtherFunction(current.object) {
			index.rebased[analyzer.projectClass(current.object)] = true
		}
	}
}

// isRebased reports whether the project can give a class another constructor for its
// super(...).
func (analyzer *Analyzer) isRebased(class *shimast.Node) bool {
	index := analyzer.memberIndex()

	return extendedBy(class) != nil && (index.rebased[class] || index.rebased[nil])
}

// isOtherFunction reports whether an expression stands for a constructor that is no
// class of the project: a function, or a class of the library.
func (analyzer *Analyzer) isOtherFunction(expression *shimast.Node) bool {
	value := analyzer.standsFor(expression)

	return analyzer.functionValue(value) != nil || analyzer.namesLibraryClass(value)
}

// canBeConstructor reports whether an expression can stand for a class or a function
// that new can run. A value that is written there, a new object, the prototype of a
// class and this in a constructor are none.
func (analyzer *Analyzer) canBeConstructor(expression *shimast.Node) bool {
	value := analyzer.standsFor(expression)

	switch value.Kind {
	case shimast.KindArrowFunction:
		return false
	case shimast.KindNewExpression:
		return analyzer.givesAnother(calleeOf(value))
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return !analyzer.isPrototypeOfClass(value)
	case shimast.KindThisKeyword:
		return !isMadeObject(value) || analyzer.givesAnother(extendedBy(classAround(value)))
	default:
		return !isLiteralValue(value)
	}
}

// isPrototypeOfClass reports whether a member is the prototype of a class, which nothing
// can write.
func (analyzer *Analyzer) isPrototypeOfClass(member *shimast.Node) bool {
	name, known := analyzer.accessedName(member)
	class := member.Expression()

	return known && name == prototypeMember && (analyzer.isTargetOfConstructor(class) ||
		analyzer.projectClass(class) != nil || analyzer.namesLibraryClass(analyzer.standsFor(class)))
}

// givesAnother reports whether the constructor of a class can give another value than a
// new object: what it returns, or a Proxy, which can stand for a class. One that is not
// known can do that, too.
func (analyzer *Analyzer) givesAnother(made *shimast.Node) bool {
	for seen := map[*shimast.Node]bool{}; made != nil; made = extendedBy(analyzer.projectClass(made)) {
		class := analyzer.projectClass(made)

		switch {
		case class == nil:
			return !analyzer.givesOnlyNew(analyzer.standsFor(made))
		case seen[class]:
			return false
		case constructorReturns(class):
			return true
		}

		seen[class] = true
	}

	return false
}

// constructorReturns reports whether the constructor of a class returns a value.
func constructorReturns(class *shimast.Node) bool {
	constructor := constructorOf(class)

	return constructor != nil && len(returnedExpressions(constructor)) > settings.EmptyLength
}

// givesOnlyNew reports whether an expression names a class of the library that gives no
// class or function of the project: new Object(Low) is Low itself.
func (analyzer *Analyzer) givesOnlyNew(class *shimast.Node) bool {
	named := class.Kind == shimast.KindIdentifier && analyzer.isLibraryName(class) ||
		class.Kind == shimast.KindPropertyAccessExpression && analyzer.namesLibraryClass(class)

	return named && !slices.Contains(append(codeMakers(), writerOwners()...), writerName(class))
}

// isTargetOfConstructor reports whether this is new.target in the constructor of a class:
// one of its subclasses or the class itself, and only the third argument of
// Reflect.construct can put a function in its place.
func (analyzer *Analyzer) isTargetOfConstructor(target *shimast.Node) bool {
	target = skipOuter(target)

	return target.Kind == shimast.KindMetaProperty && isMadeObject(target) && !analyzer.effects.members.retargets
}

// isMadeObject reports whether this is the object that new makes: in a constructor or
// in the value of a field.
func isMadeObject(this *shimast.Node) bool {
	around := functionAround(this)
	for around != nil && around.Kind == shimast.KindArrowFunction {
		around = functionAround(around)
	}

	return around != nil && (around.Kind == shimast.KindConstructor || isInstanceField(around))
}

func (analyzer *Analyzer) collectWritten(name string, node *shimast.Node, arguments []*shimast.Node) {
	switch {
	case name == proxyClass, name == revocableMethod:
		analyzer.collectTraps(arguments)
	case name == setPrototypeMethod:
	case name == fromEntriesMethod:
		if analyzer.holdsCallable(node) {
			member := unknownMember()
			member.into, member.unnamed = analyzer.checker.GetTypeAtLocation(node), true
			member.text = analyzer.keysAreTexts(arguments)
			analyzer.effects.members.add(anyName, calledMember, member)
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

// isSpread reports whether an argument is spread. The texts of a tagged template
// are an argument without a node.
func isSpread(argument *shimast.Node) bool {
	return argument != nil && argument.Kind == shimast.KindSpreadElement
}

// collectNamedWrite adds what Object.defineProperty, Reflect.defineProperty and
// Reflect.set write.
func (analyzer *Analyzer) collectNamedWrite(writer string, arguments []*shimast.Node) {
	name, known := analyzer.nameOfKey(arguments[singleArgument])
	if !known {
		name = anyName
	}

	object := arguments[settings.FirstElement]
	if writer == setMethod && len(arguments) > descriptorPosition+singleArgument {
		object = arguments[descriptorPosition+singleArgument]
	}

	if writer == setMethod {
		analyzer.rebasesByMember(object, name, arguments[descriptorPosition])
	}

	target := analyzer.writtenInto(object, name)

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
	analyzer.collectRetarget(node)

	if arguments := node.Arguments(); analyzer.writerOf(node) == assignMethod && len(arguments) > settings.EmptyLength {
		target := skipOuter(arguments[settings.FirstElement])
		analyzer.effects.members.copies = analyzer.effects.members.copies ||
			target.Kind != shimast.KindObjectLiteralExpression
	}

	analyzer.effects.members.moves = analyzer.effects.members.moves ||
		(isCalledOnWriter(calleeOf(node)) || analyzer.standardWriter(node) != "") &&
			analyzer.movesMembers(analyzer.writerOf(node), node.Arguments())
}

// writerOf is the name of the function that a call runs: that of a function of
// Object or Reflect however the call is written, and otherwise the last name of
// the callee.
func (analyzer *Analyzer) writerOf(call *shimast.Node) string {
	if name := analyzer.standardWriter(call); name != "" {
		return name
	}

	return writerName(calleeOf(call))
}

// standardWriter is the name of the function of Object or Reflect that a call
// resolves to, or "" for any other one.
func (analyzer *Analyzer) standardWriter(call *shimast.Node) string {
	if !analyzer.declaredInStandardLibrary(call) {
		return ""
	}

	function := standardFunctionOf(analyzer.checker.GetResolvedSignature(call).Declaration())
	if function.owner != objectConstructor && function.owner != reflectNamespace {
		return ""
	}

	return function.name
}

// collectRetarget records a call of Reflect.construct that gives new.target.
func (analyzer *Analyzer) collectRetarget(node *shimast.Node) {
	analyzer.effects.members.retargets = analyzer.effects.members.retargets ||
		analyzer.writerOf(node) == constructMethod && analyzer.movesMembers(constructMethod, node.Arguments())
}

func (analyzer *Analyzer) movesMembers(writer string, arguments []*shimast.Node) bool {
	switch writer {
	case setPrototypeMethod:
		return true
	case createMethod:
		return len(arguments) > settings.EmptyLength &&
			skipOuter(arguments[settings.FirstElement]).Kind != shimast.KindNullKeyword
	case assignMethod:
		return len(arguments) > settings.EmptyLength && !analyzer.isOwnPlace(arguments[settings.FirstElement])
	case constructMethod:
		// The third argument has the prototype of the object.
		return len(arguments) > descriptorPosition || slices.ContainsFunc(arguments, isSpread)
	default:
		return false
	}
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
// Object.defineProperty, Object[name], call(Reflect), globalThis.Object; and a
// text that is run as code.
func (analyzer *Analyzer) collectWriterUse(identifier *shimast.Node) {
	owner := slices.Contains(writerOwners(), identifier.Text())
	if !owner && !slices.Contains(codeMakers(), identifier.Text()) {
		return
	}

	used := analyzer.usedAsWriter(identifier)
	if used != nil && (owner && !analyzer.showsWriter(used) || !owner && isCalled(used)) {
		analyzer.addUnderAnyName()
	}
}

// usedAsWriter is usedByName, or nil for a name that hides the object of the library.
func (analyzer *Analyzer) usedAsWriter(identifier *shimast.Node) *shimast.Node {
	used := usedByName(identifier)
	if used == identifier && isNumberOrText(analyzer.valueSymbol(identifier)) {
		return nil
	}

	return used
}

// isNumberOrText reports whether a name stands for a constant that is written as a number or as
// a text, such as const Object = 5. It hides the object of the library with the same name.
func isNumberOrText(symbol *shimast.Symbol) bool {
	if symbol == nil || len(symbol.Declarations()) != singleMember || !isConstant(symbol) {
		return false
	}

	initializer := symbol.ValueDeclaration().Initializer()

	return initializer != nil && slices.Contains([]shimast.Kind{
		shimast.KindNumericLiteral, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral,
	}, initializer.Kind)
}

// usedByName is the expression that a name gives: the name itself, the member
// it names, or nil for the name of a declaration.
func usedByName(identifier *shimast.Node) *shimast.Node {
	switch {
	case !isDeclarationName(identifier):
		return identifier
	case identifier.Parent.Kind == shimast.KindPropertyAccessExpression:
		return identifier.Parent
	default:
		return nil
	}
}

// showsWriter reports whether a use of an object of writerOwners shows which
// of its functions is called.
func (analyzer *Analyzer) showsWriter(used *shimast.Node) bool {
	placed := outerParent(used)

	switch {
	case placed.parent == nil, isTypeNode(placed.parent),
		placed.parent.Kind == shimast.KindExpressionWithTypeArguments, isCalled(used):
		return true
	case placed.parent.Kind == shimast.KindBinaryExpression:
		return !isAssignmentOperator(placed.parent.AsBinaryExpression().OperatorToken.Kind)
	case isMemberAccess(placed.parent) && placed.parent.Expression() == placed.child:
		name, known := analyzer.accessedName(placed.parent)

		return known && !slices.Contains(append(memberWriters(), assignMethod, constructMethod), name) ||
			placed.parent.Kind == shimast.KindPropertyAccessExpression && isCalled(placed.parent)
	default:
		return false
	}
}

// isCalled reports whether an expression is the callee of a call or of new.
func isCalled(node *shimast.Node) bool {
	call := callOf(node)

	return call != nil && call.Kind != shimast.KindTaggedTemplateExpression
}

// listedCallOf is the call whose callee an expression is, or nil. It is nil for a tagged
// template too, which has no list of arguments.
func listedCallOf(node *shimast.Node) *shimast.Node {
	if !isCalled(node) {
		return nil
	}

	return callOf(node)
}

// callOf is the call whose callee (calleeOf) an expression is, or nil.
func callOf(node *shimast.Node) *shimast.Node {
	parent := node.Parent
	for parent != nil && skipOuter(parent) == node {
		parent = parent.Parent
	}

	if parent != nil && isCallKind(parent.Kind) && calleeOf(parent) == node {
		return parent
	}

	return nil
}

func isCallKind(kind shimast.Kind) bool {
	return kind == shimast.KindCallExpression || kind == shimast.KindNewExpression ||
		kind == shimast.KindTaggedTemplateExpression
}

// addUnderAnyName adds a function nobody knows, which every member can run.
func (analyzer *Analyzer) addUnderAnyName() {
	for _, kind := range []memberKind{calledMember, getterMember, setterMember} {
		analyzer.effects.members.add(anyName, kind, unknownMember())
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
			analyzer.addWritten(target, kind, unknownMember())
		}

		return
	}

	for _, property := range descriptor.Properties() {
		if property.Kind == shimast.KindSpreadAssignment {
			analyzer.collectDescriptor(target, property)
		} else {
			analyzer.collectDescriptorField(target, property)
		}
	}
}

// collectDescriptorField adds what one field of a property descriptor makes of
// a member. A field whose name is not known counts as every one of them.
func (analyzer *Analyzer) collectDescriptorField(target writtenMember, property *shimast.Node) {
	name, known := analyzer.nameWritten(property.Name())

	for field, kind := range descriptorKinds() {
		if !known || field == name {
			analyzer.collectDescribed(target, kind, property)
		}
	}
}

// descriptorKinds are the fields of a property descriptor that hold a
// function, and what runs it.
func descriptorKinds() map[string]memberKind {
	return map[string]memberKind{getMethod: getterMember, "set": setterMember, valueName: calledMember}
}

// collectDescribed adds what one field of a property descriptor holds.
func (analyzer *Analyzer) collectDescribed(target writtenMember, kind memberKind, property *shimast.Node) {
	switch property.Kind {
	case shimast.KindPropertyAssignment:
		analyzer.collectValue(target, kind, property.Initializer())
	case shimast.KindShorthandPropertyAssignment:
		analyzer.collectValue(target, kind, property.Name())
	case shimast.KindMethodDeclaration:
		analyzer.addWritten(target, kind, projectMember(property))
	default:
		analyzer.addWritten(target, kind, unknownMember())
	}
}

// collectValue adds the function a member gets as its value.
func (analyzer *Analyzer) collectValue(target writtenMember, kind memberKind, value *shimast.Node) {
	if !analyzer.canRun(value, target.name) {
		return
	}

	member := projectMember(analyzer.functionValue(value))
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
		given := unknownMember()
		given.placed, given.written = target.placed, target.written
		analyzer.effects.members.add(target.name, calledMember, given)
	}
}
