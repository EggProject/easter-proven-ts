package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// mentionUse says what a mention of a variable does with the array, the Set or the Map
// that it holds.
type mentionUse int

const (
	// readsValue neither changes the value nor gives it away.
	readsValue mentionUse = iota
	// growsValue adds an element.
	growsValue
	// lendsValue gives the value to a function that ends before the code goes on.
	lendsValue
	// returnsValue gives the value to the caller, when the function ends.
	returnsValue
	// sharesValue lets code hold the value that the search does not see.
	sharesValue
)

// mentionSearch looks at every mention of a variable. A function that gets the
// value and only reads it is no further holder, also a generator that keeps it
// until its last step; parameters says what the functions do with the ones whose mentions were
// looked at, and that they only read the ones whose mentions are being looked at.
type mentionSearch struct {
	analyzer   *Analyzer
	parameters map[*shimast.Symbol]mentionUse
}

// newMentionSearch is a search that has not looked at a parameter yet.
func (analyzer *Analyzer) newMentionSearch() *mentionSearch {
	return &mentionSearch{analyzer: analyzer, parameters: map[*shimast.Symbol]mentionUse{}}
}

// neverGrows reports whether no code of the project adds an element to the value
// of a constant after it was made.
func (analyzer *Analyzer) neverGrows(symbol *shimast.Symbol) bool {
	search := analyzer.newMentionSearch()

	return analyzer.everyMention(symbol, func(mention *shimast.Node) bool {
		return search.useOf(mention) == readsValue
	})
}

// holdsAlone reports whether nothing but a constant of a function holds its
// value while the function waits: no function captured it, and no code got it
// that can keep it.
func (analyzer *Analyzer) holdsAlone(symbol *shimast.Symbol) bool {
	home := outerFunction(symbol.ValueDeclaration())
	search := analyzer.newMentionSearch()

	return home != nil && analyzer.everyMention(symbol, func(mention *shimast.Node) bool {
		return search.useOf(mention) != sharesValue && outerFunction(mention) == home
	})
}

// everyMention reports whether a condition holds for every mention of a variable in
// the project, under each of its names. It holds for no variable that code can reach
// through the object of its module or namespace: such code names nothing.
func (analyzer *Analyzer) everyMention(symbol *shimast.Symbol, accepts func(mention *shimast.Node) bool) bool {
	places, isKnown := analyzer.placesNaming(symbol)

	return isKnown && all(places, accepts)
}

// useOf is what a mention of a variable does with its value.
func (search *mentionSearch) useOf(mention *shimast.Node) mentionUse {
	node := withOuter(mention)
	parent := node.Parent

	switch {
	case onlyReadsOperand(parent, node), search.analyzer.asksForClass(parent):
		return readsValue
	case parent.Kind == shimast.KindReturnStatement:
		return returnsValue
	case isMemberRead(parent) && parent.Expression() == node:
		return search.analyzer.useOfMember(parent)
	case (parent.Kind == shimast.KindCallExpression || parent.Kind == shimast.KindNewExpression) &&
		parent.Expression() != node:
		return search.useOfArgument(parent, node)
	default:
		return sharesValue
	}
}

// onlyReadsOperand reports whether a node reads the value of the variable that
// stands directly in it, whatever the value is.
func onlyReadsOperand(parent, node *shimast.Node) bool {
	switch parent.Kind {
	case shimast.KindVariableDeclaration, shimast.KindParameter:
		return parent.Name() == node
	case shimast.KindBindingElement:
		return isRestOfList(parent) && parent.Name() == node
	case shimast.KindImportSpecifier, shimast.KindImportClause, shimast.KindExportSpecifier,
		shimast.KindForOfStatement, shimast.KindTypeOfExpression, shimast.KindExpressionStatement,
		shimast.KindIfStatement, shimast.KindWhileStatement, shimast.KindDoStatement, shimast.KindForStatement,
		shimast.KindSwitchStatement, shimast.KindVoidExpression, shimast.KindTypeQuery:
		return true
	case shimast.KindPrefixUnaryExpression:
		return parent.AsPrefixUnaryExpression().Operator == shimast.KindExclamationToken
	case shimast.KindConditionalExpression:
		return parent.AsConditionalExpression().Condition == node
	case shimast.KindBinaryExpression:
		return comparesIdentity(parent.AsBinaryExpression().OperatorToken.Kind)
	case shimast.KindSpreadElement:
		return !isAssignmentTarget(parent.Parent)
	default:
		return false
	}
}

