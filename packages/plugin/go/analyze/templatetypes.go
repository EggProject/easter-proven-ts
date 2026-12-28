package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A template literal type describes texts: `item-${string}`. The compiler takes the unions in
// its places apart, boolean too, so `${boolean}-${number}` is `true-${number}` or
// `false-${number}`.

// textForm is one of the forms that the texts of a type have: the fixed texts, and the place
// between each two of them. There is always one more text than there are places.
type textForm struct {
	texts  []string
	places []*shape
}

func fixedForm(text string) textForm { return textForm{texts: []string{text}, places: nil} }

func placeForm(place *shape) textForm {
	return textForm{texts: []string{"", ""}, places: []*shape{place}}
}

// followedBy is the form of a text of this form with one of the next form after it.
func (form textForm) followedBy(next textForm) textForm {
	last := len(form.texts) - singleMember
	between := form.texts[last] + next.texts[settings.FirstElement]

	return textForm{
		texts:  slices.Concat(form.texts[:last], []string{between}, next.texts[singleMember:]),
		places: slices.Concat(form.places, next.places),
	}
}

// patternShape resolves a template literal type whose texts cannot be listed.
func (analyzer *Analyzer) patternShape(typeNode *shimast.Node) (*shape, bool) {
	template := typeNode.AsTemplateLiteralTypeNode()
	forms := []textForm{fixedForm(template.Head.Text())}

	for _, span := range template.TemplateSpans.Nodes {
		part := span.AsTemplateLiteralTypeSpan()

		inserted, known := formsOf(analyzer.shapeOf(part.Type))
		if !known || len(forms)*len(inserted) > settings.TypeMemberLimit {
			return nil, false
		}

		forms = allFollowedBy(forms, inserted, fixedForm(part.Literal.Text()))
	}

	return analyzer.shapeOfForms(forms), true
}

// allFollowedBy are the forms, each with every inserted one and the text after it.
func allFollowedBy(forms, inserted []textForm, after textForm) []textForm {
	joined := make([]textForm, settings.EmptyLength, len(forms)*len(inserted))

	for _, form := range forms {
		for _, next := range inserted {
			joined = append(joined, form.followedBy(next).followedBy(after))
		}
	}

	return joined
}

// formsOf are the forms of the text that a value of a type gives in a template, or false when
// they are not known.
func formsOf(inserted *shape) ([]textForm, bool) {
	switch inserted.kind {
	case shapeLiteral:
		text, known := insertedText(inserted)

		return []textForm{fixedForm(text)}, known
	case shapePattern:
		return []textForm{{texts: inserted.texts, places: inserted.members}}, true
	case shapeUnion, shapeNever:
		return formsOfAll(inserted.members)
	case shapeScalar, shapeTypeof:
		return formsOfPrimitive(inserted)
	case shapeAnything:
		// A place of the type any takes every text.
		text := newShape(shapeTypeof, settings.StringName)
		text.literal = settings.StringName

		return []textForm{placeForm(text)}, !inserted.unresolved
	default:
		return nil, false
	}
}

func formsOfAll(members []*shape) ([]textForm, bool) {
	var forms []textForm

	for _, member := range members {
		own, known := formsOf(member)
		if !known {
			return nil, false
		}

		forms = append(forms, own...)
	}

	return forms, true
}

// formsOfPrimitive does not know the texts of a type with a condition: the check of a place
// asks for the primitive type alone.
func formsOfPrimitive(inserted *shape) ([]textForm, bool) {
	if inserted.kind == shapeScalar && inserted.contract.Predicate != nil {
		return nil, false
	}

	switch primitiveOf(inserted) {
	case primitiveBoolean:
		return []textForm{fixedForm(settings.TrueText), fixedForm(settings.FalseText)}, true
	case settings.StringName, settings.NumberName, bigIntegerName:
		return []textForm{placeForm(inserted)}, true
	default:
		return nil, false
	}
}

