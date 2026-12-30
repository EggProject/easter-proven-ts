package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// What a get of a class returns is proven in the class, and no write to an instance changes it. So
// a value that has the type of such a class where it comes from has it still at the next place,
// also in a list, a Map or a tuple that the prover does not analyse. For this, an object that is
// no instance of the class has to be stopped where it becomes one of that type, also where it is
// put into a Map or a Set.

// keepsItsType reports whether the only conditions of a declared type are those of what the get
// of a class returns, and a value that the prover does not analyse has this type already where it
// comes from. It was proven where it became one of that type, and no write can change what a get
// returns.
func (prover *prover) keepsItsType(declared *shape, stored value, where place) bool {
	source := stored.source
	if source == nil && where.path == "" {
		source = where.node
	}

	if stored.isKnown() && (declared.kind != shapeTuple || source == nil ||
		skipOuter(source).Kind != shimast.KindArrayLiteralExpression) {
		return false
	}

	return source != nil && prover.analyzer.asksOnlyGets(declared) &&
		prover.hasType(declared, source, where.optional)
}

// hasType reports whether every value that an expression can have is of a type with its
// conditions, or, where the place takes it, undefined.
func (prover *prover) hasType(declared *shape, expression *shimast.Node, optional bool) bool {
	whole := valueSource{expression: expression, isPresent: false}

	return all(prover.sourcesIn(whole, map[*shimast.Node]bool{}), func(source valueSource) bool {
		return prover.sourceHasType(declared, source, optional || acceptsUndefined(declared))
	})
}

func (prover *prover) sourceHasType(declared *shape, source valueSource, optional bool) bool {
	takesNull := slices.ContainsFunc(flattened(declared), isNullShape)

	switch {
	case prover.isUndefinedName(source.expression):
		return optional
	case source.expression.Kind == shimast.KindNullKeyword:
		return takesNull
	case source.expression.Kind == shimast.KindArrayLiteralExpression:
		return prover.literalHasType(declared, source.expression)
	default:
		return prover.keepsConditions(declared, source, optional || takesNull)
	}
}

// keepsConditions is sourceHasType for an expression that names or makes an object. value! says
// that the value is there, and proves nothing.
func (prover *prover) keepsConditions(declared *shape, source valueSource, takesNothing bool) bool {
	if !prover.makesInstance(source.expression) && prover.sourceExposed(declared, source.expression) {
		return false
	}

	given := prover.objectType(source.expression)
	leavesOut := source.isPresent || takesNothing

	if given == nil || prover.canBeUnset(source.expression) ||
		!leavesOut && prover.analyzer.canBeNothing(source.expression) {
		return false
	}

	if leavesOut {
		given = prover.analyzer.withoutMembers(given, isNullish)
	}

	return prover.analyzer.hasSameParts(given, declared, map[shapePair]bool{})
}

// canBeUnset reports whether an expression names a variable that can be read before it has a
// value, although its type has no undefined.
func (prover *prover) canBeUnset(expression *shimast.Node) bool {
	if expression.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := prover.symbolOf(expression)
	if symbol == nil || !isPlainVariable(symbol.ValueDeclaration()) {
		return false
	}

	return symbol.ValueDeclaration().Initializer() == nil && !isAssignedBeforeUse(symbol.ValueDeclaration(), expression)
}

// makesInstance reports whether an expression makes a new instance of a class of the project. What
// a get of it returns stays proven, whatever is written to the instance.
func (prover *prover) makesInstance(expression *shimast.Node) bool {
	if expression.Kind != shimast.KindNewExpression {
		return false
	}

	class := prover.analyzer.classNamed(skipOuter(expression.Expression()))

	return class != nil && prover.analyzer.projectFiles.has(sourceFileOf(class))
}

// literalHasType is hasType for the literal of a tuple or a list.
func (prover *prover) literalHasType(declared *shape, literal *shimast.Node) bool {
	elements := literal.Elements()

	var asked []*shape

	switch {
	case slices.ContainsFunc(elements, isSpread):
		return false
	case declared.kind == shapeArray:
		asked = slices.Repeat([]*shape{declared.element()}, len(elements))
	case declared.kind == shapeTuple && len(declared.members) == len(elements):
		asked = declared.members
	default:
		return false
	}

	return prover.haveTypes(asked, elements)
}

// haveTypes is hasType for each of several expressions and the type of its place.
func (prover *prover) haveTypes(asked []*shape, given []*shimast.Node) bool {
	for position, declared := range asked {
		if prover.analyzer.hasConditions(declared) && !prover.hasType(declared, given[position], false) {
			return false
		}
	}

	return true
}

