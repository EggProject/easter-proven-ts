package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// structuralPath says that a value is a part of the value of a variable.
type structuralPath struct {
	root *shimast.Symbol
	// names are the fields on the way.
	names []string
	// through are the declarations of the loops and callbacks on the way: each of the values
	// that their variables get gives another part.
	through []*shimast.Node
	// isLower says that the value is lower than the variable, which is an object then.
	// Only a field that is read by its name shows this: an element of a text is a text
	// again, so the step to an element shows only that the value is not higher.
	isLower bool
	// isRead says that the parts on the way were read before the expression runs: then the
	// variable was an object, and a list on the way had an element.
	isRead bool
}

// passing is the path of a part that a variable has another one of in every round.
func (path *structuralPath) passing(variable *shimast.Node) *structuralPath {
	if path == nil {
		return nil
	}

	return &structuralPath{
		root: path.root, names: path.names, isLower: path.isLower, isRead: path.isRead,
		through: append(slices.Clone(path.through), variable),
	}
}

// stepSearch finds the variable that a value is a part of. isRoot says at which variable
// the search stops, and passes whether the parameter of a callback stands for an element
// of the array that the callback is given to.
type stepSearch struct {
	found *structures
	// home is the code in which a constant has to be declared, or nil for every place.
	home   *shimast.Node
	isRoot func(symbol *shimast.Symbol) bool
	passes func(callback *shimast.Node) bool
	// isFilled says that the root is a list with an element, because a loop asks this in front of
	// each round.
	isFilled bool
	// isInBranch says that the expression runs only when a condition chooses it.
	isInBranch bool
}

// of is the path to an expression, or nil when it is no part of a root.
func (search *stepSearch) of(expression *shimast.Node) *structuralPath {
	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindIdentifier:
		return search.ofName(search.found.analyzer.valueSymbol(expression))
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return search.ofMember(expression)
	case shimast.KindCallExpression:
		return search.ofCall(expression)
	case shimast.KindConditionalExpression:
		conditional := expression.AsConditionalExpression()

		return search.ofBranches(conditional)
	case shimast.KindBinaryExpression:
		operation := expression.AsBinaryExpression()
		if operator := operation.OperatorToken.Kind; operator != shimast.KindQuestionQuestionToken &&
			operator != shimast.KindBarBarToken {
			return nil
		}

		return search.ofEither(operation.Left, operation.Right)
	default:
		return nil
	}
}

// ofBranches is the path to what a condition chooses. The value without parts is lower than the
// root only when the root has parts: null in the place of null goes no step down.
func (search *stepSearch) ofBranches(conditional *shimast.ConditionalExpression) *structuralPath {
	outer := search.isInBranch
	search.isInBranch = true

	defer func() { search.isInBranch = outer }()

	first, second := search.of(conditional.WhenTrue), search.of(conditional.WhenFalse)

	switch {
	case search.found.hasNoParts(conditional.WhenFalse):
		return search.orNothing(first, conditional, conditional.WhenTrue, conditional.WhenFalse)
	case search.found.hasNoParts(conditional.WhenTrue):
		return search.orNothing(second, conditional, conditional.WhenFalse, conditional.WhenTrue)
	default:
		return either(first, second)
	}
}

// orNothing is the path to a part or to a value without parts that a condition can choose in its
// place: undefined and null are lower than every object, and an empty list is lower than every
// object that is no empty list itself.
func (search *stepSearch) orNothing(
	path *structuralPath, conditional *shimast.ConditionalExpression, part, nothing *shimast.Node,
) *structuralPath {
	if path == nil {
		return nil
	}

	analyzer := search.found.analyzer
	isRead := path.isRead || !analyzer.trustOf(search.namingRoot(path.root, conditional.Condition, part)).absent

	if skipOuter(nothing).Kind == shimast.KindArrayLiteralExpression &&
		analyzer.mayHoldList(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, path.root)) {
		isRead = path.isRead || search.isFilled
	}

	return &structuralPath{
		root: path.root, names: path.names, isLower: path.isLower && isRead, isRead: path.isRead, through: path.through,
	}
}

