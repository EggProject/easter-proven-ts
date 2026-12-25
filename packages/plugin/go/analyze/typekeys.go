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
			index := slices.IndexFunc(fields, func(earlier *field) bool { return earlier.name == next.name })
			if index == notFound {
				fields = append(fields, next)

				continue
			}

			merged := *next
			merged.shape = analyzer.intersectionOf([]*shape{fields[index].shape, next.shape})
			merged.optional = fields[index].optional && next.optional
			merged.readonly = fields[index].readonly && next.readonly
			fields[index] = &merged
		}
	}

	return fields, true
}

// keysOf is keyof a type: the union of the names of its public fields.
func (analyzer *Analyzer) keysOf(typeNode *shimast.Node, current *shape) *shape {
	fields, known := analyzer.objectFields(current)
	if !known {
		return analyzer.notStructural(typeNode)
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

	return unionOf(names)
}

// keyLiterals are the literal types of a union that can name fields: "price" and
// 5, which names the field "5" and is a number all the same.
func keyLiterals(keys *shape) ([]*shape, bool) {
	literals := keys.members

	switch keys.kind {
	case shapeNever:
		return nil, true
	case shapeLiteral:
		literals = []*shape{keys}
	case shapeUnion:
	default:
		return nil, false
	}

	var found []*shape

	for _, literal := range literals {
		if literal.kind == shapeUnion {
			added, known := keyLiterals(literal)
			if !known {
				return nil, false
			}

			found = append(found, added...)

			continue
		}

		if _, isText := literalText(literal); !isText {
			return nil, false
		}

		found = append(found, literal)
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
		if json.Unmarshal([]byte(literal.literal), &text) != nil {
			return "", false
		}

		return text, true
	}

	if _, parseError := strconv.ParseFloat(literal.literal, doubleBits); parseError != nil {
		return "", false
	}

	return literal.literal, true
}

// finiteLiteral is the literal type of the number a text reads as.
func finiteLiteral(text string) (*shape, bool) {
	number, parseError := strconv.ParseFloat(text, doubleBits)
	if parseError != nil {
		return nil, false
	}

	encoded, encodeError := json.Marshal(number)

	return literalShape(string(encoded)), encodeError == nil
}

// doubleBits is the size of a JavaScript number.
const doubleBits = 64

func isStringLiteralText(literal string) bool {
	return strings.HasPrefix(literal, settings.QuotationMark)
}

// indexedAccessShape resolves Item["price"], Item[keyof Item] and Items[number].
func (analyzer *Analyzer) indexedAccessShape(typeNode *shimast.Node) *shape {
	access := typeNode.AsIndexedAccessTypeNode()
	if analyzer.isOpen(typeNode) {
		return analyzer.notStructural(typeNode)
	}

	resolved, known := analyzer.valueAt(analyzer.shapeOf(access.ObjectType), analyzer.shapeOf(access.IndexType))
	if !known {
		return analyzer.notStructural(typeNode)
	}

	return resolved
}

// valueAt is the type of the values under the keys of a type.
func (analyzer *Analyzer) valueAt(container, keys *shape) (*shape, bool) {
	if analyzer.incomplete[container] {
		return nil, false
	}

	if container.kind == shapeUnion {
		return eachMember(container.members, func(member *shape) (*shape, bool) {
			return analyzer.valueAt(member, keys)
		})
	}

	isIndex := keys.kind == shapeScalar && keys.contract.Primitive == settings.NumberName

	switch {
	case isIndex && container.kind == shapeArray:
		return container.element(), true
	case isIndex && container.kind == shapeTuple:
		return unionOf(container.members), true
	case isIndex:
		return nil, false
	}

	names, known := propertyNames(keys)
	if !known {
		return nil, false
	}

	literals := make([]*shape, settings.EmptyLength, len(names))
	for _, name := range names {
		literals = append(literals, literalShape(javaScriptString(name)))
	}

	return eachMember(literals, func(literal *shape) (*shape, bool) {
		name, _ := literalText(literal)

		return analyzer.valueUnder(container, name)
	})
}

// valueUnder is the type of the value under one key of a type.
func (analyzer *Analyzer) valueUnder(container *shape, name string) (*shape, bool) {
	if container.kind == shapeTuple {
		position, parseError := strconv.Atoi(name)
		if parseError != nil || position < settings.FirstElement || position >= len(container.members) {
			return nil, false
		}

		return container.members[position], true
	}

	if container.kind == shapeArray && name == lengthProperty {
		contract, _ := primitiveCondition(shimast.KindNumberKeyword)

		return analyzer.scalarShape(contract), true
	}

	fields, known := analyzer.objectFields(container)
	if !known {
		return nil, false
	}

	index := slices.IndexFunc(fields, func(declared *field) bool { return declared.name == name })
	if index == notFound {
		return nil, false
	}

	if fields[index].optional {
		return unionOf([]*shape{fields[index].shape, literalShape(undefinedText)}), true
	}

	return fields[index].shape, true
}

// eachMember is the union of what resolve gives for each member, or false when
// one of them is not known.
func eachMember(members []*shape, resolve func(member *shape) (*shape, bool)) (*shape, bool) {
	results := make([]*shape, settings.EmptyLength, len(members))

	for _, member := range members {
		resolved, known := resolve(member)
		if !known {
			return nil, false
		}

		results = append(results, resolved)
	}

	return unionOf(results), true
}

// templateShape resolves a template literal type whose parts are literal types:
// `item${"Name" | "Price"}`.
func (analyzer *Analyzer) templateShape(typeNode *shimast.Node) *shape {
	template := typeNode.AsTemplateLiteralTypeNode()
	texts := []string{template.Head.Text()}

	for _, span := range template.TemplateSpans.Nodes {
		part := span.AsTemplateLiteralTypeSpan()

		names, known := propertyNames(analyzer.shapeOf(part.Type))
		if !known || len(texts)*len(names) > templateLimit {
			if pattern, found := analyzer.patternShape(typeNode); found {
				return pattern
			}

			return analyzer.notStructural(typeNode)
		}

		longer := make([]string, settings.EmptyLength, len(texts)*len(names))

		for _, text := range texts {
			for _, name := range names {
				longer = append(longer, text+name+part.Literal.Text())
			}
		}

		texts = longer
	}

	return textUnion(texts)
}

// templateLimit is how many texts a template literal type can stand for. More
// of them are not listed.
const templateLimit = 1000

func textUnion(texts []string) *shape {
	literals := make([]*shape, settings.EmptyLength, len(texts))
	for _, text := range texts {
		literals = append(literals, literalShape(javaScriptString(text)))
	}

	return unionOf(literals)
}

// intrinsicShape resolves the types of the standard library that the compiler
// computes itself: NoInfer, and the ones that change the case of a text.
func (analyzer *Analyzer) intrinsicShape(typeNode *shimast.Node, declaration *shimast.Node) *shape {
	parameters := declaration.TypeParameters()
	if len(parameters) != singleMember || analyzer.scope == nil {
		return analyzer.notStructural(typeNode)
	}

	stands := analyzer.standsFor(parameters[settings.FirstElement].Symbol())
	if declaration.Name().Text() == "NoInfer" {
		return stands
	}

	change, found := textChanges()[declaration.Name().Text()]

	names, known := propertyNames(stands)
	if !found || !known {
		return analyzer.notStructural(typeNode)
	}

	for index, name := range names {
		if !isBasicLatin(name) {
			return analyzer.notStructural(typeNode)
		}

		names[index] = change(name)
	}

	return textUnion(names)
}

// textChanges are the types that change the case of a text.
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
		"Uppercase":    strings.ToUpper,
		"Lowercase":    strings.ToLower,
		"Capitalize":   first(strings.ToUpper),
		"Uncapitalize": first(strings.ToLower),
	}
}

// isBasicLatin reports whether a text has only characters whose case Go and
// JavaScript change alike.
func isBasicLatin(text string) bool {
	const firstOther = 0x80

	return !strings.ContainsFunc(text, func(character rune) bool { return character >= firstOther })
}
