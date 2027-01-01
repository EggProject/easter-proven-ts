package analyze

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A function that is stored under a function type gives at least what the type promises and takes
// at least what the type allows: its result is compared in the direction of the value, its
// parameters in the other one (https://dl.acm.org/doi/10.1145/3632912). TypeScript drops the
// conditions of numbers and texts from this comparison, and for methods it compares the parameters
// in both directions.

// obligateFunctions records that each function in a value fulfils the function type of the place
// that the value is stored in, and reports whether one does not.
func (prover *prover) obligateFunctions(declared *shape, where place) bool {
	stored := prover.settledExpression(storedExpression(where.node))
	if where.path != "" || stored == nil {
		return false
	}

	isFound := false

	comparison := prover.analyzer.newFunctionComparison()
	comparison.typeOf = prover.objectType

	comparison.stored(declared, stored, func(gap string, reached *shape) {
		isFound = true

		prover.obligateUnknown(reached, where, gap+" of "+textOfStored(prover.file, stored)+
			" (a function type that does not keep the conditions of "+prover.analyzer.nameOfPlace(reached)+")")
	})

	if !isFound && prover.analyzer.hidesAny(declared, stored) {
		isFound = true

		prover.obligateUnknown(declared, where, where.target.what("")+partsUncheckedReason)
	}

	return isFound
}

// nameOfPlace is the name of a type, or its annotation on one line when its shape has no name.
func (analyzer *Analyzer) nameOfPlace(declared *shape) string {
	name := analyzer.structureOf(declared).name
	if name != anythingShape().name || declared.written == nil {
		return name
	}

	return strings.Join(strings.Fields(nodeText(sourceFileOf(declared.written), declared.written)), " ")
}

// textOfStored is the text of an expression. The attributes of an element can be empty, when all that
// it gives stands between its tags: then it is the part that names the component.
func textOfStored(file *shimast.SourceFile, stored *shimast.Node) string {
	if text := nodeText(file, stored); text != "" {
		return text
	}

	return nodeText(file, stored.Parent)
}

// functionMember is the one member of a union that a stored function is a value of, when each member
// is an object that can be called, or the union.
func (prover *prover) functionMember(declared *shape, held value, where place) *shape {
	stored := held.source
	if where.path == "" {
		stored = storedExpression(where.node)
	}

	if stored == nil || declared.kind != shapeUnion || !prover.analyzer.hasConditions(declared) ||
		!all(declared.members, prover.analyzer.isCallableObject) {
		return declared
	}

	comparison := prover.analyzer.newFunctionComparison()
	comparison.typeOf = prover.objectType
	source := prover.analyzer.shownFunctions(prover.analyzer.checker.GetTypeAtLocation(stored))

	index := slices.IndexFunc(declared.members, func(member *shape) bool {
		return comparison.canBe(source, member) && comparison.storedGap(skipOuter(stored), member) == ""
	})
	if index == notFound {
		return declared
	}

	return declared.members[index]
}

func (analyzer *Analyzer) isCallableObject(one *shape) bool {
	return one.kind == shapeObject && analyzer.calledAs(one) != nil
}

// obligateAssertedCallee is obligateFunctions for (read as (price: number) => number)(-1).
func (prover *prover) obligateAssertedCallee(call *shimast.Node) {
	if call.Kind != shimast.KindCallExpression {
		return
	}

	for callee := call.Expression(); callee != skipOuter(callee); callee = callee.Expression() {
		if asserted := assertedType(callee); asserted != nil {
			prover.obligateFunctions(prover.analyzer.shapeOf(asserted), assertedPlace(prover.file, callee))
		}
	}
}

// settledExpression is an expression that is stored, or for the callback of then the promise whose
// value the callback gets.
func (prover *prover) settledExpression(stored *shimast.Node) *shimast.Node {
	if stored != nil && stored.Parent.Kind == shimast.KindCallExpression && prover.followsSettled(stored) {
		return calleeOf(stored.Parent).Expression()
	}

	return stored
}

// storedExpression is the expression whose value a node stores, or nil.
func storedExpression(node *shimast.Node) *shimast.Node {
	if node == nil {
		return nil
	}

	switch node.Kind {
	case shimast.KindBinaryExpression:
		if node.AsBinaryExpression().OperatorToken.Kind == shimast.KindEqualsToken {
			return node.AsBinaryExpression().Right
		}

		return node
	case shimast.KindReturnStatement:
		return node.Expression()
	case shimast.KindVariableDeclaration, shimast.KindPropertyDeclaration, shimast.KindParameter,
		shimast.KindPropertyAssignment:
		return node.Initializer()
	default:
		return node
	}
}

