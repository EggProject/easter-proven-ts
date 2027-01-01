package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// stepGuard is how the elements of an iterable are counted.
type stepGuard struct {
	// held is the expression of the value that a violation names.
	held *shimast.Node
	// limit is the text of what limits the number of elements, or "" for the size of the
	// value itself.
	limit string
	// lead is the number of elements that are read before the size is asked: a pattern
	// can run code between them.
	lead int
	// isCopied says that nothing runs between two elements, so that the emitted code can
	// read them all at once, which costs less than an iterator of its own.
	isCopied bool
	// isIndexed says that the type of the value does not say whether it has an iterator, and that the
	// reader takes one without by its length and its indexes, as Array.from does.
	isIndexed bool
	// added is the number of elements that code outside of the program may add meanwhile.
	added int
	// least is the number of elements that the program itself can give a shorter list.
	least int
}

// countsSteps notes the check that counts the elements of a value while they are read,
// and reports whether there is a place for it. The steps of a generator run with every
// reader of it. One that stops and goes on later may add elements meanwhile, so only the
// largest list there is limits what it reads.
func (search *traversalSearch) countsSteps(held *shimast.Node) bool {
	generator := outerFunction(held)

	switch {
	case isInside(held, search.whole) && !search.runsReader(generator):
		return search.countsView(held, "")
	case generator == nil || !makesGenerator(generator):
		return false
	case search.runsNothingInStep() && search.analyzer.isReadOnlyOutside(generator, map[*shimast.Node]bool{}):
		return search.countsView(held, strconv.Itoa(longestArray))
	case search.analyzer.knownReadersEnd(generator):
		return search.countsView(held, "")
	default:
		return search.runsNothing() && search.countsView(held, strconv.Itoa(longestArray))
	}
}

// runsReader reports whether the reader of a generator can run during a traversal in it.
func (search *traversalSearch) runsReader(generator *shimast.Node) bool {
	return generator != nil && makesGenerator(generator) && holdsYield(search.whole)
}

// holdsYield reports whether a reader of a generator can run in the middle of an
// expression or a statement.
func holdsYield(code *shimast.Node) bool {
	return holdsOutsideFunctions(code, func(node *shimast.Node) bool {
		return node.Kind == shimast.KindYieldExpression
	})
}

// countsFixed is countsSteps for a typed array, whose size no reader can change.
func (search *traversalSearch) countsFixed(held *shimast.Node) bool {
	return search.countsView(held, "") || search.countsReader()
}

// countsView notes the check for a value or for the view of it that is read, such as
// values.entries().
func (search *traversalSearch) countsView(held *shimast.Node, limit string) bool {
	collection := wholeChoice(held)

	return search.countsAt(search.analyzer.viewAround(collection), stepGuard{
		held: collection, limit: limit, lead: settings.EmptyLength, isCopied: false, least: search.longest,
		added: settings.Zero, isIndexed: false,
	})
}

// countsAdded notes the check for a value to which code outside of the program can add elements, and
// reports whether there is a place for it: a for...of statement, or forEach of a Set or a
// Map. The check lets some elements pass, because a callback may add them on purpose, and stops one
// that adds an element in every round. A generator can stop and go on later, so every reader of it
// has to be known.
func (search *traversalSearch) countsAdded(held *shimast.Node) bool {
	generator := outerFunction(held)
	isRead := isInside(held, search.whole) && !search.runsReader(generator) ||
		generator != nil && makesGenerator(generator) && search.analyzer.knownReadersEnd(generator)

	if search.longest != settings.Zero || !isRead {
		return false
	}

	collection := wholeChoice(held)

	return search.countsAt(search.analyzer.viewAround(collection), stepGuard{
		held: collection, limit: "", lead: settings.EmptyLength, isCopied: false, least: settings.Zero,
		added: settings.AddedRoundsLimit, isIndexed: false,
	})
}

// viewAround is the call that gives a view of a collection, or the collection itself.
func (analyzer *Analyzer) viewAround(collection *shimast.Node) *shimast.Node {
	access := collection.Parent
	if !isMemberRead(access) || access.Expression() != collection {
		return collection
	}

	call := callOf(access)
	if call == nil {
		return collection
	}

	viewed, _ := analyzer.viewOf(call)
	if viewed == call || skipOuter(viewed) != skipOuter(collection) {
		return collection
	}

	return withOuter(call)
}

