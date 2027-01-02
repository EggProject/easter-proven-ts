package analyze

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// call evaluates a call or a new expression. Every argument passed to a
// parameter with a declared type has the obligations of that type. The
// result is a value of the callee's declared return type, the result of a
// generic callee mapped from its arguments, or an unanalysed value of its
// type. A call can change any mutable field or array, so it starts a new epoch,
// unless the code of the callee shows that it changes nothing.
func (prover *prover) call(node *shimast.Node) value {
	return prover.callGiving(node, func(declaration *shimast.Node, arguments []value) (value, bool) {
		return prover.callResult(node, declaration, nodeText(prover.file, skipOuter(node.Expression())), arguments)
	})
}

// callGiving is call for a call whose result, or what its promise resolves to,
// is the value resultOf makes after the call.
func (prover *prover) callGiving(
	node *shimast.Node, resultOf func(declaration *shimast.Node, arguments []value) (value, bool),
) value {
	callee := skipOuter(node.Expression())
	prover.obligateGivenAny(node)
	prover.obligateStatedType(node)

	if node.Kind == shimast.KindCallExpression && node.AsCallExpression().QuestionDotToken != nil {
		return prover.optionalCall(node, callee, resultOf)
	}

	if result, found := prover.builtin(node, callee); found {
		return result
	}

	return prover.plainCall(node, callee, resultOf)
}

// optionalCall evaluates callee?.(...): what a call asks for has to hold for the case that it runs, and
// what it gives and its arguments assign counts only then (chain).
func (prover *prover) optionalCall(
	node, callee *shimast.Node, resultOf func(declaration *shimast.Node, arguments []value) (value, bool),
) value {
	prover.recordChainStart(node, unknownValue())

	return prover.plainCall(node, callee, resultOf)
}

// plainCall evaluates a call of a function that is there.
func (prover *prover) plainCall(
	node, callee *shimast.Node, resultOf func(declaration *shimast.Node, arguments []value) (value, bool),
) value {
	then, receiver := prover.calledOn(node, callee)

	if result, found := prover.modelledCall(node, callee, receiver); found {
		return result
	}

	argumentNodes, calleeName := node.Arguments(), nodeText(prover.file, callee)
	arguments := prover.values(argumentNodes)
	isMissing := prover.missingElement(node, callee, receiver, arguments)

	resolved := prover.analysedCallee(node, calleeName)
	if resolved.declaration == nil {
		prover.obligatePossible(resolved.possible, calleeName, argumentNodes, arguments)

		return prover.unanalysedCall(node, arguments, resolved.reason)
	}

	declaration := resolved.declaration
	effects := prover.projectEffects(node, declaration)

	if !prover.analyzer.makesOnlyError(declaration, argumentNodes) {
		prover.obligateBorrowedBefore(node, effects)
	}

	prover.obligateCollected(node, callee, arguments)
	prover.exposeSpreadElements(node, declaration, effects)
	lent := prover.lendingOf(node, declaration, effects, arguments)

	prover.given = argumentsGiven(node, receiver, arguments)
	prover.obligateLent(lent, declaration, calleeName, argumentNodes,
		prover.withoutAdded(node, callee, receiver, arguments, lent))
	prover.obligateChange(node, callee, declaration, receiver, arguments)
	prover.libraryWrites(node, callee, declaration, receiver, arguments)

	prover.exposeReceiver(node, effects, receiver)

	if !prover.analyzer.callsTextMethod(node, callee) && !prover.changesNoObject(node, callee, declaration, receiver) {
		change, before := prover.changedByMethod(node, callee, receiver, arguments), prover.epoch
		prover.changedByCall(node, effects, lent)
		prover.recordCalledChange(before, callee, receiver, change)
		prover.keepsPartsOfCall(before, callee, declaration)
	}

	prover.exposeAddedArguments(node, callee, receiver, arguments)
	prover.followCollection(node, callee, declaration, arguments)
	prover.obligateSettled(then)
	result := prover.resultByDeclaration(node, callee, receiver, func() (value, bool) {
		return resultOf(declaration, arguments)
	})

	if effects != nil {
		prover.aliasResults(node, declaration, effects, result, receiver, arguments)
	}

	prover.aliasSettled(then, result)
	prover.followMeaning(node, callee, declaration, arguments, result)

	return withoutElement(result, isMissing)
}

