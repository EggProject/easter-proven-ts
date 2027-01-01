package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScript lets any stand for every type, also inside of another one: an any[] is stored as a
// number[] and a Promise<any> as a Promise<number>
// (https://www.typescriptlang.org/docs/handbook/type-compatibility.html). Nothing checks such a part
// then. Where a whole value is any, its mark says so (uncheckedvalues.go).

// anySearch looks for the parts of a value that are any where the type of its place says more.
type anySearch struct {
	analyzer *Analyzer
	// place is the expression whose value is stored.
	place *shimast.Node
	// open are the pairs that are compared now, which ends the search in a type that refers to itself.
	open map[anyPair]bool
}

type anyPair struct {
	declared *shape
	given    *shimchecker.Type
}

// hidesAny reports whether a part of a stored expression is any where its place has another type.
func (analyzer *Analyzer) hidesAny(declared *shape, stored *shimast.Node) bool {
	search := anySearch{analyzer: analyzer, place: stored, open: map[anyPair]bool{}}

	return search.inExpression(declared, stored)
}

// inExpression looks into the literals that are written in place one part at a time, as the obligations do.
func (search *anySearch) inExpression(declared *shape, stored *shimast.Node) bool {
	inner, _ := optionalInner(declared)
	stored = skipOuter(stored)

	switch stored.Kind {
	case shimast.KindSpreadElement:
		// A spread argument goes to a rest parameter, whose type is that of all arguments.
		inner = onlyMember(inner, shapeArray)

		return inner.kind == shapeArray && search.inSpreadList(inner.element(), stored)
	case shimast.KindNewExpression:
		// An empty Map or Set without type arguments has the type Map<any, any>, and holds nothing.
		return len(stored.Arguments()) > settings.EmptyLength && search.inValue(inner, stored)
	case shimast.KindObjectLiteralExpression:
		return search.inObject(onlyMember(inner, shapeObject), stored)
	case shimast.KindArrayLiteralExpression:
		return search.inList(onlyMember(inner, shapeArray), stored)
	default:
		return search.inValue(inner, stored)
	}
}

// inObject looks into the parts of an object literal.
func (search *anySearch) inObject(declared *shape, literal *shimast.Node) bool {
	for position, property := range literal.Properties() {
		if search.inProperty(declared, property) || property.Kind == shimast.KindSpreadAssignment &&
			search.inSpreadObject(declared, property, literal.Properties()[position+singleMember:]) {
			return true
		}
	}

	return false
}

// inList looks into the elements of an array literal.
func (search *anySearch) inList(declared *shape, literal *shimast.Node) bool {
	return declared.kind == shapeArray && slices.ContainsFunc(literal.Elements(), func(element *shimast.Node) bool {
		if isSpread(element) {
			return search.inSpreadList(declared.element(), element)
		}

		return search.inExpression(declared.element(), element)
	})
}

// inValue looks into the type of an expression. One that is any itself has a mark.
func (search *anySearch) inValue(declared *shape, stored *shimast.Node) bool {
	given := search.analyzer.checker.GetTypeAtLocation(stored)

	return given != nil && given.Flags()&shimchecker.TypeFlagsAnyOrUnknown == noFlags && search.inType(declared, given)
}

// inProperty looks into one field of an object literal.
func (search *anySearch) inProperty(declared *shape, property *shimast.Node) bool {
	written, found := declared.field(nameOfMember(property))
	if !found {
		return false
	}

	switch property.Kind {
	case shimast.KindPropertyAssignment:
		return search.inExpression(written.shape, property.Initializer())
	case shimast.KindShorthandPropertyAssignment:
		return search.inExpression(written.shape, property.Name())
	default:
		return false
	}
}

// inSpreadList looks into what a spread element adds to a list. The list does not have the mark of it.
func (search *anySearch) inSpreadList(element *shape, spread *shimast.Node) bool {
	given := search.analyzer.checker.GetTypeAtLocation(skipOuter(spread.Expression()))
	if given == nil {
		return false
	}

	if isUntyped(given) {
		return search.inType(element, given)
	}

	return slices.ContainsFunc(typeParts(given), func(part *shimchecker.Type) bool {
		return search.inElements(element, part)
	})
}

// inElements looks into what a list, a Set or another object that can be walked gives.
func (search *anySearch) inElements(element *shape, given *shimchecker.Type) bool {
	if added := search.analyzer.checker.GetNumberIndexType(given); added != nil {
		return search.inType(element, added)
	}

	arguments := search.analyzer.typeArguments(given)
	if len(arguments) == settings.EmptyLength || given.Symbol() == nil {
		return false
	}

	isWalked := isReadAsList(given.Symbol().Name()) || givesElements(given.Symbol().Name()) ||
		isStandardType(given, setTypeName) || isStandardType(given, readonlySetTypeName)

	return isWalked && search.inType(element, arguments[settings.FirstElement])
}

