package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A catch block runs only when the try block threw. What cannot throw is a short list:
// literals, names that have their value, and operators on numbers, texts and booleans.
// Everything else can, every call too, because the engine itself throws a RangeError when
// its stack is full.

// hasUnseenThrow reports whether code can throw at a place at which the prover noted no
// exception while it ran the code.
func (prover *prover) hasUnseenThrow(code *shimast.Node) bool {
	if code.Kind == shimast.KindThrowStatement || prover.seenThrowing[code] {
		return code.ForEachChild(prover.hasUnseenThrow)
	}

	if shimast.IsFunctionLike(code) || shimast.IsPartOfTypeNode(code) {
		return false
	}

	return prover.canThrowItself(code) || code.ForEachChild(prover.hasUnseenThrow)
}

// canThrowItself reports whether a node can throw apart from the nodes in it.
func (prover *prover) canThrowItself(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindNumericLiteral, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral,
		shimast.KindTrueKeyword, shimast.KindFalseKeyword, shimast.KindNullKeyword, shimast.KindBigIntLiteral,
		shimast.KindArrowFunction, shimast.KindFunctionExpression, shimast.KindFunctionDeclaration,
		shimast.KindParenthesizedExpression, shimast.KindAsExpression, shimast.KindSatisfiesExpression,
		shimast.KindNonNullExpression, shimast.KindTypeAssertionExpression, shimast.KindConditionalExpression,
		shimast.KindVoidExpression, shimast.KindTypeOfExpression, shimast.KindExpressionStatement,
		shimast.KindVariableStatement, shimast.KindVariableDeclarationList, shimast.KindVariableDeclaration,
		shimast.KindBlock, shimast.KindIfStatement, shimast.KindReturnStatement, shimast.KindThrowStatement,
		shimast.KindBreakStatement, shimast.KindContinueStatement, shimast.KindEmptyStatement,
		shimast.KindDebuggerStatement, shimast.KindLabeledStatement, shimast.KindSwitchStatement,
		shimast.KindCaseBlock, shimast.KindCaseClause, shimast.KindDefaultClause, shimast.KindTryStatement,
		shimast.KindCatchClause, shimast.KindWhileStatement, shimast.KindDoStatement, shimast.KindForStatement,
		shimast.KindInterfaceDeclaration, shimast.KindTypeAliasDeclaration:
		return node.Kind == shimast.KindVariableDeclarationList && node.Flags&shimast.NodeFlagsUsing != noFlags
	case shimast.KindIdentifier:
		return prover.canBeTooEarly(node)
	case shimast.KindBinaryExpression:
		return prover.canOperatorThrow(node.AsBinaryExpression())
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression:
		return prover.canUnaryThrow(node)
	default:
		return !isOperatorToken(node)
	}
}

// canUnaryThrow is canOperatorThrow for an operator with one operand.
func (prover *prover) canUnaryThrow(node *shimast.Node) bool {
	if isIncrement(node) {
		operand := unaryOperand(node)

		return !prover.isPlainOperand(operand) || !isIdentifier(operand)
	}

	unary := node.AsPrefixUnaryExpression()

	return unary.Operator != shimast.KindExclamationToken && !prover.isPlainOperand(unary.Operand)
}

// isOperatorToken reports whether a node is the token of an operator, which is no code.
func isOperatorToken(node *shimast.Node) bool {
	return node.Kind >= shimast.KindFirstToken && node.Kind <= shimast.KindLastToken &&
		node.Kind != shimast.KindIdentifier
}

func isIdentifier(node *shimast.Node) bool { return skipOuter(node).Kind == shimast.KindIdentifier }

// canOperatorThrow reports whether an operator itself can throw: an object can run code when
// it is converted, a bigint throws when it meets a number, a text can get too long, and a
// member that is written can have a setter or be frozen.
func (prover *prover) canOperatorThrow(expression *shimast.BinaryExpression) bool {
	operator := expression.OperatorToken.Kind

	switch {
	case isAssignmentOperator(operator) && !isIdentifier(expression.Left):
		return true
	case keepsOperands(operator):
		return false
	case slices.Contains([]shimast.Kind{shimast.KindInKeyword, shimast.KindInstanceOfKeyword}, operator):
		return true
	case slices.Contains([]shimast.Kind{shimast.KindPlusToken, shimast.KindPlusEqualsToken}, operator):
		return !prover.isNumeric(expression.Left) || !prover.isNumeric(expression.Right)
	default:
		return !prover.isPlainOperand(expression.Left) || !prover.isPlainOperand(expression.Right)
	}
}

