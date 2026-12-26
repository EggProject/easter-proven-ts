package analyze

import (
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A write with a key in brackets, object[key] = value, names no field. The type
// of the key shows which fields it can be: the value has to satisfy all of
// them.

// keyedTypes are the declared types of the fields that object[key] can write,
// or one shape without checks when no field is known.
func (prover *prover) keyedTypes(access *shimast.ElementAccessExpression) []*shape {
	if elements := prover.analyzer.elementsWritten(access); elements != nil {
		return elements
	}

	analyzer := prover.analyzer
	names, known := analyzer.namesOfKey(access.ArgumentExpression)
	found := prover.fieldsNamed(access, func(name string) bool {
		return !known || slices.Contains(names, name)
	})

	if !known || !slices.ContainsFunc(found, isDeclared) {
		// The key of a Record or an index signature that names no field can be any.
		found = append(found, valuesUnder(analyzer.writtenType(access.Expression), names)...)
	}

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

// isDeclared reports whether a type asks for something: a key of a Record shows
// no declaration.
func isDeclared(declared *shape) bool { return declared.kind != shapeAnything }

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
		_, notANumber := strconv.ParseFloat(name, settings.DoubleBits)

		return notANumber == nil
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
	if declared := prover.typeOfField(key, property, property.Name()); declared != nil {
		return declared
	}

	return prover.openField(key)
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
		if slices.Contains(names, strconv.Itoa(index)) {
			elements = append(elements, member)
		}
	}

	return elements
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
// type does not list them, or an assertion gave it that type.
func (analyzer *Analyzer) namesOfKey(key *shimast.Node) ([]string, bool) {
	if analyzer.isAssertedKey(key, map[*shimast.Symbol]bool{}) {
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

// isAssertedKey reports whether a key has its type from an assertion or from a
// value of type any, at the write or where the variable it names starts.
func (analyzer *Analyzer) isAssertedKey(key *shimast.Node, seen map[*shimast.Symbol]bool) bool {
	if outerAssertion(key) != nil ||
		analyzer.checker.GetTypeAtLocation(key).Flags()&shimchecker.TypeFlagsAny != noFlags {
		return true
	}

	key = skipOuter(key)
	if key.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := analyzer.valueSymbol(key)
	if symbol == nil || seen[symbol] || symbol.ValueDeclaration() == nil ||
		symbol.ValueDeclaration().Kind != shimast.KindVariableDeclaration ||
		symbol.ValueDeclaration().Initializer() == nil {
		return false
	}

	seen[symbol] = true

	return analyzer.isAssertedKey(symbol.ValueDeclaration().Initializer(), seen)
}
