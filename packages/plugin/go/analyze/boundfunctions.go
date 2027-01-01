package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// typeOfBound is the type of read.bind(object), which takes and returns what read does, or nil. The
// checker shows it too, but without the conditions.
func (prover *prover) typeOfBound(call *shimast.Node) *shape {
	callee := calleeOf(call)
	if call.Kind != shimast.KindCallExpression || callee.Kind != shimast.KindPropertyAccessExpression ||
		callee.Name().Text() != bindMethod || len(call.Arguments()) != singleArgument ||
		isSpread(call.Arguments()[settings.FirstElement]) || !prover.analyzer.callsStandardLibrary(call) {
		return nil
	}

	return prover.functionType(skipOuter(callee.Expression()))
}

// functionType is the type of a function that an expression gives, also of a method of the standard
// library, whose type parameters stand for the type arguments of its object.
func (prover *prover) functionType(function *shimast.Node) *shape {
	if known := prover.calleeType(function); known != nil && prover.analyzer.calledAs(known) != nil {
		return known
	}

	if function.Kind != shimast.KindPropertyAccessExpression {
		return nil
	}

	arguments := argumentsOfLibraryType(prover.objectType(function.Expression()))
	owner := prover.analyzer.checker.GetTypeAtLocation(function.Expression())

	if len(arguments) == settings.EmptyLength || !isOutsideType(owner) {
		return nil
	}

	return prover.analyzer.withTypeArguments(
		prover.analyzer.shownFunctions(prover.analyzer.checker.GetTypeAtLocation(function)), owner, arguments)
}
