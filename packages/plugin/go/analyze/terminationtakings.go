package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// This file decides whether a loop takes at least one element from a list in every round:
// the condition asks the list for an element, every path of a round takes one or puts a
// shorter list in its place, and the code of the program adds none. A length is an integer
// that is not negative, so it cannot fall for ever. The list can be a parameter or stand in
// a field, where other code reaches it too: the emitted code checks in every round that the
// length has fallen.

// takenList is a list that a loop is asked to shorten.
type takenList struct {
	prover *prover
	found  *growth
	// list is the expression in the condition of the loop: a variable, or a path such as
	// this.#waiting.
	list *shimast.Node
	// isOpen says that the loop calls a function that code outside of the program gives, or waits, so
	// that other code can add elements.
	isOpen bool
}

// growthOfTaking is what the code of a loop can make larger, and whether a function that code outside of
// the program gives, or other code during a wait, can do more. It is nil when other code runs that the
// search does not know.
func (analyzer *Analyzer) growthOfTaking(loop *shimast.Node) (*growth, bool) {
	found := analyzer.growthIn(loop)
	if !found.unknown {
		return found, false
	}

	found = analyzer.growthWithoutGiven(loop)
	if found.unknown || !found.leavesOut() {
		return nil, false
	}

	return found, true
}

// takesFromList reports whether every round of a loop shortens the list whose length a fact
// of its condition shows to be at least one.
func (prover *prover) takesFromList(loop *shimast.Node, fact shownFact) bool {
	found, isOpen := prover.analyzer.growthOfTaking(loop)
	if found == nil {
		return false
	}

	read := fact.lengthAbove(settings.Zero, func(expression *shimast.Node, least float64) bool {
		return prover.isAtLeast(found, expression, least)
	})
	if read == nil || outerAssertion(read.Expression()) != nil {
		return false
	}

	taken := &takenList{prover: prover, found: found, list: skipOuter(read.Expression()), isOpen: isOpen}

	return prover.analyzer.isArrayLike(prover.analyzer.checker.GetTypeAtLocation(taken.list)) &&
		prover.analyzer.replacedOperationOf(taken.list) == "" && taken.staysOne() && taken.getsNothing() &&
		taken.everyRound() && taken.checksFall(read)
}

// everyRound reports whether every round takes an element from the list.
func (taken *takenList) everyRound() bool {
	return taken.prover.analyzer.everyRound(taken.found.loop, func(node *shimast.Node) bool {
		return taken.isTakenBy(node) && !isCaught(node, taken.found.loop)
	})
}

// checksFall notes the check of the length, and reports whether it has a place. It is the
// only one that the end of the loop needs.
func (taken *takenList) checksFall(read *shimast.Node) bool {
	limits := taken.prover.analyzer.growthIn(taken.found.loop)
	clear(limits.limits)

	if read.Kind == shimast.KindElementAccessExpression && isLengthRead(read) {
		read = skipOuter(read.Expression())
	}

	// A function from outside may add some elements, so then the emitted code counts the rounds.
	if taken.isOpen {
		return limits.checks(read, fallsMostly)
	}

	return limits.checks(read, fallsAlways)
}

// takesFromPath reports whether a variable that the condition of a loop asks for a value
// gets the next element of a list behind a path, such as this.#waiting, once in every
// round. An empty list gives undefined, which ends the loop, so the length falls at every
// place that takes, and the emitted code checks that there.
func (prover *prover) takesFromPath(loop *shimast.Node, variable *shimast.Symbol) bool {
	analyzer := prover.analyzer
	found, isOpen := analyzer.growthOfTaking(loop)
	call := analyzer.onlyTaking(loop, variable)

	if call == nil || found == nil {
		return false
	}

	receiver := skipOuter(call.Expression()).Expression()
	taken := &takenList{prover: prover, found: found, list: skipOuter(receiver), isOpen: isOpen}
	isTaking := func(node *shimast.Node) bool { return node == call && !isCaught(node, loop) }

	return outerAssertion(receiver) == nil && taken.isPlainList() && taken.staysOne() && taken.getsNothing() &&
		taken.isTakenByCall(call) && analyzer.everyRound(loop, isTaking) && taken.checksFall(taken.list)
}

