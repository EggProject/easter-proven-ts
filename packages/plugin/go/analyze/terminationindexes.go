package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// givesNumber reports whether an expression is proven to give a number when the program
// runs, and not only by its type: behind an assertion, the text "length" can have the type
// number. An index that is a number names an element, and no other member of a list.
func (analyzer *Analyzer) givesNumber(expression *shimast.Node) bool {
	return analyzer.givesNumberIn(expression, map[*shimast.Symbol]bool{})
}

// givesNumberIn is givesNumber. It takes a variable that it meets again as proven: the
// other values of this variable decide.
func (analyzer *Analyzer) givesNumberIn(expression *shimast.Node, seen map[*shimast.Symbol]bool) bool {
	current := analyzer.checker.GetTypeAtLocation(expression)
	if current == nil || current.Flags()&shimchecker.TypeFlagsNumberLike == noFlags ||
		outerAssertion(expression) != nil {
		return false
	}

	expression = skipOuter(expression)

	return analyzer.calculatesNumber(expression, seen) || analyzer.trustOf(expression).checked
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
		return analyzer.callsStandardLibrary(expression)
	default:
		return analyzer.readsSize(expression)
	}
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
	if symbol == nil || symbol.ValueDeclaration() == nil ||
		symbol.ValueDeclaration().Kind != shimast.KindVariableDeclaration {
		return false
	}

	if seen[symbol] {
		return true
	}

	seen[symbol] = true

	first := symbol.ValueDeclaration().Initializer()
	if first == nil || !analyzer.givesNumberIn(first, seen) {
		return false
	}

	return !slices.ContainsFunc(analyzer.usesOf(symbol), func(use *shimast.Node) bool {
		return isWriteTarget(use) && !analyzer.writesNumber(use, seen)
	})
}

// writesNumber reports whether a write of a variable gives it a number.
func (analyzer *Analyzer) writesNumber(use *shimast.Node, seen map[*shimast.Symbol]bool) bool {
	switch write := withOuter(use).Parent; write.Kind {
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression:
		return true
	case shimast.KindBinaryExpression:
		return analyzer.operatorGivesNumber(write.AsBinaryExpression(), seen)
	default:
		return false
	}
}
