package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The global objects whose methods are builtins the prover encodes.
const (
	mathObject   = "Math"
	numberObject = "Number"
)

// unanalysedCall records a call the summary cannot see into.
func (walker *ownershipWalker) unanalysedCall() {
	if walker.summary != nil {
		walker.summary.unknown = true
	}
}

// readonlyParameter reports whether a parameter's declared type is deeply
// readonly: a function cannot change its argument through it.
func (analyzer *Analyzer) readonlyParameter(parameter *shimast.Node) bool {
	return parameter.Type() != nil && analyzer.deeplyReadonly(analyzer.shapeOf(parameter.Type()), map[*shape]bool{})
}

// deeplyReadonly reports whether no write through a reference of the shape
// can change a value: every field is readonly and holds a deeply readonly
// value, every array or tuple is readonly with deeply readonly elements.
func (analyzer *Analyzer) deeplyReadonly(declared *shape, seen map[*shape]bool) bool {
	if seen[declared] {
		return true
	}

	seen[declared] = true
	readonlyMember := func(member *shape) bool { return analyzer.deeplyReadonly(member, seen) }

	switch declared.kind {
	case shapeScalar, shapeLiteral, shapeTypeof, shapeFunction:
		return true
	case shapeObject:
		return !slices.ContainsFunc(declared.fields, func(current *field) bool {
			return !current.readonly || !readonlyMember(current.shape)
		})
	case shapeArray, shapeTuple:
		return declared.readonly && !slices.ContainsFunc(declared.members, func(member *shape) bool {
			return !readonlyMember(member)
		})
	case shapeUnion, shapeIntersection:
		return !slices.ContainsFunc(declared.members, func(member *shape) bool { return !readonlyMember(member) })
	default:
		return false
	}
}

// call walks a call or a new expression: the callee, the arguments, then
// what the callee does with them.
func (walker *ownershipWalker) call(node *shimast.Node) {
	walker.expression(node.Expression())

	for _, argument := range node.Arguments() {
		walker.expression(argument)
	}

	callee := skipOuter(node.Expression())

	switch declaration := walker.analyzer.projectCallee(node); {
	case declaration != nil:
		effects := walker.analyzer.calledEffects(node, declaration)
		walker.applyCall(node, effects, walker.lentTo(node, declaration, effects))
	case node.Kind == shimast.KindCallExpression && walker.isArrayMethodCall(node):
		walker.arrayMethod(node, callee)
	case walker.analyzer.declaredInStandardLibrary(node):
		walker.standardCall(node, callee)
	case walker.isDefaultConstructor(node):
		walker.defaultConstructor(node)
	default:
		walker.outsideCall(node)
	}
}

// isDefaultConstructor reports whether a new expression makes an object of a
// class of the project that declares no constructor.
func (walker *ownershipWalker) isDefaultConstructor(node *shimast.Node) bool {
	if node.Kind != shimast.KindNewExpression || len(node.Arguments()) > settings.EmptyLength {
		return false
	}

	symbol := walker.symbolOf(skipOuter(node.Expression()))

	return symbol != nil && symbol.ValueDeclaration() != nil && isClass(symbol.ValueDeclaration()) &&
		walker.analyzer.isProjectFile(sourceFileOf(symbol.ValueDeclaration()))
}

// defaultConstructor records in a summary what the fields of a class without
// a constructor run when an object is made. The fields of a class it extends
// are not followed: they count as code that is not visible.
func (walker *ownershipWalker) defaultConstructor(node *shimast.Node) {
	class := walker.symbolOf(skipOuter(node.Expression())).ValueDeclaration()
	walker.initializers(class)

	if class.ClassLikeData().HeritageClauses != nil {
		walker.unanalysedCall()
	}
}

// initializers walks the values of the fields of a class in a summary: they
// run before the body of its constructor.
func (walker *ownershipWalker) initializers(class *shimast.Node) {
	if walker.summary == nil {
		return
	}

	for _, member := range class.Members() {
		if member.Kind == shimast.KindPropertyDeclaration && member.Initializer() != nil && !isStatic(member) {
			walker.expression(member.Initializer())
		}
	}
}

// outsideCall handles a call of a package or of a function the plugin cannot
// resolve: nothing is known about its body, so it may change and store every
// value of the project it gets.
func (walker *ownershipWalker) outsideCall(node *shimast.Node) {
	walker.unanalysedCall()

	lent := make([]lentArgument, settings.EmptyLength, len(node.Arguments()))
	for index, argument := range node.Arguments() {
		lent = append(lent, walker.lentOutside(argument, "argument "+strconv.Itoa(index+singleArgument)))
	}

	for index := range lent {
		walker.applyEffect(node, &lent[index])
	}
}

