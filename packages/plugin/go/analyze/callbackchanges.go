package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// changesInCallback reports whether an argument is a function that can change a
// field or an element when it runs: it writes one, or it makes a call that can.
func (prover *prover) changesInCallback(argument *shimast.Node) bool {
	return isFunctionExpression(skipOuter(argument)) && prover.canChange(argument)
}

// canChange reports whether code can change an object or an array. A variable
// that a nested function assigns is unknown at every read anyway.
func (prover *prover) canChange(code *shimast.Node) bool {
	if prover.changesItself(code) {
		return true
	}

	changes := false

	code.ForEachChild(func(part *shimast.Node) bool {
		changes = prover.canChange(part)

		return changes
	})

	return changes
}

// changesItself is canChange for a node without its parts.
func (prover *prover) changesItself(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindDeleteExpression, shimast.KindNewExpression, shimast.KindTaggedTemplateExpression:
		return true
	case shimast.KindCallExpression:
		return !prover.changesNothing(node)
	default:
	}

	writes := false

	if assigned := assignedExpression(node); assigned != nil {
		forEachTarget(assigned, func(target *shimast.Node) {
			writes = writes || target.Kind == shimast.KindPropertyAccessExpression ||
				target.Kind == shimast.KindElementAccessExpression
		})
	}

	return writes
}

// changesNothing reports whether a call can change no object, apart from what
// the functions written in it do: a method of Math, Number or Date, a method of
// a number, a text or a boolean, or a modelled method of an array.
func (prover *prover) changesNothing(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())
	if prover.builtinObject(call, callee) != "" {
		return true
	}

	name := accessedName(callee)
	if name == nil || !prover.analyzer.isGlobalLibrary(name) {
		return false
	}

	if _, isScalar := prover.analyzer.sortOfType(callee.Expression()); isScalar {
		return !slices.ContainsFunc(call.Arguments(), func(argument *shimast.Node) bool {
			return !isFunctionExpression(skipOuter(argument)) &&
				!prover.analyzer.arePlainArguments([]*shimast.Node{argument})
		})
	}

	return isArrayOperationName(name.Text()) && isArrayPropertyRead(callee)
}
