package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/predicate"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// traversalSearch looks for the reason why the traversal of an iterable may not
// come to its end.
type traversalSearch struct {
	analyzer *Analyzer
	// whole is the statement or the expression that holds the traversal.
	whole *shimast.Node
	// generators are the ones whose end is being looked for: one that reads itself
	// is found again.
	generators map[*shimast.Node]bool
	// present are the variables that hold the key of the element that is read.
	present map[*shimast.Symbol]bool
	// reader is the expression that reads an iterator which was made somewhere else.
	reader *shimast.Node
	// lent are the parameters in the code that stand for the iterable itself.
	lent map[*shimast.Symbol]*shimast.Node
	// started are the functions that have run for this traversal before its first element.
	started []startedFunction
	// code runs between two elements.
	code []*shimast.Node
	// others says that code outside of it runs there too.
	others bool
	// isShared says that the code gets the iterable itself under a name that is not known.
	isShared bool
	// longest is the length up to which the code between two elements can make the list longer, or
	// zero.
	longest int
}

// searchParametersName is the class of the platform for the parameters of an address.
const searchParametersName = "URLSearchParams"

// unknownIterator is the reason for an iterable whose iterator is not known.
const unknownIterator = "the code that gives its elements is not known, so it may never say that it is done"

// firstReason is the first reason that is not empty.
func firstReason(reasons ...string) string {
	for _, reason := range reasons {
		if reason != "" {
			return reason
		}
	}

	return ""
}

// endOf is why reading an iterable to its end may not end, or "" when it does.
func (search *traversalSearch) endOf(iterable *shimast.Node) string {
	iterable = skipOuter(iterable)

	switch iterable.Kind {
	case shimast.KindConditionalExpression:
		choice, other := iterable.AsConditionalExpression(), search.withOtherElements()

		return firstReason(other.endOf(choice.WhenTrue), other.endOf(choice.WhenFalse))
	case shimast.KindBinaryExpression:
		if skipsRightSide(iterable.AsBinaryExpression().OperatorToken.Kind) {
			return search.withOtherElements().endOfSides(iterable.AsBinaryExpression())
		}
	case shimast.KindIdentifier:
		return search.endOfNamed(iterable)
	case shimast.KindCallExpression, shimast.KindNewExpression:
		if reason, known := search.endOfMade(iterable); known {
			return reason
		}
	case shimast.KindObjectLiteralExpression:
		return search.endOfLiteral(iterable)
	default:
	}

	return search.endOfValue(iterable, search.analyzer.checker.GetTypeAtLocation(iterable))
}

// endOfNamed is endOf for a name.
func (search *traversalSearch) endOfNamed(name *shimast.Node) string {
	if search.analyzer.namesPairs(name) {
		return ""
	}

	if made := search.analyzer.madeIterator(name); made != nil {
		return search.readBy(name).endOf(made)
	}

	if literal := search.analyzer.literalOfConstant(name); literal != nil {
		return search.readBy(name).endOf(literal)
	}

	return search.endOfValue(name, search.analyzer.checker.GetTypeAtLocation(search.madeBehind(name)))
}

// endOfSides is endOf for a side of an operator such as || and &&.
func (search *traversalSearch) endOfSides(expression *shimast.BinaryExpression) string {
	right := search.endOf(expression.Right)
	if expression.OperatorToken.Kind == shimast.KindAmpersandAmpersandToken {
		// The left side is given only when it counts as false: that is an empty text, or no iterable at all.
		return right
	}

	return firstReason(search.endOf(expression.Left), right)
}

// endOfMade is endOf for a call or a new whose iterator is known.
func (search *traversalSearch) endOfMade(made *shimast.Node) (string, bool) {
	if made.Kind == shimast.KindCallExpression {
		return search.endOfCall(made)
	}

	if search.reader == nil && search.analyzer.makesPairs(made) {
		return "", true
	}

	if method := search.analyzer.ownIterator(made); method != nil {
		return search.readBy(made).inside(method, nil).endOfIterator(method), true
	}

	return "", false
}

