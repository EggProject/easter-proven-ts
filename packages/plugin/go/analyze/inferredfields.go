package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A field of a generic class without an annotation has the type of what is stored in it:
// current = this.first() is a Type of Cell<Type>. No annotation shows that, only the checker
// does, so the plugin could not tell a Cell<number> from a Cell<PositiveNumber> by it.

// isInferredField reports whether the type of a field of a class without an annotation, or of
// a get of a class, names a type parameter that stands for a type with a condition at this
// use. A get is proven where it stands, against the type parameter and not against what it
// stands for here. A function that is written in a field says itself what it takes and gives.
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

// storedShape is the type of a field without an annotation, which TypeScript infers from what
// is stored in it first. The names in that expression show the conditions that the inferred
// type has lost. Where they do not, and the type has one, the plugin cannot check the field.
func (analyzer *Analyzer) storedShape(inferred *shimchecker.Type, stored *shimast.Node, name string) *shape {
	resolved := unresolvedShape()

	switch {
	case !mayBeObject(inferred):
		resolved.contractFree = true

		return resolved
	case stored == nil || analyzer.scope != nil && analyzer.isScoped(stored):
		return resolved
	}

	found := analyzer.writtenType(stored)
	if found == nil || found.unresolved ||
		!analyzer.agrees(comparedType{resolved: found, declared: inferred, optional: false}) {
		found = analyzer.inferredShape(inferred, name, inferredFrom{
			conditions: analyzer.containsContract(stored), around: map[*shimchecker.Type]bool{},
		})
	}

	// No value is asked for a condition that the plugin cannot check: the annotation that
	// would have to change does not exist.
	if unsupportedPart(found) != nil {
		return resolved
	}

	return found
}

// inferredFrom is what is known of the place that a type is inferred from: whether something
// named there has a condition, and the types that the type is a part of.
type inferredFrom struct {
	around     map[*shimchecker.Type]bool
	conditions bool
}

// inferredShape is the shape of a type that no annotation shows. A list, a union, an object
// literal and a named type without type arguments show their parts. Of another type nothing is
// known, and it cannot be checked when something in it states a condition, or can have lost it.
func (analyzer *Analyzer) inferredShape(inferred *shimchecker.Type, name string, from inferredFrom) *shape {
	if !mayBeObject(inferred) {
		return analyzer.primitiveType(inferred)
	}

	if from.around[inferred] {
		return newShape(shapeUnsupported, name)
	}

	from.around[inferred] = true
	defer delete(from.around, inferred)

	partOf := func(part *shimchecker.Type) *shape { return analyzer.inferredShape(part, name, from) }

	states := analyzer.statesConditionIn(inferred)
	if !states && from.conditions && analyzer.losesCondition(inferred, map[*shimchecker.Type]bool{}) {
		return unresolvedShape()
	}

	if inferred.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		return analyzer.unionOf(shapesOfEach(inferred.Types(), partOf))
	}

	if collection := analyzer.inferredCollection(inferred, partOf); collection != nil {
		return collection
	}

	if !states {
		return freeShape()
	}

	return analyzer.inferredWithCondition(inferred, name, partOf)
}

// inferredWithCondition is inferredShape for a type that states a condition and is no
// collection.
func (analyzer *Analyzer) inferredWithCondition(
	inferred *shimchecker.Type, name string, partOf func(part *shimchecker.Type) *shape,
) *shape {
	if isWrittenObject(inferred) {
		return analyzer.inferredObject(inferred, name, partOf)
	}

	if declaration := analyzer.plainDeclaration(inferred); declaration != nil {
		return analyzer.declaredShape(inferred.Symbol(), declaration)
	}

	return newShape(shapeUnsupported, name)
}

// losesCondition reports whether a type that states no condition can have lost one: for
// TypeScript a Box<PositiveNumber> is a Box<number>, and nothing written shows which one it was.
// The type of an object literal and a type without type arguments show what they are.
func (analyzer *Analyzer) losesCondition(inferred *shimchecker.Type, met map[*shimchecker.Type]bool) bool {
	if !mayBeObject(inferred) || met[inferred] {
		return false
	}

	met[inferred] = true

	loses := func(part *shimchecker.Type) bool { return analyzer.losesCondition(part, met) }
	plainOrLoses := func(part *shimchecker.Type) bool {
		return slices.ContainsFunc(typeParts(part), func(one *shimchecker.Type) bool {
			return one.Flags()&(shimchecker.TypeFlagsNumber|shimchecker.TypeFlagsString) != noFlags
		}) || loses(part)
	}

	switch {
	case inferred.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(inferred.Types(), loses)
	case slices.ContainsFunc(analyzer.typeArguments(inferred), plainOrLoses):
		return true
	case isWrittenObject(inferred):
		return analyzer.memberHidesArgument(inferred, loses)
	default:
		return analyzer.memberHidesArgument(inferred, plainOrLoses)
	}
}

