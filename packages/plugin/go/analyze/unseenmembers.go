package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The shape of a type leaves out what the prover does not follow: an accessor, what a type
// inherits from a generic one or from a list, and the members of Box<Item>. A function that
// nobody can name reaches an object through them all the same, so the comparison of its
// parameter with the argument asks TypeScript for the members that the shape leaves out.

// unseenMembers are the members of an object type that its shape leaves out.
type unseenMembers struct {
	fields []*field
	// collects is set when the type inherits from a list, a Set or a Map.
	collects bool
	// scalar is set when no value of the type is an object: Brand<string, "Id"> is a text.
	scalar bool
}

// unseenIn gives the members that the shape of a type leaves out.
func (analyzer *Analyzer) unseenIn(declared *shape) *unseenMembers {
	known, found := analyzer.unseen[declared]
	if !found {
		known = analyzer.searchUnseen(declared)
		analyzer.unseen[declared] = known
	}

	return known
}

func (analyzer *Analyzer) searchUnseen(declared *shape) *unseenMembers {
	result := &unseenMembers{fields: nil, collects: false, scalar: false}

	written := analyzer.typeBehind(declared)
	if written == nil {
		return result
	}

	if result.scalar = !analyzer.isReferenceType(written); result.scalar {
		return result
	}

	for _, member := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, written) {
		if _, shown := declared.field(member.Name()); !shown && member.ValueDeclaration() != nil {
			analyzer.addUnseen(result, member)
		}
	}

	return result
}

func (analyzer *Analyzer) addUnseen(result *unseenMembers, member *shimast.Symbol) {
	switch {
	case isStandardLibraryFile(sourceFileOf(member.ValueDeclaration())):
		result.collects = result.collects || slices.Contains(collectionStores(), member.Name()) ||
			slices.Contains(arrayWriters(), member.Name())
	case member.Flags()&shimast.SymbolFlagsMethod == noFlags:
		result.fields = append(result.fields, analyzer.unseenField(member))
	default:
	}
}

// typeBehind is the TypeScript type of an object type whose shape can leave out a member,
// or nil.
func (analyzer *Analyzer) typeBehind(declared *shape) *shimchecker.Type {
	switch {
	case declared.reference != nil:
		return analyzer.checker.GetTypeAtLocation(declared.reference)
	case declared.kind != shapeObject:
		return nil
	case declared.declaration != nil &&
		(declared.declaration.Kind == shimast.KindInterfaceDeclaration || isClass(declared.declaration)):
		return shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, declared.declaration.Symbol())
	case declared.written != nil:
		return analyzer.checker.GetTypeAtLocation(declared.written)
	default:
		return nil
	}
}

// unseenField is a member that a shape leaves out as a field. The type is nil when it
// depends on a type parameter, or when no annotation shows it. Of two accessors the one
// that sets counts.
func (analyzer *Analyzer) unseenField(member *shimast.Symbol) *field {
	declaration := member.ValueDeclaration()

	setter := slices.IndexFunc(member.Declarations(), func(other *shimast.Node) bool {
		return other.Kind == shimast.KindSetAccessor
	})
	if setter >= settings.FirstElement {
		declaration = member.Declarations()[setter]
	}

	result := &field{
		name: member.Name(), shape: nil, optional: member.Flags()&shimast.SymbolFlagsOptional != noFlags,
		readonly: declaration.Kind == shimast.KindGetAccessor || isReadonlyMember(declaration), method: false,
		private: false, numeric: false,
	}

	if annotation := annotationOf(declaration); annotation != nil && !analyzer.namesTypeParameter(annotation) {
		result.shape = analyzer.shapeOf(annotation)
	}

	return result
}

// annotationOf is the written type of a member, for a setter that of the value it gets, or
// nil.
func annotationOf(declaration *shimast.Node) *shimast.Node {
	if declaration.Kind != shimast.KindSetAccessor {
		return declaration.Type()
	}

	if value := firstParameter(declaration); value != nil {
		return value.Type()
	}

	return nil
}

// namesTypeParameter reports whether an annotation depends on a type parameter: the shape
// of value: Value in Box<Item> does not show an item.
func (analyzer *Analyzer) namesTypeParameter(annotation *shimast.Node) bool {
	found := false

	visitAll(annotation, func(node *shimast.Node) {
		if node.Kind == shimast.KindTypeReference {
			symbol := resolveTypeSymbol(analyzer.checker, node.AsTypeReferenceNode().TypeName)
			found = found || symbol != nil && symbol.Flags()&shimast.SymbolFlagsTypeParameter != noFlags
		}
	})

	return found
}

// completed is an object type with the members that its shape leaves out.
func (analyzer *Analyzer) completed(declared *shape) *shape {
	unseen := analyzer.unseenIn(declared)
	if len(unseen.fields) == settings.EmptyLength {
		return declared
	}

	if known, found := analyzer.completedShapes[declared]; found {
		return known
	}

	result := newShape(shapeObject, declared.name)
	result.declaration, result.reference, result.indexed = declared.declaration, declared.reference, declared.indexed
	result.fields = slices.Concat(declared.fields, unseen.fields)
	analyzer.completedShapes[declared] = result

	return result
}