// madeIterator is the expression that makes the iterator a constant holds, or
// nil. An array, a Set or a Map is no iterator: its name says who else holds it.
func (analyzer *Analyzer) madeIterator(identifier *shimast.Node) *shimast.Node {
	symbol := analyzer.checker.GetSymbolAtLocation(identifier)
	if symbol == nil {
		return nil
	}

	symbol = analyzer.checker.SkipAlias(symbol)
	if !isConstant(symbol) || symbol.ValueDeclaration().Initializer() == nil ||
		!analyzer.isProjectFile(sourceFileOf(symbol.ValueDeclaration())) {
		return nil
	}

	made := skipOuter(symbol.ValueDeclaration().Initializer())
	isMade := slices.Contains([]shimast.Kind{
		shimast.KindCallExpression, shimast.KindNewExpression, shimast.KindConditionalExpression,
	}, made.Kind)

	if !isMade || slices.ContainsFunc(
		analyzer.collectionsOf(analyzer.checker.GetTypeAtLocation(identifier)),
		func(kind collection) bool { return kind != noCollection },
	) {
		return nil
	}

	return made
}

// endOfCall is endOf for a call whose iterator is known: a generator of the
// project, or a method of the standard library that gives the elements of its
// object.
func (search *traversalSearch) endOfCall(call *shimast.Node) (string, bool) {
	if generator := search.analyzer.calledGenerator(call); generator != nil {
		return search.endOfGenerator(generator, call), true
	}

	if reason, known := search.endOfProjectCall(call); known {
		return reason, true
	}

	return search.endOfLibraryCall(call)
}

// endOfLibraryCall is endOfCall for a method of the standard library.
func (search *traversalSearch) endOfLibraryCall(call *shimast.Node) (string, bool) {
	analyzer := search.analyzer

	returned := analyzer.checker.GetTypeAtLocation(call)
	if !analyzer.callsStandardLibrary(call) || isArrayType(analyzer, returned) {
		return "", false
	}

	if viewed, isView := analyzer.viewOf(call); isView {
		return search.endOf(viewed), true
	}

	callee := skipOuter(call.Expression())
	name := accessedName(callee)

	switch {
	case name == nil:
		return "", false
	case name.Text() == matchAllMethod:
		if !analyzer.matchesPlainly(call) {
			return "", false
		}

		// Each match begins behind the one before.
		search.guardText(callee.Expression())

		return "", true
	case isLazy(name.Text(), returned):
		return search.endOfDerived(call, callee, name.Text()), true
	default:
		return "", false
	}
}

// endOfDerived is endOf for an iterator that a method of another one makes. A
// limited number of elements ends, and every other one ends with its source.
func (search *traversalSearch) endOfDerived(call, callee *shimast.Node, name string) string {
	arguments := call.Arguments()

	switch {
	case name == takeMethod && search.analyzer.isFiniteLimit(arguments):
		return ""
	case name == fromMethod && len(arguments) == singleArgument:
		return search.withOtherElements().endOf(arguments[settings.FirstArgument])
	default:
	}

	inner := search.withOtherElements()
	inner.code = append(slices.Clone(search.code), arguments...)

	if name != flatMapMethod {
		return inner.endOf(callee.Expression())
	}

	if reason := inner.endOfMapped(arguments); reason != "" {
		return reason
	}

	return inner.endOf(callee.Expression())
}

// isFiniteLimit reports whether the only argument of take or drop is a finite number. Infinity
// is a limit too (https://tc39.es/ecma262/#sec-iterator.prototype.take).
func (analyzer *Analyzer) isFiniteLimit(arguments []*shimast.Node) bool {
	if len(arguments) != singleArgument {
		return false
	}

	limit := arguments[settings.FirstArgument]
	_, isFinite := analyzer.finiteNumber(limit)

	return isFinite || analyzer.isCheckedFinite(limit)
}

// isCheckedFinite reports whether an expression has a type of the library that has only finite
// numbers.
func (analyzer *Analyzer) isCheckedFinite(expression *shimast.Node) bool {
	condition := analyzer.checkedCondition(expression)

	return condition != nil && slices.ContainsFunc(condition.Conjuncts(), func(part *predicate.Predicate) bool {
		return part.Root.Operator == predicate.OperatorIsInteger || part.Root.Operator == predicate.OperatorIsFinite
	})
}

// checkedCondition is the condition of the type of a parameter or of a constant that an expression
// names, or nil: such a value is checked before it is read.
func (analyzer *Analyzer) checkedCondition(expression *shimast.Node) *predicate.Predicate {
	symbol := analyzer.namedVariable(expression)
	if symbol == nil || symbol.ValueDeclaration() == nil || analyzer.isAssignedAnywhere(symbol) {
		return nil
	}

	declaration := symbol.ValueDeclaration()
	if declaration.Kind != shimast.KindParameter && declaration.Kind != shimast.KindVariableDeclaration ||
		isRestParameter(declaration) {
		return nil
	}

	contract := analyzer.contractOf(declaration.Type())
	if contract == nil {
		return nil
	}

	return contract.Predicate
}

