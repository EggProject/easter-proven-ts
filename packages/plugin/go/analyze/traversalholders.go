package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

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
	changing := slices.Concat(growingMethods(), shrinkingMethods(), sameArrayMethods())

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
			name := accessedName(parent)

			return parent.Expression() == node && analyzer.useOfMember(parent) == readsValue &&
				(callOf(parent) == nil || !slices.Contains(changing, name.Text()))
		case shimast.KindCallExpression, shimast.KindNewExpression:
			return parent.Expression() != node && analyzer.callsStandardLibrary(parent) &&
				analyzer.newMentionSearch().useOfArgument(parent, node) == readsValue
		default:
			return false
		}
	})
}

// holdsAlone reports whether nothing but a constant of a function holds its
// value while the function waits: no function captured it, and no code got it
// that can keep it.
func (analyzer *Analyzer) holdsAlone(symbol *shimast.Symbol) bool {
	home := enclosingFunction(symbol.ValueDeclaration())
	search := analyzer.newMentionSearch()

	return home != nil && analyzer.everyUse(symbol, func(mention *shimast.Node) bool {
		return search.useOf(mention) != sharesValue && enclosingFunction(mention) == home
	})
}

// everyUse reports whether a condition holds for every mention of a variable in
// the project.
func (analyzer *Analyzer) everyUse(symbol *shimast.Symbol, accepts func(mention *shimast.Node) bool) bool {
	accepted := true

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if node.Kind == shimast.KindIdentifier && node.Text() == symbol.Name() && analyzer.namesVariable(node, symbol) {
			accepted = accepts(node)
		}

		if accepted {
			node.ForEachChild(visit)
		}

		return !accepted
	}

	for _, file := range analyzer.program.SourceFiles() {
		if !analyzer.isProjectFile(file) || !analyzer.canMention(file, symbol) {
			continue
		}

		if file.AsNode().ForEachChild(visit); !accepted {
			return false
		}
	}

	return true
}

// canMention reports whether a file can name a variable: the file of its
// declaration, and every other one for a variable of a module that is exported.
func (*Analyzer) canMention(file *shimast.SourceFile, symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()

	return sourceFileOf(declaration) == file || enclosingFunction(declaration) == nil
}

// namesVariable reports whether an identifier names a variable, also through an
// import, a shorthand property or an export.
func (analyzer *Analyzer) namesVariable(identifier *shimast.Node, symbol *shimast.Symbol) bool {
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

	switch parent.Kind {
	case shimast.KindVariableDeclaration:
		if parent.Name() == node {
			return readsValue
		}
	case shimast.KindImportSpecifier, shimast.KindImportClause, shimast.KindExportSpecifier,
		shimast.KindForOfStatement, shimast.KindTypeOfExpression, shimast.KindExpressionStatement,
		shimast.KindIfStatement:
		return readsValue
	case shimast.KindSpreadElement:
		if !isAssignmentTarget(parent.Parent) {
			return readsValue
		}
	case shimast.KindReturnStatement:
		return returnsValue
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		if parent.Expression() == node {
			return search.analyzer.useOfMember(parent)
		}
	case shimast.KindCallExpression, shimast.KindNewExpression:
		if parent.Expression() != node {
			return search.useOfArgument(parent, node)
		}
	default:
	}

	return sharesValue
}

