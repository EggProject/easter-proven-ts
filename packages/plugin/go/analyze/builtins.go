package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// numberMethods encodes the Number functions with one argument.
func numberMethods() map[string]func(operand smt.Term) smt.Term {
	return map[string]func(operand smt.Term) smt.Term{
		"isFinite":  smt.IsFinite,
		"isInteger": smt.IsInteger,
		"isNaN":     smt.IsNaN,
	}
}

// builtin encodes the Math functions and Number.isFinite, Number.isInteger
// and Number.isNaN with their exact ECMAScript semantics.
func (prover *prover) builtin(node, callee *shimast.Node) (value, bool) {
	object := prover.builtinObject(node, callee)
	if object == "" {
		return unknownValue(), false
	}

	method := callee.AsPropertyAccessExpression().Name().Text()
	arguments, numbers := prover.numberArguments(node)

	if prover.analyzer.ownership && prover.analyzer.conversionRuns(node.Arguments()...) {
		prover.startEpoch()
	}

	if numbers {
		if result, encoded := builtinCall(object, method, arguments); encoded {
			return scalarValue(result), true
		}
	}

	return prover.opaqueOf(node, nodeText(prover.file, node)+" (its declared type has no contract)"), true
}

// builtinCall encodes a call of a method of Math or Number on numbers.
func builtinCall(object, method string, arguments []smt.Term) (smt.Term, bool) {
	if object == mathObject {
		return smt.MathCall(method, arguments)
	}

	encode, encoded := numberMethods()[method]
	if !encoded || len(arguments) != singleArgument {
		var none smt.Term

		return none, false
	}

	return encode(arguments[settings.FirstElement]), true
}

// builtinObject returns the global object (Math or Number) whose method a
// call names, or "".
func (prover *prover) builtinObject(node, callee *shimast.Node) string {
	if node.Kind != shimast.KindCallExpression || callee.Kind != shimast.KindPropertyAccessExpression {
		return ""
	}

	object := skipOuter(callee.AsPropertyAccessExpression().Expression)
	if object.Kind != shimast.KindIdentifier || (object.Text() != mathObject && object.Text() != numberObject) ||
		!prover.analyzer.isGlobalLibrary(object) {
		return ""
	}

	return object.Text()
}

// numberArguments evaluates the arguments of a call and reports whether all
// of them are numbers.
func (prover *prover) numberArguments(node *shimast.Node) ([]smt.Term, bool) {
	arguments := make([]smt.Term, settings.EmptyLength, len(node.Arguments()))
	numbers := true

	for _, argument := range node.Arguments() {
		current := prover.value(argument)
		if !current.isScalar() || current.term.Sort != smt.Float || argument.Kind == shimast.KindSpreadElement {
			numbers = false

			continue
		}

		arguments = append(arguments, current.term)
	}

	return arguments, numbers
}
