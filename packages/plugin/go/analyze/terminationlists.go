package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// movesList reports whether a loop goes through a text (movesPosition), or empties or
// fills a list that only one variable holds: its condition asks for an element and every round takes one away, or its
// condition keeps the length below a limit and every round adds an element. pop and
// shift of an empty list take nothing away, and push without an argument or with a
// spread can add nothing
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.pop).
func (prover *prover) movesList(loop *shimast.Node) bool {
	condition := goesOnWhile(loop)
	if condition == nil || prover.analyzer.searchListReplacements().changed != "" {
		return false
	}

	return slices.ContainsFunc(conjunctsOf(condition), func(part *shimast.Node) bool {
		if prover.movesPosition(loop, part) {
			return true
		}

		if list := prover.analyzer.askedElement(part); list != nil {
			return prover.emptiesList(loop, list)
		}

		if variable := prover.askedVariable(part); variable != nil {
			return prover.takesElements(loop, variable)
		}

		smaller, limit, _ := lessThan(part)
		if smaller == nil {
			return false
		}

		list := prover.analyzer.lengthOwner(smaller)

		return list != nil && prover.fillsList(loop, list, limit)
	})
}

// goesOnWhile is the condition under which a loop goes on, or nil.
func goesOnWhile(loop *shimast.Node) *shimast.Node {
	if loop.Kind == shimast.KindDoStatement {
		return loop.AsDoStatement().Expression
	}

	return guardOf(loop)
}

// askedElement is the list that a condition asks for an element: values.length, or
// a comparison that is false for the length zero. It is nil for any other condition.
func (analyzer *Analyzer) askedElement(condition *shimast.Node) *shimast.Symbol {
	if list := analyzer.lengthOwner(condition); list != nil {
		return list
	}

	if smaller, larger, equal := lessThan(condition); smaller != nil {
		least, isNumber := literalNumber(smaller)
		if list := analyzer.lengthOwner(larger); list != nil && isNumber && (least > 0 || least == 0 && !equal) {
			return list
		}
	}

	condition = skipOuter(condition)
	if condition.Kind != shimast.KindBinaryExpression ||
		condition.AsBinaryExpression().OperatorToken.Kind != shimast.KindExclamationEqualsEqualsToken {
		return nil
	}

	sides := condition.AsBinaryExpression()
	for _, pair := range [][]*shimast.Node{{sides.Left, sides.Right}, {sides.Right, sides.Left}} {
		number, isNumber := literalNumber(pair[settings.SecondArgument])
		if list := analyzer.lengthOwner(pair[settings.FirstArgument]); list != nil && isNumber && number == 0 {
			return list
		}
	}

	return nil
}

// askedVariable is the variable that a condition asks for a value other than
// undefined, also where it assigns the variable, or nil.
func (prover *prover) askedVariable(condition *shimast.Node) *shimast.Symbol {
	condition = skipOuter(condition)
	if condition.Kind != shimast.KindBinaryExpression {
		return prover.analyzer.variableOf(condition)
	}

	sides := condition.AsBinaryExpression()

	switch sides.OperatorToken.Kind {
	case shimast.KindEqualsToken:
		return prover.analyzer.variableOf(sides.Left)
	case shimast.KindExclamationEqualsToken, shimast.KindExclamationEqualsEqualsToken:
		right := skipOuter(sides.Right)
		if right.Kind == shimast.KindIdentifier && prover.isUndefinedIdentifier(right) ||
			right.Kind == shimast.KindNullKeyword && sides.OperatorToken.Kind == shimast.KindExclamationEqualsToken {
			return prover.askedVariable(sides.Left)
		}
	default:
	}

	return nil
}

