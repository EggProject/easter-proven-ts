package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// isRunForever reports whether an expression names runForever of the library: an
// imported name, or a property of a namespace import, that leads to the library
// through files that the plugin analyses. The declaration of a value alone does
// not say what runs: an object of the type of the library, a package that
// exports the name again and a declared namespace can hold another function. A
// project can add a declaration to the module of the library, so every one of the
// function has to stand in the library.
func (analyzer *Analyzer) isRunForever(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindIdentifier:
		specifier := analyzer.importOf(expression, shimast.KindImportSpecifier)

		return specifier != nil && analyzer.isDeclaredByLibrary(expression) &&
			analyzer.givesRunForever(analyzer.importedFile(specifier), importedName(specifier), nil)
	case shimast.KindPropertyAccessExpression:
		namespace := analyzer.importOf(skipOuter(expression.Expression()), shimast.KindNamespaceImport)

		return namespace != nil && analyzer.isDeclaredByLibrary(expression.Name()) && analyzer.givesRunForever(
			analyzer.importedFile(namespace), expression.Name().Text(), nil)
	default:
		return false
	}
}

// isDeclaredByLibrary reports whether every declaration of what a name stands for
// stands in the library.
func (analyzer *Analyzer) isDeclaredByLibrary(name *shimast.Node) bool {
	symbol := analyzer.withoutAlias(analyzer.checker.GetSymbolAtLocation(name))

	return symbol != nil && len(symbol.Declarations()) > settings.EmptyLength &&
		!slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
			return !analyzer.isLibraryFile(sourceFileOf(declaration))
		})
}

// callsRunForever reports whether an expression is a call of runForever of the
// library.
func (analyzer *Analyzer) callsRunForever(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	return expression.Kind == shimast.KindCallExpression && analyzer.isRunForever(expression.Expression())
}

