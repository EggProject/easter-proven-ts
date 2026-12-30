package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// A member under a name that the program computes can be every member. This file finds the
// names that can be none of JavaScript. The type of a name is no proof of that, because
// nobody checks the JavaScript of a package against its types.

// keyOfAccess is the name after the point, or the expression in the brackets.
func keyOfAccess(access *shimast.Node) *shimast.Node {
	if access.Kind == shimast.KindPropertyAccessExpression {
		return access.Name()
	}

	return skipOuter(access.AsElementAccessExpression().ArgumentExpression)
}

// textOfKey is the name that a key shows, or "".
func textOfKey(key *shimast.Node) string {
	switch key.Kind {
	case shimast.KindIdentifier, shimast.KindPrivateIdentifier:
		if !isNameOfMember(key) && key.Parent.Kind != shimast.KindShorthandPropertyAssignment {
			return ""
		}

		return key.Text()
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral, shimast.KindNumericLiteral:
		return key.Text()
	default:
		return ""
	}
}

// endsWithNumber reports whether a key is a number, or a text with a number at its end.
// Among the objects whose functions the proofs know, only Math has such names, and no use
// of Math that can write a member is harmless.
func (analyzer *Analyzer) endsWithNumber(key *shimast.Node) bool {
	node := skipOuter(key)

	switch node.Kind {
	case shimast.KindNumericLiteral, shimast.KindPostfixUnaryExpression:
		return true
	case shimast.KindPrefixUnaryExpression:
		return node.AsPrefixUnaryExpression().Operator != shimast.KindExclamationToken
	case shimast.KindBinaryExpression:
		return analyzer.isCalculated(node.AsBinaryExpression())
	case shimast.KindIdentifier:
		return analyzer.isCounter(node)
	default:
		return false
	}
}

func (analyzer *Analyzer) isCalculated(expression *shimast.BinaryExpression) bool {
	switch expression.OperatorToken.Kind {
	case shimast.KindMinusToken, shimast.KindAsteriskToken, shimast.KindSlashToken, shimast.KindPercentToken,
		shimast.KindAmpersandToken, shimast.KindBarToken, shimast.KindLessThanLessThanToken,
		shimast.KindGreaterThanGreaterThanToken, shimast.KindGreaterThanGreaterThanGreaterThanToken:
		return true
	case shimast.KindPlusToken, shimast.KindEqualsToken, shimast.KindPlusEqualsToken:
		return analyzer.endsWithNumber(expression.Right)
	default:
		return false
	}
}

// isCounter reports whether a variable has only numbers as its values. A counter can be made
// from itself.
func (analyzer *Analyzer) isCounter(name *shimast.Node) bool {
	symbol := analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil {
		return false
	}

	return analyzer.common.numbers.answer(symbol, func() bool {
		declaration := onlyDeclarationIn(sourceFileOf(name), symbol)

		return declaration != nil && analyzer.beginsAsNumber(declaration) &&
			!slices.ContainsFunc(analyzer.usesOfVariable(declaration.Name()), func(use *shimast.Node) bool {
				return use != declaration.Name() && isWritten(use) &&
					!analyzer.endsWithNumber(uncastPlace(use).parent)
			})
	})
}

// beginsAsNumber reports whether the declaration of a variable gives it a number, or no
// value, which is no name of a member either.
func (analyzer *Analyzer) beginsAsNumber(declaration *shimast.Node) bool {
	if declaration.Kind != shimast.KindVariableDeclaration {
		return false
	}

	if declaration.Initializer() != nil {
		return analyzer.endsWithNumber(declaration.Initializer())
	}

	// The loop over an object or a list, and catch, give the variable a value of another kind.
	around := declaration.Parent.Parent.Kind

	return around == shimast.KindVariableStatement || around == shimast.KindForStatement
}

// isOwnSymbol reports whether a key is a symbol that a file of the package makes and keeps,
// as const token = Symbol.for("token") does.
func (analyzer *Analyzer) isOwnSymbol(key *shimast.Node) bool {
	made := analyzer.originOf(key)
	if made.Kind != shimast.KindCallExpression {
		return false
	}

	callee := made.Expression()
	if callee.Kind == shimast.KindPropertyAccessExpression && hasName(callee.Name(), "for") {
		callee = callee.Expression()
	}

	return hasName(callee, "Symbol") && analyzer.isUseOfGlobal(callee)
}

// isCaller reports whether a member is a function that calls the one before the point.
func isCaller(member *shimast.Node) bool {
	return slices.Contains([]string{bindMethod, "call", "apply"}, textOfKey(keyOfAccess(member)))
}
