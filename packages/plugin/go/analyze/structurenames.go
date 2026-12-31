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

	if made := search.found.madeSet(symbol); made != nil {
		search.set(symbol, made)
	} else if search.declared(identifier, declaration) {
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

	if !isRestOfObject(declaration) &&
		search.found.analyzer.mayHoldList(search.found.analyzer.checker.GetTypeAtLocation(declaration.Name())) {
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
func (search *valueSearch) declared(place, declaration *shimast.Node) bool {
	switch {
	case declaration.Kind == shimast.KindParameter:
		search.parameter(place, declaration)
	case !isDeclaration(declaration):
		return false
	case declaration.Kind == shimast.KindVariableDeclaration &&
		(!search.found.analyzer.isProjectFile(sourceFileOf(declaration)) || getsHiddenValue(declaration)):
		search.fail(place, unknownValueMade)
	default:
		search.from(place, search.found.handedOfDeclaration(declaration))
	}

	return true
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

// parameter asks every caller for a value without a cycle. The first parameter of the callback of
// reduce has the start value or an earlier result.
func (search *valueSearch) parameter(place, declaration *shimast.Node) {
	function := declaration.Parent

	switch given := search.found.callbackCall(withOuter(function).Parent); {
	case mentionsArguments(function):
		search.fail(place, unknownValueMade)
	case given != nil && given.position == settings.SecondArgument && skipOuter(given.callback) == function &&
		declaration == function.Parameters()[settings.FirstArgument]:
		search.value(withOuter(function).Parent)
	default:
		search.asked = append(search.asked, declaration)
	}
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
	if shared := search.found.heldByVariables(symbol); shared != nil {
		search.givenByAll(shared.growths)

		return
	}

	uses := search.usesOf(symbol, declaration)

	if stopped := search.found.closesCycle(symbol, uses.others, search.names); stopped != nil {
		search.fail(stopped.node, stopped.reason)

		return
	}

	for _, growth := range uses.growth {
		if !search.found.putsOnlyNew(growth, search.names) && !uses.isBeforeOthers(growth) &&
			!search.found.putsOnlyLower(growth, search.names) {
			search.fail(growth, changedAfterUse)

			return
		}
	}

	search.givenByAll(uses.growth)
}

func (search *valueSearch) givenByAll(growths []*shimast.Node) {
	for _, growth := range growths {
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
		// A variable of var is the same one in every round of a loop.
		isFixed: !analyzer.isAssignedAnywhere(symbol) &&
			(declaration.Kind == shimast.KindVariableDeclaration && isBlockVariable(declaration) ||
				search.found.isGivenAlone(declaration)),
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
	if len(uses.places) == settings.EmptyLength &&
		(uses.declaration.Kind != shimast.KindParameter || uses.isFixed) {
		return true
	}

	home := outerFunction(uses.declaration)

	return uses.isFixed && outerFunction(growth) == home &&
		!slices.ContainsFunc(uses.places, func(place *shimast.Node) bool {
			return sourceFileOf(place) != sourceFileOf(growth) || outerFunction(place) != home ||
				!isReturned(place, home) &&
					(growth.End() > place.Pos() || !isMadeInEveryRound(uses.declaration, place))
		})
}

// isGivenAlone reports whether every call of a function gives a parameter a new list that nothing else
// holds. The parameter is then as a variable that is declared with this list.
func (found *structures) isGivenAlone(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindParameter && declaration.Initializer() == nil &&
		declaration.AsParameterDeclaration().DotDotDotToken == nil && !found.isVisible(declaration.Parent) &&
		!slices.ContainsFunc(found.edges.callersOf(codeWith(declaration)), func(run graphRun) bool {
			argument := found.argumentOf(run, declaration)

			return !run.direct || argument.value == nil || !found.analyzer.makesValue(argument.value)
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
	case onlyGrows(access, call):
		return call
	default:
		return nil
	}
}

// onlyGrows reports whether a call puts values into the list in front of a name, and gives the list to
// nobody. The result of fill is the list itself: what gets it can put more into it under another name.
func onlyGrows(access, call *shimast.Node) bool {
	return access.Kind == shimast.KindPropertyAccessExpression && call != nil &&
		slices.Contains(growingListMethods(), access.Name().Text()) &&
		(access.Name().Text() != fillMethod || isDiscarded(call))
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

	search.from(growth, search.found.handedOfList(valuesGiven(growth)))
}