// lentOutside is an argument of a call into code that is not visible. A value
// whose type comes from outside the project is left to that code, and a
// function written there is handled where it captures its values.
func (walker *ownershipWalker) lentOutside(argument *shimast.Node, name string) lentArgument {
	lent := lentArgument{
		node: argument, declared: nil, parameter: name, holders: nil,
		effect: parameterEffect{
			kept: &keptPlace{file: nil, node: nil}, awaited: nil, asserted: false, loosened: false,
			changed: true, returned: true,
		},
		callback: false, callbackChanges: false, readonly: false,
	}

	if argument.Kind != shimast.KindSpreadElement &&
		walker.analyzer.outsideClass(walker.analyzer.checker.GetTypeAtLocation(argument)) {
		return lent
	}

	walker.lentHolders(&lent)

	return lent
}

// arrayMethod handles a call of an array method: the arguments the method
// stores in the array, and in a summary the change of the array.
func (walker *ownershipWalker) arrayMethod(node, callee *shimast.Node) {
	method := callee.AsPropertyAccessExpression().Name().Text()
	first, stores := arrayChangeArguments()[method]

	if slices.Contains(arrayWriters(), method) {
		walker.writtenThrough(callee.Expression())
	}

	if stores {
		walker.storedArguments(node, callee, method, first)
	} else {
		walker.callbacks(node, walker.containerHolders(callee.Expression()))
	}
}

// runsArguments reports whether a call calls an array method that runs the
// functions among its arguments: a method that stores its arguments holds a
// function and does not run it.
func (walker *ownershipWalker) runsArguments(call *shimast.Node) bool {
	if !walker.isArrayMethodCall(call) {
		return false
	}

	_, stores := arrayChangeArguments()[skipOuter(call.Expression()).Name().Text()]

	return !stores
}

// callbacks applies what the functions a method of the standard library runs
// during the call do with the elements it gives them: the elements belong to
// the holders of the value the method is called on. The body of a function
// written there is part of a summary already (summarizeNested).
func (walker *ownershipWalker) callbacks(node *shimast.Node, elements []*holder) {
	for _, argument := range node.Arguments() {
		if !walker.analyzer.takesFunction(node, argument) {
			continue
		}

		function := walker.analyzer.functionValue(argument)
		if function == skipOuter(argument) && walker.summary != nil {
			continue
		}

		walker.applyEffect(node, &lentArgument{
			node: argument, declared: nil, parameter: "the elements", holders: elements,
			effect: walker.callbackEffect(argument, function), callback: false, callbackChanges: false, readonly: false,
		})
	}
}

// callbackEffect is what a function that runs during the call does with the
// elements it gets; nil is a function whose body is not known. Such a function
// that declares only parameters that are no objects gets nothing it could
// store by its type. It can declare more parameters than its type shows, and
// then gets the array: the caller loses what it knows about it
// (groupReader.runCallback), but the array is not moved.
func (walker *ownershipWalker) callbackEffect(argument, function *shimast.Node) parameterEffect {
	if function == nil {
		walker.unanalysedCall()

		if walker.analyzer.getsNoObject(argument) {
			effect := noEffect()
			effect.changed = true

			return effect
		}

		return anyEffect()
	}

	effects := walker.analyzer.effectsOf(function)
	walker.runs(effects)

	effect := effects.onAnyArgument()
	if effect.kept == nil && effect.awaited != nil {
		effect.kept = &keptPlace{file: sourceFileOf(function), node: effect.awaited}
	}

	return effect
}

// getsNoObject reports whether every parameter a function type declares is a
// number, a string or another value that is no object.
func (analyzer *Analyzer) getsNoObject(function *shimast.Node) bool {
	signatures := analyzer.callSignatures(analyzer.checker.GetTypeAtLocation(function))

	return all(signatures, func(signature *shimchecker.Signature) bool {
		return all(signature.Parameters(), func(parameter *shimast.Symbol) bool {
			return !analyzer.isReferenceType(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, parameter))
		})
	})
}

// isCallable reports whether the value of an expression can be called.
func (analyzer *Analyzer) isCallable(node *shimast.Node) bool {
	return analyzer.isCallableType(analyzer.checker.GetTypeAtLocation(node))
}

