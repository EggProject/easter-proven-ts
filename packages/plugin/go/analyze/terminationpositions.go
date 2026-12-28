package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	execMethod    = "exec"
	indexOfMethod = "indexOf"
	// lastIndexField is where a regular expression with the flag g or y goes on.
	lastIndexField = "lastIndex"
)

// movesPosition reports whether every round of a loop searches the same text for the
// next place behind the last one, and the condition asks whether one was found. The
// position is an integer below the length of the text, and it rises in every round.
func (prover *prover) movesPosition(loop, part *shimast.Node) bool {
	if variable := prover.askedPosition(part); variable != nil {
		if search := prover.analyzer.onlyWrite(loop, variable); search != nil {
			return prover.analyzer.searchesBehind(loop, search, variable)
		}
	}

	if variable := prover.askedMatch(part); variable != nil {
		if search := prover.analyzer.onlyWrite(loop, variable); search != nil {
			return prover.analyzer.matchesBehind(loop, search)
		}
	}

	return false
}

// writtenVariable is the variable that an expression reads, also behind the = that
// gives it its value there, or nil.
func (analyzer *Analyzer) writtenVariable(expression *shimast.Node) *shimast.Symbol {
	expression = skipOuter(expression)
	if expression.Kind == shimast.KindBinaryExpression &&
		expression.AsBinaryExpression().OperatorToken.Kind == shimast.KindEqualsToken {
		return analyzer.variableOf(expression.AsBinaryExpression().Left)
	}

	return analyzer.variableOf(expression)
}

// askedPosition is the variable that a condition asks for a position: it is false for
// -1, which indexOf gives when it finds nothing. It is nil for any other condition.
func (prover *prover) askedPosition(condition *shimast.Node) *shimast.Symbol {
	if sides := lessThan(condition); sides.smaller != nil {
		least, isNumber := signedNumber(sides.smaller)
		if isNumber && (least > nothingFound || least == nothingFound && !sides.canBeEqual) {
			return prover.analyzer.writtenVariable(sides.larger)
		}

		return nil
	}

	return prover.analyzer.differentFromNothingFound(condition)
}

// differentFromNothingFound is the variable that a condition compares with -1 by !== or
// !=, or nil.
func (analyzer *Analyzer) differentFromNothingFound(condition *shimast.Node) *shimast.Symbol {
	for _, pair := range differentSides(condition) {
		if number, isNumber := signedNumber(pair[settings.SecondArgument]); isNumber && number == nothingFound {
			return analyzer.writtenVariable(pair[settings.FirstArgument])
		}
	}

	return nil
}

// nothingFound is what indexOf gives when the text does not contain the other one.
const nothingFound = -1

// askedMatch is the variable that a condition asks for a match: it is false for null,
// which exec gives when it finds nothing. It is nil for any other condition.
func (prover *prover) askedMatch(condition *shimast.Node) *shimast.Symbol {
	condition = skipOuter(condition)

	for _, pair := range differentSides(condition) {
		none := skipOuter(pair[settings.SecondArgument])
		isLoose := condition.AsBinaryExpression().OperatorToken.Kind == shimast.KindExclamationEqualsToken

		if none.Kind == shimast.KindNullKeyword ||
			isLoose && none.Kind == shimast.KindIdentifier && prover.isUndefinedIdentifier(none) {
			return prover.analyzer.writtenVariable(pair[settings.FirstArgument])
		}
	}

	if condition.Kind == shimast.KindIdentifier || condition.Kind == shimast.KindBinaryExpression {
		return prover.analyzer.writtenVariable(condition)
	}

	return nil
}

// differentSides are the two sides of a comparison with !== or !=, in both orders.
func differentSides(condition *shimast.Node) [][]*shimast.Node {
	condition = skipOuter(condition)
	if condition.Kind != shimast.KindBinaryExpression || !slices.Contains([]shimast.Kind{
		shimast.KindExclamationEqualsEqualsToken, shimast.KindExclamationEqualsToken,
	}, condition.AsBinaryExpression().OperatorToken.Kind) {
		return nil
	}

	sides := condition.AsBinaryExpression()

	return [][]*shimast.Node{{sides.Left, sides.Right}, {sides.Right, sides.Left}}
}