// takesElements reports whether a variable that a condition asks for a value gets
// the next element of one list in every round, and nothing else: pop and shift give
// undefined when the list has no element left.
func (prover *prover) takesElements(loop *shimast.Node, variable *shimast.Symbol) bool {
	analyzer := prover.analyzer

	var list *shimast.Symbol

	for _, use := range analyzer.usesOf(variable) {
		if !isWriteTarget(use) || functionAround(use) == functionAround(loop) && !isInside(use, loop) {
			continue
		}

		taken := analyzer.takenFrom(withOuter(use).Parent)
		if taken == nil || functionAround(use) != functionAround(loop) || list != nil && taken != list {
			return false
		}

		list = taken
	}

	found := analyzer.growthIn(loop)

	return list != nil && analyzer.isOnlyHolder(list, loop) && !found.enlarged[list] && !found.isAssigned(list) &&
		analyzer.everyRound(loop, func(node *shimast.Node) bool {
			return analyzer.takenFrom(node) == list && analyzer.variableOf(node.AsBinaryExpression().Left) == variable
		})
}

// takenFrom is the list whose element an assignment such as next = queue.shift()
// takes, or nil.
func (analyzer *Analyzer) takenFrom(assignment *shimast.Node) *shimast.Symbol {
	if assignment.Kind != shimast.KindBinaryExpression ||
		assignment.AsBinaryExpression().OperatorToken.Kind != shimast.KindEqualsToken {
		return nil
	}

	call := skipOuter(assignment.AsBinaryExpression().Right)
	if call.Kind != shimast.KindCallExpression || accessedName(skipOuter(call.Expression())) == nil {
		return nil
	}

	list := analyzer.variableOf(skipOuter(call.Expression()).Expression())
	if list == nil || !analyzer.isListCall(call, list, popMethod) && !analyzer.isListCall(call, list, shiftMethod) {
		return nil
	}

	return list
}

// emptiesList reports whether every round of a loop takes an element from a list
// and nothing adds one.
func (prover *prover) emptiesList(loop *shimast.Node, list *shimast.Symbol) bool {
	found := prover.analyzer.growthIn(loop)

	return prover.analyzer.isOnlyHolder(list, loop) && !found.enlarged[list] && !found.isAssigned(list) &&
		prover.analyzer.everyRound(loop, func(node *shimast.Node) bool {
			return prover.analyzer.isListCall(node, list, popMethod) || prover.analyzer.isListCall(node, list, shiftMethod)
		})
}

// fillsList reports whether every round of a loop adds an element to a list, nothing
// takes one away, and the limit in the condition is at most 2 ** 53 - 1.
func (prover *prover) fillsList(loop *shimast.Node, list *shimast.Symbol, limit *shimast.Node) bool {
	found := prover.analyzer.growthIn(loop)

	return prover.analyzer.isOnlyHolder(list, loop) && !found.shortened[list] && !found.isAssigned(list) &&
		prover.isReachable(found, limit) &&
		prover.analyzer.everyRound(loop, func(node *shimast.Node) bool {
			return (prover.analyzer.isListCall(node, list, pushMethod) ||
				prover.analyzer.isListCall(node, list, unshiftMethod)) &&
				slices.ContainsFunc(node.Arguments(), func(argument *shimast.Node) bool {
					return argument.Kind != shimast.KindSpreadElement
				})
		})
}

// isReachable reports whether a limit is a number that does not change in the loop
// and is at most 2 ** 53 - 1, so that a length reaches it: such a literal, the
// length of a value that gets no larger, or a variable that is proven to hold one.
func (prover *prover) isReachable(found *growth, limit *shimast.Node) bool {
	if number, isNumber := literalNumber(limit); isNumber {
		return number <= smt.LargestSafeInteger
	}

	if limit.Kind == shimast.KindPropertyAccessExpression && limit.Name().Text() == lengthProperty &&
		(prover.analyzer.isPrimitive(limit.Expression()) ||
			prover.analyzer.isArrayLike(prover.analyzer.checker.GetTypeAtLocation(limit.Expression()))) {
		return found.keepsSize(limit.Expression())
	}

	symbol := prover.analyzer.variableOf(limit)
	if symbol == nil || !found.isFixed(symbol) {
		return false
	}

	known, isKnown := prover.state[symbol]

	return isKnown && known.isScalar() && !known.mayBeAbsent() && known.term.Sort == smt.Float &&
		prover.proves(prover.allPositions(), prover.path,
			smt.Compare(settings.LessOrEqual, known.term, smt.Number(smt.LargestSafeInteger)))
}

