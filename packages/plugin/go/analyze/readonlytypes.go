package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Whether two references may reach a value is a question of who can write it,
// and TypeScript answers it for every type, also for one whose structure the
// plugin does not read (Readonly<Point>, Page<string>). Whether the prover may
// keep a fact about the value is another question: a method can change the
// object behind a type without a writable field.

// readonlyThroughout reports whether no write through a reference of a type
// can change a value of it.
func (analyzer *Analyzer) readonlyThroughout(current *shimchecker.Type) bool {
	if known, found := analyzer.readonlyTypes[current]; found {
		return known
	}

	result := analyzer.readonlyInside(current, map[*shimchecker.Type]bool{})
	analyzer.readonlyTypes[current] = result

	return result
}

// readonlyInside searches a type that can refer to itself. A generic type can
// make a new type at every step, so the search ends after a number of types,
// and then the value counts as one that can be written.
func (analyzer *Analyzer) readonlyInside(current *shimchecker.Type, seen map[*shimchecker.Type]bool) bool {
	inside := func(part *shimchecker.Type) bool { return analyzer.readonlyInside(part, seen) }

	switch {
	case current == nil:
		return false
	case seen[current], !analyzer.isReferenceType(current):
		return true
	case len(seen) >= settings.MaximumSearchedTypes:
		return false
	default:
	}

	seen[current] = true

	if current.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		return all(current.Types(), inside)
	}

	return analyzer.readonlyObject(current, inside)
}

// readonlyObject does it for a type that is no union.
func (analyzer *Analyzer) readonlyObject(current *shimchecker.Type, inside func(*shimchecker.Type) bool) bool {
	switch {
	case current.Flags()&(shimchecker.TypeFlagsObject|shimchecker.TypeFlagsIntersection) == noFlags:
		// any, unknown, object and a type parameter do not show what is written.
		return false
	case shimchecker.IsTupleType(current):
		return current.TargetTupleType().IsReadonly() && all(analyzer.typeArguments(current), inside)
	case shimchecker.Checker_isArrayType(analyzer.checker, current):
		return current.Symbol().Name() == readonlyArrayTypeName && all(analyzer.typeArguments(current), inside)
	case analyzer.isPlainFunction(current), analyzer.foreignType(current):
		return true
	case analyzer.namedOutside(current):
		// A Map is written through its methods.
		return false
	default:
		return analyzer.readonlyMembers(current, inside)
	}
}

// readonlyMembers reports whether every member of an object type is readonly
// down to its parts. A method cannot be declared readonly: it counts as such
// while the project writes no member under its name.
func (analyzer *Analyzer) readonlyMembers(
	current *shimchecker.Type, inside func(part *shimchecker.Type) bool,
) bool {
	properties := shimchecker.Checker_getPropertiesOfType(analyzer.checker, current)
	indexed := shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current)

	for _, index := range indexed {
		if !index.IsReadonly() || !inside(index.ValueType()) {
			return false
		}
	}

	return len(properties)+len(indexed) > settings.EmptyLength &&
		all(properties, func(property *shimast.Symbol) bool {
			if property.Flags()&shimast.SymbolFlagsMethod != noFlags {
				return !analyzer.isMethodReplaced(property.Name())
			}

			return analyzer.checker.IsReadonlySymbol(property) &&
				inside(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property))
		})
}

// hasReadonlyFields reports whether a method without a visible body cannot
// change the object it is called on through the type of that object. Another
// function in the place of a method is no matter here: what it does is part of
// the effects of the call.
func (analyzer *Analyzer) hasReadonlyFields(current *shimchecker.Type) bool {
	if constraint := analyzer.checker.GetBaseConstraintOfType(current); constraint != nil {
		current = constraint
	}

	objects := shimchecker.TypeFlagsObject | shimchecker.TypeFlagsIntersection
	if current.Flags()&objects == noFlags || shimchecker.IsTupleType(current) ||
		shimchecker.Checker_isArrayType(analyzer.checker, current) || analyzer.namedOutside(current) {
		return analyzer.readonlyThroughout(current)
	}

	properties := shimchecker.Checker_getPropertiesOfType(analyzer.checker, current)

	return len(properties) > settings.EmptyLength &&
		len(shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current)) == settings.EmptyLength &&
		all(properties, func(property *shimast.Symbol) bool {
			return isMethodSymbol(property) ||
				analyzer.checker.IsReadonlySymbol(property) &&
					analyzer.readonlyThroughout(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property))
		})
}

