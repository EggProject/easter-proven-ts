package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// A test of a value that the prover does not analyse can still show that the value is there:
// const first = prices["tea"]; if (first !== undefined) { ... }. What else the test shows stays unknown.

// presenceTest is the value that a comparison tests, and the result with which it shows that the value is
// not undefined.
type presenceTest struct {
	tested value
	// shownBy is the result of the comparison that shows it.
	shownBy bool
}

// withPresence is the result of a comparison whose value is not known, and what it shows of the value that
// it tests.
func (prover *prover) withPresence(expression *shimast.BinaryExpression, left, right, result value) value {
	test := prover.presenceTestOf(expression, left, right)
	if test == nil || !test.tested.mayBeAbsent() || result.term.Sort != smt.Boolean {
		return result
	}

	if test.shownBy {
		result.term = smt.And(smt.Not(*test.tested.absent), result.term)
	} else {
		result.term = smt.Or(*test.tested.absent, result.term)
	}

	return result
}

// presenceTestOf reads a comparison as a presenceTest, or gives nil.
func (prover *prover) presenceTestOf(expression *shimast.BinaryExpression, left, right value) *presenceTest {
	operator := expression.OperatorToken.Kind
	if operator == shimast.KindInstanceOfKeyword {
		return &presenceTest{tested: left, shownBy: true}
	}

	kind := equalityKindOf(operator)
	if kind == nil {
		return nil
	}

	switch {
	case isSameAsUndefined(right, kind.isLoose):
		return &presenceTest{tested: left, shownBy: !kind.isEqual}
	case isSameAsUndefined(left, kind.isLoose):
		return &presenceTest{tested: right, shownBy: !kind.isEqual}
	default:
		return prover.typePresence(expression, kind.isEqual)
	}
}

// typePresence is presenceTestOf for typeof value === "...".
func (prover *prover) typePresence(expression *shimast.BinaryExpression, isEqual bool) *presenceTest {
	tested, name := skipOuter(expression.Left), skipOuter(expression.Right)
	if tested.Kind != shimast.KindTypeOfExpression {
		tested, name = name, tested
	}

	if tested.Kind != shimast.KindTypeOfExpression || name.Kind != shimast.KindStringLiteral {
		return nil
	}

	shownBy, operand := isEqual == (name.Text() != undefinedText), skipOuter(tested.Expression())

	if operand.Kind == shimast.KindIdentifier {
		return &presenceTest{tested: prover.value(operand), shownBy: shownBy}
	}

	if key, isSteady := prover.partKeyOf(operand); isSteady {
		if read, found := prover.partReads[key]; found {
			return &presenceTest{tested: read, shownBy: shownBy}
		}
	}

	return nil
}

// isSameAsUndefined reports whether a value is undefined, or null where == makes no difference between the two.
func isSameAsUndefined(compared value, isLoose bool) bool {
	return isUndefined(compared) || isLoose && isWrittenNull(compared)
}

// equalityKind says of an operator whether it is true for equal values, and whether it converts them.
type equalityKind struct {
	isEqual bool
	isLoose bool
}

func equalityKindOf(operator shimast.Kind) *equalityKind {
	switch operator {
	case shimast.KindEqualsEqualsEqualsToken:
		return &equalityKind{isEqual: true, isLoose: false}
	case shimast.KindExclamationEqualsEqualsToken:
		return &equalityKind{isEqual: false, isLoose: false}
	case shimast.KindEqualsEqualsToken:
		return &equalityKind{isEqual: true, isLoose: true}
	case shimast.KindExclamationEqualsToken:
		return &equalityKind{isEqual: false, isLoose: true}
	default:
		return nil
	}
}
