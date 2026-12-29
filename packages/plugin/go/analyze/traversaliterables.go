package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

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
	// code runs between two elements.
	code []*shimast.Node
	// others says that code outside of it runs there too.
	others bool
}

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
		expression := iterable.AsBinaryExpression()
		if skipsRightSide(expression.OperatorToken.Kind) {
			other := search.withOtherElements()

			return firstReason(other.endOf(expression.Left), other.endOf(expression.Right))
		}
	case shimast.KindIdentifier:
		if made := search.analyzer.madeIterator(iterable); made != nil {
			return search.readBy(iterable).endOf(made)
		}
	case shimast.KindCallExpression, shimast.KindNewExpression:
		if reason, known := search.endOfMade(iterable); known {
			return reason
		}
	default:
	}

	return search.endOfValue(iterable, search.analyzer.checker.GetTypeAtLocation(iterable))
}

// endOfMade is endOf for a call or a new whose iterator is known.
func (search *traversalSearch) endOfMade(made *shimast.Node) (string, bool) {
	if made.Kind == shimast.KindCallExpression {
		return search.endOfCall(made)
	}

	if method := search.analyzer.ownIterator(made); method != nil {
		return search.readBy(made).endOfIterator(method), true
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
	if made.Kind != shimast.KindCallExpression && made.Kind != shimast.KindNewExpression ||
		analyzer.collectionOf(analyzer.checker.GetTypeAtLocation(identifier)) != noCollection {
		return nil
	}

	return made
}

// endOfCall is endOf for a call whose iterator is known: a generator of the
// project, or a method of the standard library that gives the elements of its
// object.
func (search *traversalSearch) endOfCall(call *shimast.Node) (string, bool) {
	analyzer := search.analyzer
	if generator := analyzer.calledGenerator(call); generator != nil {
		return search.endOfGenerator(generator, call.Arguments()), true
	}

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
	case name == takeMethod && len(arguments) == singleArgument &&
		skipOuter(arguments[settings.FirstArgument]).Kind == shimast.KindNumericLiteral:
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

	function := skipOuter(arguments[settings.FirstArgument])
	if !isFunctionExpression(function) || makesGenerator(function) {
		return reason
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
)

// collectionOf is the kind of value a type stands for. The names are the ones of
// the standard library; checkTraversals relies on them because a value with an
// iterator of its own under such a type is an error of its own.
func (analyzer *Analyzer) collectionOf(current *shimchecker.Type) collection {
	if current != nil && current.Flags()&shimchecker.TypeFlagsTypeParameter != noFlags {
		current = analyzer.checker.GetBaseConstraintOfType(current)
	}

	switch {
	case current == nil:
		return noCollection
	case current.Flags()&shimchecker.TypeFlagsStringLike != noFlags:
		return fixedCollection
	case analyzer.isArrayLike(current):
		return listCollection
	}

	return collectionOfLibrary(current.Symbol())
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
			return analyzer.collectionOf(member) == noCollection
		})
}

// presentMembers are the types of a union without undefined and null, or the type alone.
func presentMembers(current *shimchecker.Type) []*shimchecker.Type {
	return slices.DeleteFunc(slices.Clone(membersOf(current)), func(member *shimchecker.Type) bool {
		return member.Flags()&shimchecker.TypeFlagsNullable != noFlags
	})
}

// endOfValue is endOf for a value that only its type describes.
func (search *traversalSearch) endOfValue(iterable *shimast.Node, current *shimchecker.Type) string {
	if current != nil && current.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		return search.endOfUnion(iterable, current.Types())
	}

	kind := search.analyzer.collectionOf(current)

	if place := search.analyzer.replacedOperationOf(iterable); place != "" && kind != noCollection {
		return "the program replaces an operation of the built-in lists at " + place + ", so " +
			nodeText(sourceFileOf(iterable), iterable) + " can have elements without an end"
	}

	switch kind {
	case fixedCollection:
		return search.guardFixed(iterable)
	case listCollection, keyedCollection:
		return search.growthOf(iterable)
	default:
		return unknownIterator
	}
}

// endOfUnion is endOfValue for a value that has one of several types.
func (search *traversalSearch) endOfUnion(iterable *shimast.Node, members []*shimchecker.Type) string {
	for _, member := range members {
		// Reading undefined or null is an error, and an error ends the traversal.
		if member.Flags()&shimchecker.TypeFlagsNullable != noFlags {
			continue
		}

		if reason := search.endOfValue(iterable, member); reason != "" {
			return reason
		}
	}

	return ""
}