// importOf is the part of an import declaration that declares a name, or nil
// when something else declares it.
func (analyzer *Analyzer) importOf(name *shimast.Node, kind shimast.Kind) *shimast.Node {
	if name.Kind != shimast.KindIdentifier {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil || len(symbol.Declarations()) != singleDeclaration ||
		symbol.Declarations()[settings.FirstElement].Kind != kind {
		return nil
	}

	return symbol.Declarations()[settings.FirstElement]
}

// importedName is the name that an import or an export specifier has in the
// module that it names.
func importedName(specifier *shimast.Node) string {
	if specifier.PropertyName() != nil {
		return specifier.PropertyName().Text()
	}

	return specifier.Name().Text()
}

// importedFile is the file that the import declaration around a node names, or
// nil when TypeScript finds none.
func (analyzer *Analyzer) importedFile(node *shimast.Node) *shimast.SourceFile {
	for node != nil && node.Kind != shimast.KindImportDeclaration && node.Kind != shimast.KindExportDeclaration {
		node = node.Parent
	}

	if node == nil || node.ModuleSpecifier() == nil {
		return nil
	}

	return findModule(analyzer.program, sourceFileOf(node), node.ModuleSpecifier()).file
}

// givesRunForever reports whether a module exports runForever of the library
// under a name: the library itself, or a file of the project that passes it on.
func (analyzer *Analyzer) givesRunForever(
	file *shimast.SourceFile,
	name string,
	visited []*shimast.SourceFile,
) bool {
	switch {
	case file == nil || slices.Contains(visited, file):
		return false
	case analyzer.isLibraryFile(file):
		return name == settings.RunForever && declaresFunction(file, name)
	case !analyzer.isProjectFile(file) || file.IsDeclarationFile || file.AsNode().Symbol() == nil:
		return false
	default:
		return analyzer.exportsRunForever(file, name, visited)
	}
}

// exportsRunForever is givesRunForever for a file of the project.
func (analyzer *Analyzer) exportsRunForever(
	file *shimast.SourceFile,
	name string,
	visited []*shimast.SourceFile,
) bool {
	visited = append(slices.Clip(visited), file)

	exported := file.AsNode().Symbol().Exports().Get(name)
	if exported == nil {
		return slices.ContainsFunc(file.Statements.Nodes, func(statement *shimast.Node) bool {
			return statement.Kind == shimast.KindExportDeclaration &&
				statement.AsExportDeclaration().ExportClause == nil &&
				analyzer.givesRunForever(analyzer.importedFile(statement), name, visited)
		})
	}

	return len(exported.Declarations()) == singleDeclaration &&
		analyzer.passesRunForever(file, exported.Declarations()[settings.FirstElement], visited)
}

// passesRunForever reports whether an export of a file passes runForever on.
func (analyzer *Analyzer) passesRunForever(
	file *shimast.SourceFile,
	specifier *shimast.Node,
	visited []*shimast.SourceFile,
) bool {
	if specifier.Kind != shimast.KindExportSpecifier {
		return false
	}

	if source := analyzer.importedFile(specifier); source != nil {
		return analyzer.givesRunForever(source, importedName(specifier), visited)
	}

	imported := importNamed(file, importedName(specifier))

	return imported != nil &&
		analyzer.givesRunForever(analyzer.importedFile(imported), importedName(imported), visited)
}

func declaresFunction(file *shimast.SourceFile, name string) bool {
	return slices.ContainsFunc(file.Statements.Nodes, func(statement *shimast.Node) bool {
		return statement.Kind == shimast.KindFunctionDeclaration && statement.Name() != nil &&
			statement.Name().Text() == name
	})
}

// importNamed is the import specifier of a file that declares a name, or nil.
func importNamed(file *shimast.SourceFile, name string) *shimast.Node {
	for _, specifier := range importSpecifiers(file) {
		if specifier.Name().Text() == name {
			return specifier
		}
	}

	return nil
}

// importSpecifiers are the names in braces that a file imports.
func importSpecifiers(file *shimast.SourceFile) []*shimast.Node {
	var found []*shimast.Node

	for _, statement := range file.Statements.Nodes {
		if statement.Kind != shimast.KindImportDeclaration || statement.ImportClause() == nil {
			continue
		}

		bindings := statement.ImportClause().AsImportClause().NamedBindings
		if bindings != nil && bindings.Kind == shimast.KindNamedImports {
			found = append(found, bindings.AsNamedImports().Elements.Nodes...)
		}
	}

	return found
}

// foreverSuggestion is the way out of a round that lets nothing else run.
const foreverSuggestion = "await something from outside on every path of the round, such as the next request or a timer"

// checkForever reports a call of runForever whose round breaks a rule, and every
// use of the function that hides its round.
func (analyzer *Analyzer) checkForever(file *shimast.SourceFile, node *shimast.Node) {
	switch node.Kind {
	case shimast.KindCallExpression:
		switch {
		case analyzer.isRunForever(node.Expression()):
			analyzer.checkRound(file, node)
		case analyzer.looksLikeRunForever(node):
			analyzer.reportHiddenRound(file, node, "the called value has the type of "+settings.RunForever+
				", but no import of "+settings.LibraryPackage+" gives it its name here, so another function can run")
		default:
		}
	case shimast.KindIdentifier:
		if analyzer.isHiddenMention(node) {
			analyzer.reportHiddenRound(file, node, settings.RunForever+
				" is used as a value here, so the rounds that it gets are not known")
		}
	default:
	}
}

// looksLikeRunForever reports whether TypeScript finds the declaration of
// runForever for a call.
func (analyzer *Analyzer) looksLikeRunForever(call *shimast.Node) bool {
	signature := analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil || !analyzer.isLibraryFile(
		sourceFileOf(signature.Declaration())) {
		return false
	}

	name := signature.Declaration().Name()

	return name != nil && name.Text() == settings.RunForever
}

// isHiddenMention reports whether a name stands for runForever in a place that is
// neither its call nor an import or an export of it.
func (analyzer *Analyzer) isHiddenMention(name *shimast.Node) bool {
	node := name

	switch parent := name.Parent; parent.Kind {
	case shimast.KindImportSpecifier, shimast.KindExportSpecifier:
		return false
	case shimast.KindShorthandPropertyAssignment:
		imported := importNamed(sourceFileOf(name), name.Text())

		return imported != nil && analyzer.namesSymbol(name, analyzer.importedSymbol(imported)) &&
			analyzer.givesRunForever(analyzer.importedFile(imported), importedName(imported), nil)
	case shimast.KindPropertyAccessExpression:
		if parent.Name() == name {
			node = parent
		}
	default:
	}

	return !isCalleeOfCall(withOuter(node)) && analyzer.isRunForever(node)
}

func isCalleeOfCall(callee *shimast.Node) bool {
	return callee.Parent != nil && callee.Parent.Kind == shimast.KindCallExpression &&
		callee.Parent.Expression() == callee
}

// importedSymbol is the symbol that an import specifier stands for.
func (analyzer *Analyzer) importedSymbol(specifier *shimast.Node) *shimast.Symbol {
	symbol := analyzer.checker.GetSymbolAtLocation(specifier.Name())
	if symbol == nil {
		return nil
	}

	return analyzer.checker.SkipAlias(symbol)
}

func (analyzer *Analyzer) reportHiddenRound(file *shimast.SourceFile, node *shimast.Node, reason string) {
	analyzer.reportRepetition(file, node, &diagnostic.RepetitionReport{
		Location: analyzer.location(file, node), Function: enclosingName(node), Repetition: roundOfRunForever,
		State: "", MustWait: true, Reason: reason,
		Suggestion: "call " + settings.RunForever + " by the name that is imported from " + settings.LibraryPackage +
			", and write the round into the call: " + settings.RunForever + "(async (): Promise<void> => { ... })",
	})
}

// roundOfRunForever names the repetition in a message.
const roundOfRunForever = "a round of " + settings.RunForever

// checkRound reports a round that can end without a wait for something from
// outside, and one that never ends because it waits for another runForever.
func (analyzer *Analyzer) checkRound(file *shimast.SourceFile, call *shimast.Node) {
	arguments := call.Arguments()
	if len(arguments) == settings.EmptyLength {
		return
	}

	round := skipOuter(arguments[settings.FirstArgument])
	if !isFunctionExpression(round) {
		analyzer.reportHiddenRound(
			file,
			call,
			"the round is not written in the call, so it is not known what it waits for",
		)

		return
	}

	if inner := analyzer.innerForever(round, map[*shimast.Node]bool{}); inner != nil {
		analyzer.reportRepetition(file, inner, &diagnostic.RepetitionReport{
			Location:   analyzer.location(file, inner),
			Function:   enclosingName(call),
			Repetition: roundOfRunForever,
			State:      "",
			MustWait:   false,
			Reason: "the round waits here for another " + settings.RunForever +
				", which never ends, so there is no second round",
			Suggestion: "start both side by side, for example with Promise.all, or do the inner work once in " +
				"each round",
		})

		return
	}

	if reason := analyzer.missingWait(round); reason != "" {
		analyzer.reportRepetition(file, call, &diagnostic.RepetitionReport{
			Location: analyzer.location(file, call), Function: enclosingName(call), Repetition: roundOfRunForever,
			State: analyzer.endlessStateAt(call), MustWait: true, Reason: reason, Suggestion: foreverSuggestion,
		})
	}
}

// missingWait is why a round can end normally without a wait for something from
// outside, or "" when every path has one that may be such a wait. Only a wait
// that provably ends with the microtasks counts as none
// (https://html.spec.whatwg.org/multipage/webappapis.html#perform-a-microtask-checkpoint:
// a timer runs only when no microtask is left).
func (analyzer *Analyzer) missingWait(round *shimast.Node) string {
	search := newPathSearch(analyzer.mayWait)
	silent := analyzer.silentWait(round)
	waits := holdsOutsideFunctions(round.Body(), analyzer.mayWait)

	if round.Body().Kind != shimast.KindBlock {
		if search.always(round.Body()) || !analyzer.endsWithMicrotasks(round.Body(), nil) {
			return ""
		}
	} else if left := search.in(round.Body()); !left.falls && !left.returns {
		return ""
	}

	const starves = ", so between two rounds no timer and no request gets its turn"

	switch {
	case waits:
		return "a path through the round ends without an await that can wait for something from outside" + starves
	case silent != "":
		return silent + " waits only for the microtasks that are left" + starves
	default:
		return "the round has no await" + starves
	}
}

// silentWait is the text of the first wait of a round that ends with the
// microtasks, or "".
func (analyzer *Analyzer) silentWait(round *shimast.Node) string {
	file := sourceFileOf(round)
	if round.Body().Kind != shimast.KindBlock {
		return nodeText(file, round.Body())
	}

	silent := ""

	holdsOutsideFunctions(round.Body(), func(node *shimast.Node) bool {
		switch {
		case analyzer.mayWait(node):
		case node.Kind == shimast.KindAwaitExpression:
			silent = nodeText(file, node)
		case isForAwait(node):
			silent = "for await over " + nodeText(file, node.Expression())
		default:
		}

		return silent != ""
	})

	return silent
}

// mayWait reports whether a node waits for something that is not proven to be
// done with the microtasks. The promise that a round returns is awaited too.
func (analyzer *Analyzer) mayWait(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindAwaitExpression:
		return !analyzer.endsWithMicrotasks(node.Expression(), nil)
	case shimast.KindReturnStatement:
		return node.Expression() != nil && !analyzer.endsWithMicrotasks(node.Expression(), nil)
	case shimast.KindForOfStatement:
		return isForAwait(node) && !analyzer.holdsPrimitiveElements(node.Expression())
	case shimast.KindVariableDeclarationList:
		return node.Flags&shimast.NodeFlagsAwaitUsing == shimast.NodeFlagsAwaitUsing
	default:
		return false
	}
}

