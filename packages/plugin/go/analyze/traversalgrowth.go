package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// growthSearch looks for an element that the code of a traversal can add to the
// array, the Set or the Map that is read. Only additions count: an element that
// is taken away and added again is read again, so a deletion lowers no limit
// (ECMAScript, Set.prototype.forEach: "a value will be revisited if it is
// deleted after it has been visited and then re-added").
type growthSearch struct {
	analyzer *Analyzer
	// whole is the statement or the expression that holds the traversal.
	whole *shimast.Node
	// held is the expression of the value that is read, and root what it starts
	// with.
	held *shimast.Node
	root holderRoot
	// present are the variables that hold the key of the element that is read: to
	// add it again changes nothing while nothing is taken away.
	present map[*shimast.Symbol]bool
	// lent are the arguments that the parameters of the called functions stand for.
	lent map[*shimast.Symbol]*shimast.Node
	// functions are the ones whose code was searched.
	functions map[*shimast.Node]bool
	// searchedValues says that the functions that unknown code can run were searched.
	searchedValues bool
	// added is the first code that can add an element, and repeated the first one
	// that adds the element that is read again.
	added    *shimast.Node
	repeated *shimast.Node
	removes  bool
}

// origin says where the value of a variable comes from, and so who else can hold
// it. Whether a caller gives the same value twice is not asked: a parameter can be
// every value from outside of the function.
type origin int

const (
	// unknownOrigin is a value that other code can hold.
	unknownOrigin origin = iota
	// newOrigin is a value that the function around the traversal makes.
	newOrigin
	parameterOrigin
	// moduleOrigin is a value that every function of the module can name.
	moduleOrigin
)

// holderRoot is the variable that an expression such as order.items starts with.
type holderRoot struct {
	symbol *shimast.Symbol
	origin origin
	// isPath says that the value is a field of the variable and not its value.
	isPath bool
}

// growthOf is why an array, a Set or a Map may get elements while it is read, or
// "" when it does not.
func (search *traversalSearch) growthOf(held *shimast.Node) string {
	analyzer := search.analyzer
	held, isPath := search.lentValue(held)

	if len(search.code) == settings.EmptyLength && !search.others || !isPath && analyzer.makesCollection(held) {
		return ""
	}

	root := analyzer.rootOf(held)
	root.isPath = root.isPath || isPath
	if root.symbol != nil && !root.isPath && root.origin != parameterOrigin && root.origin != unknownOrigin &&
		analyzer.neverGrows(root.symbol) {
		return ""
	}

	name := nodeText(sourceFileOf(held), held)
	if search.others && !(root.origin == newOrigin && !root.isPath && analyzer.holdsAlone(root.symbol)) {
		return "other code runs at each await of the traversal, and it " + addsElement + name
	}

	growth := &growthSearch{
		analyzer: analyzer, whole: search.whole, held: held, root: root, present: search.present,
		lent: maps.Clone(search.lent), functions: map[*shimast.Node]bool{}, searchedValues: false, added: nil,
		repeated: nil, removes: false,
	}
	for _, code := range search.code {
		if analyzer.isFunctionValue(code) {
			growth.inUnknown(code)
		} else {
			growth.inCode(code)
		}
	}

	found := growth.added
	if found == nil && growth.removes {
		found = growth.repeated
	}

	if found == nil {
		return ""
	}

	return nodeText(sourceFileOf(found), found) + " at " + analyzer.location(sourceFileOf(found), found) +
		" " + addsElement + name + " during the traversal, and every added element is read too"
}

// lentValue is the expression that a parameter of a generator stands for, and
// whether the value is a field of it.
func (search *traversalSearch) lentValue(held *shimast.Node) (*shimast.Node, bool) {
	isPath := false

	for range len(search.lent) {
		root := search.analyzer.rootOf(held)

		argument := search.lent[root.symbol]
		if argument == nil {
			break
		}

		held, isPath = skipOuter(argument), isPath || root.isPath
	}

	return held, isPath
}