// inSpreadObject looks into the fields that a spread object adds to a literal, and that no later part of
// the literal writes over.
func (search *anySearch) inSpreadObject(declared *shape, spread *shimast.Node, later []*shimast.Node) bool {
	given := search.analyzer.checker.GetTypeAtLocation(skipOuter(spread.Expression()))
	if given == nil || declared.kind != shapeObject {
		return false
	}

	added := *declared
	added.fields = slices.DeleteFunc(slices.Clone(declared.fields), func(one *field) bool {
		return slices.ContainsFunc(later, func(property *shimast.Node) bool {
			return search.writes(property, one.name)
		})
	})

	if isUntyped(given) {
		return slices.ContainsFunc(added.fields, func(one *field) bool { return search.inType(one.shape, given) })
	}

	return slices.ContainsFunc(typeParts(given), func(part *shimchecker.Type) bool {
		return added.indexed != nil && search.inIndexed(added.indexed, part) || search.inFields(&added, part)
	})
}

// writes reports whether a part of an object literal always writes a field.
func (search *anySearch) writes(property *shimast.Node, name string) bool {
	if property.Kind != shimast.KindSpreadAssignment {
		return nameOfMember(property) == name
	}

	given := search.analyzer.checker.GetTypeAtLocation(property.Expression())
	if given == nil || isUntyped(given) {
		return false
	}

	written := search.analyzer.checker.GetPropertyOfType(given, name)

	return written != nil && written.Flags()&shimast.SymbolFlagsOptional == noFlags
}

// inType reports whether a type has any where a shape asks for something.
func (search *anySearch) inType(declared *shape, given *shimchecker.Type) bool {
	inner, _ := optionalInner(declared)
	if !search.analyzer.asksForType(inner, search.place) {
		return false
	}

	if given.Flags()&shimchecker.TypeFlagsAny != noFlags {
		return true
	}

	pair := anyPair{declared: inner, given: given}
	if search.open[pair] {
		return false
	}

	search.open[pair] = true

	return slices.ContainsFunc(typeParts(given), func(part *shimchecker.Type) bool {
		return search.inPart(inner, part)
	})
}

// asksForType reports whether a type at a place does not take every value. A type parameter of a called
// function takes any, and one of the function around the place does not.
func (analyzer *Analyzer) asksForType(current *shape, place *shimast.Node) bool {
	switch {
	case current.kind == shapeNonNullish && analyzer.isLibraryArgument(place):
		return false
	case current.kind != shapeAnything || current.indexed != nil || current.promised != nil || current.walked != nil:
		return true
	case !current.unresolved || current.written == nil:
		return false
	default:
		return !analyzer.namesOpen(current.written, func(parameter *shimast.Node) bool {
			return !isInside(place, parameter.Parent)
		})
	}
}

func (analyzer *Analyzer) isLibraryArgument(place *shimast.Node) bool {
	return place.Parent.Kind == shimast.KindCallExpression && analyzer.declaredInStandardLibrary(place.Parent)
}

// inPart is inType for a type that is no union.
func (search *anySearch) inPart(declared *shape, given *shimchecker.Type) bool {
	arguments := search.analyzer.typeArguments(given)

	switch {
	case declared.promised != nil:
		return (isStandardType(given, promiseTypeName) || isStandardType(given, promiseLikeName)) &&
			search.inArguments([]*shape{declared.promised}, arguments)
	case declared.walked != nil:
		return search.inElements(declared.walked, given)
	case isStandardType(given, promiseTypeName):
		// A function that gives back a promise is compared by what the promise gives.
		return search.inArguments([]*shape{declared}, arguments)
	default:
		return declared.indexed != nil && search.inIndexed(declared.indexed, given) ||
			search.inMembers(declared, given, arguments)
	}
}

// inMembers looks into the parts that the kind of a shape has.
func (search *anySearch) inMembers(
	declared *shape, given *shimchecker.Type, arguments []*shimchecker.Type,
) bool {
	switch declared.kind {
	case shapeArray:
		return search.inElements(declared.element(), given)
	case shapeTuple, shapeMap, shapeSet:
		return search.inArguments(declared.members, arguments)
	case shapeObject:
		return search.inFields(declared, given)
	case shapeFunction:
		return search.inResult(declared, given)
	case shapeUnion:
		return search.inUnion(declared, given)
	default:
		return false
	}
}

