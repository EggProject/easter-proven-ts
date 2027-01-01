package analyze

import (
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// constituentsOf are the types of which a value of a type has one: a type parameter, and every
// other type that depends on one, stands for its constraint, a union for its members, and undefined
// and null are left out. The parts of an intersection stay together. It is nil when that is not
// known: a member is any, unknown or a type parameter without a constraint, or no member is left. A
// value can also have a type that extends the constituent.
func (analyzer *Analyzer) constituentsOf(current *shimchecker.Type) []*shimchecker.Type {
	search := &constituentSearch{analyzer: analyzer, seen: map[*shimchecker.Type]bool{}, found: nil}
	if !search.add(current) {
		return nil
	}

	return search.found
}

type constituentSearch struct {
	analyzer *Analyzer
	seen     map[*shimchecker.Type]bool
	found    []*shimchecker.Type
}

// add finds the constituents of one type, and reports whether they are known.
func (search *constituentSearch) add(current *shimchecker.Type) bool {
	const (
		absent    = shimchecker.TypeFlagsUndefined | shimchecker.TypeFlagsNull | shimchecker.TypeFlagsNever
		dependent = shimchecker.TypeFlagsInstantiableNonPrimitive | shimchecker.TypeFlagsIntersection
	)

	if current == nil || current.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags {
		return false
	}

	if search.seen[current] || current.Flags()&absent != noFlags {
		return true
	}

	search.seen[current] = true

	switch constraint := search.analyzer.checker.GetBaseConstraintOfType(current); {
	case current.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		return all(current.Types(), search.add)
	case current.Flags()&dependent != noFlags && constraint != current:
		return search.add(constraint)
	default:
		search.found = append(search.found, current)

		return true
	}
}
