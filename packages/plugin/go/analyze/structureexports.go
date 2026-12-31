package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const changedOutside = "can be reached by another program, which can put a value into it that closes a cycle"

// changesOutside reports whether another program can have closed a cycle in the value of a variable
// when a walk begins that reads it at a place: it can name the variable, or has the value or a part
// of it, and the type lets it put an element into a list or write one of the fields that the walk
// follows. Such a walk has no check at its entry.
//
// What the caller of a function gives was checked there, so it counts only for code that runs
// later, and for code that gets the value in front of the walk. A loop counts its rounds, so only
// the variables of a module count for it.
func (search *valueSearch) changesOutside(place *shimast.Node, symbol *shimast.Symbol) bool {
	found, declaration := search.found, symbol.ValueDeclaration()

	switch {
	case outerFunction(declaration) == nil:
		return found.changesModule(place, symbol, search.names)
	case search.isCounted:
		return false
	case !found.runsWithCall(place, declaration, map[*shimast.Node]bool{}):
		return found.isWrittenOutside(place, symbol, found.outsideSearch(search.names, true, false))
	case isParameterPart(declaration):
		return found.isHandedBefore(place, declaration) &&
			found.canBeWritten(shimchecker.Checker_getTypeOfSymbol(found.analyzer.checker, symbol), search.names)
	default:
		return (place != search.start || !found.leavesLater(place, declaration)) &&
			found.isWrittenOutside(place, symbol, found.outsideSearch(search.names, false, false))
	}
}

// changesModule is changesOutside for a variable of a module.
func (found *structures) changesModule(place *shimast.Node, symbol *shimast.Symbol, names []string) bool {
	isNameOrText := found.analyzer.isVisibleOutside(symbol.ValueDeclaration())

	return isNameOrText && isAssignableOutside(symbol.ValueDeclaration()) ||
		found.isWrittenOutside(place, symbol, found.outsideSearch(names, true, isNameOrText))
}

// isAssignableOutside reports whether another program that can name a variable can give it another
// value: a variable of a script, or one that a namespace exports, when it is no constant. What a
// module exports is only read there.
func isAssignableOutside(declaration *shimast.Node) bool {
	list := declaration
	for list.Kind == shimast.KindBindingElement || list.Kind == shimast.KindObjectBindingPattern ||
		list.Kind == shimast.KindArrayBindingPattern {
		list = list.Parent
	}

	return list.Kind == shimast.KindVariableDeclaration && !isConstantDeclaration(list) &&
		(isGlobalName(list) || isInNamespace(list))
}

func isInNamespace(declaration *shimast.Node) bool {
	for outer := declaration.Parent; outer != nil; outer = outer.Parent {
		if outer.Kind == shimast.KindModuleBlock {
			return true
		}
	}

	return false
}

// outsideSearch looks for an object in the value of a variable that another program has, and that
// its type lets the program write.
type outsideSearch struct {
	found   *structures
	seen    map[outsidePart]bool
	names   []string
	waiting []outsidePart
	// isLater says that the call which made the objects can have ended: the program can have given
	// them back then, and what a caller gave can have changed since.
	isLater bool
	// isNameOrText says that another program can name the variable.
	isNameOrText bool
}

func (found *structures) outsideSearch(names []string, isLater, isNameOrText bool) *outsideSearch {
	return &outsideSearch{
		found: found, seen: map[outsidePart]bool{}, names: names, waiting: nil, isLater: isLater,
		isNameOrText: isNameOrText,
	}
}

// outsidePart is an object with a type that a name gives it. isHeld says that another program can
// reach it.
type outsidePart struct {
	current *shimchecker.Type
	object  *entity
	isHeld  bool
}