// unanalysedCall is what a call gives of a function that the prover does not know, and which can do everything.
func (prover *prover) unanalysedCall(node *shimast.Node, arguments []value, reason string) value {
	prover.exposeUnanalysed(func() { prover.exposeArguments(arguments) })
	prover.runsElsewhere(unseenRun())

	return prover.opaqueOf(node, reason)
}

// obligateChange records the obligations of what a method puts into an array or a collection.
func (prover *prover) obligateChange(node, callee, declaration *shimast.Node, receiver value, arguments []value) {
	prover.obligateArrayChange(node, callee, receiver, arguments)
	prover.obligateCollection(node, callee, declaration, arguments)
	prover.obligateIndirect(node, callee, declaration, arguments)
	prover.obligateStatedThis(callee, declaration, receiver)
	prover.obligateUncheckedReceiver(node, callee, receiver)
	prover.obligateHidden(node, callee)
}

// followMeaning takes from a call what its declaration says beside the types: what a type
// predicate promises, that the argument is thrown, and that an object has a key.
func (prover *prover) followMeaning(node, callee, declaration *shimast.Node, arguments []value, result value) {
	prover.believePromise(node, declaration, arguments, result)
	prover.obligateRejection(node, callee, declaration, arguments, result)
	prover.believeOwnKey(node, callee, declaration, result)
}

// resultByDeclaration is what a call gives back by its declaration, or a value that nobody knows.
func (prover *prover) resultByDeclaration(
	node, callee *shimast.Node, receiver value, resultOf func() (value, bool),
) value {
	if result, found := prover.believedResult(node, resultOf); found {
		return prover.doubtedResult(node, receiver,
			prover.withSplit(result, prover.resultSplit(node, callee, receiver)))
	}

	result := prover.opaqueOf(node, nodeText(prover.file, node)+" (its declared type has no contract)")
	prover.awaitProvenByPackage(node, result)

	return prover.doubtedResult(node, receiver, result)
}

// calledOn is the value a method is called on, or the call of then whose
// promise it is.
func (prover *prover) calledOn(node, callee *shimast.Node) (*thenCall, value) {
	prover.obligateAssertedCallee(node)

	if then := prover.thenCall(node); then != nil {
		prover.recordChainStart(callee, unknownValue())

		return then, unknownValue()
	}

	return nil, prover.receiverOf(callee)
}

// receiverOf runs the callee, which comes before the arguments, and is the value a method
// is called on, or an unknown value for any other callee.
func (prover *prover) receiverOf(callee *shimast.Node) value {
	switch callee.Kind {
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		receiver := prover.value(callee.Expression())
		prover.recordChainStart(callee, receiver)

		if callee.Kind == shimast.KindElementAccessExpression {
			prover.value(callee.AsElementAccessExpression().ArgumentExpression)
		}

		return receiver
	case shimast.KindIdentifier, shimast.KindImportKeyword:
		// A name runs nothing.
	default:
		prover.value(callee)
	}

	return unknownValue()
}

// changedByCall starts a new epoch after a call that can change something.
func (prover *prover) changedByCall(node *shimast.Node, effects *functionEffects, lent lending) {
	if effects != nil && effects.disturbed.changesNothing() {
		return
	}

	prover.exposeLentParts(lent)

	run := prover.runOfCallbacks(node)
	run.isElsewhere = !prover.changesOwnList(node)
	prover.startsRun(prover.epoch, run)

	prover.lend(lent)
}

