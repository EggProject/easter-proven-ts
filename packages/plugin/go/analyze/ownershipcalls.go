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
	return parameter.Type() != nil &&
		analyzer.readonlyThroughout(analyzer.checker.GetTypeAtLocation(parameter.Type()))
}

// deeplyReadonly reports whether no write through a reference of the shape
// can change a value: every field is readonly and holds a deeply readonly
// value, every array or tuple is readonly with deeply readonly elements. A
// method counts as readonly while the project writes no member under its name.
// This says who can write a value, and not that it stays as it is: a method can
// change the object it belongs to.
func (analyzer *Analyzer) deeplyReadonly(declared *shape, seen map[*shape]bool) bool {
	if seen[declared] {
		return true
	}

	seen[declared] = true
	readonlyMember := func(member *shape) bool { return analyzer.deeplyReadonly(member, seen) }

	switch declared.kind {
	case shapeScalar, shapeLiteral, shapeTypeof, shapeFunction, shapePattern, shapeNever:
		return true
	case shapeObject:
		return analyzer.hasReadonlyParts(declared, readonlyMember)
	case shapeArray, shapeTuple:
		return declared.readonly && !slices.ContainsFunc(declared.members, func(member *shape) bool {
			return !readonlyMember(member)
		})
	case shapeUnion, shapeIntersection:
		return !slices.ContainsFunc(declared.members, func(member *shape) bool { return !readonlyMember(member) })
	default:
		return declared.fixed
	}
}

// hasReadonlyParts is deeplyReadonly for an object: for its fields and for the values
// under its keys.
func (analyzer *Analyzer) hasReadonlyParts(declared *shape, isReadonly func(part *shape) bool) bool {
	if declared.writableKeys || declared.indexed != nil && !isReadonly(declared.indexed) ||
		declared.open && !analyzer.hasReadonlyRest(declared) {
		return false
	}

	return !slices.ContainsFunc(declared.fields, func(current *field) bool {
		return analyzer.isWritableField(current) || !current.method && !isReadonly(current.shape)
	})
}

// hasReadonlyRest reports whether an object with more members than its fields (shape.open) is
// readonly by its TypeScript type, which has them all.
func (analyzer *Analyzer) hasReadonlyRest(declared *shape) bool {
	switch {
	case declared.declaration != nil:
		return analyzer.readonlyThroughout(
			shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, declared.declaration.Symbol()))
	case declared.written != nil:
		return analyzer.readonlyThroughout(analyzer.checker.GetTypeAtLocation(declared.written))
	default:
		return false
	}
}

// isWritableField reports whether something can write a field: a method only
// counts as written when the project replaces a member of its name.
func (analyzer *Analyzer) isWritableField(current *field) bool {
	if current.method {
		return analyzer.isMethodReplaced(current.name)
	}

	return !current.readonly
}

// call walks a call or a new expression: the callee, the arguments, then
// what the callee does with them.
func (walker *ownershipWalker) call(node *shimast.Node) {
	callee := walker.operands(node)
	walker.checkedByPredicate(node)

	declaration := walker.analyzer.projectCallee(node)
	if declaration == nil {
		walker.inheritedConstructor(node)
	}

	switch {
	case declaration != nil:
		effects := walker.analyzer.calledEffects(node, declaration)
		walker.throwsCaptured(declaration)
		walker.applyCall(node, effects, walker.lentTo(node, declaration, effects))
		walker.rejects(node, declaration, effects)
	case node.Kind == shimast.KindCallExpression && walker.analyzer.isArrayMethodCall(node):
		walker.arrayMethod(node, callee)
	case walker.analyzer.declaredInStandardLibrary(node) && walker.analyzer.hidesName(callee):
		walker.writtenThrough(callee.Expression())
		walker.outsideCall(node)
	case walker.analyzer.declaredInStandardLibrary(node):
		walker.standardCall(node, callee)
	case walker.isDefaultConstructor(node):
	default:
		walker.outsideCall(node)
	}
}