// countsReader notes the check at the place that reads an iterator which was made
// somewhere else: before the loop, or by a method of the project. The list, the Set or
// the Map behind it can have got elements since then, so the largest one there is limits
// the number of steps, unless the name of the value stands for it here too.
func (search *traversalSearch) countsReader() bool {
	if search.reader == nil {
		return false
	}

	reader := wholeChoice(search.reader)

	return search.countsAt(reader, stepGuard{
		held: reader, limit: search.analyzer.limitOfIterator(search.reader), lead: settings.EmptyLength,
		isCopied: false, least: search.longest, added: settings.Zero, isIndexed: false,
	})
}

// limitOfIterator is the name of the value whose elements the iterator of a constant
// gives, when it stands for the same value at the place that reads the iterator, and the
// largest size otherwise.
func (analyzer *Analyzer) limitOfIterator(reader *shimast.Node) string {
	largest := strconv.Itoa(longestArray)

	made := analyzer.madeIterator(reader)
	if made == nil {
		return largest
	}

	viewed, _ := analyzer.viewOf(made)
	if viewed == made {
		return largest
	}

	value := skipOuter(viewed)

	symbol := analyzer.namedVariable(value)
	if symbol == nil || symbol.ValueDeclaration() == nil || analyzer.isAssignedAnywhere(symbol) ||
		outerFunction(reader) != outerFunction(made) || isHiddenAt(value.Text(), reader, made) {
		return largest
	}

	return value.Text()
}

// isHiddenAt reports whether a declaration around a reader, and not around the place where
// its iterator was made, has a name: there the name stands for another value.
func isHiddenAt(name string, reader, made *shimast.Node) bool {
	for node := reader; !isInside(made, node); node = node.Parent {
		if locals := node.Locals(); locals != nil && locals.Get(name) != nil {
			return true
		}
	}

	return false
}

// wholeChoice is the outermost expression whose value is the one of an expression, or
// another one of the same kind: values in values ?? [].
func wholeChoice(expression *shimast.Node) *shimast.Node {
	expression = withOuter(expression)
	for givesChoice(expression.Parent, expression) {
		expression = withOuter(expression.Parent)
	}

	return expression
}

// givesChoice reports whether the value of an expression can be the one of its part.
func givesChoice(whole, part *shimast.Node) bool {
	switch whole.Kind {
	case shimast.KindConditionalExpression:
		return whole.AsConditionalExpression().Condition != part
	case shimast.KindBinaryExpression:
		return skipsRightSide(whole.AsBinaryExpression().OperatorToken.Kind)
	default:
		return false
	}
}

// countsAt notes the check for the place that reads an iterable: the statement counts its
// rounds, forEach the calls of its callback, and every other place gets the elements from
// something that counts them.
func (search *traversalSearch) countsAt(read *shimast.Node, guard stepGuard) bool {
	// Only the rounds of a statement are counted from a smallest number on.
	return (guard.least == settings.Zero || guard.limit == strconv.Itoa(longestArray) ||
		read.Parent.Kind == shimast.KindForOfStatement) && search.countsPlace(read, guard)
}

// countsPlace is countsAt for a check that fits the place.
func (search *traversalSearch) countsPlace(read *shimast.Node, guard stepGuard) bool {
	if isArrayPattern(read) {
		return search.countsPattern(read, read, guard)
	}

	place := wholeChoice(read)

	switch parent := place.Parent; parent.Kind {
	case shimast.KindForOfStatement:
		return search.countsRounds(place, read, guard)
	case shimast.KindYieldExpression, shimast.KindSpreadElement:
		guard.isCopied = parent.Kind == shimast.KindSpreadElement

		return noteCount(search.analyzer.guards.steps, read, guard)
	case shimast.KindVariableDeclaration, shimast.KindBinaryExpression:
		return search.countsPattern(patternReading(place), read, guard)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return search.countsMethod(place, read, guard)
	case shimast.KindCallExpression, shimast.KindNewExpression, shimast.KindArrayLiteralExpression:
		return search.countsHanded(place, read, guard)
	case shimast.KindReturnStatement, shimast.KindArrowFunction:
		return search.countsResult(read, guard)
	case shimast.KindJsxExpression:
		// The library that makes the element reads it, in a loop of its own.
		return search.runsNothing()
	default:
		return false
	}
}

