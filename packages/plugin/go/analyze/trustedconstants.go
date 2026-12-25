package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// constantUses are the places of the project that name a constant of one of
// its modules.
type constantUses struct {
	names map[*shimast.Symbol][]*shimast.Node
	// exported are the constants another module can name.
	exported map[*shimast.Symbol]bool
	// namespaces is set when a module of the project is taken as an object,
	// which reaches its exported constants without naming them.
	namespaces bool
	// evaluates is set when a text is run, which can name every constant.
	evaluates bool
}

// trustedConstant reports whether the declared type of a constant always
// holds when a function starts: a constant of a module of the project that is
// declared as an object or an array and starts with a new value, where every
// place that names it is proven to neither hold it under another name nor
// change it where the change is not proven. A place whose form is not listed
// here ends the trust. Every function that changes the constant is proven to
// leave it with its declared type.
func (analyzer *Analyzer) trustedConstant(symbol *shimast.Symbol) bool {
	if !analyzer.ownership || symbol == nil {
		return false
	}

	known, found := analyzer.trusted[symbol]
	if !found {
		known = analyzer.isModuleConstant(symbol) && analyzer.startsTrusted(symbol.ValueDeclaration()) &&
			analyzer.usesKeep(symbol)
		analyzer.trusted[symbol] = known
	}

	return known
}

// isModuleConstant reports whether a symbol is a constant of the top level of
// a module of the project.
func (analyzer *Analyzer) isModuleConstant(symbol *shimast.Symbol) bool {
	if symbol == nil || !isConstant(symbol) {
		return false
	}

	statement := symbol.ValueDeclaration().Parent.Parent

	return statement.Kind == shimast.KindVariableStatement && statement.Parent.Kind == shimast.KindSourceFile &&
		analyzer.isProjectFile(sourceFileOf(statement))
}

// startsTrusted reports whether a constant is declared as an object or an
// array and gets a value nothing else holds.
func (analyzer *Analyzer) startsTrusted(declaration *shimast.Node) bool {
	if declaration.Type() == nil || declaration.Initializer() == nil {
		return false
	}

	declared, _ := optionalInner(analyzer.shapeOf(declaration.Type()))

	return (declared.kind == shapeObject || declared.kind == shapeArray) &&
		analyzer.isNewValue(declaration.Initializer())
}

// isNewValue reports whether an expression makes an object or an array that
// holds no other one, or is no object at all.
func (analyzer *Analyzer) isNewValue(node *shimast.Node) bool {
	if assertedType(node) != nil {
		return false
	}

	switch node.Kind {
	case shimast.KindParenthesizedExpression:
		return analyzer.isNewValue(node.Expression())
	case shimast.KindArrayLiteralExpression:
		return all(node.Elements(), analyzer.isNewPart)
	case shimast.KindObjectLiteralExpression:
		return all(node.Properties(), analyzer.isNewPart)
	default:
		return !analyzer.isReference(node)
	}
}

// isNewPart does the same for a part of a literal.
func (analyzer *Analyzer) isNewPart(part *shimast.Node) bool {
	switch part.Kind {
	case shimast.KindPropertyAssignment:
		return analyzer.isNewValue(part.Initializer())
	case shimast.KindShorthandPropertyAssignment:
		return !analyzer.isReference(part.Name())
	case shimast.KindSpreadAssignment, shimast.KindSpreadElement:
		return !analyzer.holdsReferences(part.Expression())
	case shimast.KindMethodDeclaration, shimast.KindGetAccessor, shimast.KindSetAccessor:
		return false
	default:
		return analyzer.isNewValue(part)
	}
}

// usesKeep reports whether every place that names a constant keeps its type.
func (analyzer *Analyzer) usesKeep(symbol *shimast.Symbol) bool {
	uses := analyzer.usesOfConstants()

	return !uses.evaluates && (!uses.namespaces || !uses.exported[symbol]) &&
		all(uses.names[symbol], func(name *shimast.Node) bool {
			return analyzer.useKeeps(name) || analyzer.isReported(name)
		})
}

