package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// isExcluded reports whether the declared type of an expression shows that it does
// not give a value from outside of the project, or one that the library made: a
// number, a text or a boolean is no object, and a list of these holds no code of
// the project. The emitted checks refuse another value where it comes in, so only
// an assertion or any can hide an object behind such a type. What the project
// itself made is never excluded.
func (flow *programFlow) isExcluded(expression *shimast.Node, held *entity) bool {
	switch {
	case held.kind == outsideEntity && flow.given != nil:
		return flow.isCheckedPrimitive(expression)
	case held.kind == outsideEntity:
		return flow.isPlain(flow.graph.analyzer.checker.GetTypeAtLocation(expression)) && flow.isChecked(expression)
	case held.kind == libraryEntity || held.mixed:
		// Nothing checks a member again where it is read, and an assertion can stand where it
		// was written, so what the project itself put there stays.
		return !isMemberAccess(skipOuter(expression)) && flow.isCheckedPrimitive(expression)
	default:
		return false
	}
}

func (flow *programFlow) isCheckedPrimitive(expression *shimast.Node) bool {
	return flow.graph.analyzer.isPrimitive(expression) && flow.isChecked(expression)
}

// isTestedPrimitive reports whether a condition around a name that gets no other value shows
// that it holds no object: typeof value === "number". Whatever its type says, no value that
// passed the test has code
// (https://tc39.es/ecma262/multipage/ecmascript-language-expressions.html#sec-typeof-operator).
func (analyzer *Analyzer) isTestedPrimitive(name *shimast.Node) bool {
	if name.Kind != shimast.KindIdentifier || !analyzer.isPrimitive(name) {
		return false
	}

	symbol := analyzer.valueSymbol(name)
	if symbol == nil || !analyzer.standsBehindTypeOf(symbol, name) {
		return false
	}

	shows := func(shown shownCondition) bool { return analyzer.testsPrimitive(shown, symbol) }

	for node := name; node.Parent != nil; node = node.Parent {
		if slices.ContainsFunc(analyzer.conditionsBefore(node), shows) {
			return !analyzer.isAssignedAnywhere(symbol)
		}
	}

	return false
}

// standsBehindTypeOf reports whether typeof stands in front of a variable in the file of one of
// its names. Few variables have such a test, and the conditions in front of a name are all
// statements before it.
func (analyzer *Analyzer) standsBehindTypeOf(symbol *shimast.Symbol, name *shimast.Node) bool {
	known, found := analyzer.typeTested[symbol]
	if !found {
		places := analyzer.usesIn(sourceFileOf(name)).places[symbol]
		known = slices.ContainsFunc(places, func(place *shimast.Node) bool {
			return withOuter(place).Parent.Kind == shimast.KindTypeOfExpression
		})
		analyzer.typeTested[symbol] = known
	}

	return known
}

// testsPrimitive reports whether a condition that was true, or false, shows that a name holds
// a number, a text or another value that is no object.
func (analyzer *Analyzer) testsPrimitive(shown shownCondition, symbol *shimast.Symbol) bool {
	condition := skipOuter(shown.expression)

	if isNegation(condition) {
		return analyzer.testsPrimitive(shownCondition{
			expression: condition.AsPrefixUnaryExpression().Operand, isTrue: !shown.isTrue,
		}, symbol)
	}

	if condition.Kind != shimast.KindBinaryExpression {
		return false
	}

	sides := condition.AsBinaryExpression()

	switch operator := sides.OperatorToken.Kind; operator {
	case shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken:
		return shown.isTrue == (operator == shimast.KindAmpersandAmpersandToken) &&
			slices.ContainsFunc([]*shimast.Node{sides.Left, sides.Right}, func(side *shimast.Node) bool {
				return analyzer.testsPrimitive(shownCondition{expression: side, isTrue: shown.isTrue}, symbol)
			})
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindEqualsEqualsToken:
		return shown.isTrue && analyzer.namesPrimitive(sides, symbol)
	default:
		return !shown.isTrue && analyzer.namesPrimitive(sides, symbol) &&
			slices.Contains([]shimast.Kind{
				shimast.KindExclamationEqualsEqualsToken, shimast.KindExclamationEqualsToken,
			}, operator)
	}
}

