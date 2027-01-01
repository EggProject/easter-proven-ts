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
	// arrays is the first place that can make such a list, and changed the first one that can
	// change a list that exists, or "".
	arrays  string
	changed string
	// all are these places, in the order of the program.
	all []listReplacement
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

// isAbout reports whether a place replaces one of the operations that are asked for. Without a
// name it asks for each one that a class can have, because whoever asks can call every one of
// them, and for a list that is changed for those that the proof of an end relies on. has,
// includes, add and set make neither another list nor an iterator, and what the last two add
// counts at their call, so they are left out.
func (replaced listReplacement) isAbout(asked []string) bool {
	return replaced.operations == nil || slices.ContainsFunc(replaced.operations, func(operation string) bool {
		if operation == elementAccessor {
			return true
		}

		if len(asked) == settings.EmptyLength {
			return isListOperation(operation) || replaced.makes &&
				!slices.Contains([]string{hasMethod, includesMethod, addMethod, setMethod}, operation)
		}

		return slices.Contains(asked, operation)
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

// replacesOperation reports whether the program can give a list another method of a name. An accessor in
// the place of an element is none: the method of the library then runs the code of the accessor.
func (analyzer *Analyzer) replacesOperation(list *shimast.Node, method string) bool {
	return slices.ContainsFunc(analyzer.searchListReplacements().all, func(replaced listReplacement) bool {
		return (replaced.operations == nil || slices.Contains(replaced.operations, method)) &&
			analyzer.replaces(replaced, list)
	})
}

// replaces reports whether the list of an expression can be one with the operations of a
// replacedModule.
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
	made := analyzer.listMadeAt(node)
	if made == nil {
		return nil
	}

	var operations []string
	if node.Kind == shimast.KindHeritageClause {
		operations = analyzer.ownOperations(node.Parent, made)
		if operations != nil && len(operations) == settings.EmptyLength {
			return nil
		}
	}

	kinds := analyzer.listKindsOf(made)
	if isUnknownType(made) {
		kinds = everyList
	}

	return []listReplacement{{changed: nil, place: "", operations: operations, kinds: kinds, makes: true}}
}

// listMadeAt is the type of the list that a node can make, or nil: a class, a Proxy or an
// assertion makes it.
func (analyzer *Analyzer) listMadeAt(node *shimast.Node) *shimchecker.Type {
	switch node.Kind {
	case shimast.KindHeritageClause:
		return analyzer.extendedList(node)
	case shimast.KindIdentifier:
		if node.Text() == proxyClass {
			return analyzer.madeByProxy(node)
		}
	case shimast.KindAsExpression, shimast.KindTypeAssertionExpression:
		if analyzer.assertsList(node) {
			return analyzer.checker.GetTypeAtLocation(node)
		}
	default:
	}

	return nil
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
	changed := analyzer.assignedLists(node)

	if name := analyzer.writerNamed(node); name != "" {
		if replaced := analyzer.changeBy(node, name); replaced.operations == nil ||
			len(replaced.operations) > settings.EmptyLength {
			changed = append(changed, replaced)
		}
	}

	return changed
}

// assignedLists is changedLists for an assignment.
func (analyzer *Analyzer) assignedLists(node *shimast.Node) []listReplacement {
	var changed []listReplacement

	if assigned := assignedExpression(node); assigned != nil &&
		assigned.Kind != shimast.KindVariableDeclarationList {
		forEachTarget(assigned, func(target *shimast.Node) {
			if operations := analyzer.replacedBy(target); operations == nil ||
				slices.ContainsFunc(operations, func(name string) bool { return name != lengthProperty }) {
				changed = append(changed, analyzer.changeOf(target.Expression(), operations))
			}
		})
	}

	return changed
}

// changeOf is the replacedModule of operations of an object that exists, or of every one when the
// object is nil.
func (analyzer *Analyzer) changeOf(object *shimast.Node, operations []string) listReplacement {
	kinds := everyList
	if object != nil {
		kinds = analyzer.changedKindsOf(analyzer.checker.GetTypeAtLocation(skipOuter(object)))
	}

	if kinds == noList && analyzer.isPrototype(object) {
		// Such as Object.prototype.
		kinds = everyList
	}

	return listReplacement{changed: object, place: "", operations: operations, kinds: kinds, makes: false}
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
	case analyzer.namesSymbol(key):
		return []string{symbolNameSign + key.Name().Text()}
	case isNumberLike(analyzer.checker.GetTypeAtLocation(key)):
		return []string{}
	default:
		return nil
	}
}

// namesSymbol reports whether a key is a symbol of the language, such as Symbol.hasInstance.
func (analyzer *Analyzer) namesSymbol(key *shimast.Node) bool {
	return key.Kind == shimast.KindPropertyAccessExpression &&
		analyzer.isGlobalLibrary(skipOuter(key.Expression())) && skipOuter(key.Expression()).Text() == "Symbol"
}

// getterOfLegacy defines a getter of the object that it is called on.
const getterOfLegacy = "__defineGetter__"

// setterOfLegacy defines a setter of the object that it is called on.
const setterOfLegacy = "__defineSetter__"

// getterFinder and setterFinder give the accessor of a member, also one of the prototype.
const (
	getterFinder = "__lookupGetter__"
	setterFinder = "__lookupSetter__"
)

// writerNamed is the name of the function of the library that writes members into an object,
// or changes its prototype, and that a node names, or "". __proto__ is one too.
func (analyzer *Analyzer) writerNamed(node *shimast.Node) string {
	if node.Kind == shimast.KindElementAccessExpression && analyzer.canNameWriter(node) {
		return calculatedWriter
	}

	if node.Kind != shimast.KindIdentifier &&
		(!isWrittenText(node) || node.Parent.Kind != shimast.KindElementAccessExpression) {
		return ""
	}

	if name := node.Text(); analyzer.isWriter(node, name) {
		return name
	}

	return ""
}

// isWriter reports whether a name stands for __proto__ or for a function of the library that
// writes members or changes the prototype.
func (analyzer *Analyzer) isWriter(node *shimast.Node, name string) bool {
	if name == ancestorMember {
		return !isNameInLiteral(node)
	}

	return slices.Contains([]string{
		assignMethod, setMethod, definePropertyMethod, definePropertiesMethod, setterOfPrototype, getterOfLegacy,
	}, name) && analyzer.isOfLibrary(node, name)
}

// isNameInLiteral reports whether a node names a field in a literal. There __proto__ gives only
// the new object a prototype
// (https://tc39.es/ecma262/#sec-__proto__-property-names-in-object-initializers).
func isNameInLiteral(node *shimast.Node) bool {
	return node.Parent.Kind == shimast.KindPropertyAssignment && node.Parent.Name() == node &&
		!isAssignmentTarget(node.Parent.Parent)
}

// calculatedWriter stands for a function whose name is calculated.
const calculatedWriter = "a calculated name"

// canNameWriter reports whether a calculated name can be one of the functions of Object or
// of Reflect that change an object.
func (analyzer *Analyzer) canNameWriter(access *shimast.Node) bool {
	index := skipOuter(access.AsElementAccessExpression().ArgumentExpression)
	object := analyzer.checker.GetTypeAtLocation(access.Expression())

	return !isWrittenText(index) && !isNumberLike(analyzer.checker.GetTypeAtLocation(index)) &&
		!analyzer.namesSymbol(index) && !saysNothing(object) &&
		analyzer.checker.GetPropertyOfType(object, setterOfPrototype) != nil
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

	switch {
	case symbol == nil || len(symbol.Declarations()) == settings.EmptyLength:
		return name != setMethod && isMemberAccess(node.Parent)
	case name == setMethod:
		return isDeclaredOutside(symbol) &&
			standardFunctionOf(symbol.Declarations()[settings.FirstElement]).owner == reflectNamespace
	default:
		return isDeclaredOutside(symbol)
	}
}

// changeBy is the replacedModule by a use of the writer with a name. The object is nil when it can
// be every one, and the operations are nil when they can be every one.
func (analyzer *Analyzer) changeBy(node *shimast.Node, name string) listReplacement {
	if name == calculatedWriter {
		return analyzer.changeOf(nil, nil)
	}

	if name == ancestorMember && isMemberAccess(node.Parent) {
		return analyzer.changeOf(node.Parent.Expression(), nil)
	}

	call := listedCallOf(node.Parent)
	if call == nil || len(call.Arguments()) == settings.EmptyLength {
		return analyzer.changeOf(nil, nil)
	}

	if hidesArguments(call) {
		return analyzer.changeOf(nil, analyzer.namesSpreadBy(call, name))
	}

	if name == getterOfLegacy {
		return analyzer.changeOf(
			node.Parent.Expression(), withElements(analyzer.namesOf(call.Arguments()[settings.FirstArgument])),
		)
	}

	return analyzer.changeOf(call.Arguments()[settings.FirstArgument], analyzer.namesWrittenBy(call, name))
}

// namesWrittenBy are the names of the members that a call writes into its first argument, or nil
// when it can be every one.
func (analyzer *Analyzer) namesWrittenBy(call *shimast.Node, name string) []string {
	others := call.Arguments()[settings.SecondArgument:]

	switch {
	case len(others) == settings.EmptyLength:
		return nil
	case name == setterOfPrototype:
		if analyzer.inheritsOwnStep(call.Arguments()[settings.FirstArgument], others[settings.FirstElement]) {
			return []string{}
		}

		return namesInherited(others[settings.FirstElement])
	case name == assignMethod:
		return withoutLength(withoutEndedStep(analyzer.namesGivenBy(analyzer.typesOfAll(others)), others))
	case name == definePropertiesMethod:
		return withElements(orUnknown(analyzer.namesGivenBy(analyzer.typesOfAll(others))))
	case name == definePropertyMethod &&
		(len(others) == singleArgument || !givesOnlyData(others[settings.SecondArgument])):
		return withElements(analyzer.namesOf(others[settings.FirstElement]))
	default:
		return analyzer.namesOf(others[settings.FirstElement])
	}
}

// withoutLength leaves out length: Object.assign writes a value, and the length of a list is a field of
// its own that stays a length (https://tc39.es/ecma262/#sec-arraysetlength).
// Whether the list gets longer is asked where the call stands.
func withoutLength(names []string) []string {
	return slices.DeleteFunc(names, func(name string) bool { return name == lengthProperty })
}

// orUnknown gives nil for names when there are none: a type without a member hides those of the object.
func orUnknown(names []string) []string {
	if len(names) == settings.EmptyLength {
		return nil
	}

	return names
}

// elementAccessor stands among the operations for an accessor in the place of an element.
const elementAccessor = "[]"

// withElements adds elementAccessor when one of the names of accessors, which are nil when nobody knows
// them, can be the place of an element: code of the program then runs at every read of the list, and
// can put more into it
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-ordinaryget).
func withElements(names []string) []string {
	if names != nil && (len(names) == settings.EmptyLength || slices.ContainsFunc(names, isNumberName)) {
		return append(names, elementAccessor)
	}

	return names
}