// useOfMember is what an access of a member does with the value.
func (analyzer *Analyzer) useOfMember(access *shimast.Node) mentionUse {
	if isWriteTarget(access) {
		return growsValue
	}

	call := callOf(access)
	name := accessedName(access)

	switch {
	case call == nil:
		return readsValue
	case name == nil || !analyzer.isGlobalLibrary(name):
		return sharesValue
	case slices.Contains(growingMethods(), name.Text()):
		// add and set return the value itself.
		if withOuter(call).Parent.Kind == shimast.KindExpressionStatement {
			return growsValue
		}

		return sharesValue
	case slices.Contains([]string{sortMethod, reverseMethod, fillMethod, copyWithinMethod, valueOfMember}, name.Text()) &&
		withOuter(call).Parent.Kind != shimast.KindExpressionStatement:
		return sharesValue
	}

	if slices.ContainsFunc(call.Arguments(), func(argument *shimast.Node) bool {
		argument = skipOuter(argument)

		return isFunctionExpression(argument) && getsReceiver(argument) ||
			!isFunctionExpression(argument) && analyzer.mayBeFunction(argument)
	}) {
		return sharesValue
	}

	return readsValue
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
	if position < 0 || position >= len(function.Parameters()) {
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

	if call.Kind == shimast.KindNewExpression {
		if analyzer.isGlobalLibrary(callee) &&
			slices.Contains(append(typedArrayNames(), setTypeName, mapTypeName), callee.Text()) {
			return readsValue
		}

		return sharesValue
	}

	if function := analyzer.calledFunction(call, callee); function != nil {
		switch {
		case search.onlyReads(function, slices.Index(call.Arguments(), argument)):
			return readsValue
		case isPlainFunction(function):
			return lendsValue
		default:
			return sharesValue
		}
	}

	if name := accessedName(callee); name != nil && analyzer.callsStandardLibrary(call) &&
		slices.Contains(readingFunctions(), name.Text()) {
		return readsValue
	}

	return sharesValue
}

// isAssignedAnywhere reports whether code assigns a variable after its
// declaration.
func (analyzer *Analyzer) isAssignedAnywhere(symbol *shimast.Symbol) bool {
	return !analyzer.everyUse(symbol, func(mention *shimast.Node) bool {
		return mention.Parent.Name() == mention && len(symbol.Declarations()) == singleDeclaration ||
			!isWriteTarget(mention)
	})
}

// presentKeys are the variables of a for...of or of a callback that hold a key
// of the value that is read, and that nothing assigns: values is the kind of the
// view, such as "entries".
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
	viewed, view := analyzer.viewOf(statement.Expression)
	kind := analyzer.checker.GetTypeAtLocation(viewed)
	isMapOrList := analyzer.collectionOf(kind) == listCollection ||
		analyzer.collectionOf(kind) == keyedCollection &&
			slices.Contains([]string{mapTypeName, readonlyMapTypeName}, kind.Symbol().Name())

	switch {
	case analyzer.collectionOf(kind) == noCollection:
		return nil
	case name.Kind == shimast.KindIdentifier && (view == keysMethod || !isMapOrList && view == ""):
		return []*shimast.Node{name}
	case name.Kind == shimast.KindArrayBindingPattern && isMapOrList &&
		(view == entriesMethod) == (analyzer.collectionOf(kind) == listCollection):
		elements := name.AsBindingPattern().Elements.Nodes
		if len(elements) == settings.EmptyLength ||
			elements[settings.FirstElement].Kind != shimast.KindBindingElement ||
			elements[settings.FirstElement].AsBindingElement().DotDotDotToken != nil {
			return nil
		}

		return []*shimast.Node{elements[settings.FirstElement].Name()}
	default:
		return nil
	}
}

// viewOf is the array, the Set or the Map whose elements an expression gives,
// and the method that does it, such as "entries", or the expression itself.
func (analyzer *Analyzer) viewOf(expression *shimast.Node) (*shimast.Node, string) {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindCallExpression || len(expression.Arguments()) != settings.EmptyLength ||
		!analyzer.callsStandardLibrary(expression) {
		return expression, ""
	}

	callee := skipOuter(expression.Expression())
	name := accessedName(callee)

	if name == nil && analyzer.isIteratorAccess(callee) {
		return callee.Expression(), ""
	}

	if name == nil || !slices.Contains([]string{keysMethod, valuesMethod, entriesMethod}, name.Text()) {
		return expression, ""
	}

	return callee.Expression(), name.Text()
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