// isPlainList reports whether the list has the operations of the library.
func (taken *takenList) isPlainList() bool {
	analyzer := taken.prover.analyzer

	return analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(taken.list)) &&
		analyzer.replacedOperationOf(taken.list) == ""
}

// onlyTaking is the call of pop or shift that gives a variable its value, when nothing else
// writes it in a loop and the call runs at most once in a round, or nil.
func (analyzer *Analyzer) onlyTaking(loop *shimast.Node, variable *shimast.Symbol) *shimast.Node {
	writes := analyzer.writesIn(loop, variable)
	if len(writes) != singleMember {
		return nil
	}

	write := writes[settings.FirstElement]

	given := givenBy(write)
	if given == nil || outerFunction(write) != outerFunction(loop) || analyzer.loopAround(write) != loop {
		return nil
	}

	taking := skipOuter(given)
	if !isMethodCall(taking, popMethod) && !isMethodCall(taking, shiftMethod) {
		return nil
	}

	return taking
}

// isPlainAssignment reports whether a node is an assignment with =.
func isPlainAssignment(node *shimast.Node) bool {
	return node.Kind == shimast.KindBinaryExpression &&
		node.AsBinaryExpression().OperatorToken.Kind == shimast.KindEqualsToken
}

// loopAround is the innermost loop around a node.
func (analyzer *Analyzer) loopAround(node *shimast.Node) *shimast.Node {
	for node = node.Parent; node != nil; node = node.Parent {
		if analyzer.loopKind(node) != "" {
			return node
		}
	}

	return nil
}

// isLengthRead reports whether an expression reads a member with the name length.
func isLengthRead(expression *shimast.Node) bool {
	name := accessedName(expression)

	return name != nil && name.Text() == lengthProperty
}

// isAtLeast reports whether an expression is a number that does not change in a loop and
// is not below a least one: such a number that the code writes, also as a constant of the
// program, or a variable that is proven to hold one.
func (prover *prover) isAtLeast(found *growth, expression *shimast.Node, least float64) bool {
	if number, isNumber := prover.analyzer.finiteNumber(expression); isNumber {
		return number >= least
	}

	symbol := prover.analyzer.variableOf(expression)
	if symbol == nil || !found.isFixed(symbol) {
		return false
	}

	known, isKnown := prover.state.get(symbol)

	return isKnown && known.isScalar() && !known.mayBeAbsent() && known.term.Sort == smt.Float &&
		prover.proves(prover.allPositions(), prover.path,
			smt.Compare(settings.GreaterOrEqual, known.term, smt.Number(least)))
}

// staysOne reports whether the expression gives one list in every round, or is a variable
// that gets nothing in the loop but shorter parts of its own list.
func (taken *takenList) staysOne() bool {
	if taken.found.keepsValue(taken.list) {
		return true
	}

	variable := taken.prover.analyzer.variableOf(taken.list)
	if variable == nil {
		return isMemberRead(taken.list) && taken.shortensPath()
	}

	loop := taken.found.loop

	return !slices.ContainsFunc(taken.prover.analyzer.usesOf(variable), func(use *shimast.Node) bool {
		return canWriteIn(use, loop) && (outerFunction(use) != outerFunction(loop) || !taken.isShortenedAt(use))
	})
}

// isShortenedAt reports whether the assignment that writes a variable gives it a shorter
// part of its own list.
func (taken *takenList) isShortenedAt(use *shimast.Node) bool {
	target := withOuter(use)

	spread := target.Parent
	if spread.Kind == shimast.KindSpreadElement && spread.Parent.Kind == shimast.KindArrayLiteralExpression {
		target = withOuter(spread.Parent)
	}

	return taken.isReplacedBy(target.Parent)
}

