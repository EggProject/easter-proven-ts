package analyze

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// listReplacements are the places of the program that give a built-in list, a Set, a Map or
// a text another operation than ECMAScript does.
type listReplacements struct {
	// all are these places, in the order of the program.
	all []listReplacement
	// arrays is the first place that can make such a list, and changed the first one that can
	// change a list that exists, or "".
	arrays  string
	changed string
	// prototypes says that the program can give a class another base class than the one
	// that it names.
	prototypes bool
	// texts says that the program can give every text or every regular expression
	// another method.
	texts bool
}

// listReplacement is one place that replaces operations.
type listReplacement struct {
	// changed is the expression of the object that gets them, or nil for a place that makes a
	// new list or can change every one.
	changed *shimast.Node
	place   string
	// operations are the names that get other code, or nil when it can be every one.
	operations []string
	kinds      listKinds
	// makes says that only a new list has them: a class, a Proxy or an assertion makes it.
	makes bool
}

// listKinds are the kinds of lists that a value can be: an array, or another object with
// elements, such as a Set, a Map or an iterator.
type listKinds int

const (
	noList         listKinds = 0
	arrayList      listKinds = 1
	collectionList listKinds = 2
	everyList                = arrayList | collectionList
)

// isAbout reports whether a place replaces one of the operations that are asked for, or,
// without a name, one of those that the proof of an end relies on.
func (replaced listReplacement) isAbout(asked []string) bool {
	return replaced.operations == nil || slices.ContainsFunc(replaced.operations, func(operation string) bool {
		return slices.Contains(asked, operation) || len(asked) == settings.EmptyLength && isListOperation(operation)
	})
}

// replacedOperationOf is the place that can give a list, a Set, a Map or a text an
// operation of its own, or "". With names it asks only for these operations. A class or a
// Proxy cannot for a value that a literal or the library makes, and neither can for a text.
func (analyzer *Analyzer) replacedOperationOf(list *shimast.Node, operations ...string) string {
	for _, replaced := range analyzer.searchListReplacements().all {
		if replaced.isAbout(operations) && analyzer.replaces(replaced, list) {
			return replaced.place
		}
	}

	return ""
}

// replaces reports whether the list of an expression can be one with the operations of a
// replacement.
func (analyzer *Analyzer) replaces(replaced listReplacement, list *shimast.Node) bool {
	if !replaced.makes {
		return replaced.changed == nil || analyzer.changesObject(replaced, list)
	}

	kinds := analyzer.listKindsOf(analyzer.presentType(list))
	if kinds == noList {
		// The type names no list, and the value can be one of its own class.
		kinds = collectionList
	}

	return replaced.kinds&kinds != noList && !analyzer.isPrimitive(list) && !analyzer.isPlainList(list)
}

// changesObject reports whether the object that a place changes can be a list, or one from
// which the list inherits. The type of the object decides only where the program does not
// show that both are the same one: an assertion can hide it.
func (analyzer *Analyzer) changesObject(replaced listReplacement, list *shimast.Node) bool {
	targets, objects := analyzer.objectsOf(replaced.changed), analyzer.objectsOf(list)
	if slices.ContainsFunc(targets, func(target *entity) bool { return slices.Contains(objects, target) }) {
		return true
	}

	isForeign := len(targets) == settings.EmptyLength || slices.ContainsFunc(targets, func(target *entity) bool {
		return target.isWhole() || target.isGiven()
	})

	return replaced.kinds != noList && (isForeign || analyzer.canGiveMembers(replaced.changed, list))
}