func (analyzer *Analyzer) usesOfConstants() *constantUses {
	if analyzer.constants != nil {
		return analyzer.constants
	}

	analyzer.constants = &constantUses{
		names: map[*shimast.Symbol][]*shimast.Node{}, exported: map[*shimast.Symbol]bool{}, namespaces: false,
		evaluates: false,
	}

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) {
			analyzer.collectUses(file.AsNode())
		}
	}

	return analyzer.constants
}

func (analyzer *Analyzer) collectUses(node *shimast.Node) {
	if isTypeNode(node) && node.Kind != shimast.KindExpressionWithTypeArguments {
		return
	}

	uses := analyzer.constants

	if node.Kind == shimast.KindIdentifier {
		uses.collectName(node, analyzer)
	}

	uses.namespaces = uses.namespaces || analyzer.takesModule(node)

	node.ForEachChild(func(child *shimast.Node) bool {
		analyzer.collectUses(child)

		return false
	})
}

func (uses *constantUses) collectName(name *shimast.Node, analyzer *Analyzer) {
	if name.Text() == evalFunction {
		uses.evaluates = true
	}

	symbol := analyzer.valueSymbol(name)
	if !analyzer.isModuleConstant(symbol) {
		return
	}

	uses.names[symbol] = append(uses.names[symbol], name)

	if name.Parent.Kind == shimast.KindExportSpecifier ||
		symbol.ValueDeclaration().Parent.Parent.ModifierFlags()&shimast.ModifierFlagsExport != noFlags {
		uses.exported[symbol] = true
	}
}

// takesModule reports whether a node gives a module of the project as an
// object.
func (analyzer *Analyzer) takesModule(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindNamespaceImport:
		return analyzer.namesProjectModule(node.Parent.Parent.AsImportDeclaration().ModuleSpecifier)
	case shimast.KindNamespaceExport:
		return analyzer.namesProjectModule(node.Parent.AsExportDeclaration().ModuleSpecifier)
	case shimast.KindExternalModuleReference:
		return analyzer.namesProjectModule(node.Expression())
	case shimast.KindCallExpression:
		return node.Expression().Kind == shimast.KindImportKeyword &&
			(len(node.Arguments()) == settings.EmptyLength ||
				analyzer.namesProjectModule(node.Arguments()[settings.FirstElement]))
	default:
		return false
	}
}

// namesProjectModule reports whether a module specifier can name a module of the
// project: a specifier that is no text, and a module that is not found, count as
// one.
func (analyzer *Analyzer) namesProjectModule(specifier *shimast.Node) bool {
	if specifier.Kind != shimast.KindStringLiteral && specifier.Kind != shimast.KindNoSubstitutionTemplateLiteral {
		return true
	}

	module := analyzer.checker.GetSymbolAtLocation(specifier)

	return module == nil || len(module.Declarations()) == settings.EmptyLength || analyzer.isOfProject(module) ||
		slices.ContainsFunc(
			shimchecker.Checker_getExportsOfModule(analyzer.checker, module),
			func(exported *shimast.Symbol) bool {
				value := analyzer.withoutAlias(exported)

				return analyzer.isValue(value) && analyzer.isOfProject(value)
			})
}

// isOfProject reports whether a file of the project declares a symbol. A
// package can export one of them, too.
func (analyzer *Analyzer) isOfProject(symbol *shimast.Symbol) bool {
	return slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return analyzer.projectFiles.has(sourceFileOf(declaration))
	})
}