// obligateCollected records the conditions of what a call puts into a Map or a Set, when they are
// those of what the get of a class returns. For every other condition obligateCollection does it.
func (prover *prover) obligateCollected(node, callee *shimast.Node, arguments []value) {
	prover.obligateMethodGivenOn(node, callee)

	collection := prover.collectionOfGets(node, callee)

	switch {
	case collection == nil:
	case node.Kind == shimast.KindNewExpression:
		prover.obligateEntries(collection, node)
	default:
		for position := range min(len(collection.members), len(arguments)) {
			prover.obligateCollectedPart(collection.members[position], node.Arguments()[position], arguments[position])
		}
	}
}

// collectionOfGets is the type of the Map or Set into which a call puts something, when its only
// conditions are those of what the get of a class returns, or nil.
func (prover *prover) collectionOfGets(node, callee *shimast.Node) *shape {
	collection := prover.collectionChanged(node, callee)
	if !prover.asksWhatIsPut(collection) {
		return nil
	}

	if node.Kind != shimast.KindNewExpression {
		method, known := prover.analyzer.accessedName(callee)
		if known && method != addMethod && method != setMethod {
			return nil
		}
	}

	return collection
}

// collectionChanged is the type of the Map or Set that new makes, or that a method is called on,
// or nil.
func (prover *prover) collectionChanged(node, callee *shimast.Node) *shape {
	var changed *shape

	switch {
	case node.Kind == shimast.KindNewExpression:
		changed = prover.objectType(node)
	case isMemberAccess(callee):
		changed = prover.objectType(callee.Expression())
	default:
	}

	return prover.presentType(changed)
}

// presentType is a type without undefined and null, or nil.
func (prover *prover) presentType(declared *shape) *shape {
	if declared == nil {
		return nil
	}

	return prover.analyzer.withoutMembers(declared, isNullish)
}

// asksWhatIsPut reports whether a type is that of a Map or a Set in which only the gets of
// classes have conditions: what is put into it is asked for them at the call.
func (prover *prover) asksWhatIsPut(collection *shape) bool {
	return prover.holdsConditions(collection) && prover.analyzer.asksOnlyGets(collection)
}

// holdsConditions reports whether a type is that of a Map or a Set whose contents have conditions.
func (prover *prover) holdsConditions(collection *shape) bool {
	return collection != nil && (collection.kind == shapeMap || collection.kind == shapeSet) &&
		prover.analyzer.hasConditions(collection)
}

// obligateTakenMethod leaves a method undecided that puts values into a collection and is read
// without a call: const add = all.add. What it gets later is not seen here.
func (prover *prover) obligateTakenMethod(access *shimast.Node) {
	if isOnlyCompared(access) {
		return
	}

	prover.obligateTakenFrom(access.Expression(), access)
}

// isOnlyCompared reports whether an expression stands where nothing gets its value:
// typeof all.add, all.add === other.
func isOnlyCompared(expression *shimast.Node) bool {
	around := expression.Parent
	for around.Kind == shimast.KindParenthesizedExpression {
		around = around.Parent
	}

	return around.Kind == shimast.KindTypeOfExpression ||
		around.Kind == shimast.KindBinaryExpression && isEquality(around.AsBinaryExpression().OperatorToken.Kind)
}

// obligateTakenName is obligateTakenMethod for a name of a pattern: const { add } = all.
func (prover *prover) obligateTakenName(element *shimast.Node) {
	if source := sourceOfPattern(element.Parent); source != nil && element.Name() != nil {
		prover.obligateTakenFrom(source, element.Name())
	}
}

func (prover *prover) obligateTakenFrom(source, method *shimast.Node) {
	collection := prover.presentType(prover.objectType(source))
	if !prover.holdsConditions(collection) || !prover.analyzer.putsValues(method) {
		return
	}

	prover.obligateTaken(method, collection)
}

// obligateMethodGivenOn is obligateTakenMethod for a call that gets such a method and a
// collection: add.call(all, item), Reflect.apply(add, all, [item]).
func (prover *prover) obligateMethodGivenOn(node, callee *shimast.Node) {
	functions := node.Arguments()
	if isMemberAccess(callee) {
		functions = append(slices.Clone(functions), callee.Expression())
	}

	if !slices.ContainsFunc(functions, prover.analyzer.putsValues) {
		return
	}

	for _, argument := range node.Arguments() {
		if collection := prover.presentType(prover.objectType(argument)); prover.holdsConditions(collection) {
			prover.obligateTaken(argument, collection)
		}
	}
}