// insertedText is the text that a value of a literal type gives in a template: 5n gives "5".
func insertedText(literal *shape) (string, bool) {
	if text, known := literalText(literal); known {
		return text, true
	}

	digits, isBigInteger := strings.CutSuffix(literal.literal, bigIntegerSuffix)

	return digits, !isBigInteger || isNumberName(digits)
}

// shapeOfForms is the type of the texts of one of the forms.
func (analyzer *Analyzer) shapeOfForms(forms []textForm) *shape {
	either := make([]*shape, settings.EmptyLength, len(forms))
	for _, form := range forms {
		either = append(either, form.shape())
	}

	return analyzer.unionOf(either)
}

func (form textForm) shape() *shape {
	if len(form.places) == settings.EmptyLength {
		return literalShape(javaScriptString(form.texts[settings.FirstElement]))
	}

	// A template of nothing but strings is string.
	if all(form.texts, func(text string) bool { return text == "" }) && all(form.places, isString) {
		return form.places[settings.FirstElement]
	}

	quoted := make([]string, settings.EmptyLength, len(form.texts))
	for _, text := range form.texts {
		quoted = append(quoted, javaScriptString(text))
	}

	resolved := newShape(shapePattern, form.name(), form.places...)
	resolved.texts = form.texts
	resolved.literal = "[" + strings.Join(quoted, argumentSeparator) + "]"

	return resolved
}

func (form textForm) name() string {
	var written strings.Builder

	written.WriteString("`" + form.texts[settings.FirstElement])

	for index, place := range form.places {
		written.WriteString("${" + place.name + "}" + form.texts[index+singleMember])
	}

	written.WriteString("`")

	return written.String()
}

// isString reports whether a place is that of the type string.
func isString(place *shape) bool {
	return place.kind == shapeScalar && place.contract.Primitive == settings.StringName
}

// casePlace is a place for the texts of another one that Uppercase, Lowercase, Capitalize or
// Uncapitalize leaves as they are.
func casePlace(change string, place *shape) *shape {
	changed := newShape(shapePattern, change+"<"+place.name+">", place)
	changed.literal = change

	return changed
}

// placeKinds is what the check of a template literal type asks of the text in a place: to be
// of a primitive type, and to stay the same through all changes of the case.
func placeKinds(place *shape) []string {
	if place.kind == shapePattern {
		return append(placeKinds(place.members[settings.FirstElement]), place.literal)
	}

	return []string{primitiveOf(place)}
}

// changedForms is the type of the texts of a type after Uppercase, Lowercase, Capitalize or
// Uncapitalize, or false when they are not known.
func (analyzer *Analyzer) changedForms(change string, stands *shape) (*shape, bool) {
	apply, found := textChanges()[change]

	forms, known := formsOf(stands)
	if !found || !known || !all(forms, func(form textForm) bool { return isBasicLatin(strings.Join(form.texts, "")) }) {
		return nil, false
	}

	for index, form := range forms {
		if change == upperChange || change == lowerChange {
			forms[index] = form.changed(change, apply)
		} else {
			forms[index] = form.changedAtStart(change, apply)
		}
	}

	return analyzer.shapeOfForms(forms), true
}

func (form textForm) changed(change string, apply func(text string) string) textForm {
	result := textForm{texts: slices.Clone(form.texts), places: slices.Clone(form.places)}

	for index, text := range form.texts {
		result.texts[index] = apply(text)
	}

	for index, place := range form.places {
		result.places[index] = casePlace(change, place)
	}

	return result
}

// changedAtStart is the form after a change of the first character, which can be one of a
// place.
func (form textForm) changedAtStart(change string, apply func(text string) string) textForm {
	result := textForm{texts: slices.Clone(form.texts), places: slices.Clone(form.places)}

	if form.texts[settings.FirstElement] == "" && len(form.places) > settings.EmptyLength {
		result.places[settings.FirstElement] = casePlace(change, form.places[settings.FirstElement])
	} else {
		result.texts[settings.FirstElement] = apply(form.texts[settings.FirstElement])
	}

	return result
}