// isPlainList reports whether an expression gives a list, a Set or a Map that a
// literal or the library has made, so that it has the operations of the library. A
// method such as map gives a list of the class of its own list, and from and of give one of
// the class that they are called on
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.of).
func (analyzer *Analyzer) isPlainList(expression *shimast.Node) bool {
	if symbol := analyzer.variableOf(expression); symbol != nil {
		return analyzer.holdsNewValue(symbol) && analyzer.isPlainList(symbol.ValueDeclaration().Initializer())
	}

	if !analyzer.makesValue(expression) {
		return false
	}

	switch made := skipOuter(expression); made.Kind {
	case shimast.KindNewExpression:
		return analyzer.isGlobalLibrary(skipOuter(made.Expression()))
	case shimast.KindCallExpression:
		receiver := skipOuter(skipOuter(made.Expression()).Expression())

		return analyzer.isPrimitive(receiver) || analyzer.isPlainList(receiver) ||
			receiver.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(receiver)
	default:
		return true
	}
}

// searchListReplacements searches every file that is no declaration, also one that
// the configuration excludes, once.
func (analyzer *Analyzer) searchListReplacements() *listReplacements {
	if analyzer.listOperations != nil {
		return analyzer.listOperations
	}

	found := &listReplacements{all: nil, arrays: "", changed: "", prototypes: false, texts: false}
	analyzer.listOperations = found

	for _, file := range analyzer.program.SourceFiles() {
		if !file.IsDeclarationFile {
			analyzer.collectReplacements(file, file.AsNode(), found)
		}
	}

	return found
}

func (analyzer *Analyzer) collectReplacements(
	file *shimast.SourceFile,
	node *shimast.Node,
	found *listReplacements,
) {
	for _, replaced := range slices.Concat(analyzer.madeLists(node), analyzer.changedLists(node)) {
		replaced.place = analyzer.location(file, node)
		found.add(replaced)
	}

	found.prototypes = found.prototypes || analyzer.changesPrototype(node)
	found.texts = found.texts || analyzer.reachesTexts(node)

	node.ForEachChild(func(part *shimast.Node) bool {
		analyzer.collectReplacements(file, part, found)

		return false
	})
}

func (found *listReplacements) add(replaced listReplacement) {
	found.all = append(found.all, replaced)

	switch {
	case !replaced.isAbout(nil) || replaced.kinds == noList:
	case !replaced.makes:
		found.changed = cmp.Or(found.changed, replaced.place)
	case replaced.kinds&arrayList != noList:
		found.arrays = cmp.Or(found.arrays, replaced.place)
	default:
	}
}

// isUnknownType reports whether a value of a type can be everything.
func isUnknownType(current *shimchecker.Type) bool {
	return current.Flags()&(shimchecker.TypeFlagsAny|shimchecker.TypeFlagsUnknown|
		shimchecker.TypeFlagsUnionOrIntersection|shimchecker.TypeFlagsTypeParameter) != noFlags
}

// madeLists are the lists that a node can make and whose operations are not those of the
// library.
func (analyzer *Analyzer) madeLists(node *shimast.Node) []listReplacement {
	var (
		made       *shimchecker.Type
		operations []string
	)

	switch node.Kind {
	case shimast.KindHeritageClause:
		made, operations = analyzer.extendedList(node)
	case shimast.KindIdentifier:
		if node.Text() == proxyClass {
			made = analyzer.madeByProxy(node)
		}
	case shimast.KindAsExpression, shimast.KindTypeAssertionExpression:
		if analyzer.assertsList(node) {
			made = analyzer.checker.GetTypeAtLocation(node)
		}
	default:
	}

	if made == nil {
		return nil
	}

	kinds := analyzer.listKindsOf(made)
	if isUnknownType(made) {
		kinds = everyList
	}

	return []listReplacement{{changed: nil, place: "", operations: operations, kinds: kinds, makes: true}}
}

