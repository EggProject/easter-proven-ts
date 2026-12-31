package analyze

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// objectFields are the fields of an object type, or of an intersection of
// object types, and whether they are all of its members. It reports false for
// a type whose fields are not known.
func (analyzer *Analyzer) objectFields(current *shape) ([]*field, bool) {
	if analyzer.incomplete[current] || current.open {
		return nil, false
	}

	switch current.kind {
	case shapeObject:
		return current.fields, true
	case shapeNonNullish:
		return nil, true
	case shapeIntersection:
		return analyzer.intersectionFields(current.members)
	default:
		return nil, false
	}
}

// mergeObjects turns the intersections of object types that were found into the one
// object type that each is: a field of it has the conditions of every member that
// declares it. It runs when no shape waits for another one, and changes the shapes
// themselves, because recursive types name them already.
func (analyzer *Analyzer) mergeObjects() {
	analyzer.depth++
	defer func() { analyzer.depth-- }()

	for len(analyzer.unmerged) > settings.EmptyLength {
		last := len(analyzer.unmerged) - singleMember
		next := analyzer.unmerged[last]
		analyzer.unmerged = analyzer.unmerged[:last]
		analyzer.mergeObject(next)
	}
}

// mergeObject is mergeObjects for one shape. It keeps any other type as it is.
func (analyzer *Analyzer) mergeObject(current *shape) {
	if current.kind != shapeIntersection {
		return
	}

	if fields, known := analyzer.objectFields(current); known {
		current.setters = analyzer.intersectionSetters(current.members)
		current.kind, current.members, current.fields = shapeObject, nil, analyzer.withThisOf(fields, current)
	}
}

// intersectionSetters are the fields of an intersection whose set asks for more than the field of
// its member shows. A set of two members asks for both types.
func (analyzer *Analyzer) intersectionSetters(members []*shape) []*field {
	var setters []*field

	for _, member := range members {
		added := member.setters
		if member.kind == shapeIntersection {
			added = analyzer.intersectionSetters(member.members)
		}

		for _, next := range added {
			setters = replaceFields(setters, []*field{analyzer.mergedField(fieldNamed(setters, next.name), next)})
		}
	}

	return setters
}

// intersectionFields are the fields of all members of an intersection. A field
// of two members has both types.
func (analyzer *Analyzer) intersectionFields(members []*shape) ([]*field, bool) {
	var fields []*field

	for _, member := range members {
		added, known := analyzer.objectFields(member)
		if !known {
			return nil, false
		}

		for _, next := range added {
			fields = replaceFields(fields, []*field{analyzer.mergedField(fieldNamed(fields, next.name), next)})
		}
	}

	return fields, true
}

// mergedField is a field that two members of an intersection have. The earlier
// one is nil when only one of them has it.
func (analyzer *Analyzer) mergedField(earlier, next *field) *field {
	if earlier == nil {
		return next
	}

	merged := *next
	merged.shape = analyzer.intersectionOf([]*shape{
		analyzer.undefinedIfOnly(earlier, next), analyzer.undefinedIfOnly(next, earlier),
	})
	merged.optional = earlier.optional && next.optional
	merged.readonly = earlier.readonly && next.readonly
	merged.computed = analyzer.areChecked(earlier, next)

	return &merged
}

// areChecked reports whether a value of two fields of one name has been checked by the get that
// it comes from: both are a get, and both ask for the same. A get checks only what it states itself.
func (analyzer *Analyzer) areChecked(first, second *field) bool {
	return first.computed && second.computed &&
		analyzer.identityOf(first.shape) == analyzer.identityOf(second.shape)
}

// undefinedIfOnly is the type of a field that another one is merged with. When only this
// one is optional, the merged field is not, and what is left of it is that the value can be
// undefined.
func (analyzer *Analyzer) undefinedIfOnly(one, other *field) *shape {
	if !one.optional || other.optional {
		return one.shape
	}

	return analyzer.unionOf([]*shape{one.shape, literalShape(undefinedText)})
}

