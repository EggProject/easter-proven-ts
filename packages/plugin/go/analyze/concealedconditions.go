package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Promise<Item>, Pick<Item, "price"> and a type with a type parameter show no condition,
// because their structure is not read. A value of such a type counts as one without a
// condition only when nothing that its annotation names, however deep, states one.

// conditionSearch is what a search for a condition has met.
type conditionSearch struct {
	symbols map[*shimast.Symbol]bool
	types   map[*shimchecker.Type]bool
}

func newConditionSearch() conditionSearch {
	return conditionSearch{symbols: map[*shimast.Symbol]bool{}, types: map[*shimchecker.Type]bool{}}
}

// concealsCondition reports whether a type whose structure is not read can ask for a
// condition.
func (analyzer *Analyzer) concealsCondition(declared *shape) bool {
	if !hidesParts(declared) || declared == analyzer.plainValue {
		return false
	}

	return declared.written == nil || declared.dependent || remembered(analyzer.concealed, declared, func() bool {
		return analyzer.reachesCondition(declared.written)
	})
}

// assertedValue is the type of a value after an assertion or a predicate, which says
// whether the new type can ask for a condition.
func (analyzer *Analyzer) assertedValue(annotation *shimast.Node) *shape {
	if analyzer.reachesCondition(annotation) {
		return analyzer.everyValue
	}

	return analyzer.plainValue
}

// valueAfter is assertedValue for an argument that a function gives another type.
func (analyzer *Analyzer) valueAfter(effect parameterEffect) *shape {
	if effect.gained {
		return analyzer.everyValue
	}

	return analyzer.plainValue
}

// canRely reports whether a value of a type can rely on a condition, in a part that the
// shape shows or in one that it leaves out.
func (analyzer *Analyzer) canRely(declared *shape) bool {
	return declared == nil || findPart(declared, func(part *shape) bool {
		return part.kind == shapeScalar && part.contract.Predicate != nil || analyzer.concealsCondition(part) ||
			part.kind == shapeObject && analyzer.namesCondition(part) || part.open && part.isDependent()
	}, map[*shape]bool{}) != nil
}

// namesCondition reports whether the declaration or the annotation of an object type
// states a condition, however deep.
func (analyzer *Analyzer) namesCondition(declared *shape) bool {
	return declared.declaration != nil && analyzer.reachesCondition(declared.declaration) ||
		declared.written != nil && analyzer.reachesCondition(declared.written)
}

// valueOfClass is assertedValue for an object of the class that an expression names.
func (analyzer *Analyzer) valueOfClass(class *shimast.Node) *shape {
	named := resolveTypeSymbol(analyzer.checker, skipOuter(class))
	if named == nil || slices.ContainsFunc(named.Declarations(), func(declaration *shimast.Node) bool {
		return !isStandardLibraryFile(sourceFileOf(declaration)) &&
			(!isClass(declaration) || analyzer.reachesCondition(declaration))
	}) {
		return analyzer.everyValue
	}

	return analyzer.plainValue
}

// reachesCondition reports whether an annotation, or a declaration that it names, states a
// condition of the library.
func (analyzer *Analyzer) reachesCondition(annotation *shimast.Node) bool {
	met := newConditionSearch()
	if analyzer.searchCondition(annotation, met) {
		return true
	}

	for named := range met.symbols {
		analyzer.conditionBound[named] = false
	}

	return false
}

func (analyzer *Analyzer) searchCondition(annotation *shimast.Node, met conditionSearch) bool {
	found := false

	visitAll(annotation, func(node *shimast.Node) {
		found = found || analyzer.statesCondition(node, met)
	})

	return found
}

// statesCondition is searchCondition for one node of an annotation or a declaration.
func (analyzer *Analyzer) statesCondition(node *shimast.Node, met conditionSearch) bool {
	var named *shimast.Symbol

	switch node.Kind {
	case shimast.KindImportType:
		return true
	case shimast.KindTypeQuery:
		return analyzer.holdsCondition(analyzer.checker.GetTypeAtLocation(node), met)
	case shimast.KindTypeReference:
		if analyzer.contractOf(node) != nil {
			return true
		}

		named = resolveTypeSymbol(analyzer.checker, node.AsTypeReferenceNode().TypeName)
	case shimast.KindExpressionWithTypeArguments:
		named = resolveTypeSymbol(analyzer.checker, node.Expression())
	default:
		return false
	}

	return analyzer.declaresCondition(named, met)
}