// breaksUnseen reports whether a write through one type can break a condition of another
// in a member that one of the two shapes leaves out. Types that refer to each other meet a
// question again that is still open, which then adds nothing.
func (analyzer *Analyzer) breaksUnseen(through, value *shape) bool {
	asked := shapePair{target: through, source: value}
	if known, found := analyzer.unseenBreaks[asked]; found {
		return known
	}

	if analyzer.openBreaks[asked] {
		return false
	}

	first := len(analyzer.openBreaks) == settings.EmptyLength
	analyzer.openBreaks[asked] = true

	breaks := analyzer.breaksUnseenPart(through, value)
	if breaks {
		analyzer.unseenBreaks[asked] = true
	}

	if first {
		// Only at its end one without a break is answered: every question it met has none.
		if !breaks {
			maps.Copy(analyzer.unseenBreaks, withoutBreak(analyzer.openBreaks))
		}

		clear(analyzer.openBreaks)
	}

	return breaks
}

func withoutBreak(asked map[shapePair]bool) map[shapePair]bool {
	answers := make(map[shapePair]bool, len(asked))
	for question := range asked {
		answers[question] = false
	}

	return answers
}

func (analyzer *Analyzer) breaksUnseenPart(through, value *shape) bool {
	return slices.ContainsFunc(objectsIn(through), func(target *shape) bool {
		return slices.ContainsFunc(objectsIn(value), func(source *shape) bool {
			return target != source && analyzer.breaksUnseenIn(target, source)
		})
	})
}

func (analyzer *Analyzer) breaksUnseenIn(target, source *shape) bool {
	switch {
	case analyzer.unseenIn(target).scalar || analyzer.unseenIn(source).scalar:
		return false
	case analyzer.isOneGeneric(target, source):
		return analyzer.breaksArguments(target, source)
	case isOneDeclaration(target, source):
		return false
	case analyzer.concealsCondition(source):
		// Any part of the value can be the object that the other type writes.
		return !analyzer.isOneAnnotation(target, source) &&
			(!analyzer.areLibraryTypes(target, source) || analyzer.breaksArguments(target, source))
	default:
		return analyzer.breaksMembers(target, source)
	}
}

// isOneDeclaration reports whether two types are the same declared one, which has no type
// arguments.
func isOneDeclaration(target, source *shape) bool {
	return target.declaration != nil && target.declaration == source.declaration && !target.isDependent()
}

// breaksMembers is breaksUnseenIn for two types whose members TypeScript shows.
func (analyzer *Analyzer) breaksMembers(target, source *shape) bool {
	if analyzer.unseenIn(target).collects || analyzer.unseenIn(source).collects {
		return analyzer.isCollection(target) && analyzer.isCollection(source)
	}

	return analyzer.breaksUnseenField(analyzer.completed(target), analyzer.completed(source), target, source)
}

// isCollection reports whether a type is a list or a collection, or inherits from one.
func (analyzer *Analyzer) isCollection(declared *shape) bool {
	return analyzer.unseenIn(declared).collects || slices.Contains(collectionKinds(), declared.kind)
}

// breaksUnseenField is breaksUnseenIn for the completed forms of two types, when one of
// them has a member that its shape leaves out.
func (analyzer *Analyzer) breaksUnseenField(target, source, shownTarget, shownSource *shape) bool {
	if target == shownTarget && source == shownSource || !canBeOneObject(target, source) {
		return false
	}

	return slices.ContainsFunc(source.fields, func(relied *field) bool {
		written, found := target.field(relied.name)

		return found && analyzer.breaksField(written, relied)
	})
}

// breaksField reports whether a write through a field of one type can break a condition of
// the same field of another one. A type that is not known can.
func (analyzer *Analyzer) breaksField(written, relied *field) bool {
	if written.shape == nil || relied.shape == nil {
		return true
	}

	return (!written.readonly || !holdsNoObject(written.shape)) && !analyzer.preservesShown(written.shape, relied.shape)
}

// isScoped reports whether an annotation names a type parameter while its declaration is
// read for one use, with the type arguments of that use.
func (analyzer *Analyzer) isScoped(annotation *shimast.Node) bool {
	return analyzer.scope != nil && analyzer.namesTypeParameter(annotation)
}

// isDependent reports whether the type is one use of a generic type: what its annotation
// or its declaration names does not show the type arguments.
func (current *shape) isDependent() bool {
	return current.dependent ||
		current.declaration != nil && len(current.declaration.TypeParameters()) > settings.EmptyLength
}

// isOneGeneric reports whether two types are one generic type with type arguments.
func (analyzer *Analyzer) isOneGeneric(first, second *shape) bool {
	if first.reference == nil || second.reference == nil {
		return false
	}

	named := resolveTypeSymbol(analyzer.checker, first.reference.AsTypeReferenceNode().TypeName)

	return named != nil && named == resolveTypeSymbol(analyzer.checker, second.reference.AsTypeReferenceNode().TypeName)
}

// breaksArguments compares the type arguments of one generic type, or of two of the
// library: Promise<Item> gives an object of the type Item to whoever waits for it.
func (analyzer *Analyzer) breaksArguments(target, source *shape) bool {
	arguments := target.reference.TypeArguments()

	for index, given := range source.reference.TypeArguments() {
		if index >= len(arguments) {
			return analyzer.reachesCondition(given)
		}

		declared, relied := analyzer.shapeOf(arguments[index]), analyzer.shapeOf(given)
		if !analyzer.canShare(declared, relied, relied) || analyzer.breaksUnseen(declared, relied) {
			return true
		}
	}

	return len(arguments) > len(source.reference.TypeArguments())
}