// madeByProxy is the type of a Proxy that can be a list. Code that names Proxy
// without new and without a call of Proxy.revocable can make every value with it.
func (analyzer *Analyzer) madeByProxy(name *shimast.Node) *shimchecker.Type {
	made := withOuter(name).Parent
	call := listedCallOf(made)

	switch {
	case made.Kind == shimast.KindNewExpression && skipOuter(made.Expression()) == name:
	case made.Kind == shimast.KindPropertyAccessExpression && made.Name().Text() == "revocable" && call != nil &&
		len(call.Arguments()) > settings.EmptyLength:
		// The Proxy has the type of the object that it stands for.
		made = call.Arguments()[settings.FirstArgument]
	default:
		return analyzer.checker.GetAnyType()
	}

	if current := analyzer.checker.GetTypeAtLocation(made); analyzer.listKindsOf(current) != noList {
		return current
	}

	return nil
}

// changedLists are the objects to which a node gives an operation of a list: it assigns it,
// or uses a function of the library that writes members or changes the prototype.
func (analyzer *Analyzer) changedLists(node *shimast.Node) []listReplacement {
	var changed []listReplacement

	note := func(object *shimast.Node, operations []string) {
		kinds := everyList
		if object != nil {
			kinds = analyzer.changedKindsOf(analyzer.checker.GetTypeAtLocation(skipOuter(object)))
		}

		if kinds == noList && analyzer.isPrototype(object) {
			// Such as Object.prototype.
			kinds = everyList
		}

		changed = append(changed, listReplacement{
			changed: object, place: "", operations: operations, kinds: kinds, makes: false,
		})
	}

	if assigned := assignedExpression(node); assigned != nil &&
		assigned.Kind != shimast.KindVariableDeclarationList {
		forEachTarget(assigned, func(target *shimast.Node) {
			if operations := analyzer.replacedBy(target); operations == nil ||
				slices.ContainsFunc(operations, isListOperation) {
				note(target.Expression(), operations)
			}
		})
	}

	if name := analyzer.writerNamed(node); name != "" {
		if object, operations := analyzer.writtenBy(node, name); operations == nil ||
			len(operations) > settings.EmptyLength {
			note(object, operations)
		}
	}

	return changed
}

// replacedBy are the names of the members that an assignment to a target can write, or nil
// when it can be every one.
func (analyzer *Analyzer) replacedBy(target *shimast.Node) []string {
	switch target.Kind {
	case shimast.KindPropertyAccessExpression:
		return []string{target.Name().Text()}
	case shimast.KindElementAccessExpression:
		if operations := analyzer.namesOf(target.AsElementAccessExpression().ArgumentExpression); operations != nil {
			return operations
		}

		// The write of an unknown member of Array.prototype is reported where it stands
		// (callgraphflow.go), for the whole program.
		if analyzer.takesOnlyData(target.Expression()) || analyzer.isPrototype(target.Expression()) {
			return []string{}
		}

		return nil
	default:
		return []string{}
	}
}

// namesOf are the names that a calculated key can be, without the places of elements, or nil
// when it can be every one.
func (analyzer *Analyzer) namesOf(key *shimast.Node) []string {
	key = skipOuter(key)

	if names, isKnown := analyzer.namesOfKey(key); isKnown {
		operations := make([]string, settings.EmptyLength, len(names))
		for _, name := range slices.Sorted(maps.Keys(names)) {
			operations = append(operations, nameOfOperation(name))
		}

		return operations
	}

	switch {
	case isWrittenText(key):
		return []string{key.Text()}
	case key.Kind == shimast.KindPropertyAccessExpression && analyzer.isGlobalLibrary(skipOuter(key.Expression())) &&
		skipOuter(key.Expression()).Text() == "Symbol":
		return []string{symbolNameSign + key.Name().Text()}
	case isNumberLike(analyzer.checker.GetTypeAtLocation(key)):
		return []string{}
	default:
		return nil
	}
}

// getterOfLegacy defines a getter of the object that it is called on.
const getterOfLegacy = "__defineGetter__"

