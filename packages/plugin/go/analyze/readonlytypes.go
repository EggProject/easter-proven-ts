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
	case analyzer.isFunctionOrClass(current), analyzer.isWithoutCondition(current):
		return true
	case analyzer.beginsOutside(current):
		// A Map is written through its methods, and a type of a package with a condition through
		// its fields.
		return analyzer.hasForeignArguments(current) && analyzer.readonlyMembers(current, inside)
	default:
		return analyzer.readonlyMembers(current, inside)
	}
}

// ownMembers are the properties that an object type does not have from a type declared outside
// the project or from an array.
type ownMembers struct {
	properties []*shimast.Symbol
	// extendsOutside is set when the type extends such a type.
	extendsOutside bool
	// outsideReadonly is set when nobody can write what such a type brings. Its members do not
	// show that: the only field of a Map is the readonly size.
	outsideReadonly bool
}

func (analyzer *Analyzer) ownMembersOf(
	current *shimchecker.Type, inside func(part *shimchecker.Type) bool,
) ownMembers {
	properties := shimchecker.Checker_getPropertiesOfType(analyzer.checker, current)

	// Of a type of the library to which the project adds members, only these are its own.
	isExtended := analyzer.beginsOutside(current)
	outside := analyzer.outsideParts(current, map[*shimchecker.Type]bool{})

	if isExtended && analyzer.isDeclaredWithCondition(current) || !isExtended && len(outside) == settings.EmptyLength {
		return ownMembers{
			properties: properties, extendsOutside: false, outsideReadonly: !analyzer.bringsWriters(properties),
		}
	}

	own := slices.DeleteFunc(slices.Clone(properties), analyzer.declaredOutside)

	return ownMembers{
		properties:      own,
		extendsOutside:  true,
		outsideReadonly: !analyzer.bringsWriters(own) && (isExtended || all(outside, inside)),
	}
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
		case analyzer.isArrayLike(part), analyzer.beginsOutside(part),
			part.ObjectFlags()&shimchecker.ObjectFlagsMapped != noFlags:
			parts = append(parts, part)
		default:
			seen[part] = true
			parts = append(parts, analyzer.outsideParts(part, seen)...)
		}
	}

	return parts
}

// isWithoutCondition reports whether a value of a type belongs to code outside the project, and
// no write to it can break a condition of the library.
func (analyzer *Analyzer) isWithoutCondition(current *shimchecker.Type) bool {
	return analyzer.foreignType(current) && !analyzer.isDeclaredWithCondition(current)
}

// hasForeignArguments reports whether no type argument of a type outside the project stands for a value
// that the project can have a condition for. It is foreignType for a type to which the project adds members.
func (analyzer *Analyzer) hasForeignArguments(current *shimchecker.Type) bool {
	return !analyzer.hidesCondition(current) && all(analyzer.typeArguments(current), analyzer.foreignType)
}

// isDeclaredWithCondition reports whether a declaration of a type outside the project has a condition of
// the library in it, as a type of a package can have. A write breaks it, although the type is not of the project.
func (analyzer *Analyzer) isDeclaredWithCondition(current *shimchecker.Type) bool {
	return current.Symbol() != nil &&
		slices.ContainsFunc(current.Symbol().Declarations(), func(declaration *shimast.Node) bool {
			return analyzer.isWrittenOutside(declaration) &&
				analyzer.declaresContract(declaration, map[*shimast.Node]bool{})
		})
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
// extends, with the type arguments of the type in them.
func (analyzer *Analyzer) extendedParts(current *shimchecker.Type) []*shimchecker.Type {
	const extending = shimast.SymbolFlagsClass | shimast.SymbolFlagsInterface

	switch {
	case current.Flags()&shimchecker.TypeFlagsIntersection != noFlags:
		return current.Types()
	case current.Symbol() == nil || current.Symbol().Flags()&extending == noFlags:
		return nil
	default:
		declared := shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, current.Symbol())

		return analyzer.withArgumentsOf(
			current, declared, shimchecker.Checker_getBaseTypes(analyzer.checker, declared))
	}
}

