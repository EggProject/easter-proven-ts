package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

func (prover *prover) prefixUnary(node *shimast.Node) value {
	unary := node.AsPrefixUnaryExpression()

	operand := prover.value(unary.Operand)
	if unary.Operator == shimast.KindPlusPlusToken || unary.Operator == shimast.KindMinusMinusToken {
		return prover.increment(unary.Operand, unary.Operator, operand)
	}

	if operand.isScalar() {
		if result, found := unaryOperation(unary.Operator, operand.term); found {
			return scalarValue(result)
		}
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// unaryOperation encodes unary -, unary + and ! on a known operand.
func unaryOperation(operator shimast.Kind, operand smt.Term) (smt.Term, bool) {
	switch {
	case operator == shimast.KindMinusToken && operand.Sort == smt.Float:
		return smt.Negate(operand), true
	case operator == shimast.KindPlusToken && operand.Sort == smt.Float:
		return operand, true
	case operator == shimast.KindExclamationToken && operand.Sort == smt.Boolean:
		return smt.Not(operand), true
	default:
		return operand, false
	}
}

// increment applies ++ or -- to target and returns the new value.
func (prover *prover) increment(target *shimast.Node, operator shimast.Kind, old value) value {
	updated := unknownValue()

	if old.isScalar() && old.term.Sort == smt.Float {
		operation := addition
		if operator == shimast.KindMinusMinusToken {
			operation = settings.Subtraction
		}

		updated = scalarValue(smt.Arithmetic(operation, old.term, smt.Number(incrementStep)))
	}

	prover.assign(target, updated)

	return updated
}

// assign stores a value in an assignment target. A binding, field or element
// declared with a type gets the obligations of that type for the stored value.
func (prover *prover) assign(assigned *shimast.Node, stored value) {
	assigned = skipOuter(assigned)
	if assigned.Kind != shimast.KindIdentifier {
		prover.assignMember(assigned, stored)

		return
	}

	symbol := prover.symbolOf(assigned)
	if symbol == nil {
		return
	}

	declared, found := prover.declared[symbol]
	if found {
		prover.obligateShape(declared, stored, place{
			node:      assigned.Parent,
			target:    target("value assigned to "+assigned.Text(), "", storesText+assigned.Text(), equalsText),
			path:      "",
			condition: nil,
			optional:  false,
			written:   false,
		})
	} else {
		declared = anythingShape()
	}

	if _, local := prover.state[symbol]; local {
		prover.state[symbol] = prover.bound(stored, declared, assigned.Text())
		prover.escape(assigned.Text(), stored)
	}
}

// arithmeticOperators maps the JavaScript arithmetic operators to their
// SMT operation.
func arithmeticOperators() map[shimast.Kind]string {
	return map[shimast.Kind]string{
		shimast.KindPlusToken: addition, shimast.KindMinusToken: settings.Subtraction,
		shimast.KindAsteriskToken: multiplication, shimast.KindSlashToken: division,
	}
}

// compoundOperators maps the compound assignments to their arithmetic.
func compoundOperators() map[shimast.Kind]string {
	return map[shimast.Kind]string{
		shimast.KindPlusEqualsToken: addition, shimast.KindMinusEqualsToken: settings.Subtraction,
		shimast.KindAsteriskEqualsToken: multiplication, shimast.KindSlashEqualsToken: division,
	}
}

// relationOperators maps the JavaScript relational operators to their
// comparison.
func relationOperators() map[shimast.Kind]string {
	return map[shimast.Kind]string{
		shimast.KindLessThanToken:          settings.LessThan,
		shimast.KindLessThanEqualsToken:    settings.LessOrEqual,
		shimast.KindGreaterThanToken:       settings.GreaterThan,
		shimast.KindGreaterThanEqualsToken: settings.GreaterOrEqual,
	}
}

func (prover *prover) binary(node *shimast.Node) value {
	expression := node.AsBinaryExpression()

	switch expression.OperatorToken.Kind {
	case shimast.KindEqualsToken:
		stored := prover.value(expression.Right)
		prover.assign(expression.Left, stored)

		return stored
	case shimast.KindCommaToken:
		prover.value(expression.Left)

		return prover.value(expression.Right)
	case shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken:
		return prover.logical(node)
	default:
		if isAssignmentOperator(expression.OperatorToken.Kind) {
			return prover.compoundAssignment(node)
		}

		return prover.operation(node)
	}
}

// compoundAssignment evaluates +=, -=, *= and /=; any other compound
// assignment stores an unknown value.
func (prover *prover) compoundAssignment(node *shimast.Node) value {
	expression := node.AsBinaryExpression()

	operation, modelled := compoundOperators()[expression.OperatorToken.Kind]
	if !modelled {
		prover.value(expression.Right)

		stored := unknownValue()
		stored.source = node
		prover.assign(expression.Left, stored)

		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	left := prover.value(expression.Left)
	right := prover.value(expression.Right)

	stored := unknownValue()
	if left.isScalar() && right.isScalar() {
		stored = prover.arithmetic(node, operation, left.term, right.term)
	}

	prover.assign(expression.Left, stored)

	return stored
}

// operation evaluates a binary operator without side effects of its own.
func (prover *prover) operation(node *shimast.Node) value {
	expression := node.AsBinaryExpression()
	operator := expression.OperatorToken.Kind

	left := prover.value(expression.Left)

	right := prover.value(expression.Right)
	if comparison, found := undefinedComparison(operator, left, right); found {
		return scalarValue(comparison)
	}

	if !left.isScalar() || !right.isScalar() {
		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	if operation, found := arithmeticOperators()[operator]; found {
		return prover.arithmetic(node, operation, left.term, right.term)
	}

	relation, found := relationOperators()[operator]
	if found && left.term.Sort == smt.Float && right.term.Sort == smt.Float {
		return scalarValue(smt.Compare(relation, left.term, right.term))
	}

	if equality, found := equalityOperators()[operator]; found {
		return scalarValue(equality(left.term, right.term))
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// undefinedComparison evaluates value === undefined and value !== undefined
// (and == and !=, since no known value is null) for a known value.
func undefinedComparison(operator shimast.Kind, left, right value) (smt.Term, bool) {
	var none smt.Term

	if isUndefined(left) {
		left, right = right, left
	}

	isKnown := left.isKnown()
	if !isUndefined(right) || !isKnown {
		return none, false
	}

	switch operator {
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindEqualsEqualsToken:
		return absentTerm(left), true
	case shimast.KindExclamationEqualsEqualsToken, shimast.KindExclamationEqualsToken:
		return smt.Not(absentTerm(left)), true
	default:
		return none, false
	}
}

// isUndefined reports whether a value is undefined itself.
func isUndefined(current value) bool {
	return !current.isScalar() && current.object == nil && current.array == nil && current.mayBeAbsent() &&
		current.absent.Text == settings.TrueText
}

// equalityOperators maps === and !== to their encoding.
func equalityOperators() map[shimast.Kind]func(left, right smt.Term) smt.Term {
	return map[shimast.Kind]func(left, right smt.Term) smt.Term{
		shimast.KindEqualsEqualsEqualsToken:      strictEqual,
		shimast.KindExclamationEqualsEqualsToken: strictNotEqual,
	}
}

// strictEqual evaluates ===. Values of different types are never strictly
// equal.
func strictEqual(left, right smt.Term) smt.Term {
	if left.Sort != right.Sort {
		return smt.BooleanLiteral(false)
	}

	if left.Sort == smt.Float {
		return smt.Compare("===", left, right)
	}

	return smt.Equal(left, right)
}

// strictNotEqual evaluates !==, the negation of ===.
func strictNotEqual(left, right smt.Term) smt.Term {
	if left.Sort != right.Sort {
		return smt.BooleanLiteral(true)
	}

	return smt.Not(strictEqual(left, right))
}

// arithmetic encodes + - * / on two numbers, and + on two strings.
func (prover *prover) arithmetic(node *shimast.Node, operation string, left, right smt.Term) value {
	switch {
	case left.Sort == smt.Float && right.Sort == smt.Float:
		return scalarValue(smt.Arithmetic(operation, left, right))
	case operation == addition && left.Sort == smt.String && right.Sort == smt.String:
		return scalarValue(smt.Concatenate(left, right))
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// logical evaluates && and ||. The right operand runs only when the left one
// lets it, so its obligations get that guard.
func (prover *prover) logical(node *shimast.Node) value {
	expression := node.AsBinaryExpression()
	and := expression.OperatorToken.Kind == shimast.KindAmpersandAmpersandToken
	left := prover.value(expression.Left)
	path := prover.path

	if left.isScalar() && left.term.Sort == smt.Boolean {
		guard := left.term
		if !and {
			guard = smt.Not(guard)
		}

		prover.path = appendTerm(path, guard)
	}

	before := copyState(prover.state)
	right := prover.value(expression.Right)
	after := prover.state

	prover.path = path
	if !left.isScalar() || left.term.Sort != smt.Boolean || !right.isScalar() || right.term.Sort != smt.Boolean {
		prover.state = mergeState(
			prover.opaqueValue(smt.Boolean, "whether "+nodeText(prover.file, expression.Right)+" ran").term,
			after,
			before,
		)

		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	if and {
		prover.state = mergeState(left.term, after, before)

		return scalarValue(smt.And(left.term, right.term))
	}

	prover.state = mergeState(left.term, before, after)

	return scalarValue(smt.Or(left.term, right.term))
}

func (prover *prover) conditional(node *shimast.Node) value {
	expression := node.AsConditionalExpression()
	condition := prover.condition(expression.Condition)
	before, path := copyState(prover.state), prover.path
	prover.path = appendTerm(path, condition)
	whenTrue := prover.value(expression.WhenTrue)
	trueState := prover.state
	prover.state, prover.path = copyState(before), appendTerm(path, smt.Not(condition))
	whenFalse := prover.value(expression.WhenFalse)

	prover.state, prover.path = mergeState(condition, trueState, prover.state), path
	if whenTrue.isScalar() && whenFalse.isScalar() && whenTrue.term.Sort == whenFalse.term.Sort {
		return scalarValue(smt.IfThenElse(condition, whenTrue.term, whenFalse.term))
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}