func (analyzer *Analyzer) isCallableType(current *shimchecker.Type) bool {
	return len(analyzer.callSignatures(current)) > settings.EmptyLength
}

// callSignatures are the signatures a value of a type can be called with. A
// union with undefined, such as the type of an optional parameter, has none of
// its own.
func (analyzer *Analyzer) callSignatures(current *shimchecker.Type) []*shimchecker.Signature {
	if current == nil {
		return nil
	}

	if current.Flags()&shimchecker.TypeFlagsUnion == noFlags {
		return shimchecker.Checker_getSignaturesOfType(analyzer.checker, current, shimchecker.SignatureKindCall)
	}

	var signatures []*shimchecker.Signature

	for _, member := range current.Types() {
		signatures = append(signatures, analyzer.callSignatures(member)...)
	}

	return signatures
}

// takesFunction reports whether an argument of a call can be a function that
// the callee runs: its type can be called, or it hides that and the parameter
// is a function. A spread argument can stand for every parameter.
func (analyzer *Analyzer) takesFunction(call, argument *shimast.Node) bool {
	if isSpread(argument) {
		return slices.ContainsFunc(
			analyzer.typeArguments(analyzer.checker.GetTypeAtLocation(argument.Expression())), analyzer.canTypeBeCalled)
	}

	return analyzer.isCallable(argument) || analyzer.hidesType(argument) &&
		analyzer.isCallableType(analyzer.parameterType(call, slices.Index(call.Arguments(), argument)))
}

// parameterType is the type of the parameter of the callee that gets the
// argument at index, or nil.
func (analyzer *Analyzer) parameterType(call *shimast.Node, index int) *shimchecker.Type {
	signature := analyzer.checker.GetResolvedSignature(call)
	if signature == nil || index < settings.FirstElement || index >= len(signature.Parameters()) {
		return nil
	}

	return shimchecker.Checker_getTypeOfSymbol(analyzer.checker, signature.Parameters()[index])
}

// arrayWriters are the array methods that change the array they are called on.
func arrayWriters() []string {
	return []string{
		pushMethod,
		"pop",
		"shift",
		unshiftMethod,
		spliceMethod,
		sortMethod,
		"reverse",
		fillMethod,
		"copyWithin",
	}
}

// storedArguments handles the arguments an array method stores in its array.
func (walker *ownershipWalker) storedArguments(node, callee *shimast.Node, method string, first int) {
	arguments := node.Arguments()
	if method == fillMethod {
		arguments = arguments[:min(len(arguments), singleArgument)]
	}

	for _, argument := range arguments[min(first, len(arguments)):] {
		if argument.Kind == shimast.KindSpreadElement {
			argument = argument.Expression()
		}

		walker.storedIn(argument, callee.Expression(), nodeText(walker.file, callee.Expression()),
			walker.analyzer.placedType(callee.Expression(), settings.FirstElement))
	}
}

// declaredInStandardLibrary reports whether a call resolves to a declaration
// of the standard library.
func (analyzer *Analyzer) declaredInStandardLibrary(node *shimast.Node) bool {
	signature := analyzer.checker.GetResolvedSignature(node)

	return signature != nil && signature.Declaration() != nil &&
		isStandardLibraryFile(sourceFileOf(signature.Declaration()))
}

// isArrayMethodCall reports whether a call calls a method of an array that
// the standard library declares.
func (walker *ownershipWalker) isArrayMethodCall(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression {
		return false
	}

	receiver := walker.analyzer.checker.GetTypeAtLocation(callee.Expression())

	return receiver != nil && walker.analyzer.isArrayLike(receiver) && walker.analyzer.declaredInStandardLibrary(call)
}

// projectCallee is the declaration of a function of the project a call
// resolves to, or nil.
func (analyzer *Analyzer) projectCallee(node *shimast.Node) *shimast.Node {
	signature := analyzer.checker.GetResolvedSignature(node)
	if signature == nil || signature.Declaration() == nil ||
		!analyzer.isProjectFile(sourceFileOf(signature.Declaration())) {
		return nil
	}

	return signature.Declaration()
}