// countsRounds notes the check for the iterable of a for...of statement.
func (search *traversalSearch) countsRounds(place, read *shimast.Node, guard stepGuard) bool {
	loop := place.Parent
	if loop.Expression() != place ||
		isForAwait(loop) && !search.analyzer.isAlwaysList(search.analyzer.checker.GetTypeAtLocation(place)) {
		return false
	}

	if place == read {
		return noteCount(search.analyzer.guards.rounds, loop, guard)
	}

	return noteCount(search.analyzer.guards.steps, read, guard)
}

// countsMethod notes the check for a value whose method reads its elements.
func (search *traversalSearch) countsMethod(place, read *shimast.Node, guard stepGuard) bool {
	guards := search.analyzer.guards

	call, name := callOf(place.Parent), accessedName(place.Parent)
	if call == nil || name == nil || place.Parent.Expression() != place {
		return false
	}

	if read != guard.held || guard.limit != "" {
		return noteCount(guards.steps, read, guard)
	}

	// A method of the value itself reads it in a loop of its own.
	if name.Text() != forEachMethod || holdsPause(call) {
		return false
	}

	guards.callbacks[call] = max(guards.callbacks[call], guard.added)

	return true
}

// noteCount notes a check. Two searches can come to the same place, and the check has to
// fit both. The place has a check then, so the answer is always true.
func noteCount(checks map[*shimast.Node]stepGuard, place *shimast.Node, guard stepGuard) bool {
	if known, found := checks[place]; found {
		if guard.limit != known.limit {
			guard.limit = strconv.Itoa(longestArray)
		}

		guard.isCopied = guard.isCopied && known.isCopied
		guard.isIndexed = guard.isIndexed || known.isIndexed
		guard.least = max(guard.least, known.least)
		guard.added = max(guard.added, known.added)
	}

	checks[place] = guard

	return true
}

// countsHanded is countsArgument, or countsListed for an element of a written list.
func (search *traversalSearch) countsHanded(argument, read *shimast.Node, guard stepGuard) bool {
	if argument.Parent.Kind == shimast.KindArrayLiteralExpression {
		return search.countsListed(argument, read, guard)
	}

	return search.countsArgument(argument, read, guard)
}

// countsArgument decides about an iterable that a call gets. The elements need no iterator
// that counts when the function reads them in a loop of its own, reads a length once, or
// takes the keys of a Set.
func (search *traversalSearch) countsArgument(argument, read *shimast.Node, guard stepGuard) bool {
	analyzer := search.analyzer

	call := argument.Parent
	if !analyzer.callsStandardLibrary(call) {
		return search.runsNothing()
	}

	position := slices.Index(call.Arguments(), argument)
	if position < settings.FirstArgument {
		return false
	}

	if analyzer.readsKeys(call, position) {
		analyzer.guards.comparisons[argument] = true

		return true
	}

	// Such a function takes the iterator of the value first, whatever the chosen form says.
	if analyzer.takesArrayLike(call, position) {
		guard.isIndexed = analyzer.hidesIterator(argument)

		return search.countsGiven(call, read, guard)
	}

	if analyzer.readsByLength(call, accessedName(skipOuter(call.Expression())), position) {
		return search.runsNothing()
	}

	return analyzer.canTakeIterable(call, position) && search.countsGiven(call, read, guard)
}

// countsGiven notes the check for an iterable whose elements a call reads with its iterator.
func (search *traversalSearch) countsGiven(call, read *shimast.Node, guard stepGuard) bool {
	analyzer := search.analyzer
	callee := skipOuter(call.Expression())

	// Only a function of the library itself, and none of a class that extends it, is known
	// to run nothing of the program between two elements.
	guard.isCopied = search.runsNothing() && !analyzer.isLazyCall(call, accessedName(callee)) &&
		(call.Kind == shimast.KindCallExpression || analyzer.isGlobalLibrary(callee))

	return noteCount(analyzer.guards.steps, read, guard)
}

