package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// goesUnder handles a value that gets a place with a type annotation. A place that allows a
// write that the type of the value does not, such as a result { price: number } that is an
// object { price: PositiveNumber }, gives the value another type as an assertion does: the
// type of the call alone does not show the caller which object it is.
func (reader *groupReader) goesUnder(annotation, value *shimast.Node) {
	if annotation == nil || value == nil || reader.analyzer.isOpen(annotation) {
		return
	}

	reader.placedAs(reader.analyzer.shapeOf(annotation), value)
}

// assignedUnder is goesUnder for an assignment to a name or a member.
func (reader *groupReader) assignedUnder(target, value *shimast.Node) {
	if declared := reader.analyzer.writtenType(target); declared != nil {
		reader.placedAs(declared, value)
	}
}

// defaultUnder is goesUnder for the default value of a name in a pattern.
func (reader *groupReader) defaultUnder(declared *shape, value *shimast.Node) {
	if declared != nil {
		reader.placedAs(declared, value)
	}
}

// placedAs is goesUnder for the type of the place. A literal is a new object, so only the
// objects that it holds count.
func (reader *groupReader) placedAs(declared *shape, value *shimast.Node) {
	declared, _ = optionalInner(declared)

	for _, operand := range eitherOperand(value) {
		switch operand.Kind {
		case shimast.KindObjectLiteralExpression:
			reader.placedFields(declared, operand)
		case shimast.KindArrayLiteralExpression:
			reader.placedElements(declared, operand)
		default:
			if source := reader.analyzer.madeShape(operand); source != nil {
				reader.weakened(declared, source, operand)
			} else if reader.analyzer.loosensGiven(declared, operand) {
				reader.markAsserted(operand)
			}
		}
	}
}

// loosensGiven is weakened for what a generic function of the project gives, also through a
// constant. Its type parameter shows no condition, so what the call gets is compared: that of
// same(shop.best) can be shop.best.
func (analyzer *Analyzer) loosensGiven(declared *shape, given *shimast.Node) bool {
	call := analyzer.genericCallOf(given)
	if call == nil || declared.kind == shapeAnything || holdsNoObject(declared) {
		return false
	}

	if analyzer.hasConditions(declared) {
		return analyzer.loosensSame(declared, analyzer.projectCallee(call), call.Arguments())
	}

	return slices.ContainsFunc(givenTo(call), func(source *shimast.Node) bool {
		made := analyzer.madeShape(source)

		return made != nil && analyzer.hasConditions(made)
	})
}

// genericCallOf is the call of a function of the project whose result names a type parameter,
// when an expression is one or a constant that holds one, or nil.
func (analyzer *Analyzer) genericCallOf(given *shimast.Node) *shimast.Node {
	if given.Kind == shimast.KindIdentifier {
		given = constantInitializer(analyzer.valueSymbol(given))
	}

	if given == nil || skipOuter(given).Kind != shimast.KindCallExpression {
		return nil
	}

	call := skipOuter(given)
	if declaration := analyzer.projectCallee(call); declaration != nil {
		if returned := analyzer.returnedType(declaration); returned != nil && analyzer.isOpen(returned) {
			return call
		}
	}

	return nil
}

// givenTo are the expressions whose parts a call can give: its arguments and the object of the
// method.
func givenTo(call *shimast.Node) []*shimast.Node {
	var sources []*shimast.Node
	if callee := calleeOf(call); isMemberAccess(callee) {
		sources = append(sources, callee.Expression())
	}

	for _, argument := range call.Arguments() {
		sources = append(sources, spreadOr(argument))
	}

	return sources
}

// loosensSame is loosensGiven for a place with some of the conditions: only an argument whose
// type is that of the result can be compared with it.
func (analyzer *Analyzer) loosensSame(declared *shape, declaration *shimast.Node, arguments []*shimast.Node) bool {
	returned := ownTypeParameter(analyzer, declaration, analyzer.returnedType(declaration))
	if returned == nil || slices.ContainsFunc(arguments, isSpread) {
		return false
	}

	for position, parameter := range argumentParameters(declaration) {
		if position < len(arguments) && ownTypeParameter(analyzer, declaration, parameter.Type()) == returned &&
			analyzer.losesConditions(declared, analyzer.madeShape(arguments[position])) {
			return true
		}
	}

	return false
}

func (analyzer *Analyzer) losesConditions(declared, source *shape) bool {
	return source != nil && !analyzer.preserves(declared, source)
}

func (reader *groupReader) placedFields(declared *shape, literal *shimast.Node) {
	for _, property := range literal.Properties() {
		if property.Kind == shimast.KindSpreadAssignment {
			reader.placedCopy(declared, property.Expression())
		} else if place := reader.analyzer.filledPlace(declared, property); place != nil {
			reader.placedProperty(place, property)
		}
	}
}

// filledPlace is the type of the field that a property of a literal fills, or nil.
func (analyzer *Analyzer) filledPlace(declared *shape, property *shimast.Node) *shape {
	name, named := analyzer.propertyName(property.Name())
	if !named {
		return nil
	}

	if place, found := declared.field(name); found {
		return place.shape
	}

	return nil
}

