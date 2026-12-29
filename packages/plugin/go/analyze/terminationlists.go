package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// movesList reports whether a loop goes through a text (movesPosition), or empties or
// fills a list that only one variable holds: its condition asks for an element and every
// round takes one away, or its condition keeps the length below a limit and every round
// adds an element. pop and
// shift of an empty list take nothing away, and push without an argument or with a
// spread can add nothing
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.pop).
func (prover *prover) movesList(loop *shimast.Node) bool {
	condition := goesOnWhile(loop)
	if condition == nil {
		return false
	}

	return slices.ContainsFunc(factsWhile(condition), func(fact shownFact) bool {
		return prover.movesPosition(loop, fact) || prover.movesToward(loop, fact) || prover.takesFromList(loop, fact)
	})
}

// movesToward reports whether every round of a loop brings a list closer to the state
// in which a fact of its condition does not hold.
func (prover *prover) movesToward(loop *shimast.Node, fact shownFact) bool {
	if read := fact.lengthAbove(settings.Zero, isLiteralAtLeast); read != nil {
		list := prover.analyzer.lengthOwner(read)

		return list != nil && prover.emptiesList(loop, list)
	}

	if variable := prover.givenVariable(fact, prover.isUndefinedName); variable != nil {
		return prover.takesElements(loop, variable) || prover.takesFromPath(loop, variable)
	}

	if !fact.compares() {
		return false
	}

	list := prover.analyzer.lengthOwner(fact.left)

	return list != nil && prover.fillsList(loop, list, fact.right)
}

// goesOnWhile is the condition under which a loop goes on, or nil.
func goesOnWhile(loop *shimast.Node) *shimast.Node {
	if loop.Kind == shimast.KindDoStatement {
		return loop.AsDoStatement().Expression
	}

	return guardOf(loop)
}

// takesElements reports whether a variable that a condition asks for a value gets
// the next element of one list in every round, and nothing else: pop and shift give
// undefined when the list has no element left.
func (prover *prover) takesElements(loop *shimast.Node, variable *shimast.Symbol) bool {
	analyzer := prover.analyzer
	found := analyzer.growthIn(loop)
	list := analyzer.onlySource(loop, variable)

	return list != nil && analyzer.isOnlyHolder(list, loop) && found.keepsEmptied(list) &&
		everyRound(loop, func(node *shimast.Node) bool {
			return analyzer.takenFrom(node) == list && analyzer.variableOf(node.AsBinaryExpression().Left) == variable
		})
}

// onlySource is the list whose elements every write of a variable that can run in a loop
// gives it, or nil.
func (analyzer *Analyzer) onlySource(loop *shimast.Node, variable *shimast.Symbol) *shimast.Symbol {
	var list *shimast.Symbol

	for _, use := range analyzer.usesOf(variable) {
		if !canWriteIn(use, loop) {
			continue
		}

		taken := analyzer.takenFrom(withOuter(use).Parent)
		if taken == nil || outerFunction(use) != outerFunction(loop) || list != nil && taken != list {
			return nil
		}

		list = taken
	}

	return list
}

// canWriteIn reports whether a use of a variable writes it, in a loop or in a function
// that can run during the loop.
func canWriteIn(use, loop *shimast.Node) bool {
	return isWriteTarget(use) && (outerFunction(use) != outerFunction(loop) || isInside(use, loop))
}

