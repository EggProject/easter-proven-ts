package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// listReplacements are the first places of the program that give a built-in list, a
// Set, a Map or a text another iterator, push, pop, shift, unshift or length than
// ECMAScript does, or "" for a kind that does not occur.
type listReplacements struct {
	// made is a place that can make such a list: a class that extends a built-in
	// one, a Proxy, or an assertion that makes a list of an object that is none.
	made string
	// changed is a place that can change every list: a write or a definition of one
	// of these names on a value that is not of a class of the program.
	changed string
}

// replacedListOperation is the first place where the program gives a list of the
// library an operation of its own, or "" when there is none. With such a place, a
// list whose creation is not visible can have an iterator that never ends, and a
// push that adds nothing.
func (analyzer *Analyzer) replacedListOperation() string {
	found := analyzer.searchListReplacements()
	if found.changed != "" {
		return found.changed
	}

	return found.made
}

// replacedOperationOf is the place that can give a list, a Set, a Map or a text an
// operation of its own, or "". A class or a Proxy cannot for a value that a literal
// or the library makes.
func (analyzer *Analyzer) replacedOperationOf(list *shimast.Node) string {
	symbol := analyzer.variableOf(list)
	if analyzer.makesValue(list) || symbol != nil && analyzer.isNewValue(symbol) {
		return analyzer.searchListReplacements().changed
	}

	return analyzer.replacedListOperation()
}

// searchListReplacements searches every file that is no declaration, also one that
// the configuration excludes, once.
func (analyzer *Analyzer) searchListReplacements() *listReplacements {
	if analyzer.listOperations != nil {
		return analyzer.listOperations
	}

	found := &listReplacements{made: "", changed: ""}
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
	if found.made == "" && analyzer.makesOwnList(node) {
		found.made = analyzer.location(file, node)
	}

	if found.changed == "" && analyzer.changesLists(node) {
		found.changed = analyzer.location(file, node)
	}

	node.ForEachChild(func(part *shimast.Node) bool {
		analyzer.collectReplacements(file, part, found)

		return false
	})
}

// makesOwnList reports whether a node can make a list whose operations are not
// those of the library.
func (analyzer *Analyzer) makesOwnList(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindHeritageClause:
		return analyzer.extendsList(node)
	case shimast.KindIdentifier:
		return node.Text() == "Proxy" && !isTypeNode(node.Parent)
	case shimast.KindAsExpression, shimast.KindTypeAssertionExpression:
		return analyzer.assertsList(node)
	default:
		return false
	}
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

// definesOperation reports whether a name is one of a function that gives an object
// other operations, unless it is called for an object of a class of the program.
func (analyzer *Analyzer) definesOperation(name *shimast.Node) bool {
	if name.Text() == "__proto__" {
		return true
	}

	if !slices.Contains([]string{
		"defineProperty", "defineProperties", "setPrototypeOf", "__defineGetter__",
	}, name.Text()) {
		return false
	}

	call := callOf(name.Parent)

	return call == nil || len(call.Arguments()) == settings.EmptyLength ||
		!analyzer.isOfOwnClass(call.Arguments()[settings.FirstArgument])
}

// listClasses are the classes of ECMAScript whose elements a loop can take.
func listClasses() []string {
	return []string{
		"Array", "ReadonlyArray", "Set", "ReadonlySet", "Map", "ReadonlyMap", "String", "Iterator", "ArrayBuffer",
		"Int8Array", "Uint8Array", "Uint8ClampedArray", "Int16Array", "Uint16Array", "Int32Array", "Uint32Array",
		"Float16Array", "Float32Array", "Float64Array", "BigInt64Array", "BigUint64Array",
	}
}

// extendsList reports whether a class extends a list of the library, or a value
// whose class is not known.
func (analyzer *Analyzer) extendsList(clause *shimast.Node) bool {
	if clause.AsHeritageClause().Token != shimast.KindExtendsKeyword ||
		clause.Parent.Kind == shimast.KindInterfaceDeclaration {
		return false
	}

	return slices.ContainsFunc(clause.AsHeritageClause().Types.Nodes, func(base *shimast.Node) bool {
		return analyzer.mayBeList(analyzer.checker.GetTypeAtLocation(base))
	})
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
		index := skipOuter(target.AsElementAccessExpression().ArgumentExpression)
		if index.Kind == shimast.KindStringLiteral || index.Kind == shimast.KindNoSubstitutionTemplateLiteral {
			return isListOperation(index.Text()) && !analyzer.isOfOwnClass(target.Expression())
		}

		current := analyzer.checker.GetTypeAtLocation(index)

		return (current == nil || current.Flags()&(shimchecker.TypeFlagsNumberLike) == noFlags) &&
			analyzer.mayBeList(analyzer.checker.GetTypeAtLocation(target.Expression()))
	default:
		return false
	}
}

// isListOperation reports whether a name is one of an operation of a list that the
// proof that a loop ends relies on. The length is none: an array has its own, which
// a write changes like push and pop do.
func isListOperation(name string) bool {
	return slices.Contains([]string{"next", pushMethod, popMethod, shiftMethod, unshiftMethod, forEachMethod}, name)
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

	return value.Kind == shimast.KindPropertyAccessExpression && value.Name().Text() == "prototype" &&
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
