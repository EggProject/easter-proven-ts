package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// name follows every value that a variable can have.
func (search *valueSearch) name(identifier *shimast.Node) {
	symbol := search.found.namedBy(identifier)
	if symbol != nil && symbol.Name() == undefinedText && search.found.analyzer.isPrimitive(identifier) {
		return
	}

	if !isDeclaredOnce(symbol) {
		search.fail(identifier, unknownValueMade)

		return
	}

	search.values(identifier, symbol)
}

// values follows the values of a variable and asks who else has them. The first obstacle is the
// reason that the message names. For a variable of a module it is who can reach it, and for one of
// a function what the function itself does with the value.
func (search *valueSearch) values(identifier *shimast.Node, symbol *shimast.Symbol) {
	isLocal := outerFunction(symbol.ValueDeclaration()) != nil
	if isLocal {
		search.firstUse(identifier, symbol)
	}

	if search.failed == nil && search.changesOutside(identifier, symbol) {
		search.fail(identifier, changedOutside)
	}

	if !isLocal && search.failed == nil {
		search.firstUse(identifier, symbol)
	}
}

// firstUse follows the values of a variable where the search meets it for the first time.
func (search *valueSearch) firstUse(identifier *shimast.Node, symbol *shimast.Symbol) {
	declaration := symbol.ValueDeclaration()
	if search.seen[declaration] {
		return
	}

	search.seen[declaration] = true

	if search.declared(identifier, declaration) {
		search.valuesOf(symbol, declaration)
	} else {
		search.fail(identifier, unknownValueMade)
	}
}

// isDeclaredOnce reports whether a symbol is known and has one declaration alone.
func isDeclaredOnce(symbol *shimast.Symbol) bool {
	return symbol != nil && symbol.ValueDeclaration() != nil && len(symbol.Declarations()) == singleDeclaration
}

// valuesOf follows every value that a variable gets, and the lists in it.
func (search *valueSearch) valuesOf(symbol *shimast.Symbol, declaration *shimast.Node) {
	search.assignments(symbol)

	if search.found.analyzer.mayHoldList(search.found.analyzer.checker.GetTypeAtLocation(declaration.Name())) {
		search.list(symbol, declaration)
	}
}

// namedBy is the variable of a name, also of the name of a parameter that declares a field.
func (found *structures) namedBy(identifier *shimast.Node) *shimast.Symbol {
	if identifier.Parent.Kind == shimast.KindParameter && identifier.Parent.Name() == identifier {
		return identifier.Parent.Symbol()
	}

	return found.analyzer.valueSymbol(identifier)
}

// declared follows the value that a variable gets where it is declared. It reports false
// for a name that is no variable.
func (search *valueSearch) declared(identifier, declaration *shimast.Node) bool {
	switch declaration.Kind {
	case shimast.KindVariableDeclaration:
		search.variable(identifier, declaration)
	case shimast.KindBindingElement:
		search.binding(identifier, declaration)
	case shimast.KindParameter:
		search.parameter(identifier, declaration)
	default:
		return false
	}

	return true
}

// variable follows the first value of a variable.
func (search *valueSearch) variable(place, declaration *shimast.Node) {
	loop := declaration.Parent.Parent

	switch {
	case !search.found.analyzer.isProjectFile(sourceFileOf(declaration)) || getsHiddenValue(declaration):
		search.fail(place, unknownValueMade)
	case declaration.Initializer() != nil:
		search.value(declaration.Initializer())
	case loop.Kind == shimast.KindForOfStatement && loop.Initializer() == declaration.Parent:
		search.elementsOf(loop.Expression())
	default:
		// A variable without a value has undefined, and for...in gives a text.
	}
}

// getsHiddenValue reports whether a variable is the one of a catch clause, or has its value
// from code that the program does not show, as one behind declare does.
func getsHiddenValue(declaration *shimast.Node) bool {
	if declaration.Parent.Kind == shimast.KindCatchClause {
		return true
	}

	for outer := declaration; outer != nil; outer = outer.Parent {
		if outer.ModifierFlags()&shimast.ModifierFlagsAmbient != noFlags {
			return true
		}
	}

	return false
}

func (search *valueSearch) elementsOf(list *shimast.Node) {
	if !search.found.isPlainArray(list) {
		search.fail(list, unknownListValues)

		return
	}

	search.value(list)
}

// binding follows a variable that a pattern reads from a value.
func (search *valueSearch) binding(place, element *shimast.Node) {
	binding := element.AsBindingElement()
	if binding.Initializer != nil {
		search.value(binding.Initializer)
	}

	source := element.Parent.Parent

	switch {
	case source.Kind != shimast.KindVariableDeclaration || source.Initializer() == nil:
		search.fail(place, unknownValueMade)
	case element.Parent.Kind == shimast.KindArrayBindingPattern:
		search.elementsOf(source.Initializer())
	case binding.DotDotDotToken != nil:
		search.value(source.Initializer())
	default:
		search.boundField(place, element, source.Initializer())
	}
}

// boundField follows the field that a pattern reads from an object.
func (search *valueSearch) boundField(place, element, object *shimast.Node) {
	name, isKnown := search.found.bindingName(element)
	if !isKnown || !search.found.isPart(search.found.bindingSymbol(element), name) {
		search.fail(place, unknownValueMade)

		return
	}

	search.field(place, object, name)
}

// parameter asks every caller for a value without a cycle.
func (search *valueSearch) parameter(place, declaration *shimast.Node) {
	parameter := declaration.AsParameterDeclaration()
	if parameter.DotDotDotToken != nil || declaration.Name().Kind != shimast.KindIdentifier ||
		mentionsArguments(declaration.Parent) {
		search.fail(place, unknownValueMade)

		return
	}

	search.asked = append(search.asked, declaration)
}

