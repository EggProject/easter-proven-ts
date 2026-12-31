package analyze

import (
	"cmp"
	"iter"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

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
		prover.startsRun(prover.epoch, prover.runOf(node))
	}

	prover.forgetOutside()

	assigned := prover.analyzer.assignedNames(node)

	for _, symbol := range inDeclarationOrder(prover.state.entries()) {
		if assigned[symbol.Name()] {
			prover.state.set(symbol,
				prover.valueAfterChange(symbol, prover.state.at(symbol), symbol.Name()+" ("+why+")"))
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