// useKeeps reports whether a place that names a constant keeps its type.
func (analyzer *Analyzer) useKeeps(name *shimast.Node) bool {
	node := name

	for {
		parent := node.Parent

		switch {
		case parent.Kind == shimast.KindParenthesizedExpression, parent.Kind == shimast.KindNonNullExpression:
			node = parent
		case !isMemberAccess(parent) || parent.Expression() != node || isCallee(parent):
			return analyzer.objectUseKeeps(node)
		case !analyzer.isReference(parent):
			return !isWritten(parent) || writesOne(parent) && isProvenPlace(outerParent(parent).parent)
		default:
			node = parent
		}
	}
}

// isReported reports whether the ownership rules report the place that names
// a constant. The build fails there, and a second error at every other use of
// the constant would only hide the cause.
func (analyzer *Analyzer) isReported(name *shimast.Node) bool {
	function := functionAround(name)
	if function != nil && (!shimast.IsFunctionLike(function) || function.Body() == nil) {
		return false
	}

	places := analyzer.placesReported(sourceFileOf(name), function)

	for current := name; current != nil && current != function; current = current.Parent {
		if places[current] {
			return true
		}
	}

	return false
}

// isCallee reports whether a call runs the function a node names.
func isCallee(node *shimast.Node) bool {
	placed := outerParent(node)

	return placed.parent != nil && placed.parent.Kind == shimast.KindCallExpression &&
		placed.parent.Expression() == placed.child
}

// isWritten reports whether a member can get another value where it is named.
func isWritten(member *shimast.Node) bool {
	for assertedType(member.Parent) != nil || member.Parent.Kind == shimast.KindParenthesizedExpression ||
		member.Parent.Kind == shimast.KindNonNullExpression || member.Parent.Kind == shimast.KindSatisfiesExpression {
		member = member.Parent
	}

	return writesOne(member) || inAssignmentPattern(member) || member.Parent.Kind == shimast.KindDeleteExpression
}

// writesOne reports whether a member is the only target of a write.
func writesOne(member *shimast.Node) bool {
	placed := outerParent(member)

	switch placed.parent.Kind {
	case shimast.KindPostfixUnaryExpression:
		return true
	case shimast.KindPrefixUnaryExpression:
		return isIncrement(placed.parent)
	case shimast.KindBinaryExpression:
		expression := placed.parent.AsBinaryExpression()

		return expression.Left == placed.child && isAssignmentOperator(expression.OperatorToken.Kind) &&
			!inAssignmentPattern(placed.parent)
	default:
		return false
	}
}

// objectUseKeeps does the same for a place that takes the object, or an
// object in it.
func (analyzer *Analyzer) objectUseKeeps(node *shimast.Node) bool {
	placed := outerParent(node)

	switch parent := placed.parent; parent.Kind {
	case shimast.KindVariableDeclaration:
		return parent.Name() == node
	case shimast.KindExpressionStatement, shimast.KindExportSpecifier, shimast.KindImportSpecifier:
		return true
	case shimast.KindBinaryExpression:
		return isEquality(parent.AsBinaryExpression().OperatorToken.Kind) || analyzer.replacementKeeps(placed)
	case shimast.KindSpreadElement, shimast.KindSpreadAssignment, shimast.KindForOfStatement:
		return parent.Expression() == placed.child && !analyzer.holdsReferences(node)
	default:
		return analyzer.givenUseKeeps(placed)
	}
}

// givenUseKeeps does the same for a place that gives the object to a call, as
// an argument or as the receiver.
func (analyzer *Analyzer) givenUseKeeps(placed placement) bool {
	switch {
	case placed.parent.Kind == shimast.KindCallExpression, placed.parent.Kind == shimast.KindNewExpression:
		return analyzer.callKeeps(placed.parent, placed.child)
	case isMemberAccess(placed.parent) && isCallee(placed.parent):
		return analyzer.callKeeps(outerParent(placed.parent).parent, placed.child)
	default:
		return false
	}
}

// replacementKeeps reports whether an assignment puts a new value in the
// place of an object.
func (analyzer *Analyzer) replacementKeeps(placed placement) bool {
	return isAssignedTarget(placed.child) && !inAssignmentPattern(placed.parent) &&
		analyzer.isNewValue(placed.parent.AsBinaryExpression().Right) && isProvenPlace(placed.parent)
}

