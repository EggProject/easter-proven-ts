package analyze

import (
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The comparison of two types for a number that stands where the other has an enum.

// enumSearch looks for a number that stands where a type has an enum.
type enumSearch struct {
	*typeSearch

	pairs map[typePair]bool
}

func (analyzer *Analyzer) newEnumSearch() *enumSearch {
	return &enumSearch{typeSearch: analyzer.newTypeSearch(), pairs: map[typePair]bool{}}
}

// isNumberIn reports whether a value of the given type can have a number where the
// expected type has an enum. TypeScript accepted the value already, so the two have
// the same form. The answer for types without an end is yes.
func (search *enumSearch) isNumberIn(given, expected *shimchecker.Type) bool {
	pair := typePair{first: given, second: expected}
	if !search.analyzer.haveEnum(pair) {
		return false
	}

	known, found := search.analyzer.enumPairs[pair]
	if found || search.pairs[pair] {
		return known
	}

	isOutermost := len(search.pairs) == settings.EmptyLength
	search.pairs[pair] = true
	search.enter(given)
	search.enter(expected)

	isNumber := !search.isEndless() &&
		slices.ContainsFunc(search.analyzer.valuesOf(given), func(member *shimchecker.Type) bool {
			return search.isMemberIn(member, search.analyzer.valuesOf(expected))
		})

	if search.isEndless() {
		return true
	}

	if isNumber {
		search.analyzer.enumPairs[pair] = true
	} else if isOutermost {
		// Inside of a circle a no still waits for the types around it.
		search.keepWithout()
	}

	return isNumber
}

// keepWithout remembers that no number stands where an enum does in the compared pairs,
// but for those that have an answer.
func (search *enumSearch) keepWithout() {
	for compared := range search.pairs {
		if !search.analyzer.enumPairs[compared] {
			search.analyzer.enumPairs[compared] = false
		}
	}
}

// isMemberIn is isNumberIn for one type of a union and the types of another.
func (search *enumSearch) isMemberIn(member *shimchecker.Type, places []*shimchecker.Type) bool {
	if member.Flags()&shimchecker.TypeFlagsNumber != noFlags {
		return slices.ContainsFunc(places, isEnumNumber) && !slices.ContainsFunc(places, takesEveryNumber)
	}

	return isTypeOfObject(member) && slices.ContainsFunc(places, func(place *shimchecker.Type) bool {
		return isTypeOfObject(place) && search.isInObject(member, place) &&
			(len(places) == singleMember || search.analyzer.checker.IsTypeAssignableTo(member, place))
	})
}

func isTypeOfObject(current *shimchecker.Type) bool {
	return current.Flags()&shimchecker.TypeFlagsObject != noFlags
}

// valuesOf are the types of the values that a type stands for: for a type parameter, also for
// one in a union, those of what it extends. The parts of an intersection stand on their own: in
// what Object.assign({}, item, { level: value }) gives, TypeScript calls the level a Level.
func (analyzer *Analyzer) valuesOf(current *shimchecker.Type) []*shimchecker.Type {
	if current.Flags()&shimchecker.TypeFlagsInstantiable != noFlags {
		constraint := analyzer.checker.GetBaseConstraintOfType(current)
		if constraint == nil || constraint.Flags()&shimchecker.TypeFlagsInstantiable != noFlags {
			return []*shimchecker.Type{current}
		}

		current = constraint
	}

	if current.Flags()&shimchecker.TypeFlagsUnionOrIntersection == noFlags {
		return []*shimchecker.Type{current}
	}

	var values []*shimchecker.Type
	for _, member := range current.Types() {
		values = append(values, analyzer.valuesOf(member)...)
	}

	return values
}

// takesEveryNumber reports whether a type is number, a type parameter that extends nothing, or
// an enum with a member whose value the compiler does not compute.
func takesEveryNumber(current *shimchecker.Type) bool {
	const everything = shimchecker.TypeFlagsNumber | shimchecker.TypeFlagsEnum | shimchecker.TypeFlagsAnyOrUnknown |
		shimchecker.TypeFlagsTypeParameter

	return current.Flags()&everything != noFlags ||
		current.Flags()&shimchecker.TypeFlagsEnumLiteral != noFlags &&
			current.Flags()&shimchecker.TypeFlagsNumberLiteral != noFlags && !isEnumNumber(current)
}

// isInObject is isNumberIn for two types of objects.
func (search *enumSearch) isInObject(given, expected *shimchecker.Type) bool {
	switch {
	case isLibraryType(given) && isLibraryType(expected):
		return search.isInArguments(given, expected)
	case search.analyzer.listTheSame(given, expected):
		return false
	default:
	}

	return search.isInFields(given, expected) || search.isUnderKeys(given, expected) ||
		search.isInSignatures(given, expected)
}

// listTheSame reports whether two types are of one generic declaration and differ in no
// type argument with an enum. Where they do, the members are compared: an argument can
// stand for what a function gets, and then number is right for the enum, and not the other
// way around.
func (analyzer *Analyzer) listTheSame(given, expected *shimchecker.Type) bool {
	if given.Symbol() == nil || given.Symbol() != expected.Symbol() || shimchecker.IsTupleType(expected) {
		return false
	}

	own, asked := analyzer.typeArguments(given), analyzer.typeArguments(expected)
	if len(asked) == settings.EmptyLength || len(own) != len(asked) {
		return false
	}

	for position := range asked {
		if analyzer.haveEnum(typePair{first: own[position], second: asked[position]}) {
			return false
		}
	}

	return true
}

// isInArguments is isNumberIn for the type arguments of two types. Those of the library
// that fit one another list the same values in the same order, such as Map and
// ReadonlyMap, or both can be iterated. Their methods are not compared: a method such as
// flatMap makes a new type at every step.
func (search *enumSearch) isInArguments(given, expected *shimchecker.Type) bool {
	givenArguments, arguments := search.analyzer.typeArguments(given), search.analyzer.typeArguments(expected)

	for position := range min(len(givenArguments), len(arguments)) {
		if search.isNumberIn(givenArguments[position], arguments[position]) {
			return true
		}
	}

	return given.Symbol() != expected.Symbol() && slices.ContainsFunc(search.analyzer.iterated(expected),
		func(element *shimchecker.Type) bool { return search.isInList(given, element) })
}

// isLibraryType reports whether a type is a class or an interface of the standard
// library, and no tuple.
func isLibraryType(current *shimchecker.Type) bool {
	return !shimchecker.IsTupleType(current) && inStandardLibrary(current.Symbol()) &&
		current.Symbol().Flags()&(shimast.SymbolFlagsInterface|shimast.SymbolFlagsClass) != noFlags
}

func (search *enumSearch) isInFields(given, expected *shimchecker.Type) bool {
	analyzer := search.analyzer

	return slices.ContainsFunc(analyzer.askedFields(expected), func(field *shimast.Symbol) bool {
		asked := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, field)

		if own := analyzer.checker.GetPropertyOfType(given, field.Name()); own != nil {
			return search.isNumberIn(shimchecker.Checker_getTypeOfSymbol(analyzer.checker, own), asked)
		}

		return analyzer.isArrayLike(given) && search.isInList(given, asked)
	})
}

