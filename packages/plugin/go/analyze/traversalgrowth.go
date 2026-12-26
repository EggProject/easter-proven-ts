package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// growthSearch looks for an element that the code of a traversal can add to the
// array, the Set or the Map that is read. Only additions count: an element that
// is taken away and added again is read again, so a deletion lowers no limit
// (ECMAScript, Set.prototype.forEach: "a value will be revisited if it is
// deleted after it has been visited and then re-added").
//
// Unless one variable of the function holds the value alone, all code that the
// search does not see counts as an addition: a call of a value, a call or a write
// on an object from outside, and a function of the library that can run such code.
type growthSearch struct {
	analyzer *Analyzer
	// whole is the statement or the expression that holds the traversal.
	whole *shimast.Node
	// held is the expression of the value that is read, and root what it starts
	// with.
	held *shimast.Node
	root holderRoot
	// isAlone says that a variable of the function around the traversal is the only
	// holder of the value.
	isAlone bool
	// present are the variables that hold the key of the element that is read: to
	// add it again changes nothing while nothing is taken away.
	present map[*shimast.Symbol]bool
	// lent are the arguments that the parameters of the called functions stand for.
	lent map[*shimast.Symbol]*shimast.Node
	// functions are the ones whose code was searched, and hidden the ones that were
	// searched as code of a value (inHidden). isHidden says that the search is there.
	functions map[*shimast.Node]bool
	hidden    map[*shimast.Node]bool
	isHidden  bool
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
	// isCaptured says that a function names the variable which can run in another call
	// than the one that declares it.
	isCaptured bool
}

// growthOf is why an array, a Set or a Map may get elements while it is read, or
// "" when it does not.
func (search *traversalSearch) growthOf(held *shimast.Node) string {
	analyzer := search.analyzer
	read := held
	held, isPath := search.lentValue(held)

	if len(search.code) == settings.EmptyLength && !search.others {
		return ""
	}

	if !isPath && analyzer.makesCollection(held) {
		return search.guardGrowth(read, false)
	}

	root := analyzer.rootOf(held)
	root.isPath = root.isPath || isPath
	if root.symbol != nil && !root.isPath && root.origin != parameterOrigin && root.origin != unknownOrigin &&
		analyzer.neverGrows(root.symbol) {
		return search.guardGrowth(read, false)
	}

	name := nodeText(sourceFileOf(held), held)
	if search.others && !(root.origin == newOrigin && !root.isPath && analyzer.holdsAlone(root.symbol)) {
		return "other code runs at each await of the traversal, and it " + addsElement + name
	}

	growth := &growthSearch{
		analyzer: analyzer, whole: search.whole, held: held, root: root, isAlone: false, present: search.present,
		lent: maps.Clone(search.lent), functions: map[*shimast.Node]bool{}, hidden: map[*shimast.Node]bool{},
		isHidden: false, searchedValues: false, added: nil, repeated: nil, removes: false,
	}
	growth.isAlone = root.origin == newOrigin && growth.isHeldOnce(root)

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
		return search.guardGrowth(read, growth.isAlone)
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
	root := holderRoot{symbol: nil, origin: unknownOrigin, isPath: false, isCaptured: false}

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
	root.isCaptured = !analyzer.runsWith(expression, declaration)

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
		same.isCaptured = same.isCaptured || root.isCaptured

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

		return name != nil && analyzer.callsStandardLibrary(expression) &&
			slices.Contains(copyingMethods(), name.Text())
	default:
		return false
	}
}

// copyingMethods are the functions of the standard library that return an array
// or a Set of their own making.
func copyingMethods() []string {
	return []string{
		mapMethod,
		filterMethod,
		flatMapMethod,
		flatMethod,
		sliceMethod,
		concatMethod,
		toSortedMethod,
		"toReversed",
		"toSpliced",
		"with",
		fromMethod,
		"of",
		keysMethod,
		valuesMethod,
		entriesMethod,
		splitMethod,
		spliceMethod,
		"toArray",
		"union",
		"intersection",
		differenceMethod,
		"symmetricDifference",
		"getOwnPropertyNames",
	}
}