func (prover *prover) obligateTaken(taken *shimast.Node, collection *shape) {
	text := nodeText(prover.file, taken)

	prover.obligateUnknown(collection, place{
		node:      taken,
		target:    target("collection behind "+text, "", "changes the collection behind "+text, equalsText),
		path:      "",
		condition: nil,
		optional:  false,
		written:   false,
	}, text+" (what a method that is read without a call puts into the collection is not known)")
}

// putsValues reports whether an expression can be a method of the library that puts a value into
// a collection, also when it can be undefined: all?.add.
func (analyzer *Analyzer) putsValues(expression *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(expression)

	return current != nil && slices.ContainsFunc(typeParts(current), func(part *shimchecker.Type) bool {
		return putsValuesByName(part.Symbol())
	})
}

func putsValuesByName(method *shimast.Symbol) bool {
	return method != nil && slices.Contains(append(collectionStores(), insertComputedMethod), method.Name()) &&
		slices.ContainsFunc(method.Declarations(), func(declaration *shimast.Node) bool {
			return isStandardLibraryFile(sourceFileOf(declaration))
		})
}

// obligateEntries is obligateCollected for what a new collection starts with.
func (prover *prover) obligateEntries(collection *shape, made *shimast.Node) {
	if len(made.Arguments()) == settings.EmptyLength ||
		prover.hasType(collection, made.Arguments()[settings.FirstArgument], true) {
		return
	}

	entry := collection.members[elementMember]
	if collection.kind == shapeMap {
		entry = newShape(shapeTuple, collection.name, collection.members...)
	}

	prover.obligateCollectedPart(arrayShape(entry), made.Arguments()[settings.FirstArgument], unknownValue())
}

func (prover *prover) obligateCollectedPart(declared *shape, given *shimast.Node, stored value) {
	if !prover.analyzer.hasConditions(declared) || prover.hasType(declared, given, false) {
		return
	}

	text := nodeText(prover.file, given)
	where := place{
		node:      given,
		target:    target("value "+text+" of a collection", "", "puts "+text+" into a collection", equalsText),
		path:      "",
		condition: nil,
		optional:  false,
		written:   false,
	}

	if skipOuter(given).Kind == shimast.KindObjectLiteralExpression {
		// Nothing else holds a new object, so it stays as it is.
		prover.obligateShape(declared, stored, where)

		return
	}

	prover.obligateUnknown(declared, where, text+" (its type does not have the conditions of "+declared.name+")")
}

// asksOnlyGets reports whether every condition of a type is one of what a get of a class returns.
func (analyzer *Analyzer) asksOnlyGets(declared *shape) bool {
	if known, found := analyzer.onlyGets[declared]; found {
		return known
	}

	seen := map[*shape]bool{}

	var asksMore func(part *shape) bool

	asksMore = func(part *shape) bool {
		if seen[part] || !analyzer.hasConditions(part) {
			return false
		}

		seen[part] = true

		return hasCondition(part) || slices.ContainsFunc(part.members, asksMore) ||
			slices.ContainsFunc(part.fields, func(one *field) bool { return !one.computed && asksMore(one.shape) })
	}

	analyzer.onlyGets[declared] = !asksMore(declared)

	return analyzer.onlyGets[declared]
}

// hasSameParts reports whether a type has each part of another one that has a condition, in the
// same place.
func (analyzer *Analyzer) hasSameParts(given, declared *shape, seen map[shapePair]bool) bool {
	pair := shapePair{target: given, source: declared}
	if given == declared || !analyzer.hasConditions(declared) || seen[pair] {
		return true
	}

	seen[pair] = true

	switch {
	case given.kind == shapeUnion:
		return all(given.members, func(member *shape) bool { return analyzer.hasSameParts(member, declared, seen) })
	case declared.kind == shapeUnion:
		return holdsNoObject(given) || slices.ContainsFunc(declared.members, func(member *shape) bool {
			return analyzer.hasConditions(member) && analyzer.hasSameParts(given, member, seen)
		})
	default:
		return given.kind == declared.kind && analyzer.hasSameStructure(given, declared, seen)
	}
}

// hasSameStructure is hasSameParts for two types of one kind.
func (analyzer *Analyzer) hasSameStructure(given, declared *shape, seen map[shapePair]bool) bool {
	switch declared.kind {
	case shapeScalar:
		return sameContract(given, declared)
	case shapeObject:
		return all(declared.fields, func(asked *field) bool {
			found, isField := given.field(asked.name)

			return !analyzer.hasConditions(asked.shape) ||
				isField && analyzer.hasSameParts(found.shape, asked.shape, seen)
		})
	case shapeArray, shapeTuple, shapeMap, shapeSet:
		return slices.EqualFunc(given.members, declared.members, func(one, other *shape) bool {
			return analyzer.hasSameParts(one, other, seen)
		})
	default:
		return false
	}
}