// functionComparison compares the functions in two types.
type functionComparison struct {
	analyzer *Analyzer
	// typeOf is the type of an expression as the prover follows it, or nil where no function is proven.
	typeOf func(expression *shimast.Node) *shape
	// gaps are the answers for the pairs that are compared already. A pair counts as one without a
	// gap while it is compared, which ends the comparison of a type that refers to itself.
	gaps map[comparedPair]string
	// assumed are the pairs without a gap, in the order of their comparison.
	assumed []comparedPair
	// leavesOut is set when the source is a type that madeShape gives, which leaves out a part that
	// nothing shows: a member that is not in it can still be there.
	leavesOut bool
}

// comparedPair is a pair of types, and whether the values are compared or only the functions in
// them.
type comparedPair struct {
	shapePair

	values bool
}

func (analyzer *Analyzer) newFunctionComparison() *functionComparison {
	return &functionComparison{
		analyzer: analyzer, typeOf: nil, gaps: map[comparedPair]string{}, assumed: nil, leavesOut: false,
	}
}

// once is the answer for a pair, which compare finds when it is not known. An answer that was found
// while a pair counted as one without a gap is dropped when that pair has one.
func (comparison *functionComparison) once(pair comparedPair, compare func() string) string {
	if known, found := comparison.gaps[pair]; found {
		return known
	}

	earlier := len(comparison.assumed)
	comparison.gaps[pair] = ""
	comparison.assumed = append(comparison.assumed, pair)

	gap := compare()
	if gap != "" {
		for _, resting := range comparison.assumed[earlier:] {
			delete(comparison.gaps, resting)
		}

		comparison.assumed = comparison.assumed[:earlier]
		comparison.gaps[pair] = gap
	}

	return gap
}

// stored calls report for each function in an expression that does not fulfil its place. Of a
// literal each part is compared on its own.
func (comparison *functionComparison) stored(
	declared *shape, stored *shimast.Node, report func(gap string, reached *shape),
) {
	stored = skipOuter(stored)

	switch stored.Kind {
	case shimast.KindConditionalExpression:
		chosen := stored.AsConditionalExpression()
		comparison.stored(declared, chosen.WhenTrue, report)
		comparison.stored(declared, chosen.WhenFalse, report)
	case shimast.KindBinaryExpression:
		chosen := stored.AsBinaryExpression()
		if canGiveLeft(chosen.OperatorToken.Kind) {
			comparison.stored(declared, chosen.Left, report)
		}

		comparison.stored(declared, chosen.Right, report)
	case shimast.KindObjectLiteralExpression:
		comparison.storedProperties(declared, stored, report)
	case shimast.KindJsxAttributes:
		comparison.storedAttributes(declared, stored, report)
	case shimast.KindArrayLiteralExpression:
		comparison.storedElements(declared, stored, report)
	case shimast.KindSpreadElement:
		// A rest parameter gets the whole list.
		comparison.stored(declared, stored.Expression(), report)
	case shimast.KindCallExpression:
		comparison.storedResult(declared, stored, report)
	default:
		comparison.storedValue(declared, stored, report)
	}
}

// canGiveLeft reports whether the value of a binary expression can be a function on its left side.
func canGiveLeft(operator shimast.Kind) bool {
	return operator == shimast.KindBarBarToken || operator == shimast.KindQuestionQuestionToken ||
		operator == shimast.KindBarBarEqualsToken || operator == shimast.KindQuestionQuestionEqualsToken
}

// storedResult is stored for a call: Promise.resolve gives the function that it gets.
func (comparison *functionComparison) storedResult(
	declared *shape, call *shimast.Node, report func(gap string, reached *shape),
) {
	arguments, resolves := comparison.analyzer.promiseMethod(call, resolveMethod)
	if !resolves || len(arguments) != singleArgument || isSpread(arguments[settings.FirstElement]) {
		comparison.storedValue(declared, call, report)

		return
	}

	comparison.stored(settledShape(declared), arguments[settings.FirstElement], report)
}

