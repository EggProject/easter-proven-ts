package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// canBeCaught reports whether an expression can give an object that a variable holds because
// a catch clause got it: throw gives the clause the object itself, and no copy of it
// (ECMAScript, ThrowStatement and TryStatement). The ownership rules follow what is thrown on
// their own, so the groups do not join the two.
func (prover *prover) canBeCaught(source *shimast.Node, symbol *shimast.Symbol) bool {
	reader := prover.valueGroups()

	written, wanted := reader.groupOf(source), reader.symbolGroup(symbol)
	if written == nil || wanted == nil {
		return false
	}

	return slices.ContainsFunc(reader.catches, func(clause *shimast.Node) bool {
		return slices.ContainsFunc(boundNames(clause.AsCatchClause().VariableDeclaration.Name()),
			func(name *shimast.Node) bool {
				caught := reader.symbolGroup(reader.symbolOf(name))

				return caught != nil && caught.root() == written.root()
			}) && prover.canThrow(clause.Parent.AsTryStatement().TryBlock, wanted.root())
	})
}

// canThrow reports whether code can throw a value of a group, itself or in a function of the
// project that it hands the value to.
func (prover *prover) canThrow(code *shimast.Node, wanted *valueGroup) bool {
	reader := prover.valueGroups()
	given := func(expression *shimast.Node) bool {
		group := reader.groupOf(expression)

		return group != nil && group.root() == wanted
	}

	switch {
	case shimast.IsFunctionLike(code):
		return false
	case code.Kind == shimast.KindThrowStatement && given(code.AsThrowStatement().Expression):
		return true
	case (code.Kind == shimast.KindCallExpression || code.Kind == shimast.KindNewExpression) &&
		prover.throwsWhatItGets(code, given):
		return true
	default:
	}

	return code.ForEachChild(func(child *shimast.Node) bool { return prover.canThrow(child, wanted) })
}

// throwsWhatItGets reports whether a call hands a value that is asked for to a function of the
// project that throws what it gets.
func (prover *prover) throwsWhatItGets(call *shimast.Node, isAsked func(given *shimast.Node) bool) bool {
	declaration := prover.analyzer.projectCallee(call)
	if declaration == nil || !prover.analyzer.ownership || !prover.throwsGiven(call, declaration) {
		return false
	}

	return slices.ContainsFunc(call.Arguments(), isAsked) ||
		isMemberAccess(calleeOf(call)) && isAsked(calleeOf(call).Expression())
}

// throwsGiven reports whether a function can throw one of the objects that a call hands it.
func (prover *prover) throwsGiven(call, declaration *shimast.Node) bool {
	effects := prover.analyzer.calledEffects(call, declaration)

	return effects == nil || effects.onAnyArgument().thrown || effects.receiver.thrown
}