// makesOnlyError reports whether a declaration makes an error of the standard
// library and runs no other code for these arguments. AggregateError steps
// through its first argument, and every error reads the cause of its options and
// makes a text of its message.
func (analyzer *Analyzer) makesOnlyError(declaration *shimast.Node, arguments []*shimast.Node) bool {
	owner := standardFunctionOf(declaration).owner

	return isStandardLibraryFile(sourceFileOf(declaration)) && strings.HasSuffix(owner, "ErrorConstructor") &&
		owner != "AggregateErrorConstructor" && all(arguments, func(argument *shimast.Node) bool {
		return !analyzer.canBeObject(argument) || analyzer.isMadeInPlace(argument)
	})
}

// projectEffects is what a call of a function of the project does, or nil
// for a function declared outside it and without the ownership rules.
func (prover *prover) projectEffects(node, declaration *shimast.Node) *functionEffects {
	if !prover.analyzer.ownership || !prover.analyzer.isProjectFile(sourceFileOf(declaration)) {
		return nil
	}

	return prover.analyzer.calledEffects(node, declaration)
}

// libraryWrites handles the functions of the standard library that write an
// object without a proof: Object.assign and the functions like it write
// their first argument, and a method of an array gives its elements to a
// function whose parameter can have a weaker type.
func (prover *prover) libraryWrites(
	node, callee, declaration *shimast.Node, receiver value, arguments []value,
) {
	if !isStandardDeclaration(declaration) {
		return
	}

	function := standardFunctionOf(declaration)
	if slices.Contains(firstArgumentWriters()[function.owner], function.name) {
		prover.exposeWritten(function, node.Arguments(), arguments)
	}

	if receiver.array != nil && isMemberAccess(callee) {
		prover.elementsGiven(node, receiver.array)
	} else {
		prover.partsGiven(node, callee)
	}
}

// partsGiven exposes what a function of the library can give to the functions among its
// arguments: what is in the object the method belongs to, and in the other arguments.
func (prover *prover) partsGiven(node, callee *shimast.Node) {
	var given []*shimast.Node
	if isMemberAccess(callee) && !prover.analyzer.isNamespace(callee) {
		given = append(given, callee.Expression())
	}

	var parameters []*shimast.Node

	for _, argument := range node.Arguments() {
		if prover.analyzer.isCallable(argument) {
			parameters = append(parameters, slices.Concat(prover.analyzer.callbackParameters(argument)...)...)
		} else {
			given = append(given, argument)
		}
	}

	for _, parameter := range parameters {
		prover.exposeAllTo(prover.annotatedShape(parameter), given)
	}
}

func (prover *prover) exposeAllTo(declared *shape, given []*shimast.Node) {
	for _, source := range given {
		prover.exposeSourceTo(declared, source)
	}
}

// exposeWritten exposes the arguments that a function of the library writes.
func (prover *prover) exposeWritten(function standardFunction, nodes []*shimast.Node, arguments []value) {
	targets := writtenArguments(function, nodes).targets

	for index, argument := range arguments {
		if slices.Contains(targets, nodes[index]) {
			prover.exposeValue(prover.spreadOr(nodes[index], argument))
		} else {
			prover.exposeStored(targets, nodes[index])
		}
	}
}

// exposeStored exposes what a function of the library stores in an object: from then on
// the types of the fields of the object name it, too.
func (prover *prover) exposeStored(targets []*shimast.Node, stored *shimast.Node) {
	for _, target := range targets {
		declared := prover.changedType(target)
		if declared == nil {
			continue
		}

		inner, _ := optionalInner(declared)
		for _, part := range partsOfShape(inner) {
			prover.exposeSourceTo(part, stored)
		}
	}
}

// elementsGiven exposes what a method of an array gives to the functions among
// its arguments: the elements, and the array itself.
func (prover *prover) elementsGiven(node *shimast.Node, handle *arrayHandle) {
	for index, argument := range node.Arguments() {
		whole := prover.analyzer.wholeArrayPosition(node, index)

		for _, parameters := range prover.analyzer.callbackParameters(argument) {
			for position, parameter := range parameters {
				prover.givenTo(parameter, position == whole, handle)
			}
		}
	}
}

