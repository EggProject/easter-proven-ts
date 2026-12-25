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

func memberWriters() []string {
	return []string{
		definePropertyMethod, definePropertiesMethod, fromEntriesMethod, setPrototypeMethod, setMethod, proxyClass,
		revocableMethod,
	}
}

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
		if name != setMethod && name != fromEntriesMethod && analyzer.projectCallee(node) == nil {
			analyzer.addUnderAnyName()
		}

		return
	}

	owner := standardFunctionOf(analyzer.checker.GetResolvedSignature(node).Declaration()).owner
	if owner == proxyConstructor || owner == objectConstructor || owner == reflectNamespace {
		analyzer.collectWrites(name, node)
	}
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
		analyzer.effects.members.add(superName, calledMember, memberFunction{declaration: nil})
	case name == fromEntriesMethod:
		if analyzer.holdsCallable(node) {
			analyzer.effects.members.add(anyName, calledMember, memberFunction{declaration: nil})
		}
	case name == definePropertiesMethod:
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

	analyzer.collectDescribedOverride(arguments[settings.FirstElement], name)

	if writer == definePropertyMethod {
		analyzer.collectDescriptor(name, arguments[descriptorPosition])
	} else {
		analyzer.collectValue(name, calledMember, arguments[descriptorPosition])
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
			index.add(anyName, calledMember, memberFunction{declaration: nil})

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
			analyzer.effects.members.add(property.Name(), calledMember, memberFunction{declaration: nil})
		} else {
			parts = append(parts, part)
		}
	}

	return parts
}

// addUnderAnyName adds a function nobody knows, which every member can run.
func (analyzer *Analyzer) addUnderAnyName() {
	for _, kind := range []memberKind{calledMember, getterMember, setterMember} {
		analyzer.effects.members.add(anyName, kind, memberFunction{declaration: nil})
	}

	analyzer.effects.members.override(anyName, memberFunction{declaration: nil})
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

// collectDescribedOverride adds what a property descriptor puts in the place of
// a member of an object of the standard library.
func (analyzer *Analyzer) collectDescribedOverride(object *shimast.Node, name string) {
	if analyzer.overrides(analyzer.checker.GetTypeAtLocation(object), name) {
		analyzer.effects.members.override(name, memberFunction{declaration: nil})
	}
}

// collectDescriptors adds the members the second argument of
// Object.defineProperties describes.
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

		analyzer.collectDescribedOverride(arguments[settings.FirstElement], name)
		analyzer.collectDescriptor(name, property.Initializer())
	}
}

// collectDescriptor adds what a property descriptor makes of a member: { get,
// set } makes accessors, { value } a value.
func (analyzer *Analyzer) collectDescriptor(name string, descriptor *shimast.Node) {
	descriptor = skipOuter(descriptor)

	if descriptor.Kind != shimast.KindObjectLiteralExpression {
		for _, kind := range descriptorKinds() {
			analyzer.effects.members.add(name, kind, memberFunction{declaration: nil})
		}

		return
	}

	for _, property := range descriptor.Properties() {
		if property.Kind == shimast.KindSpreadAssignment {
			analyzer.collectDescriptor(name, property)
		} else if kind, found := descriptorKinds()[nameOfMember(property)]; found {
			analyzer.collectDescribed(name, kind, property)
		}
	}
}

// descriptorKinds are the fields of a property descriptor that hold a
// function, and what runs it.
func descriptorKinds() map[string]memberKind {
	return map[string]memberKind{"get": getterMember, "set": setterMember, "value": calledMember}
}

// collectDescribed adds what one field of a property descriptor holds.
func (analyzer *Analyzer) collectDescribed(name string, kind memberKind, property *shimast.Node) {
	switch property.Kind {
	case shimast.KindPropertyAssignment:
		analyzer.collectValue(name, kind, property.Initializer())
	case shimast.KindShorthandPropertyAssignment:
		analyzer.collectValue(name, kind, property.Name())
	case shimast.KindMethodDeclaration:
		analyzer.effects.members.add(name, kind, memberFunction{declaration: property})
	default:
		analyzer.effects.members.add(name, kind, memberFunction{declaration: nil})
	}
}

// collectValue adds the function a member gets as its value.
func (analyzer *Analyzer) collectValue(name string, kind memberKind, value *shimast.Node) {
	if analyzer.canRun(value, name) {
		analyzer.effects.members.add(name, kind, memberFunction{declaration: analyzer.functionValue(value)})
	}
}