// isWrittenOutside starts an outsideSearch at the value that a variable has at a place. A value
// without a known object can be each one.
func (found *structures) isWrittenOutside(place *shimast.Node, symbol *shimast.Symbol, search *outsideSearch) bool {
	current := shimchecker.Checker_getTypeOfSymbol(found.analyzer.checker, symbol)

	objects := found.objectsAt(place, symbol)
	isAlone := isDeclaredOnce(symbol) && found.heldByVariables(symbol) != nil

	switch isUnknown := len(objects) == settings.EmptyLength; {
	case isAlone && (isUnknown || slices.ContainsFunc(objects, (*entity).isGiven)):
		return found.areElementsWritten(current, search.names)
	case isUnknown:
		return found.canBeWritten(current, search.names)
	}

	for _, object := range objects {
		if isAlone {
			// The library got the list too when it is the start value of reduce, and keeps it nowhere.
			search.wait(outsidePart{current: current, object: object, isHeld: false})
		} else {
			search.follow(current, search.isNameOrText, found.analyzer.givenFlow().only(object))
		}
	}

	return search.findsWritable()
}

// findsWritable reports whether another program can write one of the parts that wait, or a part of them.
func (search *outsideSearch) findsWritable() bool {
	for index := settings.FirstElement; index < len(search.waiting); index++ {
		if len(search.waiting) > settings.MaximumSearchedTypes || search.isWritable(search.waiting[index]) {
			return true
		}
	}

	return false
}

// areElementsWritten is canBeWritten for a list that only the variables of the program hold: nobody else
// reaches the list, but its elements can be reached.
func (found *structures) areElementsWritten(list *shimchecker.Type, names []string) bool {
	return slices.ContainsFunc(found.analyzer.typeArguments(list), func(element *shimchecker.Type) bool {
		return found.canBeWritten(element, names)
	})
}

// objectsAt are the objects of a variable at a place, or nil when they are not known. The name in
// { children } is a name of a field for the value flow, so the variable itself answers there.
func (found *structures) objectsAt(place *shimast.Node, symbol *shimast.Symbol) []*entity {
	objects := found.analyzer.objectsOf(place)
	if len(objects) > settings.EmptyLength || place.Parent.Kind != shimast.KindShorthandPropertyAssignment {
		return objects
	}

	flow := found.analyzer.givenFlow()
	if flow.isLost() {
		return nil
	}

	return flow.variable(symbol).inOrder
}

// follow adds the objects of some cells.
func (search *outsideSearch) follow(current *shimchecker.Type, isHeld bool, cells ...*valueCell) {
	objects := &valueTree{holds: map[*entity]bool{}, inOrder: nil}

	for _, cell := range cells {
		if cell != nil {
			objects.add(cell)
		}
	}

	for _, object := range objects.inOrder {
		search.wait(outsidePart{current: current, object: object, isHeld: isHeld || search.isGiven(object)})
	}
}

// wait remembers a part to look at. A function and a class have none of the fields of a walk.
func (search *outsideSearch) wait(part outsidePart) {
	if search.seen[part] || part.object.kind == functionEntity || part.object.kind == classEntity {
		return
	}

	search.seen[part] = true
	search.waiting = append(search.waiting, part)
}

// isGiven reports whether the program gives an object to another one, or got it from there.
func (search *outsideSearch) isGiven(object *entity) bool {
	return !object.isGiven() && search.found.heldInCall().has(object) ||
		search.isLater && (search.found.analyzer.canPublish(object) || search.found.isFromOutside(object))
}

// heldInCall are the values that another program can have while the call that made them runs. The search for
// the values starts at each parameter as if a caller gave something there. What is written to the parameter
// of a function that no other program can call goes into an object of the program, which has it too.
func (found *structures) heldInCall() *publishedValues {
	if found.givenInCall == nil {
		found.givenInCall = found.analyzer.findPublished(true, found.isFromOutside)
	}

	return found.givenInCall
}

// isHeldInCall reports whether another program can have a value while the call that made it runs. A
// value without a known object can be each one.
func (found *structures) isHeldInCall(expression *shimast.Node) bool {
	objects := found.analyzer.objectsOf(expression)

	return len(objects) == settings.EmptyLength || slices.ContainsFunc(objects, found.heldInCall().has)
}

// isWritable reports whether another program can write an object, and follows its parts.
func (search *outsideSearch) isWritable(part outsidePart) bool {
	analyzer := search.found.analyzer

	switch {
	case part.object.isGiven():
		// Its parts are those that the type shows.
		return part.isHeld && search.found.canBeWritten(part.current, search.names)
	case isPrimitiveType(part.current):
		return false
	}

	constituents := analyzer.constituentsOf(part.current)

	return constituents == nil || slices.ContainsFunc(constituents, func(current *shimchecker.Type) bool {
		if part.isHeld && analyzer.canWriteInto(current, search.names) {
			return true
		}

		search.followParts(part, current)

		return false
	})
}