// givenTo exposes what a parameter of a callback gets: the array as a whole, one
// element, or both in the array of a rest parameter.
func (prover *prover) givenTo(parameter *shimast.Node, isWhole bool, handle *arrayHandle) {
	switch {
	case isRestParameter(parameter):
		element := prover.restElement(parameter)
		prover.exposeElements(element, handle)
		prover.exposeArrayTo(element, handle)
	case isWhole:
		prover.exposeArrayTo(prover.annotatedShape(parameter), handle)
	default:
		prover.exposeElements(prover.annotatedShape(parameter), handle)
	}
}

// wholeArrayPosition is the position at which the function that is the argument
// at index gets the array the method belongs to, as the library declares it:
// (value: Type, index: number, array: Type[]) => void.
func (analyzer *Analyzer) wholeArrayPosition(call *shimast.Node, index int) int {
	declaration := analyzer.checker.GetResolvedSignature(call).Declaration()
	if declaration == nil {
		return noPosition
	}

	parameters := argumentParameters(declaration)
	if index >= len(parameters) || parameters[index].Type() == nil ||
		parameters[index].Type().Kind != shimast.KindFunctionType {
		return noPosition
	}

	return slices.IndexFunc(argumentParameters(parameters[index].Type()), isWrittenArray)
}

// isWrittenArray reports whether a parameter is declared as Type[],
// readonly Type[] or this.
func isWrittenArray(parameter *shimast.Node) bool {
	written := parameter.Type()
	if written != nil && written.Kind == shimast.KindTypeOperator {
		written = written.AsTypeOperatorNode().Type
	}

	return written != nil && (written.Kind == shimast.KindArrayType || written.Kind == shimast.KindThisType)
}

// restElement is the type of each argument that a rest parameter gets.
func (prover *prover) restElement(parameter *shimast.Node) *shape {
	if element := prover.analyzer.elementType(prover.annotatedShape(parameter)); element != nil {
		return element
	}

	return anythingShape()
}

// callbackParameters are the parameters of the functions a value stands for
// when they can change what they get, by function.
func (analyzer *Analyzer) callbackParameters(argument *shimast.Node) [][]*shimast.Node {
	if !analyzer.isCallable(argument) {
		return nil
	}

	var parameters [][]*shimast.Node

	for _, signature := range analyzer.callSignatures(analyzer.checker.GetTypeAtLocation(argument)) {
		declaration := signature.Declaration()
		if declaration == nil {
			continue
		}

		if function := analyzer.functionValue(argument); function == nil ||
			analyzer.effectsOf(function).onAnyArgument().changed {
			parameters = append(parameters, argumentParameters(declaration))
		}
	}

	return parameters
}

// exposeElements exposes an array whose elements a function gets through a
// parameter of a type that does not keep their conditions.
func (prover *prover) exposeElements(declared *shape, handle *arrayHandle) {
	if handle.element == nil {
		// Each element of a literal has a type of its own.
		prover.exposeArrayTo(newShape(shapeArray, handle.label, declared), handle)

		return
	}

	if !prover.analyzer.hasConditions(handle.element) {
		return
	}

	element, _ := optionalInner(handle.element)
	if holdsNoObject(element) {
		return
	}

	if declared.kind == shapeAnything || prover.analyzer.weakerName(declared, element) ||
		element.kind != shapeObject && prover.analyzer.breaksInside(declared, element) {
		prover.exposeValue(arrayOf(handle))
	}
}

// showsFacts reports whether the declared type of a result says something the
// prover keeps: an object, an array, a condition of a scalar, or values under
// keys that have one.
func (analyzer *Analyzer) showsFacts(declared *shape) bool {
	inner, _ := optionalInner(declared)

	return inner.kind == shapeObject || inner.kind == shapeArray ||
		inner.kind == shapeScalar && inner.contract.Predicate != nil || analyzer.asksUnderKeys(inner)
}

