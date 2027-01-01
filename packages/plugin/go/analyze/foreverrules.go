package analyze

import (
	"cmp"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// isRunForever reports whether an expression names runForever of the library: an
// imported name, or a property of an imported module, that leads to the library
// through files that the plugin analyses. The declaration of a value alone does
// not say what runs: an object of the type of the library, a package that
// exports the name again and a declared namespace can hold another function. A
// project can add a declaration to the module of the library, so every one of the
// function has to stand in the library.
func (analyzer *Analyzer) isRunForever(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindIdentifier:
		specifier := analyzer.importedPart(expression, shimast.KindImportSpecifier)

		return specifier != nil && analyzer.isDeclaredByLibrary(analyzer.checker.GetSymbolAtLocation(expression)) &&
			analyzer.givesRunForever(analyzer.fileOfImport(specifier), nameInModule(specifier), nil)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		module := skipOuter(expression.Expression())
		namespace := cmp.Or(analyzer.importedPart(module, shimast.KindNamespaceImport),
			analyzer.importedPart(module, shimast.KindImportEqualsDeclaration))
		name, isKnown := analyzer.accessedName(expression)

		return namespace != nil && isKnown && analyzer.isDeclaredByLibrary(analyzer.memberNamed(expression, name)) &&
			analyzer.givesRunForever(analyzer.fileOfImport(namespace), name, nil)
	default:
		return false
	}
}

// memberNamed is the member with a name of the object in front of an access.
func (analyzer *Analyzer) memberNamed(access *shimast.Node, name string) *shimast.Symbol {
	return analyzer.checker.GetPropertyOfType(analyzer.checker.GetTypeAtLocation(access.Expression()), name)
}

