package analyze

import (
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

// keyedTypes are the declared types of the fields that object[key] can write,
// or one shape without checks when no field is known.
func (prover *prover) keyedTypes(access *shimast.ElementAccessExpression) []*shape {
	analyzer := prover.analyzer
	container := prover.changedType(access.Expression)
	names, known := analyzer.namesOfKey(access.ArgumentExpression)

	elements := analyzer.elementsUnder(container, names)
	if elements != nil && analyzer.isListPosition(access.ArgumentExpression, names) {
		return elements
	}

	// number[] & { label: string } also has a field that is no position of the list.
	fields := prover.fieldsNamed(access, func(name string) bool {
		return !known || slices.Contains(names, name) && (elements == nil || !isNumberName(name))
	})

	// The key can be one of a Record or an index signature, also when a field has
	// its name: whoever reads under the key relies on the type of the signature.
	return analyzer.askedUnder(slices.Concat(elements, fields, valuesUnder(container, names)), known)
}

// askedUnder are the types under a key that ask something of a value, or one shape without
// checks.
func (analyzer *Analyzer) askedUnder(found []*shape, known bool) []*shape {
	if !known {
		// The value has no type that fits every field: only the ones that have a
		// condition ask something of it.
		found = slices.DeleteFunc(found, func(declared *shape) bool { return !analyzer.hasConditions(declared) })
	}

	if len(found) == settings.EmptyLength {
		found = append(found, anythingShape())
	}

	return found
}

// elementsUnder is elementsWritten for a key in brackets, or nil when the names of the key are
// known and none is a position of a list.
func (analyzer *Analyzer) elementsUnder(list *shape, names []string) []*shape {
	if names != nil && !slices.ContainsFunc(names, isNumberName) {
		return nil
	}

	return analyzer.elementsWritten(list, names)
}

// isListPosition reports whether a key names a position of a list and never a field of it.
func (analyzer *Analyzer) isListPosition(key *shimast.Node, names []string) bool {
	if names != nil {
		return all(names, isNumberName)
	}

	return analyzer.checker.GetTypeAtLocation(key).Flags()&shimchecker.TypeFlagsNumberLike != noFlags
}

// valuesUnder are the types that the index signatures of an object state for
// the value under a key, of which the names are given when they are known: one
// for some keys only when the key can be one of them. An object of a union or an
// intersection has those of every part. What a type the plugin does not analyse
// asks for is not known.
func valuesUnder(written *shape, names []string) []*shape {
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
func (current *shape) valuesOfParts(names []string) []*shape {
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
func (current *shape) valuesOf(names []string) []*shape {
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
func (signature *signatureShape) fitsOne(names []string) bool {
	return names == nil || slices.ContainsFunc(names, signature.fits)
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
	number, notANumber := strconv.ParseFloat(name, settings.DoubleBits)

	return notANumber == nil && name != negativeZeroName && predicate.FormatNumber(number) == name
}

// negativeZeroName is no text of a number: JavaScript writes -0 as "0".
const negativeZeroName = "-0"

// canNameLength reports whether a key in brackets can be the name of the length of
// an array. A number never is.
func (analyzer *Analyzer) canNameLength(key *shimast.Node) bool {
	if names, known := analyzer.namesOfKey(key); known {
		return slices.Contains(names, lengthProperty)
	}

	return analyzer.checker.GetTypeAtLocation(key).Flags()&shimchecker.TypeFlagsNumberLike == noFlags
}

// symbolNamePrefix starts the name the compiler gives a property whose key is a
// symbol (InternalSymbolNamePrefix).
const symbolNamePrefix = "\xFE"

// isSymbolName reports whether the name of a property stands for a symbol.
func isSymbolName(name string) bool { return strings.HasPrefix(name, symbolNamePrefix) }

// areSymbolNames reports whether a key of known names is always a symbol.
func areSymbolNames(names []string) bool { return names != nil && all(names, isSymbolName) }

// fieldsNamed are the types of the fields of an object whose names fit.
func (prover *prover) fieldsNamed(access *shimast.ElementAccessExpression, fits func(name string) bool) []*shape {
	var found []*shape

	for _, part := range prover.analyzer.unionParts(prover.analyzer.checker.GetTypeAtLocation(access.Expression)) {
		for _, property := range shimchecker.Checker_getPropertiesOfType(prover.analyzer.checker, part) {
			if fits(property.Name()) {
				found = prover.analyzer.appendAlike(found, prover.checkedField(access.ArgumentExpression, property))
			}
		}
	}

	return found
}

// checkedField is the type of a field that a key can stand for. An object the
// plugin does not follow leaves the type open.
func (prover *prover) checkedField(key *shimast.Node, property *shimast.Symbol) *shape {
	if declared := prover.typeOfField(key, property, property.Name(), shimast.KindSetAccessor); declared != nil {
		return declared
	}

	return prover.openField(key)
}

// elementsWritten are the types of the elements of an array or a tuple that a
// write can reach, or nil for another object. One of several lists asks for all of theirs.
// The names are those of the key, or nil when they are not known.
func (analyzer *Analyzer) elementsWritten(list *shape, names []string) []*shape {
	if list == nil {
		return nil
	}

	inner, _ := optionalInner(list)

	switch inner.kind {
	case shapeArray, shapeSet:
		return []*shape{inner.element()}
	case shapeTuple:
		return positionsNamed(inner, names)
	case shapeUnion:
		return analyzer.elementsOfAll(inner.members, names)
	case shapeIntersection:
		// number[] & { label: string } is a list with one more field.
		return analyzer.elementsOfAll(slices.DeleteFunc(slices.Clone(inner.members), func(member *shape) bool {
			return analyzer.elementsWritten(member, names) == nil
		}), names)
	default:
		return nil
	}
}

func (analyzer *Analyzer) elementsOfAll(lists []*shape, names []string) []*shape {
	var elements []*shape

	for _, list := range lists {
		if isNullish(list) {
			continue
		}

		written := analyzer.elementsWritten(list, names)
		if written == nil {
			return nil
		}

		for _, element := range written {
			elements = analyzer.appendAlike(elements, element)
		}
	}

	return elements
}

func positionsNamed(tuple *shape, names []string) []*shape {
	if names == nil {
		return tuple.members
	}

	elements := []*shape{}

	for index, member := range tuple.members {
		if slices.Contains(names, strconv.Itoa(index)) {
			elements = append(elements, member)
		}
	}

	return elements
}

// elementWritten is the type that what a method puts into a list has to be of, or nil.
func (analyzer *Analyzer) elementWritten(list *shape) *shape {
	elements := analyzer.elementsWritten(list, nil)
	if len(elements) == settings.EmptyLength {
		return nil
	}

	return analyzer.intersectionOf(elements)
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
func (analyzer *Analyzer) namesOfKey(key *shimast.Node) ([]string, bool) {
	if !analyzer.isNamedKey(key) {
		return nil, false
	}

	const named = shimchecker.TypeFlagsStringOrNumberLiteral | shimchecker.TypeFlagsUniqueESSymbol

	parts := analyzer.unionParts(analyzer.checker.GetTypeAtLocation(key))
	names := make([]string, settings.EmptyLength, len(parts))

	for _, part := range parts {
		if part.Flags()&named == noFlags {
			return nil, false
		}

		names = append(names, shimchecker.GetPropertyNameFromType(part))
	}

	return names, true
}