// asksForClass reports whether an expression is an instanceof with a class of the library: one of
// the program can have a method that gets the value
// (https://tc39.es/ecma262/multipage/ecmascript-language-expressions.html#sec-instanceofoperator).
func (analyzer *Analyzer) asksForClass(expression *shimast.Node) bool {
	if expression.Kind != shimast.KindBinaryExpression {
		return false
	}

	asked := expression.AsBinaryExpression()

	return asked.OperatorToken.Kind == shimast.KindInstanceOfKeyword &&
		skipOuter(asked.Right).Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(skipOuter(asked.Right))
}

// comparesIdentity reports whether an operator compares two values and runs no code for it, as ==
// does when it converts an object.
func comparesIdentity(operator shimast.Kind) bool {
	return operator == shimast.KindEqualsEqualsEqualsToken || operator == shimast.KindExclamationEqualsEqualsToken
}

// useOfMember is what an access of a member does with the value.
func (analyzer *Analyzer) useOfMember(access *shimast.Node) mentionUse {
	if isWriteTarget(access) {
		return growsValue
	}

	call := callOf(access)
	if call == nil {
		return readsValue
	}

	name := accessedName(access)
	if name == nil || !analyzer.isGlobalLibrary(name) {
		return sharesValue
	}

	isDropped := withOuter(call).Parent.Kind == shimast.KindExpressionStatement

	switch {
	case isDropped && slices.Contains(growingMethods(), name.Text()):
		return growsValue
	case !isDropped && slices.Contains(methodsThatShareTheirObject(), name.Text()),
		slices.ContainsFunc(valuesGiven(call), analyzer.canKeepReceiver):
		return sharesValue
	default:
		return readsValue
	}
}

// methodsThatShareTheirObject are the methods whose result can be the object itself:
// the ones that make a value larger, of which add and set return it, and the ones that
// change the order of a list.
func methodsThatShareTheirObject() []string {
	return append(growingMethods(), sortMethod, reverseMethod, fillMethod, copyWithinMethod, valueOfMember)
}

// canKeepReceiver reports whether an argument of a method can be a function that gets
// the object of the method.
func (analyzer *Analyzer) canKeepReceiver(argument *shimast.Node) bool {
	argument = skipOuter(argument)
	if isFunctionExpression(argument) {
		return getsReceiver(argument)
	}

	return analyzer.mayBeFunction(argument)
}

// getsReceiver reports whether a callback can read the value whose elements it
// gets: every method of an array, a Set or a Map gives it after the element and
// its key, reduce after three arguments.
func getsReceiver(callback *shimast.Node) bool {
	const argumentsBeforeReceiver = 2

	return len(callback.Parameters()) > argumentsBeforeReceiver || getsAllArguments(callback)
}

// useOfParameter is what a function does with the value of a parameter: it reads the value,
// changes it until the function ends, or shares it with code that can run later. A parameter
// that is not known can do the last.
func (search *mentionSearch) useOfParameter(parameter *shimast.Node) mentionUse {
	if parameter == nil || parameter.Symbol() == nil || parameter.Name().Kind != shimast.KindIdentifier {
		return sharesValue
	}

	symbol := parameter.Symbol()
	if known, isKnown := search.parameters[symbol]; isKnown {
		return known
	}

	search.parameters[symbol] = readsValue
	search.parameters[symbol] = search.useOfNamed(symbol, parameter)

	return search.parameters[symbol]
}