// keysOf is keyof a type: the union of the names of its public fields.
func (analyzer *Analyzer) keysOf(typeNode *shimast.Node, current *shape) *shape {
	fields, known := analyzer.objectFields(current)
	if analyzer.incomplete[current] {
		fields, known = analyzer.declaredNames(current.declaration, map[*shimast.Node]bool{})
	}

	if !known {
		// A name has no condition, also when the types of the fields do.
		names := unresolvedShape()
		names.contractFree = !analyzer.isOpen(typeNode) && analyzer.thisIn(typeNode) == nil

		return names
	}

	names := make([]*shape, settings.EmptyLength, len(fields))

	for _, declared := range fields {
		switch {
		case declared.private:
		case declared.numeric:
			names = append(names, literalShape(declared.name))
		default:
			names = append(names, literalShape(javaScriptString(declared.name)))
		}
	}

	return analyzer.unionOf(names)
}

// declaredNames are the fields of a type that is still being resolved, with nothing but their
// names, or false when they do not show all of them.
func (analyzer *Analyzer) declaredNames(declaration *shimast.Node, seen map[*shimast.Node]bool) ([]*field, bool) {
	if declaration == nil || seen[declaration] || declaredMembers(declaration) == nil {
		return nil, false
	}

	seen[declaration] = true

	fields, known := analyzer.inheritedNames(declaration, seen)
	if !known || slices.ContainsFunc(declaredMembers(declaration), analyzer.hidesNames) {
		return nil, false
	}

	return replaceFields(fields, analyzer.ownNames(declaration)), true
}

// ownNames are the fields that the members of a declaration name.
func (analyzer *Analyzer) ownNames(declaration *shimast.Node) []*field {
	var fields []*field

	for _, member := range declaredMembers(declaration) {
		name, named := analyzer.fieldName(member)
		if named && member.ModifierFlags()&shimast.ModifierFlagsStatic == noFlags {
			fields = replaceFields(fields, []*field{{
				shape: nil, name: name, optional: false, readonly: false, private: isPrivate(member),
				numeric: isNumericName(member.Name()), method: false, computed: false, inferred: false,
			}})
		}
	}

	return fields
}

// hidesNames reports whether a member can stand for fields that it does not name.
func (analyzer *Analyzer) hidesNames(member *shimast.Node) bool {
	return analyzer.isUnnamed(member) || member.Kind == shimast.KindConstructor
}

// inheritedNames is declaredNames for what a declaration extends.
func (analyzer *Analyzer) inheritedNames(declaration *shimast.Node, seen map[*shimast.Node]bool) ([]*field, bool) {
	var bases []*shimast.Node

	for _, extended := range heritageOf(declaration) {
		declarations := analyzer.extendedDeclarations(extended)
		if len(declarations) == settings.EmptyLength {
			return nil, false
		}

		bases = append(bases, declarations...)
	}

	var fields []*field

	for _, base := range bases {
		inherited, known := analyzer.declaredNames(base, seen)
		if !known {
			return nil, false
		}

		fields = replaceFields(fields, inherited)
	}

	return fields, true
}

// keyLiterals are the literal types of a union that can name fields: "price" and
// 5, which names the field "5" and is a number all the same.
func keyLiterals(keys *shape) ([]*shape, bool) {
	switch keys.kind {
	case shapeNever:
		return nil, true
	case shapeLiteral:
		_, isText := literalText(keys)

		return []*shape{keys}, isText
	case shapeUnion:
	default:
		return nil, false
	}

	var found []*shape

	for _, member := range keys.members {
		added, known := keyLiterals(member)
		if !known {
			return nil, false
		}

		found = append(found, added...)
	}

	return found, true
}

// propertyNames are the names that the literal types of a union stand for, as
// keys of an object.
func propertyNames(keys *shape) ([]string, bool) {
	literals, known := keyLiterals(keys)
	names := make([]string, settings.EmptyLength, len(literals))

	for _, literal := range literals {
		name, _ := literalText(literal)
		names = append(names, name)
	}

	return names, known
}

