package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// functionMentions are the functions that code can run without a call that names
// them: every method, getter and setter, and every function that the program uses as
// a value. A function that stands directly in a call is none of them, because the
// ownership rules compare what it changes with the other arguments (CP403).
type functionMentions struct {
	functions []*shimast.Node
	// values are the variables and functions that stand somewhere else than in
	// front of the arguments of a call.
	values map[*shimast.Symbol]bool
	// members are the names of the fields and methods that do.
	members map[string]bool
}

// searchMentions searches every file of the program that is no declaration, once.
func (analyzer *Analyzer) searchMentions() *functionMentions {
	if analyzer.mentions != nil {
		return analyzer.mentions
	}

	found := &functionMentions{functions: nil, values: map[*shimast.Symbol]bool{}, members: map[string]bool{}}
	analyzer.mentions = found

	var functions []*shimast.Node

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		switch {
		case isTypeNode(node):
			return false
		case node.Kind == shimast.KindIdentifier:
			analyzer.recordMention(node, found)
		case shimast.IsFunctionLike(node) && node.Body() != nil:
			functions = append(functions, node)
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
		return !found.runsAsValue(function)
	})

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
			if !isCalledPlainly(parent) {
				found.members[name.Text()] = true
			}

			return
		}
	default:
		if parent.Name() == name || isCalledPlainly(name) {
			return
		}
	}

	if symbol := analyzer.checker.GetSymbolAtLocation(name); symbol != nil {
		found.values[analyzer.checker.SkipAlias(symbol)] = true
	}
}

// isCalledPlainly reports whether an expression is called, and every argument stands
// in the call for itself.
func isCalledPlainly(callee *shimast.Node) bool {
	call := callOf(callee)

	return call != nil && !slices.ContainsFunc(call.Arguments(), func(argument *shimast.Node) bool {
		return argument.Kind == shimast.KindSpreadElement
	})
}

// runsAsValue reports whether code can run a function without naming it in a call.
func (found *functionMentions) runsAsValue(function *shimast.Node) bool {
	switch function.Kind {
	case shimast.KindMethodDeclaration, shimast.KindGetAccessor, shimast.KindSetAccessor:
		return true
	case shimast.KindFunctionDeclaration:
		return function.Symbol() == nil || found.values[function.Symbol()]
	case shimast.KindFunctionExpression, shimast.KindArrowFunction:
		parent := withOuter(function).Parent
		if parent.Kind == shimast.KindVariableDeclaration && isConstantDeclaration(parent) && parent.Symbol() != nil {
			return found.values[parent.Symbol()]
		}

		return parent.Kind != shimast.KindCallExpression && parent.Kind != shimast.KindNewExpression ||
			passesArguments(parent)
	default:
		return false
	}
}

// passesArguments reports whether a call gives its arguments to a function that it
// does not name, as call, apply and bind do.
func passesArguments(call *shimast.Node) bool {
	name := accessedName(skipOuter(call.Expression()))

	return name != nil && slices.Contains([]string{"call", "apply", "bind", "construct"}, name.Text())
}

// isOnlyCalled reports whether every place of the program that names a function
// calls it with the arguments that stand there. Only then the ownership rules see
// that no two parameters get the same value.
func (analyzer *Analyzer) isOnlyCalled(function *shimast.Node) bool {
	found := analyzer.searchMentions()

	switch function.Kind {
	case shimast.KindConstructor:
		return function.Parent.Symbol() != nil && !found.values[function.Parent.Symbol()]
	case shimast.KindFunctionDeclaration:
		return function.Symbol() != nil && !found.values[function.Symbol()]
	case shimast.KindMethodDeclaration:
		return function.Name().Kind == shimast.KindIdentifier && !found.members[function.Name().Text()]
	case shimast.KindFunctionExpression, shimast.KindArrowFunction:
		parent := withOuter(function).Parent

		switch parent.Kind {
		case shimast.KindVariableDeclaration:
			return isConstantDeclaration(parent) && parent.Symbol() != nil && !found.values[parent.Symbol()]
		case shimast.KindPropertyAssignment, shimast.KindPropertyDeclaration:
			return parent.Name().Kind == shimast.KindIdentifier && !found.members[parent.Name().Text()]
		default:
			return false
		}
	default:
		return false
	}
}

// inValues searches the functions that code can run which the search does not see.
func (growth *growthSearch) inValues() {
	if growth.searchedValues {
		return
	}

	growth.searchedValues = true

	for _, function := range growth.analyzer.searchMentions().functions {
		if growth.added != nil {
			return
		}

		if !growth.functions[function] {
			growth.functions[function] = true
			growth.inCode(function.Body())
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

// isOnlyField reports whether an expression is a private field of this that holds a
// new value which nothing else holds: every use of the field reads it or calls a
// method of the library on it.
func (analyzer *Analyzer) isOnlyField(expression *shimast.Node) bool {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindPropertyAccessExpression ||
		skipOuter(expression.Expression()).Kind != shimast.KindThisKeyword {
		return false
	}

	symbol := analyzer.checker.GetSymbolAtLocation(expression.Name())
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}

	declaration := symbol.ValueDeclaration()

	return declaration.Kind == shimast.KindPropertyDeclaration && declaration.Initializer() != nil &&
		(declaration.Name().Kind == shimast.KindPrivateIdentifier ||
			declaration.ModifierFlags()&shimast.ModifierFlagsPrivate != noFlags) &&
		analyzer.makesValue(declaration.Initializer()) && analyzer.keepsField(symbol)
}

// keepsField reports whether no use of a private field gives its value away.
func (analyzer *Analyzer) keepsField(symbol *shimast.Symbol) bool {
	keeps := true

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if node.Kind == shimast.KindStringLiteral && node.Text() == symbol.Name() ||
			(node.Kind == shimast.KindIdentifier || node.Kind == shimast.KindPrivateIdentifier) &&
				node.Parent.Name() == node && node.Parent.Kind != shimast.KindPropertyDeclaration &&
				analyzer.checker.GetSymbolAtLocation(node) == symbol && !analyzer.keepsInField(node.Parent) {
			keeps = false
		}

		node.ForEachChild(visit)

		return !keeps
	}
	sourceFileOf(symbol.ValueDeclaration()).AsNode().ForEachChild(visit)

	return keeps
}

// keepsInField reports whether the use of a field reads its value or calls a method of
// the library on it that does not return it.
func (analyzer *Analyzer) keepsInField(access *shimast.Node) bool {
	if access.Kind != shimast.KindPropertyAccessExpression || isWriteTarget(access) {
		return false
	}

	access = withOuter(access)

	switch parent := access.Parent; parent.Kind {
	case shimast.KindSpreadElement:
		return true
	case shimast.KindForOfStatement:
		return parent.Expression() == access
	case shimast.KindElementAccessExpression:
		return parent.Expression() == access && callOf(parent) == nil
	case shimast.KindPropertyAccessExpression:
		call := callOf(parent)

		return call == nil || call.Kind == shimast.KindCallExpression && analyzer.callsStandardLibrary(call) &&
			!analyzer.givesReceiver(call, parent.Name().Text())
	default:
		return false
	}
}
