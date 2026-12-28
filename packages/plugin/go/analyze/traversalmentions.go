package analyze

import (
	"cmp"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// functionMentions are the functions that code can run without a call that names
// them: every method, getter and setter, every generator, whose steps run its code,
// every class and every function that the program uses as a value. Only a function
// that stands in a call of a method such as map or sort of an array is none of them,
// because it runs in this call and never behind it.
type functionMentions struct {
	functions []*shimast.Node
	// values are the variables and functions that stand somewhere else than in
	// front of the arguments of a call.
	values map[*shimast.Symbol]bool
	// growing are the methods of the library that add an element and are named
	// without a call, such as all.add.bind(all).
	growing []*shimast.Node
}

// searchMentions searches every file of the program that is no declaration, once.
func (analyzer *Analyzer) searchMentions() *functionMentions {
	if analyzer.functionMentions != nil {
		return analyzer.functionMentions
	}

	found := &functionMentions{functions: nil, values: map[*shimast.Symbol]bool{}, growing: nil}
	analyzer.functionMentions = found

	var functions, classes []*shimast.Node

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		switch {
		case isTypeNode(node):
			return false
		case node.Kind == shimast.KindIdentifier:
			analyzer.recordMention(node, found)
		case shimast.IsFunctionLike(node) && node.Body() != nil:
			functions = append(functions, node)
		case isClass(node):
			classes = append(classes, node)
		default:
		}

		node.ForEachChild(visit)

		return false
	}

	for _, file := range analyzer.program.SourceFiles() {
		if !file.IsDeclarationFile {
			file.AsNode().ForEachChild(visit)
		}
	}

	found.functions = slices.Concat(
		slices.DeleteFunc(functions, func(function *shimast.Node) bool { return !analyzer.runsAsValue(function) }),
		slices.DeleteFunc(classes, found.isUnusedClass),
	)

	return found
}

// isUnusedClass reports whether a class is declared by a name that never stands for
// its value.
func (found *functionMentions) isUnusedClass(class *shimast.Node) bool {
	return class.Kind == shimast.KindClassDeclaration && class.Symbol() != nil && !found.values[class.Symbol()]
}

// recordMention records a name that stands for a value and is not called at once.
func (analyzer *Analyzer) recordMention(name *shimast.Node, found *functionMentions) {
	parent := name.Parent

	switch parent.Kind {
	case shimast.KindShorthandPropertyAssignment:
		analyzer.recordValue(analyzer.checker.GetShorthandAssignmentValueSymbol(parent), found)
	case shimast.KindImportSpecifier, shimast.KindExportSpecifier, shimast.KindImportClause,
		shimast.KindNamespaceImport, shimast.KindExportAssignment:
	case shimast.KindPropertyAccessExpression:
		if parent.Name() == name {
			found.recordMethod(parent)

			return
		}

		analyzer.recordValue(analyzer.checker.GetSymbolAtLocation(name), found)
	default:
		if parent.Name() != name && !runsDirectly(name) {
			analyzer.recordValue(analyzer.checker.GetSymbolAtLocation(name), found)
		}
	}
}

// recordMethod records a method that makes a value larger and is not called at once.
func (found *functionMentions) recordMethod(access *shimast.Node) {
	if callOf(access) == nil && slices.Contains(growingMethods(), access.Name().Text()) {
		found.growing = append(found.growing, access)
	}
}

// recordValue records a variable, or nil, that stands for its value.
func (analyzer *Analyzer) recordValue(symbol *shimast.Symbol, found *functionMentions) {
	if symbol != nil {
		found.values[analyzer.checker.SkipAlias(symbol)] = true
	}
}

// runsDirectly reports whether a name stands in front of the arguments of a call or
// new.
func runsDirectly(name *shimast.Node) bool {
	call := callOf(name)

	return call != nil && (call.Kind == shimast.KindCallExpression || call.Kind == shimast.KindNewExpression)
}

// runsAsValue reports whether code can run a function without naming it in a call.
func (analyzer *Analyzer) runsAsValue(function *shimast.Node) bool {
	if makesGenerator(function) {
		return true
	}

	switch function.Kind {
	case shimast.KindMethodDeclaration, shimast.KindGetAccessor, shimast.KindSetAccessor:
		return true
	case shimast.KindFunctionDeclaration:
		return function.Symbol() == nil || analyzer.functionMentions.values[function.Symbol()]
	case shimast.KindFunctionExpression, shimast.KindArrowFunction:
		parent := withOuter(function).Parent
		if parent.Kind == shimast.KindVariableDeclaration && isConstantDeclaration(parent) && parent.Symbol() != nil {
			return analyzer.functionMentions.values[parent.Symbol()]
		}

		return !analyzer.runsInCall(parent)
	default:
		return false
	}
}

// runsInCall reports whether a node is a call of a method of an array, a text, a Set
// or a Map that runs the functions which it gets before it returns, and keeps none
// of them. Every other method, such as push, can keep a function that runs later.
func (analyzer *Analyzer) runsInCall(call *shimast.Node) bool {
	if call.Kind != shimast.KindCallExpression || !analyzer.callsStandardLibrary(call) {
		return false
	}

	callee := skipOuter(call.Expression())

	return callee.Kind == shimast.KindPropertyAccessExpression && slices.Contains([]string{
		everyMethod,
		filterMethod,
		findMethod,
		findIndexMethod,
		findLastMethod,
		findLastIndexMethod,
		flatMapMethod,
		forEachMethod,
		mapMethod,
		reduceMethod,
		reduceRightMethod,
		replaceMethod,
		replaceAllMethod,
		someMethod,
		sortMethod,
		toSortedMethod,
	}, callee.Name().Text()) &&
		analyzer.collectionOf(analyzer.checker.GetTypeAtLocation(callee.Expression())) != noCollection
}

// inValues searches the functions that code can run which the search does not see.
func (growth *growthSearch) inValues() {
	if growth.searchedValues {
		return
	}

	growth.searchedValues = true

	methods := growth.analyzer.searchMentions().growing

	held := slices.IndexFunc(methods, func(method *shimast.Node) bool { return growth.mayBeHeld(method.Expression()) })
	if held != notFound {
		growth.adds(methods[held])

		return
	}

	for _, function := range growth.analyzer.searchMentions().functions {
		if growth.added != nil {
			return
		}

		growth.inHidden(function, func() { growth.inCode(cmp.Or(function.Body(), function)) })
	}
}