// declaresCondition is searchCondition for the declarations of a name.
func (analyzer *Analyzer) declaresCondition(named *shimast.Symbol, met conditionSearch) bool {
	if named == nil {
		return true
	}

	if known, found := analyzer.conditionBound[named]; found || met.symbols[named] {
		return known
	}

	met.symbols[named] = true

	states := slices.ContainsFunc(named.Declarations(), func(declaration *shimast.Node) bool {
		return !isStandardLibraryFile(sourceFileOf(declaration)) && analyzer.searchCondition(declaration, met)
	})
	if states {
		analyzer.conditionBound[named] = true
	}

	return states
}

// holdsCondition is searchCondition for a type that TypeScript infers, such as the one of
// typeof schema. A condition stands only in annotations, and those of its members and of
// the types that it names count.
func (analyzer *Analyzer) holdsCondition(current *shimchecker.Type, met conditionSearch) bool {
	if current == nil {
		return true
	}

	if met.types[current] {
		return false
	}

	met.types[current] = true

	holds := func(part *shimchecker.Type) bool { return analyzer.holdsCondition(part, met) }

	switch {
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(current.Types(), holds)
	case current.Flags()&shimchecker.TypeFlagsInstantiable != noFlags:
		return holds(analyzer.checker.GetBaseConstraintOfType(current))
	case current.Flags()&shimchecker.TypeFlagsObject == noFlags:
		return false
	default:
		return slices.ContainsFunc(analyzer.typeArguments(current), holds) ||
			analyzer.objectHoldsCondition(current, met)
	}
}

// objectHoldsCondition is holdsCondition for the declarations or the members of an object.
func (analyzer *Analyzer) objectHoldsCondition(current *shimchecker.Type, met conditionSearch) bool {
	named := current.Symbol()
	if named != nil && slices.ContainsFunc(named.Declarations(), func(declaration *shimast.Node) bool {
		return isClass(declaration) || declaration.Kind == shimast.KindInterfaceDeclaration
	}) {
		return analyzer.declaresCondition(named, met)
	}

	return slices.ContainsFunc(shimchecker.Checker_getPropertiesOfType(analyzer.checker, current),
		func(member *shimast.Symbol) bool { return analyzer.memberHoldsCondition(member, met) }) ||
		slices.ContainsFunc(analyzer.indexedTypes(current), func(indexed *shimchecker.Type) bool {
			return analyzer.holdsCondition(indexed, met)
		}) ||
		slices.ContainsFunc(analyzer.signaturesOf(current), func(signature *shimchecker.Signature) bool {
			return analyzer.callHoldsCondition(signature, met)
		})
}

// indexedTypes are the types behind the index signatures of a type.
func (analyzer *Analyzer) indexedTypes(current *shimchecker.Type) []*shimchecker.Type {
	signatures := shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current)
	types := make([]*shimchecker.Type, settings.EmptyLength, len(signatures))

	for _, indexed := range signatures {
		types = append(types, indexed.ValueType())
	}

	return types
}

// callHoldsCondition is holdsCondition for what a function gets and gives. Its body does
// not count.
func (analyzer *Analyzer) callHoldsCondition(signature *shimchecker.Signature, met conditionSearch) bool {
	return slices.ContainsFunc(signature.Parameters(), func(parameter *shimast.Symbol) bool {
		return analyzer.memberHoldsCondition(parameter, met)
	}) || signature.Declaration() != nil && signature.Declaration().Type() != nil &&
		analyzer.searchCondition(signature.Declaration().Type(), met) ||
		analyzer.holdsCondition(shimchecker.Checker_getReturnTypeOfSignature(analyzer.checker, signature), met)
}

