package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// patternName is a name that a destructured parameter binds: { price } or
// [first]. The parameter itself has no name, so the names are what is checked
// where the function starts.
type patternName struct {
	name     *shimast.Node
	declared *shape
	// fallback is the default value written in the pattern, or nil.
	fallback *shimast.Node
	// isMissable is set for an element of an array, which can be too short.
	isMissable bool
}

// patternNames are the names a pattern binds with their declared types. It
// reports false when the type of a part is not known and can have a condition.
func (analyzer *Analyzer) patternNames(pattern *shimast.Node, declared *shape) ([]patternName, bool) {
	var names []patternName

	isKnown := true

	for index, element := range pattern.Elements() {
		if element.Name() == nil {
			continue
		}

		part, isMissable, found := analyzer.patternPart(pattern, element, index, declared)
		if !found {
			part = unresolvedShape()
			isKnown = isKnown && !analyzer.mayHaveConditions(declared, map[*shape]bool{})
		}

		fallback := element.Initializer()
		if fallback != nil {
			part, isMissable = withoutUndefined(part), false
		}

		if element.Name().Kind == shimast.KindIdentifier {
			names = append(names, patternName{
				name: element.Name(), declared: part, fallback: fallback, isMissable: isMissable,
			})

			continue
		}

		inner, innerKnown := analyzer.patternNames(element.Name(), part)
		names = append(names, inner...)
		isKnown = isKnown && innerKnown
	}

	return names, isKnown
}

// patternPart is the declared type of what one element of a pattern takes out
// of a value, and whether it can be missing there.
func (analyzer *Analyzer) patternPart(
	pattern, element *shimast.Node,
	index int,
	declared *shape,
) (part *shape, isMissable, found bool) {
	isRest := element.AsBindingElement().DotDotDotToken != nil

	if pattern.Kind == shimast.KindArrayBindingPattern {
		switch {
		case declared.kind == shapeArray && isRest:
			return arrayShape(declared.element()), false, true
		case declared.kind == shapeArray:
			return declared.element(), true, true
		case declared.kind == shapeTuple && isRest && index <= len(declared.members):
			rest := declared.members[index:]

			return newShape(shapeTuple, "["+joinedNames(rest, argumentSeparator)+"]", rest...), false, true
		default:
			part, found = analyzer.valueUnder(declared, strconv.Itoa(index))

			return part, false, found
		}
	}

	if isRest {
		part, found = analyzer.remainingFields(pattern, declared)

		return part, false, found
	}

	key := element.Name()
	if element.PropertyName() != nil {
		key = element.PropertyName()
	}

	name, named := literalPropertyName(key)
	if !named {
		return nil, false, false
	}

	part, found = analyzer.valueAt(declared, literalShape(javaScriptString(name)))

	return part, false, found
}

// remainingFields is the type of ...rest in an object pattern.
func (analyzer *Analyzer) remainingFields(pattern *shimast.Node, declared *shape) (*shape, bool) {
	fields, known := analyzer.objectFields(declared)
	if !known {
		return nil, false
	}

	remaining := newShape(shapeObject, declared.name)
	remaining.fields = slices.Clone(fields)

	for _, element := range pattern.Elements() {
		key := element.Name()
		if element.PropertyName() != nil {
			key = element.PropertyName()
		}

		if element.AsBindingElement().DotDotDotToken != nil {
			continue
		}

		name, named := literalPropertyName(key)
		if !named {
			return nil, false
		}

		remaining.fields = slices.DeleteFunc(remaining.fields, func(declared *field) bool { return declared.name == name })
	}

	return remaining, true
}

func isPattern(name *shimast.Node) bool {
	return name != nil && (name.Kind == shimast.KindObjectBindingPattern || name.Kind == shimast.KindArrayBindingPattern)
}

// destructuredShape is the declared type of what a destructured parameter
// takes apart: a default value takes the place of undefined.
func (analyzer *Analyzer) destructuredShape(parameter *shimast.Node) *shape {
	declared := analyzer.shapeOf(parameter.Type())
	if parameter.Initializer() != nil {
		return withoutUndefined(declared)
	}

	return declared
}

// patternChecks renders the checks of the names of a destructured parameter.
func (analyzer *Analyzer) patternChecks(edits *fileEdits, parameter *shimast.Node, functionText string) []string {
	names, _ := analyzer.patternNames(parameter.Name(), analyzer.destructuredShape(parameter))

	var checks []string

	for _, bound := range names {
		text := bound.name.Text()

		call := edits.checkCall(bound.declared, text, functionText+" parameter "+text, analyzer.location(edits.file, parameter))
		if call == "" {
			continue
		}

		if bound.isMissable {
			call = settings.OpenParenthesis + text + " === undefined || " + call + settings.CloseParenthesis
		}

		checks = append(checks, call)
	}

	return checks
}

// bindParameterPattern gives the names of a destructured parameter what the
// checks where the function starts prove about them, and records the
// obligations of the default values.
func (prover *prover) bindParameterPattern(parameter *shimast.Node) {
	declaration := parameter.AsParameterDeclaration()
	declared := prover.analyzer.destructuredShape(parameter)
	prover.obligateDefault(declaration.Initializer, declared, declarationName(parameter))

	names, _ := prover.analyzer.patternNames(parameter.Name(), declared)
	for _, bound := range names {
		text := bound.name.Text()
		prover.obligateDefault(bound.fallback, bound.declared, text)

		part := bound.declared
		if bound.isMissable {
			part = optionalShape(part)
		}

		symbol := prover.symbolOf(bound.name)
		if inner, _ := optionalInner(part); symbol == nil || inner.kind != shapeScalar ||
			inner.contract.DefinitionError != nil {
			continue
		}

		prover.state[symbol] = prover.assumeFresh(part, text, bound.name)
		prover.observeValue(text, prover.state[symbol])
	}
}
