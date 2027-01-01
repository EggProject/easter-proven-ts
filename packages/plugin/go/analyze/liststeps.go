package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A traversal ends when the step of its iterator says that it is done
// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-iteratorstep). So a step that
// says so in each of its results gives no element, whatever object gets it.

// endsAtFirstStep reports whether a member of a class or of a literal is a method next that says
// done in every result. A result that is no object throws, which ends the traversal too.
func endsAtFirstStep(member *shimast.Node) bool {
	name, isKnown := propertyName(member)
	if !isKnown || name != nextName {
		return false
	}

	function := member

	switch member.Kind {
	case shimast.KindMethodDeclaration:
	case shimast.KindPropertyAssignment:
		function = skipOuter(member.Initializer())
	default:
		return false
	}

	if !shimast.IsFunctionLike(function) || function.Body() == nil || leavesStack(function) {
		return false
	}

	if body := function.Body(); body.Kind != shimast.KindBlock {
		return saysDone(body)
	}

	return !slices.ContainsFunc(returnedBy(function), func(result *shimast.Node) bool { return !saysDone(result) })
}

// saysDone reports whether an expression is a literal in which done is written once, as true.
func saysDone(result *shimast.Node) bool {
	result = skipOuter(result)
	if result.Kind != shimast.KindObjectLiteralExpression {
		return false
	}

	said := settings.EmptyLength

	for _, property := range result.Properties() {
		name, isKnown := propertyName(property)

		switch {
		case !isKnown || name == ancestorMember:
			return false
		case name != doneMember:
		case property.Kind != shimast.KindPropertyAssignment ||
			skipOuter(property.Initializer()).Kind != shimast.KindTrueKeyword:
			return false
		default:
			said++
		}
	}

	return said == singleMember
}

// withoutEndedStep leaves out next when the objects are literals whose steps say done at once.
func withoutEndedStep(names []string, objects []*shimast.Node) []string {
	if names == nil || slices.ContainsFunc(objects, func(object *shimast.Node) bool {
		return !hasOnlyEndedSteps(object)
	}) {
		return names
	}

	return slices.DeleteFunc(names, func(name string) bool { return name == nextName })
}

// hasOnlyEndedSteps reports whether an object is a literal in which every next ends at once.
func hasOnlyEndedSteps(object *shimast.Node) bool {
	object = skipOuter(object)

	return object.Kind == shimast.KindObjectLiteralExpression &&
		!slices.ContainsFunc(object.Properties(), func(property *shimast.Node) bool {
			name, isKnown := propertyName(property)

			return (!isKnown || name == nextName) && !endsAtFirstStep(property)
		})
}

// inheritsOwnStep reports whether an object gets Iterator.prototype and has a step of its own
// that ends at once: the iterator of this prototype gives the object itself
// (https://tc39.es/ecma262/multipage/control-abstraction-objects.html#sec-%iteratorprototype%-%symbol.iterator%).
func (analyzer *Analyzer) inheritsOwnStep(object, prototype *shimast.Node) bool {
	if !accessedNameIs(prototype, prototypeMember) {
		return false
	}

	owner := skipOuter(skipOuter(prototype).Expression())
	symbol := analyzer.namedVariable(object)

	if owner.Kind != shimast.KindIdentifier || owner.Text() != iteratorClass || !analyzer.isGlobalLibrary(owner) ||
		symbol == nil || !analyzer.holdsNewValue(symbol) {
		return false
	}

	made := skipOuter(symbol.ValueDeclaration().Initializer())

	return hasOnlyEndedSteps(made) && slices.ContainsFunc(made.Properties(), endsAtFirstStep)
}
