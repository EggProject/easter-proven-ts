package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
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
// reports false when the type of a part is not known and can have a condition. A
// pattern in the pattern stands before its names when it has a default value.
func (analyzer *Analyzer) patternNames(pattern *shimast.Node, declared *shape) ([]patternName, bool) {
	var names []patternName

	isKnown := true

	for index, element := range pattern.Elements() {
		if element.Name() == nil {
			continue
		}

		bound, found := analyzer.boundPart(pattern, index, declared)
		added, addedKnown := analyzer.namesOfPart(bound)

		names = append(names, added...)
		isKnown = isKnown && found && addedKnown
	}

	return names, isKnown
}

// namesOfPart are the names that one element of a pattern binds.
func (analyzer *Analyzer) namesOfPart(bound patternName) ([]patternName, bool) {
	if !isPattern(bound.name) {
		return []patternName{bound}, true
	}

	names, isKnown := analyzer.patternNames(bound.name, bound.declared)
	if bound.fallback == nil {
		return names, isKnown
	}

	return append([]patternName{bound}, names...), isKnown
}

// boundPart is what one element of a pattern binds: a name, or a pattern that
// takes the part apart in turn.
func (analyzer *Analyzer) boundPart(pattern *shimast.Node, index int, declared *shape) (patternName, bool) {
	element := pattern.Elements()[index]

	part, found := analyzer.patternPart(pattern, index, declared)
	if !found {
		part = unresolvedShape()
		found = analyzer.isContractFree(declared, map[*shape]bool{})
	}

	bound := patternName{name: element.Name(), declared: part, fallback: element.Initializer(), isMissable: false}
	if bound.fallback != nil {
		bound.declared = analyzer.defaultedShape(part, bound.fallback)
	} else {
		bound.isMissable = analyzer.takesPosition(pattern, element) &&
			slices.ContainsFunc(flattened(declared), func(member *shape) bool { return member.kind == shapeArray })
	}

	return bound, found
}

// takesPosition reports whether an element of a pattern takes what stands at a position of a list:
// [first] and { 0: first }.
func (analyzer *Analyzer) takesPosition(pattern, element *shimast.Node) bool {
	if isRestElement(element) || pattern.Kind == shimast.KindArrayBindingPattern {
		return !isRestElement(element)
	}

	name, named := analyzer.propertyName(patternKey(element))

	return named && isNumberName(name)
}

func isRestElement(element *shimast.Node) bool {
	return element.AsBindingElement().DotDotDotToken != nil
}

// patternPart is the declared type of what one element of a pattern takes out
// of a value.
func (analyzer *Analyzer) patternPart(pattern *shimast.Node, index int, declared *shape) (*shape, bool) {
	element := pattern.Elements()[index]

	switch {
	case pattern.Kind == shimast.KindArrayBindingPattern && isRestElement(element):
		return analyzer.remainingElements(index, declared)
	case pattern.Kind == shimast.KindArrayBindingPattern:
		return analyzer.valueAt(declared, literalShape(strconv.Itoa(index)))
	case isRestElement(element):
		return analyzer.remainingFields(pattern, declared)
	}

	name, named := analyzer.propertyName(patternKey(element))
	if !named {
		return nil, false
	}

	if part, found := analyzer.valueAt(declared, literalShape(javaScriptString(name))); found {
		return part, true
	}

	return analyzer.readMember(pattern, name)
}

// readMember is the type of a member that is no field of a shape: a getter of a
// class, or the size of a Map. A type parameter in it can stand for a condition.
func (analyzer *Analyzer) readMember(pattern *shimast.Node, name string) (*shape, bool) {
	member := analyzer.checker.GetPropertyOfType(analyzer.checker.GetTypeAtLocation(pattern), name)
	if member == nil {
		return nil, false
	}

	typed := typedDeclarations(member, shimast.KindGetAccessor)
	if len(typed) != singleDeclaration || analyzer.isOpen(writtenAnnotation(typed[settings.FirstElement])) ||
		analyzer.thisIn(writtenAnnotation(typed[settings.FirstElement])) != nil {
		return nil, false
	}

	return analyzer.shapeOf(writtenAnnotation(typed[settings.FirstElement])), true
}

