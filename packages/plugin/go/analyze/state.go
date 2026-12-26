package analyze

import (
	"cmp"
	"iter"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// mergeState joins the states of the two branches of a condition. What neither
// branch changed stays as it is.
func mergeState(condition smt.Term, whenTrue, whenFalse *sharedMap[*shimast.Symbol, value],
) *sharedMap[*shimast.Symbol, value] {
	merged := whenTrue.copied()

	for symbol, values := range whenTrue.differences(whenFalse) {
		if values.left != nil && values.right != nil {
			merged.set(symbol, mergeValue(condition, *values.left, *values.right))
		} else {
			merged.remove(symbol)
		}
	}

	return merged
}

// havoc forgets the value of every binding assigned anywhere in node: the
// code there may run any number of times, or stop at any point. The bindings
// are visited in the order they are declared, not in the random order of Go
// map iteration, so the new constants get the same names on every run.
func (prover *prover) havoc(node *shimast.Node, why string) {
	if prover.analyzer.canChange(node) {
		prover.nextEpoch()
	}

	assigned := assignedNames(node)

	for _, symbol := range inDeclarationOrder(prover.state.entries()) {
		current := prover.state.at(symbol)
		if !assigned[symbol.Name()] {
			continue
		}

		if current.isScalar() {
			prover.state.set(symbol, prover.opaqueValue(current.term.Sort, symbol.Name()+" ("+why+")"))
		} else {
			prover.state.set(symbol, unknownValue())
		}
	}
}

// inDeclarationOrder returns the bindings of a map in the order of their
// declarations (comparePlaces), and those without one first, by their names. Renaming
// an identifier does not change this order.
func inDeclarationOrder[Value any](bindings iter.Seq2[*shimast.Symbol, Value]) []*shimast.Symbol {
	symbols := func(yield func(*shimast.Symbol) bool) {
		bindings(func(symbol *shimast.Symbol, _ Value) bool { return yield(symbol) })
	}

	return slices.SortedFunc(symbols, func(left, right *shimast.Symbol) int {
		first, second := left.ValueDeclaration(), right.ValueDeclaration()

		switch {
		case first != nil && second != nil:
			return comparePlaces(first, second)
		case first != nil:
			return singleArgument
		case second != nil:
			return -singleArgument
		default:
			return cmp.Compare(left.Name(), right.Name())
		}
	})
}
