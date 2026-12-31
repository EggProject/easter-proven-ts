package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Whether two references may reach a value is a question of who can write it,
// and TypeScript answers it for every type, also for one whose structure the
// plugin does not read (a tuple with a rest element). Whether the prover may
// keep a fact about the value is another question: a method can change the
// object behind a type without a writable field.

// readonlyThroughout reports whether no write through a reference of a type
// can change a value of it.
func (analyzer *Analyzer) readonlyThroughout(current *shimchecker.Type) bool {
	if known, found := analyzer.readonlyTypes[current]; found {
		return known
	}

	result := analyzer.newTypeSearch().isReadonly(current)
	analyzer.readonlyTypes[current] = result

	return result
}

// isReadonly searches a type that can refer to itself. A generic type can
// make a new type at every step, so the search has an end (typeSearch), and then
// the value counts as one that can be written.
func (search *typeSearch) isReadonly(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return false
	case search.leaves(current):
		return true
	case search.isEndless():
		return false
	default:
	}

	search.enter(current)

	switch {
	case current.Flags()&shimchecker.TypeFlagsUnion != noFlags:
		return all(current.Types(), search.isReadonly)
	case current.Flags()&shimchecker.TypeFlagsSubstitution != noFlags:
		// NoInfer stands for the type in it.
		return search.isReadonly(current.AsSubstitutionType().BaseType())
	default:
		return search.analyzer.readonlyObject(current, search.isReadonly)
	}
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
	case analyzer.beginsOutside(current):
		// A Map is written through its methods.
		return false
	default:
		return analyzer.readonlyMembers(current, inside)
	}
}

// ownProperties are the members of an object type without those that it has from a type
// declared outside the project or from an array, and whether nobody can write what such a type
// brings. Its members do not show that: the only field of a Map is the readonly size.
func (analyzer *Analyzer) ownProperties(
	current *shimchecker.Type, inside func(part *shimchecker.Type) bool,
) ([]*shimast.Symbol, bool) {
	properties := shimchecker.Checker_getPropertiesOfType(analyzer.checker, current)

	outside := analyzer.outsideParts(current, map[*shimchecker.Type]bool{})
	if len(outside) == settings.EmptyLength {
		return properties, true
	}

	return slices.DeleteFunc(slices.Clone(properties), analyzer.declaredOutside),
		all(outside, func(part *shimchecker.Type) bool { return analyzer.foreignType(part) || inside(part) })
}

// outsideParts are the types declared outside the project, and the arrays, that a type of the
// project extends or is made of.
func (analyzer *Analyzer) outsideParts(
	current *shimchecker.Type, seen map[*shimchecker.Type]bool,
) []*shimchecker.Type {
	var parts []*shimchecker.Type

	for _, part := range analyzer.extendedParts(current) {
		switch {
		case seen[part]:
		case analyzer.isArrayLike(part), analyzer.beginsOutside(part):
			parts = append(parts, part)
		default:
			seen[part] = true
			parts = append(parts, analyzer.outsideParts(part, seen)...)
		}
	}

	return parts
}

// beginsOutside is namedOutside also for a type to which the project adds members of its own
// (declare global).
func (analyzer *Analyzer) beginsOutside(current *shimchecker.Type) bool {
	named := shimchecker.ObjectFlagsClassOrInterface | shimchecker.ObjectFlagsReference

	return analyzer.namedOutside(current) || current.ObjectFlags()&named != noFlags && current.Symbol() != nil &&
		slices.ContainsFunc(current.Symbol().Declarations(), func(declaration *shimast.Node) bool {
			return !analyzer.isProjectFile(sourceFileOf(declaration))
		})
}

// extendedParts are the members of an intersection, or the types that an interface or a class
// extends.
func (analyzer *Analyzer) extendedParts(current *shimchecker.Type) []*shimchecker.Type {
	const extending = shimast.SymbolFlagsClass | shimast.SymbolFlagsInterface

	switch {
	case current.Flags()&shimchecker.TypeFlagsIntersection != noFlags:
		return current.Types()
	case current.Symbol() == nil || current.Symbol().Flags()&extending == noFlags:
		return nil
	default:
		return shimchecker.Checker_getBaseTypes(
			analyzer.checker, shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, current.Symbol()))
	}
}