// withOtherElements is the search for an iterable whose elements are not proven to
// be the ones of the array, the Set or the Map behind it: to add one of them again
// can make it larger.
func (search *traversalSearch) withOtherElements() *traversalSearch {
	inner := *search
	inner.present = nil

	return &inner
}

// readBy is withOtherElements for an iterator that an expression only reads. The first
// one that does so stands where the traversal is.
func (search *traversalSearch) readBy(reader *shimast.Node) *traversalSearch {
	inner := search.withOtherElements()
	if inner.reader == nil {
		inner.reader = reader
	}

	return inner
}

// endOfMapped is why the elements that the function of flatMap gives for one element
// may have no end, or "" when they do: the reader of the iterator takes all of them.
func (search *traversalSearch) endOfMapped(arguments []*shimast.Node) string {
	const reason = "the function of flatMap can give elements without an end"

	if len(arguments) == settings.EmptyLength {
		return ""
	}

	function := search.analyzer.functionValue(skipOuter(arguments[settings.FirstArgument]))

	switch {
	case function == nil || function.Body() == nil || function.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags:
		return reason
	case makesGenerator(function):
		return search.endOfGenerator(function, nil)
	default:
	}

	if function.Body().Kind != shimast.KindBlock {
		return search.endOf(function.Body())
	}

	return search.endOfReturned(function.Body())
}

// endOfReturned is why a value that a function returns may have no last element, or
// "" when each of them does.
func (search *traversalSearch) endOfReturned(code *shimast.Node) string {
	found := ""

	code.ForEachChild(func(part *shimast.Node) bool {
		switch {
		case shimast.IsFunctionLike(part):
		case part.Kind == shimast.KindReturnStatement && part.Expression() != nil:
			found = search.endOf(part.Expression())
		default:
			found = search.endOfReturned(part)
		}

		return found != ""
	})

	return found
}

// isArrayType reports whether a type is an array: Object.keys returns a new one,
// values.keys() an iterator over the values.
func isArrayType(analyzer *Analyzer, current *shimchecker.Type) bool {
	return current != nil && analyzer.isArrayLike(current)
}

// collection says which kind of value a type stands for.
type collection int

const (
	// noCollection is every value that is none of the following.
	noCollection collection = iota
	listCollection
	keyedCollection
	// fixedCollection is a value that never gets a further element: a text or a
	// typed array.
	fixedCollection
	// pageCollection is a collection that a page declares, such as the children of an element.
	pageCollection
)

// collectionOf is the kind of value a type stands for. The names are the ones of
// the standard library; checkTraversals relies on them because a value with an
// iterator of its own under such a type is an error of its own.
func (analyzer *Analyzer) collectionOf(current *shimchecker.Type) collection {
	if current != nil && current.Flags()&shimchecker.TypeFlagsTypeParameter != noFlags {
		current = analyzer.checker.GetBaseConstraintOfType(current)
	}

	if current == nil {
		return noCollection
	}

	current = analyzer.collectionPart(current)

	switch {
	case current.Flags()&shimchecker.TypeFlagsStringLike != noFlags:
		return fixedCollection
	case analyzer.isArrayLike(current):
		return listCollection
	}

	if kind := collectionOfLibrary(current.Symbol()); kind != noCollection {
		return kind
	}

	return analyzer.collectionOfPage(current)
}

// collectionPart is the collection in an intersection such as Set<number> & Named, or the type itself: a value
// of the intersection is a value of every part.
func (analyzer *Analyzer) collectionPart(current *shimchecker.Type) *shimchecker.Type {
	if current.Flags()&shimchecker.TypeFlagsIntersection != noFlags {
		for _, part := range current.Types() {
			if analyzer.collectionOf(part) != noCollection {
				return part
			}
		}
	}

	return current
}

// collectionOfLibrary is collectionOf for the name of a type.
func collectionOfLibrary(symbol *shimast.Symbol) collection {
	if symbol == nil || len(symbol.Declarations()) == settings.EmptyLength ||
		!isStandardLibraryFile(sourceFileOf(symbol.Declarations()[settings.FirstElement])) {
		return noCollection
	}

	switch name := symbol.Name(); {
	case slices.Contains([]string{setTypeName, mapTypeName, readonlySetTypeName, readonlyMapTypeName}, name):
		return keyedCollection
	case slices.Contains(typedArrays(), name):
		// A view over a resizable buffer can get longer, but never beyond the length that
		// the buffer was made with.
		return fixedCollection
	case slices.ContainsFunc(symbol.Declarations(), extendsList):
		return listCollection
	default:
		return noCollection
	}
}

