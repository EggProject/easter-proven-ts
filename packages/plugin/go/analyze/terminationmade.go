package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// madeSearch looks whether a call of a function has made every value that an
// expression in this function can give. Then none of them is a value that the call got
// from its caller, because that one was there before.
type madeSearch struct {
	analyzer *Analyzer
	function *shimast.Node
	// variables are the ones that were looked at. One that gets its value from itself
	// holds only what its other values are.
	variables map[*shimast.Symbol]bool
	// maps are the variables of these whose elements were looked at: that the program has
	// made a Map does not say that it has made what stands in it.
	maps map[*shimast.Symbol]bool
}

func (analyzer *Analyzer) newMadeSearch(function *shimast.Node) *madeSearch {
	return &madeSearch{
		analyzer: analyzer, function: function, variables: map[*shimast.Symbol]bool{}, maps: map[*shimast.Symbol]bool{},
	}
}

// isMadeIn reports whether every value of an expression was made in the same call of a
// function, after its start.
func (analyzer *Analyzer) isMadeIn(expression, function *shimast.Node) bool {
	return analyzer.newMadeSearch(function).isMade(expression)
}

func (search *madeSearch) isMade(expression *shimast.Node) bool {
	if outerAssertion(expression) != nil {
		return false
	}

	switch expression = skipOuter(expression); expression.Kind {
	case shimast.KindNullKeyword:
		return true
	case shimast.KindIdentifier:
		return search.isMadeVariable(expression)
	case shimast.KindConditionalExpression:
		branches := expression.AsConditionalExpression()

		return search.areMade(branches.WhenTrue, branches.WhenFalse)
	case shimast.KindBinaryExpression:
		sides := expression.AsBinaryExpression()

		return slices.Contains([]shimast.Kind{
			shimast.KindQuestionQuestionToken, shimast.KindBarBarToken,
		}, sides.OperatorToken.Kind) && search.areMade(sides.Left, sides.Right)
	case shimast.KindCallExpression:
		return search.isMadeElement(expression) || search.analyzer.makesValue(expression)
	default:
		return search.analyzer.makesValue(expression)
	}
}

func (search *madeSearch) areMade(first, second *shimast.Node) bool {
	return search.isMade(first) && search.isMade(second)
}

// isMadeVariable reports whether a variable of the function, which this call has
// declared, gets only made values: from its declaration and from every assignment.
func (search *madeSearch) isMadeVariable(name *shimast.Node) bool {
	symbol := search.ownVariable(name)
	if symbol == nil {
		return false
	}

	if search.variables[symbol] {
		return true
	}

	search.variables[symbol] = true

	initializer := symbol.ValueDeclaration().Initializer()

	return (initializer == nil || search.isMade(initializer)) &&
		!slices.ContainsFunc(search.analyzer.usesOf(symbol), func(use *shimast.Node) bool {
			return isWriteTarget(use) && !search.assignsMade(use)
		})
}

// ownVariable is the variable that a name in the function stands for, when the same
// call of the function has declared it, or nil. A function inside of it can run in a
// later call, unless a method of a list calls it at once.
func (search *madeSearch) ownVariable(name *shimast.Node) *shimast.Symbol {
	symbol := search.analyzer.variableOf(name)
	if symbol == nil || symbol.ValueDeclaration() == nil || len(symbol.Declarations()) != singleDeclaration {
		return nil
	}

	declaration := symbol.ValueDeclaration()
	if !declaresOneVariable(declaration) && !isRestVariable(declaration) ||
		outerFunction(declaration) != search.function || !search.analyzer.runsWith(name, declaration) {
		return nil
	}

	return symbol
}

// declaresOneVariable reports whether a declaration gives one variable the value behind it or none.
func declaresOneVariable(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindVariableDeclaration && declaration.Name().Kind == shimast.KindIdentifier &&
		declaration.Parent.Kind == shimast.KindVariableDeclarationList && !takesElements(declaration.Parent.Parent)
}

// isRestVariable reports whether a declaration is that of rest in const [first, ...rest] = values.
func isRestVariable(declaration *shimast.Node) bool {
	return isRestOfList(declaration) && declaration.Name().Kind == shimast.KindIdentifier &&
		declaration.Parent.Parent.Kind == shimast.KindVariableDeclaration
}

// assignsMade reports whether a place writes a made value into a variable with =, ??=,
// ||= or &&=. A pattern or a loop takes its values from somewhere else.
func (search *madeSearch) assignsMade(use *shimast.Node) bool {
	use = withOuter(use)

	assignment := use.Parent
	if assignment.Kind != shimast.KindBinaryExpression || assignment.AsBinaryExpression().Left != use ||
		isDefaultInPattern(assignment) {
		return false
	}

	return search.isMade(assignment.AsBinaryExpression().Right)
}

// isMadeElement reports whether a call is groups.get(key) of a Map that this call of
// the function has made without elements, and that gets only made values: every use of
// it reads it, or is groups.set(key, value) with such a value.
func (search *madeSearch) isMadeElement(call *shimast.Node) bool {
	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression || callee.Name().Text() != getMethod {
		return false
	}

	symbol := search.ownVariable(callee.Expression())
	if symbol == nil || !search.analyzer.isEmptyMap(symbol) ||
		search.analyzer.replacedOperationOf(callee.Expression(), getMethod, setMethod) != "" {
		return false
	}

	if search.maps[symbol] {
		return true
	}

	search.maps[symbol], search.variables[symbol] = true, true
	mentions := search.analyzer.newMentionSearch()

	return !slices.ContainsFunc(search.analyzer.usesOf(symbol), func(use *shimast.Node) bool {
		switch mentions.useOf(use) {
		case readsValue, returnsValue:
			return !search.analyzer.runsWith(use, symbol.ValueDeclaration())
		case growsValue:
			return !search.setsMade(use)
		default:
			return true
		}
	})
}

