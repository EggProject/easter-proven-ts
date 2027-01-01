package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// A !, and an assertion, can only claim that a value is not undefined or null: names.pop()!, total!: number. Such
// a value counts as one that can be missing.

// claimedPresent is what a variable gets from an expression with a ! or an assertion. The type of the variable does not
// show any more that the value can be undefined or null: const price = prices.pop()!.
func (prover *prover) claimedPresent(given *shimast.Node, stored value) value {
	claimed := prover.claimedThere(given, stored)

	if sort, isScalar := prover.analyzer.sortOfType(given); isScalar && !claimed.isKnown() && claimed.mayBeAbsent() {
		read := prover.opaqueValue(sort, nodeText(prover.file, skipOuter(given)))

		return read.withAbsent(*claimed.absent)
	}

	return claimed
}

// claimedThere is a value of which only an assertion or a ! says that it is not undefined or null.
func (prover *prover) claimedThere(given *shimast.Node, stored value) value {
	isHidden := stored.term.Mark&hiddenMark != noFlags
	isShown := !isHidden && (stored.isKnown() || stored.mayBeAbsent())

	if given == nil || isShown || stored.isUnchecked() || !prover.claimsPart(given) {
		return stored
	}

	label := nodeText(prover.file, skipOuter(given)) + absentSuffix + uncheckedReason

	return stored.withAbsent(prover.opaqueValue(smt.Boolean, label).term)
}

// claimsPart reports whether the type around an expression leaves undefined or null out of its own.
func (prover *prover) claimsPart(given *shimast.Node) bool {
	const nothing = shimchecker.TypeFlagsUndefined | shimchecker.TypeFlagsNull

	source, checker := skipOuter(given), prover.analyzer.checker

	return source != given && hasPart(checker.GetTypeAtLocation(source), nothing) &&
		!hasPart(checker.GetTypeAtLocation(given), nothing|shimchecker.TypeFlagsAnyOrUnknown)
}

// readsClaimedField reports whether an expression reads a field of which only a ! says that it has a value.
func (prover *prover) readsClaimedField(node *shimast.Node) bool {
	member := prover.analyzer.checker.GetSymbolAtLocation(node)

	return member != nil && isClaimedName(member)
}

// isClaimedName reports whether only a ! says that a field of a class or a variable has a value:
// total!: number.
func isClaimedName(symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()
	if declaration == nil {
		return false
	}

	switch declaration.Kind {
	case shimast.KindPropertyDeclaration:
		mark := declaration.PostfixToken()

		return mark != nil && mark.Kind == shimast.KindExclamationToken
	case shimast.KindVariableDeclaration:
		return declaration.AsVariableDeclaration().ExclamationToken != nil
	default:
		return false
	}
}

// missingElement is when a method that gives an element of an array gives undefined, because there is none:
// prices.pop()!, prices.at(0)!. It is nil where that is not known, and where no type claims that there is one.
func (prover *prover) missingElement(call, callee *shimast.Node, receiver value, arguments []value) *smt.Term {
	if receiver.array == nil || !prover.claimsPart(outside(call)) || !prover.analyzer.isArrayMethodCall(call) ||
		prover.analyzer.mayHoldUndefined(callee.Expression()) {
		return nil
	}

	position := settings.FirstElement

	switch name, _ := prover.analyzer.accessedName(callee); name {
	case popMethod, shiftMethod:
	case atMethod:
		literal, found := literalIndex(append(arguments, unknownValue())[settings.FirstElement])
		if !found || isSpread(call.Arguments()[settings.FirstElement]) {
			return nil
		}

		position = literal
	default:
		return nil
	}

	isMissing := smt.Compare(
		settings.LessOrEqual,
		prover.snapshotOf(receiver.array).length,
		smt.Number(float64(position)),
	)

	return &isMissing
}

// mayHoldUndefined reports whether an element of a list can be undefined.
func (analyzer *Analyzer) mayHoldUndefined(list *shimast.Node) bool {
	element := analyzer.checker.GetNumberIndexType(analyzer.checker.GetTypeAtLocation(list))

	return element == nil || isUntyped(element) || analyzer.mayBeUndefined(element)
}

// withoutElement is the element that a method gives when it is known where there is none.
func withoutElement(element value, isMissing *smt.Term) value {
	if isMissing == nil || element.isKnown() || element.mayBeAbsent() {
		return element
	}

	return element.withAbsent(*isMissing)
}

// claimedName is the value of a variable that the function does not follow: let price!: number.
func (prover *prover) claimedName(read value, symbol *shimast.Symbol, label string) value {
	if symbol == nil || !isClaimedName(symbol) || read.mayBeAbsent() {
		return read
	}

	return read.withAbsent(prover.opaqueValue(smt.Boolean, label+absentSuffix+uncheckedReason).term)
}

// claimsField reports whether a field of a class is one that isClaimedName finds.
func (analyzer *Analyzer) claimsField(class *shimast.Node, name string) bool {
	if class == nil || !isClassLike(class) || class.Symbol() == nil {
		return false
	}

	member := analyzer.checker.GetPropertyOfType(
		shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, class.Symbol()), name)

	return member != nil && isClaimedName(member)
}
