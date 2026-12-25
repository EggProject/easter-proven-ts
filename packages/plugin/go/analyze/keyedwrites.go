package analyze

import (
	"slices"
	"strconv"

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
	found := analyzer.fieldsNamed(access.Expression, func(name string) bool {
		return !known || slices.Contains(names, name)
	})

	if !known || len(found) == settings.EmptyLength {
		// The key of a Record or an index signature that names no field can be any.
		found = append(found, analyzer.valuesUnderKeys(access.Expression, names)...)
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

// valuesUnderKeys are the declared types of the values under the keys of an
// object. The written type of an object does not show an index signature that it
// inherits.
func (analyzer *Analyzer) valuesUnderKeys(object *shimast.Node, names []string) []*shape {
	if indexed := indexedType(analyzer.writtenType(object)); indexed != nil {
		return []*shape{indexed}
	}

	return analyzer.inheritedUnderKeys(object, names)
}

// inheritedUnderKeys asks TypeScript for the index signatures of an object. When
// names is not nil, only a signature for every text counts, because another one
// need not hold for them.
func (analyzer *Analyzer) inheritedUnderKeys(object *shimast.Node, names []string) []*shape {
	var found []*shape

	for _, part := range analyzer.unionParts(analyzer.checker.GetTypeAtLocation(object)) {
		for _, signature := range shimchecker.Checker_getIndexInfosOfType(analyzer.checker, part) {
			if names == nil || signature.KeyType().Flags()&shimchecker.TypeFlagsString != noFlags {
				found = append(found, analyzer.signatureShape(signature.Declaration()))
			}
		}
	}

	return found
}

// signatureShape is the declared type of the values of an index signature, or a
// shape without checks when it is not written as one, as in a Record.
func (analyzer *Analyzer) signatureShape(declaration *shimast.Node) *shape {
	if declaration == nil {
		return anythingShape()
	}

	return analyzer.shapeOf(declaration.Type())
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
		if slices.Contains(names, strconv.Itoa(index)) {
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
