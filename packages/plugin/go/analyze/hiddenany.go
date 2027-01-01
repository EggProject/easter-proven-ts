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
	case shimast.KindNewExpression:
		// An empty Map or Set without type arguments has the type Map<any, any>, and holds nothing.
		return len(stored.Arguments()) > settings.EmptyLength && search.inValue(inner, stored)
	case shimast.KindObjectLiteralExpression:
		inner = onlyMember(inner, shapeObject)

		return slices.ContainsFunc(stored.Properties(), func(property *shimast.Node) bool {
			return search.inProperty(inner, property)
		})
	case shimast.KindArrayLiteralExpression:
		inner = onlyMember(inner, shapeArray)

		return inner.kind == shapeArray && slices.ContainsFunc(stored.Elements(), func(element *shimast.Node) bool {
			return !isSpread(element) && search.inExpression(inner.element(), element)
		})
	default:
		return search.inValue(inner, stored)
	}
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
	case current.kind != shapeAnything || current.indexed != nil || current.promised != nil:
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
		return isStandardType(given, promiseTypeName) && search.inArguments([]*shape{declared.promised}, arguments)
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
		element := search.analyzer.checker.GetNumberIndexType(given)

		return element != nil && search.inType(declared.element(), element)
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

	declared := prover.analyzer.shapeOf(stated[settings.FirstElement])

	function := standardFunctionOf(prover.analyzer.checker.GetResolvedSignature(call).Declaration())

	switch {
	case function.name == resolveMethod, call.Kind == shimast.KindNewExpression && function.owner == arrayConstructor:
	case function.name == fromMethod:
		declared = arrayShape(declared)
	default:
		return
	}

	for index, argument := range call.Arguments() {
		prover.obligateNoAny(
			declared,
			prover.storedPlace(argument, "argument "+strconv.Itoa(index+singleArgument), call),
		)
	}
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