// literalNumber is the number that a literal is.
func literalNumber(expression *shimast.Node) (float64, bool) {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindNumericLiteral {
		return 0, false
	}

	number, parseError := parseNumericLiteral(expression.Text())

	return number, parseError == nil
}

// isListCall reports whether a node calls a method of the list that a variable
// holds.
func (analyzer *Analyzer) isListCall(node *shimast.Node, list *shimast.Symbol, method string) bool {
	return isMethodCall(node, method) && analyzer.callsStandardLibrary(node) &&
		analyzer.variableOf(skipOuter(node.Expression()).Expression()) == list
}

// everyRound reports whether every round of a loop that comes back to its start
// evaluates a node that is asked for: it stands in the condition, the incrementor or
// a statement of the body behind which no branch leads past it. A statement that
// holds a continue can end the round before the ones behind it.
func (analyzer *Analyzer) everyRound(loop *shimast.Node, asked func(node *shimast.Node) bool) bool {
	if condition := goesOnWhile(loop); condition != nil && evaluates(condition, asked) {
		return true
	}

	if loop.Kind == shimast.KindForStatement && loop.AsForStatement().Incrementor != nil &&
		evaluates(loop.AsForStatement().Incrementor, asked) {
		return true
	}

	return runsAlways(loop.Statement(), loop, asked)
}

// runsAlways reports whether a statement evaluates a node that is asked for on every
// path that comes to its end.
func runsAlways(statement, loop *shimast.Node, asked func(node *shimast.Node) bool) bool {
	switch statement.Kind {
	case shimast.KindBlock:
		for _, part := range statement.AsBlock().Statements.Nodes {
			if runsAlways(part, loop, asked) {
				return true
			}

			if continues(part, loop) {
				return false
			}
		}

		return false
	case shimast.KindExpressionStatement, shimast.KindVariableStatement:
		return evaluates(statement, asked)
	case shimast.KindIfStatement:
		branches := statement.AsIfStatement()

		return evaluates(branches.Expression, asked) || branches.ElseStatement != nil &&
			runsAlways(branches.ThenStatement, loop, asked) && runsAlways(branches.ElseStatement, loop, asked)
	default:
		return false
	}
}

// continues reports whether a statement holds a continue that starts the next round
// of a loop.
func continues(statement, loop *shimast.Node) bool {
	if statement.Kind == shimast.KindContinueStatement && continuedLoop(statement) == loop {
		return true
	}

	found := false

	statement.ForEachChild(func(part *shimast.Node) bool {
		found = !shimast.IsFunctionLike(part) && continues(part, loop)

		return found
	})

	return found
}

// evaluates reports whether an expression evaluates a node that is asked for
// whatever its values are: not only on the right side of &&, || or ??, in a branch of
// ?:, behind ?. or in a function that is written there.
func evaluates(expression *shimast.Node, asked func(node *shimast.Node) bool) bool {
	if asked(expression) {
		return true
	}

	switch expression.Kind {
	case shimast.KindBinaryExpression:
		operator := expression.AsBinaryExpression().OperatorToken.Kind
		if operator == shimast.KindAmpersandAmpersandToken || operator == shimast.KindBarBarToken ||
			operator == shimast.KindQuestionQuestionToken || operator == shimast.KindAmpersandAmpersandEqualsToken ||
			operator == shimast.KindBarBarEqualsToken || operator == shimast.KindQuestionQuestionEqualsToken {
			return evaluates(expression.AsBinaryExpression().Left, asked)
		}
	case shimast.KindConditionalExpression:
		return evaluates(expression.AsConditionalExpression().Condition, asked)
	case shimast.KindBindingElement:
		return false
	default:
		if shimast.IsFunctionLike(expression) || expression.Flags&shimast.NodeFlagsOptionalChain != noFlags || isClass(expression) {
			return false
		}
	}

	found := false

	expression.ForEachChild(func(part *shimast.Node) bool {
		found = evaluates(part, asked)

		return found
	})

	return found
}