// weakerName reports whether one object can have both types and the first
// allows a write that breaks a condition of the second.
func (analyzer *Analyzer) weakerName(name, relied *shape) bool {
	return canBeSame(name, relied) && !analyzer.preservesShown(name, relied)
}

// obligateLent records the obligations of the arguments of an analysed
// callee; the arguments whose facts its parameter types give after the call
// are not exposed. A callee of the standard library or another declaration
// file is code the prover does not analyse: it can change what it gets.
func (prover *prover) obligateLent(
	lent lending,
	declaration *shimast.Node,
	calleeName string,
	argumentNodes []*shimast.Node,
	arguments []value,
) {
	prover.lending, prover.lendingSources = lent.identities, lent.sources

	switch file := sourceFileOf(declaration); {
	case prover.analyzer.isProjectFile(file):
		prover.obligateArguments(declaration, calleeName, argumentNodes, arguments)
	case isStandardDeclaration(declaration) && !lent.replaced:
		// libraryWrites knows which functions of it write an object they get.
		arguments = withoutSources(arguments)
		prover.passingToLibrary = true

		prover.exposeUnanalysed(func() { prover.obligateArguments(declaration, calleeName, argumentNodes, arguments) })

		prover.passingToLibrary = false
	default:
		prover.exposeUnanalysed(func() { prover.obligateArguments(declaration, calleeName, argumentNodes, arguments) })
	}

	prover.lending, prover.lendingSources = nil, nil
}

// withoutSources are values that no longer lead to the objects they can be.
func withoutSources(values []value) []value {
	values = slices.Clone(values)
	for index := range values {
		values[index].source = nil
	}

	return values
}

// modelledCall evaluates a call of a method the prover models: forEach, reduce
// and reduceRight as loops, sort and toSorted as permutations, the methods of
// arrayOperations and of textMethods, and format of Intl.NumberFormat. The
// callback of such a method runs in the call: what it changes is unknown from
// then on.
func (prover *prover) modelledCall(node, callee *shimast.Node, receiver value) (value, bool) {
	result, found := prover.methodModel(node, callee, receiver)
	if found && receiver.array == nil {
		prover.ranReplaced(node, callee, node.Arguments()...)
	}

	if !found || !isMemberAccess(callee) || !prover.analyzer.replacesMethod(callee) {
		return result, found
	}

	// A function of the project can stand in the place of the method. What the
	// model asks for still has to hold, but it shows neither the result nor how
	// often the callback runs and with which values.
	label := nodeText(prover.file, node)
	prover.havoc(node, "assigned in "+label+", whose method the project can replace")

	return prover.opaqueOf(node, label), true
}

func (prover *prover) methodModel(node, callee *shimast.Node, receiver value) (value, bool) {
	if prover.analyzer.isInlinedForEach(node) {
		return prover.forEachLoop(node, callee, receiver), true
	}

	for _, model := range []func(node, callee *shimast.Node, receiver value) (value, bool){
		prover.fold, prover.permutation, prover.arrayOperation, prover.textCall, prover.numberFormat,
	} {
		if result, found := model(node, callee, receiver); found {
			prover.callbackRan(node, receiver)

			return result, true
		}
	}

	return unknownValue(), false
}

// callbackRan applies what the callback of a modelled method can have done with
// the elements it got, and with everything else.
func (prover *prover) callbackRan(node *shimast.Node, receiver value) {
	if receiver.array != nil {
		prover.elementsGiven(node, receiver.array)
	}

	if slices.ContainsFunc(node.Arguments(), prover.analyzer.changesInCallback) {
		prover.runsElsewhere(prover.runOfCallbacks(node))
	}
}

// believedResult is the result that the declared type of a call gives, or an unknown value where
// the project believes nothing of the type of a package.
func (prover *prover) believedResult(node *shimast.Node, declared func() (value, bool)) (value, bool) {
	if prover.analyzer.packages.disbelieved[node] {
		return unknownValue(), true
	}

	return declared()
}

