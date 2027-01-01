package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// thenCall is a call of then on a Promise of the standard library whose first
// argument is a function of the project.
type thenCall struct {
	call     *shimast.Node
	callback *shimast.Node
	// parameter gets the value the promise resolves to, or is nil.
	parameter *shimast.Node
	// settled is that value.
	settled value
}

// thenFunction is the function that a call of then gives the value a promise resolves to, or nil.
func (prover *prover) thenFunction(call *shimast.Node) *shimast.Node {
	if call.Kind != shimast.KindCallExpression || !isMemberAccess(calleeOf(call)) ||
		len(call.Arguments()) == settings.EmptyLength || !prover.analyzer.callsStandardLibrary(call) {
		return nil
	}

	if name, known := prover.analyzer.accessedName(calleeOf(call)); !known || name != thenMethod {
		return nil
	}

	return prover.analyzer.functionValue(call.Arguments()[settings.FirstElement])
}

// followsSettled reports whether obligateSettled proves what the function in an argument gets.
func (prover *prover) followsSettled(argument *shimast.Node) bool {
	call := callOfArgument(argument)
	if call.Kind != shimast.KindCallExpression {
		return false
	}

	callback := prover.thenFunction(call)

	return callback != nil && argument == call.Arguments()[settings.FirstElement] &&
		!slices.ContainsFunc(argumentParameters(callback), func(parameter *shimast.Node) bool {
			return parameter.Type() == nil || isRestParameter(parameter)
		})
}

// thenCall evaluates the promise then is called on, or is nil for any other
// call.
func (prover *prover) thenCall(call *shimast.Node) *thenCall {
	callback := prover.thenFunction(call)
	if callback == nil {
		return nil
	}

	then := &thenCall{call: call, callback: callback, parameter: nil, settled: unknownValue()}
	typed := callback

	if parameters := argumentParameters(callback); len(parameters) > settings.EmptyLength {
		then.parameter = parameters[settings.FirstElement]
		typed = then.parameter.Name()
	}

	then.settled = prover.settled(calleeOf(call).Expression(), typed)

	return then
}

// obligateSettled records that the value a promise resolves to satisfies the
// type of the parameter that gets it. The callback runs after the code that
// follows the call, so only what a later write cannot change is known then.
func (prover *prover) obligateSettled(then *thenCall) {
	if then == nil || then.parameter == nil || then.parameter.Type() == nil ||
		then.parameter.AsParameterDeclaration().DotDotDotToken != nil {
		return
	}

	name := declarationName(then.parameter)
	prover.obligateShape(prover.analyzer.shapeOf(then.parameter.Type()), then.settled, place{
		node:      then.call.Arguments()[settings.FirstElement],
		target:    target("argument "+name, " of the "+thenMethod+" callback", "passes "+name, equalsText),
		path:      "",
		condition: nil,
		optional:  then.parameter.QuestionToken() != nil || then.parameter.Initializer() != nil,
		written:   false,
	})
}

// aliasSettled handles a callback that returns what it gets: the result of
// the call shares objects with it.
func (prover *prover) aliasSettled(then *thenCall, result value) {
	if then == nil {
		return
	}

	disturbed := prover.analyzer.effectsOf(then.callback).disturbed.at(settings.FirstElement)
	if !disturbed.returned {
		return
	}

	declared := anythingShape()
	if returned := prover.analyzer.returnedType(then.callback); returned != nil {
		declared = prover.analyzer.shapeOf(returned)
	}

	var own *shape
	if then.parameter != nil && then.parameter.Type() != nil {
		own = prover.analyzer.shapeOf(then.parameter.Type())
	}

	prover.aliasResult(&resultAlias{
		result: result, declared: declared, argument: then.settled, own: own, node: nil,
		asserted: disturbed.asserted, sameType: false, read: false, elements: false, keepsThis: false,
	})
}
