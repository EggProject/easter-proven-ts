package analyze

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/predicate"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A write with a key in brackets, object[key] = value, names no field. The type
// of the key shows which fields it can be: the value has to satisfy all of
// them.

// nameSet are the names a key can stand for, or nil when they are not known. It
// is a set because each of them is looked for among the fields of an object, and
// a type can have thousands of both.
type nameSet map[string]bool

// sorted are the names in the same order in every run.
func (names nameSet) sorted() []string { return slices.Sorted(maps.Keys(names)) }

// hasOne reports whether one of the names fits.
func (names nameSet) hasOne(fits func(name string) bool) bool {
	for name := range names {
		if fits(name) {
			return true
		}
	}

	return false
}

// keyedTypes are the declared types of the fields that object[key] can write,
// or one shape without checks when no field is known.
func (prover *prover) keyedTypes(access *shimast.ElementAccessExpression) []*shape {
	analyzer := prover.analyzer
	container := prover.indexedContainer(access.Expression)
	names, known := analyzer.namesOfKey(access.ArgumentExpression)

	elements := analyzer.elementsUnder(container, names)
	if elements != nil && analyzer.isListPosition(access.ArgumentExpression, names) {
		return slices.Concat(elements, prover.fieldsBesideList(access, names), valuesUnder(container, names))
	}

	// number[] & { label: string } also has a field that is no position of the list.
	fields := prover.fieldsNamed(access, func(name string) bool {
		return !known || names[name] && (elements == nil || !isNumberName(name))
	})

	// The key can be one of a Record or an index signature, also when a field has
	// its name: whoever reads under the key relies on the type of the signature.
	found := slices.Concat(elements, fields, valuesUnder(container, names))
	if !known {
		// The value has no type that fits every field: only the ones that have a
		// condition ask something of it.
		found = slices.DeleteFunc(found, func(declared *shape) bool { return !analyzer.hasConditions(declared) })
	}

	return askedOrAnything(found)
}

// indexedContainer is the type of an object whose values under keys are written. A class is an
// object too, with the static index signatures of its declaration. A value written into one of
// several classes has to satisfy the signatures of each.
func (prover *prover) indexedContainer(object *shimast.Node) *shape {
	parts := prover.analyzer.combinedParts(prover.analyzer.checker.GetTypeAtLocation(object))
	name := nodeText(sourceFileOf(object), object)

	var containers []*shape

	for _, part := range parts {
		if static := prover.analyzer.staticIndexes(part, name); static != nil {
			containers = append(containers, static)
		}
	}

	switch {
	case len(containers) == settings.EmptyLength:
		return prover.changedType(object)
	case len(containers) < len(parts):
		if other := prover.changedType(object); other != nil {
			containers = append(containers, other)
		}
	default:
	}

	return newShape(shapeIntersection, name, containers...)
}

// combinedParts are the members of a union or an intersection, also those inside of one another,
// or the type itself.
func (analyzer *Analyzer) combinedParts(current *shimchecker.Type) []*shimchecker.Type {
	var parts []*shimchecker.Type

	for _, part := range analyzer.unionParts(current) {
		if part.Flags()&shimchecker.TypeFlagsIntersection != noFlags {
			parts = append(parts, part.Types()...)
		} else {
			parts = append(parts, part)
		}
	}

	return parts
}

// staticIndexes is an object type with the static index signatures of the class that a type is
// the constructor of: that of its name, of this in a static method, or typeof Prices. It is nil
// when there are none.
func (analyzer *Analyzer) staticIndexes(given *shimchecker.Type, name string) *shape {
	if given.Symbol() == nil || given.ObjectFlags()&shimchecker.ObjectFlagsAnonymous == noFlags {
		return nil
	}

	class := slices.IndexFunc(given.Symbol().Declarations(), isClassLike)
	if class == notFound {
		return nil
	}

	signatures := slices.DeleteFunc(
		slices.Clone(given.Symbol().Declarations()[class].Members()), func(member *shimast.Node) bool {
			return member.Kind != shimast.KindIndexSignature || !isStatic(member)
		})
	if len(signatures) == settings.EmptyLength {
		return nil
	}

	static := newShape(shapeObject, name)
	for _, signature := range signatures {
		analyzer.addIndex(static, signature)
	}

	return static
}

// askedOrAnything are the types that ask something of a value, or one shape without checks.
func askedOrAnything(asked []*shape) []*shape {
	if len(asked) == settings.EmptyLength {
		return []*shape{anythingShape()}
	}

	return asked
}

// elementsUnder is elementsWritten for a key in brackets, or nil when the names of the key are
// known and none is a position of a list.
func (analyzer *Analyzer) elementsUnder(list *shape, names nameSet) []*shape {
	if names != nil && !names.hasOne(isNumberName) {
		return nil
	}

	return analyzer.elementsWritten(list, names)
}

