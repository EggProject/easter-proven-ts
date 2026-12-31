package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// onlyLooksInto reports whether the code around an expression that gives an object only
// compares it or reads values from it that are no objects, also through a variable that holds
// it. Nothing can be written through such an expression, so a type of it that allows more
// writes than the type of the object breaks no condition.
func (analyzer *Analyzer) onlyLooksInto(node *shimast.Node) bool {
	placed := outerParent(node)
	if placed.parent.Kind == shimast.KindVariableDeclaration && placed.parent.Initializer() == placed.child {
		return analyzer.onlyLooksThrough(placed.parent.Name())
	}

	return analyzer.looksInto(node)
}

// looksInto is onlyLooksInto without the variable. A loop gives the elements to a name, and
// a function that is called can give the object that it holds.
func (analyzer *Analyzer) looksInto(node *shimast.Node) bool {
	placed := outerParent(node)
	if isMemberAccess(placed.parent) && placed.parent.Expression() == placed.child {
		return analyzer.readsPlainValue(placed.child)
	}

	switch placed.parent.Kind {
	case shimast.KindForOfStatement, shimast.KindCallExpression, shimast.KindNewExpression:
		return false
	default:
		return analyzer.isLookedAt(node, placed)
	}
}

// onlyLooksThrough is onlyLooksInto for what a declaration in a function gives to a name, or
// to the names of a pattern. The names that a module declares can be exported, and a rest
// element is a new object with the parts of the old one.
func (analyzer *Analyzer) onlyLooksThrough(name *shimast.Node) bool {
	switch name.Kind {
	case shimast.KindIdentifier:
		symbol := analyzer.valueSymbol(name)

		return symbol != nil && functionAround(name) != nil &&
			all(analyzer.usesIn(sourceFileOf(name)).places[symbol], analyzer.looksInto)
	case shimast.KindObjectBindingPattern:
		return all(name.Elements(), func(element *shimast.Node) bool {
			return element.AsBindingElement().DotDotDotToken == nil && analyzer.onlyLooksThrough(element.Name())
		})
	default:
		return false
	}
}
