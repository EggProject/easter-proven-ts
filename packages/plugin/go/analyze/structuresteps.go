package analyze

import (
	"cmp"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// structuralPath says that a value is a part of the value of a variable.
type structuralPath struct {
	root *shimast.Symbol
	// held is the list, or the callback of reduce, whose earlier values stand here too, or nil
	// (whatItHeld). The root is nil when nothing else stands here.
	held *shimast.Node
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
	// times is how often the value can give the same part, or 0 when nothing shows it.
	times int
}

// passing is the path of a part that a variable has another one of in every round.
func (path *structuralPath) passing(variable *shimast.Node) *structuralPath {
	if path == nil {
		return nil
	}

	return &structuralPath{
		root: path.root, names: path.names, isLower: path.isLower, isRead: path.isRead, times: path.times,
		through: append(slices.Clone(path.through), variable), held: path.held,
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
	// followed are the declarations and the callbacks whose values the search looks for now.
	followed []*shimast.Node
	// isFilled says that the root is a list with an element, because a loop asks this in front of
	// each round.
	isFilled bool
	// isInBranch says that the expression runs only when a condition chooses it.
	isInBranch bool
	// isInList says that the value stands in a new list. A list that holds only undefined is not
	// higher than another one like it.
	isInList bool
	// isSpread says that only the elements of the value stand there: an empty list adds nothing.
	isSpread bool
}

// of is the path to an expression, or nil when it is no part of a root.
func (search *stepSearch) of(expression *shimast.Node) *structuralPath {
	expression = skipOuter(expression)

	switch {
	case expression.Kind == shimast.KindParameter:
		// A parameter with a pattern has no name.
		return search.ofName(expression.Symbol())
	case isDeclaration(expression):
		return search.ofDeclaration(expression)
	case expression.Kind == shimast.KindIdentifier:
		return search.ofName(search.found.analyzer.valueSymbol(expression))
	default:
		handed := search.found.handedIn(expression)
		if handed == nil {
			return search.ofHelper(expression)
		}

		return search.ofSources(handed)
	}
}

// ofSources is the path that leads to every value that an expression can have, or nil.
func (search *stepSearch) ofSources(sources *handedParts) *structuralPath {
	if sources == nil || sources.unknown != nil {
		return nil
	}

	outer := *search
	search.isInBranch, search.isInList = outer.isInBranch || sources.isChoice, outer.isInList || sources.isList
	search.isSpread = outer.isSpread && !sources.isList

	defer func() { *search = outer }()

	parts := slices.DeleteFunc(slices.Clone(sources.all), func(part handedPart) bool {
		return part.kind == handsNothing
	})

	if sources.isChoice {
		return search.orNothing(joined(parts, search.ofSource, (*structuralPath).or), sources)
	}

	path := joined(parts, search.ofSource, (*structuralPath).and).ofSomething()
	if sources.holdsNothing() {
		return path.besideNothing()
	}

	return path
}

// ofSomething is nil for the path to no value at all.
func (path *structuralPath) ofSomething() *structuralPath {
	if path == nil || path.root == nil && path.held == nil {
		return nil
	}

	return path
}

// holdsNothing reports whether a new list has an element without parts.
func (sources *handedParts) holdsNothing() bool {
	return sources.isList && slices.ContainsFunc(sources.all, func(part handedPart) bool {
		return part.kind == handsNothing
	})
}

// besideNothing is the path to parts that stand in a list beside undefined, null or an empty list. Such
// an element is lower than an object, but not than another one like it.
func (path *structuralPath) besideNothing() *structuralPath {
	if path != nil {
		path.isLower = path.isLower && path.isRead
	}

	return path
}

// joined is the path to several values, or nil when one of them has none.
func joined[Value any](
	values []Value, pathOf func(Value) *structuralPath, join func(path, other *structuralPath) *structuralPath,
) *structuralPath {
	var path *structuralPath

	for index, value := range values {
		other := pathOf(value)
		if index > settings.FirstElement {
			other = join(path, other)
		}

		if other == nil {
			return nil
		}

		path = other
	}

	return path
}

// ofSource is the path to one of the values.
func (search *stepSearch) ofSource(source handedPart) *structuralPath {
	if source.kind == handsResults || source.kind == handsSpreadResults {
		return search.ofResults(source)
	}

	path := search.of(source.value)
	if path == nil {
		return nil
	}

	switch {
	case source.kind == handsField:
		return search.withField(path, source.name, source.isCertain)
	case source.kind == handsElements && source.place != nil:
		return path.passing(source.place)
	default:
		return path
	}
}

// ofResults is the path to what a callback gives for the elements of a list. The parameter stands
// for the element there, also in a callback that the call graph has as a code of its own: the
// search follows the values and not the calls.
func (search *stepSearch) ofResults(source handedPart) *structuralPath {
	callback := source.value
	if !search.found.givesResultsAtOnce(callback) || slices.Contains(search.followed, callback) {
		return nil
	}

	outer := *search
	search.followed, search.isInList = append(slices.Clone(outer.followed), callback), true
	search.isSpread = source.kind == handsSpreadResults && !outer.isInList

	defer func() { *search = outer }()

	results := slices.DeleteFunc(slices.Clone(resultsIn(callback)), search.addsNothing)
	withParts := slices.DeleteFunc(slices.Clone(results), search.found.hasNoParts)

	path := joined(withParts, search.of, (*structuralPath).or)
	if path == nil {
		return nil
	}

	path.isRead = false
	path.isLower = path.isLower && (len(withParts) == len(results) ||
		search.isHigherThanNothing(path.root, withOuter(callback).Parent))

	return search.byCallback(path, callback).behind(callback)
}

// byCallback is the path to what a method gives with the results of a callback.
func (search *stepSearch) byCallback(path *structuralPath, callback *shimast.Node) *structuralPath {
	// The callback does not run for an empty list, which is no higher than another empty one.
	path.isLower = path.isLower && (search.isFilled || path.root == nil || !search.mayBeList(path.root))

	if !slices.ContainsFunc(path.through, func(variable *shimast.Node) bool { return variable.Parent == callback }) {
		// Every element gives the same part.
		path.times = settings.EmptyLength
	}

	return path
}

// addsNothing reports whether a result of a callback adds no element to a list.
func (search *stepSearch) addsNothing(result *shimast.Node) bool {
	return search.isSpread && skipOuter(result).Kind == shimast.KindArrayLiteralExpression &&
		search.found.hasNoParts(result)
}

// isHigherThanNothing reports whether a root is an object when a call runs, and so higher than a list
// that holds only undefined, null or empty lists. A list can be one of these itself.
func (search *stepSearch) isHigherThanNothing(root *shimast.Symbol, call *shimast.Node) bool {
	return !search.mayBeList(root) && search.found.isObjectAt(search.namingRoot(root, call, call))
}

func (search *stepSearch) mayBeList(root *shimast.Symbol) bool {
	if root == nil {
		return true
	}

	analyzer := search.found.analyzer

	return analyzer.mayHoldList(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, root))
}

// givesResultsAtOnce reports whether the results of a function are those of its return statements.
func (*structures) givesResultsAtOnce(function *shimast.Node) bool {
	return isCode(function) && !isClass(function) && !leavesStack(function) && function.Body() != nil
}

// resultsIn are the expressions whose values a function gives back.
func resultsIn(function *shimast.Node) []*shimast.Node {
	if function.Body().Kind != shimast.KindBlock {
		return []*shimast.Node{function.Body()}
	}

	return returnedBy(function)
}

// orNothing is the path to a part or to a value without parts that a condition can choose in its
// place: undefined and null are lower than every object, and an empty list is lower than every
// object that is no empty list itself. Null in the place of null goes no step down.
func (search *stepSearch) orNothing(path *structuralPath, sources *handedParts) *structuralPath {
	index := slices.IndexFunc(sources.all, func(source handedPart) bool { return source.kind == handsNothing })
	if path == nil || index < settings.FirstElement {
		return path
	}

	part := sources.all[len(sources.all)-singleMember-index].value
	isHigher := search.isHigherThan(sources.all[index].value, path.root, sources.condition, part)

	return &structuralPath{
		root: path.root, names: path.names, isLower: path.isLower && (path.isRead || isHigher), isRead: path.isRead,
		through: path.through, times: path.times, held: path.held,
	}
}

// isHigherThan reports whether a root is higher than a value without parts that a condition chooses in
// the place of a part.
func (search *stepSearch) isHigherThan(
	nothing *shimast.Node, root *shimast.Symbol, condition, part *shimast.Node,
) bool {
	isEmpty := skipOuter(nothing).Kind == shimast.KindArrayLiteralExpression
	if (isEmpty || search.isInList) && search.mayBeList(root) {
		return isEmpty && (search.isSpread || !search.isInList) && search.isFilled
	}

	return search.found.isObjectAt(search.namingRoot(root, condition, part))
}

// isObjectAt reports whether a variable holds an object at a place: neither undefined nor null, nor
// a value such as false, which && gives again.
func (found *structures) isObjectAt(place *shimast.Node) bool {
	return !found.analyzer.trustOf(place).absent && !slices.ContainsFunc(
		found.analyzer.unionParts(found.analyzer.checker.GetTypeAtLocation(place)), isPrimitiveType)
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

// and is the path to two values that are given together.
func (path *structuralPath) and(other *structuralPath) *structuralPath {
	both := path.or(other)
	if both == nil {
		return nil
	}

	both.isRead = path.isRead || other.isRead

	switch {
	case path.held != nil && other.held != nil:
		both.times = settings.EmptyLength
	case both.times == settings.EmptyLength || path.root == nil || other.root == nil:
	default:
		both.times = path.times + other.times
	}

	return both
}

// or is the path to two values of which one is given.
func (path *structuralPath) or(other *structuralPath) *structuralPath {
	if other == nil || areApart(path.root, other.root) || areApart(path.held, other.held) {
		return nil
	}

	if path.root == nil {
		path, other = other, path
	}

	either := &structuralPath{
		root: path.root, held: cmp.Or(path.held, other.held),
		names: withNames(path.names, other.names...), times: max(path.times, other.times),
		isLower: path.isLower && other.isLower, isRead: path.isRead && other.isRead,
		through: slices.DeleteFunc(slices.Clone(path.through), func(variable *shimast.Node) bool {
			return other.root != nil && !slices.Contains(other.through, variable)
		}),
	}

	if min(path.times, other.times) == settings.EmptyLength {
		either.times = settings.EmptyLength
	}

	return either
}

// areApart reports whether two paths begin at different things.
func areApart[Thing any](one, other *Thing) bool { return one != other && one != nil && other != nil }

// ofName is the path to the value of a variable that never changes.
func (search *stepSearch) ofName(symbol *shimast.Symbol) *structuralPath {
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	if search.isRoot(symbol) {
		return &structuralPath{
			root: symbol, names: nil, isLower: false, isRead: false, through: nil, times: singleArgument, held: nil,
		}
	}

	declaration := symbol.ValueDeclaration()
	if search.home != nil && !isInside(declaration, search.home) {
		return nil
	}

	switch {
	case search.found.holdsList(symbol):
		return search.ofList(symbol, func() *structuralPath { return search.ofDeclaration(declaration) })
	case search.found.getsOtherValues(symbol):
		return nil
	default:
		return search.ofConstant(declaration)
	}
}

// ofConstant is the path to the value of a variable that has only the one of its declaration.
func (search *stepSearch) ofConstant(declaration *shimast.Node) *structuralPath {
	// The constant has its value before the condition is asked.
	outer := search.isInBranch
	search.isInBranch = false

	defer func() { search.isInBranch = outer }()

	return search.ofDeclaration(declaration)
}

// ofDeclaration is the path to the value that a variable gets where it is declared, or that its
// pattern takes apart. A variable of var is there before its declaration, with the value of an
// earlier round of a loop.
func (search *stepSearch) ofDeclaration(declaration *shimast.Node) *structuralPath {
	switch {
	case declaration.Kind == shimast.KindParameter:
		return search.ofCallbackParameter(declaration)
	case declaration.Kind == shimast.KindVariableDeclaration && !isBlockVariable(declaration),
		slices.Contains(search.followed, declaration):
		return nil
	default:
	}

	outer := search.followed
	search.followed = append(slices.Clone(outer), declaration)

	defer func() { search.followed = outer }()

	return search.ofSources(search.found.handedOfDeclaration(declaration))
}

// isBlockVariable reports whether a variable is declared with let, const or using.
func isBlockVariable(declaration *shimast.Node) bool {
	return declaration.Parent.Flags&shimast.NodeFlagsBlockScoped != noFlags
}

// getsOtherValues reports whether a variable gets a value after its declaration. A variable
// of var can have a second declaration with a value.
func (found *structures) getsOtherValues(symbol *shimast.Symbol) bool {
	return len(symbol.Declarations()) != singleDeclaration || found.analyzer.isAssignedAnywhere(symbol)
}

// isPlainArray reports whether an expression has the type of an array, and the program
// gives no array another way to read its elements.
func (found *structures) isPlainArray(list *shimast.Node) bool {
	current := found.analyzer.presentType(skipOuter(list))

	return found.analyzer.isAlwaysList(current) && found.analyzer.replacedOperationOf(list) == ""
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

// ofCallbackParameter is the path to the parameter of a callback that stands for an
// element.
func (search *stepSearch) ofCallbackParameter(parameter *shimast.Node) *structuralPath {
	callback := parameter.Parent
	if !search.isPassed(callback) || takesOtherValues(parameter) {
		return nil
	}

	call := withOuter(callback).Parent

	given := search.found.callbackCall(call)
	if given == nil || skipOuter(given.callback) != callback {
		return nil
	}

	switch position := slices.Index(parametersOf(callback), parameter); {
	case position == given.position && search.found.keepsOwnList(call, given.list):
		return search.of(given.list).passing(parameter)
	case position < given.position && slices.Contains(search.followed, callback):
		// The first parameter of the callback of reduce has the start value or an earlier result.
		return whatItHeld(callback)
	default:
		return nil
	}
}

// isPassed reports whether the elements that a callback gets are followed.
func (search *stepSearch) isPassed(callback *shimast.Node) bool {
	return isFunctionExpression(callback) && (search.passes(callback) || slices.Contains(search.followed, callback))
}

// takesOtherValues reports whether a parameter can have another value than the argument in its place.
func takesOtherValues(parameter *shimast.Node) bool {
	return parameter.Initializer() != nil || parameter.AsParameterDeclaration().DotDotDotToken != nil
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

	if found.makesListWith(call, callee) {
		return &callbackCall{
			list: call.Arguments()[settings.FirstArgument], callback: call.Arguments()[settings.SecondArgument],
			position: settings.FirstArgument,
		}
	}

	position := elementPosition(callee.Name().Text(), call.Arguments())
	if position < settings.FirstArgument || !found.isPlainArray(callee.Expression()) {
		return nil
	}

	return &callbackCall{
		list: callee.Expression(), callback: call.Arguments()[settings.FirstArgument], position: position,
	}
}

// makesListWith reports whether a call is Array.from(list, function).
func (found *structures) makesListWith(call, callee *shimast.Node) bool {
	return callee.Name().Text() == fromMethod && len(call.Arguments()) == elementAndIndex &&
		!slices.ContainsFunc(call.Arguments(), isSpread) && found.isLibraryObject(callee.Expression(), arrayTypeName) &&
		found.isPlainArray(call.Arguments()[settings.FirstArgument])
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

// readsElement reports whether an access has a number for its key.
func (analyzer *Analyzer) readsElement(access *shimast.Node) bool {
	return access.Kind == shimast.KindElementAccessExpression &&
		analyzer.isNumberType(access.AsElementAccessExpression().ArgumentExpression)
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
	times := path.times
	if path.held != nil {
		// The part of what a list held can stand beside it.
		times = settings.EmptyLength
	}

	return &structuralPath{
		root: path.root, names: withNames(path.names, name), isLower: path.isLower || isLower, through: path.through,
		times: times, held: path.held,
		isRead: path.isRead || isLower && !search.isInBranch,
	}
}
