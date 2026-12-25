package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// changeSearch looks for code that can change an object or an array, also in the
// functions that the code calls. functions are the ones looked at: a function
// that calls itself changes no more than its body does.
type changeSearch struct {
	analyzer  *Analyzer
	functions map[*shimast.Node]bool
	// inFunction says that the code is one of a called function, where the read of
	// a field counts as a change: a getter can stand behind it.
	inFunction bool
}

// changesInCallback reports whether an argument is a function that can change a
// field or an element when it runs: it writes one, or it makes a call that can.
func (analyzer *Analyzer) changesInCallback(argument *shimast.Node) bool {
	return isFunctionExpression(skipOuter(argument)) && analyzer.canChange(argument)
}

// canChange reports whether code can change an object or an array. A variable
// that a nested function assigns is unknown at every read anyway.
func (analyzer *Analyzer) canChange(code *shimast.Node) bool {
	search := &changeSearch{analyzer: analyzer, functions: map[*shimast.Node]bool{}, inFunction: false}

	return search.inCode(code)
}

// changesNothing reports whether a call can change no object, apart from what
// its arguments do when they are evaluated.
func (analyzer *Analyzer) changesNothing(call *shimast.Node) bool {
	search := &changeSearch{analyzer: analyzer, functions: map[*shimast.Node]bool{}, inFunction: false}

	return !search.inCall(call) && !slices.ContainsFunc(call.Arguments(), analyzer.changesInCallback)
}

// changesInLoop reports whether an iteration of a loop can change an object: a
// statement, or a call of an array method that runs its callback as a loop.
func (analyzer *Analyzer) changesInLoop(loop *shimast.Node) bool {
	if loop.Kind == shimast.KindCallExpression {
		return slices.ContainsFunc(loop.Arguments(), analyzer.canChange)
	}

	return analyzer.canChange(loop)
}

// inCode reports whether code can change an object or an array.
func (search *changeSearch) inCode(code *shimast.Node) bool {
	if search.inNode(code) {
		return true
	}

	changes := false

	code.ForEachChild(func(part *shimast.Node) bool {
		changes = search.inCode(part)

		return changes
	})

	return changes
}

// inNode is inCode for a node without its parts: a write, a call, and the code
// that JavaScript runs for an operator, an iteration or a read.
func (search *changeSearch) inNode(node *shimast.Node) bool {
	if node.Kind == shimast.KindCallExpression {
		return search.inCall(node)
	}

	return runsUnknownCode(node) || writesMember(node) || search.analyzer.runsIterator(node) ||
		search.analyzer.runsAccessor(node) || search.analyzer.runsConversion(node) ||
		search.inFunction && search.analyzer.readsField(node)
}

// runsUnknownCode reports whether a node runs code the search does not follow,
// or removes a field.
func runsUnknownCode(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindDeleteExpression, shimast.KindNewExpression, shimast.KindTaggedTemplateExpression,
		shimast.KindAwaitExpression, shimast.KindYieldExpression, shimast.KindJsxOpeningElement,
		shimast.KindJsxSelfClosingElement:
		return true
	case shimast.KindVariableDeclarationList:
		return node.Flags&shimast.NodeFlagsUsing != noFlags
	case shimast.KindForOfStatement:
		return isForAwait(node)
	default:
		return false
	}
}

// runsIterator reports whether a node takes the elements of a value that is no
// array and no text.
func (analyzer *Analyzer) runsIterator(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindSpreadElement, shimast.KindForOfStatement:
		return !analyzer.iteratesPlainly(node.Expression())
	case shimast.KindArrayBindingPattern:
		return !analyzer.iteratesPlainly(node)
	default:
		return false
	}
}

// runsAccessor reports whether a node can run a getter or a setter.
func (analyzer *Analyzer) runsAccessor(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindPropertyAccessExpression:
		return analyzer.isAccessor(node.Name()) || isWriteTarget(node)
	case shimast.KindElementAccessExpression:
		return isWriteTarget(node) || analyzer.hasAccessor(node.Expression())
	case shimast.KindObjectBindingPattern:
		return analyzer.hasAccessor(node)
	case shimast.KindSpreadAssignment:
		return analyzer.hasAccessor(node.Expression())
	default:
		return false
	}
}

