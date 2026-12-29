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
// until its last step; parameters are the ones whose mentions are looked at.
type mentionSearch struct {
	analyzer   *Analyzer
	parameters map[*shimast.Symbol]bool
}

// newMentionSearch is a search that has not looked at a parameter yet.
func (analyzer *Analyzer) newMentionSearch() *mentionSearch {
	return &mentionSearch{analyzer: analyzer, parameters: map[*shimast.Symbol]bool{}}
}

// neverGrows reports whether no code of the project adds an element to the value
// of a constant after it was made.
func (analyzer *Analyzer) neverGrows(symbol *shimast.Symbol) bool {
	search := analyzer.newMentionSearch()

	return analyzer.everyUse(symbol, func(mention *shimast.Node) bool { return search.useOf(mention) == readsValue })
}

// neverChanges reports whether every mention of a constant in the project only
// reads the elements or the fields of its value.
func (analyzer *Analyzer) neverChanges(symbol *shimast.Symbol) bool {
	return analyzer.everyUse(symbol, func(mention *shimast.Node) bool {
		node := withOuter(mention)

		switch parent := node.Parent; parent.Kind {
		case shimast.KindVariableDeclaration:
			return parent.Name() == node
		case shimast.KindImportSpecifier, shimast.KindExportSpecifier, shimast.KindForOfStatement:
			return true
		case shimast.KindSpreadElement:
			return !isAssignmentTarget(parent.Parent)
		case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
			return parent.Expression() == node && analyzer.onlyReadsMember(parent)
		case shimast.KindCallExpression, shimast.KindNewExpression:
			return parent.Expression() != node && analyzer.callsStandardLibrary(parent) &&
				analyzer.newMentionSearch().useOfArgument(parent, node) == readsValue
		default:
			return false
		}
	})
}

// onlyReadsMember reports whether an access of a member, with the call of it,
// changes nothing.
func (analyzer *Analyzer) onlyReadsMember(access *shimast.Node) bool {
	if analyzer.useOfMember(access) != readsValue {
		return false
	}

	return callOf(access) == nil || !slices.Contains(
		slices.Concat(growingMethods(), shrinkingMethods(), sameArrayMethods()), accessedName(access).Text(),
	)
}

// holdsAlone reports whether nothing but a constant of a function holds its
// value while the function waits: no function captured it, and no code got it
// that can keep it.
func (analyzer *Analyzer) holdsAlone(symbol *shimast.Symbol) bool {
	home := outerFunction(symbol.ValueDeclaration())
	search := analyzer.newMentionSearch()

	return home != nil && analyzer.everyUse(symbol, func(mention *shimast.Node) bool {
		return search.useOf(mention) != sharesValue && outerFunction(mention) == home
	})
}

// everyUse reports whether a condition holds for every mention of a variable in
// the project, under each of its names. It holds for no variable that code can reach
// through the object of its module or namespace: such code names nothing.
func (analyzer *Analyzer) everyUse(symbol *shimast.Symbol, accepts func(mention *shimast.Node) bool) bool {
	if analyzer.moduleNames().given[symbol] {
		return false
	}

	return !slices.ContainsFunc(analyzer.program.SourceFiles(), func(file *shimast.SourceFile) bool {
		return analyzer.isProjectFile(file) && analyzer.canMention(file, symbol) &&
			!analyzer.everyUseIn(file, symbol, accepts)
	})
}

// everyUseIn is everyUse for the mentions in one file.
func (analyzer *Analyzer) everyUseIn(
	file *shimast.SourceFile,
	symbol *shimast.Symbol,
	accepts func(mention *shimast.Node) bool,
) bool {
	accepted := true

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if (node.Kind == shimast.KindIdentifier || isWrittenText(node)) && analyzer.isAnyNameOf(node.Text(), symbol) &&
			analyzer.namesSymbol(node, symbol) {
			accepted = accepts(node)
		}

		if accepted {
			node.ForEachChild(visit)
		}

		return !accepted
	}

	file.AsNode().ForEachChild(visit)

	return accepted
}

// canMention reports whether a file can name a variable: the file of its
// declaration, and every other one for a variable of a module that is exported.
func (*Analyzer) canMention(file *shimast.SourceFile, symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()

	return sourceFileOf(declaration) == file || outerFunction(declaration) == nil
}

// namesSymbol reports whether an identifier names a variable, also through an
// import, a shorthand property or an export.
func (analyzer *Analyzer) namesSymbol(identifier *shimast.Node, symbol *shimast.Symbol) bool {
	if identifier.Parent != nil && identifier.Parent.Kind == shimast.KindShorthandPropertyAssignment {
		return analyzer.checker.GetShorthandAssignmentValueSymbol(identifier.Parent) == symbol
	}

	found := analyzer.checker.GetSymbolAtLocation(identifier)

	return found != nil && analyzer.checker.SkipAlias(found) == symbol
}

