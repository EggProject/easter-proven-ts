package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// arrayOperationKind is an array method the prover models: map, filter and
// flatMap make new arrays; every, some, includes and find are quantifiers
// over the elements, instantiated at the elements the function reads.
type arrayOperationKind func(prover *prover, operation *arrayOperation) value

// arrayOperation is a call of a modelled array method.
type arrayOperation struct {
	node     *shimast.Node
	source   *arrayHandle
	callback *shimast.Node
	argument *shimast.Node
	// state is the bindings when the method is called: the callback runs
	// then, also when the prover applies it to an element read later.
	state  map[*shimast.Symbol]value
	method string
	// label names the result in messages: items.map(...).
	label string
	// epoch is when the method is called.
	epoch int
	// elementsEpoch is when the callback gets the elements: epoch, or an epoch
	// of its own when the callback can change an object. Each call of it gets the
	// element that the calls before have left.
	elementsEpoch int
	// changes says that the callback can change an object: then a call of it does
	// not see the objects as the method found them.
	changes bool
}

// arrayOperations are the modelled array methods.
func arrayOperations() map[string]arrayOperationKind {
	return map[string]arrayOperationKind{
		"map":          (*prover).arrayMap,
		filterMethod:   (*prover).arrayFilter,
		"flatMap":      (*prover).arrayFlatMap,
		"every":        (*prover).arrayEvery,
		"some":         (*prover).arraySome,
		findMethod:     (*prover).arrayFind,
		includesMethod: (*prover).arrayIncludes,
	}
}

// The array methods whose names other code compares with. includes is the
// one whose argument is a value, not a callback.
const (
	includesMethod = "includes"
	filterMethod   = "filter"
	findMethod     = "find"
)

// notInlined describes the result of an array method whose callback the
// prover does not inline.
const notInlined = " (callback not inlined)"

// isArrayOperationName reports whether a method name is a modelled array
// method; scanScope treats a call of one as a read of the array.
func isArrayOperationName(name string) bool {
	_, found := arrayOperations()[name]

	return found
}

// arrayOperation evaluates a modelled method of the standard library called
// on a known array with one argument: a function or arrow expression of at
// most one parameter, or for includes the value searched for.
func (prover *prover) arrayOperation(node, callee *shimast.Node, receiver value) (value, bool) {
	if node.Kind != shimast.KindCallExpression || callee.Kind != shimast.KindPropertyAccessExpression ||
		receiver.array == nil || receiver.mayBeAbsent() || len(node.Arguments()) != singleArgument {
		return unknownValue(), false
	}

	method := callee.AsPropertyAccessExpression().Name().Text()

	evaluate, found := arrayOperations()[method]
	if !found {
		return unknownValue(), false
	}

	if !prover.callsStandardLibrary(node) {
		return unknownValue(), false
	}

	argument := node.Arguments()[settings.FirstElement]

	callback := skipOuter(argument)
	if method == includesMethod {
		callback = nil
	} else if !isCallback(callback) {
		return unknownValue(), false
	}

	return evaluate(prover, &arrayOperation{
		node: node, source: receiver.array, callback: callback, argument: argument, method: method,
		label: nodeText(prover.file, callee) + "(...)", state: copyState(prover.state), epoch: prover.epoch,
		elementsEpoch: prover.callbackEpoch(argument), changes: prover.analyzer.changesInCallback(argument),
	}), true
}

// callsStandardLibrary reports whether a call resolves to a function of the
// TypeScript standard library.
func (prover *prover) callsStandardLibrary(node *shimast.Node) bool {
	return prover.analyzer.callsStandardLibrary(node)
}

// callsStandardLibrary reports whether a call resolves to a function of the
// TypeScript standard library.
func (analyzer *Analyzer) callsStandardLibrary(node *shimast.Node) bool {
	signature := analyzer.checker.GetResolvedSignature(node)

	return signature != nil && signature.Declaration() != nil &&
		isStandardLibraryFile(sourceFileOf(signature.Declaration()))
}

// isCallback reports whether node is a function or arrow expression with at
// most one parameter, which gets the element and nothing to change the array with.
func isCallback(node *shimast.Node) bool {
	return isFunctionExpression(node) && len(node.Parameters()) <= singleParameter && !getsAllArguments(node)
}

// isFunctionExpression reports whether node is a function or arrow expression.
func isFunctionExpression(node *shimast.Node) bool {
	return node.Kind == shimast.KindArrowFunction || node.Kind == shimast.KindFunctionExpression
}