// patternKey is the name of the field that an element of an object pattern
// reads: price in { price } and in { price: amount }.
func patternKey(element *shimast.Node) *shimast.Node {
	if element.PropertyName() != nil {
		return element.PropertyName()
	}

	return element.Name()
}

// remainingElements is the type of ...rest in an array pattern.
func (analyzer *Analyzer) remainingElements(index int, declared *shape) (*shape, bool) {
	switch {
	case declared.kind == shapeUnion:
		return analyzer.eachMember(declared.members, func(member *shape) (*shape, bool) {
			return analyzer.remainingElements(index, member)
		})
	case declared.kind == shapeArray:
		return arrayShape(declared.element()), true
	case declared.kind == shapeTuple && index <= len(declared.members):
		rest := declared.members[index:]

		return newShape(shapeTuple, "["+joinedNames(rest, argumentSeparator)+"]", rest...), true
	default:
		return nil, false
	}
}

// remainingFields is the type of ...rest in an object pattern.
func (analyzer *Analyzer) remainingFields(pattern *shimast.Node, declared *shape) (*shape, bool) {
	if declared.kind == shapeUnion {
		return analyzer.eachMember(declared.members, func(member *shape) (*shape, bool) {
			return analyzer.remainingFields(pattern, member)
		})
	}

	fields, known := analyzer.objectFields(declared)
	if !known {
		return nil, false
	}

	names, named := analyzer.takenNames(pattern)
	if !named {
		return nil, false
	}

	remaining := newShape(shapeObject, declared.name)
	remaining.fields = slices.DeleteFunc(slices.Clone(fields), func(one *field) bool {
		return isLeftOutOfRest(one) || slices.Contains(names, one.name)
	})

	return remaining, true
}

// takenNames are the names of the fields that an object pattern takes beside ...rest.
func (analyzer *Analyzer) takenNames(pattern *shimast.Node) ([]string, bool) {
	var names []string

	for _, element := range pattern.Elements() {
		if isRestElement(element) {
			continue
		}

		name, named := analyzer.propertyName(patternKey(element))
		if !named {
			return nil, false
		}

		names = append(names, name)
	}

	return names, true
}

// isLeftOutOfRest reports whether a field can be missing in ...rest: a private field is not
// to be seen, and a method of a class stands on its prototype. TypeScript leaves out only a
// method that a class declares, but the object of an interface can be made by a class too.
func isLeftOutOfRest(declared *field) bool {
	return declared.private || declared.shape.kind == shapeFunction &&
		slices.ContainsFunc(overloadsOf(declared), func(method *shape) bool {
			return method.signature.Kind == shimast.KindMethodDeclaration ||
				method.signature.Kind == shimast.KindMethodSignature
		})
}

func isPattern(name *shimast.Node) bool {
	return name != nil &&
		(name.Kind == shimast.KindObjectBindingPattern || name.Kind == shimast.KindArrayBindingPattern)
}

// receivedShape is the type of what a parameter holds when the body starts: a
// default value takes the place of undefined.
func (analyzer *Analyzer) receivedShape(parameter *shimast.Node) *shape {
	declared := analyzer.shapeOf(parameter.Type())
	if parameter.Initializer() != nil {
		return analyzer.defaultedShape(declared, parameter.Initializer())
	}

	return declared
}

// defaultedShape is a declared type where a default value takes the place of
// undefined, unless the default value can be undefined itself.
func (analyzer *Analyzer) defaultedShape(declared *shape, fallback *shimast.Node) *shape {
	if analyzer.mayBeUndefined(analyzer.checker.GetTypeAtLocation(fallback)) {
		return analyzer.unionOf([]*shape{declared, literalShape(undefinedText)})
	}

	return analyzer.withoutUndefined(declared)
}

// mayBeUndefined reports whether a value of a type can be undefined: for a type parameter, a value of
// what it extends.
func (analyzer *Analyzer) mayBeUndefined(current *shimchecker.Type) bool {
	const undefinedFlags = shimchecker.TypeFlagsUndefined | shimchecker.TypeFlagsVoid |
		shimchecker.TypeFlagsInstantiable

	return slices.ContainsFunc(analyzer.valuesOf(current), func(part *shimchecker.Type) bool {
		return part.Flags()&undefinedFlags != noFlags
	})
}