// withArgumentsOf are the types that a generic declaration extends, with the type arguments of
// a use of it in the place of its type parameters.
func (analyzer *Analyzer) withArgumentsOf(
	current, declared *shimchecker.Type, bases []*shimchecker.Type,
) []*shimchecker.Type {
	parameters, arguments := analyzer.typeArguments(declared), analyzer.typeArguments(current)

	count := min(len(parameters), len(arguments))
	if current == declared || count == settings.EmptyLength {
		return bases
	}

	mapper := shimchecker.Checker_newTypeMapper(parameters[:count], arguments[:count])
	used := make([]*shimchecker.Type, settings.EmptyLength, len(bases))

	for _, base := range bases {
		used = append(used, shimchecker.Checker_instantiateType(analyzer.checker, base, mapper))
	}

	return used
}

// readonlyMembers reports whether every member of an object type is readonly
// down to its parts. A method cannot be declared readonly, and neither can a function or a class
// that a module or a namespace exports: it counts as such while the project writes no member
// under its name.
func (analyzer *Analyzer) readonlyMembers(
	current *shimchecker.Type, inside func(part *shimchecker.Type) bool,
) bool {
	const withoutModifier = shimast.SymbolFlagsMethod | shimast.SymbolFlagsFunction | shimast.SymbolFlagsClass

	members := analyzer.ownMembersOf(current, inside)

	return members.outsideReadonly && analyzer.showsMembers(current) &&
		analyzer.hasReadonlyKeys(current, members.extendsOutside, inside) &&
		all(members.properties, func(property *shimast.Symbol) bool {
			if property.Flags()&withoutModifier != noFlags {
				return !analyzer.isMethodReplaced(property.Name())
			}

			return analyzer.isReadonlyProperty(property, inside)
		})
}

// isReadonlyProperty reports whether nobody can write a property or the value in it. What a type
// from outside the project holds, such as the cause of an Error, belongs to code outside it.
func (analyzer *Analyzer) isReadonlyProperty(
	property *shimast.Symbol, inside func(part *shimchecker.Type) bool,
) bool {
	return analyzer.checker.IsReadonlySymbol(property) && (analyzer.isOfForeignType(property) ||
		inside(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property)))
}

// bringsWriters reports whether an object type has a method that changes a value from outside the
// project as a property that is no method, as Readonly<Map<string, number>> has the readonly
// property set. The type of such a property does not show the Map, so the types that its methods
// store decide, and a method of a package that TypeScript shows no more about counts as a writer.
func (analyzer *Analyzer) bringsWriters(properties []*shimast.Symbol) bool {
	var stores, others []*shimast.Symbol

	for _, property := range properties {
		switch {
		case !analyzer.isMappedMethod(property):
		case !isStandardLibraryFile(sourceFileOf(property.Declarations()[settings.FirstElement])):
			return true
		case slices.Contains(collectionStores(), property.Name()):
			stores = append(stores, property)
		case slices.Contains(collectionWriters(), property.Name()), slices.Contains(arrayWriters(), property.Name()):
			others = append(others, property)
		default:
		}
	}

	if len(stores) == settings.EmptyLength {
		return len(others) > settings.EmptyLength
	}

	return !all(stores, analyzer.takesOnlyForeign)
}

// isMappedMethod reports whether a property that is no method comes from a method that a type
// outside the project declares, whose values the project can hold a condition for.
func (analyzer *Analyzer) isMappedMethod(property *shimast.Symbol) bool {
	if property.Flags()&shimast.SymbolFlagsMethod != noFlags || !analyzer.declaredOutside(property) {
		return false
	}

	kind := property.Declarations()[settings.FirstElement].Kind

	return (kind == shimast.KindMethodSignature || kind == shimast.KindMethodDeclaration) &&
		!analyzer.isOfForeignType(property)
}