// askedFields are the fields of a type, for a list its elements alone.
func (analyzer *Analyzer) askedFields(expected *shimchecker.Type) []*shimast.Symbol {
	fields := shimchecker.Checker_getPropertiesOfType(analyzer.checker, expected)
	if !analyzer.isArrayLike(expected) {
		return fields
	}

	return slices.DeleteFunc(slices.Clone(fields), func(field *shimast.Symbol) bool {
		_, isPosition := finiteLiteral(field.Name())

		return !isPosition
	})
}

// isInList is isNumberIn for what a value gives when it is iterated, and the type of one
// place.
func (search *enumSearch) isInList(list, expected *shimchecker.Type) bool {
	return slices.ContainsFunc(search.analyzer.iterated(list), func(element *shimchecker.Type) bool {
		return search.isNumberIn(element, expected)
	})
}

// iterated are the types of what a value gives when it is iterated: the values under the
// index of an array, and for another object the first type argument of its iterator.
func (analyzer *Analyzer) iterated(list *shimchecker.Type) []*shimchecker.Type {
	var elements []*shimchecker.Type

	for _, member := range membersOfUnion(list) {
		if analyzer.isArrayLike(member) {
			elements = append(elements, analyzer.typesUnderKeys(member)...)
		} else {
			elements = append(elements, analyzer.steppedThrough(member)...)
		}
	}

	return elements
}