// growingMethods are the methods that give an array, a Set or a Map a further
// element.
func growingMethods() []string {
	return []string{
		pushMethod,
		unshiftMethod,
		spliceMethod,
		addMethod,
		"set",
		getOrInsertMethod,
		getOrInsertComputedMethod,
	}
}

func shrinkingMethods() []string {
	return []string{popMethod, shiftMethod, spliceMethod, "delete", "clear"}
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
		} else if !analyzer.makesPlainObject(node) {
			growth.inUnknown(node)
		}
	case shimast.KindPropertyAccessExpression:
		// Every field of a Proxy can run code.
		if analyzer.searchListReplacements().collections != "" {
			growth.inUnknown(node)
		} else {
			growth.inMember(node)
		}
	case shimast.KindElementAccessExpression, shimast.KindSpreadAssignment:
		growth.inMembers(node, node.Expression())
	case shimast.KindObjectBindingPattern:
		growth.inMembers(node, node)
	case shimast.KindObjectLiteralExpression:
		for _, name := range analyzer.namesReadBy(node) {
			if name.symbol == nil {
				growth.inUnknown(node)
			} else {
				growth.inAccessors(node, analyzer.accessorsNamed(name.symbol.Name(), readAccess))
			}
		}
	case shimast.KindDeleteExpression, shimast.KindAwaitExpression, shimast.KindYieldExpression:
		// A deletion adds nothing, and the traversal says itself that others run.
	default:
		if runsUnknownCode(node) || analyzer.runsConversion(node) || analyzer.runsIterator(node) &&
			analyzer.collectionOf(analyzer.checker.GetTypeAtLocation(iteratedPart(node))) == noCollection &&
			analyzer.calledGenerator(skipOuter(iteratedPart(node))) == nil {
			growth.inUnknown(node)
		}
	}

	if assigned := assignedExpression(node); assigned != nil {
		forEachTarget(assigned, growth.inTarget)
	}
}

// inMember searches the code that a use of a field can run. An interface does not say
// whether the object has a getter or a setter, so every one of the program with this
// name counts, also for a field of the library: an object of the project can have the
// type Error.
func (growth *growthSearch) inMember(access *shimast.Node) {
	analyzer := growth.analyzer

	switch {
	case analyzer.checker.GetSymbolAtLocation(access.Name()) == nil:
		growth.inUnknown(access)
	case analyzer.isPrimitive(access.Expression()) ||
		analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(access.Expression())):
	default:
		accessors := analyzer.accessorsNamed(access.Name().Text(), accessOf(access))
		if analyzer.callsGlobalObject(access) {
			accessors = slices.DeleteFunc(accessors, func(code *shimast.Node) bool {
				return code.Kind == shimast.KindDecorator
			})
		}

		growth.inAccessors(access, accessors)
	}
}

// callsGlobalObject reports whether a use of a member is a call such as Math.max(1, 2)
// of an object of the library that the program only uses to reach its members. No
// decorator gives such an object a member: it does so only for its own class.
func (analyzer *Analyzer) callsGlobalObject(access *shimast.Node) bool {
	object := skipOuter(access.Expression())

	return callOf(access) != nil && object.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(object) &&
		!analyzer.givesGlobal(object.Text())
}

// givesGlobal reports whether the program names an object of the library in another way
// than in front of a member, and can give another value for it, as in
// globalThis.Math = other or Object.assign(globalThis, { Math: other }).
func (analyzer *Analyzer) givesGlobal(name string) bool {
	if gives, isKnown := analyzer.givenGlobals[name]; isKnown {
		return gives
	}

	gives := slices.ContainsFunc(analyzer.program.SourceFiles(), func(file *shimast.SourceFile) bool {
		return !file.IsDeclarationFile && hasPart(file.AsNode(), func(part *shimast.Node) bool {
			switch part.Kind {
			case shimast.KindIdentifier:
				return part.Text() == name && (part.Parent.Kind != shimast.KindPropertyAccessExpression ||
					part.Parent.Expression() != part)
			case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
				return part.Text() == name
			default:
				return false
			}
		})
	})
	analyzer.givenGlobals[name] = gives

	return gives
}