// memberHoldsCondition is holdsCondition for a member or a parameter: its annotation
// counts, or without one the type that TypeScript infers. One of the standard library has
// none.
func (analyzer *Analyzer) memberHoldsCondition(member *shimast.Symbol, met conditionSearch) bool {
	return slices.ContainsFunc(member.Declarations(), func(declaration *shimast.Node) bool {
		annotation := annotationOf(declaration)

		return annotation != nil && !isStandardLibraryFile(sourceFileOf(declaration)) &&
			analyzer.searchCondition(annotation, met)
	}) || !isLibraryMember(member) &&
		analyzer.holdsCondition(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, member), met)
}

// isLibraryMember reports whether only the standard library declares a member.
func isLibraryMember(member *shimast.Symbol) bool {
	return len(member.Declarations()) > settings.EmptyLength &&
		!slices.ContainsFunc(member.Declarations(), func(declaration *shimast.Node) bool {
			return !isStandardLibraryFile(sourceFileOf(declaration))
		})
}

// signaturesOf are the ways in which a type can be called or created.
func (analyzer *Analyzer) signaturesOf(current *shimchecker.Type) []*shimchecker.Signature {
	return slices.Concat(analyzer.callSignatures(current), shimchecker.Checker_getSignaturesOfType(
		analyzer.checker, current, shimchecker.SignatureKindConstruct))
}

// isOneAnnotation reports whether two annotations name the same types in the same order, so
// that they ask for the same conditions.
func (analyzer *Analyzer) isOneAnnotation(first, second *shape) bool {
	if first.written == nil || second.written == nil || first.dependent || second.dependent {
		return false
	}

	firstNames, secondNames := analyzer.annotatedNames(first), analyzer.annotatedNames(second)

	return firstNames.text == secondNames.text && slices.Equal(firstNames.names, secondNames.names)
}

// annotatedNames is the text of an annotation, with the declarations behind its names.
type annotatedNames struct {
	text  string
	names []*shimast.Symbol
}

func (analyzer *Analyzer) annotatedNames(declared *shape) *annotatedNames {
	known, found := analyzer.annotations[declared]
	if !found {
		known = &annotatedNames{
			text:  nodeText(sourceFileOf(declared.written), declared.written),
			names: analyzer.namesIn(declared.written),
		}
		analyzer.annotations[declared] = known
	}

	return known
}

// namesIn are the declarations behind the names of an annotation.
func (analyzer *Analyzer) namesIn(annotation *shimast.Node) []*shimast.Symbol {
	var names []*shimast.Symbol

	visitAll(annotation, func(node *shimast.Node) {
		if node.Kind == shimast.KindIdentifier {
			names = append(names, resolveTypeSymbol(analyzer.checker, node))
		}
	})

	return names
}

// areLibraryTypes reports whether both types are interfaces of the library with type
// arguments, such as Promise<Item> and PromiseLike<Item>, which give their first argument
// to whoever reads them.
func (analyzer *Analyzer) areLibraryTypes(first, second *shape) bool {
	return analyzer.isLibraryInterface(first) && analyzer.isLibraryInterface(second)
}

func (analyzer *Analyzer) isLibraryInterface(declared *shape) bool {
	if declared.reference == nil || declared.reference.Kind != shimast.KindTypeReference {
		return false
	}

	named := analyzer.referredSymbol(declared)

	return named != nil && len(named.Declarations()) > settings.EmptyLength &&
		named.Declarations()[settings.FirstElement].Kind == shimast.KindInterfaceDeclaration &&
		isStandardLibraryFile(sourceFileOf(named.Declarations()[settings.FirstElement]))
}

// referredSymbol is the symbol that the reference of a type names, or nil.
func (analyzer *Analyzer) referredSymbol(declared *shape) *shimast.Symbol {
	known, found := analyzer.referred[declared]
	if !found {
		known = resolveTypeSymbol(analyzer.checker, declared.reference.AsTypeReferenceNode().TypeName)
		analyzer.referred[declared] = known
	}

	return known
}