// namingRoot is a place that names a root and runs whatever a condition says: the first one in the
// condition. One in the part shows the same when no constant in the condition stands for a question
// about the root. The declaration stands for a root without such a place.
func (search *stepSearch) namingRoot(root *shimast.Symbol, condition, part *shimast.Node) *shimast.Node {
	analyzer := search.found.analyzer
	names := func(node *shimast.Node) bool {
		return node.Kind == shimast.KindIdentifier && analyzer.valueSymbol(node) == root
	}
	asks := func(node *shimast.Node) bool {
		constant := analyzer.variableOf(node)

		return constant != nil && constant != root && constant.ValueDeclaration() != nil &&
			constant.ValueDeclaration().Initializer() != nil &&
			firstPart(constant.ValueDeclaration().Initializer(), names) != nil
	}

	if place := firstPart(condition, names); place != nil {
		return place
	}

	if place := firstPart(part, names); place != nil && firstPart(condition, asks) == nil {
		return place
	}

	return root.ValueDeclaration().Name()
}

// firstPart is the first node of an expression that is asked for, or nil.
func firstPart(expression *shimast.Node, asked func(node *shimast.Node) bool) *shimast.Node {
	var found *shimast.Node

	isFirst := func(node *shimast.Node) bool {
		if found == nil && asked(node) {
			found = node
		}

		return found != nil
	}

	if !isFirst(expression) {
		hasPart(expression, isFirst)
	}

	return found
}

// ofEither is the path to one of two expressions, where the second one stands in for a first one
// that is missing or empty: the first one was read then, and only an object has a part.
func (search *stepSearch) ofEither(first, second *shimast.Node) *structuralPath {
	switch {
	case search.found.hasNoParts(second):
		return search.of(first)
	case search.found.hasNoParts(first):
		return search.of(second)
	default:
		return either(search.of(first), search.of(second))
	}
}

// hasNoParts reports whether an expression gives undefined, null or an empty list: a walk
// ends there, whatever it was a part of.
func (found *structures) hasNoParts(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindArrayLiteralExpression:
		return len(expression.Elements()) == settings.EmptyLength
	case shimast.KindIdentifier:
		return expression.Text() == undefinedText && found.analyzer.isPrimitive(expression)
	default:
		return expression.Kind == shimast.KindNullKeyword
	}
}

// either is the path to a value that is one of two.
func either(first, second *structuralPath) *structuralPath {
	if first == nil || second == nil || first.root != second.root {
		return nil
	}

	return &structuralPath{
		root: first.root, names: withNames(first.names, second.names...),
		isLower: first.isLower && second.isLower, isRead: first.isRead && second.isRead,
		through: slices.DeleteFunc(slices.Clone(first.through), func(variable *shimast.Node) bool {
			return !slices.Contains(second.through, variable)
		}),
	}
}

// ofName is the path to the value of a variable that never changes.
func (search *stepSearch) ofName(symbol *shimast.Symbol) *structuralPath {
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	if search.isRoot(symbol) {
		return &structuralPath{root: symbol, names: nil, isLower: false, isRead: false, through: nil}
	}

	declaration := symbol.ValueDeclaration()
	if search.found.getsOtherValues(symbol) || search.home != nil && !isInside(declaration, search.home) {
		return nil
	}

	// The constant has its value before the condition is asked.
	outer := search.isInBranch
	search.isInBranch = false

	defer func() { search.isInBranch = outer }()

	return search.ofDeclaration(declaration)
}

// ofDeclaration is the path to the value that a variable gets where it is declared.
func (search *stepSearch) ofDeclaration(declaration *shimast.Node) *structuralPath {
	switch declaration.Kind {
	case shimast.KindVariableDeclaration:
		return search.ofVariable(declaration)
	case shimast.KindBindingElement:
		return search.ofBinding(declaration)
	case shimast.KindParameter:
		return search.ofCallbackParameter(declaration)
	default:
		return nil
	}
}

// isBlockScoped reports whether a variable is declared with let, const or using.
func isBlockScoped(declaration *shimast.Node) bool {
	return declaration.Parent.Flags&shimast.NodeFlagsBlockScoped != noFlags
}

// getsOtherValues reports whether a variable gets a value after its declaration. A variable
// of var can have a second declaration with a value.
func (found *structures) getsOtherValues(symbol *shimast.Symbol) bool {
	return len(symbol.Declarations()) != singleDeclaration || found.analyzer.isAssignedAnywhere(symbol)
}