// readsField reports whether a node reads a field that the project declares. The
// type does not say whether the object has a getter there.
func (analyzer *Analyzer) readsField(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindPropertyAccessExpression:
		return isField(analyzer.checker.GetSymbolAtLocation(node.Name()))
	case shimast.KindElementAccessExpression, shimast.KindSpreadAssignment:
		return analyzer.hasField(node.Expression())
	case shimast.KindObjectBindingPattern:
		return analyzer.hasField(node)
	default:
		return false
	}
}

// isField reports whether a symbol is a field, and not one of the standard
// library.
func isField(symbol *shimast.Symbol) bool {
	return symbol == nil || symbol.Flags()&shimast.SymbolFlagsProperty != noFlags &&
		(symbol.ValueDeclaration() == nil || !isStandardLibraryFile(sourceFileOf(symbol.ValueDeclaration())))
}

// hasField reports whether an object that is no array has a field.
func (analyzer *Analyzer) hasField(object *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(object)

	return current != nil && !analyzer.isArrayLike(current) && slices.ContainsFunc(
		analyzer.checker.GetPropertiesOfType(current), isField,
	)
}

// runsConversion reports whether an operator or a template literal can run the
// code of an object that it converts to a number or a text.
func (analyzer *Analyzer) runsConversion(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindTemplateSpan:
		return !analyzer.isPrimitive(node.Expression())
	case shimast.KindBinaryExpression:
		return analyzer.convertsObject(node.AsBinaryExpression())
	case shimast.KindPrefixUnaryExpression:
		return node.AsPrefixUnaryExpression().Operator != shimast.KindExclamationToken &&
			!analyzer.isPrimitive(node.AsPrefixUnaryExpression().Operand)
	default:
		return false
	}
}

// writesMember reports whether a node assigns a field or an element.
func writesMember(node *shimast.Node) bool {
	assigned := assignedExpression(node)
	if assigned == nil {
		return false
	}

	writes := false

	forEachTarget(assigned, func(target *shimast.Node) {
		writes = writes || target.Kind == shimast.KindPropertyAccessExpression ||
			target.Kind == shimast.KindElementAccessExpression
	})

	return writes
}

// inCall reports whether a call can change an object, apart from what the
// functions written in it do. It cannot for a method of Math, Number or Date, a
// method of a number, a text or a boolean, a modelled method of an array, and a
// function of the project whose code changes nothing.
func (search *changeSearch) inCall(call *shimast.Node) bool {
	analyzer := search.analyzer
	callee := skipOuter(call.Expression())

	if function := analyzer.calledFunction(call, callee); function != nil {
		if search.functions[function] {
			return false
		}

		search.functions[function] = true
		inCaller := search.inFunction
		search.inFunction = true
		changes := !isPlainFunction(function) || search.inCode(function)
		search.inFunction = inCaller

		return changes
	}

	return analyzer.libraryObject(call, callee) == "" && !analyzer.isInlinedForEach(call) &&
		analyzer.changesInMethod(call, callee)
}

// changesInMethod is inCall for a method of a value.
func (analyzer *Analyzer) changesInMethod(call, callee *shimast.Node) bool {
	name := accessedName(callee)
	if name == nil || !analyzer.isGlobalLibrary(name) {
		return true
	}

	if _, isScalar := analyzer.sortOfType(callee.Expression()); isScalar {
		return slices.ContainsFunc(call.Arguments(), func(argument *shimast.Node) bool {
			return !isFunctionExpression(skipOuter(argument)) && !analyzer.arePlainArguments([]*shimast.Node{argument})
		})
	}

	return !analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(callee.Expression())) ||
		callee.Kind != shimast.KindPropertyAccessExpression || !isArrayPropertyRead(callee) ||
		name.Text() == toSortedMethod && !isSortedByWrittenFunction(call)
}

// isSortedByWrittenFunction reports whether a call of toSorted has a comparator
// that is written in it, so that its code is searched with the call. Without a
// comparator toSorted converts the elements to texts, and one given by its name
// can change them.
func isSortedByWrittenFunction(call *shimast.Node) bool {
	return len(call.Arguments()) > settings.FirstArgument &&
		isFunctionExpression(skipOuter(call.Arguments()[settings.FirstArgument]))
}

