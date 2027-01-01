package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// The standard library names the prover models for promises.
const (
	promiseTypeName  = "Promise"
	awaitedTypeName  = "Awaited"
	resolveMethod    = "resolve"
	resolversMethod  = "withResolvers"
	allMethod        = "all"
	thenMethod       = "then"
	settledByUnknown = " (the value a promise the prover does not analyse resolves to)"
)

// promisedType is the type argument of a Promise<Type> annotation of the
// standard library, or nil for any other annotation.
func (analyzer *Analyzer) promisedType(typeNode *shimast.Node) *shimast.Node {
	if typeNode == nil || typeNode.Kind != shimast.KindTypeReference {
		return nil
	}

	arguments := typeNode.TypeArguments()

	symbol := resolveTypeSymbol(analyzer.checker, typeNode.AsTypeReferenceNode().TypeName)
	if symbol == nil || symbol.Name() != promiseTypeName || len(arguments) != singleMember ||
		len(symbol.Declarations()) == settings.EmptyLength ||
		!isStandardLibraryFile(sourceFileOf(symbol.Declarations()[settings.FirstElement])) {
		return nil
	}

	return arguments[settings.FirstElement]
}

// mayBeThenable reports whether a value of the TypeScript type of node can be
// an object with a then property: awaiting or returning it from an async
// function adopts the state of that object. A number, string, boolean,
// bigint, symbol, undefined or null is never one, and awaiting it gives the
// value itself (ECMAScript, CreateResolvingFunctions: "If resolution is not
// an Object", the promise is fulfilled with it).
func (analyzer *Analyzer) mayBeThenable(node *shimast.Node) bool {
	return analyzer.typeMayBeThenable(analyzer.checker.GetTypeAtLocation(node))
}

// primitiveFlags are the types whose values are not objects.
const primitiveFlags = shimchecker.TypeFlagsNumberLike | shimchecker.TypeFlagsStringLike |
	shimchecker.TypeFlagsBooleanLike | shimchecker.TypeFlagsBigIntLike | shimchecker.TypeFlagsESSymbolLike |
	shimchecker.TypeFlagsUndefined | shimchecker.TypeFlagsNull | shimchecker.TypeFlagsVoid

// typeMayBeThenable is mayBeThenable for a type: an object type with a then
// property, a union or intersection with such a member, or a type the
// plugin does not resolve (any, unknown, a type parameter).
func (analyzer *Analyzer) typeMayBeThenable(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return true
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(current.Types(), analyzer.typeMayBeThenable)
	case current.Flags()&primitiveFlags != noFlags:
		return false
	case current.Flags()&shimchecker.TypeFlagsObject != noFlags:
		return shimchecker.Checker_getTypeOfPropertyOfType(analyzer.checker, current, thenMethod) != nil
	default:
		return true
	}
}

// awaitExpression evaluates await operand: the value the operand settles to
// when it is fulfilled. Other code runs while the function waits, so the
// await starts a new epoch, and a borrowed parameter must have its declared
// type there: the caller runs again.
func (prover *prover) awaitExpression(node *shimast.Node) value {
	result := prover.settled(node.Expression(), node)
	prover.obligateBorrowedAt(node, diagnostic.WhenItAwaits)
	prover.runsElsewhere(unseenRun())

	return result
}

