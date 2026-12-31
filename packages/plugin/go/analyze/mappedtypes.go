package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// mappedShape resolves a mapped type: { readonly [Key in keyof Item]?: Item[Key] }.
// Partial, Required, Readonly, Pick, Record and Omit are declared this way in
// the standard library.
func (analyzer *Analyzer) mappedShape(typeNode *shimast.Node) *shape {
	mapped := typeNode.AsMappedTypeNode()
	if mapped.Type == nil || analyzer.isOpen(typeNode) {
		return analyzer.notStructural(typeNode)
	}

	return analyzer.mappedWhenKnown(typeNode, analyzer.mappedSource(typeNode))
}

// mappedWhenKnown resolves a mapped type, or leaves it for later when its source still is
// being resolved.
func (analyzer *Analyzer) mappedWhenKnown(typeNode *shimast.Node, source *shape) *shape {
	if source == nil || !analyzer.incomplete[source] {
		return analyzer.mappedFrom(typeNode, source)
	}

	if declaredMembers(source.declaration) == nil {
		return analyzer.notStructural(typeNode)
	}

	// The type refers to itself through the mapped type. Its fields are not
	// known yet, but it is an object.
	resolved := newShape(shapeObject, nodeText(sourceFileOf(typeNode), typeNode))
	analyzer.fillAfter(resolved, []*shape{source}, func() { *resolved = *analyzer.mappedFrom(typeNode, source) })

	return resolved
}

// mappedSource is the type whose fields keep their modifiers in a mapped type:
// Item in [Key in keyof Item], also when a type parameter stands for keyof
// Item, as in Pick. It is nil when there is none.
func (analyzer *Analyzer) mappedSource(typeNode *shimast.Node) *shape {
	constraint := mappedConstraint(typeNode)
	if source := analyzer.keyedSource(constraint); source != nil {
		return source
	}

	parameter := analyzer.typeParameterNamed(constraint)
	if parameter == nil || parameter.AsTypeParameterDeclaration().Constraint == nil {
		return nil
	}

	return analyzer.keyedSource(parameter.AsTypeParameterDeclaration().Constraint)
}

// keyedSource is Item for keyof Item, also when an alias stands for it, or nil.
func (analyzer *Analyzer) keyedSource(keys *shimast.Node) *shape {
	keys = withoutTypeParentheses(keys)
	if isKeyof(keys) {
		return analyzer.shapeOf(keys.AsTypeOperatorNode().Type)
	}

	if keys.Kind != shimast.KindTypeReference {
		return nil
	}

	alias := typeAliasDeclaration(resolveTypeSymbol(analyzer.checker, keys.AsTypeReferenceNode().TypeName))
	if alias == nil || !isKeyof(withoutTypeParentheses(alias.Type())) {
		return nil
	}

	var source *shape

	analyzer.within(analyzer.scopeOfUse(keys, alias), func() { source = analyzer.keyedSource(alias.Type()) })

	return source
}

// mappedConstraint is what the key of a mapped type goes through.
func mappedConstraint(typeNode *shimast.Node) *shimast.Node {
	return typeNode.AsMappedTypeNode().TypeParameter.AsTypeParameterDeclaration().Constraint
}

func isKeyof(typeNode *shimast.Node) bool {
	return typeNode.Kind == shimast.KindTypeOperator &&
		typeNode.AsTypeOperatorNode().Operator == shimast.KindKeyOfKeyword
}

// mappedFrom resolves a mapped type whose source is resolved.
func (analyzer *Analyzer) mappedFrom(typeNode *shimast.Node, source *shape) *shape {
	if source != nil && isKeyof(mappedConstraint(typeNode)) {
		if resolved, found := analyzer.mappedEach(typeNode, source); found {
			return resolved
		}
	}

	if resolved, known := analyzer.mappedObject(typeNode, source); known {
		return resolved
	}

	return analyzer.notStructural(typeNode)
}

// mappedObject resolves a mapped type whose keys become the fields of an object.
func (analyzer *Analyzer) mappedObject(typeNode *shimast.Node, source *shape) (*shape, bool) {
	keys, known := analyzer.mappedKeys(typeNode, source)
	if !known {
		return nil, false
	}

	var sourceFields []*field
	if analyzer.keepsModifiers(typeNode) {
		sourceFields = analyzer.mappedSourceFields(source)
	}

	resolved := newShape(shapeObject, nodeText(sourceFileOf(typeNode), typeNode))

	for _, key := range keys {
		fields, isKnown := analyzer.mappedFields(typeNode, key, sourceFields)
		if !isKnown {
			return nil, false
		}

		resolved.fields = analyzer.withSameNames(resolved.fields, fields)
	}

	if len(resolved.fields) == settings.EmptyLength {
		return newShape(shapeNonNullish, "{}"), true
	}

	return resolved, true
}