// settledShape is the type of what a promise gives, or the type itself.
func settledShape(declared *shape) *shape {
	if declared.promised != nil {
		return declared.promised
	}

	return declared
}

// receivedBy is the type of what a place gets: of a promise, what it gives, unless the place is one.
func receivedBy(declared, source *shape) *shape {
	if source == nil || declared.promised != nil {
		return source
	}

	return settledShape(source)
}

// storedValue is stored for an expression that is no literal.
func (comparison *functionComparison) storedValue(
	declared *shape, stored *shimast.Node, report func(gap string, reached *shape),
) {
	if gap := comparison.storedGap(stored, declared); gap != "" {
		report(gap, declared)
	}
}

// storedGap is the gap for an expression that is no literal. The annotations that lead to it can
// show what the type of the checker has lost, and that type what no annotation shows.
func (comparison *functionComparison) storedGap(stored *shimast.Node, declared *shape) string {
	analyzer, shown := comparison.analyzer, comparison.analyzer.checker.GetTypeAtLocation(stored)

	switch {
	case analyzer.hasNoFunctionWithin(declared):
		return ""
	case isFunctionExpression(stored) || stored.Kind == shimast.KindClassExpression:
		return comparison.functionGap(analyzer.shownFunction(stored), declared)
	}

	made := analyzer.madeFunction(stored)
	source := receivedBy(declared, analyzer.shownMembers(shown, declared, made))
	made = receivedBy(declared, made)

	gap := comparison.functionGap(source, declared)
	ofParts := analyzer.newFunctionComparison()
	ofParts.leavesOut = true

	if gap == "" || made != nil && ofParts.functionGap(made, declared) == "" ||
		comparison.fitsTyped(stored, declared) {
		return ""
	}

	return gap
}

// fitsTyped reports whether the type that the prover knows of an expression fulfils a declared one.
func (comparison *functionComparison) fitsTyped(stored *shimast.Node, declared *shape) bool {
	if comparison.typeOf == nil {
		return false
	}

	typed := receivedBy(declared, comparison.typeOf(stored))

	return typed != nil && comparison.functionGap(typed, declared) == ""
}

// madeFunction is madeShape, for a member as the object that it is read from shows it.
func (analyzer *Analyzer) madeFunction(stored *shimast.Node) *shape {
	if stored.Kind != shimast.KindPropertyAccessExpression {
		return analyzer.madeShape(stored)
	}

	if object := analyzer.madeShape(stored.Expression()); object != nil {
		if found := fieldsUnder(object, stored.Name().Text()); len(found) > settings.EmptyLength {
			return analyzer.intersectionOf(found)
		}
	}

	return analyzer.writtenType(stored)
}

// elementsAt are the types of the element at a position of each list in a type.
func elementsAt(declared *shape, index int) []*shape {
	var found []*shape

	for _, member := range flattened(declared) {
		if member.kind == shapeArray || member.kind == shapeTuple && index < len(member.members) {
			found = append(found, elementAt(member, index))
		}
	}

	return found
}

// fieldsUnder are the types of the field under a name in each object type of a type.
func fieldsUnder(declared *shape, name string) []*shape {
	var found []*shape

	for _, member := range partsOfIntersections(flattened(declared)) {
		if field, exists := member.field(name); exists {
			found = append(found, field.shape)
		}
	}

	return found
}

// partsOfIntersections are the types with each intersection taken apart.
func partsOfIntersections(types []*shape) []*shape {
	var parts []*shape

	for _, current := range types {
		if current.kind == shapeIntersection {
			for _, member := range current.members {
				parts = append(parts, partsOfIntersections(flattened(member))...)
			}
		} else {
			parts = append(parts, current)
		}
	}

	return parts
}

const (
	resultGap    = "the result"
	parameterGap = "the parameter "
	typeGap      = "the type"
)

// functionGap says which part of a function in source does not fulfil the function type at the
// same place in asked, or nothing. The other values in the two types are not compared: where they
// are stored, their own proof is asked for.
func (comparison *functionComparison) functionGap(source, asked *shape) string {
	if source == asked || comparison.asksNothing(source, asked) ||
		source != nil && (isNullish(source) || isOnePackagedType(source, asked)) {
		return ""
	}

	source, asked = comparison.analyzer.structureOf(source), comparison.analyzer.structureOf(asked)
	pair := comparedPair{shapePair: shapePair{target: asked, source: source}, values: false}

	return comparison.once(pair, func() string {
		if source == nil || source.kind == shapeAnything {
			return comparison.unknownGap(asked)
		}

		return comparison.membersGap(source, asked, comparison.functionGap)
	})
}