// inferredCollection is inferredShape for a list, a Map or a Set, or nil for another type.
func (analyzer *Analyzer) inferredCollection(
	inferred *shimchecker.Type, partOf func(part *shimchecker.Type) *shape,
) *shape {
	named, arguments := inferred.Symbol(), analyzer.typeArguments(inferred)
	if named == nil || len(named.Declarations()) == settings.EmptyLength ||
		!isStandardLibraryFile(sourceFileOf(named.Declarations()[settings.FirstElement])) {
		return nil
	}

	builder, found := standardLibraryShapes()[named.Name()]
	if !found || len(arguments) < builder.arguments {
		return nil
	}

	return builder.shape(analyzer.checker.TypeToString(inferred), shapesOfEach(arguments[:builder.arguments], partOf))
}

func shapesOfEach(
	parts []*shimchecker.Type, partOf func(part *shimchecker.Type) *shape,
) []*shape {
	shapes := make([]*shape, settings.EmptyLength, len(parts))
	for _, part := range parts {
		shapes = append(shapes, partOf(part))
	}

	return shapes
}

// inferredTypeShape is the shape of a type that names a value without an annotation: typeof
// prices, or the constructor that a class extends.
func (analyzer *Analyzer) inferredTypeShape(typeNode *shimast.Node) *shape {
	inferred := analyzer.checker.GetTypeAtLocation(typeNode)
	if analyzer.isOpen(typeNode) || inferred == nil || !analyzer.statesConditionIn(inferred) {
		return analyzer.notStructural(typeNode)
	}

	return analyzer.inferredShape(inferred, nodeText(sourceFileOf(typeNode), typeNode),
		inferredFrom{conditions: true, around: map[*shimchecker.Type]bool{}})
}

func (analyzer *Analyzer) statesConditionIn(inferred *shimchecker.Type) bool {
	return analyzer.holdsCondition(inferred, conditionSearch{
		symbols: map[*shimast.Symbol]bool{}, types: map[*shimchecker.Type]bool{},
	})
}

// isWrittenObject reports whether a type is that of an object literal, a namespace or a module.
func isWrittenObject(inferred *shimchecker.Type) bool {
	return inferred.Symbol() != nil &&
		inferred.Symbol().Flags()&(shimast.SymbolFlagsObjectLiteral|shimast.SymbolFlagsValueModule) != noFlags
}

// inferredObject is inferredShape for an object literal, a namespace or a module.
func (analyzer *Analyzer) inferredObject(
	inferred *shimchecker.Type, name string, partOf func(part *shimchecker.Type) *shape,
) *shape {
	object := newShape(shapeObject, name)

	for _, property := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, inferred) {
		if isSymbolName(property.Name()) {
			return newShape(shapeUnsupported, name)
		}

		object.fields = append(object.fields, &field{
			name: property.Name(), shape: analyzer.inferredPart(property, partOf),
			optional: property.Flags()&shimast.SymbolFlagsOptional != noFlags, readonly: false, private: false,
			numeric: false, method: false, computed: false, inferred: false,
		})
	}

	return object
}

// inferredPart is the type of a member of such an object: that of its annotation, or else the
// one that TypeScript infers.
func (analyzer *Analyzer) inferredPart(
	member *shimast.Symbol, partOf func(part *shimchecker.Type) *shape,
) *shape {
	if member.Flags()&shimast.SymbolFlagsAlias != noFlags {
		member = analyzer.checker.GetAliasedSymbol(member)
	}

	if len(member.Declarations()) == singleMember {
		declaration := member.Declarations()[settings.FirstElement]

		switch {
		case shimast.IsFunctionLike(declaration) || isClassLike(declaration):
			return analyzer.signatureShape(declaration, declaration)
		case declaration.Kind == shimast.KindVariableDeclaration && declaration.Type() != nil:
			return analyzer.declaredValueShape(declaration)
		}
	}

	return partOf(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, member))
}

// plainDeclaration is the declaration of a class or an interface of the project without type
// parameters, or nil for another type.
func (analyzer *Analyzer) plainDeclaration(inferred *shimchecker.Type) *shimast.Node {
	symbol := inferred.Symbol()
	if symbol == nil || inferred.ObjectFlags()&shimchecker.ObjectFlagsClassOrInterface == noFlags {
		return nil
	}

	declaration := declarationOfType(symbol)
	if declaration == nil || len(declaration.TypeParameters()) > settings.EmptyLength ||
		!analyzer.projectFiles.has(sourceFileOf(declaration)) {
		return nil
	}

	return declaration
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
