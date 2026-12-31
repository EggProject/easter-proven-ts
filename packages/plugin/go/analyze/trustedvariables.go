package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// variableUses are the places of the project that name a variable that can be trusted.
type variableUses struct {
	names map[*shimast.Symbol][]*shimast.Node
	// evaluates is set when a text is run, which can name every variable.
	evaluates bool
}

// trustedVariable reports whether the declared type of a variable always
// holds when a function that is not its own starts: a variable of a module or a
// function of the project that is declared as an object or an array and starts
// with a new value, where every place that names it is proven to neither hold it
// under another name nor change it where the change is not proven. A place whose
// form is not listed here ends the trust, and so does an export: whoever gets the
// module as an object (import *, require, a loader the project does not show) can
// change the value without naming the variable. Every function that changes the
// value is proven to leave it with its declared type.
func (analyzer *Analyzer) trustedVariable(symbol *shimast.Symbol) bool {
	if !analyzer.ownership || symbol == nil {
		return false
	}

	known, found := analyzer.trusted[symbol]
	if !found {
		known = analyzer.isFollowedVariable(symbol) && analyzer.startsTrusted(symbol.ValueDeclaration()) &&
			analyzer.usesKeep(symbol)
		analyzer.trusted[symbol] = known
	}

	return known
}

// isFollowedVariable reports whether a symbol is a variable of the project with a declared
// type that is not exported where it is declared.
func (analyzer *Analyzer) isFollowedVariable(symbol *shimast.Symbol) bool {
	if symbol == nil || symbol.ValueDeclaration() == nil ||
		symbol.ValueDeclaration().Kind != shimast.KindVariableDeclaration || symbol.ValueDeclaration().Type() == nil {
		return false
	}

	statement := symbol.ValueDeclaration().Parent.Parent

	return statement.ModifierFlags()&shimast.ModifierFlagsExport == noFlags &&
		statement.Kind == shimast.KindVariableStatement && analyzer.isProjectFile(sourceFileOf(statement))
}

// startsTrusted reports whether a variable is declared as an object or an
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
	uses := analyzer.usesOfVariables()

	return !uses.evaluates &&
		all(uses.names[symbol], func(name *shimast.Node) bool {
			return analyzer.useKeeps(name) || analyzer.isReported(name)
		})
}

func (analyzer *Analyzer) usesOfVariables() *variableUses {
	if analyzer.variableUses != nil {
		return analyzer.variableUses
	}

	analyzer.variableUses = &variableUses{
		names: map[*shimast.Symbol][]*shimast.Node{}, evaluates: false,
	}

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) {
			analyzer.collectUses(file.AsNode())
		}
	}

	return analyzer.variableUses
}

func (analyzer *Analyzer) collectUses(node *shimast.Node) {
	if isTypeNode(node) && node.Kind != shimast.KindExpressionWithTypeArguments {
		return
	}

	uses := analyzer.variableUses

	if node.Kind == shimast.KindIdentifier {
		uses.collectName(node, analyzer)
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		analyzer.collectUses(child)

		return false
	})
}

func (uses *variableUses) collectName(name *shimast.Node, analyzer *Analyzer) {
	if name.Text() == evalFunction {
		uses.evaluates = true
	}

	symbol := analyzer.valueSymbol(name)
	if !analyzer.isFollowedVariable(symbol) {
		return
	}

	uses.names[symbol] = append(uses.names[symbol], name)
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
	case shimast.KindExpressionStatement:
		return true
	case shimast.KindBinaryExpression:
		return isEquality(parent.AsBinaryExpression().OperatorToken.Kind) || analyzer.replacementKeeps(placed)
	case shimast.KindSpreadElement, shimast.KindSpreadAssignment, shimast.KindForOfStatement:
		return parent.Expression() == placed.child && (!analyzer.holdsReferences(node) || analyzer.isKeptPart(node))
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
		analyzer.isReplacement(placed.parent.AsBinaryExpression().Right) && isProvenPlace(placed.parent)
}

// isReplacement reports whether an expression makes an object or an array that nothing else
// holds. What the variable held before can go into its new value, which takes its place.
func (analyzer *Analyzer) isReplacement(node *shimast.Node) bool {
	for node.Kind == shimast.KindParenthesizedExpression {
		node = node.Expression()
	}

	switch node.Kind {
	case shimast.KindArrayLiteralExpression:
		return all(node.Elements(), analyzer.isReplacingPart)
	case shimast.KindObjectLiteralExpression:
		return all(node.Properties(), analyzer.isReplacingPart)
	case shimast.KindConditionalExpression:
		choice := node.AsConditionalExpression()

		return analyzer.isReplacement(choice.WhenTrue) && analyzer.isReplacement(choice.WhenFalse)
	case shimast.KindCallExpression:
		return analyzer.makesSeparate(node) || analyzer.mapsToNew(node)
	default:
		return analyzer.isNewValue(node)
	}
}