func isEquality(operator shimast.Kind) bool {
	return operator == shimast.KindEqualsEqualsEqualsToken || operator == shimast.KindExclamationEqualsEqualsToken
}

// callKeeps reports whether a call that gets an object as its receiver or as
// an argument keeps its type and does not hold it.
func (analyzer *Analyzer) callKeeps(call, given *shimast.Node) bool {
	if declaration := analyzer.projectCallee(call); declaration != nil {
		return analyzer.projectCallKeeps(call, given, &analyzer.calledEffects(call, declaration).disturbed)
	}

	return analyzer.declaredInStandardLibrary(call) && analyzer.standardCallKeeps(call, given)
}

func (analyzer *Analyzer) projectCallKeeps(call, given *shimast.Node, disturbed *disturbance) bool {
	value := disturbed.receiver

	index := slices.Index(call.Arguments(), given)
	if index >= settings.FirstElement {
		value = disturbed.at(index)
	}

	return !slices.ContainsFunc(call.Arguments(), isSpread) && !analyzer.escapesFrom(call, value) &&
		(!value.linked || analyzer.getsNewValues(call, given)) &&
		(!value.changed || isProvenPlace(call))
}

// escapesFrom reports whether something can hold a value a call got after it.
func (analyzer *Analyzer) escapesFrom(call *shimast.Node, value valueDisturbance) bool {
	return value.held || value.asserted || value.returned && !isDropped(call) ||
		value.later && !settlesHere(analyzer, call, functionAround(call))
}

// isDropped reports whether nothing uses the result of a call.
func isDropped(call *shimast.Node) bool {
	return outerParent(call).parent.Kind == shimast.KindExpressionStatement
}

// getsNewValues reports whether nothing else holds what a call gets besides
// one object.
func (analyzer *Analyzer) getsNewValues(call, given *shimast.Node) bool {
	callee := calleeOf(call)
	if isMemberAccess(callee) && callee.Expression() != given && analyzer.isReference(callee.Expression()) {
		return false
	}

	return all(call.Arguments(), func(argument *shimast.Node) bool {
		return argument == given || analyzer.isNewPart(argument) || analyzer.isOnlyRead(argument)
	})
}

func (analyzer *Analyzer) standardCallKeeps(call, given *shimast.Node) bool {
	function := standardFunctionOf(analyzer.checker.GetResolvedSignature(call).Declaration())
	if analyzer.hasMember(memberKey{name: function.name, kind: calledMember}) {
		return false
	}

	if !analyzer.getsNothingElse(call, given) {
		return false
	}

	switch standardEffectOf(function, call) {
	case standardReads:
		// What the function gives back can hold a part of the object.
		return !analyzer.keepsResult(call) || isCalledOn(call, given) && !analyzer.holdsReferences(given)
	case standardChanges:
		return !analyzer.keepsResult(call) && analyzer.changeKeeps(call, given)
	default:
		return false
	}
}

// changeKeeps reports whether a function of the standard library that changes
// its receiver keeps an object: the receiver itself, or a value put into it.
func (analyzer *Analyzer) changeKeeps(call, given *shimast.Node) bool {
	if isCalledOn(call, given) {
		return isProvenPlace(call)
	}

	return analyzer.isOnlyRead(calleeOf(call))
}

// isCalledOn reports whether an object is the receiver of a call.
func isCalledOn(call, given *shimast.Node) bool {
	callee := calleeOf(call)

	return isMemberAccess(callee) && callee.Expression() == given
}

// keepsResult reports whether something can hold an object a call gives back.
func (analyzer *Analyzer) keepsResult(call *shimast.Node) bool {
	return !isDropped(call) && analyzer.isReference(call)
}