// rootOf is the variable an expression starts with, through constants that only
// give it a second name.
func (analyzer *Analyzer) rootOf(expression *shimast.Node) holderRoot {
	root := holderRoot{symbol: nil, origin: unknownOrigin, isPath: false}

	expression = skipOuter(expression)
	for expression.Kind == shimast.KindPropertyAccessExpression {
		root.isPath = true
		expression = skipOuter(expression.Expression())
	}

	if expression.Kind != shimast.KindIdentifier {
		return root
	}

	symbol := analyzer.namedVariable(expression)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return root
	}

	declaration := symbol.ValueDeclaration()
	root.symbol = symbol

	switch {
	case declaration.Kind == shimast.KindParameter:
		if !analyzer.isAssignedAnywhere(symbol) {
			root.origin = parameterOrigin
		}
	case !isConstant(symbol) || declaration.Initializer() == nil:
	case analyzer.makesCollection(declaration.Initializer()) || skipOuter(declaration.Initializer()).Kind ==
		shimast.KindObjectLiteralExpression:
		root.origin = newOrigin
		if enclosingFunction(declaration) == nil {
			root.origin = moduleOrigin
		}
	case skipOuter(declaration.Initializer()).Kind == shimast.KindIdentifier ||
		skipOuter(declaration.Initializer()).Kind == shimast.KindPropertyAccessExpression:
		same := analyzer.rootOf(declaration.Initializer())
		same.isPath = same.isPath || root.isPath

		return same
	default:
	}

	return root
}

// namedVariable is the variable that an identifier names, through an import, or nil.
func (analyzer *Analyzer) namedVariable(identifier *shimast.Node) *shimast.Symbol {
	identifier = skipOuter(identifier)
	if identifier.Kind != shimast.KindIdentifier {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(identifier)
	if symbol == nil {
		return nil
	}

	return analyzer.checker.SkipAlias(symbol)
}

// makesCollection reports whether an expression makes a new array, Set or Map
// that nothing else holds.
func (analyzer *Analyzer) makesCollection(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindArrayLiteralExpression:
		return true
	case shimast.KindNewExpression:
		return analyzer.isGlobalLibrary(skipOuter(expression.Expression()))
	case shimast.KindCallExpression:
		name := accessedName(skipOuter(expression.Expression()))

		return name != nil && analyzer.callsStandardLibrary(expression) && slices.Contains(copyingMethods(), name.Text())
	default:
		return false
	}
}

// copyingMethods are the functions of the standard library that return an array
// or a Set of their own making.
func copyingMethods() []string {
	return []string{
		"map", filterMethod, "flatMap", "flat", "slice", "concat", toSortedMethod, "toReversed", "toSpliced", "with",
		"from", "of", "keys", "values", "entries", splitMethod, "splice", "toArray", "union", "intersection",
		"difference", "symmetricDifference", "getOwnPropertyNames",
	}
}

// growingMethods are the methods that give an array, a Set or a Map a further
// element.
func growingMethods() []string {
	return []string{"push", "unshift", "splice", "add", "set", "getOrInsert", "getOrInsertComputed"}
}

func shrinkingMethods() []string {
	return []string{"pop", "shift", "splice", "delete", "clear"}
}

// inCode searches code, also the functions that are written in it: they can run
// during the traversal.
func (growth *growthSearch) inCode(node *shimast.Node) {
	if node == nil || isTypeNode(node) {
		return
	}

	growth.inNode(node)
	node.ForEachChild(func(part *shimast.Node) bool {
		growth.inCode(part)

		return growth.added != nil
	})
}