// takenFrom is the list whose element an assignment such as next = queue.shift()
// takes, or nil.
func (analyzer *Analyzer) takenFrom(assignment *shimast.Node) *shimast.Symbol {
	if !isPlainAssignment(assignment) || isDefaultInPattern(assignment) {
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

	return prover.analyzer.isOnlyHolder(list, loop) && found.keepsEmptied(list) &&
		everyRound(loop, func(node *shimast.Node) bool {
			return prover.analyzer.isListCall(node, list, popMethod) ||
				prover.analyzer.isListCall(node, list, shiftMethod)
		})
}

// fillsList reports whether every round of a loop adds an element to a list, nothing
// takes one away, and a list can get as long as the limit in the condition.
func (prover *prover) fillsList(loop *shimast.Node, list *shimast.Symbol, limit *shimast.Node) bool {
	found := prover.analyzer.growthIn(loop)

	return prover.analyzer.isOnlyHolder(list, loop) && !found.shortened[list] && !found.isAssigned(list) &&
		(prover.isReachable(found, limit, longestLength) || prover.canBeReached(found, limit)) &&
		everyRound(loop, func(node *shimast.Node) bool {
			return (prover.analyzer.isListCall(node, list, pushMethod) ||
				prover.analyzer.isListCall(node, list, unshiftMethod)) &&
				slices.ContainsFunc(node.Arguments(), func(argument *shimast.Node) bool {
					return argument.Kind != shimast.KindSpreadElement
				})
		})
}

// isReachable reports whether a limit is a number that does not change in the loop
// and is at most the longest length of what the loop fills, so that the length reaches it:
// such a literal, the length of a value that gets no larger, or a variable that is proven to
// hold one.
func (prover *prover) isReachable(found *growth, limit *shimast.Node, longest float64) bool {
	if number, isNumber := literalNumber(limit); isNumber {
		return number <= longest
	}

	if prover.analyzer.readsSize(limit) {
		return found.isSteadyRead(limit)
	}

	symbol := prover.analyzer.variableOf(limit)
	if symbol == nil || !found.isFixed(symbol) {
		return false
	}

	known, isKnown := prover.state.get(symbol)

	return isKnown && known.isScalar() && !known.mayBeAbsent() && known.term.Sort == smt.Float &&
		prover.proves(prover.allPositions(), prover.path,
			smt.Compare(settings.LessOrEqual, known.term, smt.Number(longest)))
}

// canBeReached reports whether a limit that does not change in the loop is a safe integer that a
// list can reach in some runs. In the other ones push throws a RangeError, because no list gets
// longer than 2 ** 32 - 1
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-arraysetlength),
// so the loop ends there too. A limit that no list can reach is a loop that ends only by this
// error, and it counts as endless.
func (prover *prover) canBeReached(found *growth, limit *shimast.Node) bool {
	symbol := prover.analyzer.variableOf(limit)
	if symbol == nil || !prover.isReachable(found, limit, smt.LargestSafeInteger) {
		return false
	}

	known, _ := prover.state.get(symbol)

	return !prover.proves(prover.allPositions(), prover.path,
		smt.Compare(settings.GreaterThan, known.term, smt.Number(longestLength)))
}

// readsSize reports whether an expression reads the length of a text or of a list.
func (analyzer *Analyzer) readsSize(expression *shimast.Node) bool {
	return expression.Kind == shimast.KindPropertyAccessExpression && expression.Name().Text() == lengthProperty &&
		(analyzer.isPrimitive(expression.Expression()) ||
			analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(expression.Expression())))
}

// literalNumber is the number that a literal is.
func literalNumber(expression *shimast.Node) (float64, bool) {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindNumericLiteral {
		return settings.Zero, false
	}

	number, parseError := parseNumericLiteral(expression.Text())

	return number, parseError == nil
}

// isListCall reports whether a node calls a method of the list that a variable
// holds, and the program gives this list no other one.
func (analyzer *Analyzer) isListCall(node *shimast.Node, list *shimast.Symbol, method string) bool {
	if !isMethodCall(node, method) || !analyzer.callsStandardLibrary(node) {
		return false
	}

	receiver := skipOuter(node.Expression()).Expression()

	return analyzer.variableOf(receiver) == list && analyzer.replacedOperationOf(receiver, method) == ""
}

// everyRound reports whether every round of a loop that comes back to its start
// evaluates a node that is asked for: it stands in the condition, the incrementor or
// a statement of the body behind which no branch leads past it. A statement that
// holds a continue can end the round before the ones behind it.
func everyRound(loop *shimast.Node, asked func(node *shimast.Node) bool) bool {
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
		return runsAlwaysInBlock(statement, loop, asked)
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

func runsAlwaysInBlock(block, loop *shimast.Node, asked func(node *shimast.Node) bool) bool {
	for _, part := range block.AsBlock().Statements.Nodes {
		if runsAlways(part, loop, asked) {
			return true
		}

		if continues(part, loop) {
			return false
		}
	}

	return false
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

// mayNotRun reports whether the parts of an expression need not run although the
// expression is evaluated: those of a function, of a class and of an optional chain.
func mayNotRun(expression *shimast.Node) bool {
	return shimast.IsFunctionLike(expression) || isClass(expression) ||
		expression.Flags&shimast.NodeFlagsOptionalChain != noFlags
}

// evaluates reports whether an expression evaluates a node that is asked for
// whatever its values are: not only on the right side of &&, || or ??, in a branch of
// ?:, behind ?., in a function that is written there or as a default value.
func evaluates(expression *shimast.Node, asked func(node *shimast.Node) bool) bool {
	if asked(expression) {
		return true
	}

	switch {
	case expression.Kind == shimast.KindConditionalExpression:
		return evaluates(expression.AsConditionalExpression().Condition, asked)
	case expression.Kind == shimast.KindBinaryExpression &&
		skipsRightSide(expression.AsBinaryExpression().OperatorToken.Kind):
		return evaluates(expression.AsBinaryExpression().Left, asked)
	case mayNotRun(expression):
		return false
	default:
	}

	found := false

	expression.ForEachChild(func(part *shimast.Node) bool {
		found = !isDefaultValue(part) && evaluates(part, asked)

		return found
	})

	return found
}