// isEmptyMap reports whether a constant holds a Map of the library that its
// declaration makes without elements.
func (analyzer *Analyzer) isEmptyMap(symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()
	if !isConstantDeclaration(declaration) || declaration.Initializer() == nil ||
		outerAssertion(declaration.Initializer()) != nil {
		return false
	}

	made := skipOuter(declaration.Initializer())

	return made.Kind == shimast.KindNewExpression && len(made.Arguments()) == settings.EmptyLength &&
		analyzer.makesPlainObject(made) && skipOuter(made.Expression()).Text() == mapTypeName
}

// setsMade reports whether a use of a Map is the statement groups.set(key, value) with
// a made value.
func (search *madeSearch) setsMade(use *shimast.Node) bool {
	const argumentsOfSetting = 2

	access := withOuter(use).Parent
	call := listedCallOf(access)

	return call != nil && access.Kind == shimast.KindPropertyAccessExpression && access.Name().Text() == setMethod &&
		len(call.Arguments()) == argumentsOfSetting && !hidesArguments(call) &&
		search.isMade(call.Arguments()[settings.SecondArgument])
}

// staysInside reports whether every value of an expression was made in this call of a
// function and stays in the variables that hold it while a loop runs, such as the lists in
// const groups = new Map<string, string[]>(): then no other expression stands for one.
func (analyzer *Analyzer) staysInside(expression, other, loop *shimast.Node) bool {
	function := outerFunction(loop)
	search := analyzer.newMadeSearch(function)

	if function == nil || !search.isMade(expression) || holdsOutsideFunctions(other, search.isHolder) {
		return false
	}

	return search.keepsAllUntil(analyzer.outermostLoop(loop, function).End())
}

// outermostLoop is the outermost loop around a loop in a function, or the loop itself.
func (analyzer *Analyzer) outermostLoop(loop, function *shimast.Node) *shimast.Node {
	for around := analyzer.loopAround(loop); around != nil && isInside(around, function); {
		loop, around = around, analyzer.loopAround(around)
	}

	return loop
}

// keepsAllUntil reports whether every use of the variables before a position keeps their
// values. The uses in other functions count wherever they stand.
func (search *madeSearch) keepsAllUntil(end int) bool {
	for symbol := range search.variables {
		if !search.analyzer.everyMention(symbol, func(use *shimast.Node) bool {
			return outerFunction(use) == search.function && use.Pos() >= end || search.keeps(use)
		}) {
			return false
		}
	}

	return true
}

// isHolder reports whether an expression names one of the variables that were looked at.
func (search *madeSearch) isHolder(expression *shimast.Node) bool {
	symbol := search.analyzer.variableOf(expression)

	return symbol != nil && search.variables[symbol]
}

// keeps reports whether the place of an expression gives its value to nothing but the
// variables that were looked at, and to the caller at the end.
func (search *madeSearch) keeps(expression *shimast.Node) bool {
	node := withOuter(expression)
	parent := node.Parent

	switch parent.Kind {
	case shimast.KindVariableDeclaration:
		return parent.Name() == node || search.isHolder(parent.Name())
	case shimast.KindReturnStatement, shimast.KindExpressionStatement, shimast.KindIfStatement,
		shimast.KindTypeOfExpression:
		return true
	case shimast.KindBinaryExpression:
		return search.keepsOperand(parent, node)
	case shimast.KindConditionalExpression:
		return parent.AsConditionalExpression().Condition == node || search.keeps(parent)
	case shimast.KindCallExpression:
		return search.setsInHolder(parent, node)
	default:
		return search.keepsMember(parent, node)
	}
}

func (search *madeSearch) keepsOperand(operation, operand *shimast.Node) bool {
	sides := operation.AsBinaryExpression()

	switch sides.OperatorToken.Kind {
	case shimast.KindEqualsToken, shimast.KindQuestionQuestionEqualsToken, shimast.KindBarBarEqualsToken:
		return search.isHolder(sides.Left) && (sides.Left == operand || sides.Right == operand) &&
			withOuter(operation).Parent.Kind == shimast.KindExpressionStatement
	case shimast.KindQuestionQuestionToken, shimast.KindBarBarToken:
		return search.keeps(operation)
	default:
		_, isEquality := equalityOperators()[sides.OperatorToken.Kind]

		return isEquality
	}
}

// keepsMember is keeps for the object of an access: a member that is no object, a method of
// the library that gets no function and whose result is dropped or is no object, and what
// groups.get(key) gives where that stays inside.
func (search *madeSearch) keepsMember(access, object *shimast.Node) bool {
	if !isMemberAccess(access) || access.Expression() != object {
		return false
	}

	analyzer := search.analyzer
	call := callOf(access)

	if call == nil {
		return analyzer.isPrimitive(access)
	}

	if analyzer.useOfMember(access) == sharesValue ||
		slices.ContainsFunc(call.Arguments(), analyzer.mayBeFunction) {
		return false
	}

	return withOuter(call).Parent.Kind == shimast.KindExpressionStatement || analyzer.isPrimitive(call) ||
		access.Kind == shimast.KindPropertyAccessExpression && access.Name().Text() == getMethod && search.keeps(call)
}

// setsInHolder reports whether a call is groups.set(key, value) for one of the variables.
func (search *madeSearch) setsInHolder(call, value *shimast.Node) bool {
	return isMethodCall(call, setMethod) && slices.Contains(call.Arguments(), value) &&
		search.isHolder(skipOuter(call.Expression()).Expression()) &&
		withOuter(call).Parent.Kind == shimast.KindExpressionStatement
}