func (growth *growthSearch) inNode(node *shimast.Node) {
	analyzer := growth.analyzer

	switch node.Kind {
	case shimast.KindCallExpression:
		growth.inCall(node)
	case shimast.KindNewExpression:
		if !analyzer.isGlobalLibrary(skipOuter(node.Expression())) {
			growth.inConstruction(node)
		}
	case shimast.KindPropertyAccessExpression:
		if analyzer.canRunAccessor(node.Name()) {
			growth.inUnknown(node)
		}
	case shimast.KindElementAccessExpression, shimast.KindSpreadAssignment:
		if analyzer.holdsAccessor(node.Expression()) {
			growth.inUnknown(node)
		}
	case shimast.KindObjectBindingPattern:
		if analyzer.holdsAccessor(node) {
			growth.inUnknown(node)
		}
	case shimast.KindDeleteExpression, shimast.KindAwaitExpression, shimast.KindYieldExpression:
		// A deletion adds nothing, and the traversal says itself that others run.
	default:
		if runsUnknownCode(node) || analyzer.runsConversion(node) || analyzer.runsIterator(node) &&
			analyzer.collectionOf(analyzer.checker.GetTypeAtLocation(iteratedPart(node))) == noCollection {
			growth.inUnknown(node)
		}
	}

	if assigned := assignedExpression(node); assigned != nil {
		forEachTarget(assigned, growth.inTarget)
	}
}

// iteratedPart is the expression whose elements a node takes, or the node itself.
func iteratedPart(node *shimast.Node) *shimast.Node {
	if node.Kind == shimast.KindSpreadElement || node.Kind == shimast.KindForOfStatement {
		return node.Expression()
	}

	return node
}

// inTarget records an element or a length that is assigned: it can make an array
// longer.
func (growth *growthSearch) inTarget(target *shimast.Node) {
	const lengthName = "length"

	switch target.Kind {
	case shimast.KindElementAccessExpression:
		if !growth.mayBeHeld(target.Expression()) {
			return
		}

		index := growth.analyzer.namedVariable(target.AsElementAccessExpression().ArgumentExpression)
		if index != nil && growth.present[index] {
			growth.repeats(target)
		} else {
			growth.adds(target)
		}
	case shimast.KindPropertyAccessExpression:
		if target.Name().Text() == lengthName && growth.mayBeHeld(target.Expression()) {
			growth.adds(target)
		}
	default:
	}
}

func (growth *growthSearch) adds(code *shimast.Node) {
	if growth.added == nil {
		growth.added = code
	}
}

func (growth *growthSearch) repeats(code *shimast.Node) {
	if growth.repeated == nil {
		growth.repeated = code
	}
}

// inCall follows a call into a function of the project, and knows the methods of
// the standard library.
func (growth *growthSearch) inCall(call *shimast.Node) {
	callee := skipOuter(call.Expression())

	if function := growth.analyzer.calledFunction(call, callee); function != nil {
		growth.inFunction(call, function)

		return
	}

	if !growth.analyzer.callsStandardLibrary(call) {
		growth.inUnknown(call)

		return
	}

	growth.inLibrary(call, callee)
}

// inFunction searches the code of a function that is called, with its parameters
// standing for the arguments. A second call can get others, so it is not known.
func (growth *growthSearch) inFunction(call, function *shimast.Node) {
	if growth.functions[function] {
		if slices.ContainsFunc(call.Arguments(), growth.gives) {
			growth.adds(call)
		}

		return
	}

	growth.functions[function] = true

	for _, code := range parameterCode(function) {
		growth.inCode(code)
	}

	for position, parameter := range function.Parameters() {
		if position >= len(call.Arguments()) || parameter.Symbol() == nil {
			break
		}

		growth.lent[parameter.Symbol()] = call.Arguments()[position]
	}

	growth.inCode(function.Body())
}

// inLibrary judges a call of the standard library: a method that adds an
// element, a function that gets the value itself, and a function that it calls
// back without the search seeing its code.
func (growth *growthSearch) inLibrary(call, callee *shimast.Node) {
	name := accessedName(callee)

	if name != nil {
		receiver := callee.Expression()

		if slices.Contains(shrinkingMethods(), name.Text()) && growth.mayBeHeld(receiver) {
			growth.removes = true
		}

		if slices.Contains(growingMethods(), name.Text()) && growth.mayBeHeld(receiver) {
			growth.inGrowing(call, name.Text())
		}
	}

	for _, argument := range call.Arguments() {
		argument = skipOuter(argument)

		switch {
		case isFunctionExpression(argument):
		case growth.analyzer.mayBeFunction(argument):
			growth.inUnknown(call)
		case growth.mayBeHeld(argument) && (name == nil || !slices.Contains(readingFunctions(), name.Text())):
			growth.adds(call)
		default:
		}
	}
}