// assignments follows the values that a variable gets later.
func (search *valueSearch) assignments(symbol *shimast.Symbol) {
	for _, mention := range search.placesOf(symbol) {
		if isWriteTarget(mention) {
			search.assigned(mention)
		}
	}
}

// assigned follows the value that a place gives a variable.
func (search *valueSearch) assigned(target *shimast.Node) {
	if value, _ := writtenValue(target); value != nil {
		search.value(value)
	} else {
		search.fail(target, unknownValueMade)
	}
}

// placesOf are the places that name a variable, without its declaration.
func (search *valueSearch) placesOf(symbol *shimast.Symbol) []*shimast.Node {
	places, isKnown := search.found.analyzer.placesNaming(symbol)
	if !isKnown {
		search.fail(symbol.ValueDeclaration(), unknownValueMade)
	}

	return usesAmong(places)
}

// usesAmong are those of the places which name a variable that do not declare it.
func usesAmong(places []*shimast.Node) []*shimast.Node {
	return slices.DeleteFunc(places, func(place *shimast.Node) bool {
		return place.Parent.Name() == place && place.Parent.Kind != shimast.KindShorthandPropertyAssignment
	})
}

// list follows the values that a list gets after it was made. It may get them only until
// something else holds it: then it is as if the list was made with them.
func (search *valueSearch) list(symbol *shimast.Symbol, declaration *shimast.Node) {
	uses := search.usesOf(symbol, declaration)

	if stopped := search.found.changesList(symbol, uses.others, false, search.names); stopped != nil {
		search.fail(stopped.node, stopped.reason)

		return
	}

	for _, growth := range uses.growth {
		if !uses.isBeforeOthers(growth) {
			search.fail(growth, changedAfterUse)

			return
		}

		search.givenBy(growth)
	}
}

// listUses are the uses of a variable that holds a list.
type listUses struct {
	symbol      *shimast.Symbol
	declaration *shimast.Node
	// growth are the calls and assignments that put values into the list.
	growth []*shimast.Node
	// others are all other uses, and places those of them that give the list to something else.
	others, places []*shimast.Node
	// isFixed says that nothing else can hold the list before the first of the places runs.
	isFixed bool
}

// usesOf sorts the uses of a variable that holds a list.
func (search *valueSearch) usesOf(symbol *shimast.Symbol, declaration *shimast.Node) *listUses {
	analyzer := search.found.analyzer
	uses := &listUses{
		symbol: symbol, declaration: declaration, growth: nil, places: nil, others: nil,
		// The list of a parameter belongs to the caller. A variable of var is the same one in
		// every round of a loop.
		isFixed: declaration.Kind == shimast.KindVariableDeclaration && isBlockScoped(declaration) &&
			!analyzer.isAssignedAnywhere(symbol),
	}

	for _, mention := range search.placesOf(symbol) {
		if growth := search.found.growthBy(mention); growth != nil {
			uses.growth = append(uses.growth, growth)
		} else if !isWriteTarget(mention) {
			uses.others = append(uses.others, mention)
		}
	}

	uses.places = slices.DeleteFunc(slices.Clone(uses.others), search.found.onlyLooksAt)

	return uses
}

// isBeforeOthers reports whether a list gets something only while nothing else holds it.
func (uses *listUses) isBeforeOthers(growth *shimast.Node) bool {
	if len(uses.places) == settings.EmptyLength && uses.declaration.Kind != shimast.KindParameter {
		return true
	}

	home := outerFunction(uses.declaration)

	return uses.isFixed && outerFunction(growth) == home &&
		!slices.ContainsFunc(uses.places, func(place *shimast.Node) bool {
			return sourceFileOf(place) != sourceFileOf(growth) || growth.End() > place.Pos() ||
				outerFunction(place) != home || !isMadeInEveryRound(uses.declaration, place)
		})
}

// growthBy is the call or the assignment that puts values into a list, for the name of
// the list in front of it, or nil.
func (found *structures) growthBy(mention *shimast.Node) *shimast.Node {
	access := withOuter(mention).Parent
	if !isMemberRead(access) || skipOuter(access.Expression()) != mention {
		return nil
	}

	call := callOf(access)

	switch {
	case access.Kind == shimast.KindElementAccessExpression && isWriteTarget(access) && !found.writesPrimitive(access):
		return withOuter(access).Parent
	case access.Kind == shimast.KindPropertyAccessExpression && call != nil &&
		slices.Contains(growingListMethods(), access.Name().Text()):
		return call
	default:
		return nil
	}
}

// isMadeInEveryRound reports whether every loop around a place makes the variable again in
// each of its rounds: then what stands in front of the place never runs behind it for the
// same value.
func isMadeInEveryRound(declaration, place *shimast.Node) bool {
	for outer := place.Parent; outer != nil && !shimast.IsFunctionLike(outer); outer = outer.Parent {
		if isLoop(outer) && !isInside(declaration, outer.Statement()) {
			return false
		}
	}

	return true
}

// givenBy follows the values that a method or an assignment puts into a list.
func (search *valueSearch) givenBy(growth *shimast.Node) {
	if growth.Kind == shimast.KindBinaryExpression {
		search.assigned(growth.AsBinaryExpression().Left)

		return
	}

	if growth.Kind != shimast.KindCallExpression {
		search.fail(growth, unknownListValues)

		return
	}

	for _, argument := range valuesGiven(growth) {
		search.element(argument)
	}
}