// inUnion looks into the members of a union. One that the whole value fits into without any is enough.
func (search *anySearch) inUnion(declared *shape, given *shimchecker.Type) bool {
	isList := search.analyzer.checker.GetNumberIndexType(given) != nil
	hides := false

	for _, member := range flattened(declared) {
		switch {
		case search.inType(member, given):
			hides = true
		case member.kind == shapeArray && isList,
			member.kind == shapeObject && all(member.fields, func(one *field) bool {
				return one.optional || search.analyzer.checker.GetPropertyOfType(given, one.name) != nil
			}):
			return false
		default:
		}
	}

	return hides
}

// onlyMember is the member of a union that has a kind, when there is one, or the whole type.
func onlyMember(declared *shape, kind shapeKind) *shape {
	members := slices.DeleteFunc(flattened(declared), func(member *shape) bool { return member.kind != kind })
	if len(members) == singleMember {
		return members[settings.FirstElement]
	}

	return declared
}

// inIndexed compares the values under the keys that a type does not name.
func (search *anySearch) inIndexed(declared *shape, given *shimchecker.Type) bool {
	for _, indexed := range shimchecker.Checker_getIndexInfosOfType(search.analyzer.checker, given) {
		if search.inType(declared, indexed.ValueType()) {
			return true
		}
	}

	return false
}

// inArguments compares the type arguments of a generic type with the parts of a shape.
func (search *anySearch) inArguments(members []*shape, arguments []*shimchecker.Type) bool {
	for index, member := range members {
		if index < len(arguments) && search.inType(member, arguments[index]) {
			return true
		}
	}

	return false
}

// inResult compares what a function gives back.
func (search *anySearch) inResult(declared *shape, given *shimchecker.Type) bool {
	if declared.signature == nil {
		return false
	}

	result := declared.signature.Type()
	if result == nil || result.Kind == shimast.KindVoidKeyword {
		return false
	}

	asked, kind := search.analyzer.shapeWithin(declared.scope, result), shimchecker.SignatureKindCall
	if declared.signature.Kind == shimast.KindConstructorType {
		kind = shimchecker.SignatureKindConstruct
	}

	for _, signature := range shimchecker.Checker_getSignaturesOfType(search.analyzer.checker, given, kind) {
		if search.inType(asked, shimchecker.Checker_getReturnTypeOfSignature(search.analyzer.checker, signature)) {
			return true
		}
	}

	return false
}

// inFields compares the fields of an object with those that its place declares.
func (search *anySearch) inFields(declared *shape, given *shimchecker.Type) bool {
	return slices.ContainsFunc(declared.fields, func(one *field) bool {
		current := search.analyzer.checker.GetPropertyOfType(given, one.name)

		return current != nil &&
			search.inType(one.shape, shimchecker.Checker_getTypeOfSymbol(search.analyzer.checker, current))
	})
}

func isStandardType(current *shimchecker.Type, name string) bool {
	return current.Symbol() != nil && current.Symbol().Name() == name &&
		len(current.Symbol().Declarations()) > settings.EmptyLength &&
		isStandardLibraryFile(sourceFileOf(current.Symbol().Declarations()[settings.FirstElement]))
}

// obligateNoAny records that no part of a stored expression is any where its place has another type.
func (prover *prover) obligateNoAny(declared *shape, where place) {
	if prover.analyzer.hidesAny(declared, where.node) {
		prover.obligateUnknown(declared, where, where.target.what(where.path)+partsUncheckedReason)
	}
}

// obligateStatedType is obligateNoAny for the functions of the library that give back their argument, or
// what it holds, under a type that the call states: Promise.resolve<number[]>(list).
func (prover *prover) obligateStatedType(call *shimast.Node) {
	stated := call.TypeArguments()
	if len(stated) != singleArgument || !prover.analyzer.declaredInStandardLibrary(call) {
		return
	}

	declaration := prover.analyzer.checker.GetResolvedSignature(call).Declaration()
	function := standardFunctionOf(declaration)

	declared := prover.analyzer.shapeOf(stated[settings.FirstElement])

	switch isNew := call.Kind == shimast.KindNewExpression; {
	case function.name == fromMethod, takesIterable(declaration):
		declared = arrayShape(declared)
	case function.owner != promiseConstructor && (!isNew || function.owner != arrayConstructor):
		return
	default:
	}

	prover.obligateStatedArguments(call, declared)
}