// yieldExpression evaluates yield operand. The code that runs through the
// generator runs while it waits: it can write everything its types allow,
// also what the generator has as readonly.
func (prover *prover) yieldExpression(node *shimast.Node) value {
	if given := node.Expression(); given != nil {
		prover.obligateYielded(node, given, prover.value(given))
	}

	prover.obligateBorrowedAt(node, diagnostic.WhenItYields)
	prover.runsElsewhere(unseenRun())
	prover.resumed = prover.epoch

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// obligateYielded records that what a generator gives has the type that it states. One with a condition is
// refused where the generator states it.
func (prover *prover) obligateYielded(node, given *shimast.Node, yielded value) {
	function := enclosingFunction(node)
	if function == nil || function.Type() == nil || function.Type().Kind != shimast.KindTypeReference ||
		len(function.Type().TypeArguments()) == settings.EmptyLength {
		return
	}

	declared := prover.analyzer.shapeOf(function.Type().TypeArguments()[settings.FirstElement])
	where := prover.inferredPlace(given, given, "value yielded: ")

	switch {
	case prover.analyzer.hasConditions(declared):
	case node.AsYieldExpression().AsteriskToken != nil:
		prover.obligatePlain(arrayShape(declared), yielded, where)
		prover.obligateNoAny(arrayShape(declared), where)
	default:
		prover.obligateParts(declared, yielded, where)
		prover.obligateNoAny(declared, where)
	}
}

// settled is the value a promise expression resolves to when it is
// fulfilled; a rejection never resumes the code that uses it. typed is the
// await expression, whose TypeScript type is the type of that value, or nil
// for the expression an async function returns.
//
// Modelled: a call of a function whose declared return type is Promise<Type>
// (a value of Type, like any declared return type), Promise.resolve(value)
// (what value settles to), Promise.all over an array literal (an array of
// what each element settles to), then with one callback written in place
// with a declared return type (a value of that type), and a value that is
// never thenable (the value itself). Anything else is a value the prover
// does not analyse.
func (prover *prover) settled(node, typed *shimast.Node) value {
	if call := skipOuter(node); call.Kind == shimast.KindCallExpression {
		if result, found := prover.settledCall(call, typed); found {
			// The assertion speaks of the promise, and result is what the promise gives.
			if assertion := outerAssertion(node); assertion != nil {
				prover.obligateAssertedType(assertion, unknownValue())
			}

			return result
		}
	}

	result := prover.value(node)
	if !prover.analyzer.mayBeThenable(node) {
		return result
	}

	unanalysed := prover.unanalysedSettled(node, typed)
	unanalysed.term.Mark |= result.term.Mark & uncheckedMark

	return settledOf(unanalysed, result)
}

// settledOf is what a promise settles to. Where the promise is missing, await gives undefined, and there is
// nothing to return.
func settledOf(settled, promise value) value {
	if !promise.mayBeAbsent() || settled.mayBeAbsent() {
		return settled
	}

	return settled.withAbsent(*promise.absent)
}

// unanalysedSettled is an unanalysed value of the type the expression node
// settles to: the type of the await expression typed, or the declared
// resolved type of the function for a returned expression.
func (prover *prover) unanalysedSettled(node, typed *shimast.Node) value {
	what := nodeText(prover.file, node) + settledByUnknown
	if typed != nil {
		return prover.opaqueOf(typed, what)
	}

	if prover.returnShape.kind == shapeScalar {
		return prover.opaqueValue(sortOfPrimitive(prover.returnShape.contract.Primitive), what)
	}

	return unknownValue()
}

// settledCall is the value a call that returns a promise settles to, or
// false when the call is not one of the modelled forms.
func (prover *prover) settledCall(call, typed *shimast.Node) (value, bool) {
	if arguments, found := prover.analyzer.promiseMethod(call, resolveMethod); found {
		prover.obligateStatedType(call)

		return prover.settledResolve(arguments)
	}

	if arguments, found := prover.analyzer.promiseMethod(call, allMethod); found {
		prover.obligateStatedType(call)

		return prover.settledAll(arguments)
	}

	if declared, found := prover.thenResult(call); found {
		return prover.settledDeclared(call, typed, declared, nodeText(prover.file, call)), true
	}

	return prover.settledProjectCall(call, typed)
}

// settledResolve is Promise.resolve(value): what value settles to, or
// undefined without an argument. A spread argument is not modelled.
func (prover *prover) settledResolve(arguments []*shimast.Node) (value, bool) {
	switch {
	case len(arguments) == settings.EmptyLength:
		return absentValue(), true
	case len(arguments) == singleArgument && arguments[settings.FirstElement].Kind != shimast.KindSpreadElement:
		return prover.settled(arguments[settings.FirstElement], nil), true
	default:
		return unknownValue(), false
	}
}

// promiseMethod returns the arguments of a call of a static method of the
// global Promise of the standard library, or false.
func (analyzer *Analyzer) promiseMethod(call *shimast.Node, method string) ([]*shimast.Node, bool) {
	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression || callee.Name() == nil ||
		callee.Name().Text() != method || call.AsCallExpression().QuestionDotToken != nil {
		return nil, false
	}

	object := skipOuter(callee.Expression())
	if object.Kind != shimast.KindIdentifier || object.Text() != promiseTypeName ||
		!analyzer.isGlobalLibrary(object) {
		return nil, false
	}

	return call.Arguments(), true
}

// settledAll is Promise.all over an array literal: an array literal of what
// each element settles to. Any other argument is not modelled.
func (prover *prover) settledAll(arguments []*shimast.Node) (value, bool) {
	if len(arguments) != singleArgument {
		return unknownValue(), false
	}

	literal := skipOuter(arguments[settings.FirstElement])
	if literal.Kind != shimast.KindArrayLiteralExpression {
		return unknownValue(), false
	}

	elements := literal.AsArrayLiteralExpression().Elements.Nodes
	parts := make([]value, settings.EmptyLength, len(elements))

	for _, element := range elements {
		if element.Kind == shimast.KindSpreadElement || element.Kind == shimast.KindOmittedExpression {
			return unknownValue(), false
		}
	}

	for _, element := range elements {
		parts = append(parts, prover.settled(element, nil))
	}

	return arrayOf(prover.listedArray(parts, nodeText(prover.file, literal))), true
}

// thenResult is the declared result of the callback of
// promise.then(callback) on a Promise of the standard library, where the
// callback is written in place, is the only argument and declares its return
// type: the promise then returns resolves to a value of that type (of Type
// when it is Promise<Type>). It reports false for any other call.
func (prover *prover) thenResult(call *shimast.Node) (*shape, bool) {
	callback := prover.thenCallback(call)
	if callback == nil {
		return nil, false
	}

	if promised := prover.analyzer.promisedType(callback.Type()); promised != nil {
		return prover.analyzer.shapeOf(promised), true
	}

	if !isPlainFunction(callback) {
		return nil, false
	}

	return prover.analyzer.shapeOf(callback.Type()), true
}

// thenCallback is the callback of promise.then(callback) on a Promise of the
// standard library when it is the only argument, a function or arrow
// expression written in place with a declared return type, or nil.
func (prover *prover) thenCallback(call *shimast.Node) *shimast.Node {
	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression || callee.Name() == nil ||
		callee.Name().Text() != thenMethod || len(call.Arguments()) != singleArgument ||
		!prover.analyzer.callsStandardLibrary(call) {
		return nil
	}

	callback := skipOuter(call.Arguments()[settings.FirstElement])
	if callback.Kind != shimast.KindArrowFunction && callback.Kind != shimast.KindFunctionExpression ||
		callback.Type() == nil {
		return nil
	}

	return callback
}

// settledProjectCall is the value a call of a function whose declared return
// type is Promise<Type> resolves to: a value of Type, like the result of a
// function that declares Type. The call itself is evaluated as any call.
func (prover *prover) settledProjectCall(call, typed *shimast.Node) (value, bool) {
	calleeName := nodeText(prover.file, skipOuter(call.Expression()))

	declaration := prover.analysedCallee(call, calleeName).declaration
	if declaration == nil {
		return unknownValue(), false
	}

	run := prover.analyzer.functionBehind(call, declaration)
	if run != nil && !prover.analyzer.isOpen(run.signature.Type()) {
		declaration = run.signature
	}

	promised := prover.analyzer.promisedType(declaration.Type())
	if promised == nil {
		return unknownValue(), false
	}

	return prover.settledDeclared(call, typed, prover.analyzer.shapeOf(promised), calleeName+"(...)"), true
}

// settledDeclared evaluates a call and is what its promise resolves to, a
// value of a declared type.
func (prover *prover) settledDeclared(call, typed *shimast.Node, declared *shape, label string) value {
	if call.AsCallExpression().QuestionDotToken != nil {
		return prover.settledOptional(call, typed, declared, label)
	}

	return prover.chain(call, func(call *shimast.Node) value {
		return prover.callGiving(call, func(*shimast.Node, []value) (value, bool) {
			if prover.analyzer.showsNothing(declared) {
				return prover.unanalysedSettled(call, typed), true
			}

			return prover.declaredResult(declared, label, typed)
		})
	})
}

// settledOptional is settledDeclared for an optional call: undefined when
// there is no function to call. The prover does not follow the arguments of
// an optional call, so an object it resolves to can be one of them.
func (prover *prover) settledOptional(call, typed *shimast.Node, declared *shape, label string) value {
	prover.value(call)

	if !holdsNoObject(declared) {
		return prover.unanalysedSettled(call, typed)
	}

	result, _ := prover.declaredResult(declared, label, typed)
	absent := prover.opaqueValue(smt.Boolean, label+" is undefined (an optional call)")

	return result.withAbsent(absent.term)
}

// declaredResult is a value of a declared type: the facts of an object, an
// array or a contract with a condition, or an unanalysed value of the type
// of node otherwise.
func (prover *prover) declaredResult(declared *shape, label string, node *shimast.Node) (value, bool) {
	if prover.analyzer.showsFacts(declared) {
		return prover.returnedResult(declared, label, node), true
	}

	what := label + " (its declared type has no contract)"
	if declared.kind == shapeScalar {
		return prover.opaqueValue(sortOfPrimitive(declared.contract.Primitive), what), true
	}

	if node == nil {
		return unknownValue(), true
	}

	return prover.opaqueOf(node, what), true
}

// listedArray is a new array literal of values, in order.
func (prover *prover) listedArray(values []value, label string) *arrayHandle {
	parts := make([]arrayPart, settings.EmptyLength, len(values))
	for _, listed := range values {
		parts = append(parts, arrayPart{
			spread: nil, copied: nil, value: prover.stored(listed), epoch: prover.epoch,
		})
	}

	return &arrayHandle{
		element: nil, given: nil, label: label, mutable: false, isInner: false, undecided: "",
		epoch: prover.epoch, fresh: true,
		identity: madeIdentity(), split: nil,
		snapshot: &arraySnapshot{
			literal: true, parts: parts, taken: nil, length: smt.Number(float64(len(parts))), element: nil,
			indexed: map[int]value{}, quantified: nil, instantiating: false, read: nil, at: nil,
		},
	}
}
