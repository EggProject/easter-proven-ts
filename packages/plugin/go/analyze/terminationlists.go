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
	return slices.ContainsFunc(prover.analyzer.factsOfRound(loop), func(fact shownFact) bool {
		return prover.givesNothing(loop, fact) || prover.movesPosition(loop, fact) ||
			prover.movesToward(loop, fact) || prover.takesFromList(loop, fact) ||
			prover.takesFromCollection(loop, fact)
	})
}

// givesNothing reports whether a fact of the condition of a loop asks for a value of a variable, and
// every round takes this value away: while (next !== null) { next = null; }. Each write that can run
// in the loop gives a value with which the fact does not hold.
func (prover *prover) givesNothing(loop *shimast.Node, fact shownFact) bool {
	if fact.compares() {
		return false
	}

	analyzer := prover.analyzer

	variable := analyzer.variableOf(fact.left)
	if variable == nil {
		return false
	}

	writes := analyzer.writesIn(loop, variable)

	return all(writes, func(write *shimast.Node) bool {
		given := givenBy(write)

		return given != nil && outerFunction(write) == outerFunction(loop) &&
			prover.isRefutedBy(fact, skipOuter(given))
	}) && analyzer.everyRound(loop, func(node *shimast.Node) bool { return slices.Contains(writes, node) })
}

// isRefutedBy reports whether a fact about its left side does not hold when this side has a written
// value that says that there is none.
func (prover *prover) isRefutedBy(fact shownFact, given *shimast.Node) bool {
	isNothing := func(value *shimast.Node) bool { return isNullKeyword(value) || prover.isUndefinedName(value) }

	if fact.relation == isTruthy {
		return isNothing(given) || given.Kind == shimast.KindFalseKeyword
	}

	return isNothing(given) && isNothing(fact.right) &&
		(fact.relation == isLooselyDifferent || isNullKeyword(given) == isNullKeyword(fact.right))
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
		analyzer.everyRound(loop, func(node *shimast.Node) bool {
			return analyzer.takenFrom(node) == list && analyzer.writtenBy(node) == variable
		})
}

// onlySource is the list whose elements every write of a variable that can run in a loop
// gives it, or nil.
func (analyzer *Analyzer) onlySource(loop *shimast.Node, variable *shimast.Symbol) *shimast.Symbol {
	var list *shimast.Symbol

	for _, write := range analyzer.writesIn(loop, variable) {
		taken := analyzer.takenFrom(write)
		if taken == nil || outerFunction(write) != outerFunction(loop) || list != nil && taken != list {
			return nil
		}

		list = taken
	}

	return list
}

// writesIn are the places that can write a variable in a loop: the parents of the names that are
// written, and its declaration when each round runs it.
func (analyzer *Analyzer) writesIn(loop *shimast.Node, variable *shimast.Symbol) []*shimast.Node {
	var writes []*shimast.Node

	for _, declaration := range variable.Declarations() {
		if repeatsIn(loop, declaration) {
			writes = append(writes, declaration)
		}
	}

	for _, use := range analyzer.usesOf(variable) {
		if canWriteIn(use, loop) {
			writes = append(writes, withOuter(use).Parent)
		}
	}

	return writes
}

// canWriteIn reports whether a use of a variable writes it, in a loop or in a function
// that can run during the loop.
func canWriteIn(use, loop *shimast.Node) bool {
	return isWriteTarget(use) && (outerFunction(use) != outerFunction(loop) || isInside(use, loop))
}

// givenBy is the value that an assignment with = or a declaration gives to a variable, or nil.
func givenBy(write *shimast.Node) *shimast.Node {
	switch {
	case write.Kind == shimast.KindVariableDeclaration && write.Name().Kind == shimast.KindIdentifier:
		return write.Initializer()
	case isPlainAssignment(write) && !isDefaultInPattern(write):
		return write.AsBinaryExpression().Right
	default:
		return nil
	}
}

