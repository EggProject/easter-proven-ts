package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// A field of a generic class without an annotation has the type of what is stored in it:
// current = this.first() is a Type of Cell<Type>. No annotation shows that, only the checker
// does, so the plugin could not tell a Cell<number> from a Cell<PositiveNumber> by it.

// isInferredField reports whether the type of a field of a class without an annotation, or of
// a get of a class, names a type parameter that stands for a type with a condition at this
// use. A get makes no field, so nothing compares it either. A function that is written in a
// field says itself what it takes and gives.
func (analyzer *Analyzer) isInferredField(member *shimast.Node) bool {
	return analyzer.scope != nil && member.ModifierFlags()&shimast.ModifierFlagsStatic == noFlags &&
		(isFieldWithoutType(member) || member.Kind == shimast.KindGetAccessor && isClassLike(member.Parent)) &&
		analyzer.hidesArgument(analyzer.checker.GetTypeAtLocation(member), map[*shimchecker.Type]bool{})
}

// isFieldWithoutType reports whether a member is a field without an annotation that holds
// something else than a function that is written there.
func isFieldWithoutType(member *shimast.Node) bool {
	return member.Kind == shimast.KindPropertyDeclaration && member.Type() == nil &&
		(member.Initializer() == nil || !isFunctionExpression(member.Initializer()))
}

// hidesArgument reports whether a type of the checker is made of a type parameter that stands
// for a type with a condition at this use, or says nothing about its value, as any does.
func (analyzer *Analyzer) hidesArgument(current *shimchecker.Type, met map[*shimchecker.Type]bool) bool {
	if current == nil || met[current] {
		return false
	}

	met[current] = true

	hides := func(part *shimchecker.Type) bool { return analyzer.hidesArgument(part, met) }

	switch {
	case current.Flags()&shimchecker.TypeFlagsTypeParameter != noFlags:
		stands := analyzer.scope.parameters[current.Symbol()]

		return stands != nil && analyzer.mayHaveConditions(stands)
	case current.Flags()&(shimchecker.TypeFlagsAny|shimchecker.TypeFlagsInstantiable) != noFlags:
		return slices.ContainsFunc(slices.Collect(maps.Values(analyzer.scope.parameters)), analyzer.mayHaveConditions)
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(current.Types(), hides)
	case current.Flags()&shimchecker.TypeFlagsObject == noFlags:
		return false
	default:
		return slices.ContainsFunc(analyzer.typeArguments(current), hides) ||
			analyzer.memberHidesArgument(current, hides)
	}
}

// memberHidesArgument is hidesArgument for the members of an object type without a name. A
// type with a name shows everything in its type arguments.
func (analyzer *Analyzer) memberHidesArgument(
	current *shimchecker.Type, hides func(part *shimchecker.Type) bool,
) bool {
	if current.ObjectFlags()&shimchecker.ObjectFlagsAnonymous == noFlags {
		return false
	}

	hidesIn := func(member *shimast.Symbol) bool {
		return hides(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, member))
	}

	return slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(analyzer.checker, current), hidesIn) ||
		slices.ContainsFunc(analyzer.indexedTypes(current), hides) ||
		slices.ContainsFunc(analyzer.signaturesOf(current), func(signature *shimchecker.Signature) bool {
			return slices.ContainsFunc(signature.Parameters(), hidesIn) ||
				hides(shimchecker.Checker_getReturnTypeOfSignature(analyzer.checker, signature))
		})
}