// resolvedCallee is the declaration a call resolves to, or nil and why the
// call is not analysed.
type resolvedCallee struct {
	declaration *shimast.Node
	reason      string
	// possible are the declarations of which each can be the one, when no one says it for all.
	possible []*shimast.Node
}

// obligatePossible records that the arguments fit each function that can be called.
func (prover *prover) obligatePossible(
	possible []*shimast.Node, calleeName string, argumentNodes []*shimast.Node, arguments []value,
) {
	for _, declaration := range possible {
		prover.obligateArguments(declaration, calleeName, argumentNodes, arguments)
	}
}

func unresolvedCallee(reason string) resolvedCallee {
	return resolvedCallee{declaration: nil, possible: nil, reason: reason}
}

// analysedCallee resolves the declaration of a call: nil when the call is
// unresolved or calls into an excluded package. It records that the type of the callee says what
// the call has to give.
func (prover *prover) analysedCallee(node *shimast.Node, calleeName string) resolvedCallee {
	prover.obligateTypedCallee(node, calleeOf(node))

	signature := prover.analyzer.checker.GetResolvedSignature(node)
	if signature == nil || signature.Declaration() == nil {
		return unresolvedCallee(nodeText(prover.file, node) + " (unresolved call)")
	}

	declaration := signature.Declaration()

	packageName := cmp.Or(prover.excludedPackage(declaration), prover.analyzer.packages.excluded[node])
	if packageName != "" {
		return unresolvedCallee(calleeName + "(...) from excluded package " + packageName)
	}

	if prover.analyzer.packages.ownFunctions[node] {
		return unresolvedCallee(calleeName + "(...), a function of the project under a type of a package")
	}

	return prover.calleeOfUnion(node, declaration, calleeName)
}

// values evaluates expressions in order.
// The elements of a spread argument are passed where the callee can change
// them, so the spread array is exposed.
func (prover *prover) values(nodes []*shimast.Node) []value {
	evaluated := make([]value, len(nodes))

	for index, node := range nodes {
		if node.Kind == shimast.KindSpreadElement {
			spread := prover.value(node.Expression())
			prover.spreads[node] = spread
			prover.implicitRun(node)
			prover.exposeUnanalysed(func() { prover.exposeTo(anythingShape(), spread) })
			prover.runsElsewhere(unseenRun())
			evaluated[index] = prover.opaqueOf(node, nodeText(prover.file, node))

			continue
		}

		evaluated[index] = prover.value(node)
	}

	return evaluated
}

// spreadOr is the value whose elements a spread argument passes, and argument for
// any other node.
func (prover *prover) spreadOr(node *shimast.Node, argument value) value {
	if spread, found := prover.spreads[node]; found {
		return spread
	}

	return argument
}

// exposeSpreadElements exposes, before a call that can change what it gets, the
// elements of its spread arguments: the callee changes them under the types of
// the parameters they go to, as it changes an argument written on its own.
func (prover *prover) exposeSpreadElements(node, declaration *shimast.Node, effects *functionEffects) {
	if effects == nil || effects.disturbed.changesNothing() {
		return
	}

	for index, argument := range node.Arguments() {
		if spread, found := prover.spreads[argument]; found {
			reached := prover.analyzer.parametersReached(argumentParameters(declaration), node.Arguments(), index)
			prover.exposeSpreadTo(reached, spread)
		}
	}
}

// exposeSpreadTo exposes the elements of a spread argument to the parameters they can
// go to. No parameter, or one without a type, shows nothing.
func (prover *prover) exposeSpreadTo(reached []*shimast.Node, spread value) {
	if len(reached) == settings.EmptyLength || slices.ContainsFunc(reached, hasNoType) {
		prover.exposeElementsTo(anythingShape(), spread)
	}

	for _, parameter := range slices.DeleteFunc(slices.Clone(reached), hasNoType) {
		prover.exposeElementsTo(prover.analyzer.argumentShape(parameter), spread)
	}
}

