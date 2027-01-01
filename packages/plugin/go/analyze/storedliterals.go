package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Each part of an object or an array literal is stored on its own, so it is compared with what the place
// of the literal asks of that part.

func (comparison *functionComparison) storedProperties(
	declared *shape, literal *shimast.Node, report func(gap string, reached *shape),
) {
	analyzer := comparison.analyzer
	declared = analyzer.chosenMembers(analyzer.structureOf(declared), literal)

	for _, property := range literal.Properties() {
		if isSpreadProperty(property) {
			comparison.stored(analyzer.spreadPart(declared, property), property.Expression(), report)

			continue
		}

		for _, asked := range analyzer.askedUnder(declared, property) {
			comparison.storedProperty(asked, property, report)
		}
	}
}

// chosenMembers is a union without the members that an object literal cannot be: { kind: "b" } is no
// { kind: "a" }.
func (analyzer *Analyzer) chosenMembers(declared *shape, literal *shimast.Node) *shape {
	if declared.kind != shapeUnion {
		return declared
	}

	written := analyzer.writtenLiterals(literal)

	members := slices.DeleteFunc(flattened(declared), func(member *shape) bool {
		return slices.ContainsFunc(written, func(given *field) bool {
			return slices.ContainsFunc(fieldsUnder(member, given.name), func(asked *shape) bool {
				return !canBeOneOf(given.shape, flattened(asked))
			})
		})
	})
	if len(members) == settings.EmptyLength {
		return declared
	}

	return newShape(shapeUnion, declared.name, members...)
}

func canBeOneOf(given *shape, members []*shape) bool {
	return slices.ContainsFunc(members, func(member *shape) bool { return canStandFor(given, member) })
}

// writtenLiterals are the members of an object literal whose value is a text, a number or a boolean
// that stands there. What stands before a spread or a name that is not known can be written over.
func (analyzer *Analyzer) writtenLiterals(literal *shimast.Node) []*field {
	var written []*field

	for _, property := range slices.Backward(literal.Properties()) {
		if isSpreadProperty(property) {
			break
		}

		name, named := analyzer.propertyName(property.Name())
		if !named {
			break
		}

		if given := writtenLiteral(property); given != nil {
			written = append(written, &field{
				shape: given, name: name, optional: false, readonly: false, private: false, numeric: false,
				method: false, computed: false, inferred: false,
			})
		}
	}

	return written
}

// writtenLiteral is the type of the text, the number or the boolean that a property is written with,
// or nil.
func writtenLiteral(property *shimast.Node) *shape {
	var given *shimast.Node

	switch property.Kind {
	case shimast.KindPropertyAssignment:
		given = skipOuter(property.Initializer())
	case shimast.KindJsxAttribute:
		given = attributeExpression(property)
	default:
	}

	if given == nil {
		return nil
	}

	switch given.Kind {
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral:
		return literalShape(javaScriptString(given.Text()))
	case shimast.KindNumericLiteral:
		return numberLiteralShape(given.Text(), "")
	case shimast.KindTrueKeyword:
		return literalShape(settings.TrueText)
	case shimast.KindFalseKeyword:
		return literalShape(settings.FalseText)
	default:
		return nil
	}
}

// askedUnder are the types that a type asks of the value of a property of a literal: that of the field
// under its name, or those of the index signatures that the name can belong to. A name that is not
// known can be each of them.
func (analyzer *Analyzer) askedUnder(declared *shape, property *shimast.Node) []*shape {
	var found []*shape

	name, named := analyzer.propertyName(property.Name())
	for _, part := range partsOfIntersections(flattened(declared)) {
		if named {
			found = append(found, part.askedUnderName(name)...)
		} else {
			found = append(found, shapesOfEach(part.fields, shapeOfField)...)
			found = append(found, part.valuesOf(nil)...)
		}
	}

	return found
}

func shapeOfField(asked *field) *shape { return asked.shape }

// askedUnderName is askedUnder for a type that is no union and no intersection, and a name.
func (current *shape) askedUnderName(name string) []*shape {
	if asked, exists := current.field(name); exists {
		return []*shape{asked.shape}
	}

	return current.valuesOf(nameSet{name: true})
}

// spreadPart is a type with the members that a spread object gives. The literal writes the others
// itself, and a member that it writes after the spread takes the place of the one of the object.
func (analyzer *Analyzer) spreadPart(declared *shape, spread *shimast.Node) *shape {
	return analyzer.givenPart(declared, spread.Expression(), func(asked string) bool {
		return analyzer.isWrittenAfter(spread, asked)
	})
}

