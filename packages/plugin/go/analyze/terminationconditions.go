package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// This file is the one reader of conditions for the end of a loop. while (next !== undefined),
// while (undefined !== next) and while (!(next === undefined)) ask the same, so a condition is
// first turned into the facts that it shows, and every question reads the facts.

// shownCondition is a condition that was true, or false, on every way to a place.
type shownCondition struct {
	expression *shimast.Node
	isTrue     bool
}

// shownRelation is what a fact says about its two sides.
type shownRelation int

const (
	// isTruthy says that the left side is true as a condition. There is no right side.
	isTruthy shownRelation = iota
	// isDifferent says that left !== right, and isLooselyDifferent that left != right.
	isDifferent
	isLooselyDifferent
	// isBelow says that left < right, and isAtMost that left <= right. A comparison that was
	// false shows the opposite order only when no side is NaN, which whoever asks has to know
	// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-islessthan).
	isBelow
	isAtMost
)

// shownFact is one thing that holds where a condition was true, or false.
type shownFact struct {
	left     *shimast.Node
	right    *shimast.Node
	relation shownRelation
	// isOpposite says that the fact comes from a comparison of the other order that was false,
	// which it is for NaN too.
	isOpposite bool
}

// factsWhile are the facts that hold where a condition is true.
func factsWhile(condition *shimast.Node) []shownFact {
	return factsOf(shownCondition{expression: condition, isTrue: true})
}

// factsOfRound are the facts that a place in every round of a loop shows, which each round that is
// followed by another one passes once: the condition of the loop, and the condition of each if
// statement of the body with a branch that leaves the loop. while (true) { if (next === undefined)
// { break; } ... } asks the same as while (next !== undefined).
func (analyzer *Analyzer) factsOfRound(loop *shimast.Node) []shownFact {
	var facts []shownFact
	if condition := goesOnWhile(loop); condition != nil {
		facts = factsWhile(condition)
	}

	search := analyzer.everyWay()
	leaves := func(branch *shimast.Node) bool { return search.leavesLoop(branch, loop) }

	// The round is over behind a statement that can start the next one.
	for _, statement := range statementsInOrder(loop.Statement()) {
		for _, shown := range shownBehind(statement, leaves) {
			facts = append(facts, factsOf(shown)...)
		}

		if left := search.in(statement); left.continues[loop] || !left.falls {
			break
		}
	}

	return facts
}

// shownBehind are the conditions that hold behind a statement: an if statement with a branch that is
// left, which leaves reports, lets only the other branch go on.
func shownBehind(statement *shimast.Node, leaves func(branch *shimast.Node) bool) []shownCondition {
	if statement.Kind != shimast.KindIfStatement {
		return nil
	}

	var shown []shownCondition

	branches := statement.AsIfStatement()
	if leaves(branches.ThenStatement) {
		shown = append(shown, shownCondition{expression: branches.Expression, isTrue: false})
	}

	if branches.ElseStatement != nil && leaves(branches.ElseStatement) {
		shown = append(shown, shownCondition{expression: branches.Expression, isTrue: true})
	}

	return shown
}

// leavesLoop reports whether every path through a branch leaves a loop around it.
func (search *pathSearch) leavesLoop(branch, loop *shimast.Node) bool {
	left := search.in(branch)

	return !left.falls && !left.continues[loop]
}

// statementsInOrder are the statements of a body that run one after the other, also those of
// blocks that only group them.
func statementsInOrder(body *shimast.Node) []*shimast.Node {
	if body.Kind != shimast.KindBlock {
		return []*shimast.Node{body}
	}

	var statements []*shimast.Node
	for _, statement := range body.AsBlock().Statements.Nodes {
		statements = append(statements, statementsInOrder(statement)...)
	}

	return statements
}

// factsOf are the facts that a condition shows. A true && has two true sides, and a false ||
// has two false ones. A form that is not named here shows only that it is true.
func factsOf(shown shownCondition) []shownFact {
	condition := skipOuter(shown.expression)

	if condition.Kind == shimast.KindPrefixUnaryExpression &&
		condition.AsPrefixUnaryExpression().Operator == shimast.KindExclamationToken {
		return factsOf(shownCondition{
			expression: condition.AsPrefixUnaryExpression().Operand, isTrue: !shown.isTrue,
		})
	}

	if condition.Kind == shimast.KindBinaryExpression {
		if facts := factsOfOperator(shown, condition.AsBinaryExpression()); facts != nil {
			return facts
		}
	}

	if shown.isTrue {
		return []shownFact{{left: condition, right: nil, relation: isTruthy, isOpposite: false}}
	}

	return nil
}