// inMembers does the same for the fields that a node reads or writes without naming
// one.
func (growth *growthSearch) inMembers(node, object *shimast.Node) {
	if accessors, isKnown := growth.analyzer.accessorsOf(node, object); isKnown {
		growth.inAccessors(node, accessors)
	} else {
		growth.inUnknown(node)
	}
}

// inAccessors searches the code of getters and setters. Their parameters stand for no
// argument, so they can hold every value. What a Proxy, a decorator or a function that
// defines members does is not known.
func (growth *growthSearch) inAccessors(node *shimast.Node, accessors []*shimast.Node) {
	for _, accessor := range accessors {
		if accessor.Kind != shimast.KindGetAccessor && accessor.Kind != shimast.KindSetAccessor ||
			accessor.Body() == nil {
			growth.inUnknown(node)

			return
		}

		growth.inHidden(accessor, func() {
			for _, code := range append(parameterCode(accessor), accessor.Body()) {
				growth.inCode(code)
			}
		})
	}
}

// inHidden searches the code of a function that runs because a value has it, once. An
// earlier call can have made this value: a variable that such code names from outside
// is then the one of the earlier call, and its list can be the one that is read now.
func (growth *growthSearch) inHidden(function *shimast.Node, search func()) {
	wasHidden := growth.isHidden
	growth.isHidden = true

	if growth.enters(function) {
		search()
	}

	growth.isHidden = wasHidden
}

// enters reports whether the code of a function or a class still has to be searched,
// and records that it was.
func (growth *growthSearch) enters(function *shimast.Node) bool {
	searched := growth.functions
	if growth.isHidden {
		searched = growth.hidden
	}

	if searched[function] {
		return false
	}

	searched[function] = true

	return true
}

// iteratedPart is the expression whose elements a node takes, or the node itself.
func iteratedPart(node *shimast.Node) *shimast.Node {
	if node.Kind == shimast.KindSpreadElement || node.Kind == shimast.KindForOfStatement {
		return node.Expression()
	}

	return node
}

// inTarget records an element or a length that is assigned: it can make an array
// longer. A write to an object from outside can run code.
func (growth *growthSearch) inTarget(target *shimast.Node) {
	const lengthName = "length"

	switch target.Kind {
	case shimast.KindElementAccessExpression:
		if !growth.mayBeHeld(target.Expression()) {
			if growth.analyzer.collectionOf(
				growth.analyzer.checker.GetTypeAtLocation(target.Expression()),
			) == noCollection {
				growth.inWrite(target)
			}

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
		} else {
			growth.inWrite(target)
		}
	default:
	}
}

// inWrite judges a write to a field of an object that no literal of the function
// makes. inMember searches the setters of the program. What a field of the platform or
// of a package does when it is written is not known, and neither is it for a name that
// is calculated. The setter of an object of another program, which can add an element
// too, is stopped by the check of guardGrowth.
func (growth *growthSearch) inWrite(target *shimast.Node) {
	root := growth.rootBehind(target.Expression())
	if root.symbol != nil && root.origin == newOrigin && !root.isPath {
		return
	}

	if target.Kind == shimast.KindPropertyAccessExpression {
		symbol := growth.analyzer.checker.GetSymbolAtLocation(target.Name())
		if symbol != nil && !isDeclaredOutside(symbol) {
			return
		}
	}

	growth.inUnknown(target)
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

	if callsBaseClass(call) {
		growth.inBaseClass(classAround(call), call)

		return
	}

	function := growth.analyzer.calledFunction(call, callee)
	if function == nil {
		function = growth.analyzer.ownMethod(callee)
	}

	if function != nil {
		growth.inFunction(call, function)

		return
	}

	if growth.analyzer.runsNoCode(call) {
		return
	}

	// A variable with a method of the library in it, such as all.add.bind(all), says
	// nothing about the object that the method changes.
	if !growth.analyzer.callsStandardLibrary(call) ||
		callee.Kind == shimast.KindIdentifier && !growth.analyzer.isGlobalLibrary(callee) {
		growth.inUnknown(call)

		return
	}

	growth.inLibrary(call, callee)
}