// asksNothing reports whether a type asks for no function that another one could break.
func (comparison *functionComparison) asksNothing(source, asked *shape) bool {
	return comparison.analyzer.hasNoFunctionWithin(asked) ||
		comparison.analyzer.cannotBeBroken(asked) && !comparison.analyzer.statesThis(source, map[*shape]bool{})
}

// membersGap takes unions and intersections apart.
func (comparison *functionComparison) membersGap(
	source, asked *shape, gapOf func(source, asked *shape) string,
) string {
	switch {
	case source.kind == shapeUnion:
		return firstGap(source.members, func(member *shape) string { return gapOf(member, asked) })
	case asked.kind == shapeUnion:
		return comparison.unionGap(source, asked, gapOf)
	case asked.kind == shapeIntersection:
		return firstGap(asked.members, func(member *shape) string { return gapOf(source, member) })
	case source.kind == shapeIntersection && asked.kind == shapeFunction:
		return eitherGap(source, asked, gapOf)
	case asked.kind == shapeFunction:
		return comparison.signaturesGap(source, asked)
	case comparison.analyzer.calledAs(asked) != nil:
		if gap := comparison.calledGap(source, comparison.analyzer.calledAs(asked)); gap != "" {
			return gap
		}

		return comparison.partsGap(source, asked, gapOf)
	default:
		return comparison.partsGap(source, asked, gapOf)
	}
}

// calledGap is signaturesGap for a value that can be of several types at once.
func (comparison *functionComparison) calledGap(source, asked *shape) string {
	if source.kind != shapeIntersection {
		return comparison.signaturesGap(source, asked)
	}

	return eitherGap(source, asked, comparison.calledGap)
}

// eitherGap is the gap of a function that is of several types at once: one of them is enough.
func eitherGap(source, asked *shape, gapOf func(source, asked *shape) string) string {
	found := ""

	for _, member := range source.members {
		if found = gapOf(member, asked); found == "" {
			return ""
		}
	}

	return found
}

// valueGap says which part of a value of type source does not fulfil a condition of asked, or
// nothing. Nothing else is known about the value than its type.
func (comparison *functionComparison) valueGap(source, asked *shape) string {
	analyzer := comparison.analyzer
	if comparison.fulfilsAtSight(source, asked) {
		return ""
	}

	source, asked = analyzer.structureOf(source), analyzer.structureOf(asked)

	switch {
	case source != nil && source.promised != nil && asked.promised != nil:
		return comparison.valueGap(source.promised, asked.promised)
	case isDictionary(source) && isDictionary(asked):
		return comparison.valueGap(source.indexed, asked.indexed)
	case source == nil, analyzer.isUnknownRelation(source), analyzer.isUnknownRelation(asked):
		return typeGap
	case asked.kind == shapeScalar && isPrimitiveShape(source):
		return conditionGap(source, asked)
	}

	pair := comparedPair{shapePair: shapePair{target: asked, source: source}, values: true}

	return comparison.once(pair, func() string { return comparison.membersGap(source, asked, comparison.valueGap) })
}

// conditionGap is the gap between two primitive types.
func conditionGap(source, asked *shape) string {
	if includesCondition(source, asked) {
		return ""
	}

	return typeGap
}

// isDictionary reports whether a type is a Record with unknown keys, of which only the values are read.
func isDictionary(current *shape) bool {
	return current != nil && current.kind != shapeObject && current.indexed != nil
}

// fulfilsAtSight reports whether a value fulfils a type that is its own or that has no condition and
// no function.
func (comparison *functionComparison) fulfilsAtSight(source, asked *shape) bool {
	analyzer := comparison.analyzer
	if source == asked || asked.kind == shapeAnything && !asked.unresolved ||
		analyzer.cannotBeBroken(asked) {
		return true
	}

	return source != nil && (isNullish(source) || analyzer.identityOf(source) == analyzer.identityOf(asked) ||
		analyzer.isOneAnnotation(source, asked) || isOnePackagedType(source, asked))
}

func firstGap[Part any](parts []Part, gapOf func(part Part) string) string {
	for _, part := range parts {
		if gap := gapOf(part); gap != "" {
			return gap
		}
	}

	return ""
}