func (analyzer *Analyzer) steppedThrough(current *shimchecker.Type) []*shimchecker.Type {
	var elements []*shimchecker.Type

	for _, method := range slices.DeleteFunc(
		slices.Clone(shimchecker.Checker_getPropertiesOfType(analyzer.checker, current)),
		func(member *shimast.Symbol) bool { return !isIteratorMethod(member) },
	) {
		stepping := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, method)
		for _, signature := range analyzer.callSignatures(stepping) {
			made := analyzer.typeArguments(shimchecker.Checker_getReturnTypeOfSignature(analyzer.checker, signature))
			elements = append(elements, made[:min(len(made), singleMember)]...)
		}
	}

	return elements
}

func (analyzer *Analyzer) typesUnderKeys(current *shimchecker.Type) []*shimchecker.Type {
	indexes := shimchecker.Checker_getIndexInfosOfType(analyzer.checker, current)

	values := make([]*shimchecker.Type, settings.EmptyLength, len(indexes))
	for _, index := range indexes {
		values = append(values, index.ValueType())
	}

	return values
}

// isUnderKeys is isNumberIn for the values under the keys that the expected type lists.
func (search *enumSearch) isUnderKeys(given, expected *shimchecker.Type) bool {
	checker := search.analyzer.checker

	values := search.analyzer.typesUnderKeys(given)
	if !search.analyzer.isArrayLike(given) {
		for _, field := range shimchecker.Checker_getPropertiesOfType(checker, given) {
			values = append(values, shimchecker.Checker_getTypeOfSymbol(checker, field))
		}
	}

	return slices.ContainsFunc(search.analyzer.typesUnderKeys(expected), func(asked *shimchecker.Type) bool {
		return slices.ContainsFunc(values, func(value *shimchecker.Type) bool {
			return search.isNumberIn(value, asked)
		})
	})
}

// isInSignatures is isNumberIn for what a function gives, and the other way around for
// what it gets. One overload that fits is enough.
func (search *enumSearch) isInSignatures(given, expected *shimchecker.Type) bool {
	checker := search.analyzer.checker

	for _, kind := range []shimchecker.SignatureKind{
		shimchecker.SignatureKindCall, shimchecker.SignatureKindConstruct,
	} {
		own := shimchecker.Checker_getSignaturesOfType(checker, given, kind)
		if len(own) > settings.EmptyLength && slices.ContainsFunc(
			shimchecker.Checker_getSignaturesOfType(checker, expected, kind),
			func(asked *shimchecker.Signature) bool {
				return all(own, func(signature *shimchecker.Signature) bool {
					return search.isInCall(signature, asked)
				})
			}) {
			return true
		}
	}

	return false
}

func (search *enumSearch) isInCall(given, asked *shimchecker.Signature) bool {
	checker := search.analyzer.checker

	if search.isNumberIn(shimchecker.Checker_getReturnTypeOfSignature(checker, given),
		shimchecker.Checker_getReturnTypeOfSignature(checker, asked)) {
		return true
	}

	if given.Declaration() == nil || isStandardLibraryFile(sourceFileOf(given.Declaration())) {
		return false
	}

	for position := range max(len(given.Parameters()), len(asked.Parameters())) {
		if search.isNumberIn(search.analyzer.takenAt(asked, position), search.analyzer.takenAt(given, position)) {
			return true
		}
	}

	return false
}

// takenAt is the type of the argument that a function takes at a position, also through a
// rest parameter, or nil.
func (analyzer *Analyzer) takenAt(signature *shimchecker.Signature, position int) *shimchecker.Type {
	parameters := signature.Parameters()

	single := len(parameters)
	if signature.HasRestParameter() {
		single--
	}

	if position < single {
		return shimchecker.Checker_getTypeOfSymbol(analyzer.checker, parameters[position])
	}

	if single == len(parameters) {
		return nil
	}

	return analyzer.typeAtPosition(
		shimchecker.Checker_getTypeOfSymbol(analyzer.checker, parameters[single]), position-single)
}