// getsNothing reports whether no code of the loop adds an element to the list. A write at
// a number puts one into a list that is too short for it.
func (taken *takenList) getsNothing() bool {
	found := taken.found

	if variable := taken.prover.analyzer.variableOf(taken.list); variable != nil && found.enlarged[variable] {
		return false
	}

	return (found.keepsUnnamed() || found.enlargesOtherLists(taken.list)) &&
		!slices.ContainsFunc(found.numbered, func(target *shimast.Node) bool {
			return found.analyzer.canMeet(target.Expression(), taken.list) && !taken.isReplacedAt(target)
		})
}

// isReplacedAt reports whether a write at a number only replaces an element of the list.
func (taken *takenList) isReplacedAt(target *shimast.Node) bool {
	variable := taken.prover.analyzer.variableOf(taken.list)

	return variable != nil && taken.prover.analyzer.variableOf(target.Expression()) == variable &&
		taken.prover.analyzer.replacesElement(target, variable)
}

// isTakenBy reports whether a node takes an element from the list whenever it has one.
func (taken *takenList) isTakenBy(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindCallExpression:
		return taken.isTakenByCall(node)
	case shimast.KindPrefixUnaryExpression:
		unary := node.AsPrefixUnaryExpression()

		return unary.Operator == shimast.KindMinusMinusToken && taken.isLength(unary.Operand)
	case shimast.KindPostfixUnaryExpression:
		unary := node.AsPostfixUnaryExpression()

		return unary.Operator == shimast.KindMinusMinusToken && taken.isLength(unary.Operand)
	case shimast.KindBinaryExpression:
		return taken.isReplacedBy(node) || taken.shortensLength(node)
	default:
		return false
	}
}

// isList reports whether an expression is the list. The path of the list gives the same
// value in every round (staysOne), so the same path stands for one list.
func (taken *takenList) isList(expression *shimast.Node) bool {
	return taken.prover.analyzer.isSamePath(expression, taken.list)
}

// isLength reports whether an expression is the length of the list.
func (taken *takenList) isLength(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	return isLengthRead(expression) && taken.isList(expression.Expression())
}

// isMethodOfList reports whether a node calls a method of the library on the list.
func (taken *takenList) isMethodOfList(node *shimast.Node, method string) bool {
	return isMethodCall(node, method) && taken.prover.analyzer.callsStandardLibrary(node) &&
		taken.isList(skipOuter(node.Expression()).Expression())
}

// isTakenByCall is isTakenBy for a call: pop, shift, and splice from a position of the list
// that takes at least one element and puts none in
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.splice).
func (taken *takenList) isTakenByCall(call *shimast.Node) bool {
	if taken.isMethodOfList(call, popMethod) || taken.isMethodOfList(call, shiftMethod) {
		return true
	}

	arguments := call.Arguments()

	return taken.isMethodOfList(call, spliceMethod) && takesOnly(call) &&
		taken.isPosition(arguments[settings.FirstArgument]) &&
		(len(arguments) == singleArgument ||
			taken.isLength(arguments[settings.SecondArgument]) ||
			taken.prover.isAtLeast(taken.found, arguments[settings.SecondArgument], singleMember))
}

// takesOnly reports whether a call of splice puts no element into the list.
func takesOnly(call *shimast.Node) bool {
	const startAndCount = 2

	arguments := call.Arguments()

	return len(arguments) > settings.EmptyLength && len(arguments) <= startAndCount &&
		!slices.ContainsFunc(arguments, func(argument *shimast.Node) bool {
			return argument.Kind == shimast.KindSpreadElement
		})
}

func isWrittenZero(expression *shimast.Node) bool {
	number, isNumber := literalNumber(expression)

	return isNumber && number == settings.Zero
}

// shortensLength reports whether an assignment gives the length of the list a smaller
// number. A length that is no integer or negative is an error, which ends the loop
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-arraysetlength).
func (taken *takenList) shortensLength(node *shimast.Node) bool {
	assignment := node.AsBinaryExpression()

	return taken.isLength(assignment.Left) &&
		(lessensLength(node, taken.isLength) || taken.found.cutsToLimit(node))
}

