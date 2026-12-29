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

// keysOfPackage finds the names that end with a number.
type keysOfPackage struct {
	analyzer *Analyzer
	// asked are the variables on the way, because a counter can be made from itself.
	asked map[*shimast.Symbol]bool
}

// endsWithNumber reports whether a key is a number, or a text with a number at its end.
// Among the objects whose functions the proofs know, only Math has such names, and no use
// of Math that can write a member is harmless.
func (analyzer *Analyzer) endsWithNumber(key *shimast.Node) bool {
	keys := &keysOfPackage{analyzer: analyzer, asked: map[*shimast.Symbol]bool{}}

	return keys.isNumber(key)
}

func (keys *keysOfPackage) isNumber(node *shimast.Node) bool {
	node = skipOuter(node)

	switch node.Kind {
	case shimast.KindNumericLiteral, shimast.KindPostfixUnaryExpression:
		return true
	case shimast.KindPrefixUnaryExpression:
		return node.AsPrefixUnaryExpression().Operator != shimast.KindExclamationToken
	case shimast.KindBinaryExpression:
		return keys.isCalculated(node.AsBinaryExpression())
	case shimast.KindIdentifier:
		return keys.isCounter(node)
	default:
		return false
	}
}

func (keys *keysOfPackage) isCalculated(expression *shimast.BinaryExpression) bool {
	switch expression.OperatorToken.Kind {
	case shimast.KindMinusToken, shimast.KindAsteriskToken, shimast.KindSlashToken, shimast.KindPercentToken,
		shimast.KindAmpersandToken, shimast.KindBarToken, shimast.KindLessThanLessThanToken,
		shimast.KindGreaterThanGreaterThanToken, shimast.KindGreaterThanGreaterThanGreaterThanToken:
		return true
	case shimast.KindPlusToken, shimast.KindEqualsToken, shimast.KindPlusEqualsToken:
		return keys.isNumber(expression.Right)
	default:
		return false
	}
}

// isCounter reports whether a variable has only numbers as its values.
func (keys *keysOfPackage) isCounter(name *shimast.Node) bool {
	symbol := keys.analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil {
		return false
	}

	if keys.asked[symbol] {
		return true
	}

	keys.asked[symbol] = true

	declaration := onlyDeclarationIn(sourceFileOf(name), symbol)
	if declaration == nil || !keys.beginsAsNumber(declaration) {
		return false
	}

	uses := keys.analyzer.usesIn(sourceFileOf(name)).written[name.Text()]

	return !slices.ContainsFunc(uses, func(use *shimast.Node) bool {
		return use != declaration.Name() && keys.analyzer.symbolOfUse(use) == symbol &&
			isWritten(use) && !keys.isNumber(uncastPlace(use).parent)
	})
}

// beginsAsNumber reports whether the declaration of a variable gives it a number, or no
// value, which is no name of a member either.
func (keys *keysOfPackage) beginsAsNumber(declaration *shimast.Node) bool {
	if declaration.Kind != shimast.KindVariableDeclaration {
		return false
	}

	if declaration.Initializer() != nil {
		return keys.isNumber(declaration.Initializer())
	}

	return declaration.Parent.Parent.Kind != shimast.KindForInStatement &&
		declaration.Parent.Parent.Kind != shimast.KindForOfStatement
}

// isOwnSymbol reports whether a key is a symbol that a file of the package makes and keeps,
// as const token = Symbol.for("token") does.
func (analyzer *Analyzer) isOwnSymbol(key *shimast.Node) bool {
	made := analyzer.originOf(key)
	if made.Kind != shimast.KindCallExpression {
		return false
	}

	callee := made.Expression()
	if callee.Kind == shimast.KindPropertyAccessExpression && isNamed(callee.Name(), "for") {
		callee = callee.Expression()
	}

	return isNamed(callee, "Symbol") && analyzer.isUseOfGlobal(callee)
}

// isCaller reports whether a member is a function that calls the one before the point.
func isCaller(member *shimast.Node) bool {
	return slices.Contains([]string{bindMethod, "call", "apply"}, textOfKey(keyOfAccess(member)))
}