// isListPosition reports whether a key names a position of a list and never a field of it.
func (analyzer *Analyzer) isListPosition(key *shimast.Node, names nameSet) bool {
	if names != nil {
		return !names.hasOne(func(name string) bool { return !isNumberName(name) })
	}

	return analyzer.checker.GetTypeAtLocation(key).Flags()&shimchecker.TypeFlagsNumberLike != noFlags
}

// valuesUnder are the types that the index signatures of an object state for
// the value under a key, of which the names are given when they are known: one
// for some keys only when the key can be one of them. An object of a union or an
// intersection has those of every part. What a type the plugin does not analyse
// asks for is not known.
func valuesUnder(written *shape, names nameSet) []*shape {
	if written == nil {
		return nil
	}

	inner, _ := optionalInner(written)
	if inner.kind == shapeUnsupported && inner.indexed == nil {
		return []*shape{inner}
	}

	return append(inner.valuesOf(names), inner.valuesOfParts(names)...)
}

// valuesOfParts is valuesUnder for the parts of a union or an intersection.
func (current *shape) valuesOfParts(names nameSet) []*shape {
	if current.kind != shapeUnion && current.kind != shapeIntersection {
		return nil
	}

	var found []*shape
	for _, part := range current.members {
		found = append(found, valuesUnder(part, names)...)
	}

	return found
}

// valuesOf is valuesUnder for the signatures of the type itself.
func (current *shape) valuesOf(names nameSet) []*shape {
	var found []*shape

	if current.indexed != nil && !current.partlyIndexed &&
		(len(current.signatures) == settings.EmptyLength || !areSymbolNames(names)) {
		found = append(found, current.indexed)
	}

	for _, signature := range current.signatures {
		if signature.fitsOne(names) && !slices.Contains(found, signature.shape) {
			found = append(found, signature.shape)
		}
	}

	return found
}

// signatureShape is the type of the values under the keys of an index signature
// that is not for every name.
type signatureShape struct {
	key   *shimast.Node
	shape *shape
}

// fitsOne reports whether one of the names can be a key of the signature: a key
// whose names are not known can.
func (signature *signatureShape) fitsOne(names nameSet) bool {
	if names == nil {
		return true
	}

	for name := range names {
		if signature.fits(name) {
			return true
		}
	}

	return false
}

// fits reports whether a name can be a key of the signature. Of a template only
// the texts at both ends are compared.
func (signature *signatureShape) fits(name string) bool {
	switch signature.key.Kind {
	case shimast.KindNumberKeyword:
		return isNumberName(name)
	case shimast.KindSymbolKeyword:
		return isSymbolName(name)
	case shimast.KindTemplateLiteralType:
		template := signature.key.AsTemplateLiteralTypeNode()
		spans := template.TemplateSpans.Nodes
		last := spans[len(spans)-singleArgument].AsTemplateLiteralTypeSpan()

		return strings.HasPrefix(name, template.Head.Text()) && strings.HasSuffix(name, last.Literal.Text())
	default:
		return true
	}
}

// isNumberName reports whether a name is the text of a number, as TypeScript asks
// it (isNumericLiteralName): "01" and "inf" are other names than those of the
// numbers that Go reads in them.
func isNumberName(name string) bool {
	number, parseError := strconv.ParseFloat(name, settings.DoubleBits)

	return parseError == nil && name != negativeZeroName && predicate.FormatNumber(number) == name
}

// negativeZeroName is no text of a number: JavaScript writes -0 as "0".
const negativeZeroName = "-0"

// canNameLength reports whether a key in brackets can be the name of the length of
// an array. A number never is.
func (analyzer *Analyzer) canNameLength(key *shimast.Node) bool {
	if names, known := analyzer.namesOfKey(key); known {
		return names[lengthProperty]
	}

	return analyzer.checker.GetTypeAtLocation(key).Flags()&shimchecker.TypeFlagsNumberLike == noFlags
}

// symbolNamePrefix starts the name the compiler gives a property whose key is a
// symbol (InternalSymbolNamePrefix).
const symbolNamePrefix = "\xFE"

// isSymbolName reports whether the name of a property stands for a symbol.
func isSymbolName(name string) bool { return strings.HasPrefix(name, symbolNamePrefix) }

// areSymbolNames reports whether a key of known names is always a symbol.
func areSymbolNames(names nameSet) bool {
	return names != nil && !names.hasOne(func(name string) bool { return !isSymbolName(name) })
}

// fieldsNamed are the types of the fields of an object whose names fit.
func (prover *prover) fieldsNamed(access *shimast.ElementAccessExpression, fits func(name string) bool) []*shape {
	return prover.fieldsOfParts(access, prover.containerParts(access), fits)
}