// useOf is what a mention of a variable does with its value.
func (search *mentionSearch) useOf(mention *shimast.Node) mentionUse {
	node := withOuter(mention)
	parent := node.Parent

	switch {
	case onlyReadsOperand(parent, node):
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
	case shimast.KindImportSpecifier, shimast.KindImportClause, shimast.KindExportSpecifier,
		shimast.KindForOfStatement, shimast.KindTypeOfExpression, shimast.KindExpressionStatement,
		shimast.KindIfStatement:
		return true
	case shimast.KindSpreadElement:
		return !isAssignmentTarget(parent.Parent)
	default:
		return false
	}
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

// onlyReads reports whether a function neither changes nor keeps the value of its
// parameter.
func (search *mentionSearch) onlyReads(function *shimast.Node, position int) bool {
	if position < settings.FirstArgument || position >= len(function.Parameters()) {
		return false
	}

	parameter := function.Parameters()[position]
	symbol := parameter.Symbol()

	if symbol == nil || parameter.Name().Kind != shimast.KindIdentifier ||
		parameter.AsParameterDeclaration().DotDotDotToken != nil {
		return false
	}

	if search.parameters[symbol] {
		return true
	}

	search.parameters[symbol] = true

	return search.analyzer.everyUse(symbol, func(mention *shimast.Node) bool {
		return mention.Parent == parameter || search.useOf(mention) == readsValue
	})
}

// useOfArgument is what a call or a new does with a value that it gets.
func (search *mentionSearch) useOfArgument(call, argument *shimast.Node) mentionUse {
	analyzer := search.analyzer
	callee := skipOuter(call.Expression())

	if call.Kind == shimast.KindNewExpression || analyzer.calledFunction(call, callee) == nil {
		if analyzer.onlyReadsArguments(call, callee) {
			return readsValue
		}

		return sharesValue
	}

	function := analyzer.calledFunction(call, callee)

	switch {
	case search.onlyReads(function, slices.Index(call.Arguments(), argument)):
		return readsValue
	case isPlainFunction(function):
		return lendsValue
	default:
		return sharesValue
	}
}

// onlyReadsArguments reports whether a function or a constructor of the standard
// library reads the elements of what it gets and keeps nothing of it.
func (analyzer *Analyzer) onlyReadsArguments(call, callee *shimast.Node) bool {
	if call.Kind == shimast.KindNewExpression {
		return analyzer.isGlobalLibrary(callee) &&
			slices.Contains(append(typedArrays(), setTypeName, mapTypeName), callee.Text())
	}

	name := accessedName(callee)

	return name != nil && analyzer.callsStandardLibrary(call) && slices.Contains(keptByFunctions(), name.Text())
}

// isAssignedAnywhere reports whether code assigns a variable after its
// declaration. A recursion is judged again for every report beside it, so the answer is kept.
func (analyzer *Analyzer) isAssignedAnywhere(symbol *shimast.Symbol) bool {
	assigned, isKnown := analyzer.assigned[symbol]
	if !isKnown {
		assigned = !analyzer.everyUse(symbol, func(mention *shimast.Node) bool {
			return mention.Parent.Name() == mention && len(symbol.Declarations()) == singleDeclaration ||
				!isWriteTarget(mention)
		})
		analyzer.assigned[symbol] = assigned
	}

	return assigned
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
// the iterable: the element of a Set, the first part of an entry of a Map, an
// element of keys(), and the index of an entry of an array. Behind every other
// method the elements can be other values.
func (analyzer *Analyzer) keysOfLoop(loop *shimast.Node) []*shimast.Node {
	statement := loop.AsForInOrOfStatement()
	if statement.Initializer.Kind != shimast.KindVariableDeclarationList {
		return nil
	}

	name := statement.Initializer.AsVariableDeclarationList().Declarations.Nodes[settings.FirstElement].Name()
	view := analyzer.elementView(statement.Expression)
	current := analyzer.checker.GetTypeAtLocation(view.viewed)
	kind := analyzer.collectionOf(current)
	hasEntries := kind == listCollection || isMapType(kind, current)
	keyMethods := []string{keysMethod}

	if !hasEntries {
		// A Set gives its elements also without a method.
		keyMethods = append(keyMethods, "")
	}

	switch {
	case kind == noCollection:
		return nil
	case name.Kind == shimast.KindIdentifier && slices.Contains(keyMethods, view.method):
		return []*shimast.Node{name}
	case hasEntries && (view.method == entriesMethod) == (kind == listCollection):
		return firstElementName(name)
	default:
		return nil
	}
}

// isMapType reports whether the type of a collection is that of a Map.
func isMapType(kind collection, current *shimchecker.Type) bool {
	return kind == keyedCollection &&
		slices.Contains([]string{mapTypeName, readonlyMapTypeName}, current.Symbol().Name())
}

// firstElementName is the name of the first element of the pattern of an array, or
// nothing when there is none.
func firstElementName(pattern *shimast.Node) []*shimast.Node {
	if pattern.Kind != shimast.KindArrayBindingPattern {
		return nil
	}

	elements := pattern.AsBindingPattern().Elements.Nodes
	if len(elements) == settings.EmptyLength ||
		elements[settings.FirstElement].Kind != shimast.KindBindingElement ||
		elements[settings.FirstElement].AsBindingElement().DotDotDotToken != nil {
		return nil
	}

	return []*shimast.Node{elements[settings.FirstElement].Name()}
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

// keptByFunctions are the functions of the standard library that read a value
// they get and neither change nor keep it.
func keptByFunctions() []string {
	return []string{
		fromMethod,
		"fromEntries",
		isArrayMethod,
		stringifyMethod,
		"log",
		"info",
		"warn",
		"error",
		"debug",
		keysMethod,
		valuesMethod,
		entriesMethod,
		concatMethod,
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
		"max",
		"min",
		"is",
	}
}