// writerNamed is the name of the function of the library that writes members into an object,
// or changes its prototype, and that a node names, or "". __proto__ is one too.
func (analyzer *Analyzer) writerNamed(node *shimast.Node) string {
	if node.Kind == shimast.KindElementAccessExpression {
		if analyzer.canNameWriter(node) {
			return calculatedWriter
		}

		return ""
	}

	if node.Kind != shimast.KindIdentifier &&
		(!isWrittenText(node) || node.Parent.Kind != shimast.KindElementAccessExpression) {
		return ""
	}

	name := node.Text()

	switch name {
	case ancestorMember:
		// As the name of a field in a literal it gives only the new object a
		// prototype (https://tc39.es/ecma262/#sec-__proto__-property-names-in-object-initializers).
		if node.Parent.Kind == shimast.KindPropertyAssignment && node.Parent.Name() == node &&
			!isAssignmentTarget(node.Parent.Parent) {
			return ""
		}

		return name
	case assignMethod, setMethod, definePropertyMethod, definePropertiesMethod, setterOfPrototype, getterOfLegacy:
		if !analyzer.isOfLibrary(node, name) {
			return ""
		}

		return name
	default:
		return ""
	}
}

// calculatedWriter stands for a function whose name is calculated.
const calculatedWriter = "a calculated name"

// canNameWriter reports whether a calculated name can be one of the functions of Object or
// of Reflect that change an object.
func (analyzer *Analyzer) canNameWriter(access *shimast.Node) bool {
	index := skipOuter(access.AsElementAccessExpression().ArgumentExpression)
	object := analyzer.checker.GetTypeAtLocation(access.Expression())

	return !isWrittenText(index) && !isNumberLike(analyzer.checker.GetTypeAtLocation(index)) &&
		!saysNothing(object) && analyzer.checker.GetPropertyOfType(object, setterOfPrototype) != nil
}

// isOfLibrary reports whether a name can be that of a member of the library, also in a pattern
// such as const { assign } = Object. The name set counts only for Reflect.
func (analyzer *Analyzer) isOfLibrary(node *shimast.Node, name string) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(node)

	if node.Parent.Kind == shimast.KindBindingElement {
		current := analyzer.checker.GetTypeAtLocation(node.Parent.Parent)
		if saysNothing(current) {
			return false
		}

		symbol = analyzer.checker.GetPropertyOfType(current, name)
	}

	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength {
		return name != setMethod && isMemberAccess(node.Parent)
	}

	return isDeclaredOutside(symbol) && (name != setMethod ||
		standardFunctionOf(symbol.Declarations()[settings.FirstElement]).owner == reflectNamespace)
}

// writtenBy is the object that a use of a function of the library changes, and the names of
// the members that it gives it. The object is nil when the use does not show it, and the
// names are nil when they can be every one.
func (analyzer *Analyzer) writtenBy(node *shimast.Node, name string) (*shimast.Node, []string) {
	if name == calculatedWriter {
		return nil, nil
	}

	if name == ancestorMember && isMemberAccess(node.Parent) {
		return node.Parent.Expression(), nil
	}

	call := listedCallOf(node.Parent)
	if call == nil || hidesArguments(call) || len(call.Arguments()) == settings.EmptyLength {
		return nil, nil
	}

	first, others := call.Arguments()[settings.FirstArgument], call.Arguments()[settings.SecondArgument:]

	switch {
	case name == getterOfLegacy:
		return node.Parent.Expression(), analyzer.namesOf(first)
	case name == setterOfPrototype || len(others) == settings.EmptyLength:
		return first, nil
	case name == assignMethod || name == definePropertiesMethod:
		return first, analyzer.namesGivenBy(others)
	default:
		return first, analyzer.namesOf(others[settings.FirstElement])
	}
}