// getsAllArguments reports whether a function can read every argument it gets,
// for a callback the array too: through a rest parameter or through arguments.
func getsAllArguments(function *shimast.Node) bool {
	return slices.ContainsFunc(function.Parameters(), func(parameter *shimast.Node) bool {
		return parameter.AsParameterDeclaration().DotDotDotToken != nil
	}) || function.Kind == shimast.KindFunctionExpression && mentionsArguments(function)
}

// mentionsArguments reports whether code names the object arguments.
func mentionsArguments(code *shimast.Node) bool {
	const argumentsObject = "arguments"

	if code.Kind == shimast.KindIdentifier && code.Text() == argumentsObject {
		return true
	}

	found := false

	code.ForEachChild(func(part *shimast.Node) bool {
		found = mentionsArguments(part)

		return found
	})

	return found
}

// callbackResult returns the expression a callback returns: its expression
// body, or the expression of a block body that is one return statement. It
// returns nil for any other callback, which is not inlined, and for an async
// function or a generator, whose result is not that expression.
func callbackResult(callback *shimast.Node) *shimast.Node {
	if !isPlainFunction(callback) {
		return nil
	}

	body := callback.Body()
	if body.Kind != shimast.KindBlock {
		return body
	}

	statements := body.AsBlock().Statements.Nodes
	if len(statements) != singleArgument || statements[settings.FirstElement].Kind != shimast.KindReturnStatement {
		return nil
	}

	return statements[settings.FirstElement].AsReturnStatement().Expression
}

// inline evaluates the result of the callback of an operation for one
// argument, with the bindings of the time the method was called. The
// obligations inside the callback are proven when the callback is analysed
// as a function of its own; here only its value matters. It returns false
// when the callback cannot be inlined.
func (prover *prover) inline(operation *arrayOperation, argument value) (value, bool) {
	result := callbackResult(operation.callback)
	if result == nil {
		return unknownValue(), false
	}

	state, path, obligations := prover.state, prover.path, len(prover.obligations)
	prover.state = copyState(operation.state)

	if parameters := operation.callback.Parameters(); len(parameters) == singleParameter {
		name := parameters[settings.FirstElement].Name()
		if name.Kind != shimast.KindIdentifier || prover.symbolOf(name) == nil {
			prover.state = state

			return unknownValue(), false
		}

		prover.state[prover.symbolOf(name)] = argument
	}

	inlined, epoch := unknownValue(), operation.epoch
	if operation.changes {
		epoch = prover.reserveEpoch()
	}

	prover.at(epoch, func() { inlined = prover.value(result) })

	prover.state, prover.path, prover.obligations = state, path, prover.obligations[:obligations]

	return inlined, true
}

// predicate is the callback of an operation as a condition on an element,
// or false when it cannot be inlined to a boolean.
func (prover *prover) predicate(operation *arrayOperation) func(element value) (smt.Term, bool) {
	return func(element value) (smt.Term, bool) {
		result, inlined := prover.inline(operation, element)
		if !inlined || !result.isScalar() || result.term.Sort != smt.Boolean {
			return smt.BooleanLiteral(false), false
		}

		return smt.And(smt.Not(absentTerm(result)), result.term), true
	}
}

// obligateCallbackParameter records that every element of the source is an
// argument of the callback, whose parameter type has obligations.
func (prover *prover) obligateCallbackParameter(operation *arrayOperation) {
	parameters := operation.callback.Parameters()
	if len(parameters) != singleParameter || parameters[settings.FirstElement].Type() == nil {
		return
	}

	parameter := parameters[settings.FirstElement]

	declared := prover.analyzer.shapeOf(parameter.Type())
	if !prover.analyzer.hasConditions(declared) {
		return
	}

	name := declarationName(parameter)
	element, facts := prover.elementAsOf(
		operation.elementsEpoch, operation.source, parameter.Name(), operation.source.label+anyElementPath,
		smt.BooleanLiteral(true),
	)
	prover.obligateShape(declared, element, place{
		node:      operation.argument,
		target:    target(argumentPrefix+name, " of the "+operation.method+" callback", passesPrefix+name, equalsText),
		path:      "",
		condition: facts,
		optional:  false,
	})
}

// callbackReturnShape is the declared return type of a callback.
func (prover *prover) callbackReturnShape(callback *shimast.Node) *shape {
	return prover.analyzer.shapeOf(callback.Type())
}