// followParts follows the elements of a list, or the fields of an object that the walk follows.
func (search *outsideSearch) followParts(part outsidePart, current *shimchecker.Type) {
	analyzer := search.found.analyzer
	followOwner := search.followFields

	if analyzer.isArrayLike(current) {
		followOwner = search.followElements
	}

	analyzer.givenFlow().eachOwner(part.object, map[*entity]bool{}, func(owner *entity) {
		followOwner(owner, current, part.isHeld)
	})
}

func (search *outsideSearch) followElements(owner *entity, list *shimchecker.Type, isHeld bool) {
	for _, element := range search.found.analyzer.typeArguments(list) {
		search.follow(element, isHeld, owner.every)
	}
}

func (search *outsideSearch) followFields(owner *entity, current *shimchecker.Type, isHeld bool) {
	checker := search.found.analyzer.checker

	for _, name := range search.names {
		if name == everyField {
			search.followEveryField(owner, current, isHeld)
		} else if field := checker.GetPropertyOfType(current, name); field != nil {
			search.follow(shimchecker.Checker_getTypeOfSymbol(checker, field), isHeld,
				owner.members[name], owner.members[anyMember])
		}
	}
}

func (search *outsideSearch) followEveryField(owner *entity, current *shimchecker.Type, isHeld bool) {
	cells := make([]*valueCell, settings.EmptyLength, len(owner.members)+singleMember)
	cells = append(cells, owner.every)

	for _, name := range slices.Sorted(maps.Keys(owner.members)) {
		cells = append(cells, owner.members[name])
	}

	for _, field := range search.found.analyzer.typesOfFields(current, everyField) {
		search.follow(field, isHeld, cells...)
	}
}

// typesOfFields are the types of the fields of a type that a name stands for.
func (analyzer *Analyzer) typesOfFields(current *shimchecker.Type, name string) []*shimchecker.Type {
	if name != everyField {
		field := analyzer.checker.GetPropertyOfType(current, name)
		if field == nil {
			return nil
		}

		return []*shimchecker.Type{shimchecker.Checker_getTypeOfSymbol(analyzer.checker, field)}
	}

	types := analyzer.indexedTypes(current)
	for _, field := range analyzer.checker.GetPropertiesOfType(current) {
		types = append(types, shimchecker.Checker_getTypeOfSymbol(analyzer.checker, field))
	}

	return types
}

// isParameterPart reports whether a variable is a parameter or a part of one.
func isParameterPart(declaration *shimast.Node) bool {
	for declaration.Kind == shimast.KindBindingElement {
		declaration = declaration.Parent.Parent
	}

	return declaration.Kind == shimast.KindParameter
}

// runsWithCall reports whether a place runs in the call that declares a variable, before this call
// has waited for other code: it stands in the function, in a callback that a method of a list
// calls at once, or in a function that is only called at such places.
func (found *structures) runsWithCall(place, declaration *shimast.Node, seen map[*shimast.Node]bool) bool {
	function := outerFunction(place)
	if function == nil || waitsBefore(place, function) {
		return false
	}

	if function == outerFunction(declaration) || seen[function] {
		return true
	}

	seen[function] = true

	if found.analyzer.runsAtOnce(function) {
		return found.runsWithCall(function, declaration, seen)
	}

	return found.analyzer.isOnlyCalled(function, func(call *shimast.Node) bool {
		return found.runsWithCall(call, declaration, seen)
	})
}

// waitsBefore reports whether a function can stand still at an await or a yield in front of a place.
func waitsBefore(place, function *shimast.Node) bool {
	if !leavesStack(function) {
		return false
	}

	return contains(function, func(part *shimast.Node) bool {
		return standsStill(part) && (part.Pos() < place.Pos() || !isMadeInEveryRound(part, place))
	})
}