// isDeclaredByLibrary reports whether every declaration of what a symbol stands for
// stands in the library.
func (analyzer *Analyzer) isDeclaredByLibrary(symbol *shimast.Symbol) bool {
	symbol = analyzer.withoutAlias(symbol)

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

// importedPart is the part of an import declaration that declares a name, or nil
// when something else declares it.
func (analyzer *Analyzer) importedPart(name *shimast.Node, kind shimast.Kind) *shimast.Node {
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

// nameInModule is the name that an import or an export specifier has in the
// module that it names.
func nameInModule(specifier *shimast.Node) string {
	if specifier.PropertyName() != nil {
		return specifier.PropertyName().Text()
	}

	return specifier.Name().Text()
}

// fileOfImport is the file that the import declaration around a node names, or
// nil when TypeScript finds none.
func (analyzer *Analyzer) fileOfImport(node *shimast.Node) *shimast.SourceFile {
	for node != nil && node.Kind != shimast.KindImportDeclaration && node.Kind != shimast.KindExportDeclaration &&
		node.Kind != shimast.KindImportEqualsDeclaration {
		node = node.Parent
	}

	if node == nil {
		return nil
	}

	specifier := moduleSpecifier(node)
	if specifier == nil {
		return nil
	}

	return findModule(analyzer.program, sourceFileOf(node), specifier).file
}

// moduleSpecifier is the text that names the module of an import or an export, or nil, as for
// import name = Namespace.member.
func moduleSpecifier(declaration *shimast.Node) *shimast.Node {
	if declaration.Kind != shimast.KindImportEqualsDeclaration {
		return declaration.ModuleSpecifier()
	}

	reference := declaration.AsImportEqualsDeclaration().ModuleReference
	if reference.Kind != shimast.KindExternalModuleReference {
		return nil
	}

	return reference.Expression()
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
				analyzer.givesRunForever(analyzer.fileOfImport(statement), name, visited)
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

	if source := analyzer.fileOfImport(specifier); source != nil {
		return analyzer.givesRunForever(source, nameInModule(specifier), visited)
	}

	imported := importNamed(file, nameInModule(specifier))

	return imported != nil &&
		analyzer.givesRunForever(analyzer.fileOfImport(imported), nameInModule(imported), visited)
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
	case shimast.KindIdentifier, shimast.KindElementAccessExpression, shimast.KindBindingElement:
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

// isHiddenMention reports whether a node stands for runForever in a place that is
// neither its call nor an import or an export of it.
func (analyzer *Analyzer) isHiddenMention(node *shimast.Node) bool {
	parent := node.Parent
	used := node

	if parent.Kind == shimast.KindPropertyAccessExpression && parent.Name() == node {
		used = parent
	}

	return !onlyNames(node) && !isCalleeOfCall(withOuter(used)) && analyzer.standsForRunForever(node)
}

// onlyNames reports whether a node gives no value where it stands. The name on the left of an
// assignment gets the function: in JavaScript, TypeScript takes exports.run = library.runForever
// for an export of the function under another name.
func onlyNames(node *shimast.Node) bool {
	parent := node.Parent

	return isModuleName(node) || parent.Kind == shimast.KindBindingElement && parent.PropertyName() == node ||
		parent.Kind == shimast.KindPropertyAccessExpression && parent.Name() == node && isAssignmentTarget(parent)
}

// standsForRunForever reports whether what a node names is, or can be, runForever of the
// library: a name, a member behind a calculated name, or a part of a pattern.
func (analyzer *Analyzer) standsForRunForever(node *shimast.Node) bool {
	var named *shimast.Symbol

	switch node.Kind {
	case shimast.KindElementAccessExpression:
		named = analyzer.memberNamed(node, analyzer.accessedOrForever(node))
	case shimast.KindBindingElement:
		if node.Parent.Kind == shimast.KindObjectBindingPattern && node.AsBindingElement().DotDotDotToken == nil {
			named = analyzer.memberInPattern(node)
		}
	default:
		named = analyzer.symbolTaken(node)
	}

	named = analyzer.withoutAlias(named)

	return analyzer.isDeclaredByLibrary(named) && named.Name() == settings.RunForever
}

// memberInPattern is the member that a part of a pattern takes. A calculated name can be runForever.
func (analyzer *Analyzer) memberInPattern(element *shimast.Node) *shimast.Symbol {
	name, isKnown := analyzer.nameWritten(cmp.Or(element.PropertyName(), element.Name()))
	if !isKnown {
		name = settings.RunForever
	}

	return analyzer.checker.GetPropertyOfType(analyzer.checker.GetTypeAtLocation(element.Parent), name)
}

// accessedOrForever is the name of a member, or runForever when the name is calculated: it can be
// this one.
func (analyzer *Analyzer) accessedOrForever(access *shimast.Node) string {
	name, isKnown := analyzer.accessedName(access)
	if !isKnown {
		return settings.RunForever
	}

	return name
}

// symbolTaken is the symbol of a name, for the name of a property in the pattern of an assignment
// the one that it takes there.
func (analyzer *Analyzer) symbolTaken(name *shimast.Node) *shimast.Symbol {
	property := name.Parent
	if !isPropertyName(name) || !isAssignmentTarget(property.Parent) {
		return analyzer.valueSymbol(name)
	}

	for _, taken := range analyzer.takenTypes(property.Parent) {
		if taken == nil {
			continue
		}

		if member := analyzer.checker.GetPropertyOfType(taken, name.Text()); member != nil {
			return member
		}
	}

	return nil
}

// isPropertyName reports whether a node is the name of a property in a written object.
func isPropertyName(name *shimast.Node) bool {
	return (name.Parent.Kind == shimast.KindPropertyAssignment ||
		name.Parent.Kind == shimast.KindShorthandPropertyAssignment) && name.Parent.Name() == name
}

func isCalleeOfCall(callee *shimast.Node) bool {
	return callee.Parent != nil && callee.Parent.Kind == shimast.KindCallExpression &&
		callee.Parent.Expression() == callee
}

func (analyzer *Analyzer) reportHiddenRound(file *shimast.SourceFile, node *shimast.Node, reason string) {
	analyzer.reportRepetition(file, node, &diagnostic.RepetitionReport{
		Location: analyzer.location(file, node), Function: enclosingName(node), Repetition: roundOfRunForever,
		MustWait: true, Reason: reason,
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
			MustWait: true, Reason: reason, Suggestion: foreverSuggestion,
		})
	}
}

// missingWait is why a round can end normally without a wait for something from
// outside, or "" when every path has one that may be such a wait.
func (analyzer *Analyzer) missingWait(round *shimast.Node) string {
	const starves = ", so between two rounds no timer and no request gets its turn"

	answer := analyzer.silenceOfRound(round)

	switch silent := silentWait(round); {
	case answer == mayWaitOutside:
		return ""
	case answer == silentOnAPath:
		return "a path through the round ends without an await that can wait for something from outside" + starves
	case silent != "":
		return silent + " waits only for the microtasks that are left" + starves
	default:
		return "the round has no await" + starves
	}
}

// silentWait is the text of the first wait of a round, or "".
func silentWait(round *shimast.Node) string {
	file := sourceFileOf(round)
	if round.Body().Kind != shimast.KindBlock {
		return nodeText(file, round.Body())
	}

	silent := ""

	holdsOutsideFunctions(round.Body(), func(node *shimast.Node) bool {
		switch {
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

// isSettled reports whether a value of a type has no method then for certain. A
// function that returns void can return a promise.
func isSettled(current *shimchecker.Type) bool {
	return current != nil && isPrimitiveType(current) && current.Flags()&shimchecker.TypeFlagsVoid == noFlags &&
		(current.Flags()&shimchecker.TypeFlagsUnion == noFlags || !slices.ContainsFunc(current.Types(),
			func(member *shimchecker.Type) bool { return !isSettled(member) }))
}

// isPromiseObject reports whether an expression is the Promise of the standard
// library, whose static methods are known.
func (analyzer *Analyzer) isPromiseObject(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	return expression.Kind == shimast.KindIdentifier && expression.Text() == promiseTypeName &&
		analyzer.isGlobalLibrary(expression)
}

// innerForever is the place in a round that waits for another runForever, also
// through a function of the project, or nil.
func (analyzer *Analyzer) innerForever(round *shimast.Node, visited map[*shimast.Node]bool) *shimast.Node {
	if round == nil || round.Body() == nil || visited[round] {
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
// runForever, or nil. What a function outside of the project does with a promise that it gets is
// not known, so it counts as one that waits for it, except where the language says otherwise.
func (analyzer *Analyzer) awaitedForever(awaited *shimast.Node, visited map[*shimast.Node]bool) *shimast.Node {
	awaited = skipOuter(awaited)

	switch awaited.Kind {
	case shimast.KindIdentifier:
		if analyzer.holdsForever(awaited, visited) {
			return awaited
		}

		return nil
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		// An await of a list or of an object without then waits for none of its parts.
		return nil
	case shimast.KindCallExpression:
		return analyzer.calledForever(awaited, visited)
	default:
		if shimast.IsFunctionLike(awaited) {
			return nil
		}

		return analyzer.foreverIn(awaited, visited)
	}
}

// holdsForever reports whether a constant holds the promise of another runForever.
func (analyzer *Analyzer) holdsForever(name *shimast.Node, visited map[*shimast.Node]bool) bool {
	made := analyzer.madePromise(name)
	if made == nil || visited[made] {
		return false
	}

	visited[made] = true

	return analyzer.awaitedForever(made, visited) != nil
}

// foreverIn is awaitedForever for the parts of a node.
func (analyzer *Analyzer) foreverIn(node *shimast.Node, visited map[*shimast.Node]bool) *shimast.Node {
	var found *shimast.Node

	node.ForEachChild(func(part *shimast.Node) bool {
		if !isTypeNode(part) {
			found = analyzer.awaitedForever(part, visited)
		}

		return found != nil
	})

	return found
}

// calledForever is awaitedForever for a call: runForever, a function that waits for it, a list of
// promises, or a function that a promise runs when it settles.
func (analyzer *Analyzer) calledForever(call *shimast.Node, visited map[*shimast.Node]bool) *shimast.Node {
	if analyzer.callsRunForever(call) {
		return call
	}

	functions := analyzer.functionsRun(call)
	if len(functions) == settings.EmptyLength {
		return analyzer.foreverInLibrary(call, visited)
	}

	if slices.ContainsFunc(functions, func(function *shimast.Node) bool {
		return !makesGenerator(function) && analyzer.innerForever(function, visited) != nil
	}) {
		return call
	}

	return nil
}

// foreverInLibrary is calledForever for a call that runs no known function of the project.
func (analyzer *Analyzer) foreverInLibrary(call *shimast.Node, visited map[*shimast.Node]bool) *shimast.Node {
	callee := skipOuter(call.Expression())

	name := accessedName(callee)
	if name == nil || !analyzer.callsStandardLibrary(call) {
		return analyzer.foreverIn(call, visited)
	}

	if analyzer.isPromiseObject(callee.Expression()) {
		return analyzer.foreverInList(call, name.Text(), visited)
	}

	if slices.Contains(promiseNames(), name.Text()) && analyzer.reactsForever(call, visited) {
		return call
	}

	return analyzer.foreverIn(call, visited)
}

// functionsRun are the functions of the project of which a call runs one, or none when another
// one can run.
func (analyzer *Analyzer) functionsRun(call *shimast.Node) []*shimast.Node {
	callee := skipOuter(call.Expression())
	if isFunctionExpression(callee) {
		return []*shimast.Node{callee}
	}

	if function := analyzer.calledCode(call, callee); function != nil {
		return []*shimast.Node{function}
	}

	place, isKnown := analyzer.runsAtPlace(call)
	if !isKnown || len(place.library) > settings.EmptyLength {
		return nil
	}

	return functionsOf(place.runs)
}

// functionsOf are the functions with a body that a call itself runs.
func functionsOf(runs []graphRun) []*shimast.Node {
	var functions []*shimast.Node

	for _, run := range runs {
		if run.direct && shimast.IsFunctionLike(run.code) && run.code.Body() != nil {
			functions = append(functions, run.code)
		}
	}

	return functions
}

// reactsForever reports whether a function that then, catch or finally runs waits for runForever.
func (analyzer *Analyzer) reactsForever(call *shimast.Node, visited map[*shimast.Node]bool) bool {
	return slices.ContainsFunc(call.Arguments(), func(argument *shimast.Node) bool {
		reaction := skipOuter(argument)

		return isFunctionExpression(reaction) && analyzer.innerForever(reaction, visited) != nil
	})
}

// foreverInList is awaitedForever for a function of Promise that gets a list. The first promise
// that settles ends the wait of race and of any, so all of them have to be endless there.
func (analyzer *Analyzer) foreverInList(
	call *shimast.Node, name string, visited map[*shimast.Node]bool,
) *shimast.Node {
	list := onlyWrittenList(call)
	if list == nil {
		return analyzer.foreverIn(call, visited)
	}

	var endless []*shimast.Node

	for _, element := range list.Elements() {
		if found := analyzer.awaitedForever(element, visited); found != nil {
			endless = append(endless, found)
		}
	}

	needed := singleMember
	if name == raceOfPromises || name == anyOfPromises {
		needed = max(needed, len(list.Elements()))
	}

	if len(endless) < needed {
		return nil
	}

	return endless[settings.FirstElement]
}

// onlyWrittenList is the list in brackets that is the only argument of a call, or nil.
func onlyWrittenList(call *shimast.Node) *shimast.Node {
	if len(call.Arguments()) != singleArgument {
		return nil
	}

	list := skipOuter(call.Arguments()[settings.FirstArgument])
	if list.Kind != shimast.KindArrayLiteralExpression {
		return nil
	}

	return list
}

// madePromise is the expression whose promise a constant holds, or nil.
func (analyzer *Analyzer) madePromise(identifier *shimast.Node) *shimast.Node {
	symbol := analyzer.namedVariable(identifier)
	if symbol == nil || !isConstant(symbol) || symbol.ValueDeclaration().Initializer() == nil ||
		!analyzer.isProjectFile(sourceFileOf(symbol.ValueDeclaration())) {
		return nil
	}

	return skipOuter(symbol.ValueDeclaration().Initializer())
}