// obligateStatedArguments is obligateStatedType for the arguments of a call.
func (prover *prover) obligateStatedArguments(call *shimast.Node, declared *shape) {
	for index, argument := range call.Arguments() {
		where := prover.storedPlace(argument, "argument "+strconv.Itoa(index+singleArgument), call)

		if prover.analyzer.copiesAny(declared, argument) {
			prover.obligateUnknown(declared, where, where.target.what("")+partsUncheckedReason)
		} else {
			prover.obligateNoAny(declared, where)
		}
	}
}

// copiesAny reports whether Array.from gets an array literal that has an element which is any. It gives back a
// new list, so that no other place gets the element itself.
func (analyzer *Analyzer) copiesAny(declared *shape, argument *shimast.Node) bool {
	list, copying := skipOuter(argument), analyzer.checker.GetResolvedSignature(argument.Parent)
	if standardFunctionOf(copying.Declaration()).name != fromMethod {
		return false
	}

	return declared.kind == shapeArray && analyzer.asksForType(declared.element(), list) &&
		list.Kind == shimast.KindArrayLiteralExpression &&
		slices.ContainsFunc(list.Elements(), func(element *shimast.Node) bool {
			return !isSpread(element) &&
				analyzer.checker.GetTypeAtLocation(element).Flags()&shimchecker.TypeFlagsAny != noFlags
		})
}

// takesIterable reports whether a function of the library takes an iterable of what its type argument says, as
// one of the two declarations of Promise.all does.
func takesIterable(declaration *shimast.Node) bool {
	parameters := declaration.Parameters()
	if len(parameters) == settings.EmptyLength || parameters[settings.FirstElement].Type() == nil {
		return false
	}

	written := parameters[settings.FirstElement].Type()

	return written.Kind == shimast.KindTypeReference && isReadAsList(referencedName(written).Text()) &&
		len(declaration.TypeParameters()) == singleArgument
}

// obligateGivenAny records that a function which a call runs gets the types that it states, where the
// call gives it a part of an object that is any: list.map((price: number): number => price) of an any[].
// What the callback of then gets is compared with the promise itself (settledExpression).
func (prover *prover) obligateGivenAny(call *shimast.Node) {
	for _, argument := range call.Arguments() {
		if !prover.analyzer.isCallable(argument) || prover.followsSettled(argument) {
			continue
		}

		if given := prover.analyzer.anyParameters(argument); len(given) > settings.EmptyLength {
			prover.obligateParametersOfAll(argument, given)
		}
	}
}

// obligateParametersOfAll records what each function takes that an argument can be.
func (prover *prover) obligateParametersOfAll(argument *shimast.Node, given []int) {
	for _, function := range prover.analyzer.calledFunctions(prover.objectType(argument)) {
		prover.obligateParameters(argument, function, given)
	}
}

// anyParameters are the positions at which a call gives any to one of its arguments.
func (analyzer *Analyzer) anyParameters(argument *shimast.Node) []int {
	expected := analyzer.checker.GetContextualType(argument, noFlags)
	if expected == nil {
		return nil
	}

	var positions []int

	for _, signature := range shimchecker.Checker_getSignaturesOfType(
		analyzer.checker, analyzer.checker.GetNonNullableType(expected), shimchecker.SignatureKindCall) {
		for index, parameter := range signature.Parameters() {
			if analyzer.becomesAny(parameter) {
				positions = append(positions, index)
			}
		}
	}

	return positions
}

// becomesAny reports whether a parameter is any through a type argument. One that is written as any says
// itself that nothing is known.
func (analyzer *Analyzer) becomesAny(parameter *shimast.Symbol) bool {
	written := parameter.ValueDeclaration()

	return written != nil && written.Type() != nil && written.Type().Kind != shimast.KindAnyKeyword &&
		shimchecker.Checker_getTypeOfSymbol(analyzer.checker, parameter).Flags()&shimchecker.TypeFlagsAny != noFlags
}

// obligateParameters records what one function takes at the positions that are any.
func (prover *prover) obligateParameters(argument *shimast.Node, function *shape, given []int) {
	needed, _ := prover.analyzer.neededParameters(function.signature)

	for _, index := range given {
		if index >= len(needed) || needed[index].Type() == nil {
			continue
		}

		asked := prover.analyzer.shapeWithin(function.scope, needed[index].Type())
		if !prover.analyzer.asksForType(asked, needed[index].Name()) {
			continue
		}

		name := nodeText(sourceFileOf(needed[index]), needed[index].Name())
		prover.obligateUnknown(asked, place{
			node: argument,
			target: target("parameter "+name+" of the callback of "+
				nodeText(prover.file, argument.Parent.Expression()), "", name, equalsText),
			path: "", condition: nil, optional: false, written: false,
		}, "what the call gives it"+uncheckedReason)

		return
	}
}
