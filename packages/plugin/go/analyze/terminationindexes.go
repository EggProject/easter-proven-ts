package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// givesNumber reports whether an expression is proven to give a number when the program
// runs, and not only by its type: behind an assertion, the text "length" can have the type
// number. An index that is a number names an element, and no other member of a list. An
// annotation is a proof only where the emitted code checks the value: at the entry and at the
// exit of a function. A field, an element and a local variable get no such check, and the !
// of maybe! is none either.
func (analyzer *Analyzer) givesNumber(expression *shimast.Node) bool {
	return analyzer.givesNumberIn(expression, map[*shimast.Symbol]bool{})
}

// givesNumberIn is givesNumber. It takes a variable that it meets again as proven: the
// other values of this variable decide.
func (analyzer *Analyzer) givesNumberIn(expression *shimast.Node, seen map[*shimast.Symbol]bool) bool {
	if outerAssertion(expression) != nil {
		return false
	}

	expression = skipOuter(expression)
	current := analyzer.checker.GetTypeAtLocation(expression)

	return isNumberLike(current) && analyzer.calculatesNumber(expression, seen)
}

func isNumberLike(current *shimchecker.Type) bool {
	return current != nil && current.Flags()&shimchecker.TypeFlagsNumberLike != noFlags
}

// calculatesNumber is givesNumberIn for an expression whose form shows the number.
func (analyzer *Analyzer) calculatesNumber(expression *shimast.Node, seen map[*shimast.Symbol]bool) bool {
	switch expression.Kind {
	case shimast.KindNumericLiteral, shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression:
		return true
	case shimast.KindBinaryExpression:
		return analyzer.operatorGivesNumber(expression.AsBinaryExpression(), seen)
	case shimast.KindConditionalExpression:
		return analyzer.givesNumberIn(expression.AsConditionalExpression().WhenTrue, seen) &&
			analyzer.givesNumberIn(expression.AsConditionalExpression().WhenFalse, seen)
	case shimast.KindIdentifier:
		return analyzer.variableHoldsNumber(expression, seen)
	case shimast.KindCallExpression:
		return analyzer.callGivesNumber(expression)
	default:
		return analyzer.readsSize(expression)
	}
}

// callGivesNumber reports whether a call gives a number: a function of the project, whose
// result is checked, or one of the library that is declared to give a number. In
// numbers.reduce(callback) the type is only that of the elements.
func (analyzer *Analyzer) callGivesNumber(call *shimast.Node) bool {
	if function := analyzer.projectCallee(call); function != nil {
		return isCode(codeOfOverload(function)) && function.Type() != nil && isNumberLike(
			analyzer.checker.GetTypeAtLocation(function.Type()))
	}

	declaration := analyzer.declarationOfCall(call)

	return declaration != nil && analyzer.callsStandardLibrary(call) && declaration.Type() != nil &&
		declaration.Type().Kind == shimast.KindNumberKeyword
}

// operatorGivesNumber is givesNumberIn for an operator with two sides. Only + joins texts,
// and only =, a comma and the logical operators give one side as it is: every other
// operator whose result has the type number calculates one.
func (analyzer *Analyzer) operatorGivesNumber(
	operation *shimast.BinaryExpression, seen map[*shimast.Symbol]bool,
) bool {
	switch operation.OperatorToken.Kind {
	case shimast.KindCommaToken, shimast.KindEqualsToken:
		return analyzer.givesNumberIn(operation.Right, seen)
	case shimast.KindPlusToken, shimast.KindPlusEqualsToken, shimast.KindBarBarToken, shimast.KindBarBarEqualsToken,
		shimast.KindAmpersandAmpersandToken, shimast.KindAmpersandAmpersandEqualsToken,
		shimast.KindQuestionQuestionToken, shimast.KindQuestionQuestionEqualsToken:
		return analyzer.givesNumberIn(operation.Left, seen) && analyzer.givesNumberIn(operation.Right, seen)
	default:
		return true
	}
}

// variableHoldsNumber reports whether every value that the program gives to a variable is
// proven to be a number.
func (analyzer *Analyzer) variableHoldsNumber(name *shimast.Node, seen map[*shimast.Symbol]bool) bool {
	symbol := analyzer.variableOf(name)
	if symbol == nil || symbol.ValueDeclaration() == nil || analyzer.memberIndex().narrowed[symbol] {
		return false
	}

	if seen[symbol] {
		return true
	}

	seen[symbol] = true

	return analyzer.startsAsNumber(symbol.ValueDeclaration(), seen) &&
		!slices.ContainsFunc(analyzer.usesOf(symbol), func(use *shimast.Node) bool {
			return isWriteTarget(use) && !analyzer.writesNumber(use, seen)
		})
}

// startsAsNumber reports whether a parameter with a type, or the value in a declaration, is
// proven to be a number.
func (analyzer *Analyzer) startsAsNumber(declaration *shimast.Node, seen map[*shimast.Symbol]bool) bool {
	switch declaration.Kind {
	case shimast.KindParameter:
		return declaration.Type() != nil && declaration.Name().Kind == shimast.KindIdentifier
	case shimast.KindVariableDeclaration:
		return declaration.Initializer() != nil && analyzer.givesNumberIn(declaration.Initializer(), seen)
	default:
		return false
	}
}

// writesNumber reports whether a write of a variable gives it a number.
func (analyzer *Analyzer) writesNumber(use *shimast.Node, seen map[*shimast.Symbol]bool) bool {
	switch write := withOuter(use).Parent; write.Kind {
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression:
		return true
	case shimast.KindBinaryExpression:
		return !isDefaultInPattern(write) && analyzer.operatorGivesNumber(write.AsBinaryExpression(), seen)
	default:
		return false
	}
}
