package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A variable that gets several values has the types of all of them, but after one = second it
// is second. The statements before a use, in its block and in the blocks around it, show the
// value when no other place can have stored one in between.

// latestValue is the type of the value that a variable has where it is named, or nil when no
// statement before that shows it.
func (prover *prover) latestValue(name, declaration *shimast.Node) *shape {
	writes, known := prover.writesOf(declaration, enclosingFunction(name))
	if !known {
		return nil
	}

	statement := lastWriterBefore(name, enclosingFunction(name), writes)
	if statement == nil {
		return nil
	}

	return prover.valueLeftBy(statement, declaration, writes)
}

// lastWriterBefore is the last statement before a place that holds one of the writes to a
// variable, or nil when a write around the place can have run after it.
func lastWriterBefore(place, function *shimast.Node, writes []*shimast.Node) *shimast.Node {
	if place.Parent == nil || place.Parent == function {
		return nil
	}

	if isStatementList(place.Parent) {
		if statement := lastWriter(place, writes); statement != nil {
			return statement
		}
	} else if slices.ContainsFunc(writes, canPrecede(place)) {
		return nil
	}

	return lastWriterBefore(place.Parent, function, writes)
}

// lastWriter is the last statement before another one that holds one of the writes, or nil.
func lastWriter(before *shimast.Node, writes []*shimast.Node) *shimast.Node {
	statements := before.Parent.Statements()

	for _, statement := range slices.Backward(statements[:slices.Index(statements, before)]) {
		if slices.ContainsFunc(writes, isInsideOf(statement)) {
			return statement
		}
	}

	return nil
}

// writesOf are the places that give a value to a variable, or false when one of them is not
// in the function: that can run at any time.
func (prover *prover) writesOf(declaration, function *shimast.Node) ([]*shimast.Node, bool) {
	var writes []*shimast.Node

	for _, stored := range prover.valuesOf(declaration) {
		write := stored.target
		if stored.isInitial {
			write = declaration
		}

		if enclosingFunction(write) != function {
			return nil, false
		}

		writes = append(writes, write)
	}

	return writes, len(writes) > settings.EmptyLength
}

func isStatementList(node *shimast.Node) bool {
	return node.Kind == shimast.KindBlock || node.Kind == shimast.KindSourceFile
}

func isInsideOf(outer *shimast.Node) func(node *shimast.Node) bool {
	return func(node *shimast.Node) bool { return isInside(node, outer) }
}

// canPrecede tells the places beside a part of a statement that can run before it: all in a
// loop, and none in the other branch of an if.
func canPrecede(part *shimast.Node) func(place *shimast.Node) bool {
	whole := part.Parent

	return func(place *shimast.Node) bool {
		switch {
		case !isInside(place, whole):
			return false
		case isLoop(whole):
			return true
		case isAssignmentOf(whole, part):
			// The value is worked out before it is stored.
			target := whole.AsBinaryExpression().Left

			return isInside(place, target) && place != skipOuter(target)
		case whole.Kind == shimast.KindIfStatement && part != whole.Expression():
			return isInside(place, whole.Expression())
		default:
			return !isInside(place, part)
		}
	}
}

// isAssignmentOf reports whether an expression stores a value in one place, target = value.
func isAssignmentOf(expression, stored *shimast.Node) bool {
	return expression.Kind == shimast.KindBinaryExpression &&
		expression.AsBinaryExpression().OperatorToken.Kind == shimast.KindEqualsToken &&
		expression.AsBinaryExpression().Right == stored
}

// valueLeftBy is the type of the value that a variable has after a statement that does nothing
// but store it, or nil.
func (prover *prover) valueLeftBy(statement, declaration *shimast.Node, writes []*shimast.Node) *shape {
	written := slices.DeleteFunc(slices.Clone(writes), func(write *shimast.Node) bool {
		return !isInside(write, statement)
	})
	if len(written) != singleMember {
		return nil
	}

	only := written[settings.FirstElement]

	switch {
	case only == declaration && statement.Kind == shimast.KindVariableStatement:
		return prover.givenType(declaration)
	case statement.Kind != shimast.KindExpressionStatement:
		return nil
	}

	assignment := skipOuter(statement.Expression())
	if assignment.Kind != shimast.KindBinaryExpression ||
		!isAssignmentOf(assignment, assignment.AsBinaryExpression().Right) ||
		skipOuter(assignment.AsBinaryExpression().Left) != only {
		return nil
	}

	return prover.valueType(assignment.AsBinaryExpression().Right)
}