// inFunction searches the code of a function that is called, with its parameters
// standing for the arguments. A second call can get others, so it is not known.
func (growth *growthSearch) inFunction(call, function *shimast.Node) {
	if !growth.enters(function) {
		if slices.ContainsFunc(call.Arguments(), growth.gives) {
			growth.adds(call)
		}

		return
	}

	// An async function reads then of what it gives back or waits for, before the code
	// behind the call runs.
	if function.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags {
		for _, name := range settledMembers() {
			growth.inAccessors(call, growth.analyzer.accessorsNamed(name, readAccess))
		}
	}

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

	// A method of an array, a Set or a Map changes its object and none of its
	// arguments. A function such as Reflect.apply can change them.
	keepsArguments := name != nil && (slices.Contains(readingFunctions(), name.Text()) ||
		growth.analyzer.collectionOf(growth.analyzer.presentType(callee.Expression())) != noCollection)

	if callee.Kind == shimast.KindElementAccessExpression && growth.mayBeHeld(callee.Expression()) {
		growth.adds(call)
	}

	for _, argument := range call.Arguments() {
		argument = skipOuter(argument)

		switch {
		case isFunctionExpression(argument):
		case growth.analyzer.mayBeFunction(argument):
			growth.inUnknown(call)
		case growth.mayBeHeld(argument) && !keepsArguments:
			growth.adds(call)
		default:
		}
	}

	// A class of the project can stand behind the type of a list, and its method can
	// change another one.
	if growth.analyzer.runsProjectCode(call, callee) || name != nil &&
		growth.analyzer.collectionOf(growth.analyzer.presentType(callee.Expression())) != noCollection &&
		growth.analyzer.replacedOperationOf(callee.Expression()) != "" {
		growth.inUnknown(call)
	}
}

// runsProjectCode reports whether a function of the library can run code of the
// project that stands in none of its arguments: it converts an object, reads the
// fields of one, or takes a step of an iterator.
func (analyzer *Analyzer) runsProjectCode(call, callee *shimast.Node) bool {
	if accessedName(callee) == nil {
		return !analyzer.arePrimitive(call.Arguments())
	}

	receiver := callee.Expression()
	isConverting := slices.Contains([]string{
		"join", toStringMember, toLocaleStringMember, sortMethod, toSortedMethod, concatMethod,
	}, accessedName(callee).Text())

	switch {
	case analyzer.isPrimitive(receiver):
		return !analyzer.arePrimitive(call.Arguments())
	case analyzer.collectionOf(analyzer.presentType(receiver)) != noCollection:
		return isConverting && !analyzer.holdsPrimitives(receiver)
	default:
		return !analyzer.isPlainFunctionOf(receiver, call)
	}
}

// inGrowing judges a method that adds an element: to add the one that is read
// again adds nothing, unless it was taken away.
func (growth *growthSearch) inGrowing(call *shimast.Node, method string) {
	arguments := call.Arguments()

	switch {
	case len(arguments) == settings.EmptyLength:
	case method == pushMethod || method == unshiftMethod || method == spliceMethod:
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
		fromMethod,
		"fromEntries",
		"isArray",
		"stringify",
		"log",
		"info",
		"warn",
		"error",
		"debug",
		keysMethod,
		valuesMethod,
		entriesMethod,
		concatMethod,
		"has",
		"get",
		includesMethod,
		indexOfMethod,
		"union",
		"intersection",
		differenceMethod,
		"symmetricDifference",
		"isSubsetOf",
		"isSupersetOf",
		"isDisjointFrom",
		"max",
		"min",
		"is",
	}
}