// namesGivenBy are the names of the members that some objects have, or nil when a type does not
// name all that can be a function. What a list itself has are its elements.
func (analyzer *Analyzer) namesGivenBy(objects []*shimast.Node) []string {
	names := []string{}

	for _, object := range objects {
		current := analyzer.checker.GetTypeAtLocation(object)
		if saysNothing(current) {
			return nil
		}

		others := analyzer.checker.GetStringIndexType(current)
		if others != nil && !isPrimitiveType(others) {
			return nil
		}

		if analyzer.isArrayLike(current) {
			continue
		}

		for _, member := range analyzer.checker.GetPropertiesOfType(current) {
			names = append(names, nameOfOperation(member.Name()))
		}
	}

	return names
}

// nameOfOperation is the name of a member, with @@iterator for Symbol.iterator.
func nameOfOperation(name string) string {
	if isSymbolName(name) && strings.Contains(name, "@iterator@") {
		return iteratorSymbol
	}

	return name
}

// givesMethod reports whether the program gives the object of a call another method with the
// name that the call uses, as in list.at = own. A class that extends a list, and a function
// that defines members of every name, count for every method (searchListReplacements).
func (analyzer *Analyzer) givesMethod(object *shimast.Node, method string) bool {
	return !analyzer.isPrimitive(object) && (analyzer.replacedOperationOf(object, method) != "" ||
		slices.ContainsFunc(analyzer.accessorsByName()[method], func(code memberCode) bool {
			return code.changed != nil && analyzer.canServe(code, object)
		}))
}

// reachesTexts reports whether a node can give the object that every text or every
// regular expression takes its methods from: it names prototype of something else than
// another class, or getPrototypeOf, or changesPrototype holds.
func (analyzer *Analyzer) reachesTexts(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindIdentifier, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		switch node.Text() {
		case prototypeMethod:
			return true
		case prototypeMember:
			return !analyzer.isPrototypeOfAnotherClass(node)
		default:
			return analyzer.changesPrototype(node)
		}
	case shimast.KindElementAccessExpression:
		return analyzer.changesPrototype(node) || analyzer.readsPrototype(node)
	default:
		return false
	}
}

// isPrototypeOfAnotherClass reports whether the name prototype stands behind the name of
// a class, and not of String or RegExp.
func (analyzer *Analyzer) isPrototypeOfAnotherClass(name *shimast.Node) bool {
	access := name.Parent
	if access.Kind != shimast.KindPropertyAccessExpression || access.Name() != name {
		return false
	}

	class := skipOuter(access.Expression())

	return class.Kind == shimast.KindIdentifier && class.Text() != stringObject &&
		class.Text() != regularExpressionName &&
		(analyzer.isGlobalLibrary(class) || analyzer.declaredClass(class) != nil)
}

// readsPrototype reports whether a calculated name can be prototype.
func (analyzer *Analyzer) readsPrototype(access *shimast.Node) bool {
	index := skipOuter(access.AsElementAccessExpression().ArgumentExpression)
	if isWrittenText(index) || index.Kind == shimast.KindNumericLiteral {
		return false
	}

	object := analyzer.checker.GetTypeAtLocation(access.Expression())

	return object == nil || analyzer.checker.GetPropertyOfType(object, prototypeMember) != nil
}

// setterOfPrototype gives an object another prototype.
const setterOfPrototype = "setPrototypeOf"

// changesPrototype reports whether a node can give a class another base class: it names
// setPrototypeOf or __proto__, or reads or writes a field with a calculated name of an
// object that can have one of the two.
func (analyzer *Analyzer) changesPrototype(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindIdentifier, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return node.Text() == setterOfPrototype || node.Text() == ancestorMember
	case shimast.KindElementAccessExpression:
		return analyzer.canNamePrototype(node)
	default:
		return false
	}
}