// namesPrimitive reports whether an operator stands between typeof of a name and the text of a
// type without objects.
func (analyzer *Analyzer) namesPrimitive(sides *shimast.BinaryExpression, symbol *shimast.Symbol) bool {
	tested, name := skipOuter(sides.Left), skipOuter(sides.Right)
	if tested.Kind != shimast.KindTypeOfExpression {
		return false
	}

	value := skipOuter(tested.Expression())

	return value.Kind == shimast.KindIdentifier && analyzer.valueSymbol(value) == symbol && isWrittenText(name) &&
		slices.Contains([]string{"bigint", "boolean", "number", "string", "symbol"}, name.Text())
}

// exclusionsOf are the entities of a group that the type of an expression excludes.
func (flow *programFlow) exclusionsOf(expression *shimast.Node) groupFilter {
	return groupFilter{
		outside: flow.isExcluded(expression, flow.outside), library: flow.isExcluded(expression, flow.anyLibrary),
		packages: false, functions: false, classes: false, methods: false,
	}
}

// isPlain reports whether no value of a type can be an object with a method of the
// project. A list can, when a class of the project extends the list of the library.
func (flow *programFlow) isPlain(current *shimchecker.Type) bool {
	if current == nil || isPrimitiveType(current) {
		return current != nil
	}

	plain, found := flow.plain[current]
	if !found {
		plain = !flow.ownLists && flow.graph.analyzer.newTypeSearch().isPlain(current)
		flow.plain[current] = plain
	}

	return plain
}

// givesPrimitives reports whether a checked type says of a list that its elements are no
// objects, and that it has the iterator of the library.
func (flow *programFlow) givesPrimitives(list *shimast.Node) bool {
	current := flow.graph.analyzer.checker.GetTypeAtLocation(list)

	return flow.isChecked(list) && flow.isPlain(current) && !slices.ContainsFunc(
		flow.graph.analyzer.typeArguments(current),
		func(element *shimchecker.Type) bool { return !isPrimitiveType(element) },
	)
}

// isPlain reports whether a type holds nothing but lists and what is no object, at any
// depth. A list type that leads back to itself holds nothing else; one that is a longer
// type at every step counts as not plain.
func (search *typeSearch) isPlain(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return false
	case isPrimitiveType(current) || search.seen[current]:
		return true
	case !search.analyzer.isArrayLike(current):
		return false
	default:
		search.enter(current)
	}

	return !search.isEndless() && !slices.ContainsFunc(
		search.analyzer.typeArguments(current),
		func(element *shimchecker.Type) bool { return !search.isPlain(element) },
	)
}

// isChecked reports whether a value from outside has the declared type of an
// expression: every way to it goes through a declaration with a type, and through
// no assertion and no any.
func (flow *programFlow) isChecked(expression *shimast.Node) bool {
	switch expression.Kind {
	case shimast.KindParenthesizedExpression, shimast.KindNonNullExpression, shimast.KindSatisfiesExpression,
		shimast.KindAwaitExpression:
		return flow.isChecked(expression.Expression())
	case shimast.KindIdentifier:
		return flow.isCheckedName(expression)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return !isAnyType(flow.graph.analyzer.checker.GetTypeAtLocation(expression.Expression())) &&
			flow.isChecked(expression.Expression())
	case shimast.KindCallExpression:
		return flow.givesChecked(expression)
	case shimast.KindConditionalExpression:
		branches := expression.AsConditionalExpression()

		return flow.areChecked(branches.WhenTrue, branches.WhenFalse)
	case shimast.KindBinaryExpression:
		return flow.areChecked(expression.AsBinaryExpression().Left, expression.AsBinaryExpression().Right)
	case shimast.KindThisKeyword, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral,
		shimast.KindTemplateExpression, shimast.KindNumericLiteral, shimast.KindTrueKeyword, shimast.KindFalseKeyword,
		shimast.KindArrowFunction, shimast.KindFunctionExpression, shimast.KindRegularExpressionLiteral:
		return true
	default:
		return false
	}
}