// holderReaders returns, for each expression whose holders are known, the
// holders of the object it evaluates to.
func (walker *ownershipWalker) holderReaders() map[shimast.Kind]func(expression *shimast.Node) []*holder {
	part := func(expression *shimast.Node) []*holder { return walker.containerHolders(expression.Expression()) }

	return map[shimast.Kind]func(expression *shimast.Node) []*holder{
		shimast.KindIdentifier:               walker.identifierHolders,
		shimast.KindThisKeyword:              walker.receiverHolders,
		shimast.KindSuperKeyword:             walker.receiverHolders,
		shimast.KindPropertyAccessExpression: part,
		shimast.KindElementAccessExpression:  part,
		shimast.KindConditionalExpression: func(expression *shimast.Node) []*holder {
			conditional := expression.AsConditionalExpression()

			return unionOfHolders(walker.holdersOf(conditional.WhenTrue), walker.holdersOf(conditional.WhenFalse))
		},
		shimast.KindBinaryExpression: func(expression *shimast.Node) []*holder {
			return walker.binaryHolders(expression.AsBinaryExpression())
		},
		shimast.KindArrayLiteralExpression: func(expression *shimast.Node) []*holder {
			return walker.elementHolders(expression.Elements())
		},
		shimast.KindObjectLiteralExpression: func(expression *shimast.Node) []*holder {
			return walker.propertyHolders(expression.Properties())
		},
		shimast.KindCallExpression: walker.resultHolders,
		shimast.KindNewExpression:  walker.resultHolders,
		// await gives what its operand settles to: the holders of the value a
		// call returns, of what Promise.resolve gets, of the elements of an
		// array literal Promise.all gets.
		shimast.KindAwaitExpression: part,
	}
}

// holdersOf returns the holders the value of an expression belongs to: none
// for a number, string, boolean or other primitive and for an object of a
// class outside the project, and none for a new value apart from the values it
// contains.
func (walker *ownershipWalker) holdersOf(node *shimast.Node) []*holder {
	if walker.analyzer.outsideClass(walker.analyzer.checker.GetTypeAtLocation(node)) {
		return nil
	}

	return walker.containerHolders(node)
}

// containerHolders returns the holders of the object an expression
// evaluates to, whatever its type.
func (walker *ownershipWalker) containerHolders(node *shimast.Node) []*holder {
	node = skipOuter(node)
	if read, found := walker.holderKinds[node.Kind]; found {
		return read(node)
	}

	return nil
}

// receiverHolders are the holders of this. Unless the function declares a
// this parameter, the type of the first this decides whether its value can
// change.
func (walker *ownershipWalker) receiverHolders(node *shimast.Node) []*holder {
	if !walker.receiverTyped {
		walker.receiverTyped = true
		walker.receiver.mutable = walker.analyzer.mutableType(walker.analyzer.checker.GetTypeAtLocation(node))
		walker.receiver.declared = walker.analyzer.receiverType(node)
	}

	return []*holder{walker.receiver}
}

// identifierHolders are the holders of the value of a binding.
func (walker *ownershipWalker) identifierHolders(identifier *shimast.Node) []*holder {
	return walker.symbolHolders(walker.symbolOf(identifier))
}

// symbolHolders are the holders of the value of the binding a symbol names.
func (walker *ownershipWalker) symbolHolders(symbol *shimast.Symbol) []*holder {
	if holders, found := walker.state.holders[symbol]; found {
		return slices.Clone(holders)
	}

	if outer := walker.holderOf(symbol); outer != nil {
		return []*holder{outer}
	}

	return nil
}

func (walker *ownershipWalker) binaryHolders(expression *shimast.BinaryExpression) []*holder {
	switch operator := expression.OperatorToken.Kind; {
	case givesEither(operator):
		return unionOfHolders(walker.holdersOf(expression.Left), walker.holdersOf(expression.Right))
	case givesRight(operator):
		return walker.holdersOf(expression.Right)
	default:
		return nil
	}
}

// elementHolders are the holders of the values an array literal lists, and
// of the arrays it spreads when their elements are objects.
func (walker *ownershipWalker) elementHolders(elements []*shimast.Node) []*holder {
	var holders []*holder

	for _, element := range elements {
		holders = unionOfHolders(holders, walker.spreadOrValueHolders(element))
	}

	return holders
}

// spreadOrValueHolders are the holders of a listed value, or of a spread
// array or object when its parts are objects.
func (walker *ownershipWalker) spreadOrValueHolders(node *shimast.Node) []*holder {
	if node.Kind != shimast.KindSpreadElement && node.Kind != shimast.KindSpreadAssignment {
		return walker.holdersOf(node)
	}

	if !walker.analyzer.holdsReferences(node.Expression()) {
		return nil
	}

	return walker.containerHolders(node.Expression())
}

