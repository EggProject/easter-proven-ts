package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// Every write to a variable with a declared type is proven to keep the type, in each function
// that writes it. So a function can rely on the type when it reads a variable that it does not
// declare. The value stays the same until the function writes the variable, or other code runs.

// outsideVariable is the value of a variable that the function does not declare.
func (prover *prover) outsideVariable(identifier *shimast.Node, symbol *shimast.Symbol) value {
	if symbol == nil {
		return prover.opaqueOf(identifier, identifier.Text()+outsideReason)
	}

	if known, found := prover.outside.get(symbol); found {
		return known
	}

	read := prover.trustedValue(identifier, symbol)
	if read.isKnown() {
		prover.outside.set(symbol, read)
	}

	return read
}

// beginsWithItsType reports whether a variable outside the function has a value of its declared
// type whenever it can be read. A read before the declaration has run throws for let and const,
// and gives undefined for var. The variable of a function that is declared behind the read stays
// unknown, because the function can fail at every call. The first value of a declaration without
// code is never proven.
func beginsWithItsType(identifier *shimast.Node, symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()

	return declaration != nil && !isAmbient(declaration) &&
		(isModuleVariable(symbol) || declaration.Pos() <= identifier.Pos()) &&
		(symbol.Flags()&shimast.SymbolFlagsFunctionScopedVariable == noFlags ||
			declaration.Kind == shimast.KindParameter)
}

// outsideReason is why a variable is not known.
const outsideReason = " (declared outside this function)"

// outsideScalar is a number, a string or a boolean that another function can have written: a
// value that nobody knows, with the condition of its declared type. A disproof does not rely on
// it, because the variable may never hold that value.
func (prover *prover) outsideScalar(identifier *shimast.Node) value {
	what := identifier.Text() + outsideReason

	declared := prover.analyzer.checkedType(identifier)
	if declared == nil {
		return prover.opaqueOf(identifier, what)
	}

	// Of a type without a condition nothing follows that TypeScript does not know.
	inner, canBeAbsent := optionalInner(declared)
	if inner.kind != shapeScalar || inner.contract.Predicate == nil {
		return prover.opaqueOf(identifier, what)
	}

	read := prover.opaqueValue(sortOfPrimitive(inner.contract.Primitive), what)
	present := smt.BooleanLiteral(true)

	if canBeAbsent {
		absent := prover.opaqueValue(smt.Boolean, what+" is undefined").term
		read, present = read.withAbsent(absent), smt.Not(absent)
	}

	prover.assume([]smt.Term{implies(present, smt.ApplyPredicate(inner.contract.Predicate, read.term))},
		identifier.Text()+": "+shapeLabel(declared))

	return read
}

// setOutside notes what this function stored in a variable that it does not declare.
func (prover *prover) setOutside(symbol *shimast.Symbol, stored value) {
	if stored.isScalar() {
		prover.outside.set(symbol, stored)
	} else {
		prover.outside.remove(symbol)
	}
}

// forgetOutside ends what is known about the variables that the function does not declare:
// other code can write them.
func (prover *prover) forgetOutside() { prover.outside = prover.outside.emptied() }