func (analyzer *Analyzer) isReplacingPart(part *shimast.Node) bool {
	switch part.Kind {
	case shimast.KindPropertyAssignment:
		return analyzer.isReplacement(part.Initializer())
	case shimast.KindSpreadAssignment, shimast.KindSpreadElement:
		return !analyzer.holdsReferences(part.Expression()) || analyzer.isKeptPart(part.Expression())
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression, shimast.KindConditionalExpression,
		shimast.KindCallExpression:
		return analyzer.isReplacement(part)
	default:
		return analyzer.isNewPart(part)
	}
}

// isKeptPart reports whether a spread copies a variable, or a part of it, into the new value of
// the same variable: state = { ...state, names: [...state.names, name] }.
func (analyzer *Analyzer) isKeptPart(spread *shimast.Node) bool {
	named := skipOuter(spread)
	for named.Kind == shimast.KindPropertyAccessExpression {
		named = skipOuter(named.Expression())
	}

	around := spread.Parent
	for around != nil && slices.Contains(literalForms(), around.Kind) {
		around = around.Parent
	}

	if named.Kind != shimast.KindIdentifier || around == nil || around.Kind != shimast.KindBinaryExpression {
		return false
	}

	assigned := around.AsBinaryExpression().Left

	return isAssignedTarget(assigned) && assigned.Kind == shimast.KindIdentifier &&
		analyzer.valueSymbol(assigned) == analyzer.valueSymbol(named)
}

// literalForms are the forms that stand between a value in a literal and the literal.
func literalForms() []shimast.Kind {
	return []shimast.Kind{
		shimast.KindSpreadElement, shimast.KindSpreadAssignment, shimast.KindPropertyAssignment,
		shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression, shimast.KindParenthesizedExpression,
	}
}

// mapsToNew reports whether a call is values.map(...) of the standard library with an arrow
// function that makes a new value of each element.
func (analyzer *Analyzer) mapsToNew(call *shimast.Node) bool {
	if !isMethodCall(call, mapMethod) || len(call.Arguments()) != singleArgument ||
		!analyzer.callsStandardLibrary(call) {
		return false
	}

	callback := skipOuter(call.Arguments()[settings.FirstElement])

	return callback.Kind == shimast.KindArrowFunction && analyzer.onlyReadsParameters(callback) &&
		analyzer.isReplacement(callback.Body())
}

// onlyReadsParameters reports whether an arrow function only reads values that are no objects
// from its parameters.
func (analyzer *Analyzer) onlyReadsParameters(function *shimast.Node) bool {
	return all(function.Parameters(), func(parameter *shimast.Node) bool {
		symbol := analyzer.valueSymbol(parameter.Name())

		return parameter.Name().Kind == shimast.KindIdentifier && symbol != nil && parameter.Initializer() == nil &&
			analyzer.onlyReads(function.Body(), symbol, nil)
	})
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
		value.outlasts(analyzer, call, functionAround(call))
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
		// What the function gives back can hold a part of the object, or be the object.
		return !analyzer.keepsResult(call) || analyzer.givesNoPart(call, given, function.name)
	case standardChanges:
		return !analyzer.keepsResult(call) && analyzer.changeKeeps(call, given)
	default:
		return false
	}
}

// givesNoPart reports whether a method that reads an object gives back something without a
// part of it.
func (analyzer *Analyzer) givesNoPart(call, given *shimast.Node, method string) bool {
	return isCalledOn(call, given) && method != valueOfMethod &&
		(!analyzer.holdsReferences(given) || analyzer.mapsToNew(call))
}

// valueOfMethod gives back the object it is called on.
const valueOfMethod = "valueOf"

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
// value that is no object from it, or copies an object that holds no other one.
func (analyzer *Analyzer) readsPlainValue(node *shimast.Node) bool {
	if node.Parent.Kind == shimast.KindSpreadAssignment {
		return !analyzer.holdsReferences(node)
	}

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
		argument.Kind == shimast.KindArrowFunction &&
			(analyzer.getsNoObject(argument) || analyzer.onlyReadsParameters(argument))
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