func (reader *groupReader) placedProperty(declared *shape, property *shimast.Node) {
	switch property.Kind {
	case shimast.KindPropertyAssignment:
		reader.placedAs(declared, property.Initializer())
	case shimast.KindShorthandPropertyAssignment:
		symbol := reader.analyzer.checker.GetShorthandAssignmentValueSymbol(property)
		source := reader.analyzer.shownOf(reader.analyzer.bindingType(symbol), reader.analyzer.madeVariable(symbol))
		reader.weakened(declared, source, property.Name())
	default:
	}
}

// placedCopy handles an object that is copied into a literal: both hold the objects in its
// fields.
func (reader *groupReader) placedCopy(declared *shape, copied *shimast.Node) {
	source := reader.analyzer.madeShape(copied)
	if source == nil {
		return
	}

	for _, inner := range source.fields {
		if place, found := declared.field(inner.name); found && inner.shape != nil && !holdsNoObject(inner.shape) {
			reader.weakened(place.shape, inner.shape, copied)
		}
	}
}

func (reader *groupReader) placedElements(declared *shape, literal *shimast.Node) {
	element := reader.analyzer.elementType(declared)
	if element == nil {
		return
	}

	for _, member := range literal.Elements() {
		if isSpread(member) {
			reader.weakened(element, reader.analyzer.elementType(reader.analyzer.madeShape(member.Expression())),
				member.Expression())
		} else {
			reader.placedAs(element, member)
		}
	}
}

// weakened records that a value of one type gets a place of another one that does not keep
// its conditions.
func (reader *groupReader) weakened(declared, source *shape, value *shimast.Node) {
	if declared == nil || source == nil || declared.kind == shapeAnything {
		return
	}

	source, _ = optionalInner(source)
	if holdsNoObject(source) || reader.analyzer.preserves(declared, source) {
		return
	}

	reader.markAsserted(value)
}

func (reader *groupReader) markAsserted(value *shimast.Node) {
	if group := reader.groupOf(value); group != nil {
		group.root().asserted = true
	}
}

// argumentsGoUnder is goesUnder for the arguments of a call that its result or something
// else can hold afterwards. A spread one can go to every parameter from its position on, and
// so can what follows it.
func (reader *groupReader) argumentsGoUnder(call *groupCall, declaration *shimast.Node, effects *functionEffects) {
	parameters := argumentParameters(declaration)

	placed := slices.IndexFunc(call.arguments, isSpread)
	if placed == notFound {
		placed = len(call.arguments)
	} else if effect := effects.onAnyArgument(); effect.returned || effect.kept != nil {
		reader.spreadGoesUnder(parameters, call.arguments[placed:], placed+call.skipped)
	}

	for index, argument := range call.arguments[:placed] {
		position := index + call.skipped
		if effect := effects.at(position); effect.returned || effect.kept != nil {
			reader.argumentGoesUnder(parameterAt(parameters, position), argument)
		}
	}
}

// spreadGoesUnder is argumentsGoUnder for a spread argument and those behind it, which get
// each of the parameters from a position on.
func (reader *groupReader) spreadGoesUnder(parameters, arguments []*shimast.Node, position int) {
	if parameterAt(parameters, position) == nil {
		return
	}

	for _, argument := range arguments {
		reader.argumentGoesUnderAny(parameters[min(position, len(parameters)-singleArgument):], argument)
	}
}

func (reader *groupReader) argumentGoesUnder(parameter, argument *shimast.Node) {
	if parameter != nil && parameter.Type() != nil && !reader.analyzer.isOpen(parameter.Type()) {
		reader.placedAs(reader.analyzer.argumentShape(parameter), argument)
	}
}

// argumentGoesUnderAny is argumentGoesUnder where the argument can go to each of the
// parameters. One that takes no object gets none.
func (reader *groupReader) argumentGoesUnderAny(parameters []*shimast.Node, argument *shimast.Node) {
	for _, parameter := range parameters {
		if parameter.Type() == nil || reader.analyzer.isOpen(parameter.Type()) {
			continue
		}

		declared := reader.analyzer.argumentShape(parameter)

		switch {
		case holdsNoObject(declared):
		case isSpread(argument):
			reader.weakened(declared, reader.analyzer.elementType(reader.analyzer.madeShape(argument.Expression())),
				argument.Expression())
		default:
			reader.placedAs(declared, argument)
		}
	}
}

// givenByAccessor handles an object that is read through an accessor that gives a part of
// it under a type that allows a write that the type of the part does not.
func (prover *prover) givenByAccessor(object value, access *shimast.Node) {
	if exposesPart(prover.analyzer.disturbedByMember(access)) && !prover.analyzer.onlyLooksInto(access) {
		prover.exposeValue(object)
	}
}

// exposesPart reports whether an accessor gives a part of its object under another type.
func exposesPart(disturbed disturbance) bool {
	return disturbed.receiver.returned && disturbed.receiver.asserted
}

// givenByPattern is givenByAccessor for the accessors that a pattern reads.
func (prover *prover) givenByPattern(object value, pattern *shimast.Node) {
	if prover.exposedByPattern(pattern) {
		prover.exposeValue(object)
	}
}

func (prover *prover) exposedByPattern(pattern *shimast.Node) bool {
	return slices.ContainsFunc(prover.analyzer.patternMembers(pattern), func(member memberFunction) bool {
		return exposesPart(prover.analyzer.effectsBehind(member).disturbed)
	}) && !prover.analyzer.onlyLooksThrough(pattern)
}
