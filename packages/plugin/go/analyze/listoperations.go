package analyze

import (
	"cmp"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// listReplacements are the first places of the program that give a built-in list, a
// Set, a Map or a text another iterator, push, pop, shift, unshift or length than
// ECMAScript does, or "" for a kind that does not occur.
type listReplacements struct {
	// given are the names of the methods that Object.assign gives a list, a Set or a Map.
	given map[string]bool
	// arrays is a place that can make such a list: a class that extends a built-in
	// one and declares such an operation, a Proxy, or an assertion that makes a list
	// of an object that is none.
	arrays string
	// collections is the same for a Set, a Map and every other value that has
	// elements. An object of their classes is no value of the type of an array.
	collections string
	// changed is a place that can change every list: a write or a definition of one
	// of these names on a value that is not of a class of the program.
	changed string
	// prototypes says that the program can give a class another base class than the one
	// that it names.
	prototypes bool
	// texts says that the program can give every text or every regular expression
	// another method.
	texts bool
}

// replacedOperationOf is the place that can give a list, a Set, a Map or a text an
// operation of its own, or "". A class or a Proxy cannot for a value that a literal
// or the library makes, and neither can for a text.
func (analyzer *Analyzer) replacedOperationOf(list *shimast.Node) string {
	found := analyzer.searchListReplacements()

	switch {
	case found.changed != "" || analyzer.isPrimitive(list) || analyzer.isPlainList(list):
		return found.changed
	case analyzer.isArrayLike(analyzer.presentType(list)):
		return found.arrays
	case analyzer.hasLengthOfList(list):
		// Such as string[] | string, or a list of the library with further fields.
		return cmp.Or(found.arrays, found.collections)
	default:
		return found.collections
	}
}

// isPlainList reports whether an expression gives a list, a Set or a Map that a
// literal or the library has made, so that it has the operations of the library. A
// method such as map gives a list of the class of its own list.
func (analyzer *Analyzer) isPlainList(expression *shimast.Node) bool {
	if symbol := analyzer.variableOf(expression); symbol != nil {
		return analyzer.holdsNewValue(symbol) && analyzer.isPlainList(symbol.ValueDeclaration().Initializer())
	}

	if !analyzer.makesValue(expression) {
		return false
	}

	call := skipOuter(expression)
	if call.Kind != shimast.KindCallExpression {
		return true
	}

	receiver := skipOuter(call.Expression()).Expression()

	return !analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(receiver)) || analyzer.isPlainList(receiver)
}

// searchListReplacements searches every file that is no declaration, also one that
// the configuration excludes, once.
func (analyzer *Analyzer) searchListReplacements() *listReplacements {
	if analyzer.listOperations != nil {
		return analyzer.listOperations
	}

	found := &listReplacements{
		given: map[string]bool{}, arrays: "", collections: "", changed: "", prototypes: false, texts: false,
	}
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
	if made := analyzer.makesOwnList(node); made != nil {
		analyzer.noteOwnList(file, node, made, found)
	}

	if found.changed == "" && analyzer.changesLists(node) {
		found.changed = analyzer.location(file, node)
	}

	if found.changed == "" && analyzer.assignsUnknownMethods(node, found.given) {
		found.changed = analyzer.location(file, node)
	}

	found.prototypes = found.prototypes || analyzer.changesPrototype(node)
	found.texts = found.texts || analyzer.reachesTexts(node)

	node.ForEachChild(func(part *shimast.Node) bool {
		analyzer.collectReplacements(file, part, found)

		return false
	})
}

// noteOwnList notes the first place that makes a list with operations of its own.
func (analyzer *Analyzer) noteOwnList(
	file *shimast.SourceFile,
	node *shimast.Node,
	made *shimchecker.Type,
	found *listReplacements,
) {
	if found.arrays == "" && (isUnknownType(made) || analyzer.isArrayLike(made)) {
		found.arrays = analyzer.location(file, node)
	}

	if found.collections == "" && !analyzer.isArrayLike(made) {
		found.collections = analyzer.location(file, node)
	}
}

// isUnknownType reports whether a value of a type can be everything.
func isUnknownType(current *shimchecker.Type) bool {
	return current.Flags()&(shimchecker.TypeFlagsAny|shimchecker.TypeFlagsUnknown|
		shimchecker.TypeFlagsUnionOrIntersection|shimchecker.TypeFlagsTypeParameter) != noFlags
}