// isOfForeignType reports whether a member comes from a type whose values belong to code outside the
// project, whatever its type arguments are: a Date, a Promise, a Uint8Array, and no Map.
func (analyzer *Analyzer) isOfForeignType(member *shimast.Symbol) bool {
	if !analyzer.declaredOutside(member) {
		return false
	}

	owner := member.Declarations()[settings.FirstElement].Parent
	if owner.Symbol() == nil || owner.Kind != shimast.KindInterfaceDeclaration && !isClass(owner) {
		return false
	}

	declared := analyzer.mergedType(owner)

	return !analyzer.isDeclaredWithCondition(declared) &&
		(owner.Symbol().Name() == promiseTypeName ||
			all(analyzer.typeArguments(declared), func(parameter *shimchecker.Type) bool {
				constraint := analyzer.checker.GetBaseConstraintOfType(parameter)

				return constraint != nil && !analyzer.canHaveCondition(constraint) && analyzer.foreignType(constraint)
			}))
}

// takesOnlyForeign reports whether every parameter of a function has a type whose values belong to
// code outside the project, and none that can have a condition.
func (analyzer *Analyzer) takesOnlyForeign(property *shimast.Symbol) bool {
	signatures := shimchecker.Checker_getSignaturesOfType(analyzer.checker,
		shimchecker.Checker_getTypeOfSymbol(analyzer.checker, property), shimchecker.SignatureKindCall)

	return len(signatures) > settings.EmptyLength && all(signatures, func(signature *shimchecker.Signature) bool {
		return all(signature.Parameters(), func(parameter *shimast.Symbol) bool {
			taken := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, parameter)

			return analyzer.foreignType(taken) && !analyzer.canHaveCondition(taken)
		})
	})
}

// hasReadonlyKeys reports whether every index signature of an object type is readonly down to
// its parts. For a type that extends one from outside the project, the answer for that one covers
// the index signatures it brings.
func (analyzer *Analyzer) hasReadonlyKeys(
	current *shimchecker.Type, extendsOutside bool, inside func(part *shimchecker.Type) bool,
) bool {
	for _, index := range shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current) {
		isCovered := extendsOutside && analyzer.isWrittenOutside(index.Declaration())
		if !isCovered && (!index.IsReadonly() || !inside(index.ValueType())) {
			return false
		}
	}

	return true
}

// isWrittenOutside reports whether a declaration stands in a file outside the project. An index
// signature that TypeScript works out has none.
func (analyzer *Analyzer) isWrittenOutside(declaration *shimast.Node) bool {
	return declaration != nil && !analyzer.isProjectFile(sourceFileOf(declaration))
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

	members := analyzer.ownMembersOf(current, analyzer.readonlyThroughout)

	return members.outsideReadonly && analyzer.showsMembers(current) &&
		len(shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current)) == settings.EmptyLength &&
		all(members.properties, func(property *shimast.Symbol) bool {
			return isMethodSymbol(property) || analyzer.isReadonlyProperty(property, analyzer.readonlyThroughout)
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

// isFunctionOrClass reports whether every value of a type is a function or a class, whose own
// fields do not count: a declared one, one of a type outside the project, or one without members.
// An interface or an object type of the project with a call signature shows fields that code can write.
func (analyzer *Analyzer) isFunctionOrClass(current *shimchecker.Type) bool {
	const declared = shimast.SymbolFlagsFunction | shimast.SymbolFlagsMethod | shimast.SymbolFlagsClass

	signatures := len(shimchecker.Checker_getSignaturesOfType(
		analyzer.checker, current, shimchecker.SignatureKindCall)) + len(shimchecker.Checker_getSignaturesOfType(
		analyzer.checker, current, shimchecker.SignatureKindConstruct))

	return signatures > settings.EmptyLength && (current.Symbol() == nil ||
		current.Symbol().Flags()&declared != noFlags || analyzer.beginsOutside(current) ||
		!analyzer.showsMembers(current))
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
