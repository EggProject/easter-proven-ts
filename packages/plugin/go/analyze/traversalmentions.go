package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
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
	if analyzer.mentions != nil {
		return analyzer.mentions
	}

	found := &functionMentions{functions: nil, values: map[*shimast.Symbol]bool{}, growing: nil}
	analyzer.mentions = found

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

	found.functions = slices.DeleteFunc(functions, func(function *shimast.Node) bool {
		return !analyzer.runsAsValue(function)
	})
	found.functions = append(found.functions, slices.DeleteFunc(classes, func(class *shimast.Node) bool {
		return class.Kind == shimast.KindClassDeclaration && class.Symbol() != nil && !found.values[class.Symbol()]
	})...)

	return found
}

// recordMention records a name that stands for a value and is not called at once.
func (analyzer *Analyzer) recordMention(name *shimast.Node, found *functionMentions) {
	parent := name.Parent

	switch parent.Kind {
	case shimast.KindShorthandPropertyAssignment:
		if symbol := analyzer.checker.GetShorthandAssignmentValueSymbol(parent); symbol != nil {
			found.values[analyzer.checker.SkipAlias(symbol)] = true
		}

		return
	case shimast.KindImportSpecifier, shimast.KindExportSpecifier, shimast.KindImportClause,
		shimast.KindNamespaceImport, shimast.KindExportAssignment:
		return
	case shimast.KindPropertyAccessExpression:
		if parent.Name() == name {
			if callOf(parent) == nil && slices.Contains(growingMethods(), name.Text()) {
				found.growing = append(found.growing, parent)
			}

			return
		}
	default:
		if parent.Name() == name || runsDirectly(name) {
			return
		}
	}

	if symbol := analyzer.checker.GetSymbolAtLocation(name); symbol != nil {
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
		return function.Symbol() == nil || analyzer.mentions.values[function.Symbol()]
	case shimast.KindFunctionExpression, shimast.KindArrowFunction:
		parent := withOuter(function).Parent
		if parent.Kind == shimast.KindVariableDeclaration && isConstantDeclaration(parent) && parent.Symbol() != nil {
			return analyzer.mentions.values[parent.Symbol()]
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
		"every", filterMethod, "find", "findIndex", "findLast", "findLastIndex", "flatMap", forEachMethod, "map",
		reduceMethod, reduceRightMethod, "replace", "replaceAll", "some", sortMethod, toSortedMethod,
	}, callee.Name().Text()) &&
		analyzer.collectionOf(analyzer.checker.GetTypeAtLocation(callee.Expression())) != noCollection
}

// inValues searches the functions that code can run which the search does not see.
func (growth *growthSearch) inValues() {
	if growth.searchedValues {
		return
	}

	growth.searchedValues = true

	for _, method := range growth.analyzer.searchMentions().growing {
		if growth.mayBeHeld(method.Expression()) {
			growth.adds(method)

			return
		}
	}

	for _, function := range growth.analyzer.searchMentions().functions {
		if growth.added != nil {
			return
		}

		if growth.functions[function] {
			continue
		}

		growth.functions[function] = true

		if code := function.Body(); code != nil {
			growth.inCode(code)
		} else {
			growth.inCode(function)
		}
	}
}

// inConstruction searches the code that new runs for a class of the project.
func (growth *growthSearch) inConstruction(call *shimast.Node) {
	class := growth.analyzer.classOf(skipOuter(call.Expression()))
	if class == nil {
		growth.inUnknown(call)

		return
	}

	for range settings.ExecutionDepthLimit {
		for _, member := range class.Members() {
			switch {
			case member.Kind == shimast.KindConstructor && member.Body() != nil:
				growth.inFunction(call, member)
			case member.Kind == shimast.KindPropertyDeclaration && member.Initializer() != nil:
				growth.inCode(member.Initializer())
			default:
			}
		}

		base := extendedClass(class)
		if base == nil || growth.analyzer.isGlobalLibrary(base) {
			return
		}

		if class = growth.analyzer.classOf(base); class == nil {
			break
		}
	}

	growth.inUnknown(call)
}

// extendedClass is the expression of the class that a class extends, or nil.
func extendedClass(class *shimast.Node) *shimast.Node {
	clauses := class.ClassLikeData().HeritageClauses
	if clauses == nil {
		return nil
	}

	for _, clause := range clauses.Nodes {
		if clause.AsHeritageClause().Token == shimast.KindExtendsKeyword {
			return skipOuter(clause.AsHeritageClause().Types.Nodes[settings.FirstArgument].Expression())
		}
	}

	return nil
}

// classOf is the class of the project that a name stands for, or nil.
func (analyzer *Analyzer) classOf(name *shimast.Node) *shimast.Node {
	symbol := analyzer.namedVariable(name)
	if symbol == nil || symbol.ValueDeclaration() == nil ||
		symbol.ValueDeclaration().Kind != shimast.KindClassDeclaration ||
		!analyzer.isProjectFile(sourceFileOf(symbol.ValueDeclaration())) {
		return nil
	}

	return symbol.ValueDeclaration()
}