// fieldsBesideList are the types of the fields that a position of a list names when the object
// is, or can be, something else than a list: number[] | { 0: Price } has a field under 0. The
// positions of a tuple are its elements already. Where the position is not known, only a field
// with a condition asks something of the value.
func (prover *prover) fieldsBesideList(access *shimast.ElementAccessExpression, names nameSet) []*shape {
	parts := slices.DeleteFunc(slices.Clone(prover.containerParts(access)), shimchecker.IsTupleType)
	fields := prover.fieldsOfParts(access, parts, func(name string) bool {
		return isNumberName(name) && (names == nil || names[name])
	})

	return slices.DeleteFunc(fields, func(declared *shape) bool {
		return names == nil && !prover.analyzer.hasConditions(declared)
	})
}

// containerParts are the types that an object can have whose value under a key is written.
func (prover *prover) containerParts(access *shimast.ElementAccessExpression) []*shimchecker.Type {
	return prover.analyzer.unionParts(prover.analyzer.checker.GetTypeAtLocation(access.Expression))
}

// fieldsOfParts is fieldsNamed for some of the types that the object can have.
func (prover *prover) fieldsOfParts(
	access *shimast.ElementAccessExpression, parts []*shimchecker.Type, fits func(name string) bool,
) []*shape {
	var found []*shape

	for _, part := range parts {
		for _, property := range shimchecker.Checker_getPropertiesOfType(prover.analyzer.checker, part) {
			if fits(property.Name()) {
				found = append(found, prover.askedOfField(access.ArgumentExpression, property, property.Name())...)
			}
		}
	}

	return prover.analyzer.withoutAlike(found)
}

// elementsWritten are the types of the elements of an array or a tuple that a
// write can reach, or nil for another object. One of several lists asks for all of theirs.
// The names are those of the key, or nil when they are not known.
func (analyzer *Analyzer) elementsWritten(list *shape, names nameSet) []*shape {
	if list == nil {
		return nil
	}

	inner, _ := optionalInner(list)

	switch inner.kind {
	case shapeArray, shapeSet:
		return []*shape{inner.element()}
	case shapeTuple:
		return positionsNamed(inner, names)
	case shapeUnion, shapeIntersection:
		// number[] & { label: string } is a list with one more field.
		return analyzer.elementsOfAll(inner.members, names)
	case shapeUnsupported:
		if inner.indexed != nil {
			// The values of a Record are those of its index (valuesUnder).
			return nil
		}

		// What the list holds has a condition, but not which one.
		return []*shape{inner}
	default:
		return nil
	}
}

func (analyzer *Analyzer) elementsOfAll(lists []*shape, names nameSet) []*shape {
	var elements []*shape

	for _, list := range lists {
		// A member that is no list asks for what its own fields and signatures say.
		for _, element := range analyzer.elementsWritten(list, names) {
			elements = analyzer.appendAlike(elements, element)
		}
	}

	return elements
}

func positionsNamed(tuple *shape, names nameSet) []*shape {
	if names == nil {
		return tuple.members
	}

	elements := []*shape{}

	for index, member := range tuple.members {
		if names[strconv.Itoa(index)] {
			elements = append(elements, member)
		}
	}

	return elements
}

// elementWritten is the type that what is put into a list has to be of, or nil. The names are
// those of the positions that it can get, or nil when they are not known.
func (analyzer *Analyzer) elementWritten(list *shape, names nameSet) *shape {
	elements := analyzer.elementsWritten(list, names)
	if len(elements) == settings.EmptyLength {
		return nil
	}

	return analyzer.askedByAll(elements)
}

// unionParts are the members of a union, or the type itself. A type parameter
// stands for its constraint.
func (analyzer *Analyzer) unionParts(current *shimchecker.Type) []*shimchecker.Type {
	if current.Flags()&shimchecker.TypeFlagsInstantiable != noFlags {
		if constraint := analyzer.checker.GetBaseConstraintOfType(current); constraint != nil {
			current = constraint
		}
	}

	if current.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		return current.Types()
	}

	return []*shimchecker.Type{current}
}

// namesOfKey are the names a key in brackets can stand for, or false when its
// type does not list them, or is no proof of them (namedkeys.go).
func (analyzer *Analyzer) namesOfKey(key *shimast.Node) (nameSet, bool) {
	if !analyzer.isNamedKey(key) {
		return nil, false
	}

	const named = shimchecker.TypeFlagsStringOrNumberLiteral | shimchecker.TypeFlagsUniqueESSymbol

	parts := analyzer.unionParts(analyzer.checker.GetTypeAtLocation(key))
	names := make(nameSet, len(parts))

	for _, part := range parts {
		if part.Flags()&named == noFlags {
			return nil, false
		}

		names[shimchecker.GetPropertyNameFromType(part)] = true
	}

	return names, true
}

// singleNameOfKey is the only name that the type of a key allows, or false when it allows
// several or none is known.
func (analyzer *Analyzer) singleNameOfKey(key *shimast.Node) (string, bool) {
	names, known := analyzer.namesOfKey(key)
	if !known || len(names) != singleMember {
		return "", false
	}

	return names.sorted()[settings.FirstElement], true
}