// holdsPrimitiveElements reports whether an expression is an array of numbers,
// texts or booleans: for await takes them without a wait.
func (analyzer *Analyzer) holdsPrimitiveElements(expression *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(expression)

	return current != nil && analyzer.isArrayLike(current) &&
		isSettled(analyzer.checker.GetElementTypeOfArrayType(current))
}

// isSettled reports whether a value of a type has no method then for certain. A
// function that returns void can return a promise.
func isSettled(current *shimchecker.Type) bool {
	return current != nil && isPrimitiveType(current) && current.Flags()&shimchecker.TypeFlagsVoid == noFlags &&
		(current.Flags()&shimchecker.TypeFlagsUnion == noFlags || !slices.ContainsFunc(current.Types(),
			func(member *shimchecker.Type) bool { return !isSettled(member) }))
}

// endsWithMicrotasks reports whether an await of an expression is proven to end
// with the microtasks that are left. A promise that is stored can wait for
// everything, so it is not proven. The functions are the ones whose waits are
// being looked for.
func (analyzer *Analyzer) endsWithMicrotasks(expression *shimast.Node, functions []*shimast.Node) bool {
	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindAwaitExpression:
		return analyzer.endsWithMicrotasks(expression.Expression(), functions) &&
			isSettled(analyzer.checker.GetTypeAtLocation(expression))
	case shimast.KindArrayLiteralExpression, shimast.KindArrowFunction, shimast.KindFunctionExpression:
		return true
	case shimast.KindObjectLiteralExpression:
		return !analyzer.mayBeThenable(expression)
	case shimast.KindConditionalExpression:
		choice := expression.AsConditionalExpression()

		return analyzer.endsWithMicrotasks(choice.WhenTrue, functions) &&
			analyzer.endsWithMicrotasks(choice.WhenFalse, functions)
	case shimast.KindCallExpression:
		return analyzer.callEndsWithMicrotasks(expression, functions)
	default:
		return isSettled(analyzer.checker.GetTypeAtLocation(expression))
	}
}

