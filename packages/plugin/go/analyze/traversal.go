package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// traversalEnds reports whether taking every element of a value that is no array
// and no text ends, and why that is not proven. The statement is the for...of
// statement or the call of forEach that takes the elements.
func (prover *prover) traversalEnds(statement *shimast.Node, iterable value) (bool, string) {
	return false, "the prover does not know whether the elements of " +
		nodeText(prover.file, iteratedExpression(statement)) + " come to an end"
}