// unionGap is the gap to a union of which one member is enough. Only the members of the same kind
// can be what the value is.
func (comparison *functionComparison) unionGap(
	source, asked *shape, gapOf func(source, asked *shape) string,
) string {
	found := ""

	for _, member := range flattened(asked) {
		if !comparison.canBe(source, member) {
			continue
		}

		gap := gapOf(source, member)
		if gap == "" {
			return ""
		}

		found = gap
	}

	return found
}

// canBe is canStandFor for a type that can be an object with the signature of a function. A function
// is not what is made with new.
func (comparison *functionComparison) canBe(source, asked *shape) bool {
	given, wanted := comparison.analyzer.calledAs(source), comparison.analyzer.calledAs(asked)
	if given == nil || wanted == nil {
		return canStandFor(source, asked)
	}

	return slices.ContainsFunc(functionsIn(given), func(one *shape) bool {
		return slices.ContainsFunc(functionsIn(wanted), func(other *shape) bool {
			return isConstructed(one.signature) == isConstructed(other.signature)
		})
	})
}

// canStandFor reports whether TypeScript can take a value of type source as one of type asked.
func canStandFor(source, asked *shape) bool {
	switch {
	case source.kind == shapeAnything || asked.kind == shapeAnything:
		return true
	case isPrimitiveShape(source) && isPrimitiveShape(asked):
		return primitiveFits(source, asked)
	case isPrimitiveShape(source) || isPrimitiveShape(asked):
		return source.kind == shapeIntersection
	default:
		return source.kind == asked.kind || source.kind != shapeFunction && asked.kind != shapeFunction
	}
}

// partsGap compares the fields, the elements or the members of two types.
func (comparison *functionComparison) partsGap(
	source, asked *shape, gapOf func(source, asked *shape) string,
) string {
	switch {
	case source.promised != nil && asked.promised != nil:
		return gapOf(source.promised, asked.promised)
	case asked.kind == shapeObject:
		if gap := comparison.fieldsGap(source, asked, gapOf); gap != "" {
			return gap
		}

		return comparison.indexedGap(source, asked, gapOf)
	case isDictionary(asked) && hasKnownKeys(source):
		return comparison.indexedGap(source, asked, gapOf)
	default:
		return comparison.elementsGap(source, asked, gapOf)
	}
}

// elementsGap is partsGap for the elements or the members of two types.
func (comparison *functionComparison) elementsGap(
	source, asked *shape, gapOf func(source, asked *shape) string,
) string {
	switch {
	case source.kind == shapeTuple && asked.kind == shapeArray:
		return firstGap(source.members, func(member *shape) string { return gapOf(member, asked.element()) })
	case source.kind != asked.kind || len(source.members) != len(asked.members) ||
		len(asked.members) == settings.EmptyLength:
		return comparison.unknownGap(asked)
	default:
		return pairsGap(source.members, asked.members, gapOf)
	}
}

// hasKnownKeys reports whether a type shows every value of an object: its members, or what stands under
// the keys.
func hasKnownKeys(current *shape) bool {
	return isDictionary(current) || current.kind == shapeObject && !current.open
}

// pairsGap compares the types at the same positions.
func pairsGap(given, asked []*shape, gapOf func(source, asked *shape) string) string {
	for index, member := range asked {
		if gap := gapOf(given[index], member); gap != "" {
			return gap
		}
	}

	return ""
}

func (comparison *functionComparison) fieldsGap(
	source, asked *shape, gapOf func(source, asked *shape) string,
) string {
	static := comparison.analyzer.staticFields(source)

	return firstGap(asked.fields, func(declared *field) string {
		found := fieldsUnder(source, declared.name)
		if member := fieldNamed(static, declared.name); member != nil {
			found = append(found, member.shape)
		}

		switch {
		case len(found) > settings.EmptyLength:
			return gapOf(comparison.analyzer.intersectionOf(found), declared.shape)
		case declared.optional && !comparison.leavesOut:
			return ""
		default:
			return comparison.unknownGap(declared.shape)
		}
	})
}