// useOfNamed is useOfParameter for a parameter with a name.
func (search *mentionSearch) useOfNamed(symbol *shimast.Symbol, parameter *shimast.Node) mentionUse {
	found := readsValue

	isLent := search.analyzer.everyMention(symbol, func(mention *shimast.Node) bool {
		if mention.Parent == parameter {
			return true
		}

		use := search.useOf(mention)
		if use == readsValue {
			return true
		}

		found = lendsValue

		return use < returnsValue && search.analyzer.runsWith(mention, parameter)
	})
	if !isLent {
		return sharesValue
	}

	return found
}

// useOfArgument is what a call or a new does with a value that it gets.
func (search *mentionSearch) useOfArgument(call, argument *shimast.Node) mentionUse {
	analyzer := search.analyzer
	callee := skipOuter(call.Expression())

	if call.Kind == shimast.KindNewExpression || analyzer.calledFunction(call, callee) == nil {
		if analyzer.onlyReadsArgument(call, callee, argument) {
			return readsValue
		}

		return sharesValue
	}

	function := analyzer.calledFunction(call, callee)

	use := search.useOfParameter(analyzer.parameterGiven(call, function, argument))
	if use != readsValue && !isPlainFunction(function) {
		return sharesValue
	}

	return use
}

// onlyReadsArgument reports whether a function or a constructor of the standard
// library reads the elements of an argument and keeps nothing of it.
func (analyzer *Analyzer) onlyReadsArgument(call, callee, argument *shimast.Node) bool {
	position := slices.Index(call.Arguments(), argument)

	if call.Kind == shimast.KindNewExpression {
		return position == settings.FirstArgument && analyzer.copiesElements(callee)
	}

	method := analyzer.standardMethod(call)

	switch {
	case slices.Contains(readingAllArguments(), method):
		return true
	case method == concatMethod:
		// Everything but an array becomes an element of the new one.
		return analyzer.isAlwaysList(analyzer.checker.GetTypeAtLocation(skipOuter(argument)))
	case method == stringifyMethod:
		return position == settings.FirstArgument && !analyzer.hasReplacer(call)
	default:
		return position == settings.FirstArgument && slices.Contains(readingFirstArgument(), method)
	}
}

// copiesElements reports whether a constructor only reads the elements that it gets.
func (analyzer *Analyzer) copiesElements(constructor *shimast.Node) bool {
	return analyzer.isGlobalLibrary(constructor) &&
		slices.Contains(append(typedArrays(), setTypeName, mapTypeName), constructor.Text())
}

// hasReplacer reports whether JSON.stringify can get a function, which then gets the value itself.
func (analyzer *Analyzer) hasReplacer(call *shimast.Node) bool {
	return slices.ContainsFunc(call.Arguments()[singleArgument:], func(other *shimast.Node) bool {
		return other.Kind == shimast.KindSpreadElement || analyzer.mayBeFunction(other)
	})
}

// isAssignedAnywhere reports whether code assigns a variable after its
// declaration. A recursion is judged again for every report beside it, so the answer is kept.
func (analyzer *Analyzer) isAssignedAnywhere(symbol *shimast.Symbol) bool {
	assigned, isKnown := analyzer.assigned[symbol]
	if !isKnown {
		assigned = !analyzer.everyMention(symbol, func(mention *shimast.Node) bool {
			return !isWriteTarget(mention) && !assignsAgain(mention, symbol)
		})
		analyzer.assigned[symbol] = assigned
	}

	return assigned || analyzer.isRewritten(symbol)
}

// assignsAgain reports whether a mention is a declaration with var that can give its variable a
// further value: a second one of the same name, or one that a loop runs in each round
// (https://tc39.es/ecma262/#sec-variable-statement).
func assignsAgain(mention *shimast.Node, symbol *shimast.Symbol) bool {
	declaration := mention.Parent
	if declaration.Kind != shimast.KindVariableDeclaration && declaration.Kind != shimast.KindBindingElement ||
		declaration.Name() != mention {
		return false
	}

	return declaration != symbol.ValueDeclaration() || isRepeatedVar(declaration)
}