// literalText is the text of a string or number literal type, as a key or
// inside a template.
func literalText(literal *shape) (string, bool) {
	if literal.kind != shapeLiteral {
		return "", false
	}

	if isStringLiteralText(literal.literal) {
		var text string

		decodeError := json.Unmarshal([]byte(literal.literal), &text)

		return text, decodeError == nil
	}

	_, parseError := strconv.ParseFloat(literal.literal, settings.DoubleBits)

	return literal.literal, parseError == nil
}

// finiteLiteral is the literal type of the number a text reads as.
func finiteLiteral(text string) (*shape, bool) {
	number, parseError := strconv.ParseFloat(text, settings.DoubleBits)
	if parseError != nil {
		return nil, false
	}

	encoded, encodeError := json.Marshal(number)

	return literalShape(string(encoded)), encodeError == nil
}

func isStringLiteralText(literal string) bool {
	return strings.HasPrefix(literal, settings.QuotationMark)
}

// indexedAccessShape resolves Item["price"], Item[keyof Item] and Items[number].
func (analyzer *Analyzer) indexedAccessShape(typeNode *shimast.Node) *shape {
	access := typeNode.AsIndexedAccessTypeNode()
	if analyzer.isOpen(typeNode) {
		return analyzer.notStructural(typeNode)
	}

	container, keys := analyzer.shapeOf(access.ObjectType), analyzer.shapeOf(access.IndexType)

	resolved, known := analyzer.valueAt(container, keys)
	if !known && analyzer.incomplete[container] {
		resolved, known = analyzer.valueAtDeclared(container, keys)
	}

	if !known {
		return analyzer.notStructural(typeNode)
	}

	return resolved
}

// valueAtDeclared is valueAt for a type that refers to a field of itself: the fields are not
// known yet, so it reads the declaration of the one it names.
func (analyzer *Analyzer) valueAtDeclared(container, keys *shape) (*shape, bool) {
	literals, known := keyLiterals(keys)
	if !known || declaredMembers(container.declaration) == nil {
		return nil, false
	}

	return analyzer.eachMember(literals, func(literal *shape) (*shape, bool) {
		name, _ := literalText(literal)

		return analyzer.valueUnderDeclared(container, name)
	})
}

// valueUnderDeclared is the type of one field that a type which is still being resolved
// declares itself, or takes from the one type that it extends.
func (analyzer *Analyzer) valueUnderDeclared(container *shape, name string) (*shape, bool) {
	found := slices.DeleteFunc(declaredMembers(container.declaration), func(member *shimast.Node) bool {
		declared, named := analyzer.fieldName(member)

		return !named || declared != name
	})

	switch len(found) {
	case settings.EmptyLength:
		if property := analyzer.parameterPropertyUnder(container, name); property != nil {
			return analyzer.typeRead(property), true
		}

		return analyzer.valueUnderBase(container, name)
	case singleMember:
		return analyzer.valueOfMember(container, found[settings.FirstElement])
	default:
		return nil, false
	}
}

// parameterPropertyUnder is the field that a constructor of the type makes of a parameter, or nil.
func (analyzer *Analyzer) parameterPropertyUnder(container *shape, name string) *field {
	for _, member := range declaredMembers(container.declaration) {
		if member.Kind != shimast.KindConstructor {
			continue
		}

		var properties []*field

		analyzer.within(container.use, func() { properties = analyzer.parameterPropertyFields(member) })

		if found := fieldNamed(properties, name); found != nil {
			return found
		}
	}

	return nil
}

func (analyzer *Analyzer) valueOfMember(container *shape, member *shimast.Node) (*shape, bool) {
	var (
		declared *field
		known    bool
	)

	analyzer.within(container.use, func() { declared, known = analyzer.memberField(member) })

	if !known {
		return nil, false
	}

	return analyzer.typeRead(declared), true
}