// indexedGap compares the values under the keys of an index signature.
func (comparison *functionComparison) indexedGap(
	source, asked *shape, gapOf func(source, asked *shape) string,
) string {
	switch {
	case asked.indexed == nil:
		return ""
	case source.indexed != nil:
		return gapOf(source.indexed, asked.indexed)
	case comparison.leavesOut:
		return comparison.unknownGap(asked.indexed)
	default:
		return firstGap(source.fields, func(given *field) string { return gapOf(given.shape, asked.indexed) })
	}
}

// unknownGap is the gap to a type when nothing shows what the value has there. A function type without
// a condition has one, too: the function can ask for more than the type passes.
func (comparison *functionComparison) unknownGap(asked *shape) string {
	if comparison.analyzer.cannotBeBroken(asked) {
		return ""
	}

	return typeGap
}

// cannotBeBroken reports whether no value can break a type: nothing in it has a condition, and its functions
// get neither an argument nor an object as this, so that they cannot ask for more than their callers give.
func (analyzer *Analyzer) cannotBeBroken(asked *shape) bool {
	return !analyzer.canBeBroken(asked, map[*shape]bool{})
}

// canBeBroken is the opposite of cannotBeBroken, with the types that were looked at.
func (analyzer *Analyzer) canBeBroken(asked *shape, seen map[*shape]bool) bool {
	return analyzer.remembered(analyzer.breakable, asked, seen, func() bool {
		isBroken := func(part *shape) bool { return analyzer.canBeBroken(part, seen) }

		return !analyzer.isContractFree(asked, map[*shape]bool{}) || isBroken(analyzer.structureOf(asked)) ||
			slices.ContainsFunc(analyzer.calledFunctions(asked), func(function *shape) bool {
				result, known := analyzer.functionResult(function)
				needed, listed := analyzer.neededParameters(function.signature)

				return !listed || len(needed) > settings.EmptyLength || statedThis(function.signature) != nil ||
					known && isBroken(result)
			}) || asked.indexed != nil && isBroken(asked.indexed) || slices.ContainsFunc(shapesIn(asked), isBroken)
	})
}

// statesThis reports whether a function in a type states what this is in it.
func (analyzer *Analyzer) statesThis(current *shape, seen map[*shape]bool) bool {
	if current == nil {
		return false
	}

	return analyzer.remembered(analyzer.withThis, current, seen, func() bool {
		isStated := func(part *shape) bool { return analyzer.statesThis(part, seen) }

		return slices.ContainsFunc(analyzer.calledFunctions(current), func(function *shape) bool {
			return statedThis(function.signature) != nil
		}) || current.indexed != nil && isStated(current.indexed) || slices.ContainsFunc(shapesIn(current), isStated)
	})
}

// hasNoFunctionWithin reports whether no function type stands in a type.
func (analyzer *Analyzer) hasNoFunctionWithin(declared *shape) bool {
	return !analyzer.hasFunctionWithin(declared, map[*shape]bool{})
}

func (analyzer *Analyzer) hasFunctionWithin(declared *shape, seen map[*shape]bool) bool {
	return analyzer.remembered(analyzer.withFunction, declared, seen, func() bool {
		isCalled := func(part *shape) bool { return analyzer.hasFunctionWithin(part, seen) }

		return len(analyzer.calledFunctions(declared)) > settings.EmptyLength ||
			declared.indexed != nil && isCalled(declared.indexed) ||
			declared.packaged != nil && isCalled(analyzer.structureOf(declared)) ||
			slices.ContainsFunc(shapesIn(declared), isCalled)
	})
}

// askedFunctions is the type that a parameter asks of an argument, as far as functions stand in it:
// what its type parameters stand for is read from the object of the method and from the other
// arguments, too.
func (prover *prover) askedFunctions(declared *shape, parameter, argument *shimast.Node) *shape {
	analyzer, callee, call := prover.analyzer, parameter.Parent, callOfArgument(argument)
	if analyzer.hasNoFunctionWithin(declared) {
		return declared
	}

	fold := prover.foldOf(call, callee, argument)
	if fold != nil {
		parameter, callee = fold.parameter, fold.parameter.Parent
	}

	stands := prover.libraryArguments(call, callee)
	prover.obligateCallbackElements(stands, parameter, argument)

	// What no other argument says is what the function itself gives.
	for _, own := range callee.TypeParameters() {
		stands[own.Symbol()] = freeShape()
	}

	maps.Copy(stands, prover.inferredWith(call, callee, callee.TypeParameters(), prover.annotatedType))

	if fold != nil {
		stands[fold.symbol] = prover.obligateStart(fold, argument)
	}

	scopes, _ := prover.callScopes(call, callee)
	for index := range scopes {
		scopes[index] = scopes[index].completedWith(stands)
	}

	return analyzer.passedShape(
		analyzer.intersectionOf(analyzer.shapesWithin(scopes, parameter.Type())), parameter, argument)
}

