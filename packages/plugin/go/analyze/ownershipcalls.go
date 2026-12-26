package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The global objects whose methods are builtins the prover encodes.
const (
	mathObject   = "Math"
	numberObject = "Number"
)

// summaryFacts is what a function does that can change an object other than
// through its own mutable parameters: what changesOnlyItsParameters needs.
type summaryFacts struct {
	calls []summaryCall
	// changesOther is set by a write whose target may belong to someone other
	// than the function's mutable parameters and its own variables, and by a
	// call the prover does not analyse.
	changesOther bool
}

// summaryCall is a call of a function of the project and the arguments of
// its parameters.
type summaryCall struct {
	declaration *shimast.Node
	arguments   []lentArgument
}

// lentArgument is an argument of a call of a project function, also the
// receiver of a method, its holders, and the name of the parameter that gets
// it and whether that parameter is deeply readonly.
type lentArgument struct {
	node      *shimast.Node
	parameter string
	holders   []*holder
	readonly  bool
}

// changesOnlyItsParameters reports whether a call of a function can change
// no object other than its arguments for parameters whose types are not
// deeply readonly: every write in it (also in its nested functions) is
// through such a parameter or a variable that holds only such parameters and
// new values, and every call in it is a Math or Number builtin, an array
// method, a new standard library object, or a function for which this holds
// too and whose mutable parameters get only such values. A recursive call is
// not assumed to hold.
func (analyzer *Analyzer) changesOnlyItsParameters(declaration *shimast.Node) bool {
	if known, found := analyzer.summaries[declaration]; found {
		return known
	}

	analyzer.summaries[declaration] = false

	file := sourceFileOf(declaration)
	if declaration.Body() == nil || !analyzer.isProjectFile(file) {
		return false
	}

	walker := analyzer.newOwnershipWalker(file, declaration)
	walker.summary = &summaryFacts{calls: nil, changesOther: false}
	walker.walkFunction(declaration)

	result := !walker.summary.changesOther && !slices.ContainsFunc(walker.summary.calls, func(call summaryCall) bool {
		return !analyzer.changesOnlyItsParameters(call.declaration) || !walker.lendsOnlyItsOwn(call)
	})
	analyzer.summaries[declaration] = result

	return result
}

// lendsOnlyItsOwn reports whether every argument a mutable parameter of a
// call gets belongs only to values the function may change.
func (walker *ownershipWalker) lendsOnlyItsOwn(call summaryCall) bool {
	return !slices.ContainsFunc(call.arguments, func(argument lentArgument) bool {
		return !argument.readonly &&
			slices.ContainsFunc(argument.holders, func(current *holder) bool { return !walker.mayChange(current) })
	})
}

// mayChange reports whether the function walked may change the value of a
// holder: its own variables and its parameters whose types are not deeply
// readonly.
func (walker *ownershipWalker) mayChange(current *holder) bool {
	switch current.kind {
	case holderLocal:
		return true
	case holderOwnedParameter, holderBorrowedParameter:
		if current.symbol == nil {
			return false
		}

		declaration := current.symbol.ValueDeclaration()

		return declaration != nil && !walker.analyzer.readonlyParameter(declaration)
	default:
		return false
	}
}

