package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// builtInObject is the expression that makes the object a node names: the node
// itself, or the initial value of a constant whose object nothing can change.
// An object of a built-in class can get methods of its own, so a constant that
// is used for more than calling the methods of the class is not followed.
func (analyzer *Analyzer) builtInObject(node *shimast.Node) *shimast.Node {
	node = skipOuter(node)
	if node.Kind != shimast.KindIdentifier {
		return node
	}

	symbol := analyzer.checker.GetSymbolAtLocation(node)
	if symbol == nil || !isConstant(symbol) || symbol.ValueDeclaration().Initializer() == nil {
		return node
	}

	unchanged, known := analyzer.unchanged[symbol]
	if !known {
		unchanged = analyzer.isUnchanged(symbol)
		analyzer.unchanged[symbol] = unchanged
	}

	if !unchanged {
		return node
	}

	return skipOuter(symbol.ValueDeclaration().Initializer())
}

// isUnchanged reports whether every mention of a constant in its module only
// calls a method of its object or gives it to a method of a text. Code that is
// no module shares its constants with other files.
func (analyzer *Analyzer) isUnchanged(symbol *shimast.Symbol) bool {
	file := sourceFileOf(symbol.ValueDeclaration())
	if file == nil || analyzer.checker.GetSymbolAtLocation(file.AsNode()) == nil {
		return false
	}

	unchanged := true

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if node.Kind == shimast.KindIdentifier && node.Text() == symbol.Name() &&
			analyzer.canName(node, symbol) && !analyzer.isHarmless(node) {
			unchanged = false
		}

		node.ForEachChild(visit)

		return !unchanged
	}
	file.AsNode().ForEachChild(visit)

	return unchanged
}

// canName reports whether an identifier can name a constant. The checker gives
// another symbol for a shorthand property and for an export.
func (analyzer *Analyzer) canName(identifier *shimast.Node, symbol *shimast.Symbol) bool {
	switch identifier.Parent.Kind {
	case shimast.KindShorthandPropertyAssignment, shimast.KindExportSpecifier, shimast.KindExportAssignment:
		return true
	default:
		return analyzer.checker.GetSymbolAtLocation(identifier) == symbol
	}
}

// isHarmless reports whether a mention of a constant cannot change its object:
// its declaration without export, the receiver of a call of a method that
// changes nothing, or an argument of a method of a text.
func (analyzer *Analyzer) isHarmless(identifier *shimast.Node) bool {
	parent := identifier.Parent

	switch parent.Kind {
	case shimast.KindVariableDeclaration:
		return parent.Name() == identifier && !isExportedVariable(parent)
	case shimast.KindPropertyAccessExpression:
		return parent.Expression() == identifier && isCallee(parent) && analyzer.isPureMethod(parent)
	case shimast.KindCallExpression:
		return parent.Expression() != identifier && analyzer.isTextMethod(parent.Expression())
	default:
		return false
	}
}

// isExportedVariable reports whether the statement of a variable declaration
// has the modifier export.
func isExportedVariable(declaration *shimast.Node) bool {
	statement := declaration.Parent.Parent

	return statement == nil || statement.ModifierFlags()&shimast.ModifierFlagsExport != noFlags
}

// isCallee reports whether a node is what a call calls.
func isCallee(node *shimast.Node) bool {
	return node.Parent.Kind == shimast.KindCallExpression && node.Parent.Expression() == node
}

// isPureMethod reports whether a property access names a method of a regular
// expression or of an Intl.NumberFormat of the standard library that leaves the
// methods and the pattern of its object as they are.
func (analyzer *Analyzer) isPureMethod(access *shimast.Node) bool {
	name := access.AsPropertyAccessExpression().Name()

	switch name.Text() {
	case "exec", "test", formatMethod:
		return analyzer.isGlobalLibrary(name)
	default:
		return false
	}
}

// isTextMethod reports whether a callee is a method of the standard library
// that is called on a text.
func (analyzer *Analyzer) isTextMethod(callee *shimast.Node) bool {
	if callee.Kind != shimast.KindPropertyAccessExpression ||
		!analyzer.isGlobalLibrary(callee.AsPropertyAccessExpression().Name()) {
		return false
	}

	sort, found := analyzer.sortOfType(callee.Expression())

	return found && sort == smt.String
}

// namesAssignedAnywhere are the names of every variable a scope assigns, also in
// a nested function and through a pattern such as [first] = values.
func namesAssignedAnywhere(scope []*shimast.Node) map[string]bool {
	names := map[string]bool{}

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if target := assignedExpression(node); target != nil {
			addTargets(names, target)
		}

		node.ForEachChild(visit)

		return false
	}

	for _, node := range scope {
		if node != nil {
			visit(node)
		}
	}

	return names
}

// addTargets adds the names of the variables that an assignment to target
// writes.
func addTargets(names map[string]bool, target *shimast.Node) {
	target = skipOuter(target)

	switch target.Kind {
	case shimast.KindIdentifier:
		names[target.Text()] = true
	case shimast.KindShorthandPropertyAssignment:
		names[target.Name().Text()] = true
	case shimast.KindPropertyAssignment:
		addTargets(names, target.Initializer())
	case shimast.KindBinaryExpression:
		addTargets(names, target.AsBinaryExpression().Left)
	case shimast.KindSpreadElement, shimast.KindSpreadAssignment:
		addTargets(names, target.Expression())
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		target.ForEachChild(func(child *shimast.Node) bool {
			addTargets(names, child)

			return false
		})
	default:
	}
}