// factsOfOperator is factsOf for an operator with two sides, or nil for one that shows nothing
// about them.
func factsOfOperator(shown shownCondition, sides *shimast.BinaryExpression) []shownFact {
	operator := sides.OperatorToken.Kind

	switch operator {
	case shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken:
		if (operator == shimast.KindAmpersandAmpersandToken) != shown.isTrue {
			return nil
		}

		return slices.Concat(factsOf(shownCondition{expression: sides.Left, isTrue: shown.isTrue}),
			factsOf(shownCondition{expression: sides.Right, isTrue: shown.isTrue}))
	case shimast.KindExclamationEqualsEqualsToken, shimast.KindExclamationEqualsToken,
		shimast.KindEqualsEqualsEqualsToken, shimast.KindEqualsEqualsToken:
		return factsOfEquality(shown, sides)
	default:
		return factsOfOrder(shown)
	}
}

// factsOfEquality are the facts of a comparison with ===, !==, == or !=: that its sides differ.
func factsOfEquality(shown shownCondition, sides *shimast.BinaryExpression) []shownFact {
	operator := sides.OperatorToken.Kind

	if shown.isTrue != slices.Contains([]shimast.Kind{
		shimast.KindExclamationEqualsEqualsToken, shimast.KindExclamationEqualsToken,
	}, operator) {
		return nil
	}

	if operator == shimast.KindExclamationEqualsToken || operator == shimast.KindEqualsEqualsToken {
		return factsOfDifference(sides, isLooselyDifferent)
	}

	return factsOfDifference(sides, isDifferent)
}

// factsOfDifference are the facts of a comparison that shows that its sides differ, in both orders.
func factsOfDifference(sides *shimast.BinaryExpression, relation shownRelation) []shownFact {
	left, right := skipOuter(sides.Left), skipOuter(sides.Right)

	return []shownFact{
		{left: left, right: right, relation: relation, isOpposite: false},
		{left: right, right: left, relation: relation, isOpposite: false},
	}
}

// factsOfOrder is the fact of a comparison with <, <=, > or >=.
func factsOfOrder(shown shownCondition) []shownFact {
	sides := lessThan(shown.expression)
	if sides.smaller == nil {
		return nil
	}

	fact := shownFact{left: sides.smaller, right: sides.larger, relation: isBelow, isOpposite: !shown.isTrue}
	if !shown.isTrue {
		fact.left, fact.right = sides.larger, sides.smaller
	}

	if sides.canBeEqual == shown.isTrue {
		fact.relation = isAtMost
	}

	return []shownFact{fact}
}

// compares reports whether a fact puts its sides in an order.
func (fact shownFact) compares() bool { return fact.relation == isBelow || fact.relation == isAtMost }

// lengthAbove is the length that a fact shows to be above a number, or nil: values.length,
// values.length !== 0, or a comparison with another number. isAtLeast says which expressions
// are proven to be no smaller than a number.
func (fact shownFact) lengthAbove(
	number float64, isAtLeast func(expression *shimast.Node, least float64) bool,
) *shimast.Node {
	switch {
	case fact.compares():
		if fact.relation == isAtMost {
			number += nextElement
		}

		if isLengthRead(fact.right) && isAtLeast(fact.left, number) {
			return fact.right
		}
	case number == settings.Zero && fact.showsElement():
		return fact.left
	default:
	}

	return nil
}

// showsElement reports whether a fact says that the length on its left side is not zero.
func (fact shownFact) showsElement() bool {
	return isLengthRead(fact.left) && (fact.relation == isTruthy || isWrittenZero(fact.right))
}

// isLiteralAtLeast reports whether an expression is a written number that is not below another.
func isLiteralAtLeast(expression *shimast.Node, least float64) bool {
	number, isNumber := literalNumber(expression)

	return isNumber && number >= least
}

// givenVariable is the variable that a fact shows to have a value other than one that says that
// there is none, also where the condition assigns the variable, or nil. isNone knows this value.
func (prover *prover) givenVariable(fact shownFact, isNone func(value *shimast.Node) bool) *shimast.Symbol {
	if !prover.showsValue(fact, isNone) {
		return nil
	}

	return prover.analyzer.writtenVariable(fact.left)
}

// showsValue reports whether a fact shows that its left side is there: it is truthy, or it is not the
// value that isNone accepts.
func (prover *prover) showsValue(fact shownFact, isNone func(value *shimast.Node) bool) bool {
	switch fact.relation {
	case isTruthy:
		return true
	case isDifferent:
		return isNone(fact.right)
	case isLooselyDifferent:
		return isNullKeyword(fact.right) || prover.isUndefinedName(fact.right)
	default:
		return false
	}
}

func isNullKeyword(value *shimast.Node) bool { return value.Kind == shimast.KindNullKeyword }

// foundPosition is the variable that a fact shows not to be -1, which indexOf gives when it finds
// nothing, or nil.
func (analyzer *Analyzer) foundPosition(fact shownFact) *shimast.Symbol {
	if fact.right == nil {
		return nil
	}

	compared, position := fact.right, fact.left
	if fact.compares() {
		compared, position = fact.left, fact.right
	}

	number, isNumber := signedNumber(compared)
	if !isNumber || fact.compares() && number < nothingFound || !fact.compares() && number != nothingFound ||
		fact.relation == isAtMost && number == nothingFound {
		return nil
	}

	return analyzer.writtenVariable(position)
}