// extendsList reports whether a declaration of the library is an interface of a list with
// further fields, such as RegExpMatchArray or TemplateStringsArray.
func extendsList(declaration *shimast.Node) bool {
	if declaration.Kind != shimast.KindInterfaceDeclaration {
		return false
	}

	clauses := declaration.AsInterfaceDeclaration().HeritageClauses

	return clauses != nil && slices.ContainsFunc(clauses.Nodes, func(clause *shimast.Node) bool {
		return slices.ContainsFunc(clause.AsHeritageClause().Types.Nodes, func(base *shimast.Node) bool {
			name := base
			if base.Kind == shimast.KindTypeReference {
				name = base.AsTypeReferenceNode().TypeName
			}

			return name.Kind == shimast.KindIdentifier &&
				slices.Contains([]string{arrayTypeName, readonlyArrayTypeName}, name.Text())
		})
	})
}

// isCollectionType reports whether every value of a type is a list, a text, a Set or a Map.
// undefined and null have no elements: whoever asks one for them stops with an error.
func (analyzer *Analyzer) isCollectionType(current *shimchecker.Type) bool {
	if current == nil {
		return false
	}

	members := presentMembers(current)

	return len(members) > settings.EmptyLength &&
		!slices.ContainsFunc(members, func(member *shimchecker.Type) bool {
			return slices.Contains([]collection{noCollection, pageCollection}, analyzer.collectionOf(member))
		})
}

// presentMembers are the types of a union without undefined and null, or the type alone.
func presentMembers(current *shimchecker.Type) []*shimchecker.Type {
	return slices.DeleteFunc(slices.Clone(unionMembers(current)), func(member *shimchecker.Type) bool {
		return member.Flags()&shimchecker.TypeFlagsNullable != noFlags
	})
}

// makesPairs reports whether an expression makes one of the lists of names and values of the
// platform that a set of texts fills. Nothing adds to it while it has no name.
func (analyzer *Analyzer) makesPairs(made *shimast.Node) bool {
	if made.Kind != shimast.KindNewExpression {
		return false
	}

	callee := skipOuter(made.Expression())

	return callee.Kind == shimast.KindIdentifier &&
		slices.Contains([]string{headersName, searchParametersName, formDataName}, callee.Text()) &&
		analyzer.isPlatformName(callee)
}

// namesPairs reports whether a constant holds such a list, and every use of it only reads.
func (analyzer *Analyzer) namesPairs(name *shimast.Node) bool {
	symbol := analyzer.variableOf(name)

	return symbol != nil && isNamedConstant(symbol.ValueDeclaration()) &&
		!analyzer.isVisibleOutside(symbol.ValueDeclaration()) &&
		analyzer.makesPairs(skipOuter(symbol.ValueDeclaration().Initializer())) &&
		analyzer.everyMention(symbol, func(use *shimast.Node) bool {
			access := withOuter(use).Parent

			return use == symbol.ValueDeclaration().Name() || analyzer.onlyReadsElements(withOuter(use)) ||
				access.Kind == shimast.KindPropertyAccessExpression && callOf(access) != nil && slices.Contains(
					[]string{"get", "getAll", "has", toStringMember, keysMethod, valuesMethod, entriesMethod},
					access.Name().Text(),
				)
		})
}

// madeBehind is the new collection that a name stands for as the argument of a call or as a
// constant, or the name itself. The type of a parameter can be wider than the value, and then it
// does not say what gives the elements.
func (search *traversalSearch) madeBehind(name *shimast.Node) *shimast.Node {
	seen, value := map[*shimast.Symbol]bool{}, name

	for !search.analyzer.makesCollection(value) {
		symbol := search.analyzer.variableOf(value)
		if symbol == nil || seen[symbol] {
			return name
		}

		seen[symbol] = true

		switch {
		case search.lent[symbol] != nil:
			value = skipOuter(search.lent[symbol])
		case isNamedConstant(symbol.ValueDeclaration()):
			value = skipOuter(symbol.ValueDeclaration().Initializer())
		default:
			return name
		}
	}

	return value
}

// stepsOfLists are the members of a list that a traversal can read: the methods that give its
// iterators, the steps of these, and the length up to which they go. Every other method that a class
// overrides runs only where the program calls it
// (https://tc39.es/ecma262/#sec-createarrayiterator).
func stepsOfLists() []string {
	return []string{iteratorSymbol, valuesMethod, keysMethod, entriesMethod, nextName, lengthProperty}
}