// canNamePrototype reports whether a calculated name can be setPrototypeOf or __proto__.
func (analyzer *Analyzer) canNamePrototype(access *shimast.Node) bool {
	index := skipOuter(access.AsElementAccessExpression().ArgumentExpression)
	name := analyzer.checker.GetTypeAtLocation(index)

	if isWrittenText(index) || name != nil && name.Flags()&shimchecker.TypeFlagsNumberLike != noFlags {
		return false
	}

	object := analyzer.checker.GetTypeAtLocation(access.Expression())

	return saysNothing(object) || analyzer.checker.GetPropertyOfType(object, setterOfPrototype) != nil ||
		isWriteTarget(access) && analyzer.checker.TypeHasCallOrConstructSignatures(object)
}

// extendedList is the type of the list of the library that a class extends with
// operations of its own, and their names, or nil for a class without one. A class that
// extends such a class of the program again is no other place.
func (analyzer *Analyzer) extendedList(clause *shimast.Node) (*shimchecker.Type, []string) {
	if clause.AsHeritageClause().Token != shimast.KindExtendsKeyword || !isClass(clause.Parent) {
		return nil, nil
	}

	base := analyzer.checker.GetTypeAtLocation(clause.AsHeritageClause().Types.Nodes[settings.FirstElement])
	if base == nil || isUnknownType(base) {
		return base, nil
	}

	if analyzer.ownKindsOf(base) == noList {
		return nil, nil
	}

	operations := []string{}

	for _, member := range clause.Parent.Members() {
		if member.Name() == nil {
			continue
		}

		if member.Name().Kind != shimast.KindComputedPropertyName {
			operations = append(operations, nameText(member.Name()))
		} else if names := analyzer.namesOf(member.Name().Expression()); names != nil {
			operations = append(operations, names...)
		} else {
			return base, nil
		}
	}

	if operations = slices.DeleteFunc(operations, func(operation string) bool {
		return operation != iteratorSymbol && analyzer.checker.GetPropertyOfType(base, operation) == nil
	}); len(operations) == settings.EmptyLength {
		return nil, nil
	}

	return base, operations
}

// changedKindsOf is listKindsOf for an object that a place changes. A type without a named member,
// such as object or a Record<string, unknown>, describes no list: there only the flow of
// the values shows that the object is one (changesObject).
func (analyzer *Analyzer) changedKindsOf(current *shimchecker.Type) listKinds {
	if current != nil && current.Flags()&shimchecker.TypeFlagsTypeParameter != noFlags {
		// Such as this in a class, whose constraint is the class.
		current = analyzer.checker.GetBaseConstraintOfType(current)
	}

	if current == nil || !saysNothing(current) && len(analyzer.checker.GetPropertiesOfType(current)) == settings.EmptyLength {
		return noList
	}

	return analyzer.listKindsOf(current)
}

// listKindsOf are the kinds of lists that a value of a type can be. A type of the program
// that is no list by its own classes can still be the type of one, when a list has all that
// it asks for.
func (analyzer *Analyzer) listKindsOf(current *shimchecker.Type) listKinds {
	if kinds := analyzer.ownKindsOf(current); kinds != noList {
		return kinds
	}

	kinds := noList

	for _, member := range membersOf(current) {
		if isPrimitiveType(member) {
			continue
		}

		if analyzer.canServeAs(arrayTypeName, member) {
			kinds |= arrayList
		}

		if slices.ContainsFunc([]string{setTypeName, mapTypeName, uint8ArrayTypeName, "ArrayIterator"},
			func(class string) bool { return analyzer.canServeAs(class, member) }) {
			kinds |= collectionList
		}
	}

	return kinds
}

// ownKindsOf are the kinds of lists that a type names: it is a class of the library, or one
// that extends such a class, or nothing is known of it.
func (analyzer *Analyzer) ownKindsOf(current *shimchecker.Type) listKinds {
	switch {
	case saysNothing(current) || current.Flags()&(shimchecker.TypeFlagsTypeParameter|
		shimchecker.TypeFlagsNonPrimitive) != noFlags:
		return everyList
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		kinds := noList
		for _, member := range current.Types() {
			kinds |= analyzer.ownKindsOf(member)
		}

		return kinds
	case isPrimitiveType(current):
		return noList
	case analyzer.isArrayLike(current):
		return arrayList
	default:
		return analyzer.inheritedKindsOf(current)
	}
}

