package analyze

import (
	"cmp"
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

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

	assigned := prover.analyzer.assignedNames(node)

	for _, symbol := range inDeclarationOrder(prover.state) {
		if assigned[symbol.Name()] {
			prover.state[symbol] = prover.valueAfterChange(symbol, prover.state[symbol], symbol.Name()+" ("+why+")")
		}
	}
}

// valueAfterChange is the value of a binding after code that may have assigned
// it: another value of its sort where the type of the binding has no other sort,
// and undefined too where the type allows it. The value it had before shows
// neither: let found: string | undefined = "" can hold undefined afterwards.
func (prover *prover) valueAfterChange(symbol *shimast.Symbol, before value, what string) value {
	if !before.isScalar() || symbol.ValueDeclaration() == nil {
		return unknownValue()
	}

	acceptsUndefined := false

	for _, part := range prover.analyzer.unionParts(prover.analyzer.checker.GetTypeOfSymbol(symbol)) {
		sort, found := sortOf(part)

		switch {
		case part.Flags()&shimchecker.TypeFlagsUndefined != noFlags:
			acceptsUndefined = true
		case !found || sort != before.term.Sort:
			return unknownValue()
		default:
		}
	}

	changed := prover.opaqueValue(before.term.Sort, what)
	if !acceptsUndefined {
		return changed
	}

	return changed.withAbsent(prover.opaqueValue(smt.Boolean, what+" is undefined").term)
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