// writtenBy is the variable to which givenBy gives a value, or nil.
func (analyzer *Analyzer) writtenBy(write *shimast.Node) *shimast.Symbol {
	if write.Kind == shimast.KindVariableDeclaration {
		return analyzer.variableOf(write.Name())
	}

	return analyzer.variableOf(write.AsBinaryExpression().Left)
}

// takenFrom is the list whose element next = queue.shift(), or a declaration with this value,
// takes, or nil.
func (analyzer *Analyzer) takenFrom(write *shimast.Node) *shimast.Symbol {
	given := givenBy(write)
	if given == nil {
		return nil
	}

	call := skipOuter(given)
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

	// Nothing runs between the read of the list and the call without arguments, and only this
	// loop has the list, so an error that a catch clause gets comes from other code.
	return prover.analyzer.isOnlyHolder(list, loop) && found.keepsEmptied(list) &&
		prover.analyzer.everyRound(loop, func(node *shimast.Node) bool {
			call := callOnReceiver(node)

			return call != nil && len(call.Arguments()) == settings.EmptyLength &&
				(prover.analyzer.isListCall(call, list, popMethod) ||
					prover.analyzer.isListCall(call, list, shiftMethod))
		})
}

// callOnReceiver is the call of a method of the value that an expression has, or nil.
func callOnReceiver(expression *shimast.Node) *shimast.Node {
	access := withOuter(expression).Parent
	if access == nil || accessedName(access) == nil || skipOuter(access.Expression()) != expression {
		return nil
	}

	return callOf(access)
}

// fillsList reports whether every round of a loop adds an element to a list, nothing
// takes one away, and a list can get as long as the limit in the condition.
func (prover *prover) fillsList(loop *shimast.Node, list *shimast.Symbol, limit *shimast.Node) bool {
	found := prover.analyzer.growthIn(loop)

	return prover.analyzer.isOnlyHolder(list, loop) && !found.shortened[list] && !found.isAssigned(list) &&
		(prover.isReachable(found, limit, longestLength) || prover.canBeReached(found, limit)) &&
		prover.analyzer.everyRound(loop, func(node *shimast.Node) bool {
			return !isCaught(node, loop) && (prover.analyzer.isListCall(node, list, pushMethod) ||
				prover.analyzer.isListCall(node, list, unshiftMethod)) &&
				slices.ContainsFunc(node.Arguments(), func(argument *shimast.Node) bool {
					return argument.Kind != shimast.KindSpreadElement
				})
		})
}

// isReachable reports whether a limit is a number that does not change in the loop
// and is at most the longest length of what the loop fills, so that the length reaches it:
// such a number that the code writes, also as a constant of the program, the length of a value
// that gets no larger, or a variable that is proven to hold one.
func (prover *prover) isReachable(found *growth, limit *shimast.Node, longest float64) bool {
	if number, isNumber := prover.analyzer.finiteNumber(limit); isNumber {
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

// everyRound reports whether every round of a loop that is followed by another one evaluates a
// node that is asked for. A condition that lets the loop go on was true, so each part of it that
// && joins was evaluated.
func (analyzer *Analyzer) everyRound(loop *shimast.Node, asked func(node *shimast.Node) bool) bool {
	search := analyzer.newPathSearch(asked)

	if condition := goesOnWhile(loop); condition != nil && slices.ContainsFunc(conjunctsOf(condition), search.always) {
		return true
	}

	return search.everyRound(loop)
}

// isCaught reports whether the code of a loop goes on behind an error of a node: a catch
// clause gets it, or a finally block can leave with a jump. A call that takes an element from a
// list can fail, because the list can be frozen
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.pop).
func isCaught(node, loop *shimast.Node) bool {
	for ; node.Parent != nil && node != loop; node = node.Parent {
		if node.Parent.Kind == shimast.KindTryStatement && node != node.Parent.AsTryStatement().FinallyBlock &&
			(node == node.Parent.AsTryStatement().TryBlock && node.Parent.AsTryStatement().CatchClause != nil ||
				node.Parent.AsTryStatement().FinallyBlock != nil) {
			return true
		}
	}

	return false
}