// countsListed notes the check for an iterable in the list that apply or Reflect.apply hands on, as in
// Reflect.apply(Array.from, Array, [list]). The function gets the elements one by one, as it does in
// Array.from(list) (https://tc39.es/ecma262/multipage/reflection.html#sec-reflect.apply).
func (search *traversalSearch) countsListed(argument, read *shimast.Node, guard stepGuard) bool {
	analyzer := search.analyzer

	call := withOuter(argument.Parent).Parent
	if call.Kind != shimast.KindCallExpression {
		return false
	}

	function := analyzer.functionPassed(call, skipOuter(call.Expression()))
	arguments, isKnown := analyzer.argumentsPassed(call)
	position := slices.Index(arguments, argument)

	return function != nil && isKnown && position != notFound && analyzer.isIterable(read) &&
		analyzer.isOfPlatform(function) &&
		analyzer.canIterate(function, position) && noteCount(analyzer.guards.steps, read, guard)
}

// canIterate reports whether a form of a function of the library reads an argument with an iterator. Where
// another form takes a list without one, as in Array.from, a value with an iterator is still read by it
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.from).
func (analyzer *Analyzer) canIterate(function *shimast.Node, position int) bool {
	forms := shimchecker.Checker_getSignaturesOfType(
		analyzer.checker, analyzer.checker.GetTypeAtLocation(function), shimchecker.SignatureKindCall,
	)

	return slices.ContainsFunc(forms, func(form *shimchecker.Signature) bool {
		declared := analyzer.declaredParameter(form, position)

		return declared != nil && analyzer.takesIterable(declared)
	})
}

// canTakeIterable reports whether a function takes an argument as an iterable, or does not say what it takes.
func (analyzer *Analyzer) canTakeIterable(call *shimast.Node, position int) bool {
	declared := analyzer.declaredParameter(analyzer.checker.GetResolvedSignature(call), position)

	return declared == nil || analyzer.takesIterable(declared)
}

// readsByLength reports whether a function of the library reads an argument by its length
// and its indexes, and not with an iterator.
func (analyzer *Analyzer) readsByLength(call, name *shimast.Node, position int) bool {
	if name != nil && name.Text() == applyMethod {
		return true
	}

	declared := analyzer.declaredParameter(analyzer.checker.GetResolvedSignature(call), position)

	return declared != nil && !analyzer.takesIterable(declared) &&
		analyzer.checker.GetPropertyOfType(declared, lengthProperty) != nil
}

// readsKeys reports whether a function of the library reads the keys of an argument, as the methods that
// compare sets do: its parameter has the method keys and no iterator.
func (analyzer *Analyzer) readsKeys(call *shimast.Node, position int) bool {
	declared := analyzer.declaredParameter(analyzer.checker.GetResolvedSignature(call), position)

	return declared != nil && !analyzer.takesIterable(declared) && analyzer.hasMethod(declared, keysMethod)
}

// isLazyCall reports whether a call returns an iterator that reads its argument later.
func (analyzer *Analyzer) isLazyCall(call, name *shimast.Node) bool {
	return name != nil && isLazy(name.Text(), analyzer.checker.GetTypeAtLocation(call))
}

// takesIterable reports whether a parameter of a type can read an iterator.
func (analyzer *Analyzer) takesIterable(declared *shimchecker.Type) bool {
	if declared.Flags()&shimchecker.TypeFlagsTypeParameter != noFlags {
		limit := analyzer.checker.GetBaseConstraintOfType(declared)

		return limit == nil || limit == declared || analyzer.hasIterator(limit)
	}

	return declared.Flags()&shimchecker.TypeFlagsAnyOrUnknown != noFlags || analyzer.hasIterator(declared)
}

// countsResult notes the check for a value that the function of flatMap returns.
func (search *traversalSearch) countsResult(read *shimast.Node, guard stepGuard) bool {
	function := outerFunction(read)
	if function == nil || !isFunctionExpression(function) || !isInside(function, search.whole) {
		return false
	}

	if read != guard.held {
		return noteCount(search.analyzer.guards.steps, read, guard)
	}

	search.analyzer.guards.mapped[function] = guard.held

	return true
}
