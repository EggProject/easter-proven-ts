package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// A function with a type predicate, value is PositiveNumber or asserts value is PositiveNumber,
// promises its caller something about an argument, and TypeScript believes it. Here the body
// proves the promise where the function returns, and only then a caller uses it.

// promisedPredicate is what a function promises about a parameter.
type promisedPredicate struct {
	// declared is the promised type, or nil for asserts value: the value is truthy.
	declared *shape
	// parameter is the parameter that the promise is about.
	parameter *shimast.Node
	text      string
	index     int
	// asserts marks a promise about every return, not only about one that gives true.
	asserts bool
}

// promiseOf is what the type predicate of a function with a body promises, or nil when it
// has none, and when its body cannot be held against it: the type is no number, string or boolean
// with a condition, or the function can give the parameter another value than it got.
func (analyzer *Analyzer) promiseOf(function *shimast.Node) *promisedPredicate {
	predicate := predicateOf(function)
	if predicate == nil || function.Body() == nil {
		return nil
	}

	written := predicate.AsTypePredicateNode()
	promise := promisedPredicate{
		declared: nil, parameter: nil, text: nodeText(sourceFileOf(function), predicate), index: notFound,
		asserts: written.AssertsModifier != nil,
	}

	if written.Type != nil {
		promise.declared = analyzer.shapeOf(written.Type)
		if !isConditionOfScalar(promise.declared) {
			return nil
		}
	}

	parameters := argumentParameters(function)

	promise.index = slices.IndexFunc(parameters, func(parameter *shimast.Node) bool {
		return namesParameter(written.ParameterName, parameter)
	})
	if promise.index == notFound || !analyzer.keepsArgument(function, parameters[promise.index]) {
		return nil
	}

	promise.parameter = parameters[promise.index]

	return &promise
}

// isConditionOfScalar reports whether a type is a number, a text or a boolean with a condition.
func isConditionOfScalar(declared *shape) bool {
	return declared.kind == shapeScalar && declared.contract.Predicate != nil
}

// keepsArgument reports whether a parameter is its argument as long as the function runs.
func (analyzer *Analyzer) keepsArgument(function, parameter *shimast.Node) bool {
	declaration := parameter.AsParameterDeclaration()

	return declaration.DotDotDotToken == nil && declaration.Initializer == nil &&
		!analyzer.assignedAnywhere(function)[parameter.Name().Text()]
}

// obligatePromise records what the type predicate of the function promises, where it returns at
// node. given is the value it returns there.
func (prover *prover) obligatePromise(node *shimast.Node, given value) {
	promise := prover.promise
	if promise == nil {
		return
	}

	where := place{
		node: node, target: target(promise.text, "", promise.parameter.Name().Text(), equalsText), path: "",
		condition: nil, optional: false, written: false,
	}

	if !promise.asserts {
		answer := given
		if !answer.isScalar() || answer.term.Sort != smt.Boolean {
			answer = prover.opaqueValue(smt.Boolean, "the answer of "+prover.name)
		}

		where.condition = []smt.Term{answer.term}
	}

	if promise.declared != nil {
		prover.obligateShape(promise.declared, prover.value(promise.parameter.Name()), where)

		return
	}

	holds := prover.condition(promise.parameter.Name())
	prover.record(where, holds, scalarValue(holds), promise.text)
}

// obligatePromiseAtEnd is obligatePromise for the end of a body that can be reached.
func (prover *prover) obligatePromiseAtEnd(function, end *shimast.Node) {
	if function.Flags&shimast.NodeFlagsHasImplicitReturn != noFlags {
		prover.obligatePromise(end, unknownValue())
	}
}

// believePromise takes what the type predicate of a called function promises for the argument.
// The code after the call of an assertion runs only when it returned: a disproof there has to be
// one of a run that the prover cannot know to go on.
func (prover *prover) believePromise(node, declaration *shimast.Node, arguments []value, answer value) {
	if predicateOf(declaration) == nil {
		return
	}

	callee := nodeText(prover.file, node.Expression())

	if isAssertion(declaration) {
		returned := prover.opaqueValue(smt.Boolean, callee+"(...) returns")
		prover.path = appendTerm(prover.path, returned.term)
	}

	promise := prover.analyzer.promiseOf(declaration)
	if promise == nil || !prover.analyzer.isCalledByName(node, declaration) {
		return
	}

	holds, known := promise.holdsIn(node, arguments)

	switch {
	case !known:
	case promise.asserts:
		prover.path = appendTerm(prover.path, holds)
	case answer.isScalar() && answer.term.Sort == smt.Boolean:
		prover.assume([]smt.Term{implies(answer.term, holds)}, callee+"(...): "+promise.text)
	default:
	}
}

// holdsIn is the promise for the argument of a call, and false when it is not known.
func (promise *promisedPredicate) holdsIn(call *shimast.Node, arguments []value) (smt.Term, bool) {
	if promise.index >= len(arguments) || hasSpreadBefore(call.Arguments(), promise.index) {
		return smt.BooleanLiteral(true), false
	}

	return promise.holdsFor(arguments[promise.index])
}

// holdsFor is the promise for an argument, and false for an argument whose value is not known.
func (promise *promisedPredicate) holdsFor(argument value) (smt.Term, bool) {
	if !argument.isScalar() {
		return smt.BooleanLiteral(true), false
	}

	holds := argument.term

	if promise.declared != nil {
		if argument.term.Sort != sortOfPrimitive(promise.declared.contract.Primitive) {
			return holds, false
		}

		holds = smt.ApplyPredicate(promise.declared.contract.Predicate, argument.term)
	} else if argument.term.Sort != smt.Boolean {
		return holds, false
	}

	return smt.And(smt.Not(absentTerm(argument)), holds), true
}

// hasSpreadBefore reports whether a spread argument moves the arguments from a position on.
func hasSpreadBefore(arguments []*shimast.Node, index int) bool {
	for position, argument := range arguments {
		if position <= index && isSpread(argument) {
			return true
		}
	}

	return false
}

// isCalledByName reports whether a call names the function that runs: a declaration of a
// function, or the function in a constant. A method and a function in a field or a parameter can
// be another function of the same type, whose body promises less.
func (analyzer *Analyzer) isCalledByName(call, declaration *shimast.Node) bool {
	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := analyzer.valueSymbol(callee)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}

	named := symbol.ValueDeclaration()
	if named.Kind == shimast.KindVariableDeclaration && isConstantDeclaration(named) && named.Type() == nil &&
		named.Initializer() != nil {
		named = skipOuter(named.Initializer())
	}

	return named == declaration
}