// signedNumber is the number of a literal, also of one with a minus in front of it.
func signedNumber(expression *shimast.Node) (float64, bool) {
	expression = skipOuter(expression)
	if expression.Kind == shimast.KindPrefixUnaryExpression &&
		expression.AsPrefixUnaryExpression().Operator == shimast.KindMinusToken {
		number, isNumber := literalNumber(expression.AsPrefixUnaryExpression().Operand)

		return -number, isNumber
	}

	return literalNumber(expression)
}

// onlyWrite is the call whose result every round of a loop gives a variable, when the
// loop has no other write of it and no other function writes it, or nil. The condition
// asks for each result then, before the next one replaces it.
func (analyzer *Analyzer) onlyWrite(loop *shimast.Node, variable *shimast.Symbol) *shimast.Node {
	declaration := variable.ValueDeclaration()
	if declaration == nil || !standsBeside(loop, declaration) || len(variable.Declarations()) != singleDeclaration {
		return nil
	}

	search := analyzer.onlyAssignment(loop, variable)
	if search == nil || !everyRound(loop, func(node *shimast.Node) bool { return node == search }) {
		return nil
	}

	call := skipOuter(search.AsBinaryExpression().Right)
	if call.Kind != shimast.KindCallExpression || hidesArguments(call) || !analyzer.callsStandardLibrary(call) ||
		analyzer.searchListReplacements().texts {
		return nil
	}

	return call
}

// onlyAssignment is the assignment with = in the rounds of a loop that gives a variable
// its value, when no other code writes the variable while the loop runs, or nil.
func (analyzer *Analyzer) onlyAssignment(loop *shimast.Node, variable *shimast.Symbol) *shimast.Node {
	var search *shimast.Node

	for _, use := range analyzer.usesOf(variable) {
		if !isWriteTarget(use) || standsBeside(loop, use) {
			continue
		}

		assignment := withOuter(use).Parent
		if outerFunction(use) != outerFunction(loop) || search != nil ||
			assignment.Kind != shimast.KindBinaryExpression ||
			assignment.AsBinaryExpression().OperatorToken.Kind != shimast.KindEqualsToken {
			return nil
		}

		search = assignment
	}

	return search
}

// standsBeside reports whether code of the function around a loop runs outside of the
// rounds of the loop.
func standsBeside(loop, code *shimast.Node) bool {
	return outerFunction(code) == outerFunction(loop) && !repeatsIn(loop, code)
}

// repeatsIn reports whether code belongs to the rounds of a loop. What a for statement
// has in front of its condition runs once.
func repeatsIn(loop, code *shimast.Node) bool {
	return isInside(code, loop) && (loop.Kind != shimast.KindForStatement ||
		loop.AsForStatement().Initializer == nil || !isInside(code, loop.AsForStatement().Initializer))
}

// searchesBehind reports whether a call is text.indexOf(search, position + step) for a
// text that stays the same, a search that is not empty and a step of at least 1. The
// result is -1 or a position from the start on, which is at least 0 and rises, because
// the search is not empty and lies in the text
// (https://tc39.es/ecma262/multipage/text-processing.html#sec-string.prototype.indexof).
func (analyzer *Analyzer) searchesBehind(loop, call *shimast.Node, position *shimast.Symbol) bool {
	const argumentsOfSearch = 2

	if !isMethodCall(call, indexOfMethod) || len(call.Arguments()) != argumentsOfSearch ||
		!analyzer.staysText(loop, skipOuter(call.Expression()).Expression()) ||
		analyzer.lengthOfConstant(call.Arguments()[settings.FirstArgument]) == settings.EmptyLength {
		return false
	}

	if !analyzer.isBehind(skipOuter(call.Arguments()[settings.SecondArgument]), position) {
		return false
	}

	analyzer.guardType(skipOuter(call.Expression()).Expression(), isText)

	return true
}

// isBehind reports whether an expression is the sum of a position and a step of at
// least 1, in any order.
func (analyzer *Analyzer) isBehind(start *shimast.Node, position *shimast.Symbol) bool {
	if start.Kind != shimast.KindBinaryExpression ||
		start.AsBinaryExpression().OperatorToken.Kind != shimast.KindPlusToken {
		return false
	}

	sides := start.AsBinaryExpression()

	return analyzer.variableOf(sides.Left) == position && analyzer.isStep(sides.Right) ||
		analyzer.variableOf(sides.Right) == position && analyzer.isStep(sides.Left)
}