// calledFunction is the function of the project that a call runs, or nil when
// another one could run.
func (analyzer *Analyzer) calledFunction(call, callee *shimast.Node) *shimast.Node {
	if call.Kind != shimast.KindCallExpression || callee.Kind != shimast.KindIdentifier {
		return nil
	}

	signature := analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil || signature.Declaration().Body() == nil {
		return nil
	}

	function := signature.Declaration()
	if !analyzer.isProjectFile(sourceFileOf(function)) || !analyzer.isNameOf(callee, function) {
		return nil
	}

	return function
}

// isNameOf reports whether a name always stands for a function: it is the one of
// its declaration, or of a constant that holds it.
func (analyzer *Analyzer) isNameOf(name, function *shimast.Node) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(name)
	if symbol != nil {
		symbol = analyzer.checker.SkipAlias(symbol)
	}

	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}

	declaration := symbol.ValueDeclaration()
	if declaration.Kind == shimast.KindFunctionDeclaration {
		return declaration == function
	}

	return declaration.Kind == shimast.KindVariableDeclaration && isConstantDeclaration(declaration) &&
		declaration.Initializer() != nil && skipOuter(declaration.Initializer()) == function
}

// isPrimitive reports whether an expression is never an object: converting an
// object to a number or a text runs its methods.
func (analyzer *Analyzer) isPrimitive(expression *shimast.Node) bool {
	return isPrimitiveType(analyzer.checker.GetTypeAtLocation(expression))
}

func isPrimitiveType(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return false
	case current.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		return !slices.ContainsFunc(current.Types(), func(member *shimchecker.Type) bool {
			return !isPrimitiveType(member)
		})
	default:
		return current.Flags()&primitiveFlags != noFlags
	}
}

// convertsObject reports whether a binary operator can run the code of an
// object: a conversion to a number or a text, instanceof, or the iterator of the
// value a pattern takes apart.
func (analyzer *Analyzer) convertsObject(expression *shimast.BinaryExpression) bool {
	switch operator := expression.OperatorToken.Kind; operator {
	case shimast.KindInstanceOfKeyword:
		return true
	case shimast.KindEqualsToken:
		return skipOuter(expression.Left).Kind == shimast.KindArrayLiteralExpression &&
			!analyzer.iteratesPlainly(expression.Right) ||
			skipOuter(expression.Left).Kind == shimast.KindObjectLiteralExpression &&
				analyzer.hasAccessor(expression.Right)
	case shimast.KindCommaToken, shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken,
		shimast.KindQuestionQuestionToken, shimast.KindEqualsEqualsEqualsToken,
		shimast.KindExclamationEqualsEqualsToken, shimast.KindInKeyword, shimast.KindAmpersandAmpersandEqualsToken,
		shimast.KindBarBarEqualsToken, shimast.KindQuestionQuestionEqualsToken:
		return false
	default:
		return !analyzer.isPrimitive(expression.Left) || !analyzer.isPrimitive(expression.Right)
	}
}

// iteratesPlainly reports whether taking the elements of a value runs no code of
// the project: it is an array or a text.
func (analyzer *Analyzer) iteratesPlainly(node *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(node)

	return current != nil &&
		(analyzer.isArrayLike(current) || current.Flags()&shimchecker.TypeFlagsStringLike != noFlags)
}

// isAccessor reports whether a name is one of a getter or a setter.
func (analyzer *Analyzer) isAccessor(name *shimast.Node) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(name)

	return symbol != nil && symbol.Flags()&shimast.SymbolFlagsAccessor != noFlags
}

// hasAccessor reports whether an object has a getter or a setter, or can have
// one: its type is not known.
func (analyzer *Analyzer) hasAccessor(object *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(object)
	if current == nil || current.Flags()&(shimchecker.TypeFlagsAny|shimchecker.TypeFlagsUnknown) != noFlags {
		return true
	}

	if analyzer.isArrayLike(current) {
		return false
	}

	return slices.ContainsFunc(analyzer.checker.GetPropertiesOfType(current), func(property *shimast.Symbol) bool {
		return property.Flags()&shimast.SymbolFlagsAccessor != noFlags
	})
}