// readonlyMembers reports whether every member of an object type is readonly
// down to its parts. A method cannot be declared readonly: it counts as such
// while the project writes no member under its name.
func (analyzer *Analyzer) readonlyMembers(
	current *shimchecker.Type, inside func(part *shimchecker.Type) bool,
) bool {
	properties, outsideReadonly := analyzer.ownProperties(current, inside)
	if !outsideReadonly {
		return false
	}

	indexed := shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current)

	for _, index := range indexed {
		if !index.IsReadonly() || !inside(index.ValueType()) {
			return false
		}
	}

	return analyzer.showsMembers(current) &&
		all(properties, func(property *shimast.Symbol) bool {
			if property.Flags()&shimast.SymbolFlagsMethod != noFlags {
				return !analyzer.isMethodReplaced(property.Name())
			}

			return analyzer.checker.IsReadonlySymbol(property) &&
				inside(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property))
		})
}

// showsMembers reports whether an object type has a member: a value of the type {} can be any object.
func (analyzer *Analyzer) showsMembers(current *shimchecker.Type) bool {
	return len(shimchecker.Checker_getPropertiesOfType(analyzer.checker, current))+
		len(shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current)) > settings.EmptyLength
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
	if current.Flags()&objects == noFlags || analyzer.isArrayLike(current) || analyzer.beginsOutside(current) {
		return analyzer.readonlyThroughout(current)
	}

	properties, outsideReadonly := analyzer.ownProperties(current, analyzer.readonlyThroughout)

	return outsideReadonly && analyzer.showsMembers(current) &&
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

// isReplacedIn is isMethodReplaced for a class that a namespace, a class or an object
// literal holds, here its declaration: a value that is put into another object replaces
// nothing in this one, new cannot run an arrow function, and Object.assign writes the
// member, too.
func (analyzer *Analyzer) isReplacedIn(name string, holder *shimast.Node) bool {
	index, current := analyzer.memberIndex(), analyzer.typeOfObject(holder)
	if analyzer.isCopied(name, holder) || analyzer.getsConcealed(current, analyzer.objectAt(holder)) {
		return true
	}

	return index.replacedIn(name, func(member memberFunction) bool {
		return (member.declaration == nil || member.declaration.Kind != shimast.KindArrowFunction) &&
			analyzer.canBeWrittenInto(member, holder) && analyzer.canHaveUnnamed(member, name, current)
	})
}

// isCopied reports whether Object.assign can write a class or a function under a name into
// an object that was there before: another object of the project has one under that name.
// The type of the source does not show every member that it brings.
func (analyzer *Analyzer) isCopied(name string, holder *shimast.Node) bool {
	index := analyzer.memberIndex()

	return !index.complete || index.copies && (slices.ContainsFunc(index.ownersOf(name),
		func(owner *shimast.Node) bool { return owner != holder }) ||
		slices.ContainsFunc(analyzer.exporters(name), func(exporter *shimast.Node) bool {
			// Two blocks of one namespace are one object.
			return analyzer.checker.GetMergedSymbol(exporter.Symbol()) != analyzer.symbolOf(holder)
		}))
}

// ownersOf are the first two different owners of the functions that a member with a name can
// run: with two of them, every object has another one.
func (index *memberIndex) ownersOf(name string) []*shimast.Node {
	owners, found := index.owners[name]
	if found {
		return owners
	}

	for _, member := range index.under(memberKey{name: name, kind: calledMember}) {
		if !member.isConcealed() && !slices.Contains(owners, member.owner) {
			owners = append(owners, member.owner)
		}

		if len(owners) > singleMember {
			break
		}
	}

	index.owners[name] = owners

	return owners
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
