package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// isGenerator reports whether a function is a generator.
func isGenerator(function *shimast.Node) bool {
	return function.BodyData() != nil && function.BodyData().AsteriskToken != nil
}

// calledGenerator is the generator of the project that a call makes, or nil when
// another function could run.
func (analyzer *Analyzer) calledGenerator(call *shimast.Node) *shimast.Node {
	function := analyzer.calledFunction(call, skipOuter(call.Expression()))
	if function == nil || !isGenerator(function) {
		return nil
	}

	return function
}

// endOfGenerator is why a generator that is read to its end may not end, or ""
// when it does: every loop of it comes to its end, and every iterable that it
// passes on.
func (search *traversalSearch) endOfGenerator(function *shimast.Node) string {
	name := functionName(function)

	if search.generators[function] {
		return "the generator " + name + " reads itself"
	}

	search.generators[function] = true
	defer delete(search.generators, function)

	reason := ""

	holdsOutsideFunctions(function.Body(), func(node *shimast.Node) bool {
		reason = search.endOfPart(node)

		return reason != ""
	})

	if reason == "" {
		return ""
	}

	return "the generator " + name + " may never end: " + reason
}

// endOfPart is why a part of a generator may not end: a loop or a yield*.
func (search *traversalSearch) endOfPart(node *shimast.Node) string {
	switch {
	case isLoop(node):
		return search.analyzer.endOfLoop(node)
	case node.Kind == shimast.KindYieldExpression && node.AsYieldExpression().AsteriskToken != nil:
		return search.endOf(node.Expression())
	default:
		return ""
	}
}

// endOfLoop is why a loop may not end, or "" when it does.
func (analyzer *Analyzer) endOfLoop(loop *shimast.Node) string {
	return "nothing proves that its loop at " + analyzer.location(sourceFileOf(loop), loop) + " ends"
}