// callEndsWithMicrotasks is endsWithMicrotasks for a call: the waits of a function of the
// project, of Promise.resolve and of Promise.all are known.
func (analyzer *Analyzer) callEndsWithMicrotasks(call *shimast.Node, functions []*shimast.Node) bool {
	callee := skipOuter(call.Expression())

	if isFunctionExpression(callee) {
		return analyzer.settlesAtOnce(callee, functions)
	}

	if function := analyzer.calledFunction(call, callee); function != nil {
		return analyzer.settlesAtOnce(function, functions)
	}

	if callee.Kind != shimast.KindPropertyAccessExpression || !analyzer.isPromiseObject(callee.Expression()) {
		return isSettled(analyzer.checker.GetTypeAtLocation(call))
	}

	switch accessedName(callee).Text() {
	case resolveMethod:
		return analyzer.allEndWithMicrotasks(call.Arguments(), functions)
	case allMethod, allSettledMethod:
		return len(call.Arguments()) == singleArgument &&
			analyzer.listEndsWithMicrotasks(skipOuter(call.Arguments()[settings.FirstArgument]), functions)
	default:
		return false
	}
}

func (analyzer *Analyzer) allEndWithMicrotasks(values, functions []*shimast.Node) bool {
	return !slices.ContainsFunc(values, func(value *shimast.Node) bool {
		return !analyzer.endsWithMicrotasks(value, functions)
	})
}

