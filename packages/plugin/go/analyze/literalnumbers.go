package analyze

import (
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// Two numbers that are known give a number that is known: a double of Go is a double of
// JavaScript, and + - * / and the comparisons round and compare as IEEE 754 says in both. In a
// loop that is written out, the counter is then a number in each iteration, and not a sum as
// long as the loop has run.

// calculated is left <operator> right for + - * /.
func calculated(operator string, left, right smt.Term) smt.Term {
	known, found := knownNumbers(left, right)
	if !found {
		return smt.Arithmetic(operator, left, right)
	}

	switch operator {
	case addition:
		return smt.Number(known.left + known.right)
	case settings.Subtraction:
		return smt.Number(known.left - known.right)
	case multiplication:
		return smt.Number(known.left * known.right)
	default:
		return smt.Number(known.left / known.right)
	}
}

// compared is left <operator> right for the comparisons of two numbers.
func compared(operator string, left, right smt.Term) smt.Term {
	known, found := knownNumbers(left, right)
	if !found {
		return smt.Compare(operator, left, right)
	}

	switch operator {
	case settings.LessThan:
		return smt.BooleanLiteral(known.left < known.right)
	case settings.LessOrEqual:
		return smt.BooleanLiteral(known.left <= known.right)
	case settings.GreaterThan:
		return smt.BooleanLiteral(known.left > known.right)
	case settings.GreaterOrEqual:
		return smt.BooleanLiteral(known.left >= known.right)
	case "===":
		return smt.BooleanLiteral(known.left == known.right)
	default:
		return smt.Compare(operator, left, right)
	}
}

// numberPair are two numbers that the code names.
type numberPair struct{ left, right float64 }

func knownNumbers(left, right smt.Term) (numberPair, bool) {
	first, isFirstKnown := left.NumberLiteral()
	second, isSecondKnown := right.NumberLiteral()

	return numberPair{left: first, right: second}, isFirstKnown && isSecondKnown
}

// isLiteral reports whether a condition is written as true or as false.
func isLiteral(condition smt.Term) bool {
	return condition.Text == settings.TrueText || condition.Text == settings.FalseText
}