// inUnknown judges code that the search does not see: it can add an element, unless
// the function around the traversal holds the value alone. Then only the functions
// that the unknown code can run are searched, because they can name the variable.
func (growth *growthSearch) inUnknown(code *shimast.Node) {
	if !growth.isAlone || growth.gives(code) {
		growth.adds(code)
	} else {
		growth.inValues()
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
		behind.isCaptured = behind.isCaptured || root.isCaptured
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

	return !growth.areApart(growth.rootBehind(expression), growth.root) && !growth.isMadeAfter(expression)
}

// isMadeAfter reports whether the function has got the value that is read from its
// caller, and the same call of the function has made every value of an expression.
func (growth *growthSearch) isMadeAfter(expression *shimast.Node) bool {
	if growth.root.origin != parameterOrigin || growth.root.isPath {
		return false
	}

	function := growth.root.symbol.ValueDeclaration().Parent

	return isInside(growth.whole, function) && growth.analyzer.isMadeIn(expression, function)
}

// isOnlyInField reports whether an expression reads a hidden field of this whose
// value nothing else holds, and another expression does not read the same field, of
// this or of another object.
func (analyzer *Analyzer) isOnlyInField(expression, other *shimast.Node) bool {
	field := analyzer.ownListField(expression)
	if field == nil || !analyzer.isHiddenMember(field.ValueDeclaration()) {
		return false
	}

	other = skipOuter(other)

	return other.Kind != shimast.KindPropertyAccessExpression ||
		analyzer.checker.GetSymbolAtLocation(other.Name()) != field
}

// areApart reports whether what two expressions start with never leads to the same
// value: one of them is held by its variable alone, both are made by code of their
// own, or one was made before the other. Two parameters are apart when every call in
// the program shows it; a call of another program that gives one value twice is stopped
// by the check of guardGrowth. Code that a value has can name the parameter of an earlier
// call, whose value can be the one that this call reads.
func (growth *growthSearch) areApart(one, other holderRoot) bool {
	if one.symbol == other.symbol {
		return false
	}

	isMade := func(root holderRoot) bool {
		return root.symbol != nil && !root.isPath && (root.origin == newOrigin || root.origin == moduleOrigin)
	}

	return growth.isHeldOnce(one) || growth.isHeldOnce(other) || isMade(one) && isMade(other) ||
		growth.isOlder(one, other) || growth.isOlder(other, one) ||
		!(growth.isHidden && (one.isCaptured || other.isCaptured)) && growth.analyzer.areTwoParameters(one, other)
}

// isOlder reports whether the value of a parameter was made before the one of a
// constant: the function has got it before its code runs, and the constant is
// declared in this code or in a function that runs during the traversal. Code that a
// value has can name the constant of an earlier call, which can be older.
func (growth *growthSearch) isOlder(parameter, constant holderRoot) bool {
	if parameter.origin != parameterOrigin || constant.origin != newOrigin || parameter.isPath || constant.isPath ||
		growth.isHidden && constant.isCaptured {
		return false
	}

	function := parameter.symbol.ValueDeclaration().Parent
	home := functionAround(constant.symbol.ValueDeclaration())

	return isInside(constant.symbol.ValueDeclaration(), function) ||
		home != nil && (growth.functions[home] || growth.hidden[home]) && !isInside(function, home)
}

// isHeldOnce reports whether nothing but a variable holds its value while the
// traversal runs, so that no other expression stands for it.
func (growth *growthSearch) isHeldOnce(root holderRoot) bool {
	return root.symbol != nil && !root.isPath && growth.analyzer.isOnlyHolder(root.symbol, growth.whole)
}

// canBeSame reports whether two expressions can stand for the same value: an array
// is no Set, a Set no Map, and an expression that makes an object gives a new one.
// Every other type that is not primitive can be each, also an interface with one
// method of a Set.
func (analyzer *Analyzer) canBeSame(expression, held *shimast.Node) bool {
	switch skipOuter(expression).Kind {
	case shimast.KindObjectLiteralExpression, shimast.KindFunctionExpression, shimast.KindArrowFunction,
		shimast.KindNewExpression:
		return false
	default:
	}

	first := analyzer.checker.GetTypeAtLocation(skipOuter(expression))
	second := analyzer.checker.GetTypeAtLocation(skipOuter(held))
	kind := analyzer.collectionOf(first)

	if kind == noCollection || analyzer.collectionOf(second) == noCollection {
		return !isPrimitiveType(first) && !isPrimitiveType(second)
	}

	if kind != analyzer.collectionOf(second) {
		return false
	}

	isMap := func(name string) bool { return name == mapTypeName || name == readonlyMapTypeName }

	return kind != keyedCollection || isMap(first.Symbol().Name()) == isMap(second.Symbol().Name())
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