// typeAtPosition is the type of one element of the list that a rest parameter gets, or nil.
func (analyzer *Analyzer) typeAtPosition(rest *shimchecker.Type, position int) *shimchecker.Type {
	if shimchecker.IsTupleType(rest) {
		if element := analyzer.checker.GetPropertyOfType(rest, strconv.Itoa(position)); element != nil {
			return shimchecker.Checker_getTypeOfSymbol(analyzer.checker, element)
		}
	}

	if values := analyzer.typesUnderKeys(rest); len(values) > settings.EmptyLength {
		return values[settings.FirstElement]
	}

	return nil
}

// haveEnum reports whether two types differ and an enum stands in one of them: a function
// gets what the other type gives it.
func (analyzer *Analyzer) haveEnum(pair typePair) bool {
	return pair.first != nil && pair.second != nil && pair.first != pair.second &&
		(analyzer.holdsEnum(pair.second) || analyzer.holdsEnum(pair.first))
}

// holdsEnum reports whether a type has a number of an enum in it.
func (analyzer *Analyzer) holdsEnum(current *shimchecker.Type) bool {
	if known, found := analyzer.enumTypes[current]; found {
		return known
	}

	search := analyzer.newTypeSearch()
	found := search.findsEnum(current)
	analyzer.enumTypes[current] = found

	if !found {
		for part := range search.seen {
			analyzer.enumTypes[part] = false
		}
	}

	return found
}

// findsEnum is holdsEnum for a type that can be a part of itself. The answer for a type
// without an end is yes: the comparison then ends without an answer, too.
func (search *typeSearch) findsEnum(current *shimchecker.Type) bool {
	analyzer := search.analyzer

	switch {
	case current == nil:
		return false
	case analyzer.enumTypes[current]:
		return true
	case slices.ContainsFunc(analyzer.valuesOf(current), isEnumNumber):
		return true
	case search.leaves(current):
		return false
	}

	search.enter(current)

	if search.isEndless() {
		return true
	}

	found := slices.ContainsFunc(analyzer.comparedParts(current), search.findsEnum)
	if found && !search.isEndless() {
		analyzer.enumTypes[current] = true
	}

	return found
}

// comparedParts are the types in a type that isNumberIn can reach: what it is written with,
// what a type parameter extends, and the members of an object that is not of the library.
func (analyzer *Analyzer) comparedParts(current *shimchecker.Type) []*shimchecker.Type {
	parts := analyzer.partsOfType(current)

	switch {
	case current.Flags()&shimchecker.TypeFlagsInstantiable != noFlags:
		return append(parts, analyzer.valuesOf(current)...)
	case isTypeOfObject(current) && !isLibraryType(current):
		return append(parts, analyzer.memberTypes(current)...)
	default:
		return parts
	}
}

// memberTypes are the types of the fields of an object, of the values under its keys, and
// of what it gets and gives as a function.
func (analyzer *Analyzer) memberTypes(current *shimchecker.Type) []*shimchecker.Type {
	symbols := shimchecker.Checker_getPropertiesOfType(analyzer.checker, current)

	parts := analyzer.typesUnderKeys(current)

	for _, signature := range slices.Concat(
		shimchecker.Checker_getSignaturesOfType(analyzer.checker, current, shimchecker.SignatureKindCall),
		shimchecker.Checker_getSignaturesOfType(analyzer.checker, current, shimchecker.SignatureKindConstruct),
	) {
		parts = append(parts, shimchecker.Checker_getReturnTypeOfSignature(analyzer.checker, signature))
		symbols = slices.Concat(symbols, signature.Parameters())
	}

	for _, symbol := range symbols {
		parts = append(parts, shimchecker.Checker_getTypeOfSymbol(analyzer.checker, symbol))
	}

	return parts
}

// isIteratorMethod reports whether a member is the one under Symbol.iterator or
// Symbol.asyncIterator. TypeScript puts the number of the symbol behind the name.
func isIteratorMethod(member *shimast.Symbol) bool {
	return strings.HasPrefix(member.Name(), symbolNamePrefix+"@iterator@") ||
		strings.HasPrefix(member.Name(), symbolNamePrefix+"@asyncIterator@")
}