// ofVariable is the path to the value that a declaration gives. A variable of var is there
// before its declaration, with the value of an earlier round of a loop.
func (search *stepSearch) ofVariable(declaration *shimast.Node) *structuralPath {
	if !isBlockScoped(declaration) {
		return nil
	}

	if declaration.Initializer() != nil {
		return search.of(declaration.Initializer())
	}

	loop := declaration.Parent.Parent
	if loop == nil || loop.Kind != shimast.KindForOfStatement || loop.Initializer() != declaration.Parent {
		return nil
	}

	return search.ofElement(loop.Expression()).passing(declaration)
}

// ofElement is the path to an element of an array.
func (search *stepSearch) ofElement(list *shimast.Node) *structuralPath {
	if !search.found.isPlainArray(list) {
		return nil
	}

	return search.of(list)
}

// isPlainArray reports whether an expression has the type of an array, and the program
// gives no array another way to read its elements.
func (found *structures) isPlainArray(list *shimast.Node) bool {
	current := found.analyzer.presentType(skipOuter(list))

	return found.analyzer.isAlwaysList(current) && found.analyzer.replacedOperationOf(list) == ""
}

// ofBinding is the path to a variable that a pattern reads from a variable: a field by
// its name, or an element.
func (search *stepSearch) ofBinding(element *shimast.Node) *structuralPath {
	binding := element.AsBindingElement()
	if binding.DotDotDotToken != nil || binding.Initializer != nil {
		return nil
	}

	outer := search.ofPattern(element.Parent)
	if outer == nil || element.Parent.Kind == shimast.KindArrayBindingPattern {
		return outer
	}

	name, isKnown := search.found.bindingName(element)
	if !isKnown || !search.found.isPart(search.found.bindingSymbol(element), name) {
		return nil
	}

	return search.withField(outer, name, true)
}

// bindingName is the name of the field that an element of an object pattern reads.
func (*structures) bindingName(element *shimast.Node) (string, bool) {
	name := element.AsBindingElement().PropertyName
	if name == nil {
		name = element.Name()
	}

	if name.Kind != shimast.KindIdentifier && name.Kind != shimast.KindStringLiteral {
		return "", false
	}

	return nameText(name), true
}

// bindingSymbol is the field that an element of an object pattern reads.
func (found *structures) bindingSymbol(element *shimast.Node) *shimast.Symbol {
	name, isKnown := found.bindingName(element)
	current := found.analyzer.checker.GetTypeAtLocation(element.Parent)

	if !isKnown || current == nil {
		return nil
	}

	return found.analyzer.checker.GetPropertyOfType(current, name)
}

// ofPattern is the path to the value that a pattern takes apart.
func (search *stepSearch) ofPattern(pattern *shimast.Node) *structuralPath {
	declaration := pattern.Parent
	if pattern.Kind == shimast.KindArrayBindingPattern {
		current := search.found.analyzer.checker.GetTypeAtLocation(pattern)
		if !search.found.analyzer.isAlwaysList(current) ||
			search.found.analyzer.searchListReplacements().changed != "" {
			return nil
		}
	}

	switch declaration.Kind {
	case shimast.KindBindingElement:
		return search.ofBinding(declaration)
	case shimast.KindVariableDeclaration:
		return search.ofVariable(declaration)
	default:
		return nil
	}
}

// ofCallbackParameter is the path to the parameter of a callback that stands for an
// element.
func (search *stepSearch) ofCallbackParameter(parameter *shimast.Node) *structuralPath {
	callback := parameter.Parent
	if !isFunctionExpression(callback) || !search.passes(callback) || parameter.Initializer() != nil ||
		parameter.AsParameterDeclaration().DotDotDotToken != nil {
		return nil
	}

	given := search.found.callbackCall(withOuter(callback).Parent)
	if given == nil || skipOuter(given.callback) != callback ||
		slices.Index(parametersOf(callback), parameter) != given.position {
		return nil
	}

	return search.of(given.list).passing(parameter)
}

// callbackCall is a call of a method that runs a function with the elements of an array.
type callbackCall struct {
	list, callback *shimast.Node
	// position is the parameter that gets the element.
	position int
}

// callbackCall reads a call such as list.map(function), or is nil for every other node.
func (found *structures) callbackCall(call *shimast.Node) *callbackCall {
	if call == nil || call.Kind != shimast.KindCallExpression {
		return nil
	}

	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression {
		return nil
	}

	position := elementPosition(callee.Name().Text(), call.Arguments())
	if position < settings.FirstArgument || !found.isPlainArray(callee.Expression()) {
		return nil
	}

	return &callbackCall{
		list: callee.Expression(), callback: call.Arguments()[settings.FirstArgument], position: position,
	}
}