// keepsModifiers reports whether the fields of a mapped type stay optional and readonly as
// in its source. They do for keyof itself. For another name of keyof they do only while its
// type is open: keyof of a type that is known is a union of texts, which has no source.
func (analyzer *Analyzer) keepsModifiers(typeNode *shimast.Node) bool {
	constraint := mappedConstraint(typeNode)
	if isKeyof(constraint) {
		return true
	}

	if parameter := analyzer.typeParameterNamed(constraint); parameter != nil {
		constraint = parameter.AsTypeParameterDeclaration().Constraint
	}

	return constraint != nil &&
		analyzer.checker.GetTypeAtLocation(constraint).Flags()&shimchecker.TypeFlagsIndex != noFlags
}

// typeParameterNamed is the declaration of the type parameter that a type names, or nil.
func (analyzer *Analyzer) typeParameterNamed(typeNode *shimast.Node) *shimast.Node {
	if typeNode.Kind != shimast.KindTypeReference {
		return nil
	}

	symbol := resolveTypeSymbol(analyzer.checker, typeNode.AsTypeReferenceNode().TypeName)
	if symbol == nil || symbol.Flags()&shimast.SymbolFlagsTypeParameter == noFlags {
		return nil
	}

	return symbol.Declarations()[settings.FirstElement]
}

// mappedSourceFields are the fields that a mapped type reads, or none when they are not known.
func (analyzer *Analyzer) mappedSourceFields(source *shape) []*field {
	if source == nil {
		return nil
	}

	if source.kind == shapeObject && !analyzer.incomplete[source] {
		// A getter beside the fields changes none of them.
		return source.fields
	}

	fields, _ := analyzer.objectFields(source)

	return fields
}

// withSameNames adds fields to those of a mapped type. Two keys that the type
// after "as" gives the same name make one field, which has the type of either.
func (analyzer *Analyzer) withSameNames(fields, added []*field) []*field {
	for _, next := range added {
		earlier := fieldNamed(fields, next.name)
		if earlier == nil {
			fields = append(fields, next)

			continue
		}

		either := *earlier
		either.shape = analyzer.unionOf([]*shape{earlier.shape, next.shape})
		either.computed = analyzer.areChecked(earlier, next)
		fields = replaceFields(fields, []*field{&either})
	}

	return fields
}

// mappedKeys are the keys of a mapped type before they are renamed.
func (analyzer *Analyzer) mappedKeys(typeNode *shimast.Node, source *shape) ([]*shape, bool) {
	constraint := mappedConstraint(typeNode)
	if isKeyof(constraint) && source != nil {
		return keyLiterals(analyzer.keysOf(constraint, source))
	}

	return keyLiterals(analyzer.shapeOf(constraint))
}

// mappedFields are the fields a mapped type makes of one key: one, or as many
// as the type after "as" gives names.
func (analyzer *Analyzer) mappedFields(typeNode *shimast.Node, key *shape, sources []*field) ([]*field, bool) {
	mapped := typeNode.AsMappedTypeNode()
	scope := analyzer.scopeOfKey(typeNode, key)

	names, known := analyzer.mappedNames(mapped.NameType, key, scope)
	if !known {
		return nil, false
	}

	name, _ := literalText(key)

	origin := fieldNamed(sources, name)
	if origin == nil {
		origin = &field{
			shape: nil, name: name, optional: false, readonly: false, private: false, numeric: false,
			method: false, computed: false, inferred: false,
		}
	}

	result := field{
		name:     name,
		shape:    analyzer.shapeWithin(scope, mapped.Type),
		optional: isModified(mapped.QuestionToken, origin.optional),
		readonly: isModified(mapped.ReadonlyToken, origin.readonly),
		private:  false,
		numeric:  false,
		// A mapped type makes a property, which is written like any other.
		method:   false,
		computed: false, inferred: origin.inferred,
	}

	if result.optional || origin.optional {
		result.shape = analyzer.withoutUndefined(result.shape)
	}

	// The get of the class has checked its value only when the mapped type asks for the same.
	result.computed = origin.computed && analyzer.identityOf(result.shape) == analyzer.identityOf(origin.shape)

	fields := make([]*field, settings.EmptyLength, len(names))

	for _, renamed := range names {
		next := result
		next.name, _ = literalText(renamed)
		next.numeric = !isStringLiteralText(renamed.literal)
		fields = append(fields, &next)
	}

	return fields, true
}

// scopeOfKey is the scope in which the key of a mapped type stands for one key.
func (analyzer *Analyzer) scopeOfKey(typeNode *shimast.Node, key *shape) *typeScope {
	declared := analyzer.checkerMember(key, analyzer.checkerTypeOf(mappedConstraint(typeNode)))

	return analyzer.scope.innerOf(typeNode.AsMappedTypeNode().TypeParameter.Symbol(), key, declared)
}

// mappedNames are the keys that the type after "as" makes of one key, or the
// key itself when there is no such type.
func (analyzer *Analyzer) mappedNames(nameType *shimast.Node, key *shape, scope *typeScope) ([]*shape, bool) {
	if nameType == nil {
		return []*shape{key}, true
	}

	return keyLiterals(analyzer.shapeWithin(scope, nameType))
}

// isModified is whether a field of a mapped type is optional or readonly: +?
// and ? add it, -? takes it away, and without a token the field keeps what it
// has in the source.
func isModified(token *shimast.Node, origin bool) bool {
	if token == nil {
		return origin
	}

	return token.Kind != shimast.KindMinusToken
}