func standsStill(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindAwaitExpression, shimast.KindYieldExpression:
		return true
	case shimast.KindForOfStatement:
		return node.AsForInOrOfStatement().AwaitModifier != nil
	case shimast.KindVariableDeclarationList:
		return node.Flags&shimast.NodeFlagsAwaitUsing == shimast.NodeFlagsAwaitUsing
	default:
		return false
	}
}

// leavesLater reports whether nothing but the variable of a function holds its new value until a
// place reads it.
func (found *structures) leavesLater(place, declaration *shimast.Node) bool {
	value := declaration.Initializer()
	if declaration.Kind != shimast.KindVariableDeclaration || value == nil || !isBlockVariable(declaration) ||
		found.getsOtherValues(declaration.Symbol()) || !found.analyzer.makesValue(value) {
		return false
	}

	places, isKnown := found.analyzer.placesNaming(declaration.Symbol())

	return isKnown && !slices.ContainsFunc(places, func(use *shimast.Node) bool {
		return use != place && use.Parent != declaration && canRunBefore(use, place, declaration)
	})
}

// canRunBefore reports whether a use of a variable can run in front of another one for the same
// value.
func canRunBefore(use, place, declaration *shimast.Node) bool {
	return use.Pos() < place.Pos() || outerFunction(use) != outerFunction(declaration) ||
		outerFunction(place) != outerFunction(declaration) || !isMadeInEveryRound(declaration, place)
}

// canBeWritten reports whether a type lets a program put an element into a list, or write one of
// the fields, in the value itself or in a part of it.
func (found *structures) canBeWritten(current *shimchecker.Type, names []string) bool {
	search := &writableSearch{typeSearch: found.analyzer.newTypeSearch(), names: names}

	return search.isWritable(current)
}

// writableSearch goes through the fields of a walk and the elements of the lists.
type writableSearch struct {
	*typeSearch

	names []string
}

func (search *writableSearch) isWritable(current *shimchecker.Type) bool {
	if isPrimitiveType(current) || search.seen[current] || current.Flags()&shimchecker.TypeFlagsNever != noFlags {
		return false
	}

	constituents := search.analyzer.constituentsOf(current)
	if constituents == nil || search.isEndless() {
		return true
	}

	search.enter(current)

	return slices.ContainsFunc(constituents, search.isWritablePart)
}

// isWritablePart is isWritable for a type that is no union.
func (search *writableSearch) isWritablePart(current *shimchecker.Type) bool {
	analyzer := search.analyzer

	return analyzer.canWriteInto(current, search.names) ||
		analyzer.isArrayLike(current) && slices.ContainsFunc(analyzer.typeArguments(current), search.isWritable) ||
		slices.ContainsFunc(search.names, func(name string) bool {
			return slices.ContainsFunc(analyzer.typesOfFields(current, name), search.isWritable)
		})
}

// canWriteInto reports whether a type lets a program put an element into the value itself, or write
// one of some fields.
func (analyzer *Analyzer) canWriteInto(current *shimchecker.Type, names []string) bool {
	return analyzer.isWritableList(current) || slices.ContainsFunc(names, func(name string) bool {
		if name == everyField {
			return analyzer.hasWritableField(current)
		}

		field := analyzer.checker.GetPropertyOfType(current, name)

		return field != nil && !analyzer.checker.IsReadonlySymbol(field)
	})
}

// hasWritableField reports whether a type lets a program write any field that can hold an object.
func (analyzer *Analyzer) hasWritableField(current *shimchecker.Type) bool {
	for _, indexed := range shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current) {
		if !indexed.IsReadonly() && !isPrimitiveType(indexed.ValueType()) {
			return true
		}
	}

	return slices.ContainsFunc(analyzer.checker.GetPropertiesOfType(current), func(field *shimast.Symbol) bool {
		return !analyzer.checker.IsReadonlySymbol(field) &&
			!isPrimitiveType(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, field))
	})
}

// isWritableList reports whether a type can be an array and lets a program put elements
// into it.
func (analyzer *Analyzer) isWritableList(current *shimchecker.Type) bool {
	return analyzer.mayHoldList(current) && analyzer.checker.GetPropertyOfType(current, pushMethod) != nil
}
