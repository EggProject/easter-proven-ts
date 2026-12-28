package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// This file says where code can run that no call shows, for the proof that a loop and
// a function end. The ownership rules ask another question, whether such code changes
// something (disturbance): a getter that only calls itself changes nothing, and never
// ends. The forms themselves come from the one list of implicitForms.

// runsUnknownCode reports whether a node runs code that the search for what gets
// larger does not follow, or removes a field.
func runsUnknownCode(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindDeleteExpression, shimast.KindNewExpression, shimast.KindTaggedTemplateExpression,
		shimast.KindAwaitExpression, shimast.KindYieldExpression, shimast.KindJsxOpeningElement,
		shimast.KindJsxSelfClosingElement:
		return true
	case shimast.KindVariableDeclarationList:
		return node.Flags&shimast.NodeFlagsUsing != noFlags
	case shimast.KindForOfStatement:
		return isForAwait(node)
	default:
		return false
	}
}

// runsIterator reports whether a node takes the elements of a value that is no
// array and no text.
func (analyzer *Analyzer) runsIterator(node *shimast.Node) bool {
	if node.Kind == shimast.KindArrayBindingPattern {
		return !analyzer.iteratesPlainly(node)
	}

	return slices.ContainsFunc(analyzer.implicitRuns(node), func(run implicitRun) bool {
		return run.act == stepsThrough && !analyzer.iteratesPlainly(run.value)
	})
}

// iteratesPlainly reports whether taking the elements of a value runs no code of
// the project: it is an array or a text.
func (analyzer *Analyzer) iteratesPlainly(node *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(node)

	return current != nil && all(analyzer.unionParts(current), func(part *shimchecker.Type) bool {
		return analyzer.isArrayLike(part) || part.Flags()&shimchecker.TypeFlagsStringLike != noFlags
	})
}

// isAlwaysList reports whether a type is an array or a tuple, or a union of nothing but such
// types, as [Tree, Tree] | [].
func (analyzer *Analyzer) isAlwaysList(current *shimchecker.Type) bool {
	return current != nil && all(analyzer.unionParts(current), analyzer.isArrayLike)
}

// runsConversion reports whether a node can run the code of an object: it converts
// one to a number, a text or a key, tests one with instanceof, or takes one apart
// with the pattern of an assignment.
func (analyzer *Analyzer) runsConversion(node *shimast.Node) bool {
	return analyzer.takesApart(node) ||
		slices.ContainsFunc(analyzer.implicitRuns(node), func(run implicitRun) bool {
			return run.act == testsInstance || run.act == converts && analyzer.canBeObject(run.value)
		})
}

// takesApart reports whether an assignment runs the iterator or an accessor of the
// value that its pattern takes apart.
func (analyzer *Analyzer) takesApart(node *shimast.Node) bool {
	if node.Kind != shimast.KindBinaryExpression ||
		node.AsBinaryExpression().OperatorToken.Kind != shimast.KindEqualsToken {
		return false
	}

	assignment := node.AsBinaryExpression()

	switch skipOuter(assignment.Left).Kind {
	case shimast.KindArrayLiteralExpression:
		return !analyzer.iteratesPlainly(assignment.Right)
	case shimast.KindObjectLiteralExpression:
		return analyzer.hasAccessor(assignment.Right)
	default:
		return false
	}
}

// runsAccessor reports whether a node can run a getter or a setter.
func (analyzer *Analyzer) runsAccessor(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindPropertyAccessExpression:
		symbol := analyzer.checker.GetSymbolAtLocation(node.Name())

		return isWriteTarget(node) || symbol != nil && symbol.Flags()&shimast.SymbolFlagsAccessor != noFlags
	case shimast.KindElementAccessExpression:
		return isWriteTarget(node) || analyzer.hasAccessor(node.Expression())
	default:
		return false
	}
}

// hasAccessor reports whether an object has a getter or a setter, or can have
// one: its type is not known.
func (analyzer *Analyzer) hasAccessor(object *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(object)
	if saysNothing(current) {
		return true
	}

	return !analyzer.isArrayLike(current) &&
		slices.ContainsFunc(analyzer.checker.GetPropertiesOfType(current), func(property *shimast.Symbol) bool {
			return property.Flags()&shimast.SymbolFlagsAccessor != noFlags
		})
}

// isPrimitive reports whether an expression is never an object: converting an
// object to a number or a text runs its methods.
func (analyzer *Analyzer) isPrimitive(expression *shimast.Node) bool {
	return isPrimitiveType(analyzer.checker.GetTypeAtLocation(expression))
}

func isPrimitiveType(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return false
	case current.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		return all(current.Types(), isPrimitiveType)
	default:
		return current.Flags()&primitiveFlags != noFlags
	}
}

// calledFunction is the function of the project that a call runs, or nil when
// another one could run.
func (analyzer *Analyzer) calledFunction(call, callee *shimast.Node) *shimast.Node {
	if call.Kind != shimast.KindCallExpression || callee.Kind != shimast.KindIdentifier {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(callee)
	if symbol == nil {
		return nil
	}

	return analyzer.functionOfSymbol(symbol)
}

// withOuter returns the outermost of the parentheses and assertions around a
// node, or the node itself: skipOuter leads back to the node.
func withOuter(node *shimast.Node) *shimast.Node {
	for node.Parent != nil && skipOuter(node.Parent) != node.Parent {
		node = node.Parent
	}

	return node
}

// isWriteTarget reports whether node is written by an assignment, ++, --, a
// for...in, a for...of or delete, also as a pattern or a part of one.
func isWriteTarget(node *shimast.Node) bool {
	node = withOuter(node)

	parent := node.Parent
	if parent == nil {
		return false
	}

	return parent.Kind == shimast.KindDeleteExpression || assignedExpression(parent) == node ||
		isPatternPart(node, parent) && isWriteTarget(parent)
}