// propertyHolders are the holders of the values an object literal lists,
// and of the objects it spreads when their fields hold objects.
func (walker *ownershipWalker) propertyHolders(properties []*shimast.Node) []*holder {
	var holders []*holder

	for _, property := range properties {
		switch property.Kind {
		case shimast.KindPropertyAssignment:
			holders = unionOfHolders(holders, walker.holdersOf(property.Initializer()))
		case shimast.KindShorthandPropertyAssignment:
			if walker.analyzer.isReference(property.Name()) {
				holders = unionOfHolders(holders, walker.symbolHolders(walker.symbolOf(property.Name())))
			}
		case shimast.KindSpreadAssignment:
			holders = unionOfHolders(holders, walker.spreadOrValueHolders(property))
		default:
		}
	}

	return holders
}

// sameArrayMethods return the array they are called on.
func sameArrayMethods() []string { return []string{sortMethod, "reverse", fillMethod, "copyWithin"} }

// resultHolders are the holders of the result of a call. The result of a
// function of the project can be, hold or be a part of the arguments the
// function returns; an argument it also stores belongs to the arguments that
// can hold it from then on. An array method returns the array or its
// elements; any other call may return any of its arguments.
func (walker *ownershipWalker) resultHolders(node *shimast.Node) []*holder {
	callee := skipOuter(node.Expression())

	switch declaration := walker.analyzer.projectCallee(node); {
	case declaration != nil:
		return walker.returnedHolders(node, declaration)
	case node.Kind == shimast.KindCallExpression && walker.isArrayMethodCall(node):
		return walker.arrayResultHolders(node, callee)
	case !walker.analyzer.holdsReferences(node) && !walker.analyzer.isObjectLike(node), walker.copiesValues(node):
		return nil
	default:
		return walker.argumentHolders(node, callee)
	}
}

// copyingConstructors make a new object that holds the elements of their
// argument and not the argument.
func copyingConstructors() []string {
	return []string{mapConstructor, "SetConstructor", dateConstructor}
}

// copiesValues reports whether a new object of the standard library holds
// only values that are no objects, copied from the arguments.
func (walker *ownershipWalker) copiesValues(node *shimast.Node) bool {
	if node.Kind != shimast.KindNewExpression || !walker.analyzer.declaredInStandardLibrary(node) {
		return false
	}

	constructor := standardFunctionOf(walker.analyzer.checker.GetResolvedSignature(node).Declaration())

	return slices.Contains(copyingConstructors(), constructor.owner) && !slices.ContainsFunc(
		walker.analyzer.typeArguments(walker.analyzer.checker.GetTypeAtLocation(node)), walker.analyzer.isReferenceType)
}

// returnedHolders are the holders of what a function of the project returns.
func (walker *ownershipWalker) returnedHolders(node, declaration *shimast.Node) []*holder {
	effects := walker.analyzer.calledEffects(node, declaration)
	lent := walker.lentTo(node, declaration, effects)

	var holders, containers []*holder

	stored := false

	for index := range lent {
		current := &lent[index]

		switch {
		case current.isGiven():
			stored = stored || current.effect.returned
		case current.effect.kept != nil && walker.summary == nil:
			// The argument was moved into the call. What the call gives back is
			// the only reference this function has from then on.
			holders = unionOfHolders(holders, walker.notGivenAway(current))
		case current.effect.returned:
			holders = unionOfHolders(holders, current.holders)
		case current.effect.changed:
			containers = unionOfHolders(containers, current.holders)
		default:
		}
	}

	if stored {
		return unionOfHolders(holders, containers)
	}

	return holders
}

// isGiven reports whether the body of the callee stores an argument at a
// place that is known.
func (lent *lentArgument) isGiven() bool {
	return lent.effect.kept != nil && lent.effect.kept.node != nil
}

// notGivenAway are the holders that keep the value of an argument the callee
// can store.
func (walker *ownershipWalker) notGivenAway(lent *lentArgument) []*holder {
	given := walker.givenAway(lent)

	return slices.DeleteFunc(slices.Clone(lent.holders), func(current *holder) bool {
		return slices.Contains(given, current)
	})
}