// getsNothingElse reports whether the other arguments of a call give it no
// object that something else holds.
func (analyzer *Analyzer) getsNothingElse(call, given *shimast.Node) bool {
	return all(call.Arguments(), func(argument *shimast.Node) bool {
		return argument == given || analyzer.givesNothing(argument)
	})
}

// isOnlyRead reports whether an expression names a variable of a function, or a
// part of one, that starts with a new value and is elsewhere only read for
// values that are no objects. So nothing else holds what is put into it here.
func (analyzer *Analyzer) isOnlyRead(node *shimast.Node) bool {
	for isMemberAccess(node) || node.Kind == shimast.KindParenthesizedExpression {
		node = node.Expression()
	}

	if node.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := analyzer.valueSymbol(node)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}

	declaration := symbol.ValueDeclaration()
	function := functionAround(declaration)

	return function != nil && declaration.Kind == shimast.KindVariableDeclaration &&
		declaration.Initializer() != nil && analyzer.isNewValue(declaration.Initializer()) &&
		analyzer.onlyReads(function, symbol, node)
}

// onlyReads reports whether every place in a node that names a variable reads
// a value from it that is no object, or is an error already. The declaration
// and one place are left out.
func (analyzer *Analyzer) onlyReads(node *shimast.Node, symbol *shimast.Symbol, leftOut *shimast.Node) bool {
	if isTypeNode(node) {
		return true
	}

	if node.Kind == shimast.KindIdentifier && analyzer.valueSymbol(node) == symbol {
		return node.Parent == symbol.ValueDeclaration() || node == leftOut || analyzer.readsPlainValue(node) ||
			analyzer.isReported(node)
	}

	reads := true

	node.ForEachChild(func(child *shimast.Node) bool {
		reads = analyzer.onlyReads(child, symbol, leftOut)

		return !reads
	})

	return reads
}

// readsPlainValue reports whether a place that names a variable only reads a
// value that is no object from it.
func (analyzer *Analyzer) readsPlainValue(node *shimast.Node) bool {
	for isMemberAccess(node.Parent) && node.Parent.Expression() == node {
		node = node.Parent
		if !analyzer.isReference(node) {
			return !isWritten(node)
		}
	}

	return false
}

// givesNothing reports whether an argument neither holds another object nor
// is a function that gets one.
func (analyzer *Analyzer) givesNothing(argument *shimast.Node) bool {
	return analyzer.isNewPart(argument) ||
		argument.Kind == shimast.KindArrowFunction && analyzer.getsNoObject(argument)
}

// isProvenPlace reports whether the prover proves what a change at a place
// does: a place in the body of a function that only forms of this list are
// around.
func isProvenPlace(node *shimast.Node) bool {
	for child, parent := node, node.Parent; parent != nil; child, parent = parent, parent.Parent {
		switch {
		case shimast.IsFunctionLike(parent):
			return parent.Body() == child
		case isLoop(parent):
			if parent.Statement() != child {
				return false
			}
		case !slices.Contains(provenForms(), parent.Kind):
			return false
		default:
		}
	}

	return false
}

func isLoop(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindDoStatement, shimast.KindWhileStatement, shimast.KindForStatement, shimast.KindForOfStatement,
		shimast.KindForInStatement:
		return true
	default:
		return false
	}
}

// provenForms are the forms whose parts the prover proves in their order.
func provenForms() []shimast.Kind {
	return []shimast.Kind{
		shimast.KindBlock, shimast.KindExpressionStatement, shimast.KindReturnStatement, shimast.KindIfStatement,
		shimast.KindVariableStatement, shimast.KindVariableDeclarationList, shimast.KindVariableDeclaration,
		shimast.KindParenthesizedExpression, shimast.KindCallExpression, shimast.KindTryStatement,
		shimast.KindCatchClause, shimast.KindVoidExpression, shimast.KindBinaryExpression,
		shimast.KindConditionalExpression, shimast.KindAwaitExpression, shimast.KindPrefixUnaryExpression,
	}
}