// isRepeatedVar reports whether a declaration with var stands in a loop.
func isRepeatedVar(declaration *shimast.Node) bool {
	list := declaration.Parent
	for list.Kind != shimast.KindVariableDeclarationList && !shimast.IsFunctionLike(list) {
		list = list.Parent
	}

	if shimast.IsFunctionLike(list) || list.Flags&shimast.NodeFlagsBlockScoped != noFlags {
		return false
	}

	return isInLoop(list.Parent)
}

// isInLoop reports whether a loop of the same function stands around a statement.
func isInLoop(statement *shimast.Node) bool {
	around := statement.Parent
	for around != nil && !shimast.IsFunctionLike(around) && !isLoop(around) {
		around = around.Parent
	}

	return around != nil && isLoop(around)
}

// presentKeys are the variables of a for...of or of a callback that hold a key
// of the value that is read, and that nothing assigns.
func (analyzer *Analyzer) presentKeys(names []*shimast.Node) map[*shimast.Symbol]bool {
	present := map[*shimast.Symbol]bool{}

	for _, name := range names {
		if name == nil || name.Kind != shimast.KindIdentifier {
			continue
		}

		if symbol := analyzer.checker.GetSymbolAtLocation(name); symbol != nil && !analyzer.isAssignedAnywhere(symbol) {
			present[symbol] = true
		}
	}

	return present
}

// keysOfLoop are the names in the variable of a for...of that stand for a key of
// the iterable. Behind a method that gives values the elements can be other values.
func (analyzer *Analyzer) keysOfLoop(loop *shimast.Node) []*shimast.Node {
	statement := loop.AsForInOrOfStatement()
	if statement.Initializer.Kind != shimast.KindVariableDeclarationList {
		return nil
	}

	name := statement.Initializer.AsVariableDeclarationList().Declarations.Nodes[settings.FirstElement].Name()
	view := analyzer.elementView(statement.Expression)

	switch place := analyzer.keyPlaceOf(analyzer.checker.GetTypeAtLocation(view.viewed), view.method); place {
	case elementIsKey:
		return []*shimast.Node{name}
	case firstPartIsKey, bothPartsAreKeys:
		if place == bothPartsAreKeys {
			return entryNames(name, entryParts)
		}

		return entryNames(name, singleMember)
	default:
		return nil
	}
}

// keyPlace says where the key of a collection stands in what a traversal of it gives.
type keyPlace int

const (
	noKey keyPlace = iota
	elementIsKey
	firstPartIsKey
	secondPartIsKey
	bothPartsAreKeys
)

// keyPlaceOf is the place of the key in the elements that a method of a collection gives; the
// method "" is the traversal of the collection itself
// (https://tc39.es/ecma262/multipage/keyed-collections.html).
func (analyzer *Analyzer) keyPlaceOf(current *shimchecker.Type, method string) keyPlace {
	places := map[string]map[string]keyPlace{
		arrayTypeName: {keysMethod: elementIsKey, entriesMethod: firstPartIsKey},
		setTypeName: {
			"": elementIsKey, keysMethod: elementIsKey, valuesMethod: elementIsKey,
			entriesMethod: bothPartsAreKeys, forEachMethod: bothPartsAreKeys,
		},
		mapTypeName: {
			"": firstPartIsKey, keysMethod: elementIsKey, entriesMethod: firstPartIsKey, forEachMethod: secondPartIsKey,
		},
	}

	names := analyzer.collectionNames(current)
	if len(names) != singleMember {
		return noKey
	}

	return places[names[settings.FirstElement]][method]
}

// collectionNames are the names Array, Set and Map of the collections that a value of a type can
// be, each once, and "" for every other kind of value.
func (analyzer *Analyzer) collectionNames(current *shimchecker.Type) []string {
	var names []string

	for _, part := range analyzer.constituentsOf(current) {
		name := analyzer.collectionName(part)
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}

	return names
}

