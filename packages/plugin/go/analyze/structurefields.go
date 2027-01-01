package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// A parameter such as { tree } gives its function a variable for each named field. A call that writes
// the object in place, as in walk({ tree: child }), makes a new object around a lower part: the object is
// not known to be lower, but what the variable gets is. So these variables are followed as parameters of
// their own, as a termination check follows the parts of a tuple (https://arxiv.org/abs/1306.3833).

// variablesGiven are the parameters of a code and the variables of their patterns.
func variablesGiven(code *shimast.Node) []*shimast.Node {
	return slices.Concat(parametersOf(code), fieldsGiven(code))
}

// fieldsGiven are the variables that a pattern in a parameter gives the value of one field each.
func fieldsGiven(code *shimast.Node) []*shimast.Node {
	var fields []*shimast.Node

	for _, parameter := range parametersOf(code) {
		if parameter.Name().Kind != shimast.KindObjectBindingPattern || parameter.Initializer() != nil {
			continue
		}

		elements := parameter.Name().AsBindingPattern().Elements.Nodes
		fields = append(fields, slices.DeleteFunc(slices.Clone(elements), func(element *shimast.Node) bool {
			return element.Name().Kind != shimast.KindIdentifier || element.Initializer() != nil ||
				element.AsBindingElement().DotDotDotToken != nil
		})...)
	}

	return fields
}

// isRestOfObject reports whether a variable is rest in { tree, ...rest }. It gets a new object, which is no
// list, with fields that are read by their names
// (https://tc39.es/ecma262/#sec-runtime-semantics-restbindinginitialization).
func isRestOfObject(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindBindingElement &&
		declaration.Parent.Kind == shimast.KindObjectBindingPattern &&
		declaration.AsBindingElement().DotDotDotToken != nil
}

// isRestOfList reports whether a variable is rest in [first, ...rest]. It gets a new list with the elements that
// are left (https://tc39.es/ecma262/#sec-runtime-semantics-iteratorbindinginitialization).
func isRestOfList(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindBindingElement &&
		declaration.Parent.Kind == shimast.KindArrayBindingPattern &&
		declaration.AsBindingElement().DotDotDotToken != nil
}

// parameterWith is the parameter in whose pattern a variable stands, or the parameter itself.
func parameterWith(given *shimast.Node) *shimast.Node {
	if given.Kind == shimast.KindBindingElement {
		return given.Parent.Parent
	}

	return given
}

func (found *structures) arcIntoGiven(run graphRun, given *shimast.Node) *partArc {
	if given.Kind == shimast.KindBindingElement {
		return found.arcIntoField(run, given)
	}

	return found.arcInto(run, given)
}

// arcIntoField is arcInto for a variable in the pattern of a parameter.
func (found *structures) arcIntoField(run graphRun, field *shimast.Node) *partArc {
	argument := found.argumentOf(run, parameterWith(field))
	if argument.value == nil {
		return nil
	}

	given := variablesGiven(run.from)
	path := found.stepsFrom(func(symbol *shimast.Symbol) bool {
		return slices.Contains(given, symbol.ValueDeclaration()) && !found.getsOtherValues(symbol)
	}).ofSources(found.fieldOf(argument.value, field))

	if path == nil {
		return nil
	}

	return &partArc{
		run: run, from: path.root.ValueDeclaration(), into: field, names: path.names, isLower: path.isLower,
	}
}

// fieldOf is the value that a variable in a pattern gets when the pattern takes an expression apart, or
// nil.
func (found *structures) fieldOf(object, field *shimast.Node) *handedParts {
	name, isKnown := found.bindingName(field)
	if !isKnown || !found.isPart(found.bindingSymbol(field), name) {
		return nil
	}

	literal := found.literalOf(object)
	if literal == nil {
		return allOf(handedPart{value: object, place: field, name: name, kind: handsField, isCertain: true})
	}

	return found.memberOf(literal, name)
}

// memberOf is the value that a literal gives to a field, or nil when it is not known. The last member with
// the name counts, and one whose name is not known can be it.
func (found *structures) memberOf(literal *shimast.Node, name string) *handedParts {
	for _, property := range slices.Backward(literal.Properties()) {
		written, isNamed := propertyName(property)
		if !isNamed {
			return nil
		}

		if written == name {
			return found.valueOfMember(property)
		}
	}

	return nil
}

// valueOfMember is the value that a literal gives one of its fields, or nil for one with code of its own.
func (found *structures) valueOfMember(property *shimast.Node) *handedParts {
	switch property.Kind {
	case shimast.KindPropertyAssignment, shimast.KindShorthandPropertyAssignment:
		return allOf(found.handedBy(assignedInLiteral(property)))
	default:
		return nil
	}
}

// stepsFrom is a search for the parts of the parameters of a call.
func (found *structures) stepsFrom(isRoot func(symbol *shimast.Symbol) bool) *stepSearch {
	return &stepSearch{
		found: found, home: nil, isRoot: isRoot,
		// A callback that the call graph does not count as a code runs inside of its function.
		passes: found.analyzer.isInlinedForEachCallback, isFilled: false, isInBranch: false,
		isInList: false, isSpread: false, followed: nil,
	}
}

// cycleInGiven is cycleInParameter, also for a variable in the pattern of a parameter.
func (found *structures) cycleInGiven(given *shimast.Node, names []string) *obstacle {
	if given.Kind == shimast.KindBindingElement {
		return found.cycleIn(given.Name(), names, false)
	}

	return found.cycleInParameter(given, names)
}