// patternChecks renders the check of each name of a destructured parameter that asks for one.
func (analyzer *Analyzer) patternChecks(
	edits *fileEdits,
	parameter *shimast.Node,
	functionText string,
) map[*shimast.Node]string {
	names, _ := analyzer.patternNames(parameter.Name(), analyzer.receivedShape(parameter))
	location := analyzer.location(edits.file, parameter)
	checks := map[*shimast.Node]string{}

	for _, bound := range names {
		if isPattern(bound.name) {
			continue
		}

		text := bound.name.Text()

		call := edits.checkCall(bound.declared, text, functionText+" parameter "+text, location)
		if call == "" {
			continue
		}

		if bound.isMissable {
			call = settings.OpenParenthesis + text + " === undefined || " + call + settings.CloseParenthesis
		}

		checks[bound.name] = call
	}

	return checks
}

// bindParameterPattern gives the names of a destructured parameter what the
// checks where the function starts prove about them, and records the
// obligations of the default values.
func (prover *prover) bindParameterPattern(parameter *shimast.Node) {
	declaration := parameter.AsParameterDeclaration()
	declared := prover.analyzer.receivedShape(parameter)
	prover.obligateDefault(declaration.Initializer, declared, parameterStep+declarationName(parameter))

	// The default values follow with the names that they stand in for.
	prover.runPattern(parameter.Name(), func(*shimast.Node) {})

	names, _ := prover.analyzer.patternNames(parameter.Name(), declared)
	for _, bound := range names {
		text := nodeText(prover.file, bound.name)
		prover.obligateDefault(bound.fallback, bound.declared, parameterStep+text)

		if !isPattern(bound.name) {
			prover.assumeBound(bound, text)
		}
	}

	// Nothing checks a name that only an index signature gives.
	for _, name := range boundNames(parameter.Name()) {
		if symbol := prover.symbolOf(name); symbol != nil && !prover.state.has(symbol) {
			prover.bindDestructured(name)
		}
	}

	prover.borrowPattern(parameter.Name(), declared)
}

// borrowPattern records the object behind a destructured parameter as borrowed, where a
// name of the pattern is a part of it under a type that allows more writes: no name stands
// for the object itself.
func (prover *prover) borrowPattern(pattern *shimast.Node, declared *shape) {
	if !prover.exposedByPattern(pattern) {
		return
	}

	text := nodeText(prover.file, pattern)
	name := "parameter " + text
	whole := prover.assumeFresh(declared, text, pattern)

	if identityOf(whole) == nil {
		// A tuple or a union is no object that the prover follows.
		prover.obligateUnknown(declared, place{
			node:      pattern,
			target:    target(name, diagnostic.WhenItReturns, "leaves "+text, equalsText),
			path:      "",
			condition: nil,
			optional:  false,
			written:   false,
		}, text+" (a value the prover does not analyse, of which a getter gives a part under a weaker type)")

		return
	}

	prover.recordBorrowed(name, declared, whole)
	prover.exposeValue(whole)
}

// assumeBound gives a name of a destructured parameter what its check proves.
func (prover *prover) assumeBound(bound patternName, text string) {
	symbol, part := prover.symbolOf(bound.name), prover.analyzer.checkedPart(bound)
	if symbol == nil || part == nil {
		return
	}

	prover.declared[symbol] = part
	assumed := prover.assumeFresh(part, text, bound.name)
	prover.state.set(symbol, assumed)
	prover.escape(text, assumed)
	prover.observeValue(text, assumed)
	prover.recordBorrowed(parameterStep+text, part, assumed)
}

// checkedPart is the declared type of a name in a pattern, or nil when a check of it proves nothing.
func (analyzer *Analyzer) checkedPart(bound patternName) *shape {
	part := bound.declared
	if bound.isMissable {
		part = optionalShape(part)
	}

	if inner, _ := optionalInner(part); analyzer.showsNothing(inner) ||
		inner.kind == shapeScalar && inner.contract.DefinitionError != nil {
		return nil
	}

	return part
}
