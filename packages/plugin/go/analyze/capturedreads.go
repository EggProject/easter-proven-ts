package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// A nested function that reads object.name or list[0] gets an object when the
// member holds one, and can change it through another type whenever it is called.
// So reading a member is harmless only when what is read is no object, or when
// the function only reads from it, too.

// keepsParts reports whether nested code only reads from the object a name
// stands for: no object inside gets another name, goes into a call or is
// returned.
func (analyzer *Analyzer) keepsParts(identifier *shimast.Node) bool {
	read := identifier

	for parent := outerParent(read).parent; isMemberAccess(parent) && skipOuter(parent.Expression()) == read; {
		read = parent

		if call := callOf(parent); call != nil {
			if !analyzer.callbacksKeep(call) {
				return false
			}

			read = call
		}

		parent = outerParent(read).parent
	}

	return analyzer.losesNoObject(read)
}

// losesNoObject reports whether the value of an expression is no object, or
// stands where nothing keeps it.
func (analyzer *Analyzer) losesNoObject(read *shimast.Node) bool {
	placed := outerParent(read)

	switch placed.parent.Kind {
	case shimast.KindForOfStatement:
		loop := placed.parent.AsForInOrOfStatement()
		if loop.Expression != placed.child || loop.Initializer.Kind != shimast.KindVariableDeclarationList {
			return false
		}

		return all(loop.Initializer.AsVariableDeclarationList().Declarations.Nodes, analyzer.nameKeeps)
	case shimast.KindBinaryExpression:
		_, compared := equalityOperators()[placed.parent.AsBinaryExpression().OperatorToken.Kind]

		return compared || !analyzer.canBeObject(read)
	case shimast.KindExpressionStatement, shimast.KindTypeOfExpression, shimast.KindPrefixUnaryExpression:
		return true
	default:
		return !analyzer.canBeObject(read)
	}
}

// callbacksKeep reports whether the functions written among the arguments of a
// call only read from the objects they get.
func (analyzer *Analyzer) callbacksKeep(call *shimast.Node) bool {
	return !slices.ContainsFunc(call.Arguments(), func(argument *shimast.Node) bool {
		callback := skipOuter(argument)

		return isFunctionExpression(callback) && !all(callback.Parameters(), analyzer.nameKeeps)
	})
}

// nameKeeps reports whether the code around a parameter or a variable only reads
// from the object it stands for. A pattern is not followed.
func (analyzer *Analyzer) nameKeeps(declaration *shimast.Node) bool {
	name := declaration.Name()
	if !analyzer.canBeObject(name) {
		return true
	}

	symbol := analyzer.valueSymbol(name)
	if name.Kind != shimast.KindIdentifier || symbol == nil {
		return false
	}

	// A loop can go through its own variable (var part of part.branches): the uses
	// of a name that is being looked at are looked at once.
	if analyzer.keptNames[symbol] {
		return true
	}

	analyzer.keptNames[symbol] = true
	defer delete(analyzer.keptNames, symbol)

	around := declaration.Parent
	if around.Kind == shimast.KindVariableDeclarationList {
		around = around.Parent
	}

	return analyzer.onlyReadIn(around, name, symbol)
}

// onlyReadIn reports whether every place in a node that names a variable only
// reads from the object it stands for.
func (analyzer *Analyzer) onlyReadIn(node, declared *shimast.Node, symbol *shimast.Symbol) bool {
	if node.Kind == shimast.KindIdentifier && node != declared && node.Text() == declared.Text() &&
		analyzer.valueSymbol(node) == symbol {
		return isArrayRead(node) && analyzer.keepsParts(node)
	}

	return !node.ForEachChild(func(child *shimast.Node) bool { return !analyzer.onlyReadIn(child, declared, symbol) })
}
