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
}

// isMadeIn reports whether every value of an expression was made in the same call of a
// function, after its start.
func (analyzer *Analyzer) isMadeIn(expression, function *shimast.Node) bool {
	search := &madeSearch{analyzer: analyzer, function: function, variables: map[*shimast.Symbol]bool{}}

	return search.isMade(expression)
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

		return search.isMade(branches.WhenTrue) && search.isMade(branches.WhenFalse)
	case shimast.KindBinaryExpression:
		sides := expression.AsBinaryExpression()

		return slices.Contains([]shimast.Kind{
			shimast.KindQuestionQuestionToken, shimast.KindBarBarToken,
		}, sides.OperatorToken.Kind) && search.isMade(sides.Left) && search.isMade(sides.Right)
	case shimast.KindCallExpression:
		return search.isMadeElement(expression) || search.analyzer.makesValue(expression)
	default:
		return search.analyzer.makesValue(expression)
	}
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
	if declaration.Kind != shimast.KindVariableDeclaration || declaration.Name().Kind != shimast.KindIdentifier ||
		declaration.Parent.Kind != shimast.KindVariableDeclarationList ||
		declaration.Parent.Parent.Kind == shimast.KindForOfStatement ||
		declaration.Parent.Parent.Kind == shimast.KindForInStatement ||
		functionAround(declaration) != search.function || !search.analyzer.runsWith(name, declaration) {
		return nil
	}

	return symbol
}

// assignsMade reports whether a place writes a made value into a variable with =, ??=,
// ||= or &&=. A pattern or a loop takes its values from somewhere else.
func (search *madeSearch) assignsMade(use *shimast.Node) bool {
	use = withOuter(use)

	assignment := use.Parent
	if assignment.Kind != shimast.KindBinaryExpression || assignment.AsBinaryExpression().Left != use {
		return false
	}

	return search.isMade(assignment.AsBinaryExpression().Right)
}

// isMadeElement reports whether a call is groups.get(key) of a Map that this call of
// the function has made without elements, and that gets only made values: every use of
// it reads it, or is groups.set(key, value) with such a value.
func (search *madeSearch) isMadeElement(call *shimast.Node) bool {
	const getMethod = "get"

	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression || callee.Name().Text() != getMethod {
		return false
	}

	symbol := search.ownVariable(callee.Expression())
	if symbol == nil || !search.analyzer.isEmptyMap(symbol) ||
		search.analyzer.replacedOperationOf(callee.Expression()) != "" {
		return false
	}

	if search.variables[symbol] {
		return true
	}

	search.variables[symbol] = true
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
		skipOuter(made.Expression()).Text() == mapTypeName && analyzer.makesPlainObject(made)
}

// setsMade reports whether a use of a Map is the statement groups.set(key, value) with
// a made value.
func (search *madeSearch) setsMade(use *shimast.Node) bool {
	const (
		setMethod          = "set"
		argumentsOfSetting = 2
	)

	access := withOuter(use).Parent
	call := callOf(access)

	return call != nil && access.Kind == shimast.KindPropertyAccessExpression && access.Name().Text() == setMethod &&
		len(call.Arguments()) == argumentsOfSetting && !hidesArguments(call) &&
		search.isMade(call.Arguments()[settings.SecondArgument])
}