// givesOnlyData reports whether a descriptor is a literal that has no getter and no setter.
func givesOnlyData(descriptor *shimast.Node) bool {
	descriptor = skipOuter(descriptor)

	return descriptor.Kind == shimast.KindObjectLiteralExpression &&
		!slices.ContainsFunc(descriptor.Properties(), func(property *shimast.Node) bool {
			name, isKnown := propertyName(property)

			return !isKnown || name == ancestorMember || name == getMethod || name == setMethod
		})
}

// namesSpreadBy is namesWrittenBy for a call whose arguments stand behind a spread. Only the
// type of the list says what Object.assign gets from it.
func (analyzer *Analyzer) namesSpreadBy(call *shimast.Node, name string) []string {
	if name != assignMethod {
		return nil
	}

	var given []*shimchecker.Type

	for _, argument := range call.Arguments() {
		if argument.Kind != shimast.KindSpreadElement {
			given = append(given, analyzer.checker.GetTypeAtLocation(argument))

			continue
		}

		list := analyzer.checker.GetTypeAtLocation(argument.Expression())
		if !analyzer.isArrayLike(list) || len(analyzer.typeArguments(list)) == settings.EmptyLength {
			return nil
		}

		given = append(given, analyzer.typeArguments(list)...)
	}

	return analyzer.namesGivenBy(given)
}