// inGrowing judges a method that adds an element: to add the one that is read
// again adds nothing, unless it was taken away.
func (growth *growthSearch) inGrowing(call *shimast.Node, method string) {
	arguments := call.Arguments()

	switch {
	case len(arguments) == settings.EmptyLength:
	case method == "push" || method == "unshift" || method == "splice":
		growth.adds(call)
	default:
		key := growth.analyzer.namedVariable(arguments[settings.FirstArgument])
		if key != nil && growth.present[key] {
			growth.repeats(call)
		} else {
			growth.adds(call)
		}
	}
}

// readingFunctions are the functions of the standard library that read a value
// they get and neither change nor keep it.
func readingFunctions() []string {
	return []string{
		"from", "fromEntries", "isArray", "stringify", "log", "info", "warn", "error", "debug", "keys", "values",
		"entries", "concat", "has", "get", "includes", "indexOf", "union", "intersection", "difference",
		"symmetricDifference", "isSubsetOf", "isSupersetOf", "isDisjointFrom", "max", "min", "is",
	}
}

// inUnknown judges code that the search does not see: it can add an element when it
// gets the value, when nobody knows who holds the value, or when one of the
// functions that it can run adds one.
func (growth *growthSearch) inUnknown(code *shimast.Node) {
	isKnown := growth.root.symbol != nil &&
		(growth.root.origin == newOrigin || growth.root.origin == parameterOrigin)

	switch {
	case !isKnown || growth.gives(code):
		growth.adds(code)
	case !growth.isHeldOnce(growth.root):
		growth.inValues()
	default:
	}
}

// gives reports whether code names the variable that the value belongs to, or
// another one that can hold the same value.
func (growth *growthSearch) gives(code *shimast.Node) bool {
	if code.Kind == shimast.KindIdentifier || code.Kind == shimast.KindPropertyAccessExpression {
		root := growth.rootBehind(code)
		if root.symbol != nil && root.symbol == growth.root.symbol {
			return true
		}

		if code.Kind == shimast.KindIdentifier {
			return growth.analyzer.namedVariable(code) != nil && growth.mayBeHeld(code)
		}

		return callOf(code) == nil && growth.mayBeHeld(code) || growth.gives(code.Expression())
	}

	found := false

	code.ForEachChild(func(part *shimast.Node) bool {
		found = growth.gives(part)

		return found
	})

	return found
}

// rootBehind is rootOf, through the parameters of the functions that the search
// followed.
func (growth *growthSearch) rootBehind(expression *shimast.Node) holderRoot {
	root := growth.analyzer.rootOf(expression)

	for range len(growth.lent) {
		argument := growth.lent[root.symbol]
		if argument == nil {
			break
		}

		behind := growth.analyzer.rootOf(argument)
		behind.isPath = behind.isPath || root.isPath
		root = behind
	}

	return root
}

// mayBeHeld reports whether an expression can stand for the value that is read.
func (growth *growthSearch) mayBeHeld(expression *shimast.Node) bool {
	analyzer := growth.analyzer

	if !analyzer.canBeSame(expression, growth.held) || analyzer.makesCollection(expression) ||
		analyzer.isOnlyInField(expression, growth.held) || analyzer.isOnlyInField(growth.held, expression) {
		return false
	}

	return !growth.areApart(growth.rootBehind(expression), growth.root)
}

// isOnlyInField reports whether an expression reads a private field of this whose
// value nothing else holds, and another expression does not read the same field, of
// this or of another object.
func (analyzer *Analyzer) isOnlyInField(expression, other *shimast.Node) bool {
	field := analyzer.ownListField(expression)
	if field == nil {
		return false
	}

	other = skipOuter(other)

	return other.Kind != shimast.KindPropertyAccessExpression ||
		analyzer.checker.GetSymbolAtLocation(other.Name()) != field
}