// derivedArray is a new array whose elements element returns. A callback can
// return the part of a split text it gets.
func (prover *prover) derivedArray(
	operation *arrayOperation,
	length smt.Term,
	element func(node *shimast.Node, label string, exists smt.Term) (value, []smt.Term),
) value {
	return arrayOf(&arrayHandle{
		element: nil, label: operation.label, mutable: false, epoch: prover.epoch, fresh: true, identity: newIdentity(),
		split: groupsOf(operation.source),
		snapshot: &arraySnapshot{
			length: length, element: element, indexed: map[int]value{}, parts: nil, quantified: nil, read: nil, at: nil,
			literal: false,
		},
	})
}

// arrayMap is values.map(callback): every element of the result is the
// callback applied to the element of the source at the same position; when
// the callback cannot be inlined, the element satisfies its declared return
// type.
func (prover *prover) arrayMap(operation *arrayOperation) value {
	prover.obligateCallbackParameter(operation)
	returnShape := prover.callbackReturnShape(operation.callback)

	return prover.derivedArray(
		operation,
		prover.snapshotOf(operation.source).length,
		func(node *shimast.Node, label string, exists smt.Term) (value, []smt.Term) {
			source, facts := prover.elementAsOf(
				operation.elementsEpoch, operation.source, nil, operation.source.label+anyElementPath, exists,
			)
			if mapped, inlined := prover.inline(operation, source); inlined &&
				(mapped.isScalar() || mapped.object != nil || mapped.array != nil) {
				prover.at(operation.epoch, func() { mapped = prover.mappedElement(mapped, returnShape, label) })

				return mapped, facts
			}

			mapped, mappedFacts := prover.freshValue(returnShape, label, node)

			return mapped, append(facts, mappedFacts...)
		},
	)
}

// mappedElement is an element that a callback of map returns: an object or array
// literal can change through the new array, unless its declared type is readonly.
func (prover *prover) mappedElement(mapped value, declared *shape, label string) value {
	if declared.kind == shapeObject &&
		!slices.ContainsFunc(declared.fields, func(current *field) bool { return !current.readonly }) {
		return mapped
	}

	return prover.bound(mapped, declared, label)
}

// arrayFilter is values.filter(callback): every element of the result is an
// element of the source that satisfies the callback, and the result is not
// longer than the source.
func (prover *prover) arrayFilter(operation *arrayOperation) value {
	prover.obligateCallbackParameter(operation)

	length := prover.freshVariable(smt.Float)
	prover.assume([]smt.Term{
		lengthFact(length),
		smt.Compare(settings.LessOrEqual, length, prover.snapshotOf(operation.source).length),
	}, operation.label+".length: at most the length of the source")

	holds := prover.predicate(operation)

	return prover.derivedArray(
		operation,
		length,
		func(node *shimast.Node, label string, exists smt.Term) (value, []smt.Term) {
			element, facts := prover.elementAsOf(operation.elementsEpoch, operation.source, node, label, exists)
			if condition, known := holds(element); known {
				facts = append(facts, condition)
			}

			return element, facts
		},
	)
}

// arrayFlatMap is values.flatMap(callback): every element of the result is
// an element of an array the callback returns, so it satisfies the element
// type of the callback's declared return type.
func (prover *prover) arrayFlatMap(operation *arrayOperation) value {
	prover.obligateCallbackParameter(operation)

	returnShape := prover.callbackReturnShape(operation.callback)
	length := prover.freshVariable(smt.Float)
	prover.assume([]smt.Term{lengthFact(length)}, operation.label+".length: the length of an array")

	return prover.derivedArray(
		operation,
		length,
		func(node *shimast.Node, label string, _ smt.Term) (value, []smt.Term) {
			if returnShape.kind != shapeArray {
				return prover.opaqueOf(
					node,
					label+" (an element of a flatMap callback result without an array type)",
				), nil
			}

			return prover.freshValue(returnShape.element(), label, node)
		},
	)
}

// quantifierKind is every (universal) or some, find and includes
// (existential): guard is the condition under which every element satisfies
// expected of the callback, and the witness shows the opposite.
type quantifierKind struct {
	guard    func(result smt.Term) smt.Term
	expected func(condition smt.Term) smt.Term
	// guardText is the value of the result under which guard holds.
	guardText string
	// witnessText is the value of the result under which the witness exists.
	witnessText string
}