// givenPart is a type with the members that are copied from an object and not replaced.
func (analyzer *Analyzer) givenPart(
	declared *shape, copied *shimast.Node, isReplaced func(asked string) bool,
) *shape {
	shown := analyzer.checker.GetTypeAtLocation(copied)
	if shown.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags {
		return declared
	}

	declared = analyzer.structureOf(declared)
	part := *declared
	part.fields = optionalFields(declared.fields, func(asked string) bool {
		return !isReplaced(asked) && analyzer.canHold(shown, asked)
	})

	if declared.kind == shapeUnion || declared.kind == shapeIntersection {
		part.members = shapesOfEach(declared.members, func(member *shape) *shape {
			return analyzer.givenPart(member, copied, isReplaced)
		})
	}

	return &part
}

// optionalFields are copies of the fields whose names fit, each of which an object can lack.
func optionalFields(fields []*field, fits func(name string) bool) []*field {
	var found []*field

	for _, asked := range fields {
		if fits(asked.name) {
			given := *asked
			given.optional = true
			found = append(found, &given)
		}
	}

	return found
}

// canHold reports whether an object has a member. It can be one of several types, or none as in
// flag && object, and each can give some members.
func (analyzer *Analyzer) canHold(shown *shimchecker.Type, name string) bool {
	return slices.ContainsFunc(typeParts(shown), func(one *shimchecker.Type) bool {
		return analyzer.checker.GetPropertyOfType(one, name) != nil
	})
}

// isWrittenAfter reports whether an object literal writes a member after a spread.
func (analyzer *Analyzer) isWrittenAfter(spread *shimast.Node, asked string) bool {
	return slices.ContainsFunc(spread.Parent.Properties(), func(property *shimast.Node) bool {
		if isSpreadProperty(property) || property.Pos() < spread.Pos() {
			return false
		}

		name, named := analyzer.propertyName(property.Name())

		return named && name == asked
	})
}

// isSpreadProperty reports whether a part of an object literal or of an element is ...object.
func isSpreadProperty(property *shimast.Node) bool {
	return property.Kind == shimast.KindSpreadAssignment || property.Kind == shimast.KindJsxSpreadAttribute
}

func (comparison *functionComparison) storedProperty(
	asked *shape, property *shimast.Node, report func(gap string, reached *shape),
) {
	switch property.Kind {
	case shimast.KindPropertyAssignment:
		comparison.stored(asked, property.Initializer(), report)
	case shimast.KindShorthandPropertyAssignment:
		comparison.stored(asked, property.Name(), report)
	case shimast.KindJsxAttribute:
		if value := attributeExpression(property); value != nil {
			comparison.stored(asked, value, report)
		}
	case shimast.KindMethodDeclaration:
		comparison.storedMember(asked, comparison.analyzer.signatureShape(property, property), report)
	case shimast.KindGetAccessor:
		// One without a type of its result is an error of its own.
		if property.Type() != nil {
			comparison.storedMember(asked, comparison.analyzer.shapeOf(property.Type()), report)
		}
	default:
	}
}

// storedMember is storedProperty for a member whose type is written in the literal.
func (comparison *functionComparison) storedMember(asked, given *shape, report func(gap string, reached *shape)) {
	if gap := comparison.functionGap(given, asked); gap != "" {
		report(gap, asked)
	}
}

func (comparison *functionComparison) storedElements(
	declared *shape, literal *shimast.Node, report func(gap string, reached *shape),
) {
	position := settings.EmptyLength

	for _, element := range literal.Elements() {
		if element.Kind == shimast.KindSpreadElement {
			position += comparison.storedList(declared, element.Expression(), position, report)

			continue
		}

		for _, asked := range elementsAt(declared, position) {
			comparison.stored(asked, element, report)
		}

		position++
	}
}

// storedList is storedElements for the elements that a spread list gives from a position on, and says
// how many these are.
func (comparison *functionComparison) storedList(
	declared *shape, list *shimast.Node, position int, report func(gap string, reached *shape),
) int {
	length, known := comparison.analyzer.lengthOfTuple(list)
	if known {
		declared = listFrom(declared, position, length)
	}

	comparison.stored(declared, list, report)

	return length
}

// listFrom is a type in which each tuple has only the elements from a position on that a spread list
// of a length gives.
func listFrom(declared *shape, position, length int) *shape {
	lists := shapesOfEach(flattened(declared), func(member *shape) *shape {
		if member.kind != shapeTuple || position+length > len(member.members) {
			return member
		}

		return newShape(shapeTuple, member.name, member.members[position:position+length]...)
	})

	if declared.kind != shapeUnion {
		return lists[settings.FirstElement]
	}

	return newShape(shapeUnion, declared.name, lists...)
}