// exposeElementsTo is exposeTo for the elements of a value that is spread.
func (prover *prover) exposeElementsTo(declared *shape, spread value) {
	if spread.array != nil {
		prover.exposeElements(declared, spread.array)
	}

	if spread.source != nil {
		prover.exposeSourceTo(declared, spread.source)
	}
}

// excludedPackage returns the excluded package that declares a callee, or "".
func (prover *prover) excludedPackage(declaration *shimast.Node) string {
	return prover.analyzer.excludedPackage(declaration)
}

// excludedPackage returns the excluded package whose function a declaration
// declares, or "". The declaration can stand in the types of @types for it.
func (analyzer *Analyzer) excludedPackage(declaration *shimast.Node) string {
	file := sourceFileOf(declaration)
	if file == nil || isStandardDeclaration(declaration) {
		return ""
	}

	return analyzer.projectFiles.exclusions.describedBy(file.FileName())
}

// obligateArguments records the obligations of every argument passed to a
// parameter with a declared type. The arguments of a rest parameter are its
// elements. An argument behind a spread one of a length nobody knows has the
// obligations of every parameter it can go to.
func (prover *prover) obligateArguments(
	declaration *shimast.Node,
	calleeName string,
	argumentNodes []*shimast.Node,
	arguments []value,
) {
	parameters := argumentParameters(declaration)

	for index := range arguments {
		reached := prover.analyzer.parametersReached(parameters, argumentNodes, index)
		if len(reached) == settings.EmptyLength || slices.ContainsFunc(reached, hasNoType) {
			prover.exposeArguments(arguments[index : index+singleArgument])
		}

		for _, parameter := range reached {
			prover.obligateArgument(parameter, calleeName, argumentNodes, arguments, index)
		}
	}
}

func hasNoType(parameter *shimast.Node) bool { return parameter.Type() == nil }

// exposeArguments exposes arguments passed to a callee the prover does not
// analyse, to a parameter without a declared type or to no parameter: the
// callee can change them through any type.
func (prover *prover) exposeArguments(arguments []value) {
	for _, argument := range arguments {
		prover.exposeTo(anythingShape(), argument)
	}
}

// obligateArgument records the obligations of the argument at index for one
// parameter it goes to, when that one has a type. The elements of a spread
// argument have positions of their own.
func (prover *prover) obligateArgument(
	parameter *shimast.Node,
	calleeName string,
	argumentNodes []*shimast.Node,
	arguments []value,
	index int,
) {
	argumentNode, name := argumentNodes[index], declarationName(parameter)
	asked := prover.argumentShape(parameter, callOfArgument(argumentNode))
	declared := prover.analyzer.passedShape(asked, parameter, argumentNode)
	isRest := parameter.AsParameterDeclaration().DotDotDotToken != nil

	if isRest {
		name += "[" + strconv.Itoa(prover.analyzer.positionInRest(parameter, argumentNodes, index)) + "]"
	}

	where := place{
		node:      argumentNode,
		target:    target(argumentPrefix+name, ofCallee+calleeName, passesPrefix+name, equalsText),
		path:      "",
		condition: nil,
		optional:  mayBeLeftOut(parameter),
		written:   false,
	}

	switch {
	case isRest || !isSpread(argumentNode):
		if !prover.followsSettled(argumentNode) && !prover.analyzer.isRunIndirectly(argumentNode) {
			prover.obligateFunctions(prover.askedFunctions(declared, parameter, argumentNode), where)
		}

		prover.obligateContents(declared, arguments[index], where)
	case prover.analyzer.hasConditions(declared):
		prover.obligateUnknown(declared, where, "the elements of "+nodeText(prover.file, argumentNode))
	default:
		prover.obligateSpreadElements(declared, parameter, argumentNodes[:index+singleArgument], where)
	}
}