// operationsBehind are the operations on which the elements of a value rest: those of a traversal for
// a value that a place holds, and every operation, which is nil, for one that a call can give, such as
// values.slice(), which an own class can answer with the list itself.
func (analyzer *Analyzer) operationsBehind(iterable *shimast.Node) []string {
	if analyzer.isHeldValue(iterable) {
		return stepsOfLists()
	}

	return nil
}

// isHeldValue reports whether a parameter, a field, an element or a constant with the value of one of
// them gives an expression its value.
func (analyzer *Analyzer) isHeldValue(expression *shimast.Node) bool {
	expression = skipOuter(expression)
	if isMemberRead(expression) {
		return analyzer.isHeldValue(expression.Expression())
	}

	symbol := analyzer.variableOf(expression)

	switch {
	case expression.Kind == shimast.KindThisKeyword:
		return true
	case symbol == nil || symbol.ValueDeclaration() == nil:
		return false
	case symbol.ValueDeclaration().Kind == shimast.KindParameter:
		return true
	default:
		return isNamedConstant(symbol.ValueDeclaration()) && symbol.ValueDeclaration().Initializer() != nil &&
			analyzer.isHeldValue(symbol.ValueDeclaration().Initializer())
	}
}

// endOfValue is endOf for a value that only its type describes.
func (search *traversalSearch) endOfValue(iterable *shimast.Node, current *shimchecker.Type) string {
	kinds := search.analyzer.collectionsOf(current)

	if slices.Contains(kinds, noCollection) {
		return search.endOfUnknown(iterable, current)
	}

	place := search.analyzer.replacedOperationOf(iterable, search.analyzer.operationsBehind(iterable)...)
	if place != "" && len(kinds) > settings.EmptyLength {
		return "the program can replace an operation of the built-in lists at " + place + ", so " +
			nodeText(sourceFileOf(iterable), iterable) + " can have elements without an end"
	}

	if search.analyzer.holdsPageCollection(current) {
		return search.growthOfPage(iterable)
	}

	if slices.ContainsFunc(kinds, func(kind collection) bool { return kind != fixedCollection }) {
		return search.growthOf(iterable)
	}

	if len(kinds) > settings.EmptyLength {
		return search.guardFixed(iterable)
	}

	return ""
}

// endOfUnknown is endOf for a value whose type does not say what its iterator is.
func (search *traversalSearch) endOfUnknown(iterable *shimast.Node, current *shimchecker.Type) string {
	if search.analyzer.givesArrayLike(iterable, current) {
		return search.growthOf(iterable)
	}

	return unknownIterator
}

// extendedCollection is the type of the array, the Set or the Map that a class of the project
// extends, or the type itself. A member that the class replaces is found with all the others.
func (analyzer *Analyzer) extendedCollection(current *shimchecker.Type) *shimchecker.Type {
	if current != nil && current.Flags()&shimchecker.TypeFlagsTypeParameter != noFlags {
		current = analyzer.checker.GetBaseConstraintOfType(current)
	}

	if current == nil || current.Symbol() == nil || !analyzer.extendsLibrary(current.Symbol().ValueDeclaration()) {
		return current
	}

	bases := analyzer.checker.GetBaseTypes(current)
	if len(bases) != singleArgument {
		return current
	}

	return bases[settings.FirstElement]
}

// extendsLibrary reports whether a declaration is a class that extends one of the library.
func (analyzer *Analyzer) extendsLibrary(declaration *shimast.Node) bool {
	if declaration == nil || !isClass(declaration) {
		return false
	}

	extended := extendedClass(declaration)

	return extended != nil && extended.Kind == shimast.KindIdentifier && analyzer.isGlobalLibrary(extended)
}

// collectionsOf are the kinds of values that a type stands for. undefined and null are none:
// reading them is an error, and an error ends the traversal. A type that is not known has no
// collection.
func (analyzer *Analyzer) collectionsOf(current *shimchecker.Type) []collection {
	if current != nil && len(presentMembers(current)) == settings.EmptyLength {
		return nil
	}

	parts := analyzer.constituentsOf(analyzer.extendedCollection(current))
	if parts == nil {
		return []collection{noCollection}
	}

	kinds := make([]collection, settings.EmptyLength, len(parts))
	for _, part := range parts {
		kinds = append(kinds, analyzer.collectionOf(part))
	}

	return kinds
}
