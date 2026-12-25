package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// A type guard can say of an object that it is a number: instanceof is false
// for an object that has the structure of the class, and a function that is
// declared with a type predicate can return any answer. typeof and a comparison
// with null, undefined or a literal are never wrong.

// collectNarrowed records that instanceof or a type predicate narrows a value.
func (analyzer *Analyzer) collectNarrowed(value *shimast.Node) {
	value = skipOuter(value)

	switch value.Kind {
	case shimast.KindIdentifier:
		analyzer.effects.members.narrowed[analyzer.valueSymbol(value)] = true
	case shimast.KindPropertyAccessExpression:
		analyzer.effects.members.narrowed[analyzer.valueSymbol(value.Name())] = true
	case shimast.KindElementAccessExpression:
		analyzer.effects.members.elementNarrowed = true
	default:
	}
}

// collectGuard records what a call of a function of the project with a type
// predicate narrows.
func (analyzer *Analyzer) collectGuard(call *shimast.Node) {
	declaration := analyzer.projectCallee(call)
	if declaration == nil || predicateOf(declaration) == nil {
		return
	}

	if callee := calleeOf(call); isMemberAccess(callee) {
		analyzer.collectNarrowed(callee.Expression())
	}

	for _, argument := range call.Arguments() {
		analyzer.collectNarrowed(argument)
	}
}

// predicateOf is the type predicate a function is declared with, or nil.
func predicateOf(declaration *shimast.Node) *shimast.Node {
	if !shimast.IsFunctionLike(declaration) || declaration.Type() == nil ||
		declaration.Type().Kind != shimast.KindTypePredicate {
		return nil
	}

	return declaration.Type()
}

// hidesObject reports whether the value of an expression can be an object
// although its type says that it is none, because of such a guard.
func (analyzer *Analyzer) hidesObject(node *shimast.Node) bool {
	node = skipOuter(node)

	var symbol *shimast.Symbol

	switch node.Kind {
	case shimast.KindIdentifier:
		symbol = analyzer.valueSymbol(node)
	case shimast.KindPropertyAccessExpression:
		symbol = analyzer.valueSymbol(node.Name())
	case shimast.KindElementAccessExpression:
		return analyzer.memberIndex().elementNarrowed && !analyzer.isReference(node) &&
			analyzer.holdsReferences(node.Expression())
	default:
		return false
	}

	return symbol != nil && analyzer.memberIndex().narrowed[symbol] && !analyzer.isReference(node) &&
		analyzer.isReferenceType(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, symbol))
}

// hidesByGuard reports whether an argument is a function whose type predicate
// says of an element that it is no object: filter(isNumber).
func (analyzer *Analyzer) hidesByGuard(argument *shimast.Node) bool {
	function := analyzer.functionValue(argument)
	if function == nil || predicateOf(function) == nil {
		return false
	}

	narrowed := predicateOf(function).AsTypePredicateNode().Type

	return narrowed != nil && !analyzer.isReferenceType(analyzer.checker.GetTypeAtLocation(narrowed))
}