// areApart reports whether what two expressions start with never leads to the same
// value: one of them is held by its variable alone, both are made by code of their
// own, or one was made before the other. Two values from outside of the function,
// such as two parameters, can always be the same.
func (growth *growthSearch) areApart(one, other holderRoot) bool {
	if one.symbol == other.symbol {
		return false
	}

	isMade := func(root holderRoot) bool {
		return root.symbol != nil && !root.isPath && (root.origin == newOrigin || root.origin == moduleOrigin)
	}

	return growth.isHeldOnce(one) || growth.isHeldOnce(other) || isMade(one) && isMade(other) ||
		growth.isOlder(one, other) || growth.isOlder(other, one)
}

// isOlder reports whether the value of a parameter was made before the one of a
// constant: the function has got it before its code runs, and the constant is
// declared in this code or in a function that runs during the traversal.
func (growth *growthSearch) isOlder(parameter, constant holderRoot) bool {
	if parameter.origin != parameterOrigin || constant.origin != newOrigin || parameter.isPath || constant.isPath {
		return false
	}

	function := parameter.symbol.ValueDeclaration().Parent
	home := functionAround(constant.symbol.ValueDeclaration())

	return isInside(constant.symbol.ValueDeclaration(), function) ||
		home != nil && growth.functions[home] && !isInside(function, home)
}

// isHeldOnce reports whether nothing but a variable holds its value while the
// traversal runs, so that no other expression stands for it.
func (growth *growthSearch) isHeldOnce(root holderRoot) bool {
	return root.symbol != nil && !root.isPath && growth.analyzer.isOnlyHolder(root.symbol, growth.whole)
}

// canBeSame reports whether two expressions can stand for the same value: an array
// is no Set, a Set no Map, and an object of a class with other fields is none of
// them. A type that is not known can be each.
func (analyzer *Analyzer) canBeSame(expression, held *shimast.Node) bool {
	switch skipOuter(expression).Kind {
	case shimast.KindObjectLiteralExpression, shimast.KindFunctionExpression, shimast.KindArrowFunction:
		return false
	default:
	}

	first := analyzer.checker.GetTypeAtLocation(skipOuter(expression))
	second := analyzer.checker.GetTypeAtLocation(skipOuter(held))
	kind := analyzer.collectionOf(first)

	if kind == noCollection || analyzer.collectionOf(second) == noCollection {
		return !isPrimitiveType(second) && analyzer.typeCanStandFor(first, second)
	}

	if kind != analyzer.collectionOf(second) {
		return false
	}

	isMap := func(name string) bool { return name == mapTypeName || name == "ReadonlyMap" }

	return kind != keyedCollection || isMap(first.Symbol().Name()) == isMap(second.Symbol().Name())
}

// typeCanStandFor reports whether an expression of a type can give a value of another
// one: it can be a list itself, or it promises nothing that the value does not have.
func (analyzer *Analyzer) typeCanStandFor(current, held *shimchecker.Type) bool {
	switch {
	case current == nil || held == nil:
		return true
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(current.Types(), func(member *shimchecker.Type) bool {
			return analyzer.typeCanStandFor(member, held)
		})
	case isPrimitiveType(current):
		return false
	case current.Flags()&shimchecker.TypeFlagsObject == noFlags:
		return true
	default:
		return analyzer.mayBeList(current) || analyzer.checker.IsTypeAssignableTo(held, current)
	}
}

// isFunctionValue reports whether code is an argument of a call that can be a
// function written somewhere else.
func (analyzer *Analyzer) isFunctionValue(code *shimast.Node) bool {
	return code != nil && code.Parent != nil &&
		(code.Parent.Kind == shimast.KindCallExpression || code.Parent.Kind == shimast.KindNewExpression) &&
		!isFunctionExpression(skipOuter(code)) && analyzer.mayBeFunction(code)
}

// mayBeFunction reports whether an argument can be a function whose code the
// search does not see.
func (analyzer *Analyzer) mayBeFunction(argument *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(argument)

	return current == nil || !isPrimitiveType(current) && analyzer.checker.TypeHasCallOrConstructSignatures(current)
}