// listEndsWithMicrotasks reports whether an expression is a list that is written there, and
// each of its elements is known and ends with the microtasks.
func (analyzer *Analyzer) listEndsWithMicrotasks(list *shimast.Node, functions []*shimast.Node) bool {
	if list.Kind != shimast.KindArrayLiteralExpression {
		return false
	}

	elements := list.AsArrayLiteralExpression().Elements.Nodes

	return !slices.ContainsFunc(elements, func(element *shimast.Node) bool {
		return element.Kind == shimast.KindSpreadElement
	}) && analyzer.allEndWithMicrotasks(elements, functions)
}

// isPromiseObject reports whether an expression is the Promise of the standard
// library, whose static methods are known.
func (analyzer *Analyzer) isPromiseObject(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	return expression.Kind == shimast.KindIdentifier && expression.Text() == promiseTypeName &&
		analyzer.isGlobalLibrary(expression)
}

// settlesAtOnce reports whether the promise that a function of the project
// returns waits only for microtasks: each await in it and each returned value
// does.
func (analyzer *Analyzer) settlesAtOnce(function *shimast.Node, functions []*shimast.Node) bool {
	if slices.Contains(functions, function) || makesGenerator(function) {
		return false
	}

	functions = append(slices.Clip(functions), function)

	if function.Body().Kind != shimast.KindBlock {
		return !holdsOutsideFunctions(function.Body(), func(node *shimast.Node) bool {
			return node.Kind == shimast.KindAwaitExpression &&
				!analyzer.endsWithMicrotasks(node.Expression(), functions)
		}) && analyzer.endsWithMicrotasks(function.Body(), functions)
	}

	return !holdsOutsideFunctions(function.Body(), func(node *shimast.Node) bool {
		switch node.Kind {
		case shimast.KindAwaitExpression, shimast.KindReturnStatement:
			return node.Expression() != nil && !analyzer.endsWithMicrotasks(node.Expression(), functions)
		default:
			return analyzer.mayWait(node)
		}
	})
}

// innerForever is the place in a round that waits for another runForever, also
// through a function of the project, or nil.
func (analyzer *Analyzer) innerForever(round *shimast.Node, visited map[*shimast.Node]bool) *shimast.Node {
	if visited[round] {
		return nil
	}

	visited[round] = true

	if round.Body().Kind != shimast.KindBlock {
		return analyzer.awaitedForever(round.Body(), visited)
	}

	var found *shimast.Node

	holdsOutsideFunctions(round.Body(), func(node *shimast.Node) bool {
		if (node.Kind == shimast.KindAwaitExpression || node.Kind == shimast.KindReturnStatement) &&
			node.Expression() != nil {
			found = analyzer.awaitedForever(node.Expression(), visited)
		}

		return found != nil
	})

	return found
}

// awaitedForever is the place in an awaited expression that gives the promise of another
// runForever, or nil.
func (analyzer *Analyzer) awaitedForever(awaited *shimast.Node, visited map[*shimast.Node]bool) *shimast.Node {
	var found *shimast.Node

	holdsOutsideFunctions(awaited, func(node *shimast.Node) bool {
		made := node
		if node.Kind == shimast.KindIdentifier {
			made = analyzer.madePromise(node)
		}

		if made != nil && analyzer.runsForever(made, visited) {
			found = node
		}

		return found != nil
	})

	return found
}

// runsForever reports whether a call starts runForever, or a function of the
// project that waits for it.
func (analyzer *Analyzer) runsForever(call *shimast.Node, visited map[*shimast.Node]bool) bool {
	if call.Kind != shimast.KindCallExpression {
		return false
	}

	if analyzer.callsRunForever(call) {
		return true
	}

	function := analyzer.calledFunction(call, skipOuter(call.Expression()))

	return function != nil && !makesGenerator(function) && analyzer.innerForever(function, visited) != nil
}

// madePromise is the call whose promise a constant holds, or nil.
func (analyzer *Analyzer) madePromise(identifier *shimast.Node) *shimast.Node {
	symbol := analyzer.namedVariable(identifier)
	if symbol == nil || !isConstant(symbol) || symbol.ValueDeclaration().Initializer() == nil ||
		!analyzer.isProjectFile(sourceFileOf(symbol.ValueDeclaration())) {
		return nil
	}

	return skipOuter(symbol.ValueDeclaration().Initializer())
}