// completedWith is a scope in which the type parameters without a type have the given ones.
func (scope *typeScope) completedWith(stands map[*shimast.Symbol]*shape) *typeScope {
	completed := scope

	for symbol, passed := range stands {
		if scope == nil || scope.parameters[symbol] == nil {
			completed = completed.inner(symbol, passed)
		}
	}

	return completed
}

// libraryArguments are the type parameters of the collection or the promise that a method of the
// standard library is called on.
func (prover *prover) libraryArguments(call, callee *shimast.Node) map[*shimast.Symbol]*shape {
	stands := map[*shimast.Symbol]*shape{}
	if callee.Parent == nil || callee.Parent.Kind != shimast.KindInterfaceDeclaration ||
		!isStandardLibraryFile(sourceFileOf(callee)) || !isMemberAccess(calleeOf(call)) {
		return stands
	}

	parts := argumentsOfLibraryType(prover.objectType(calleeOf(call).Expression()))
	for index, own := range callee.Parent.TypeParameters() {
		if index < len(parts) {
			stands[prover.analyzer.checker.GetSymbolAtLocation(own.Name())] = parts[index]
		}
	}

	return stands
}

// argumentsOfLibraryType are the type arguments of a list, a Map, a Set or a Promise.
func argumentsOfLibraryType(receiver *shape) []*shape {
	switch {
	case receiver == nil:
		return nil
	case receiver.promised != nil:
		return []*shape{receiver.promised}
	case receiver.isList(), receiver.kind == shapeMap, receiver.kind == shapeSet:
		return receiver.members
	default:
		return nil
	}
}

// calleeOfUnion is the declaration that says what a call of a value of a union type takes and
// gives: TypeScript resolves one member of the union, and at run time the function can be of each.
// It is the one that all of them fulfil. Without one, the arguments have to fit each, and the
// result is not known.
func (prover *prover) calleeOfUnion(call, declaration *shimast.Node, calleeName string) resolvedCallee {
	analyzer := prover.analyzer
	members := analyzer.calledMembers(call)
	isFree := func(member *shape) bool { return analyzer.isContractFree(member, map[*shape]bool{}) }

	if len(members) <= singleMember || all(members, isFree) {
		return resolvedCallee{declaration: declaration, reason: "", possible: nil}
	}

	var possible []*shimast.Node

	for _, signature := range functionsIn(newShape(shapeUnion, calleeName, members...)) {
		called := analyzer.calledDeclaration(signature.signature)
		if analyzer.allFulfil(members, signature) {
			return resolvedCallee{declaration: cmp.Or(called, declaration), reason: "", possible: nil}
		}

		if called != nil {
			possible = append(possible, called)
		}
	}

	return resolvedCallee{
		declaration: nil, possible: possible,
		reason: calleeName + "(...), which can be functions with different conditions",
	}
}

// calledDeclaration is the declaration with the parameters that a call of a function fills: of a class
// its constructor, or the one that it inherits, and nil when neither is written.
func (analyzer *Analyzer) calledDeclaration(function *shimast.Node) *shimast.Node {
	if !isClassLike(function) {
		return function
	}

	constructor, _ := analyzer.inheritedConstructor(function)

	return constructor
}

// allFulfil reports whether each function keeps the conditions of a signature.
func (analyzer *Analyzer) allFulfil(functions []*shape, signature *shape) bool {
	return all(functions, func(function *shape) bool {
		return analyzer.newFunctionComparison().signaturesGap(function, signature) == ""
	})
}

// calledMembers are the members of the union type that the callee of a call has.
func (analyzer *Analyzer) calledMembers(call *shimast.Node) []*shape {
	called := analyzer.checker.GetTypeAtLocation(calleeOf(call))
	if called == nil || called.Flags()&shimchecker.TypeFlagsUnion == noFlags {
		return nil
	}

	return slices.DeleteFunc(flattened(analyzer.shownFunctions(called)), func(member *shape) bool {
		return member.kind != shapeFunction
	})
}
