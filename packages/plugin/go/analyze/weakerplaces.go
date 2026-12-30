package analyze

import shimast "github.com/microsoft/typescript-go/shim/ast"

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
			reader.weakened(declared, reader.analyzer.madeShape(operand), operand)
		}
	}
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

	if group := reader.groupOf(value); group != nil {
		group.root().asserted = true
	}
}

// argumentsGoUnder is goesUnder for the arguments of a call that its result or something
// else can hold afterwards.
func (reader *groupReader) argumentsGoUnder(call *groupCall, declaration *shimast.Node, effects *functionEffects) {
	parameters := argumentParameters(declaration)

	for index, argument := range call.arguments {
		if isSpread(argument) {
			return
		}

		position := index + call.skipped
		if effect := effects.at(position); effect.returned || effect.kept != nil {
			reader.argumentGoesUnder(parameterAt(parameters, position), argument)
		}
	}
}

func (reader *groupReader) argumentGoesUnder(parameter, argument *shimast.Node) {
	if parameter != nil && parameter.Type() != nil && !reader.analyzer.isOpen(parameter.Type()) {
		reader.placedAs(reader.analyzer.argumentShape(parameter), argument)
	}
}

// givenByAccessor handles an object that is read through an accessor that gives a part of
// it under a type that allows a write that the type of the part does not.
func (prover *prover) givenByAccessor(object value, disturbed disturbance) {
	if disturbed.receiver.returned && disturbed.receiver.asserted {
		prover.exposeValue(object)
	}
}

// givenByPattern is givenByAccessor for the accessors that a pattern reads.
func (prover *prover) givenByPattern(object value, pattern *shimast.Node) {
	for _, member := range prover.analyzer.patternMembers(pattern) {
		prover.givenByAccessor(object, prover.analyzer.effectsBehind(member).disturbed)
	}
}