// obligateSpreadElements records that the functions in a spread argument fulfil the type of a parameter
// that gets one of its elements, and that no part of such an element is any. The spread argument is the
// last one of those given here.
func (prover *prover) obligateSpreadElements(
	declared *shape, parameter *shimast.Node, until []*shimast.Node, where place,
) {
	analyzer, index := prover.analyzer, len(until)-singleArgument

	list := until[index].Expression()
	elements := analyzer.typeArguments(analyzer.checker.GetTypeAtLocation(list))
	position := slices.Index(argumentParameters(parameter.Parent), parameter) - index

	length, known := analyzer.lengthOfTuple(list)
	if known && position >= settings.FirstElement && position < length &&
		!slices.ContainsFunc(until[:index], isSpread) {
		elements = elements[position : position+singleMember]
	}

	search := anySearch{analyzer: analyzer, place: until[index], open: map[anyPair]bool{}}
	isHidden := func(element *shimchecker.Type) bool { return search.inType(declared, element) }

	if slices.ContainsFunc(elements, isHidden) {
		prover.obligateUnknown(declared, where, where.target.what("")+partsUncheckedReason)

		return
	}

	if analyzer.hasNoFunctionWithin(declared) {
		return
	}

	gap := firstGap(elements, func(element *shimchecker.Type) string {
		return analyzer.newFunctionComparison().functionGap(analyzer.shownFunctions(element), declared)
	})
	if gap != "" {
		prover.obligateUnknown(declared, where, gap+" of the elements of "+nodeText(prover.file, until[index]))
	}
}

// callOfArgument is the call, the new expression or the tagged template that a node is an
// argument of.
func callOfArgument(argument *shimast.Node) *shimast.Node {
	if argument.Parent.Kind == shimast.KindTemplateSpan {
		return argument.Parent.Parent.Parent
	}

	return argument.Parent
}

// passedShape is the type that a parameter of a declared type asks of an
// argument: for a rest parameter that of an element, or of all of them for a
// spread argument.
func (analyzer *Analyzer) passedShape(declared *shape, parameter, argument *shimast.Node) *shape {
	if parameter.AsParameterDeclaration().DotDotDotToken == nil {
		return declared
	}

	if declared.kind != shapeArray {
		if analyzer.hasConditions(declared) {
			return newShape(shapeUnsupported, declared.name)
		}

		return anythingShape()
	}

	if isSpread(argument) {
		return declared
	}

	return declared.element()
}

// callResult is the result of a call whose callee declares a return type
// with conditions, or whose generic result is one of its arguments.
func (prover *prover) callResult(
	node, declaration *shimast.Node,
	calleeName string,
	arguments []value,
) (value, bool) {
	returnType := declaration.Type()
	if returnType == nil || node.Kind != shimast.KindCallExpression {
		return unknownValue(), false
	}

	if result, found := prover.indirectResult(node, declaration); found {
		return result, true
	}

	// One of the arguments tells more than the condition of its type.
	if result, found := prover.genericResult(node, declaration, calleeName, arguments); found {
		return result, true
	}

	declared := prover.returnedShape(node, returnType)
	if prover.analyzer.showsFacts(declared) {
		return prover.returnedResult(declared, calleeName+"(...)", node), true
	}

	return unknownValue(), false
}

// returnedShape is the declared type of what a call returns. The text of a split by
// an object can have parts that are undefined.
func (prover *prover) returnedShape(call, returnType *shimast.Node) *shape {
	declared := prover.analyzer.shapeOf(returnType)
	if declared.kind == shapeArray && prover.isSplitByObject(call) {
		return arrayShape(optionalShape(declared.element()))
	}

	return declared
}

// declarationName is the name of a declaration, read from its own file.
func declarationName(declaration *shimast.Node) string {
	name := declaration.Name()
	if name == nil {
		return "?"
	}

	if name.Kind == shimast.KindIdentifier {
		return name.Text()
	}

	return nodeText(sourceFileOf(declaration), name)
}