func (analyzer *Analyzer) valueUnderBase(container *shape, name string) (*shape, bool) {
	var base *shimast.Node

	for _, declaration := range container.declaration.Symbol().Declarations() {
		for _, extended := range heritageOf(declaration) {
			if base != nil {
				return nil, false
			}

			base = extended
		}
	}

	if base == nil {
		return nil, false
	}

	return analyzer.valueAt(analyzer.shapeWithin(container.use, base), literalShape(javaScriptString(name)))
}

// declaredMembers are the members that an interface, a class or the alias of an object type
// has in all its declarations, without those of the types it extends. They are nil for
// anything else.
func declaredMembers(declaration *shimast.Node) []*shimast.Node {
	if declaration == nil {
		return nil
	}

	var members []*shimast.Node

	for _, part := range declaration.Symbol().Declarations() {
		switch {
		case part.Kind == shimast.KindInterfaceDeclaration || isClassLike(part):
			members = append(members, part.Members()...)
		case isTypeAlias(part) && part.Type() != nil && part.Type().Kind == shimast.KindTypeLiteral:
			members = append(members, part.Type().Members()...)
		default:
		}
	}

	return members
}

// valueAt is the type of the values under the keys of a type.
func (analyzer *Analyzer) valueAt(container, keys *shape) (*shape, bool) {
	switch {
	case analyzer.incomplete[container]:
		return nil, false
	case container.kind == shapeUnion:
		return analyzer.eachMember(container.members, func(member *shape) (*shape, bool) {
			return analyzer.valueAt(member, keys)
		})
	case keys.kind == shapeScalar && keys.contract.Primitive == settings.NumberName:
		if container.kind == shapeArray || container.kind == shapeTuple {
			return analyzer.unionOf(container.members), true
		}

		return nil, false
	}

	literals, known := keyLiterals(keys)
	if !known {
		return nil, false
	}

	return analyzer.eachMember(literals, func(literal *shape) (*shape, bool) {
		name, _ := literalText(literal)

		return analyzer.valueUnder(container, name)
	})
}

// valueUnder is the type of the value under one key of a type.
func (analyzer *Analyzer) valueUnder(container *shape, name string) (*shape, bool) {
	if container.kind == shapeTuple {
		return positionUnder(container, name)
	}

	if container.kind == shapeArray && name == lengthProperty {
		contract, _ := primitiveCondition(shimast.KindNumberKeyword)

		return analyzer.scalarShape(contract), true
	}

	if container.kind == shapeArray && isNumberName(name) {
		return container.element(), true
	}

	return analyzer.fieldUnder(container, name)
}

// fieldUnder is the type of a field of an object, with undefined when the field
// can be missing.
func (analyzer *Analyzer) fieldUnder(container *shape, name string) (*shape, bool) {
	fields, _ := analyzer.objectFields(container)
	if container.kind == shapeObject && !analyzer.incomplete[container] {
		// More members than its fields do not change what a field is.
		fields = container.fields
	}

	declared := fieldNamed(fields, name)
	if declared == nil {
		return nil, false
	}

	return analyzer.typeRead(declared), true
}

// typeRead is the type that a field is read with: undefined too when it can be missing.
func (analyzer *Analyzer) typeRead(declared *field) *shape {
	if declared.optional {
		return analyzer.unionOf([]*shape{declared.shape, literalShape(undefinedText)})
	}

	return declared.shape
}

// positionUnder is the type of one position of a tuple, or of its length.
func positionUnder(tuple *shape, name string) (*shape, bool) {
	if name == lengthProperty {
		return literalShape(strconv.Itoa(len(tuple.members))), true
	}

	position, parseError := strconv.Atoi(name)
	if parseError != nil || position < settings.FirstElement || position >= len(tuple.members) {
		return nil, false
	}

	return tuple.members[position], true
}