// checkedByPredicate applies that a type predicate gives the arguments of a
// call another type.
func (walker *ownershipWalker) checkedByPredicate(node *shimast.Node) {
	signature := walker.analyzer.checker.GetResolvedSignature(node)
	if signature == nil || signature.Declaration() == nil {
		return
	}

	predicate := predicateOf(signature.Declaration())
	if predicate == nil {
		return
	}

	given := walker.analyzer.assertedValue(predicate)

	for _, argument := range argumentsOf(node) {
		if argument != nil {
			walker.retypes(walker.holdersOf(argument), given)
		}
	}
}

// hidesName reports whether a callee is a member whose name is not known: any
// method of the object can run.
func (analyzer *Analyzer) hidesName(callee *shimast.Node) bool {
	if !isMemberAccess(callee) {
		return false
	}

	_, known := analyzer.accessedName(callee)

	return !known
}

// operands walks what a call evaluates before it runs its callee, and returns
// the callee.
func (walker *ownershipWalker) operands(node *shimast.Node) *shimast.Node {
	callee := calleeOf(node)
	moves := walker.moves

	var operands []*shimast.Node
	if isMemberAccess(callee) {
		operands = append(operands, callee.Expression())
	}

	if node.Kind == shimast.KindTaggedTemplateExpression {
		walker.expression(node.AsTaggedTemplateExpression().Tag)
	} else {
		walker.expression(node.Expression())
	}

	for _, argument := range argumentsOf(node) {
		if argument != nil {
			walker.expression(argument)

			operands = append(operands, argument)
		}
	}

	walker.operandsMoved(moves, operands)

	return callee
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

// inheritedConstructor records in a summary what the fields run when new or super(...)
// makes an object and TypeScript shows no constructor of the project for it. A
// field can hold a function that makes an object of the same class or of another one,
// so what the fields do is found once for each class, as for a function (effectsOf),
// and not again at every such place.
func (walker *ownershipWalker) inheritedConstructor(node *shimast.Node) {
	if walker.summary == nil {
		return
	}

	made := walker.analyzer.constructionOf(node)
	if made == nil {
		walker.hiddenClass(classValue(node))

		return
	}

	for _, run := range made.runs {
		walker.runs(walker.analyzer.effectsOf(run))
	}

	walker.hiddenClass(made.library)

	if made.replaced {
		walker.runs(anyEffects())
	}
}

// hiddenClass records that the class which an expression stands for is not known. One
// of the project can write every variable of the project in its fields, also behind the
// type of a class of the library, which it can extend. Only a name that is declared
// outside of the project always stands for a class from there; a field with such a
// name, like constructor, can hold every class.
func (walker *ownershipWalker) hiddenClass(made *shimast.Node) {
	if made == nil || walker.analyzer.namesLibraryClass(walker.analyzer.standsFor(made)) {
		return
	}

	walker.unanalysedCall()

	if !walker.analyzer.namesPackageClass(walker.analyzer.standsFor(made)) {
		walker.runs(anyEffects())
	}
}

// namesPackageClass reports whether what an expression stands for (standsFor) is a class
// of a package: a name that the package declares, also as a member of its module. A
// variable of a module of the package can get another class; a global one is written
// under its name, as one of the library.
func (analyzer *Analyzer) namesPackageClass(made *shimast.Node) bool {
	declaration := made
	if made.Kind == shimast.KindIdentifier {
		declaration = declarationOf(analyzer.valueSymbol(made))
	}

	if declaration == nil || analyzer.isProjectFile(sourceFileOf(declaration)) ||
		isStandardLibraryFile(sourceFileOf(declaration)) {
		return false
	}

	return isClass(declaration) || declaration.Kind == shimast.KindVariableDeclaration &&
		(isConstantDeclaration(declaration) ||
			isGlobalVariable(declaration) && !analyzer.isMethodReplaced(nameText(declaration.Name())))
}

// isGlobalVariable reports whether every file can name a variable without an import: it
// is declared at the top level of a file that is no module, or in declare global.
func isGlobalVariable(variable *shimast.Node) bool {
	return isGlobalScope(variable.Parent.Parent.Parent)
}

// isGlobalScope reports whether every file can name what stands in a file or in a block.
func isGlobalScope(around *shimast.Node) bool {
	if around.Kind == shimast.KindSourceFile {
		return around.AsSourceFile().ExternalModuleIndicator == nil
	}

	return isGlobalBlock(around)
}

// isGlobalBlock reports whether a node is the block of declare global.
func isGlobalBlock(node *shimast.Node) bool {
	return node.Kind == shimast.KindModuleBlock &&
		node.Parent.AsModuleDeclaration().Keyword == shimast.KindGlobalKeyword
}

// namesLibraryClass reports whether an expression always stands for a class of the
// library: a global name, or a member of a global object, also one that a constant takes
// out of it with a pattern.
func (analyzer *Analyzer) namesLibraryClass(made *shimast.Node) bool {
	if isMemberAccess(made) {
		name, known := analyzer.accessedName(made)

		return known && analyzer.namesLibrary(made) && analyzer.isGlobalMember(made.Expression(), name)
	}

	return made.Kind == shimast.KindIdentifier && (analyzer.isLibraryName(made) ||
		analyzer.isGlobalElement(declarationOf(analyzer.valueSymbol(made))))
}

// isGlobalElement reports whether a constant takes a class of the library out of a
// global object: const { NumberFormat } = Intl.
func (analyzer *Analyzer) isGlobalElement(element *shimast.Node) bool {
	if element == nil || element.Kind != shimast.KindBindingElement || !isPlainElement(element) ||
		!isConstantDeclaration(element.Parent.Parent) || element.Parent.Parent.Initializer() == nil {
		return false
	}

	object, name := element.Parent.Parent.Initializer(), nameText(keyOfPart(element))

	return analyzer.isGlobalMember(object, name) &&
		inStandardLibrary(analyzer.checker.GetPropertyOfType(analyzer.checker.GetTypeAtLocation(object), name))
}

// isGlobalMember reports whether a global object still has the member under a name that
// the library gave it. The object can be one of globalThis itself: globalThis.Intl.
func (analyzer *Analyzer) isGlobalMember(object *shimast.Node, name string) bool {
	object = skipOuter(object)

	if analyzer.isPlacedOver(name, analyzer.typesOfValues([]*shimast.Node{object})) {
		return false
	}

	if isMemberAccess(object) {
		outer, known := analyzer.accessedName(object)

		return known && isGlobalObject(object.Expression()) && analyzer.isGlobalMember(object.Expression(), outer)
	}

	return isGlobalObject(object) || analyzer.isLibraryName(object)
}

func isGlobalObject(object *shimast.Node) bool {
	object = skipOuter(object)

	return object.Kind == shimast.KindIdentifier && object.Text() == globalObjectName
}

// initializers walks the values of the fields of a class in its summary, or in that
// of its constructor: they run before the body of the constructor.
func (walker *ownershipWalker) initializers(class *shimast.Node) {
	for _, value := range initialValues(class) {
		walker.expression(value)
	}
}

// outsideCall handles a call of a package or of a function the plugin cannot
// resolve: nothing is known about its body, so it may change and store every
// value of the project it gets, and run its getters.
func (walker *ownershipWalker) outsideCall(node *shimast.Node) {
	walker.unanalysedCall()

	lent := make([]lentArgument, settings.EmptyLength, len(argumentsOf(node)))

	for index, argument := range argumentsOf(node) {
		if argument != nil {
			lent = append(lent, walker.lentOutside(argument, "argument "+strconv.Itoa(index+singleArgument)))
		}
	}

	// Code that is not visible can read every field of what it gets. This goes
	// first, because the message names the last move, and that is the one of the call.
	for _, argument := range walker.analyzer.givenObjects(node) {
		getters := walker.analyzer.everyAccessor(walker.analyzer.checker.GetTypeAtLocation(argument), getterMember)
		walker.implicitly(argument, getters, nodeText(walker.file, calleeOf(node)))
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
		effect:   anyEffect(),
		callback: false, callbackChanges: false, readonly: false, place: nil, into: "",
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
	method, _ := walker.analyzer.accessedName(callee)
	first, stores := arrayChangeArguments()[method]

	walker.runsForStandard(node, standardFunction{owner: arrayTypeName, name: method})

	if slices.Contains(arrayWriters(), method) {
		walker.writtenThrough(callee.Expression())
	}

	if stores {
		walker.storedArguments(node, callee, method, first)
	} else {
		walker.callbacks(node, walker.containerHolders(callee.Expression()))
	}
}

// isCallback reports whether a node is the argument of a call that a function
// of the standard library runs before it returns and does not keep. Its
// parameter is declared as a function there: concat and the first value of
// reduce take a value of any type, and give a function back instead of running
// it.
func (analyzer *Analyzer) isCallback(node *shimast.Node) bool {
	placed := outerParent(node)
	if placed.parent == nil || placed.parent.Kind != shimast.KindCallExpression {
		return false
	}

	index := slices.Index(placed.parent.Arguments(), placed.child)
	if index < settings.FirstElement ||
		!analyzer.isArrayMethodCall(placed.parent) && !analyzer.runsBeforeReturn(placed.parent) {
		return false
	}

	parameters := analyzer.checker.GetResolvedSignature(placed.parent).Declaration().Parameters()

	return index < len(parameters) && parameters[index].Type() != nil &&
		parameters[index].Type().Kind == shimast.KindFunctionType
}

// keepsCallback reports whether a method of the project that can stand in the
// place of the one a callback is given to can run it later: a class that
// extends Array has a forEach of its own.
func (analyzer *Analyzer) keepsCallback(node *shimast.Node) bool {
	placed := outerParent(node)
	call := placed.parent
	index := slices.Index(call.Arguments(), placed.child)

	return slices.ContainsFunc(analyzer.standIns(calleeOf(call)), func(member memberFunction) bool {
		effect := analyzer.atArgument(analyzer.effectsBehind(member), call.Arguments(), index)

		return effect.kept != nil || effect.returned || effect.awaited != nil
	})
}

// standIns are the functions of the project that can stand in the place of the
// function of the standard library that a callee names. Only a function put
// there replaces one of a global object, of a text, or of what the library made
// in place.
//
// A project can also hide such an object behind an assertion, the type any or an
// unknown name. To count that would refuse most callbacks of a large project.
func (analyzer *Analyzer) standIns(callee *shimast.Node) []memberFunction {
	if !isMemberAccess(callee) {
		return nil
	}

	name, _ := analyzer.accessedName(callee)
	object := callee.Expression()
	receiver := analyzer.checker.GetTypeAtLocation(object)
	needsPlaced := analyzer.isNamespace(callee) || !analyzer.canBeObject(object) || analyzer.isMadeInPlace(object)
	key := memberKey{name: name, kind: calledMember}

	return slices.DeleteFunc(analyzer.surelyStandIn(key, receiver), func(member memberFunction) bool {
		return member.given || needsPlaced && !member.placed || !analyzer.canHaveUnnamed(member, name, receiver)
	})
}

// surelyStandIn are the functions that replace one of the library in objects of
// a type for sure: the project puts it into an object of the library under this
// name, or a class that extends one of the library has it.
func (analyzer *Analyzer) surelyStandIn(key memberKey, receiver *shimchecker.Type) []memberFunction {
	return slices.DeleteFunc(slices.Clone(analyzer.memberIndex().functions[key]), func(member memberFunction) bool {
		return !member.placed && (!member.inherits || !analyzer.canBeOwnedBy(ownerOf(member), receiver))
	})
}

// canBeOwnedBy reports whether an object of a type can be one of a class, or of one
// that is not known. The objects of a class with type parameters have every type for
// them, so only its members count.
func (analyzer *Analyzer) canBeOwnedBy(owner *shimast.Node, receiver *shimchecker.Type) bool {
	if owner == nil {
		return true
	}

	made := analyzer.typeOfOwner(owner)

	return analyzer.canBeOneObject(made, receiver) || analyzer.hasTypeOf(made, receiver)
}

// callbacks applies what the functions a method of the standard library runs
// during the call do with the elements it gives them: the elements belong to
// the holders of the value the method is called on. The body of a function
// written there is part of a summary already (summarizeNested).
func (walker *ownershipWalker) callbacks(node *shimast.Node, elements []*holder) {
	for _, argument := range node.Arguments() {
		if walker.analyzer.takesFunction(node, argument) {
			walker.callback(node, argument, elements)
		}
	}
}

func (walker *ownershipWalker) callback(node, argument *shimast.Node, elements []*holder) {
	function := walker.analyzer.functionValue(argument)
	if function == skipOuter(argument) && walker.summary != nil {
		walker.furtherArguments(node, argument, function, nil)

		return
	}

	effect := walker.callbackEffect(argument, function)
	if effect.kept == nil {
		walker.furtherArguments(node, argument, function, nil)
	} else {
		walker.furtherArguments(node, argument, function, elements)
	}

	var declared *shape
	if callee := skipOuter(calleeOf(node)); function == nil && isMemberAccess(callee) {
		// It borrows the elements as in a call of its own (strangers).
		declared, effect.guessed = walker.analyzer.writtenType(callee.Expression()), true
	}

	walker.applyEffect(node, &lentArgument{
		node: argument, declared: declared, parameter: "the elements", holders: elements,
		effect: effect, callback: false, callbackChanges: false, readonly: false, place: nil,
		into: "",
	})
}

// furtherArguments applies what a function that a method of an array, a Map or
// a Set runs does with the arguments after it: it gets the first value of
// reduce as an argument, and any other one as its this. The holders in moved
// are left out: the function keeps them as the elements it gets.
func (walker *ownershipWalker) furtherArguments(node, callback, function *shimast.Node, moved []*holder) {
	effects := anyEffects()
	if function != nil {
		effects = walker.analyzer.effectsOf(function)
	}

	effect := effects.receiver.joined(effects.onAnyArgument())

	for _, argument := range node.Arguments() {
		if argument == callback || isSpread(argument) || walker.analyzer.isCallable(argument) {
			continue
		}

		holders := slices.DeleteFunc(slices.Clone(walker.holdersOf(argument)), func(current *holder) bool {
			return slices.Contains(moved, current)
		})
		walker.applyEffect(node, &lentArgument{
			node: argument, declared: nil, parameter: "", holders: holders, effect: effect,
			callback: false, callbackChanges: false, readonly: false, place: nil,
			into: "the function " + nodeText(walker.file, calleeOf(node)) + " runs",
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
			effect.changed, effect.written, effect.places = true, true, anywhere

			return effect
		}

		return anyEffect()
	}

	effects := walker.analyzer.effectsOf(function)
	walker.runs(effects)

	effect := effects.onAnyArgument()
	if effect.kept == nil && effect.awaited != nil {
		effect.kept = &keptPlace{file: sourceFileOf(function), node: effect.awaited, unproven: false, elsewhere: false}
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
		popMethod,
		shiftMethod,
		unshiftMethod,
		spliceMethod,
		sortMethod,
		reverseMethod,
		fillMethod,
		copyWithinMethod,
	}
}

// storedArguments handles the arguments an array method stores in its array.
func (walker *ownershipWalker) storedArguments(node, callee *shimast.Node, method string, first int) {
	arguments := node.Arguments()
	if method == fillMethod {
		arguments = arguments[:min(len(arguments), singleArgument)]
	}

	if spread := slices.IndexFunc(arguments, isSpread); spread >= settings.FirstElement {
		// The elements of a spread argument have positions that are not known.
		first = min(first, spread)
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

	return signature != nil && signature.Declaration() != nil && isStandardDeclaration(signature.Declaration())
}

// isArrayMethodCall reports whether a call calls a method of an array that
// the standard library declares, under a name that is known.
func (analyzer *Analyzer) isArrayMethodCall(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())
	if !isMemberAccess(callee) || analyzer.hidesName(callee) {
		return false
	}

	receiver := analyzer.checker.GetTypeAtLocation(callee.Expression())

	return analyzer.isArrayReceiver(receiver) && analyzer.declaredInStandardLibrary(call)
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
	part := func(expression *shimast.Node) []*holder {
		holders := unionOfHolders(
			walker.containerHolders(expression.Expression()), walker.declarationHolders(expression.Expression()))
		if walker.analyzer.carries(expression) {
			return holders
		}

		// A function that is read from an object is no part of it.
		return walker.enclosedAmong(holders)
	}
	// The value of these is no object of the function walked: a number, a text, a
	// boolean, undefined, a new pattern, or import.meta. What a function or a
	// class captured is moved where it is made (nested), and what a JSX element
	// holds is moved into it (element).
	none := func(*shimast.Node) []*holder { return nil }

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
		shimast.KindCallExpression:           walker.resultHolders,
		shimast.KindNewExpression:            walker.resultHolders,
		shimast.KindTaggedTemplateExpression: walker.resultHolders,
		shimast.KindArrowFunction:            none,
		shimast.KindFunctionExpression:       none,
		shimast.KindClassExpression:          none,
		shimast.KindJsxElement:               none,
		shimast.KindJsxSelfClosingElement:    none,
		shimast.KindJsxFragment:              none,
		shimast.KindTemplateExpression:       none,
		shimast.KindTypeOfExpression:         none,
		shimast.KindVoidExpression:           none,
		shimast.KindDeleteExpression:         none,
		shimast.KindPrefixUnaryExpression:    none,
		shimast.KindPostfixUnaryExpression:   none,
		// await gives what its operand settles to: the holders of the value a
		// call returns, of what Promise.resolve gets, of the elements of an
		// array literal Promise.all gets.
		shimast.KindAwaitExpression: part,
	}
}

// declarationHolders are the holders of what a class or a namespace holds, where
// the container of a member is its name: the static fields and the exported
// variables live as long as the module. The class itself is no such value.
func (walker *ownershipWalker) declarationHolders(container *shimast.Node) []*holder {
	container = skipOuter(container)
	if !isMemberAccess(container) && container.Kind != shimast.KindIdentifier {
		return nil
	}

	symbol := walker.analyzer.withoutAlias(walker.analyzer.checker.GetSymbolAtLocation(container))
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	declaration := symbol.ValueDeclaration()
	if !holdsMembers(declaration) || !walker.analyzer.isProjectFile(sourceFileOf(declaration)) {
		return nil
	}

	if walker.holders[symbol] == nil {
		walker.holders[symbol] = walker.variableHolder(symbol, declaration)
		walker.holders[symbol].declaration = true
	}

	return []*holder{walker.holders[symbol]}
}

// holdsMembers reports whether a declaration is a class, or a namespace: one
// written so, or all that a module exports.
func holdsMembers(declaration *shimast.Node) bool {
	return isClass(declaration) || declaration.Kind == shimast.KindModuleDeclaration ||
		declaration.Kind == shimast.KindSourceFile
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

	// Any other form can give each of the objects written in it.
	var holders []*holder

	node.ForEachChild(func(child *shimast.Node) bool {
		if !isTypeNode(child) {
			holders = unionOfHolders(holders, walker.containerHolders(child))
		}

		return false
	})

	return holders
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

// identifierHolders are the holders of the value of a binding, where the value
// can be an object: a test before can show that it is a text.
func (walker *ownershipWalker) identifierHolders(identifier *shimast.Node) []*holder {
	if !walker.analyzer.isReference(identifier) && !walker.analyzer.isMisled(identifier) {
		return nil
	}

	return walker.symbolHolders(walker.symbolOf(identifier))
}

// symbolHolders are the holders of the value of the binding a symbol names.
func (walker *ownershipWalker) symbolHolders(symbol *shimast.Symbol) []*holder {
	if holders, found := walker.state.holders.get(symbol); found {
		return slices.Clone(holders.elements)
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
		// Every other operator gives a number, a text or a boolean.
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

	return walker.spreadHolders(node, nil)
}

// spreadHolders are the holders of the parts of a spread value that the
// properties after it leave in the new object.
func (walker *ownershipWalker) spreadHolders(spread *shimast.Node, after []*shimast.Node) []*holder {
	holders := walker.containerHolders(spread.Expression())
	if walker.analyzer.leavesParts(spread, after) {
		return holders
	}

	return walker.enclosedAmong(holders)
}

// propertyHolders are the holders of the values an object literal lists,
// and of the objects it spreads when their fields hold objects.
func (walker *ownershipWalker) propertyHolders(properties []*shimast.Node) []*holder {
	var holders []*holder

	for index, property := range properties {
		switch property.Kind {
		case shimast.KindPropertyAssignment:
			holders = unionOfHolders(holders, walker.holdersOf(property.Initializer()))
		case shimast.KindShorthandPropertyAssignment:
			if walker.analyzer.isReference(property.Name()) {
				holders = unionOfHolders(holders, walker.symbolHolders(walker.symbolOf(property.Name())))
			}
		case shimast.KindSpreadAssignment:
			holders = unionOfHolders(holders, walker.spreadHolders(property, properties[index+singleArgument:]))
		default:
			// What a method or an accessor captured is moved into it.
		}
	}

	return holders
}

// sameArrayMethods return the array they are called on.
func sameArrayMethods() []string {
	return []string{sortMethod, reverseMethod, fillMethod, copyWithinMethod}
}

// elementMethods return an element of the array or a new array of its
// elements.
func elementMethods() []string {
	return []string{
		filterMethod, sliceMethod, concatMethod, toSortedMethod, toReversedMethod, toSplicedMethod, withMethod,
		findMethod, findLastMethod, "at", flatMethod, popMethod, shiftMethod, spliceMethod, valuesMethod,
	}
}

// resultHolders are the holders of the result of a call. The result of a
// function of the project can be, hold or be a part of the arguments the
// function returns; an argument it also stores belongs to the arguments that
// can hold it from then on. An array method returns the array or its
// elements; any other call may return any of its arguments.
func (walker *ownershipWalker) resultHolders(node *shimast.Node) []*holder {
	callee := calleeOf(node)

	switch declaration := walker.analyzer.projectCallee(node); {
	case declaration != nil:
		return unionOfHolders(walker.returnedHolders(node, declaration), walker.capturedResults(declaration))
	case node.Kind == shimast.KindCallExpression && walker.analyzer.isArrayMethodCall(node):
		return walker.arrayResultHolders(node, callee)
	case !walker.analyzer.holdsReferences(node) && !walker.analyzer.isObjectLike(node), walker.copiesValues(node),
		walker.analyzer.copiesArgument(node):
		return nil
	default:
		return walker.keptBack(walker.argumentHolders(node, callee), node)
	}
}

// keptBack are the holders among those of the arguments of a call that did not
// lose their value to that call. What the call gives back is the only reference
// this function has to a value that it did.
func (walker *ownershipWalker) keptBack(holders []*holder, call *shimast.Node) []*holder {
	return slices.DeleteFunc(slices.Clone(holders), func(current *holder) bool {
		record, moved := walker.state.moved.get(current)

		return moved && !record.later && record.at.Parent == call
	})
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

	var holders []*holder
	for index := range lent {
		holders = unionOfHolders(holders, walker.givenBack(&lent[index], isAsync(declaration)))
	}

	storesGiven := slices.ContainsFunc(lent, func(current lentArgument) bool {
		return current.isGiven() && current.effect.returned
	})

	for index := range lent {
		// The new object that comes back can be stored in this argument.
		if current := &lent[index]; storesGiven && current.effect.changed && !walker.isLostByCall(current) {
			holders = unionOfHolders(holders, current.holders)
		}
	}

	return holders
}

// isLostByCall reports whether this function has no holder of an argument
// after the call: a new object, and one that was moved into the call.
func (walker *ownershipWalker) isLostByCall(lent *lentArgument) bool {
	return lent.isGiven() || lent.effect.kept != nil && walker.summary == nil
}

// leftByCall are the holders this function has of an argument after the call.
// What the call gives back or throws is the only reference to one that was
// moved into it.
func (walker *ownershipWalker) leftByCall(lent *lentArgument) []*holder {
	if walker.isLostByCall(lent) {
		return walker.notGivenAway(lent)
	}

	return lent.holders
}

// givenBack are the holders of an argument that the result of the call holds.
// The promise of an async function holds what the function throws, too.
func (walker *ownershipWalker) givenBack(lent *lentArgument, asynchronous bool) []*holder {
	switch {
	case walker.summary == nil && lent.isHeldByResult():
		walker.encloses(lent.holders)

		return walker.notGivenAway(lent)
	case lent.isGiven():
		return nil
	case walker.isLostByCall(lent):
		return walker.leftByCall(lent)
	case lent.effect.returned, lent.effect.thrown && asynchronous:
		if lent.effect.enclosed {
			walker.encloses(lent.holders)
		}

		return lent.holders
	default:
		return nil
	}
}

// isGiven reports whether the body of the callee stores an argument at a
// place that is known.
func (lent *lentArgument) isGiven() bool {
	return lent.effect.kept != nil && !lent.effect.kept.isGuessed()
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
	method, _ := walker.analyzer.accessedName(callee)
	if slices.Contains(callbackResultMethods(), method) {
		return walker.callbackResultHolders(node, callee)
	}

	holders := walker.containerHolders(callee.Expression())

	switch {
	case slices.Contains(sameArrayMethods(), method):
		return holders
	case !walker.analyzer.holdsParts(callee.Expression()):
		return walker.enclosedAmong(unionOfHolders(holders, walker.elementHolders(node.Arguments())))
	default:
		return unionOfHolders(holders, walker.elementHolders(node.Arguments()))
	}
}

// callbackResultMethods return what their callback returns, or hold it.
func callbackResultMethods() []string {
	return []string{mapMethod, flatMapMethod, reduceMethod, reduceRightMethod}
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

		holders = unionOfHolders(holders, walker.capturedResults(walker.analyzer.functionValue(argument)))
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
	if isMemberAccess(callee) {
		holders = walker.holdersOf(callee.Expression())
	}

	for _, argument := range argumentsOf(node) {
		if argument != nil {
			holders = unionOfHolders(holders, walker.spreadOrValueHolders(argument))
		}
	}

	return holders
}

// rejects records that a call of an async function can give a promise that is
// rejected with an argument, or with an error that holds one.
func (walker *ownershipWalker) rejects(node, declaration *shimast.Node, effects *functionEffects) {
	if !isAsync(declaration) {
		return
	}

	lent := walker.lentTo(node, declaration, effects)
	for index := range lent {
		if lent[index].effect.thrown {
			for _, current := range lent[index].holders {
				walker.rejected[current.ofBinding()] = true
			}
		}
	}
}

// settles handles a promise that is awaited: it throws what it is rejected
// with.
func (walker *ownershipWalker) settles(promise *shimast.Node) {
	if len(walker.rejected) > settings.EmptyLength {
		walker.throws(slices.DeleteFunc(slices.Clone(walker.containerHolders(promise)),
			func(current *holder) bool { return !walker.rejected[current.ofBinding()] }))
	}

	walker.implicitly(promise, walker.analyzer.settlingFunctions(promise), "then")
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

	switch {
	case current.Flags()&shimchecker.TypeFlagsIntersection != noFlags:
		// string & { brand: "Id" } is a text: TypeScript gives it to every place for one.
		return all(current.Types(), analyzer.isReferenceType)
	case current.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		return slices.ContainsFunc(current.Types(), analyzer.isReferenceType)
	case current.Flags()&shimchecker.TypeFlagsInstantiableNonPrimitive != noFlags:
		// A type parameter that extends string stands for a text.
		constraint := analyzer.checker.GetBaseConstraintOfType(current)

		return hidesObject(constraint) || analyzer.isReferenceType(constraint)
	default:
		return current.Flags()&referenceFlags != noFlags
	}
}

// isObjectLike reports whether the value of an expression can be an object
// other than an array.
func (analyzer *Analyzer) isObjectLike(node *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(node)

	return analyzer.isReferenceType(current) && (current == nil || !analyzer.isArrayLike(current))
}

// isArrayReceiver is isArrayLike for the object of a call, which nil stands for when the
// call has none.
func (analyzer *Analyzer) isArrayReceiver(receiver *shimchecker.Type) bool {
	return receiver != nil && analyzer.isArrayLike(receiver)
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
	return analyzer.hasPartOf(current, analyzer.isReferenceType)
}

// hasPartOf reports whether an element of an array type, or a field or a value under a
// key of an object type, can be a value of the types that are asked for.
func (analyzer *Analyzer) hasPartOf(current *shimchecker.Type, asked func(part *shimchecker.Type) bool) bool {
	switch {
	case current == nil:
		return true
	case !analyzer.isReferenceType(current):
		return false
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(current.Types(), func(member *shimchecker.Type) bool {
			return analyzer.hasPartOf(member, asked)
		})
	case current.Flags()&shimchecker.TypeFlagsObject == noFlags:
		return true
	case analyzer.isArrayLike(current):
		return slices.ContainsFunc(shimchecker.Checker_getTypeArguments(analyzer.checker, current), asked)
	default:
		return analyzer.hasMemberOf(current, asked)
	}
}

func (analyzer *Analyzer) hasMemberOf(current *shimchecker.Type, asked func(part *shimchecker.Type) bool) bool {
	for _, indexed := range shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current) {
		if asked(indexed.ValueType()) {
			return true
		}
	}

	return slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(analyzer.checker, current),
		func(property *shimast.Symbol) bool {
			return asked(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property))
		})
}