// lessensLength reports whether an assignment to a length writes zero or takes a positive
// number away from it. isSame says which expression reads the same length. In a pattern, =
// only gives a default, and the length gets a value that the assignment does not show.
func lessensLength(node *shimast.Node, isSame func(expression *shimast.Node) bool) bool {
	if isDefaultInPattern(node) {
		return false
	}

	assignment := node.AsBinaryExpression()

	switch assignment.OperatorToken.Kind {
	case shimast.KindMinusEqualsToken:
		return isPositiveInteger(assignment.Right)
	case shimast.KindEqualsToken:
		if isWrittenZero(assignment.Right) {
			return true
		}

		right := skipOuter(assignment.Right)

		return right.Kind == shimast.KindBinaryExpression &&
			right.AsBinaryExpression().OperatorToken.Kind == shimast.KindMinusToken &&
			isSame(right.AsBinaryExpression().Left) && isPositiveInteger(right.AsBinaryExpression().Right)
	default:
		return false
	}
}

// isReplacedBy reports whether an assignment puts a shorter part of the list in its place:
// list = list.slice(1), list = [], [first, ...list] = list, or list = rest behind
// const [first, ...rest] = list.
func (taken *takenList) isReplacedBy(node *shimast.Node) bool {
	if !isPlainAssignment(node) || isDefaultInPattern(node) {
		return false
	}

	target, source := skipOuter(node.AsBinaryExpression().Left), skipOuter(node.AsBinaryExpression().Right)

	if target.Kind == shimast.KindArrayLiteralExpression {
		return taken.isList(source) && taken.endsWithList(target.AsArrayLiteralExpression().Elements.Nodes)
	}

	return taken.isList(target) && outerAssertion(node.AsBinaryExpression().Right) == nil && taken.isPart(source)
}

// endsWithList reports whether the targets of a pattern are at least one element and then
// the list with the rest, as in [first, ...list].
func (taken *takenList) endsWithList(targets []*shimast.Node) bool {
	if len(targets) <= singleMember {
		return false
	}

	last := targets[len(targets)-singleMember]

	return last.Kind == shimast.KindSpreadElement && taken.isList(last.Expression())
}

// isPositiveInteger reports whether an expression is a written number of at least one.
func isPositiveInteger(expression *shimast.Node) bool {
	number, isNumber := literalNumber(expression)

	return isNumber && number >= singleMember
}

// isRestBehindElement reports whether a node is the rest in a pattern such as
// [first, ...rest].
func isRestBehindElement(node *shimast.Node) bool {
	return node.Kind == shimast.KindBindingElement && node.AsBindingElement().DotDotDotToken != nil &&
		node.Parent.Kind == shimast.KindArrayBindingPattern &&
		len(node.Parent.AsBindingPattern().Elements.Nodes) > singleMember
}

// isRest reports whether a variable is a constant that every round makes from the list
// without one of its elements, by a pattern or a call of slice, and that gets no element.
func (taken *takenList) isRest(variable *shimast.Symbol) bool {
	if variable == nil || variable.ValueDeclaration() == nil || taken.found.enlarged[variable] {
		return false
	}

	declaration := variable.ValueDeclaration()
	isPart := taken.isPartInDeclaration

	if isRestBehindElement(declaration) {
		declaration, isPart = declaration.Parent.Parent, taken.isList
	}

	return declaration.Kind == shimast.KindVariableDeclaration && isConstantDeclaration(declaration) &&
		isInside(declaration, taken.found.loop) &&
		// In for (const [first, ...rest] of lists) no value stands at the declaration.
		declaration.Initializer() != nil && isPart(declaration.Initializer()) &&
		!slices.ContainsFunc(taken.found.numbered, func(target *shimast.Node) bool {
			return taken.prover.analyzer.variableOf(target.Expression()) == variable
		})
}
