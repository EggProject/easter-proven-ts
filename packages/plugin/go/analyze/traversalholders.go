package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// use says what a mention of a variable does with the array, the Set or the Map
// that it holds.
type use int

const (
	// readsValue neither changes the value nor gives it away.
	readsValue use = iota
	// growsValue adds an element.
	growsValue
	// lendsValue gives the value to a function that ends before the code goes on.
	lendsValue
	// returnsValue gives the value to the caller, when the function ends.
	returnsValue
	// sharesValue lets code hold the value that the search does not see.
	sharesValue
)

// neverGrows reports whether no code of the project adds an element to the value
// of a constant after it was made.
func (analyzer *Analyzer) neverGrows(symbol *shimast.Symbol) bool {
	return analyzer.everyUse(symbol, func(mention *shimast.Node) bool {
		return analyzer.useOf(mention) == readsValue
	})
}

// isOnlyHolder reports whether nothing but a constant of a function holds its
// value while the function waits: no function captured it, and no code got it
// that can keep it.
func (analyzer *Analyzer) isOnlyHolder(symbol *shimast.Symbol) bool {
	home := enclosingFunction(symbol.ValueDeclaration())

	return home != nil && analyzer.everyUse(symbol, func(mention *shimast.Node) bool {
		return analyzer.useOf(mention) != sharesValue && enclosingFunction(mention) == home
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
func (analyzer *Analyzer) useOf(mention *shimast.Node) use {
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
			return analyzer.useOfMember(parent)
		}
	case shimast.KindCallExpression, shimast.KindNewExpression:
		if parent.Expression() != node {
			return analyzer.useOfArgument(parent)
		}
	default:
	}

	return sharesValue
}

// useOfMember is what an access of a member does with the value.
func (analyzer *Analyzer) useOfMember(access *shimast.Node) use {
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
	case slices.Contains([]string{"sort", "reverse", fillMethod, "copyWithin", "valueOf"}, name.Text()) &&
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

// useOfArgument is what a call or a new does with a value that it gets.
func (analyzer *Analyzer) useOfArgument(call *shimast.Node) use {
	callee := skipOuter(call.Expression())

	if call.Kind == shimast.KindNewExpression {
		if analyzer.isGlobalLibrary(callee) && slices.Contains(append(typedArrayNames(), "Set", "Map"), callee.Text()) {
			return readsValue
		}

		return sharesValue
	}

	if function := analyzer.calledFunction(call, callee); function != nil && isPlainFunction(function) {
		return lendsValue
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
// the iterable: the element of a Set, and the first part of an entry.
func (analyzer *Analyzer) keysOfLoop(loop *shimast.Node) []*shimast.Node {
	statement := loop.AsForInOrOfStatement()
	if statement.Initializer.Kind != shimast.KindVariableDeclarationList {
		return nil
	}

	name := statement.Initializer.AsVariableDeclarationList().Declarations.Nodes[settings.FirstElement].Name()
	viewed, view := analyzer.viewOf(statement.Expression)
	kind := analyzer.checker.GetTypeAtLocation(viewed)
	isMapOrList := analyzer.collectionOf(kind) == listCollection ||
		analyzer.collectionOf(kind) == keyedCollection && slices.Contains([]string{"Map", "ReadonlyMap"}, kind.Symbol().Name())

	switch {
	case name.Kind == shimast.KindIdentifier && (view == "keys" || !isMapOrList && view != "entries"):
		return []*shimast.Node{name}
	case name.Kind == shimast.KindArrayBindingPattern &&
		(view == "entries" || isMapOrList && view == "" && analyzer.collectionOf(kind) != listCollection):
		elements := name.AsBindingPattern().Elements.Nodes
		if len(elements) == settings.EmptyLength || elements[settings.FirstElement].Kind != shimast.KindBindingElement ||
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

	if name == nil || !slices.Contains([]string{"keys", "values", "entries"}, name.Text()) {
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
