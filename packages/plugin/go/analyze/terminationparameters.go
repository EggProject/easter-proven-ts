package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// areTwoLists reports whether two parameters of a function never hold the same
// list. The ownership rules refuse a call that gives one list to both when the
// function can change one of them (CP403), and they see every call of a function
// that runs only where the program calls it by its name.
func (analyzer *Analyzer) areTwoLists(first, second *shimast.Symbol) bool {
	function := functionOfParameter(first)

	return analyzer.ownership && function != nil && first != second && function == functionOfParameter(second) &&
		!analyzer.isAssignedIn(first, function) && !analyzer.isAssignedIn(second, function) &&
		!mentionsArguments(function) && analyzer.runsOnlyByName(function)
}

// functionOfParameter is the function that gets the value of a variable from its
// caller, or nil. A default value can be the value of another parameter.
func functionOfParameter(symbol *shimast.Symbol) *shimast.Node {
	declaration := symbol.ValueDeclaration()
	if declaration == nil || declaration.Kind != shimast.KindParameter || declaration.Initializer() != nil ||
		declaration.AsParameterDeclaration().DotDotDotToken != nil {
		return nil
	}

	return declaration.Parent
}

// runsOnlyByName reports whether the project calls a function only directly by its
// name. Another way to run it, such as call, apply, a callback or an interface with
// the same member, hides the arguments from the rules for a call.
func (analyzer *Analyzer) runsOnlyByName(function *shimast.Node) bool {
	declaration := declarationOfFunction(function)
	if declaration == nil {
		return false
	}

	name := declaration.Name()
	direct := true

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		direct = direct && !analyzer.givesModule(node) && (node == name || !isNamed(node, nameText(name)) || isCalledName(node))
		if direct {
			node.ForEachChild(visit)
		}

		return !direct
	}

	for _, file := range analyzer.program.SourceFiles() {
		if !file.IsDeclarationFile {
			file.AsNode().ForEachChild(visit)
		}
	}

	return direct
}

// declarationOfFunction is what gives a function its name: a function declaration,
// a method of a class, or the constant that holds a function expression.
func declarationOfFunction(function *shimast.Node) *shimast.Node {
	switch function.Kind {
	case shimast.KindFunctionDeclaration:
		if function.Name() != nil {
			return function
		}
	case shimast.KindMethodDeclaration:
		if isClass(function.Parent) && function.Name().Kind != shimast.KindComputedPropertyName {
			return function
		}
	case shimast.KindArrowFunction, shimast.KindFunctionExpression:
		parent := withOuter(function).Parent
		if parent.Kind == shimast.KindVariableDeclaration && isConstantDeclaration(parent) &&
			parent.Name().Kind == shimast.KindIdentifier {
			return parent
		}
	default:
	}

	return nil
}

// isNamed reports whether a node is a name, or a text that can be one.
func isNamed(node *shimast.Node, name string) bool {
	switch node.Kind {
	case shimast.KindIdentifier, shimast.KindPrivateIdentifier, shimast.KindStringLiteral,
		shimast.KindNoSubstitutionTemplateLiteral:
		return nameText(node) == name
	default:
		return false
	}
}

// isCalledName reports whether a name is that of the function that a call runs, or
// takes the function under the same name into another module.
func isCalledName(name *shimast.Node) bool {
	switch parent := name.Parent; parent.Kind {
	case shimast.KindImportSpecifier, shimast.KindExportSpecifier:
		return parent.PropertyName() == nil
	case shimast.KindPropertyAccessExpression:
		if parent.Name() == name {
			name = parent
		}
	default:
	}

	callee := withOuter(name)

	return callee.Parent.Kind == shimast.KindCallExpression && callee.Parent.Expression() == callee
}

// givesModule reports whether a node makes an object of all exports of a module of
// the program, which can give a function away without its name.
func (analyzer *Analyzer) givesModule(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindImportKeyword, shimast.KindImportEqualsDeclaration, shimast.KindNamespaceExport:
		return true
	case shimast.KindNamespaceImport:
		symbol := analyzer.checker.GetSymbolAtLocation(node.Name())

		return symbol == nil || slices.ContainsFunc(
			analyzer.checker.SkipAlias(symbol).Declarations(), func(declaration *shimast.Node) bool {
				return !sourceFileOf(declaration).IsDeclarationFile
			})
	default:
		return false
	}
}

// ownListField is the field that an expression such as this.items reads, when the
// list of the field is made with the object and nothing else ever holds it, or nil.
func (analyzer *Analyzer) ownListField(expression *shimast.Node) *shimast.Symbol {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindPropertyAccessExpression ||
		skipOuter(expression.Expression()).Kind != shimast.KindThisKeyword {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(expression.Name())
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	declaration := symbol.ValueDeclaration()
	isPrivate := declaration.ModifierFlags()&shimast.ModifierFlagsPrivate != noFlags ||
		declaration.Name().Kind == shimast.KindPrivateIdentifier

	if declaration.Kind != shimast.KindPropertyDeclaration || !isPrivate || declaration.Initializer() == nil ||
		!analyzer.makesValue(declaration.Initializer()) || !analyzer.keepsField(declaration) {
		return nil
	}

	return symbol
}

// keepsField reports whether every use of the name of a private field reads this
// field of this, or calls a method of the library on it that does not give the list
// away. A use under the same name that is something else counts as one that does.
func (analyzer *Analyzer) keepsField(declaration *shimast.Node) bool {
	name := declaration.Name()
	keeps := true

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		keeps = keeps && (node == name || !isNamed(node, nameText(name)) || analyzer.keepsListOf(node, declaration))
		if keeps {
			node.ForEachChild(visit)
		}

		return !keeps
	}

	for _, file := range analyzer.program.SourceFiles() {
		if !file.IsDeclarationFile {
			file.AsNode().ForEachChild(visit)
		}
	}

	return keeps
}

// keepsListOf reports whether a name is that of something else than the field, or a
// use of the field that gives its list to nothing else.
func (analyzer *Analyzer) keepsListOf(name, declaration *shimast.Node) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}

	access := name.Parent
	if access.Kind != shimast.KindPropertyAccessExpression || access.Name() != name {
		// A pattern reads the field under a name of its own.
		return symbol.ValueDeclaration() != declaration && access.Kind != shimast.KindBindingElement &&
			(access.Parent == nil || access.Parent.Kind != shimast.KindObjectLiteralExpression ||
				!isAssignmentTarget(access.Parent))
	}

	if symbol.ValueDeclaration() != declaration {
		return true
	}

	use := withOuter(access)

	switch parent := use.Parent; parent.Kind {
	case shimast.KindSpreadElement:
		return true
	case shimast.KindForOfStatement:
		return parent.Expression() == use
	case shimast.KindElementAccessExpression:
		return parent.Expression() == use && callOf(parent) == nil
	case shimast.KindPropertyAccessExpression:
		call := callOf(parent)

		return call == nil || call.Kind == shimast.KindCallExpression && analyzer.callsStandardLibrary(call) &&
			!analyzer.givesReceiver(call, parent.Name().Text())
	default:
		return false
	}
}