// unanalysedCall records a call the summary cannot see into.
func (walker *ownershipWalker) unanalysedCall() {
	if walker.summary != nil {
		walker.summary.changesOther = true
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

	declaration := walker.projectCallee(node)
	if declaration == nil {
		walker.unanalysedCallee(node, skipOuter(node.Expression()))

		return
	}

	lent := walker.lent(node, declaration)
	walker.lentTogether(node, lent)

	switch {
	case walker.summary == nil:
	case declaration.Body() == nil:
		walker.unanalysedCall()
	default:
		walker.summary.calls = append(walker.summary.calls, summaryCall{declaration: declaration, arguments: lent})
	}
}

// lent moves every argument an Owned parameter gets and returns the
// arguments of the call with their holders, the receiver of a method first.
func (walker *ownershipWalker) lent(node, declaration *shimast.Node) []lentArgument {
	parameters := argumentParameters(declaration)
	calleeName := nodeText(walker.file, skipOuter(node.Expression()))

	var lent []lentArgument
	if receiver, found := walker.lentReceiver(node, declaration, calleeName); found {
		lent = append(lent, receiver)
	}

	for index, argument := range node.Arguments() {
		parameter := parameterAt(parameters, index)
		if parameter == nil || argument.Kind == shimast.KindSpreadElement {
			continue
		}

		holders := walker.lentHolders(argument)
		if walker.analyzer.isOwnedMarker(parameter.Type()) {
			walker.moved(argument, holders, parameterOf(declarationName(parameter), calleeName))
		}

		lent = append(lent, lentArgument{
			node: argument, parameter: declarationName(parameter), holders: holders,
			readonly: walker.analyzer.readonlyParameter(parameter),
		})
	}

	return lent
}

// parameterOf names a parameter of a callee in messages.
func parameterOf(parameter, calleeName string) string {
	return "parameter " + parameter + " of " + calleeName
}

// lentReceiver is the receiver of a call of a method of the project, lent to
// its this parameter, which is implicit unless the method declares it: an
// Owned this parameter moves the receiver.
func (walker *ownershipWalker) lentReceiver(node, declaration *shimast.Node, calleeName string) (lentArgument, bool) {
	callee := skipOuter(node.Expression())
	parameter := thisParameterOf(declaration)

	if node.Kind != shimast.KindCallExpression || callee.Kind != shimast.KindPropertyAccessExpression ||
		parameter == nil && declaration.Kind != shimast.KindMethodDeclaration &&
			declaration.Kind != shimast.KindMethodSignature {
		return lentArgument{node: nil, parameter: "", holders: nil, readonly: false}, false
	}

	receiver := callee.Expression()
	holders := walker.holdersOf(receiver)
	readonly := !walker.analyzer.mutableType(walker.analyzer.checker.GetTypeAtLocation(receiver))

	if parameter != nil {
		readonly = walker.analyzer.readonlyParameter(parameter)
		if walker.analyzer.isOwnedMarker(parameter.Type()) {
			walker.moved(receiver, holders, parameterOf(thisKeyword, calleeName))
		}
	}

	return lentArgument{node: receiver, parameter: thisKeyword, holders: holders, readonly: readonly}, true
}

// lentHolders are the holders of an argument; a function passed as an
// argument holds what it captures, so that a callback and a value it changes
// passed to one call share a holder.
func (walker *ownershipWalker) lentHolders(argument *shimast.Node) []*holder {
	function := skipOuter(argument)
	if function.Kind != shimast.KindArrowFunction && function.Kind != shimast.KindFunctionExpression {
		return walker.holdersOf(argument)
	}

	var holders []*holder

	for _, identifier := range walker.captures(function) {
		if walker.analyzer.isReference(identifier) {
			holders = unionOfHolders(holders, walker.capturedHolders(identifier))
		}
	}

	return holders
}

// parameterAt is the parameter that gets the argument at index: the rest
// parameter for every argument from its position on.
func parameterAt(parameters []*shimast.Node, index int) *shimast.Node {
	if index < len(parameters) {
		return parameters[index]
	}

	last := len(parameters) - singleArgument
	if last >= settings.FirstElement && parameters[last].AsParameterDeclaration().DotDotDotToken != nil {
		return parameters[last]
	}

	return nil
}

// lentTogether reports two arguments of one call that share a holder when
// the parameter of one of them can change it: the callee would hold the same
// value twice, once mutably.
func (walker *ownershipWalker) lentTogether(node *shimast.Node, lent []lentArgument) {
	calleeName := nodeText(walker.file, skipOuter(node.Expression()))

	for first := range lent {
		for _, second := range lent[first+singleArgument:] {
			walker.lentPair(calleeName, lent[first], second)
		}
	}
}

// lentPair reports two arguments of one call that share a holder when the
// parameter of one of them can change it.
func (walker *ownershipWalker) lentPair(calleeName string, first, second lentArgument) {
	changing := first
	if changing.readonly {
		changing = second
	}

	if changing.readonly || !sharesHolder(first.holders, second.holders) {
		return
	}

	walker.report(second.node, diagnostic.SecondHolder,
		nodeText(walker.file, first.node)+" and "+nodeText(walker.file, second.node)+" are passed to "+
			calleeName+" together, and "+parameterOf(changing.parameter, calleeName)+" can change them",
		"pass values that do not contain each other, or make the parameters of "+calleeName+" readonly")
}

// unanalysedCallee handles a call of the standard library, of an excluded
// package or of a function the plugin cannot resolve: it needs no marker,
// except that push, unshift, splice and fill store their arguments in the
// array. A summary records anything but a Math or Number builtin, an array
// method and a new standard library object as a call it cannot see into.
func (walker *ownershipWalker) unanalysedCallee(node, callee *shimast.Node) {
	switch {
	case node.Kind == shimast.KindCallExpression && walker.isArrayMethodCall(node):
		walker.arrayMethod(node, callee)
	case walker.isStandardBuiltin(node, callee):
	default:
		walker.unanalysedCall()
	}
}

// arrayMethod handles a call of an array method: the arguments the method
// stores in the array, and in a summary the change of the array.
func (walker *ownershipWalker) arrayMethod(node, callee *shimast.Node) {
	method := callee.AsPropertyAccessExpression().Name().Text()
	if first, found := arrayChangeArguments()[method]; found {
		walker.storedArguments(node, callee, method, first)
	}

	if slices.Contains(arrayWriters(), method) {
		walker.writtenThrough(callee.Expression())
	}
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

	for _, argument := range arguments[min(first, len(arguments)):] {
		if argument.Kind == shimast.KindSpreadElement {
			argument = argument.Expression()
		}

		walker.storedIn(argument, callee.Expression(), nodeText(walker.file, callee.Expression()))
	}
}

// isStandardBuiltin reports whether a call is a Math or Number builtin, or
// creates an object of a class of the standard library.
func (walker *ownershipWalker) isStandardBuiltin(node, callee *shimast.Node) bool {
	if node.Kind == shimast.KindNewExpression {
		return walker.declaredInStandardLibrary(node)
	}

	if callee.Kind != shimast.KindPropertyAccessExpression {
		return false
	}

	object := skipOuter(callee.Expression())

	return object.Kind == shimast.KindIdentifier && (object.Text() == mathObject || object.Text() == numberObject) &&
		walker.analyzer.isGlobalLibrary(object)
}

// declaredInStandardLibrary reports whether a call resolves to a declaration
// of the standard library.
func (walker *ownershipWalker) declaredInStandardLibrary(node *shimast.Node) bool {
	signature := walker.analyzer.checker.GetResolvedSignature(node)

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

	return receiver != nil && walker.analyzer.isArrayLike(receiver) && walker.declaredInStandardLibrary(call)
}

// excludedCallee reports whether a file of an excluded package declares the
// function that a call calls. The types of @types for it are no such file.
func (walker *ownershipWalker) excludedCallee(node *shimast.Node) bool {
	signature := walker.analyzer.checker.GetResolvedSignature(node)
	if signature == nil || signature.Declaration() == nil {
		return false
	}

	file := sourceFileOf(signature.Declaration())

	return file != nil && walker.analyzer.isExcludedFile(file)
}

// projectCallee is the declaration of a function of the project a call
// resolves to, or nil.
func (walker *ownershipWalker) projectCallee(node *shimast.Node) *shimast.Node {
	signature := walker.analyzer.checker.GetResolvedSignature(node)
	if signature == nil || signature.Declaration() == nil ||
		!walker.analyzer.isProjectFile(sourceFileOf(signature.Declaration())) {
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
		// await gives what its operand settles to: the holders of the value a
		// call returns, of what Promise.resolve gets, of the elements of an
		// array literal Promise.all gets.
		shimast.KindAwaitExpression: part,
	}
}

// holdersOf returns the holders the value of an expression belongs to: none
// for a number, string, boolean or other primitive, and none for a new value
// apart from the values it contains.
func (walker *ownershipWalker) holdersOf(node *shimast.Node) []*holder {
	if !walker.analyzer.isReference(node) {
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
	switch expression.OperatorToken.Kind {
	case shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken, shimast.KindQuestionQuestionToken:
		return unionOfHolders(walker.holdersOf(expression.Left), walker.holdersOf(expression.Right))
	case shimast.KindCommaToken, shimast.KindEqualsToken:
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
				holders = unionOfHolders(holders, walker.symbolHolders(walker.shorthandSymbol(property)))
			}
		case shimast.KindSpreadAssignment:
			holders = unionOfHolders(holders, walker.spreadOrValueHolders(property))
		default:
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
		filterMethod,
		sliceMethod,
		concatMethod,
		toSortedMethod,
		toReversedMethod,
		toSplicedMethod,
		withMethod,
		findMethod,
		findLastMethod,
		"at",
		flatMethod,
		popMethod,
		shiftMethod,
		spliceMethod,
		valuesMethod,
	}
}

// resultHolders are the holders of the result of a call: a function of the
// project returns a value its caller owns (returning anything else is CP403
// in that function), and what an excluded package returns is not tracked;
// an array method returns the array or its elements; any other call may
// return any of its arguments.
func (walker *ownershipWalker) resultHolders(node *shimast.Node) []*holder {
	callee := skipOuter(node.Expression())

	switch {
	case walker.projectCallee(node) != nil || walker.excludedCallee(node):
		return nil
	case walker.isArrayMethodCall(node):
		return walker.arrayResultHolders(callee)
	case !walker.analyzer.holdsReferences(node) && !walker.analyzer.isObjectLike(node):
		return nil
	default:
		return walker.argumentHolders(node, callee)
	}
}

// arrayResultHolders are the holders of what an array method returns.
func (walker *ownershipWalker) arrayResultHolders(callee *shimast.Node) []*holder {
	method := callee.AsPropertyAccessExpression().Name().Text()
	if slices.Contains(sameArrayMethods(), method) ||
		slices.Contains(elementMethods(), method) && walker.analyzer.holdsReferences(callee.Expression()) {
		return walker.containerHolders(callee.Expression())
	}

	return nil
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
