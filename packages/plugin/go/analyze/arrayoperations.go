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
	// copied is what is known about source when the method is called, and epoch
	// is that time.
	copied *arraySnapshot
	// state is the bindings when the method is called: the callback runs
	// then, also when the prover applies it to an element read later.
	state  *sharedMap[*shimast.Symbol, value]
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
		mapMethod:      (*prover).arrayMap,
		filterMethod:   (*prover).arrayFilter,
		flatMapMethod:  (*prover).arrayFlatMap,
		everyMethod:    (*prover).arrayEvery,
		someMethod:     (*prover).arraySome,
		findMethod:     (*prover).arrayFind,
		includesMethod: (*prover).arrayIncludes,
	}
}

// The array methods whose names other code compares with. includes is the
// one whose argument is a value, not a callback.
const (
	includesMethod = "includes"
	filterMethod   = "filter"
	mapMethod      = "map"
	findMethod     = "find"
	findLastMethod = "findLast"
	everyMethod    = "every"
	someMethod     = "some"
	atMethod       = "at"
)

// notInlined describes the result of an array method whose callback the
// prover does not inline.
const notInlined = " (callback not inlined)"

// notCountedReason describes the length of a result that the calls of a callback decide.
const notCountedReason = " (how many elements the callback gives is not counted)"

// onlyDeclaredReason describes the result of a call of which only the declared type is known.
const onlyDeclaredReason = " (only the declared type of the result is known)"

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

	result := evaluate(prover, &arrayOperation{
		node: node, source: receiver.array, callback: callback, argument: argument, method: method,
		label: nodeText(prover.file, callee) + "(...)", state: prover.state.copied(),
		copied: prover.snapshotOf(receiver.array), epoch: prover.epoch,
		elementsEpoch: prover.callbackEpoch(argument), changes: prover.analyzer.changesInCallback(argument),
	})
	prover.ranMembers(callee, method)

	return result, true
}

// ranMembers starts a new epoch after a method of an array when functions of
// the project that change something can run in it: one in the place of the
// method, the getter of an element, the constructor of the result, and the
// other kinds that the method runs.
func (prover *prover) ranMembers(callee *shimast.Node, method string, kinds ...memberKind) {
	if !prover.analyzer.ownership {
		return
	}

	disturbed, values := prover.analyzer.disturbedByMethod(callee, method), []*shimast.Node{callee.Expression()}

	switch {
	case !disturbed.changesNothing() || prover.analyzer.libraryRuns(values, membersRunBy(method)...):
		prover.startsRun(prover.epoch, unknownMemberRun())
	case prover.analyzer.libraryRuns(values, kinds...):
		prover.nextEpoch()
	default:
	}
}

// membersRunBy are the members of an array that a method of the library can run: the getters
// of its elements, and for a method that gives a new array the constructor of it
// (ECMAScript, ArraySpeciesCreate).
func membersRunBy(method string) []memberKind {
	if slices.Contains([]string{
		concatMethod, filterMethod, flatMethod, flatMapMethod, mapMethod, sliceMethod, spliceMethod,
	}, method) {
		return []memberKind{elementsMember, speciesMember}
	}

	return []memberKind{elementsMember}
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
	if result == nil || operation.epoch < prover.resumed {
		return unknownValue(), false
	}

	state, path, obligations := prover.state, prover.path, len(prover.obligations)
	prover.state = operation.state.copied()

	inlined, epoch := unknownValue(), operation.epoch
	if operation.changes {
		epoch = prover.reserveEpoch()
	}

	prover.at(epoch, func() {
		if parameters := operation.callback.Parameters(); len(parameters) == singleParameter {
			prover.bindCallbackParameter(parameters[settings.FirstElement], argument)
		}

		inlined = prover.value(result)
	})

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

	prover.obligateGivenElement(
		parameters[settings.FirstElement], operation.argument, operation.source, operation.elementsEpoch,
		operation.method,
	)
}

// obligateGivenElement records that every element of an array, as it is in an epoch, has the type of
// the parameter of a callback that gets it.
func (prover *prover) obligateGivenElement(
	parameter, argument *shimast.Node, source *arrayHandle, epoch int, method string,
) {
	declared := prover.analyzer.shapeOf(parameter.Type())
	if !prover.analyzer.hasConditions(declared) {
		return
	}

	name := declarationName(parameter)
	element, facts := prover.elementAsOf(
		epoch, source, parameter.Name(), source.label+anyElementPath, smt.BooleanLiteral(true))
	element, given := withoutDefault(parameter, element)
	prover.obligateContents(declared, element, place{
		node:      argument,
		target:    target(argumentPrefix+name, " of the "+method+" callback", passesPrefix+name, equalsText),
		path:      "",
		condition: append(facts, given...),
		optional:  false,
		written:   false,
	})
}