// arrayResultHolders are the holders of what an array method returns: the
// array itself, or its elements and those among the arguments (concat, with,
// toSpliced).
func (walker *ownershipWalker) arrayResultHolders(node, callee *shimast.Node) []*holder {
	method := callee.AsPropertyAccessExpression().Name().Text()
	if slices.Contains(callbackResultMethods(), method) {
		return walker.callbackResultHolders(node, callee)
	}

	holders := walker.containerHolders(callee.Expression())

	switch {
	case slices.Contains(sameArrayMethods(), method):
		return holders
	case !walker.analyzer.holdsReferences(callee.Expression()):
		return nil
	default:
		return unionOfHolders(holders, walker.elementHolders(node.Arguments()))
	}
}

// callbackResultMethods return what their callback returns, or hold it.
func callbackResultMethods() []string {
	return []string{"map", "flatMap", reduceMethod, reduceRightMethod}
}

// callbackResultHolders are the holders of what a callback returns: the
// elements it gets when it can return one of its arguments, and what an
// accumulator starts with.
func (walker *ownershipWalker) callbackResultHolders(node, callee *shimast.Node) []*holder {
	if !walker.analyzer.holdsReferences(node) && !walker.analyzer.isObjectLike(node) {
		return nil
	}

	var holders []*holder

	for _, argument := range node.Arguments() {
		if !walker.analyzer.isCallable(argument) {
			holders = unionOfHolders(holders, walker.holdersOf(argument))

			continue
		}

		if walker.analyzer.returnsArgument(argument) {
			holders = unionOfHolders(holders, walker.containerHolders(callee.Expression()))
		}
	}

	return holders
}

// returnsArgument reports whether the function a value stands for can return
// one of its arguments.
func (analyzer *Analyzer) returnsArgument(argument *shimast.Node) bool {
	function := analyzer.functionValue(argument)

	return function == nil || analyzer.effectsOf(function).onAnyArgument().returned
}

// argumentHolders are the holders of the receiver and the arguments of a
// call that may return any of them.
func (walker *ownershipWalker) argumentHolders(node, callee *shimast.Node) []*holder {
	var holders []*holder
	if callee.Kind == shimast.KindPropertyAccessExpression {
		holders = walker.holdersOf(callee.Expression())
	}

	for _, argument := range node.Arguments() {
		holders = unionOfHolders(holders, walker.holdersOf(argument))
	}

	return holders
}

// referenceFlags are the types whose values can be objects.
const referenceFlags = shimchecker.TypeFlagsObject | shimchecker.TypeFlagsNonPrimitive |
	shimchecker.TypeFlagsInstantiableNonPrimitive | shimchecker.TypeFlagsAnyOrUnknown

// isReference reports whether the value of an expression can be an object.
func (analyzer *Analyzer) isReference(node *shimast.Node) bool {
	return analyzer.isReferenceType(analyzer.checker.GetTypeAtLocation(node))
}

func (analyzer *Analyzer) isReferenceType(current *shimchecker.Type) bool {
	if current == nil {
		return true
	}

	if current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags {
		return slices.ContainsFunc(current.Types(), analyzer.isReferenceType)
	}

	return current.Flags()&referenceFlags != noFlags
}

// isObjectLike reports whether the value of an expression can be an object
// other than an array.
func (analyzer *Analyzer) isObjectLike(node *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(node)

	return analyzer.isReferenceType(current) && (current == nil || !analyzer.isArrayLike(current))
}

// isArrayLike reports whether a type is an array or a tuple, readonly or not.
func (analyzer *Analyzer) isArrayLike(current *shimchecker.Type) bool {
	return shimchecker.Checker_isArrayType(analyzer.checker, current) || shimchecker.IsTupleType(current)
}

// holdsReferences reports whether the value of an expression holds values
// that can be objects: elements of an array, fields of an object.
func (analyzer *Analyzer) holdsReferences(node *shimast.Node) bool {
	return analyzer.typeHoldsReferences(analyzer.checker.GetTypeAtLocation(node))
}

func (analyzer *Analyzer) typeHoldsReferences(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return true
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(current.Types(), analyzer.typeHoldsReferences)
	case current.Flags()&shimchecker.TypeFlagsObject == noFlags:
		return current.Flags()&referenceFlags != noFlags
	case analyzer.isArrayLike(current):
		return slices.ContainsFunc(shimchecker.Checker_getTypeArguments(analyzer.checker, current),
			analyzer.isReferenceType)
	default:
		return slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(analyzer.checker, current),
			func(property *shimast.Symbol) bool {
				return analyzer.isReferenceType(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property))
			})
	}
}