// namesInherited are the names of the members that an object gets with a new prototype, or nil
// when the prototype can have every one. What the object loses with the old prototype is no
// operation that runs without an end: a call of it throws.
func namesInherited(prototype *shimast.Node) []string {
	if prototype.Kind != shimast.KindObjectLiteralExpression {
		return nil
	}

	names := []string{}

	for _, member := range prototype.Properties() {
		if member.Name() == nil || member.Name().Kind == shimast.KindComputedPropertyName ||
			nameText(member.Name()) == ancestorMember {
			return nil
		}

		names = append(names, nameText(member.Name()))
	}

	return names
}

func (analyzer *Analyzer) typesOfAll(expressions []*shimast.Node) []*shimchecker.Type {
	types := make([]*shimchecker.Type, settings.EmptyLength, len(expressions))
	for _, expression := range expressions {
		types = append(types, analyzer.checker.GetTypeAtLocation(expression))
	}

	return types
}

// namesGivenBy are the names of the members that objects of some types have, or nil when a type
// does not name all that can be a function. What a list itself has are its elements.
func (analyzer *Analyzer) namesGivenBy(objects []*shimchecker.Type) []string {
	names := []string{}

	for _, current := range objects {
		if analyzer.hasUnknownNames(current) {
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

// hasUnknownNames reports whether the type of an object leaves open which functions it has.
func (analyzer *Analyzer) hasUnknownNames(current *shimchecker.Type) bool {
	if saysNothing(current) {
		return true
	}

	others := analyzer.checker.GetStringIndexType(current)

	return others != nil && !isPrimitiveType(others)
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

// extendedList is the list class that a class extends, or nil. A class of an unknown type can be
// one.
func (analyzer *Analyzer) extendedList(clause *shimast.Node) *shimchecker.Type {
	if clause.AsHeritageClause().Token != shimast.KindExtendsKeyword || !isClass(clause.Parent) {
		return nil
	}

	base := analyzer.checker.GetTypeAtLocation(clause.AsHeritageClause().Types.Nodes[settings.FirstElement])
	if base != nil && !isUnknownType(base) && analyzer.ownKindsOf(base) == noList {
		return nil
	}

	return base
}

// ownOperations are the operations of a list class that a class replaces, or nil when it can be
// every one.
func (analyzer *Analyzer) ownOperations(class *shimast.Node, base *shimchecker.Type) []string {
	members := analyzer.namesOfMembers(class)
	if members == nil || isUnknownType(base) {
		return nil
	}

	return slices.DeleteFunc(members, func(operation string) bool {
		return operation != iteratorSymbol && analyzer.checker.GetPropertyOfType(base, operation) == nil
	})
}

// namesOfMembers are the names of the members of a class, or nil when one of them can be every
// name.
func (analyzer *Analyzer) namesOfMembers(class *shimast.Node) []string {
	found := []string{}

	for _, member := range class.Members() {
		name := member.Name()

		switch {
		case name == nil:
		case endsAtFirstStep(member):
		case name.Kind != shimast.KindComputedPropertyName:
			found = append(found, nameText(name))
		default:
			names := analyzer.namesOf(name.Expression())
			if names == nil {
				return nil
			}

			found = append(found, names...)
		}
	}

	return found
}

// changedKindsOf is listKindsOf for an object that a place changes. A type without a named member,
// such as object or a Record<string, unknown>, describes no list: there only the flow of
// the values shows that the object is one (changesObject).
func (analyzer *Analyzer) changedKindsOf(current *shimchecker.Type) listKinds {
	if current != nil && current.Flags()&shimchecker.TypeFlagsTypeParameter != noFlags {
		// Such as this in a class, whose constraint is the class.
		current = analyzer.checker.GetBaseConstraintOfType(current)
	}

	if current == nil ||
		!saysNothing(current) && len(analyzer.checker.GetPropertiesOfType(current)) == settings.EmptyLength {
		return noList
	}

	return analyzer.listKindsOf(current)
}

// listKindsOf are the kinds of lists that a value of a type can be. A type of the program
// that is no list by its own classes can still be the type of one, when a list has all that
// it asks for.
func (analyzer *Analyzer) listKindsOf(current *shimchecker.Type) listKinds {
	kinds := analyzer.ownKindsOf(current)
	if kinds != noList {
		return kinds
	}

	members := slices.DeleteFunc(slices.Clone(unionMembers(current)), isPrimitiveType)
	canBe := func(classes ...string) bool {
		return slices.ContainsFunc(members, func(member *shimchecker.Type) bool {
			return slices.ContainsFunc(classes, func(class string) bool { return analyzer.canServeAs(class, member) })
		})
	}

	if canBe(arrayTypeName) {
		kinds |= arrayList
	}

	if canBe(setTypeName, mapTypeName, uint8ArrayTypeName, "ArrayIterator") {
		kinds |= collectionList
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
		return analyzer.kindsOfLibrary(current)
	}

	kinds := noList
	for _, base := range shimchecker.Checker_getBaseTypes(
		analyzer.checker, analyzer.checker.GetDeclaredTypeOfSymbol(symbol),
	) {
		kinds |= analyzer.ownKindsOf(base)
	}

	return kinds
}

// kindsOfLibrary is ownKindsOf for a type of the library that is no array: it has elements when
// it has a length, an iterator or a next.
func (analyzer *Analyzer) kindsOfLibrary(current *shimchecker.Type) listKinds {
	if analyzer.checker.GetPropertyOfType(current, lengthName) == nil &&
		!analyzer.hasIterator(current) && analyzer.checker.GetPropertyOfType(current, nextName) == nil {
		return noList
	}

	return collectionList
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
	return slices.ContainsFunc(unionMembers(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, member)),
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