// isMethodSymbol reports whether a member is a method, also in a mapped type
// such as Pick, which makes a property of every member.
func isMethodSymbol(member *shimast.Symbol) bool {
	return member.Flags()&shimast.SymbolFlagsMethod != noFlags ||
		slices.ContainsFunc(member.Declarations(), isDeclaredMethod)
}

// isMethodReplaced reports whether the project writes a member under a name,
// or under one that is not known.
func (analyzer *Analyzer) isMethodReplaced(name string) bool {
	return analyzer.memberIndex().replacedIn(name, func(memberFunction) bool { return true })
}

// isReplacedIn is isMethodReplaced for the member of one object: a function that is
// put into another object under a name that is not known replaces nothing in this one,
// and Object.assign writes it, too.
func (analyzer *Analyzer) isReplacedIn(name string, object *shimast.Node) bool {
	index := analyzer.memberIndex()
	if !index.complete {
		return true
	}

	holder := analyzer.checker.GetTypeAtLocation(object)

	return slices.ContainsFunc(index.copies, func(call *shimast.Node) bool { return analyzer.copies(call, name) }) ||
		index.replacedIn(name, func(member memberFunction) bool {
			return analyzer.canHaveUnnamed(member, name, holder)
		})
}

// copies reports whether a call of Object.assign can write a function under a name into
// an object that was there before.
func (analyzer *Analyzer) copies(call *shimast.Node, name string) bool {
	arguments := call.Arguments()
	if len(arguments) <= singleArgument ||
		skipOuter(arguments[settings.FirstElement]).Kind == shimast.KindObjectLiteralExpression {
		return false
	}

	return isSpread(arguments[settings.FirstElement]) ||
		slices.ContainsFunc(arguments[singleArgument:], func(source *shimast.Node) bool {
			return isSpread(source) ||
				analyzer.canHoldFunction(analyzer.checker.GetTypeAtLocation(skipOuter(source)), name)
		})
}

// canHoldFunction reports whether an object of a type can have a function under a name.
func (analyzer *Analyzer) canHoldFunction(holder *shimchecker.Type, name string) bool {
	if hidesObject(holder) ||
		len(shimchecker.Checker_getIndexInfosOfType(analyzer.checker, holder)) > settings.EmptyLength {
		return true
	}

	member := analyzer.checker.GetPropertyOfType(holder, name)

	return member != nil && analyzer.canTypeBeCalled(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, member))
}

// replacedIn reports whether a member with a name is written, where fits says whether a
// function under a name that is not known can come into the object asked for.
func (index *memberIndex) replacedIn(name string, fits func(member memberFunction) bool) bool {
	return index.replaced[name] || index.replaced[anyName] ||
		slices.ContainsFunc(index.writtenInto[name], fits) || slices.ContainsFunc(index.writtenInto[anyName], fits)
}

// isPlainFunction reports whether every value of a type is a function or a
// class without fields of its own.
func (analyzer *Analyzer) isPlainFunction(current *shimchecker.Type) bool {
	return analyzer.canTypeBeCalled(current) && current.Flags()&shimchecker.TypeFlagsObject != noFlags &&
		len(shimchecker.Checker_getPropertiesOfType(analyzer.checker, current)) == settings.EmptyLength &&
		(analyzer.isCallableType(current) || len(shimchecker.Checker_getSignaturesOfType(
			analyzer.checker, current, shimchecker.SignatureKindConstruct)) > settings.EmptyLength)
}

// carriesObjects reports whether a value of a type that is read from an object
// can be a part of it that code can change. A function is none: who holds it
// holds what it captured, and not the object it was read from.
func (analyzer *Analyzer) carriesObjects(current *shimchecker.Type) bool {
	if current != nil && current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags {
		return slices.ContainsFunc(current.Types(), analyzer.carriesObjects)
	}

	return analyzer.isReferenceType(current) && (current == nil || !analyzer.isPlainFunction(current))
}

// carries is carriesObjects for the value of an expression.
func (analyzer *Analyzer) carries(node *shimast.Node) bool {
	return analyzer.carriesObjects(analyzer.checker.GetTypeAtLocation(node)) || analyzer.isMisled(node)
}

// holdsParts reports whether the elements of an array or the fields of an
// object can be objects that code can change (carriesObjects).
func (analyzer *Analyzer) holdsParts(node *shimast.Node) bool {
	return analyzer.hasPartOf(analyzer.checker.GetTypeAtLocation(node), analyzer.carriesObjects)
}