func (flow *programFlow) areChecked(expressions ...*shimast.Node) bool {
	return !slices.ContainsFunc(expressions, func(expression *shimast.Node) bool {
		return !flow.isChecked(expression)
	})
}

// isCheckedName reports whether every declaration of a name states what it holds.
func (flow *programFlow) isCheckedName(name *shimast.Node) bool {
	checker := flow.graph.analyzer.checker
	symbol := checker.GetSymbolAtLocation(name)

	return symbol != nil && !slices.ContainsFunc(
		checker.SkipAlias(symbol).Declarations(),
		func(declaration *shimast.Node) bool { return !flow.isTyped(declaration) },
	)
}

// isTyped reports whether the checks see what a declaration gets: it states its
// type, or it is a constant with a checked value.
func (flow *programFlow) isTyped(declaration *shimast.Node) bool {
	for declaration.Kind == shimast.KindBindingElement {
		declaration = declaration.Parent.Parent
	}

	if declaration.Kind == shimast.KindParameter {
		return declaration.Type() != nil
	}

	if declaration.Kind != shimast.KindVariableDeclaration {
		return false
	}

	if declaration.Type() != nil {
		return true
	}

	return flow.isCheckedConstant(declaration)
}

// isCheckedConstant reports whether a declaration makes a constant with a checked value. Each
// one is asked once, because a constant can use the one before it twice. While the answer is
// not found, it is no, so a constant that leads back to itself is not checked.
func (flow *programFlow) isCheckedConstant(declaration *shimast.Node) bool {
	list := declaration.Parent
	if list.Flags&shimast.NodeFlagsConst == noFlags {
		return false
	}

	if typed, found := flow.typed[declaration]; found {
		return typed
	}

	value := declaration.Initializer()
	if list.Parent.Kind == shimast.KindForOfStatement {
		value = list.Parent.Expression()
	}

	flow.typed[declaration] = false
	flow.typed[declaration] = value != nil && flow.isChecked(value)

	return flow.typed[declaration]
}

// givesChecked reports whether a call gives a checked value: a function of the
// project checks what it returns, and a function of the library passes on what it
// gets.
func (flow *programFlow) givesChecked(call *shimast.Node) bool {
	signature := flow.graph.analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil {
		return false
	}

	declaration := signature.Declaration()
	if isCode(declaration) && !flow.isForeign(declaration) {
		return declaration.Type() != nil
	}

	if !isPlatformFile(sourceFileOf(declaration)) {
		return false
	}

	callee := skipOuter(call.Expression())
	if callee.Kind == shimast.KindPropertyAccessExpression && !flow.isChecked(callee.Expression()) {
		return false
	}

	return flow.areChecked(call.Arguments()...)
}

// isAnyType reports whether a type says nothing about a value.
func isAnyType(current *shimchecker.Type) bool {
	return current == nil || current.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags
}

// hasOwnLists reports whether a class of the project extends a list of the
// library, or something that is not known: a value from outside with the type of a
// list can be an object of that class.
func (analyzer *Analyzer) hasOwnLists(files []*shimast.SourceFile) bool {
	return slices.ContainsFunc(
		files,
		func(file *shimast.SourceFile) bool { return analyzer.extendsList(file.AsNode()) },
	)
}

func (analyzer *Analyzer) extendsList(node *shimast.Node) bool {
	if isClass(node) {
		if base := baseClause(node); base != nil {
			current := analyzer.checker.GetTypeAtLocation(base)
			if isAnyType(current) || analyzer.isArrayLike(current) {
				return true
			}
		}
	}

	return node.ForEachChild(analyzer.extendsList)
}