// eachMember is the union of what resolve gives for each member, or false when
// one of them is not known.
func (analyzer *Analyzer) eachMember(members []*shape, resolve func(member *shape) (*shape, bool)) (*shape, bool) {
	results := make([]*shape, settings.EmptyLength, len(members))

	for _, member := range members {
		resolved, known := resolve(member)
		if !known {
			return nil, false
		}

		results = append(results, resolved)
	}

	return analyzer.unionOf(results), true
}

// templateShape resolves a template literal type whose parts are literal types:
// `item${"Name" | "Price"}`.
func (analyzer *Analyzer) templateShape(typeNode *shimast.Node) *shape {
	template := typeNode.AsTemplateLiteralTypeNode()
	texts := []string{template.Head.Text()}

	for _, span := range template.TemplateSpans.Nodes {
		part := span.AsTemplateLiteralTypeSpan()

		names, known := propertyNames(analyzer.shapeOf(part.Type))
		if !known || len(texts)*len(names) > settings.TypeMemberLimit {
			return analyzer.templateWithPlaces(typeNode)
		}

		texts = joinedTexts(texts, names, part.Literal.Text())
	}

	if analyzer.isOpen(typeNode) {
		// These are all texts that it can be. Which of them it is depends on the type argument.
		return freeShape()
	}

	return analyzer.textUnion(texts)
}

// templateWithPlaces resolves a template literal type whose texts cannot be
// listed.
func (analyzer *Analyzer) templateWithPlaces(typeNode *shimast.Node) *shape {
	if pattern, found := analyzer.patternShape(typeNode); found {
		return pattern
	}

	return analyzer.notStructural(typeNode)
}

// joinedTexts are all texts with each of the names and the text after them.
func joinedTexts(texts, names []string, after string) []string {
	joined := make([]string, settings.EmptyLength, len(texts)*len(names))

	for _, text := range texts {
		for _, name := range names {
			joined = append(joined, text+name+after)
		}
	}

	return joined
}

func (analyzer *Analyzer) textUnion(texts []string) *shape {
	literals := make([]*shape, settings.EmptyLength, len(texts))
	for _, text := range texts {
		literals = append(literals, literalShape(javaScriptString(text)))
	}

	return analyzer.unionOf(literals)
}

// intrinsicShape resolves the types of the standard library that the compiler
// computes itself: NoInfer, and the ones that change the case of a text.
func (analyzer *Analyzer) intrinsicShape(typeNode, declaration *shimast.Node) *shape {
	parameters := declaration.TypeParameters()
	if len(parameters) != singleMember || analyzer.scope == nil {
		return analyzer.notStructural(typeNode)
	}

	stands := analyzer.shapeOfParameter(parameters[settings.FirstElement].Symbol())
	if declaration.Name().Text() == "NoInfer" {
		return stands
	}

	if changed, known := analyzer.changedForms(declaration.Name().Text(), stands); known {
		return changed
	}

	if analyzer.mayHaveConditions(stands) {
		return newShape(shapeUnsupported, declaration.Name().Text()+"<"+stands.name+">")
	}

	return analyzer.notStructural(typeNode)
}

// The types that change the case of a text.
const (
	upperChange   = "Uppercase"
	lowerChange   = "Lowercase"
	capitalChange = "Capitalize"
	smallChange   = "Uncapitalize"
)

// textChanges are the changes of a text that they make.
func textChanges() map[string]func(text string) string {
	first := func(change func(text string) string) func(text string) string {
		return func(text string) string {
			if text == "" {
				return text
			}

			return change(text[:singleMember]) + text[singleMember:]
		}
	}

	return map[string]func(text string) string{
		upperChange:   strings.ToUpper,
		lowerChange:   strings.ToLower,
		capitalChange: first(strings.ToUpper),
		smallChange:   first(strings.ToLower),
	}
}

// isBasicLatin reports whether a text has only characters whose case Go and
// JavaScript change alike.
func isBasicLatin(text string) bool {
	const firstOther = 0x80

	return !strings.ContainsFunc(text, func(character rune) bool { return character >= firstOther })
}