// callbackReturnShape is the declared return type of a callback.
func (prover *prover) callbackReturnShape(callback *shimast.Node) *shape {
	return prover.analyzer.shapeOf(callback.Type())
}

// derivedArray is a new array whose elements element returns, of the shape
// given. A callback can return the part of a split text it gets.
func (prover *prover) derivedArray(
	operation *arrayOperation,
	given *shape,
	length smt.Term,
	element func(node *shimast.Node, label string, exists smt.Term) (value, []smt.Term),
) value {
	return arrayOf(&arrayHandle{
		element: nil, given: given, label: operation.label, mutable: false, isInner: false, undecided: "",
		epoch: prover.epoch, fresh: true,
		identity: prover.numbered(madeIdentity()), split: groupsOf(operation.source),
		snapshot: arbitrarySnapshot(length, element, nil),
	})
}

// arrayMap is values.map(callback): every element of the result is the
// callback applied to the element of the source at the same position; when
// the callback cannot be inlined, the element satisfies its declared return
// type.
func (prover *prover) arrayMap(operation *arrayOperation) value {
	prover.obligateCallbackParameter(operation)
	returnShape := prover.callbackReturnShape(operation.callback)

	var result value

	result = prover.derivedArray(
		operation,
		returnShape,
		operation.copied.length,
		func(node *shimast.Node, label string, exists smt.Term) (value, []smt.Term) {
			mapped, facts, inlined := prover.mappedElement(operation, returnShape, exists)
			if !inlined {
				mapped, facts = prover.undecidedResult(returnShape, label, node)
			}

			adopt(mapped, nil, result.array)

			return mapped, facts
		},
	)
	result.array.snapshot.at = func(index elementIndex) (value, []smt.Term, bool) {
		source := prover.copiedElementAt(operation.elementsEpoch, operation.source, index)

		mapped, inlined := prover.mappedFrom(operation, returnShape, source)
		if inlined {
			adopt(mapped, nil, result.array)
		}

		return mapped, nil, inlined
	}
	prover.linkElements(operation, returnShape, result)

	return result
}

// mappedElement is the callback of map applied to an element of the source,
// and false when it cannot be inlined. An object the callback makes can be
// changed through the array, so only its declared type is known after the next
// write or call.
func (prover *prover) mappedElement(
	operation *arrayOperation, returnShape *shape, exists smt.Term,
) (value, []smt.Term, bool) {
	source, facts := prover.copiedElement(
		operation.elementsEpoch, operation.source, nil, operation.source.label+anyElementPath, exists)

	mapped, inlined := prover.mappedFrom(operation, returnShape, source)

	return mapped, facts, inlined
}

// mappedFrom is mappedElement for one element of the source.
func (prover *prover) mappedFrom(operation *arrayOperation, returnShape *shape, source value) (value, bool) {
	mapped, inlined := prover.inline(operation, source)
	if !inlined || !mapped.isScalar() && mapped.object == nil && mapped.array == nil {
		return unknownValue(), false
	}

	if mapped.object != nil && mapped.object.isLiteral || mapped.array != nil && mapped.array.snapshot.literal {
		mapped = prover.changeable(mapped, returnShape, operation)
	}

	return mapped, true
}

// changeable is an array or object literal that the callback of an operation
// made. What is written in it is known only in the epoch of the call, except in
// a readonly field: that keeps its value until another reference can write it.
func (prover *prover) changeable(made value, declared *shape, operation *arrayOperation) value {
	changeable := prover.bound(made, declared, operation.label+anyElementPath)

	if changeable.object != made.object {
		changeable.object.epoch = operation.epoch
		changeable.object.cache = map[string][]cachedField{}

		for _, declared := range declared.fields {
			if declared.readonly {
				changeable.object.rememberReadonly(
					declared.name, literalField(made.object, declared.name), operation.epoch)
			}
		}
	}

	if changeable.array != made.array {
		changeable.array.epoch = operation.epoch
	}

	return changeable
}

// linkElements records which objects the elements of an array that map or
// flatMap made share with the elements of its source: where the type of one
// reference allows a write that breaks a condition of the other, the facts of
// the other are unknown after the next write or call.
func (prover *prover) linkElements(operation *arrayOperation, declared *shape, result value) {
	disturbed := prover.analyzer.effectsOf(operation.callback).disturbed.at(settings.FirstElement)
	if !disturbed.returned || holdsNoObject(declared) {
		return
	}

	sameType := prover.analyzer.typeOccursIn(operation.node, calleeOf(operation.node).Expression())

	for _, source := range elementsHeld(operation.source, operation.copied) {
		prover.aliasResult(&resultAlias{
			result: result, declared: declared, argument: source.held, own: source.shape, node: nil,
			asserted: disturbed.asserted, sameType: sameType, read: false, elements: true, keepsThis: false,
		})
	}
}

