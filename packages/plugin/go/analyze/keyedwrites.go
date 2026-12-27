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

// nameSet are the names a key can stand for, or nil when they are not known. It
// is a set because each of them is looked for among the fields of an object, and
// a type can have thousands of both.
type nameSet map[string]bool

// keyedTypes are the declared types of the fields that object[key] can write,
// or one shape without checks when no field is known.
func (prover *prover) keyedTypes(access *shimast.ElementAccessExpression) []*shape {
	if elements := prover.analyzer.elementsWritten(access); elements != nil {
		return elements
	}

	analyzer := prover.analyzer
	names, known := analyzer.namesOfKey(access.ArgumentExpression)
	found := analyzer.fieldsNamed(access.Expression, func(name string) bool {
		return !known || names[name]
	})

	// The key can be one of a Record or an index signature, also when a field has
	// its name: whoever reads under the key relies on the type of the signature.
	found = append(found, valuesUnder(analyzer.writtenType(access.Expression), names)...)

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
	number, notANumber := strconv.ParseFloat(name, settings.DoubleBits)

	return notANumber == nil && name != negativeZeroName && predicate.FormatNumber(number) == name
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
	for name := range names {
		if !isSymbolName(name) {
			return false
		}
	}

	return names != nil
}

// fieldsNamed are the declared types of the fields of an object whose names fit.
func (analyzer *Analyzer) fieldsNamed(object *shimast.Node, fits func(name string) bool) []*shape {
	var found []*shape

	for _, part := range analyzer.unionParts(analyzer.checker.GetTypeAtLocation(object)) {
		for _, property := range shimchecker.Checker_getPropertiesOfType(analyzer.checker, part) {
			if fits(property.Name()) {
				found = append(found, analyzer.fieldShape(property))
			}
		}
	}

	return found
}

// elementsWritten are the types of the elements of an array or a tuple that a
// write can reach, or nil for another object.
func (analyzer *Analyzer) elementsWritten(access *shimast.ElementAccessExpression) []*shape {
	written := analyzer.writtenType(access.Expression)
	if element := analyzer.elementType(written); element != nil {
		return []*shape{element}
	}

	if written == nil {
		return nil
	}

	inner, _ := optionalInner(written)
	if inner.kind != shapeTuple {
		return nil
	}

	names, known := analyzer.namesOfKey(access.ArgumentExpression)
	if !known {
		return inner.members
	}

	var elements []*shape

	for index, member := range inner.members {
		if names[strconv.Itoa(index)] {
			elements = append(elements, member)
		}
	}

	return elements
}

// fieldShape is the declared type of a property, or a shape without checks.
func (analyzer *Analyzer) fieldShape(property *shimast.Symbol) *shape {
	if declared := analyzer.annotatedType(property); declared != nil {
		return declared
	}

	return anythingShape()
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