// collectionName is collectionNames for a type that is no union.
func (analyzer *Analyzer) collectionName(part *shimchecker.Type) string {
	part = analyzer.collectionPart(part)

	switch analyzer.collectionOf(part) {
	case listCollection:
		return arrayTypeName
	case fixedCollection:
		// A text has no symbol.
		if part.Symbol() == nil {
			return stringTypeName
		}

		return part.Symbol().Name()
	case keyedCollection:
		if slices.Contains([]string{mapTypeName, readonlyMapTypeName}, part.Symbol().Name()) {
			return mapTypeName
		}

		return setTypeName
	default:
		return ""
	}
}

// entryParts is the number of the parts of an entry: its key and its value.
const entryParts = 2

// entryNames are the names of the key in the pattern of an entry, which stands in its first parts.
func entryNames(pattern *shimast.Node, count int) []*shimast.Node {
	if pattern.Kind != shimast.KindArrayBindingPattern {
		return nil
	}

	var names []*shimast.Node

	parts := pattern.AsBindingPattern().Elements.Nodes

	for _, element := range parts[:min(count, len(parts))] {
		if element.Kind == shimast.KindBindingElement && element.AsBindingElement().DotDotDotToken == nil {
			names = append(names, element.Name())
		}
	}

	return names
}

// elementView is an expression that gives the elements of a value.
type elementView struct {
	// viewed is the array, the Set or the Map whose elements it gives, or the
	// expression itself.
	viewed *shimast.Node
	// method is the method that does it, such as "entries", or "".
	method string
}

// viewOf is the array, the Set or the Map whose elements an expression gives, or the
// expression itself, and whether it is another one.
func (analyzer *Analyzer) viewOf(expression *shimast.Node) (*shimast.Node, bool) {
	view := analyzer.elementView(expression)

	return view.viewed, view.viewed != skipOuter(expression)
}

func (analyzer *Analyzer) elementView(expression *shimast.Node) elementView {
	expression = skipOuter(expression)
	itself := elementView{viewed: expression, method: ""}

	if expression.Kind != shimast.KindCallExpression || len(expression.Arguments()) != settings.EmptyLength ||
		!analyzer.callsStandardLibrary(expression) {
		return itself
	}

	callee := skipOuter(expression.Expression())
	name := accessedName(callee)

	switch {
	case name == nil && analyzer.isIteratorAccess(callee):
		return elementView{viewed: callee.Expression(), method: ""}
	case name != nil && slices.Contains([]string{keysMethod, valuesMethod, entriesMethod}, name.Text()):
		return elementView{viewed: callee.Expression(), method: name.Text()}
	default:
		return itself
	}
}

// isIteratorAccess reports whether a node is value[Symbol.iterator].
func (analyzer *Analyzer) isIteratorAccess(node *shimast.Node) bool {
	return node.Kind == shimast.KindElementAccessExpression &&
		analyzer.isIteratorName(node.AsElementAccessExpression().ArgumentExpression)
}

// isIteratorName reports whether an expression is Symbol.iterator.
func (analyzer *Analyzer) isIteratorName(expression *shimast.Node) bool {
	const (
		symbolObject = "Symbol"
		iteratorName = "iterator"
	)

	expression = skipOuter(expression)

	return expression.Kind == shimast.KindPropertyAccessExpression && expression.Name().Text() == iteratorName &&
		skipOuter(expression.Expression()).Kind == shimast.KindIdentifier &&
		skipOuter(expression.Expression()).Text() == symbolObject &&
		analyzer.isGlobalLibrary(skipOuter(expression.Expression()))
}

// readingFirstArgument are the functions of the standard library that read their first
// argument and neither change nor keep it.
func readingFirstArgument() []string {
	return []string{
		fromMethod,
		"fromEntries",
		isArrayMethod,
		keysMethod,
		valuesMethod,
		entriesMethod,
		hasMethod,
		getMethod,
		includesMethod,
		indexOfMethod,
		unionMethod,
		intersectionMethod,
		differenceMethod,
		symmetricDifferenceMethod,
		isSubsetOfMethod,
		isSupersetOfMethod,
		isDisjointFromMethod,
	}
}

// readingAllArguments are the ones that do so with each argument.
func readingAllArguments() []string {
	return []string{"log", "info", "warn", "error", "debug", "max", "min", "is"}
}