// heldElement is a value that holds elements of an array, and their shape:
// the array itself, or an element written in an array literal.
type heldElement struct {
	shape *shape
	held  value
}

// elementsHeld are the elements of an array that are objects.
func elementsHeld(handle *arrayHandle, snapshot *arraySnapshot) []heldElement {
	switch element := givenElement(handle); {
	case element == nil:
		return partsHeld(snapshot)
	case holdsNoObject(element):
		return nil
	default:
		return []heldElement{{held: arrayOf(handle), shape: element}}
	}
}

func partsHeld(snapshot *arraySnapshot) []heldElement {
	var held []heldElement

	for index := range snapshot.parts {
		part := &snapshot.parts[index]

		switch {
		case part.spread != nil:
			held = append(held, elementsHeld(part.spread, part.copied)...)
		case part.value.object != nil || part.value.array != nil:
			held = append(held, heldElement{held: part.value, shape: nil})
		default:
		}
	}

	return held
}

// arrayFilter is values.filter(callback): every element of the result is an
// element of the source that satisfies the callback, and the result is not
// longer than the source.
func (prover *prover) arrayFilter(operation *arrayOperation) value {
	prover.obligateCallbackParameter(operation)

	length := prover.opaqueValue(smt.Float, operation.label+lengthSuffix+notCountedReason).term
	prover.assume([]smt.Term{
		lengthFact(length),
		smt.Compare(settings.LessOrEqual, length, operation.copied.length),
	}, operation.label+".length: at most the length of the source")

	holds := prover.predicate(operation)

	result := prover.derivedArray(
		operation,
		givenElement(operation.source),
		length,
		func(node *shimast.Node, label string, exists smt.Term) (value, []smt.Term) {
			element, facts := prover.copiedElement(operation.elementsEpoch, operation.source, node, label, exists)
			if condition, known := holds(element); known {
				return element, append(facts, condition)
			}

			return prover.undecided(element, label, notInlined), facts
		},
	)
	shareElements(result.array, operation.source)

	return result
}

// givenElement is the shape of the elements of an array, or nil.
func givenElement(handle *arrayHandle) *shape {
	if handle.element != nil {
		return handle.element
	}

	return handle.given
}

// shareElements records that a new array holds the objects of its source.
func shareElements(result, source *arrayHandle) {
	if element := givenElement(source); element == nil || !holdsNoObject(element) {
		result.identity.sharesElements(source.identity)
	}
}

// arrayFlatMap is values.flatMap(callback): every element of the result is
// an element of an array the callback returns, so it satisfies the element
// type of the callback's declared return type.
func (prover *prover) arrayFlatMap(operation *arrayOperation) value {
	prover.obligateCallbackParameter(operation)

	returnShape := prover.callbackReturnShape(operation.callback)
	length := prover.opaqueValue(smt.Float, operation.label+lengthSuffix+notCountedReason).term
	prover.assume([]smt.Term{lengthFact(length)}, operation.label+".length: the length of an array")

	given := anythingShape()
	if returnShape.kind == shapeArray {
		given = returnShape.element()
	}

	var result value

	result = prover.derivedArray(
		operation,
		given,
		length,
		func(node *shimast.Node, label string, _ smt.Term) (value, []smt.Term) {
			if returnShape.kind != shapeArray {
				return prover.opaqueOf(
					node,
					label+" (an element of a flatMap callback result without an array type)",
				), nil
			}

			element, facts := prover.undecidedResult(given, label, node)
			adopt(element, nil, result.array)

			return element, facts
		},
	)
	prover.linkElements(operation, given, result)

	return result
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

	// The witness exists when the guard does not hold, so the new fact says
	// nothing about it. Reading it after the fact would run the callback for the
	// witness a second time, and a quantifier in it twice at every level.
	before := prover.readBefore(operation.source)
	witness, facts := prover.elementWhen(operation.source, nil, text, smt.Not(guard))

	prover.addQuantified(quantifiedFact{guard: guard, holds: func(element value) (smt.Term, bool) {
		condition, known := holds(element)

		return kind.expected(condition), known
	}}, before, "every element when "+text+" is "+kind.guardText)

	condition, known := holds(witness)
	if !known {
		unknown := prover.equalUnknown(scalarValue(result), text+notInlined, text)

		return unknown.term, witness
	}

	prover.assume(
		[]smt.Term{implies(smt.Not(guard), smt.And(append(facts, smt.Not(kind.expected(condition)))...))},
		"an element shows when "+text+" is "+kind.witnessText,
	)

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