// keepsOperands reports whether an operator takes its operands as they are.
func keepsOperands(operator shimast.Kind) bool {
	return slices.Contains([]shimast.Kind{
		shimast.KindEqualsToken, shimast.KindCommaToken, shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken,
		shimast.KindQuestionQuestionToken, shimast.KindEqualsEqualsEqualsToken,
		shimast.KindExclamationEqualsEqualsToken, shimast.KindAmpersandAmpersandEqualsToken,
		shimast.KindBarBarEqualsToken, shimast.KindQuestionQuestionEqualsToken,
	}, operator)
}

// isPlainOperand reports whether an operand is a number, a text or a boolean by its type.
func (prover *prover) isPlainOperand(operand *shimast.Node) bool {
	return prover.hasOnly(operand,
		shimchecker.TypeFlagsNumberLike|shimchecker.TypeFlagsStringLike|shimchecker.TypeFlagsBooleanLike)
}

func (prover *prover) isNumeric(operand *shimast.Node) bool {
	return prover.hasOnly(operand, shimchecker.TypeFlagsNumberLike)
}

func (prover *prover) hasOnly(operand *shimast.Node, flags shimchecker.TypeFlags) bool {
	current := prover.analyzer.checker.GetTypeAtLocation(operand)

	return current != nil && all(prover.analyzer.unionParts(current), func(part *shimchecker.Type) bool {
		return part.Flags()&flags != noFlags
	})
}

// canBeTooEarly reports whether a name can be read before its declaration has run, which
// throws a ReferenceError: a let, a const, a class or an import that is not declared above,
// in the same function.
func (prover *prover) canBeTooEarly(identifier *shimast.Node) bool {
	if isNameOnly(identifier) {
		return false
	}

	symbol := prover.symbolOf(identifier)
	if symbol == nil {
		return true
	}

	declaration := symbol.ValueDeclaration()

	switch {
	case declaration == nil:
		// undefined has no declaration, and an import has no value declaration.
		return len(symbol.Declarations()) > settings.EmptyLength
	case declaration.Kind == shimast.KindParameter, declaration.Kind == shimast.KindFunctionDeclaration,
		!prover.analyzer.isProjectFile(sourceFileOf(declaration)):
		return false
	case declaration.Kind != shimast.KindVariableDeclaration && declaration.Kind != shimast.KindBindingElement:
		return true
	default:
		return !isDeclaredBefore(declaration, identifier)
	}
}

// isNameOnly reports whether an identifier is the name of a declaration, a label or a member,
// and no expression.
func isNameOnly(identifier *shimast.Node) bool {
	parent := identifier.Parent

	switch parent.Kind {
	case shimast.KindVariableDeclaration, shimast.KindFunctionDeclaration, shimast.KindFunctionExpression:
		return parent.Name() == identifier
	case shimast.KindLabeledStatement, shimast.KindBreakStatement, shimast.KindContinueStatement:
		return true
	default:
		return false
	}
}

// isDeclaredBefore reports whether a variable has its declaration above a place of the same
// function, and not in another clause of a switch, which can be left out.
func isDeclaredBefore(declaration, place *shimast.Node) bool {
	if functionAround(declaration) != functionAround(place) || declaration.End() > place.Pos() {
		return false
	}

	isIn := func(around *shimast.Node) bool { return around.Pos() <= place.Pos() && place.End() <= around.End() }
	isClause := func(around *shimast.Node) bool {
		return around.Kind == shimast.KindCaseClause || around.Kind == shimast.KindDefaultClause
	}

	around := declaration.Parent
	for !isIn(around) && !isClause(around) {
		around = around.Parent
	}

	return isIn(around)
}