// isStep reports whether an expression is a number of at least 1 that is known: a
// literal, or the length of a constant text that is not empty.
func (analyzer *Analyzer) isStep(expression *shimast.Node) bool {
	expression = skipOuter(expression)
	if expression.Kind == shimast.KindPropertyAccessExpression && expression.Name().Text() == lengthProperty {
		return analyzer.lengthOfConstant(expression.Expression()) > settings.EmptyLength
	}

	const smallestStep = 1

	number, isNumber := literalNumber(expression)

	return isNumber && number >= smallestStep
}

// isNamedConstant reports whether a declaration, which can be nil, gives a constant with
// a name of its own a value.
func isNamedConstant(declaration *shimast.Node) bool {
	return declaration != nil && declaration.Kind == shimast.KindVariableDeclaration &&
		isConstantDeclaration(declaration) && declaration.Name().Kind == shimast.KindIdentifier &&
		declaration.Initializer() != nil
}

// lengthOfConstant is the length of the text of a literal, or of a constant that a
// literal gives its value, and 0 for everything else.
func (analyzer *Analyzer) lengthOfConstant(expression *shimast.Node) int {
	expression = skipOuter(expression)

	if symbol := analyzer.variableOf(expression); symbol != nil {
		declaration := symbol.ValueDeclaration()
		if !isNamedConstant(declaration) {
			return settings.EmptyLength
		}

		expression = skipOuter(declaration.Initializer())
	}

	if expression.Kind != shimast.KindStringLiteral && expression.Kind != shimast.KindNoSubstitutionTemplateLiteral {
		return settings.EmptyLength
	}

	return len(expression.Text())
}

// staysText reports whether an expression is a text that is the same in every round. That
// the value is a text says only its type; guardType makes the emitted code check it.
func (analyzer *Analyzer) staysText(loop, expression *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(expression)

	return current != nil && current.Flags()&shimchecker.TypeFlagsStringLike != noFlags &&
		analyzer.growthIn(loop).isFixed(analyzer.variableOf(expression))
}

// matchesBehind reports whether a call is pattern.exec(text) for a text that stays the
// same and a constant regular expression of the same call of the function that nothing
// else in the loop uses. With the flag g or y such a call begins at lastIndex, a match
// sets lastIndex to its end, and a call without a match gives null
// (https://tc39.es/ecma262/multipage/text-processing.html#sec-regexpbuiltinexec). A
// match that is not empty ends behind the place where the search began.
func (analyzer *Analyzer) matchesBehind(loop, call *shimast.Node) bool {
	if !isMethodCall(call, execMethod) || len(call.Arguments()) != singleArgument ||
		!analyzer.staysText(loop, call.Arguments()[settings.FirstArgument]) {
		return false
	}

	if !analyzer.isOwnPattern(loop, skipOuter(call.Expression()).Expression()) {
		return false
	}

	analyzer.guardType(call.Arguments()[settings.FirstArgument], isText)

	return true
}

// isOwnPattern reports whether an expression in a loop names a constant in front of it
// with a regular expression that never matches the empty text, and nothing else in the
// loop uses this constant.
func (analyzer *Analyzer) isOwnPattern(loop, receiver *shimast.Node) bool {
	pattern := analyzer.variableOf(receiver)
	if pattern == nil || !isNamedConstant(pattern.ValueDeclaration()) {
		return false
	}

	declaration := pattern.ValueDeclaration()
	expression := skipOuter(declaration.Initializer())

	if expression.Kind != shimast.KindRegularExpressionLiteral || !standsBeside(loop, declaration) {
		return false
	}

	return alwaysMoves(expression.Text()) && analyzer.everyUse(pattern, func(use *shimast.Node) bool {
		return use == declaration.Name() || use == skipOuter(receiver) ||
			standsBeside(loop, use) && keepsPattern(use)
	})
}

// keepsPattern reports whether a use of a regular expression gives it to nothing and
// leaves its expression as it is: compile would replace it.
func keepsPattern(use *shimast.Node) bool {
	access := withOuter(use).Parent

	return access.Kind == shimast.KindPropertyAccessExpression && access.Expression() == withOuter(use) &&
		(access.Name().Text() == lastIndexField && callOf(access) == nil ||
			slices.Contains([]string{execMethod, "test"}, access.Name().Text()) && callOf(access) != nil)
}