// inheritedKindsOf is ownKindsOf for the type of an object.
func (analyzer *Analyzer) inheritedKindsOf(current *shimchecker.Type) listKinds {
	symbol := current.Symbol()
	if symbol == nil || symbol.Flags()&(shimast.SymbolFlagsClass|shimast.SymbolFlagsInterface) == noFlags {
		return noList
	}

	if declarations := symbol.Declarations(); len(declarations) > settings.EmptyLength &&
		isStandardLibraryFile(sourceFileOf(declarations[settings.FirstElement])) {
		if analyzer.checker.GetPropertyOfType(current, lengthName) == nil &&
			!analyzer.hasIterator(current) && analyzer.checker.GetPropertyOfType(current, nextName) == nil {
			return noList
		}

		return collectionList
	}

	kinds := noList
	for _, base := range shimchecker.Checker_getBaseTypes(
		analyzer.checker, analyzer.checker.GetDeclaredTypeOfSymbol(symbol),
	) {
		kinds |= analyzer.ownKindsOf(base)
	}

	return kinds
}

// canServeAs reports whether an object of a class of the library can have a type of the program: it
// has every member that the type asks for, and a function where the type has one.
func (analyzer *Analyzer) canServeAs(class string, asked *shimchecker.Type) bool {
	symbol := analyzer.checker.GetGlobalSymbol(class, shimast.SymbolFlagsType, nil)
	if symbol == nil {
		return false
	}

	members := map[string]*shimast.Symbol{}
	for _, member := range analyzer.checker.GetPropertiesOfType(analyzer.checker.GetDeclaredTypeOfSymbol(symbol)) {
		members[nameOfOperation(member.Name())] = member
	}

	return !slices.ContainsFunc(analyzer.checker.GetPropertiesOfType(asked), func(member *shimast.Symbol) bool {
		held := members[nameOfOperation(member.Name())]
		if held == nil {
			return member.Flags()&shimast.SymbolFlagsOptional == noFlags
		}

		return analyzer.canBeCalled(held) != analyzer.canBeCalled(member)
	})
}

// canBeCalled reports whether a member can be a function.
func (analyzer *Analyzer) canBeCalled(member *shimast.Symbol) bool {
	return slices.ContainsFunc(membersOf(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, member)),
		func(current *shimchecker.Type) bool {
			return saysNothing(current) || analyzer.checker.TypeHasCallOrConstructSignatures(current)
		})
}

// isListOperation reports whether a name is one of an operation of a list that the
// proof that a loop ends relies on. The length is none: an array has its own, which
// a write changes like push and pop do.
func isListOperation(name string) bool {
	return slices.Contains([]string{
		iteratorSymbol, nextName, pushMethod, popMethod, shiftMethod, unshiftMethod, forEachMethod,
	}, name)
}

// isPrototype reports whether an expression is the prototype of a class of the
// library, such as Array.prototype.
func (analyzer *Analyzer) isPrototype(value *shimast.Node) bool {
	value = skipOuter(value)

	return value.Kind == shimast.KindPropertyAccessExpression && value.Name().Text() == prototypeMember &&
		analyzer.isGlobalLibrary(skipOuter(value.Expression()))
}

// assertsList reports whether an assertion gives the type of a list to an object of
// another type. A value of the type any or unknown, as JSON.parse gives it, is no
// such object.
func (analyzer *Analyzer) assertsList(assertion *shimast.Node) bool {
	if !analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(assertion)) {
		return false
	}

	current := analyzer.checker.GetTypeAtLocation(skipOuter(assertion))

	return len(analyzer.checker.GetPropertiesOfType(current)) > settings.EmptyLength &&
		analyzer.ownKindsOf(current) == noList
}