// withoutUndefined is a shape without the member undefined. A field that is not
// there reads as undefined, so an optional field allows it anyway.
func (analyzer *Analyzer) withoutUndefined(current *shape) *shape {
	return analyzer.withoutMembers(current, isUndefinedLiteral)
}

// withoutMembers is a union without some of its members, also of the unions
// inside of it.
func (analyzer *Analyzer) withoutMembers(current *shape, isLeftOut func(member *shape) bool) *shape {
	members := flattened(current)
	if current.kind != shapeUnion || !slices.ContainsFunc(members, isLeftOut) {
		return current
	}

	return analyzer.unionOf(slices.DeleteFunc(members, isLeftOut))
}

func isUndefinedLiteral(current *shape) bool {
	return current.kind == shapeLiteral && current.literal == undefinedText
}

// mappedEach resolves a mapped type over the keys of a type parameter that
// stands for a union, an array, a tuple or a primitive type: the compiler maps
// each member or element, and leaves a primitive type as it is.
func (analyzer *Analyzer) mappedEach(typeNode *shimast.Node, source *shape) (*shape, bool) {
	parameter := analyzer.boundParameter(mappedConstraint(typeNode).AsTypeOperatorNode().Type)
	if parameter == nil || typeNode.AsMappedTypeNode().NameType != nil {
		return nil, false
	}

	switch source.kind {
	case shapeScalar, shapeLiteral, shapeTypeof, shapePattern, shapeNever:
		return source, true
	case shapeUnion:
		return analyzer.eachMember(source.members, func(member *shape) (*shape, bool) {
			var mapped *shape

			one := analyzer.checkerMember(member, analyzer.scope.checkerType(parameter))
			analyzer.within(analyzer.scope.innerOf(parameter, member, one), func() {
				mapped = analyzer.mappedWhenKnown(typeNode, member)
			})

			return mapped, true
		})
	case shapeArray:
		contract, _ := primitiveCondition(shimast.KindNumberKeyword)

		return analyzer.mappedElements(typeNode, source, []*shape{analyzer.scalarShape(contract)}), true
	case shapeTuple:
		return analyzer.mappedElements(typeNode, source, positionsOf(source)), true
	default:
		return nil, false
	}
}

// positionsOf are the keys of the elements of a tuple.
func positionsOf(tuple *shape) []*shape {
	positions := make([]*shape, settings.EmptyLength, len(tuple.members))
	for index := range tuple.members {
		positions = append(positions, literalShape(javaScriptString(positionText(index))))
	}

	return positions
}

// boundParameter is the type parameter that a written type names, when it
// stands for something in the scope, or nil.
func (analyzer *Analyzer) boundParameter(typeNode *shimast.Node) *shimast.Symbol {
	if typeNode.Kind == shimast.KindParenthesizedType {
		return analyzer.boundParameter(typeNode.AsParenthesizedTypeNode().Type)
	}

	if analyzer.scope == nil || typeNode.Kind != shimast.KindTypeReference {
		return nil
	}

	symbol := resolveTypeSymbol(analyzer.checker, typeNode.AsTypeReferenceNode().TypeName)
	if _, found := analyzer.scope.parameters[symbol]; !found {
		return nil
	}

	return symbol
}

// mappedElements maps the element of an array, under the key number, or the
// elements of a tuple, under their positions.
func (analyzer *Analyzer) mappedElements(typeNode *shimast.Node, source *shape, keys []*shape) *shape {
	mapped := typeNode.AsMappedTypeNode()
	if source.kind == shapeTuple && isModified(mapped.QuestionToken, false) {
		// Its elements can be missing, and such a tuple is not checked.
		return analyzer.notStructural(typeNode)
	}

	resolved := *source
	resolved.members = make([]*shape, settings.EmptyLength, len(keys))
	resolved.readonly = isModified(mapped.ReadonlyToken, source.readonly)
	// The elements are no longer those of the use that the list was read from.
	resolved.declaration, resolved.use = nil, nil

	for _, key := range keys {
		resolved.members = append(resolved.members, analyzer.mappedElement(mapped, source, key))
	}

	if source.kind == shapeArray {
		resolved.name = arrayShape(resolved.element()).name
		if resolved.readonly {
			resolved.name = readonlyPrefix + resolved.name
		}
	}

	return &resolved
}

// mappedElement maps one element of an array or a tuple. An element of a tuple
// that cannot be missing keeps its undefined under -?.
func (analyzer *Analyzer) mappedElement(mapped *shimast.MappedTypeNode, source, key *shape) *shape {
	element := analyzer.shapeWithin(analyzer.scope.inner(mapped.TypeParameter.Symbol(), key), mapped.Type)

	switch {
	case isModified(mapped.QuestionToken, false):
		return analyzer.unionOf([]*shape{analyzer.withoutUndefined(element), literalShape(undefinedText)})
	case mapped.QuestionToken == nil || source.kind == shapeTuple:
		return element
	default:
		return analyzer.withoutUndefined(element)
	}
}