// elementPosition is the parameter of a callback that gets the element of an array, or -1
// when a method gets other arguments. The second argument of reduce is its first result: a
// function there could be the callback of another method.
func elementPosition(method string, arguments []*shimast.Node) int {
	const reduceArguments = 2

	isReduce := method == reduceMethod || method == reduceRightMethod

	switch {
	case slices.ContainsFunc(arguments, isSpread):
		return -singleArgument
	case slices.Contains(callbackMethods(), method) && len(arguments) == singleArgument:
		return settings.FirstArgument
	case isReduce && len(arguments) == reduceArguments &&
		!isFunctionExpression(skipOuter(arguments[settings.SecondArgument])):
		return settings.SecondArgument
	default:
		return -singleArgument
	}
}

// ofMember is the path to a field or to an element.
func (search *stepSearch) ofMember(access *shimast.Node) *structuralPath {
	analyzer := search.found.analyzer

	if analyzer.readsElement(access) {
		return search.atIndex(access)
	}

	name, isKnown := analyzer.accessedName(access)
	if !isKnown || !search.found.isPart(search.found.memberSymbol(access, name), name) {
		return nil
	}

	base := search.of(access.Expression())
	if base == nil {
		return nil
	}

	// undefined?.next is undefined again, which is not lower.
	return search.withField(base, name, access.Flags&shimast.NodeFlagsOptionalChain == noFlags)
}

// readsElement reports whether an access has a number for its key.
func (analyzer *Analyzer) readsElement(access *shimast.Node) bool {
	return access.Kind == shimast.KindElementAccessExpression &&
		analyzer.isNumberType(access.AsElementAccessExpression().ArgumentExpression)
}

// atIndex is the path to the element at an index.
func (search *stepSearch) atIndex(access *shimast.Node) *structuralPath {
	path := search.ofElement(access.Expression())

	index := search.found.analyzer.variableOf(skipOuter(access.AsElementAccessExpression().ArgumentExpression))
	if index == nil || index.ValueDeclaration() == nil {
		return path
	}

	return path.passing(index.ValueDeclaration())
}

func (analyzer *Analyzer) isNumberType(key *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(key)

	return current != nil && current.Flags()&shimchecker.TypeFlagsNumberLike != noFlags
}

// memberSymbol is the field that an access reads.
func (found *structures) memberSymbol(access *shimast.Node, name string) *shimast.Symbol {
	if access.Kind == shimast.KindPropertyAccessExpression {
		return found.analyzer.checker.GetSymbolAtLocation(access.Name())
	}

	current := found.analyzer.presentType(access.Expression())
	if current == nil {
		return nil
	}

	return found.analyzer.checker.GetPropertyOfType(current, name)
}

// isPart reports whether a field is a part of its object: a field that a type declares
// with this name. A member of the library, such as constructor, is reached over the
// prototypes, one with code of its own can give something new every time, and the emitted
// check cannot read a field with a #.
func (found *structures) isPart(field *shimast.Symbol, name string) bool {
	if field == nil || len(field.Declarations()) == settings.EmptyLength || name == ancestorMember ||
		strings.HasPrefix(name, "#") ||
		len(found.analyzer.accessorsNamed(name, readAccess, nil)) > settings.EmptyLength {
		return false
	}

	return !slices.ContainsFunc(field.Declarations(), func(declaration *shimast.Node) bool {
		return declaration.Kind == shimast.KindMethodDeclaration || isStandardLibraryFile(sourceFileOf(declaration))
	})
}

// withField is the path to a field of a value.
func (search *stepSearch) withField(path *structuralPath, name string, isLower bool) *structuralPath {
	return &structuralPath{
		root: path.root, names: withNames(path.names, name), isLower: path.isLower || isLower, through: path.through,
		isRead: path.isRead || isLower && !search.isInBranch,
	}
}

// ofCall is the path to what a method of an array gives: an element, or a list of
// elements.
func (search *stepSearch) ofCall(call *shimast.Node) *structuralPath {
	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression ||
		!slices.Contains(slices.Concat(listsOfParts(), partsOfLists()), callee.Name().Text()) {
		return nil
	}

	return search.ofElement(callee.Expression())
}