// makesOwnList is the type of the lists that a node can make and whose operations
// are not those of the library, or nil.
func (analyzer *Analyzer) makesOwnList(node *shimast.Node) *shimchecker.Type {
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

	if current := analyzer.checker.GetTypeAtLocation(made); analyzer.mayBeList(current) {
		return current
	}

	return nil
}

// changesLists reports whether a node can give an existing list another operation.
func (analyzer *Analyzer) changesLists(node *shimast.Node) bool {
	if node.Kind == shimast.KindIdentifier {
		return analyzer.definesOperation(node)
	}

	assigned := assignedExpression(node)
	if assigned == nil || assigned.Kind == shimast.KindVariableDeclarationList {
		return false
	}

	changes := false

	forEachTarget(assigned, func(target *shimast.Node) {
		changes = changes || analyzer.replacesOperation(target)
	})

	return changes
}

// assignsUnknownMethods notes the names of the methods that Object.assign gives a list, a Set
// or a Map, and reports whether it can give others too.
func (analyzer *Analyzer) assignsUnknownMethods(call *shimast.Node, given map[string]bool) bool {
	if call.Kind != shimast.KindCallExpression || writerName(calleeOf(call)) != assignMethod ||
		len(call.Arguments()) == settings.EmptyLength {
		return false
	}

	target := analyzer.checker.GetTypeAtLocation(call.Arguments()[settings.FirstArgument])

	return !saysNothing(target) && analyzer.mayBeList(target) &&
		slices.ContainsFunc(call.Arguments()[settings.SecondArgument:], func(source *shimast.Node) bool {
			return source.Kind == shimast.KindSpreadElement ||
				!analyzer.noteNames(analyzer.checker.GetTypeAtLocation(source), given)
		})
}

// noteNames notes the names of the members that a value of a type has, and reports whether
// these are all that can be a function. What a list itself has are its elements, and a member
// with a symbol as its key can be the iterator, which every traversal runs.
func (analyzer *Analyzer) noteNames(current *shimchecker.Type, given map[string]bool) bool {
	if saysNothing(current) {
		return false
	}

	others := analyzer.checker.GetStringIndexType(current)
	isWhole := others == nil || isPrimitiveType(others)

	if !analyzer.isArrayLike(current) {
		for _, member := range analyzer.checker.GetPropertiesOfType(current) {
			given[member.Name()] = true
			isWhole = isWhole && !isSymbolName(member.Name())
		}
	}

	return isWhole
}

// givesMethod reports whether the program gives the object of a call another method with the
// name that the call uses, as in list.at = own. A class that extends a list, and a function
// that defines members of every name, count for every method (searchListReplacements).
func (analyzer *Analyzer) givesMethod(object *shimast.Node, method string) bool {
	return !analyzer.isPrimitive(object) && (analyzer.searchListReplacements().given[method] ||
		slices.ContainsFunc(analyzer.accessorsByName()[method], func(code memberCode) bool {
			return code.changed != nil && analyzer.canServe(code, object)
		}))
}

