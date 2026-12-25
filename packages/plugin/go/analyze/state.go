package analyze

import (
	"cmp"
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

func copyState(state map[*shimast.Symbol]value) map[*shimast.Symbol]value {
	copied := make(map[*shimast.Symbol]value, len(state))
	maps.Copy(copied, state)

	return copied
}

// mergeState joins the states of the two branches of a condition.
func mergeState(condition smt.Term, whenTrue, whenFalse map[*shimast.Symbol]value) map[*shimast.Symbol]value {
	merged := map[*shimast.Symbol]value{}

	for symbol, left := range whenTrue {
		if right, found := whenFalse[symbol]; found {
			merged[symbol] = mergeValue(condition, left, right)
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

	for _, symbol := range inDeclarationOrder(prover.state) {
		current := prover.state[symbol]
		if !assigned[symbol.Name()] {
			continue
		}

		if current.isScalar() {
			prover.state[symbol] = prover.opaqueValue(current.term.Sort, symbol.Name()+" ("+why+")")
		} else {
			prover.state[symbol] = unknownValue()
		}
	}
}

// inDeclarationOrder returns the bindings of a map ordered by the position of
// their declaration. Renaming an identifier does not change this order.
func inDeclarationOrder[Value any](bindings map[*shimast.Symbol]Value) []*shimast.Symbol {
	return slices.SortedFunc(maps.Keys(bindings), func(left, right *shimast.Symbol) int {
		return cmp.Compare(declarationPosition(left), declarationPosition(right))
	})
}

// declarationPosition is where the declaration of a binding starts.
func declarationPosition(symbol *shimast.Symbol) int {
	if declaration := symbol.ValueDeclaration(); declaration != nil {
		return declaration.Pos()
	}

	return noPosition
}