// universal is every: when the result is true, every element satisfies the
// callback.
func universal() quantifierKind {
	return quantifierKind{
		guard:       func(result smt.Term) smt.Term { return result },
		expected:    func(condition smt.Term) smt.Term { return condition },
		guardText:   settings.TrueText,
		witnessText: settings.FalseText,
	}
}

// existential is some, find and includes: when the result is false, no
// element satisfies the callback.
func existential() quantifierKind {
	return quantifierKind{
		guard:       smt.Not,
		expected:    smt.Not,
		guardText:   settings.FalseText,
		witnessText: settings.TrueText,
	}
}

// quantifier evaluates every, some and find. It returns the result, the
// witness element of the opposite case, or false when the callback cannot
// be inlined.
func (prover *prover) quantifier(operation *arrayOperation, kind quantifierKind) (smt.Term, value, bool) {
	prover.obligateCallbackParameter(operation)

	holds := prover.predicate(operation)
	if callbackResult(operation.callback) == nil {
		return smt.BooleanLiteral(false), unknownValue(), false
	}

	var (
		result  smt.Term
		witness value
	)

	prover.at(operation.elementsEpoch, func() { result, witness = prover.quantified(operation, holds, kind) })

	return result, witness, true
}

// quantified records the meaning of a quantifier over the elements of the
// source: when its guard holds, every element satisfies the expected
// condition; otherwise a witness element shows the opposite.
func (prover *prover) quantified(
	operation *arrayOperation,
	holds func(element value) (smt.Term, bool),
	kind quantifierKind,
) (smt.Term, value) {
	text := operation.label
	result := prover.freshVariable(smt.Boolean)
	guard := kind.guard(result)

	prover.addQuantified(operation.source, quantifiedFact{guard: guard, holds: func(element value) (smt.Term, bool) {
		condition, known := holds(element)

		return kind.expected(condition), known
	}}, "every element when "+text+" is "+kind.guardText)

	witness, facts := prover.elementWhen(operation.source, nil, text, smt.Not(guard))
	if condition, known := holds(witness); known {
		prover.assume(
			[]smt.Term{implies(smt.Not(guard), smt.And(append(facts, smt.Not(kind.expected(condition)))...))},
			"an element shows when "+text+" is "+kind.witnessText,
		)
	}

	return result, witness
}

// arrayEvery is values.every(callback).
func (prover *prover) arrayEvery(operation *arrayOperation) value {
	result, _, known := prover.quantifier(operation, universal())
	if !known {
		return prover.opaqueValue(smt.Boolean, nodeText(prover.file, operation.node)+notInlined)
	}

	return scalarValue(result)
}

// arraySome is values.some(callback).
func (prover *prover) arraySome(operation *arrayOperation) value {
	result, _, known := prover.quantifier(operation, existential())
	if !known {
		return prover.opaqueValue(smt.Boolean, nodeText(prover.file, operation.node)+notInlined)
	}

	return scalarValue(result)
}

// arrayFind is values.find(callback): an element that satisfies the
// callback when one does, and undefined otherwise.
func (prover *prover) arrayFind(operation *arrayOperation) value {
	result, witness, known := prover.quantifier(operation, existential())
	if !known {
		return prover.opaqueOf(operation.node, nodeText(prover.file, operation.node)+notInlined)
	}

	return witness.withAbsent(smt.Not(result))
}

// arrayIncludes is values.includes(searched): some element is the same value
// as searched (SameValueZero: NaN includes NaN, and 0 includes -0).
func (prover *prover) arrayIncludes(operation *arrayOperation) value {
	searched := prover.value(operation.argument)
	if !searched.isScalar() || searched.mayBeAbsent() {
		return prover.opaqueValue(smt.Boolean, nodeText(prover.file, operation.node)+" (searched value not analysed)")
	}

	result, _ := prover.quantified(operation, func(element value) (smt.Term, bool) {
		if !element.isScalar() || element.term.Sort != searched.term.Sort {
			return smt.BooleanLiteral(false), false
		}

		return smt.And(smt.Not(absentTerm(element)), sameValueZero(element.term, searched.term)), true
	}, existential())

	return scalarValue(result)
}

// sameValueZero is the equality of includes: === except that NaN equals NaN.
func sameValueZero(left, right smt.Term) smt.Term {
	if left.Sort != smt.Float {
		return smt.Equal(left, right)
	}

	return smt.Or(strictEqual(left, right), smt.And(smt.IsNaN(left), smt.IsNaN(right)))
}