// definesOperation reports whether a name is one of a function that gives an object
// other operations, unless it is called for an object of a class of the program.
func (analyzer *Analyzer) definesOperation(name *shimast.Node) bool {
	if name.Text() == "__proto__" {
		// As the name of a field in a literal it gives only the new object a
		// prototype (https://tc39.es/ecma262/#sec-__proto__-property-names-in-object-initializers).
		return name.Parent.Kind != shimast.KindPropertyAssignment || name.Parent.Name() != name ||
			isAssignmentTarget(name.Parent.Parent)
	}

	if !slices.Contains([]string{
		definePropertyMethod, definePropertiesMethod, setterOfPrototype, getterDefiner,
	}, name.Text()) {
		return false
	}

	call := listedCallOf(name.Parent)

	return call == nil || len(call.Arguments()) == settings.EmptyLength ||
		!analyzer.isOfOwnClass(call.Arguments()[settings.FirstArgument])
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

// listClasses are the classes of ECMAScript whose elements a loop can take.
func listClasses() []string {
	return []string{
		arrayTypeName,
		readonlyArrayTypeName,
		setTypeName,
		readonlySetTypeName,
		mapTypeName,
		readonlyMapTypeName,
		stringObject,
		iteratorClass,
		"ArrayBuffer",
		"Int8Array",
		uint8ArrayTypeName,
		"Uint8ClampedArray",
		"Int16Array",
		"Uint16Array",
		"Int32Array",
		"Uint32Array",
		"Float16Array",
		"Float32Array",
		"Float64Array",
		"BigInt64Array",
		"BigUint64Array",
	}
}

// extendedList is the type of the list of the library that a class extends with an
// operation of its own, or of a value whose class is not known, or nil. A class
// that extends such a class of the program again is no other place.
func (analyzer *Analyzer) extendedList(clause *shimast.Node) *shimchecker.Type {
	if clause.AsHeritageClause().Token != shimast.KindExtendsKeyword || !isClass(clause.Parent) {
		return nil
	}

	base := analyzer.checker.GetTypeAtLocation(clause.AsHeritageClause().Types.Nodes[settings.FirstElement])
	if !analyzer.mayBeList(base) {
		return nil
	}

	if !isUnknownType(base) && !slices.ContainsFunc(clause.Parent.Members(), func(member *shimast.Node) bool {
		return analyzer.replacesMember(base, member)
	}) {
		return nil
	}

	return base
}

// replacesMember reports whether a member of a class has the name of a member of the
// list that the class extends, or a name that is calculated, such as
// [Symbol.iterator]. Also a method that only reads, such as at or has, can then run
// code that changes another list.
func (analyzer *Analyzer) replacesMember(base *shimchecker.Type, member *shimast.Node) bool {
	name := member.Name()

	return name != nil && (name.Kind == shimast.KindComputedPropertyName ||
		analyzer.checker.GetPropertyOfType(base, nameText(name)) != nil)
}

// mayBeList reports whether a value of a type can be a list of the library: it is
// one, or its type is not known.
func (analyzer *Analyzer) mayBeList(current *shimchecker.Type) bool {
	switch {
	case current == nil || current.Flags()&(shimchecker.TypeFlagsAny|shimchecker.TypeFlagsUnknown) != noFlags:
		return true
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(current.Types(), analyzer.mayBeList)
	case analyzer.isArrayLike(current):
		return true
	default:
		return current.Symbol() != nil && slices.Contains(listClasses(), current.Symbol().Name())
	}
}

// replacesOperation reports whether an assignment to a target gives a list another
// operation. A computed name that is no number and no known text can be every name.
func (analyzer *Analyzer) replacesOperation(target *shimast.Node) bool {
	switch target.Kind {
	case shimast.KindPropertyAccessExpression:
		return isListOperation(target.Name().Text()) && !analyzer.isOfOwnClass(target.Expression())
	case shimast.KindElementAccessExpression:
		return analyzer.replacesNamed(target)
	default:
		return false
	}
}

// replacesNamed is replacesOperation for an element: list["push"] = ...
func (analyzer *Analyzer) replacesNamed(target *shimast.Node) bool {
	index := skipOuter(target.AsElementAccessExpression().ArgumentExpression)
	if isWrittenText(index) {
		return isListOperation(index.Text()) && !analyzer.isOfOwnClass(target.Expression())
	}

	current := analyzer.checker.GetTypeAtLocation(index)

	return (current == nil || current.Flags()&shimchecker.TypeFlagsNumberLike == noFlags) &&
		analyzer.mayBeList(analyzer.checker.GetTypeAtLocation(target.Expression())) &&
		!analyzer.takesOnlyData(target.Expression())
}

// isListOperation reports whether a name is one of an operation of a list that the
// proof that a loop ends relies on. The length is none: an array has its own, which
// a write changes like push and pop do.
func isListOperation(name string) bool {
	return slices.Contains([]string{nextName, pushMethod, popMethod, shiftMethod, unshiftMethod, forEachMethod}, name)
}

// isOfOwnClass reports whether a value is of a class, an interface or an object
// type of the program, and so no list of the library.
func (analyzer *Analyzer) isOfOwnClass(value *shimast.Node) bool {
	return !analyzer.mayBeList(analyzer.checker.GetTypeAtLocation(value)) && !analyzer.isPrototype(value)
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

	return len(analyzer.checker.GetPropertiesOfType(current)) > settings.EmptyLength && !analyzer.mayBeList(current)
}
