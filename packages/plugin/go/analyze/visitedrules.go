package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// visitedLoop is what the emitted code counts in a loop that ends because of the values that it has
// visited.
type visitedLoop struct {
	// list is the list whose elements the rounds without a new value take, or nil when there is at most
	// one such round behind each other.
	list *shimast.Node
	// additions put a new value into the Set.
	additions []visitedAddition
	// isCounted says that all additions stand in the loop, where the emitted code can count them.
	isCounted bool
}

// visitedAddition is an insertion on which a proof rests.
type visitedAddition struct {
	insertion *insertion
	// isNew says that the Set never has the value yet.
	isNew bool
}

// visitedProof is the search for the reason why a walk ends.
type visitedProof struct {
	walk *visitedWalk
	// known remembers which insertions put a new value into a Set.
	known map[*shimast.Node]bool
	// used are the insertions on which the proof rests, in the order in which they were found.
	used []visitedAddition
}

func newVisitedProof(walk *visitedWalk) *visitedProof {
	return &visitedProof{walk: walk, known: map[*shimast.Node]bool{}, used: nil}
}

// endsVisited proves that a loop ends because of the values that it has visited, or gives nil.
func (found *structures) endsVisited(loop *shimast.Node) *visitedLoop {
	if !found.hasInsertion() {
		return nil
	}

	proof := newVisitedProof(found.newVisitedWalk(loop, found.codesIn(loop)))

	if found.analyzer.everyRound(loop, proof.isNew) {
		return proof.counted(loop, nil)
	}

	if level := proof.levelOf(loop); level != nil {
		return proof.counted(loop, nil)
	}

	for _, list := range found.shortenedLists(loop) {
		if proof.fillsOnlyWithNew(loop, list) {
			return proof.counted(loop, list.name)
		}
	}

	return nil
}

// hasInsertion reports whether the program puts anything into a Set or a Map.
func (found *structures) hasInsertion() bool {
	return found.analyzer.recursion != nil && len(found.storesIndex().insertions) > settings.EmptyLength
}

// counted says what the emitted code counts.
func (proof *visitedProof) counted(loop, list *shimast.Node) *visitedLoop {
	counted := &visitedLoop{list: list, additions: proof.used, isCounted: true}

	for _, addition := range proof.used {
		statement := withOuter(addition.insertion.call).Parent
		counted.isCounted = counted.isCounted && statement.Kind == shimast.KindExpressionStatement &&
			runsInRounds(statement, loop)
	}

	return counted
}

// insertionAt is what a call puts into a Set or a Map, or nil.
func (index *storeIndex) insertionAt(call *shimast.Node) *insertion {
	if call.Kind != shimast.KindCallExpression {
		return nil
	}

	if index.byCall == nil {
		index.byCall = map[*shimast.Node]*insertion{}
		for _, inserted := range index.insertions {
			index.byCall[inserted.call] = inserted
		}
	}

	return index.byCall[call]
}

// isNew reports whether a call puts a value into a Set that did not have it, and that has room for only
// finitely many: each run of the call brings the walk nearer to its end.
func (proof *visitedProof) isNew(call *shimast.Node) bool {
	inserted := proof.walk.found.storesIndex().insertionAt(call)
	if inserted == nil {
		return false
	}

	if known, isKnown := proof.known[call]; isKnown {
		return known
	}

	isNew := proof.isBounded(inserted)
	if isNew {
		test := proof.walk.newTest(inserted.value, inserted.kept)
		isNew = test != nil && test.holdsAt(call)
	}

	proof.known[call] = isNew
	if isNew {
		proof.used = append(proof.used, visitedAddition{insertion: inserted, isNew: true})
	}

	return isNew
}

// isBounded reports whether a Set can get only finitely many values at a place: each of them was there
// before the walk, and none goes away again.
func (proof *visitedProof) isBounded(inserted *insertion) bool {
	return inserted.value != nil && inserted.kept != nil && isMethodOfInsertion(inserted) &&
		proof.walk.isOneSet(inserted.kept) && proof.walk.keepsVisited(inserted.kept) &&
		proof.walk.isOld(inserted.value)
}

// isMethodOfInsertion reports whether an insertion always runs: seen?.add(node) need not.
func isMethodOfInsertion(inserted *insertion) bool {
	return inserted.call.Flags&shimast.NodeFlagsOptionalChain == noFlags &&
		(isMethodCall(inserted.call, addMethod) || isMethodCall(inserted.call, setMethod))
}

// isPaid reports whether a new value goes into a Set in front of each run of a place, in the same round
// of the loop or in the same call of its function. The place then runs only finitely often: one round
// ends, and so does one call.
func (proof *visitedProof) isPaid(place *shimast.Node, seen map[*shimast.Node]bool) bool {
	walk := proof.walk
	ways := walk.found.analyzer.newPathSearch(proof.isNew)

	for child := place; child.Parent != nil && child.Parent != walk.loop; child = child.Parent {
		switch parent := child.Parent; {
		case isCode(parent) && !walk.found.runsAtItsPlace(parent):
			return walk.loop != nil && proof.isPaidByCallers(parent, seen)
		case isClass(parent):
			return false
		case parent.Kind == shimast.KindBlock && proof.isPaidIn(parent.AsBlock().Statements.Nodes, child, ways):
			return true
		default:
		}
	}

	return false
}

// isPaidIn is isPaid for the statements beside a place.
func (proof *visitedProof) isPaidIn(statements []*shimast.Node, place *shimast.Node, ways *pathSearch) bool {
	index := slices.Index(statements, place)

	return !ways.inAll(statements[:index]).falls || proof.isPaidBehind(statements[index:])
}

// isPaidBehind reports whether a push into a list is followed by a new value for a Set, with nothing
// between them that can leave the block, as in open.push(next); seen.add(next). In a recursion the call
// has to come later.
func (proof *visitedProof) isPaidBehind(statements []*shimast.Node) bool {
	for _, statement := range statements {
		if proof.walk.loop == nil || statement.Kind != shimast.KindExpressionStatement {
			return false
		}

		call := skipOuter(statement.Expression())
		if isNew := proof.isNew(call); isNew || !proof.isPlainPush(call) {
			return isNew
		}
	}

	return false
}

// isPlainPush reports whether a call puts names or fields into a list, and does nothing else.
func (proof *visitedProof) isPlainPush(call *shimast.Node) bool {
	return isMethodCall(call, pushMethod) &&
		proof.walk.found.isPlainArray(skipOuter(call.Expression()).Expression()) &&
		allHold(call.Arguments(), proof.isRead)
}

// isRead reports whether an expression only reads names and fields, so that it runs no other code.
func (proof *visitedProof) isRead(expression *shimast.Node) bool {
	_, isRead := proof.walk.found.readingOf(expression)

	return isRead
}

// runsAtItsPlace reports whether a function is the callback of a method that runs it at once.
func (found *structures) runsAtItsPlace(function *shimast.Node) bool {
	if !isFunctionExpression(function) || found.analyzer.recursion.graph.isInlined(function) {
		return isFunctionExpression(function)
	}

	given := found.callbackCall(withOuter(function).Parent)

	return given != nil && skipOuter(given.callback) == function
}

// isPaidByCallers reports whether each call of a function in the walk is paid.
func (proof *visitedProof) isPaidByCallers(function *shimast.Node, seen map[*shimast.Node]bool) bool {
	callers := proof.walk.callersIn(function)
	if seen[function] || len(callers) == settings.EmptyLength || proof.walk.isHandedOut(function) {
		return false
	}

	seen[function] = true

	return !slices.ContainsFunc(callers, func(run graphRun) bool { return !proof.isPaid(run.site, seen) })
}

// shortenedList is a list of which every round of a loop leaves one element behind, and the loop ends
// when none is left.
type shortenedList struct {
	name *shimast.Node
	// taken is the variable or the pattern that gets the element of the round, or nil.
	taken *shimast.Node
	// isByPlace says that the loop counts the places of the list: no element may move.
	isByPlace bool
}

// shortenedLists are the lists that a loop goes through.
func (found *structures) shortenedLists(loop *shimast.Node) []shortenedList {
	switch loop.Kind {
	case shimast.KindForOfStatement:
		list := skipOuter(loop.Expression())
		if loop.AsForInOrOfStatement().AwaitModifier != nil || !found.isPlainArray(list) {
			return nil
		}

		return []shortenedList{{name: list, taken: declaredInHead(loop), isByPlace: true}}
	case shimast.KindWhileStatement, shimast.KindForStatement:
		return append(found.emptiedLists(loop), found.countedLists(loop)...)
	default:
		return nil
	}
}

// emptiedLists are the lists from which every round takes an element out.
func (found *structures) emptiedLists(loop *shimast.Node) []shortenedList {
	var lists []shortenedList

	for _, taken := range found.takenIn(loop) {
		if list := found.listVariable(taken.list); list != nil && found.endsWithout(loop, taken, list) {
			lists = append(lists, shortenedList{
				name: taken.list, taken: taken.variable.ValueDeclaration(), isByPlace: false,
			})
		}
	}

	return lists
}

// declaredInHead is what the head of a for...of declares, or nil.
func declaredInHead(loop *shimast.Node) *shimast.Node {
	if loop.Initializer().Kind != shimast.KindVariableDeclarationList {
		return nil
	}

	return loop.Initializer().AsVariableDeclarationList().Declarations.Nodes[settings.FirstElement]
}

// countedLists are the lists whose length limits a number that rises in every round.
func (found *structures) countedLists(loop *shimast.Node) []shortenedList {
	condition := guardOf(loop)
	if condition == nil {
		return nil
	}

	var lists []shortenedList

	for _, part := range conjunctsOf(condition) {
		sides := lessThan(part)
		if list := found.measuredList(sides.larger); list != nil && found.rises(loop, sides.smaller) {
			lists = append(lists, shortenedList{
				name: list, taken: found.elementAt(loop, list, sides.smaller), isByPlace: true,
			})
		}
	}

	return lists
}

// measuredList is the variable of a list whose length an expression reads, or nil.
func (found *structures) measuredList(length *shimast.Node) *shimast.Node {
	if length == nil || !accessedNameIs(length, lengthProperty) {
		return nil
	}

	list := skipOuter(length.Expression())
	if found.listVariable(list) == nil || !found.isPlainArray(list) {
		return nil
	}

	return list
}

// rises reports whether a variable starts at a written whole number and every round adds at least one
// to it, as the only code that writes it.
func (found *structures) rises(loop, counter *shimast.Node) bool {
	symbol := found.analyzer.variableOf(counter)
	if !startsWhole(symbol) {
		return false
	}

	isRaised := func(mention *shimast.Node) bool { return isWriteTarget(mention) && raises(withOuter(mention).Parent) }

	return found.analyzer.everyMention(symbol, func(mention *shimast.Node) bool {
		return isDeclaredName(mention) || !isWriteTarget(mention) || isRaised(mention)
	}) && found.analyzer.everyRound(loop, func(node *shimast.Node) bool {
		return node.Kind == shimast.KindIdentifier && isRaised(node) && found.analyzer.valueSymbol(node) == symbol
	})
}

// isDeclaredName reports whether a name stands where it is declared.
func isDeclaredName(mention *shimast.Node) bool { return mention.Parent.Name() == mention }

// startsWhole reports whether a variable is declared with a written whole number.
func startsWhole(symbol *shimast.Symbol) bool {
	return symbol != nil && symbol.ValueDeclaration() != nil && len(symbol.Declarations()) == singleDeclaration &&
		symbol.ValueDeclaration().Kind == shimast.KindVariableDeclaration &&
		isWholeNumber(symbol.ValueDeclaration().Initializer())
}

func isWholeNumber(value *shimast.Node) bool {
	return value != nil && skipOuter(value).Kind == shimast.KindNumericLiteral && isNumberName(skipOuter(value).Text())
}

// raises reports whether a step such as index++ or index += 2 adds a whole number.
func raises(step *shimast.Node) bool {
	switch step.Kind {
	case shimast.KindPostfixUnaryExpression:
		return step.AsPostfixUnaryExpression().Operator == shimast.KindPlusPlusToken
	case shimast.KindPrefixUnaryExpression:
		return step.AsPrefixUnaryExpression().Operator == shimast.KindPlusPlusToken
	case shimast.KindBinaryExpression:
		if countedByOperator(step.AsBinaryExpression()) == nil {
			return false
		}

		sum := skipOuter(step.AsBinaryExpression().Right)

		return step.AsBinaryExpression().OperatorToken.Kind == shimast.KindPlusEqualsToken ||
			sum.Kind == shimast.KindBinaryExpression &&
				sum.AsBinaryExpression().OperatorToken.Kind == shimast.KindPlusToken
	default:
		return false
	}
}

// elementAt is the constant of a round that holds the element at a number, or nil.
func (found *structures) elementAt(loop, list, counter *shimast.Node) *shimast.Node {
	if loop.Statement().Kind != shimast.KindBlock {
		return nil
	}

	symbol, index := found.analyzer.valueSymbol(list), found.analyzer.variableOf(counter)

	var declared []*shimast.Node

	for _, statement := range loop.Statement().AsBlock().Statements.Nodes {
		if found.continues(statement, loop) {
			break
		}

		declared = append(declared, declaredBy(statement)...)
	}

	place := slices.IndexFunc(declared, func(declaration *shimast.Node) bool {
		read := elementRead(declaration.Initializer())

		return read.list != nil && found.analyzer.variableOf(read.list) == symbol &&
			found.analyzer.variableOf(read.number) == index && found.isBeforeRise(loop, declaration, index)
	})

	if place == notFound {
		return nil
	}

	return declared[place]
}

// numberedRead is a read of a list at a number.
type numberedRead struct{ list, number *shimast.Node }

// elementRead is what list[index] or list[index++] reads. Both are nil for every other expression.
func elementRead(access *shimast.Node) numberedRead {
	if access == nil || skipOuter(access).Kind != shimast.KindElementAccessExpression {
		return numberedRead{list: nil, number: nil}
	}

	key := skipOuter(skipOuter(access).AsElementAccessExpression().ArgumentExpression)
	if key.Kind == shimast.KindPostfixUnaryExpression {
		key = skipOuter(key.AsPostfixUnaryExpression().Operand)
	}

	return numberedRead{list: skipOuter(access).Expression(), number: key}
}

// isBeforeRise reports whether a number still has the value with which the round started where a
// constant is declared.
func (found *structures) isBeforeRise(loop, declaration *shimast.Node, index *shimast.Symbol) bool {
	var step *shimast.Node
	if loop.Kind == shimast.KindForStatement {
		step = loop.AsForStatement().Incrementor
	}

	return found.analyzer.everyMention(index, func(mention *shimast.Node) bool {
		return !isWriteTarget(mention) || isDeclaredName(mention) || step != nil && isInside(mention, step) ||
			isInside(mention, loop.Statement()) && outerFunction(mention) == outerFunction(loop) &&
				mention.Pos() > declaration.Pos()
	})
}

// growthsOf are the places of the walk that can make a list longer.
func (walk *visitedWalk) growthsOf(list *shimast.Node) []storedPlace {
	index, objects := walk.found.storesIndex(), walk.heldBy(list)

	return slices.DeleteFunc(slices.Concat(index.elements, index.named[lengthProperty]), func(stored storedPlace) bool {
		return !walk.has(stored.place) || !walk.meets(stored.object, objects)
	})
}

// fillsOnlyWithNew reports whether a list gets elements only finitely often. Either a new value goes
// into the Set in front of each of them, or each element is one that is not in the Set, and every round
// puts its own element there. The number of the elements in the list that the Set already has then
// falls in each round that puts no new value into the Set.
func (proof *visitedProof) fillsOnlyWithNew(loop *shimast.Node, list shortenedList) bool {
	walk := proof.walk
	if slices.ContainsFunc(walk.found.storesIndex().general, walk.has) {
		return false
	}

	unpaid := slices.DeleteFunc(walk.growthsOf(list.name), func(stored storedPlace) bool {
		return proof.isPaid(stored.place, map[*shimast.Node]bool{})
	})
	if len(unpaid) == settings.EmptyLength {
		// Without a value that is new the loop ends for another reason, which others have to prove.
		return len(proof.used) > settings.EmptyLength
	}

	return list.taken != nil && (!list.isByPlace || !walk.isReordered(list.name)) &&
		proof.fillsWithAbsent(loop, list, unpaid)
}

// isReordered reports whether the walk can put the elements of a list at other places.
func (walk *visitedWalk) isReordered(list *shimast.Node) bool {
	objects := walk.heldBy(list)

	return slices.ContainsFunc(walk.found.storesIndex().reorders, func(moved storedPlace) bool {
		return walk.has(moved.place) && walk.meets(moved.object, objects)
	})
}

// fillsWithAbsent looks for a Set that gets the element of each round, and that has none of the elements
// which go into the list.
func (proof *visitedProof) fillsWithAbsent(loop *shimast.Node, list shortenedList, growths []storedPlace) bool {
	walk := proof.walk

	return slices.ContainsFunc(walk.found.storesIndex().insertions, func(inserted *insertion) bool {
		if inserted.value == nil || !runsInRounds(inserted.call, loop) {
			return false
		}

		fields, isPart := walk.partOfTaken(inserted.value, list.taken)

		return isPart && !walk.movesParts(fields) &&
			walk.found.analyzer.everyRound(loop, func(node *shimast.Node) bool { return node == inserted.call }) &&
			!slices.ContainsFunc(growths, func(growth storedPlace) bool {
				return !walk.givesAbsent(growth, fields, inserted.kept)
			}) && proof.isBounded(inserted) && proof.uses(inserted)
	})
}

// movesParts reports whether the walk can write one of some fields after the literal that has it was made.
func (walk *visitedWalk) movesParts(fields []string) bool {
	index := walk.found.storesIndex()

	return slices.ContainsFunc(fields, func(field string) bool {
		if isNumberName(field) && slices.ContainsFunc(index.reorders, func(moved storedPlace) bool {
			return walk.has(moved.place)
		}) {
			return true
		}

		return slices.ContainsFunc(index.storedAt(valuePlace(field)), func(stored storedPlace) bool {
			return walk.has(stored.place) && !isMethodCall(stored.place, pushMethod) && (stored.object == nil ||
				skipOuter(stored.object).Kind != shimast.KindObjectLiteralExpression)
		})
	})
}

func (proof *visitedProof) uses(inserted *insertion) bool {
	proof.used = append(proof.used, visitedAddition{insertion: inserted, isNew: false})

	return true
}

// partOfTaken are the fields over which an expression reads a part of the element of a round. The first
// result is empty for the element itself.
func (walk *visitedWalk) partOfTaken(value, taken *shimast.Node) ([]string, bool) {
	read, isRead := walk.found.readingOf(value)
	if !isRead || read.variable == nil {
		return nil, false
	}

	fields, isPart := walk.partHeldBy(read.variable.ValueDeclaration(), taken)

	return slices.Concat(fields, read.fields), isPart
}

// partHeldBy is partOfTaken for a constant or for a name of a pattern.
func (walk *visitedWalk) partHeldBy(declaration, taken *shimast.Node) ([]string, bool) {
	switch {
	case declaration == nil:
		return nil, false
	case declaration == taken:
		return nil, declaration.Name().Kind == shimast.KindIdentifier
	case walk.found.getsOtherValues(declaration.Symbol()):
		return nil, false
	case declaration.Kind == shimast.KindVariableDeclaration && declaration.Initializer() != nil:
		return walk.partOfTaken(declaration.Initializer(), taken)
	case declaration.Kind == shimast.KindBindingElement:
		return walk.partOfPattern(declaration, taken)
	default:
		return nil, false
	}
}

// partOfPattern is partHeldBy for a name of a pattern.
func (walk *visitedWalk) partOfPattern(element, taken *shimast.Node) ([]string, bool) {
	pattern := element.Parent

	name, isKnown := walk.found.placeInPattern(element)
	if !isKnown || element.Initializer() != nil || element.AsBindingElement().DotDotDotToken != nil {
		return nil, false
	}

	if pattern.Parent == taken {
		return []string{name}, true
	}

	if pattern.Parent.Kind != shimast.KindVariableDeclaration || pattern.Parent.Initializer() == nil {
		return nil, false
	}

	fields, isPart := walk.partOfTaken(pattern.Parent.Initializer(), taken)

	return append(slices.Clone(fields), name), isPart
}

// placeInPattern is the name of the field, or the number of the element, that a name of a pattern gets.
func (found *structures) placeInPattern(element *shimast.Node) (string, bool) {
	if element.Parent.Kind == shimast.KindObjectBindingPattern {
		return found.bindingName(element)
	}

	return strconv.Itoa(slices.Index(element.Parent.AsBindingPattern().Elements.Nodes, element)), true
}

// givesAbsent reports whether a push puts an element into the list whose part over some fields was not
// in a Set.
func (walk *visitedWalk) givesAbsent(growth storedPlace, fields []string, set *shimast.Node) bool {
	if growth.value == nil || isSpread(growth.value) || !isMethodCall(growth.place, pushMethod) {
		return false
	}

	value := skipOuter(growth.value)
	for _, field := range fields {
		if value = writtenPart(value, field); value == nil {
			return false
		}
	}

	test := walk.newTest(value, set)

	return test != nil && test.holdsAt(growth.place)
}

// writtenPart is the value that a literal gives a field or an element, or nil.
func writtenPart(literal *shimast.Node, field string) *shimast.Node {
	var part *shimast.Node

	switch literal.Kind {
	case shimast.KindObjectLiteralExpression:
		part = writtenField(literal, field)
	case shimast.KindArrayLiteralExpression:
		part = writtenElement(literal, field)
	default:
	}

	if part == nil {
		return nil
	}

	return skipOuter(part)
}

func writtenField(literal *shimast.Node, field string) *shimast.Node {
	var part *shimast.Node

	for _, property := range literal.AsObjectLiteralExpression().Properties.Nodes {
		switch {
		case property.Name() == nil || property.Name().Kind == shimast.KindComputedPropertyName:
			// A later name can write the field again.
			part = nil
		case nameText(property.Name()) == field:
			part = assignedInLiteral(property)
		default:
		}
	}

	return part
}

// writtenElement is writtenPart for a list. Behind a spread the numbers of the elements are not known.
func writtenElement(literal *shimast.Node, field string) *shimast.Node {
	for index, element := range literal.Elements() {
		if isSpread(element) {
			return nil
		}

		if strconv.Itoa(index) == field {
			return element
		}
	}

	return nil
}

// levelOf finds a list that every round replaces by a new one, whose elements each come with a new
// value in a Set, as in a walk level by level. A round without a new value leaves an empty list, and the
// loop asks for an element in front of each round.
func (proof *visitedProof) levelOf(loop *shimast.Node) *shimast.Symbol {
	walk := proof.walk
	if guardOf(loop) == nil || slices.ContainsFunc(walk.found.storesIndex().general, walk.has) {
		return nil
	}

	conditions := conjunctsOf(guardOf(loop))
	index := slices.IndexFunc(conditions, func(condition *shimast.Node) bool {
		list := filledList(condition)

		return list != nil && proof.isLevel(loop, walk.found.analyzer.valueSymbol(list))
	})

	if index == notFound {
		return nil
	}

	return walk.found.analyzer.valueSymbol(filledList(conditions[index]))
}

func (proof *visitedProof) isLevel(loop *shimast.Node, level *shimast.Symbol) bool {
	if level == nil {
		return false
	}

	found := proof.walk.found
	assignments := found.assignmentsIn(loop, level)

	return len(assignments) > settings.EmptyLength && found.analyzer.everyRound(loop, func(node *shimast.Node) bool {
		return slices.Contains(assignments, node)
	}) && allHold(assignments, func(assignment *shimast.Node) bool {
		following := constantInitializer(found.analyzer.variableOf(assignment.AsBinaryExpression().Right))

		return following != nil && isEmptyList(skipOuter(following)) && runsInRounds(following, loop) &&
			outerFunction(following) == outerFunction(loop) &&
			!slices.ContainsFunc(proof.walk.growthsOf(following), func(growth storedPlace) bool {
				return !proof.isPaid(growth.place, map[*shimast.Node]bool{})
			})
	}) && len(proof.used) > settings.EmptyLength
}

func isEmptyList(expression *shimast.Node) bool {
	return expression.Kind == shimast.KindArrayLiteralExpression &&
		len(expression.Elements()) == settings.EmptyLength
}

// recursionEndsVisited proves that the calls of a part of the call graph end: over every endless chain
// of them, new values would go into a Set for ever.
func (found *structures) recursionEndsVisited(part *recursivePart) bool {
	if !found.hasInsertion() {
		return false
	}

	known := found.recursionVisited(part)
	ends := found.visitsOnce(part, known)

	if known.proof.walk.questions <= settings.VisitedQuestionLimit {
		return ends
	}

	// The questions of the pieces before count too, so a piece that comes behind them gets its own.
	found.visited = nil

	return found.visitsOnce(part, found.recursionVisited(part))
}

// visitedRecursion is what is known about the insertions in a strongly connected part of the call graph. A
// recursion with many reported calls is judged again after each of them, and what a place pays depends
// only on the code that runs meanwhile, which is the same for every piece of the part.
type visitedRecursion struct {
	part  *recursivePart
	proof *visitedProof
	// paid remembers for the place of a call whether isPaid holds.
	paid map[*shimast.Node]bool
	// isGenerator says that a code of the piece makes a generator.
	isGenerator bool
}

// recursionVisited is what is known for the part around some codes. Only the last one is kept.
func (found *structures) recursionVisited(part *recursivePart) *visitedRecursion {
	whole := commonPart(found.analyzer.recursion.graph, part.codes)
	isGenerator := slices.ContainsFunc(part.codes, makesGenerator)

	if known := found.visited; known != nil && whole != nil && known.part == whole && known.isGenerator == isGenerator {
		return known
	}

	found.visited = &visitedRecursion{
		part: whole, proof: newVisitedProof(found.newVisitedWalk(nil, part.codes)), paid: map[*shimast.Node]bool{},
		isGenerator: isGenerator,
	}

	return found.visited
}

// visitsOnce is recursionEndsVisited with what is known already.
func (found *structures) visitsOnce(part *recursivePart, known *visitedRecursion) bool {
	if known.proof.walk.waits() {
		return false
	}

	runs := found.runsOf(part)
	calling := partsAround(runs)
	unpaid := slices.DeleteFunc(slices.Clone(runs), func(run graphRun) bool {
		// A place can run many codes, and it pays for each of them in the same way.
		isPaid, isKnown := known.paid[run.site]
		if !isKnown {
			isPaid = known.proof.isPaid(run.site, map[*shimast.Node]bool{})
			known.paid[run.site] = isPaid
		}

		return isPaid || known.proof.isPaidInside(run, calling)
	})

	return len(unpaid) < len(runs) && !hasCircle(unpaid)
}

// partsAround are the places of some calls and every node around them, so that a node with a call in it is
// found at once. The part of the call graph can have as many calls as functions.
func partsAround(runs []graphRun) map[*shimast.Node]bool {
	around := map[*shimast.Node]bool{}

	for _, run := range runs {
		for node := run.site; node != nil && !around[node]; node = node.Parent {
			around[node] = true
		}
	}

	return around
}

// isPaidInside reports whether a call gives a value that is not in a Set to a function that puts it
// there before it makes a call of the walk. The calls stand in the nodes of calling.
func (proof *visitedProof) isPaidInside(run graphRun, calling map[*shimast.Node]bool) bool {
	if !run.direct || !isCode(run.code) || run.site.Kind != shimast.KindCallExpression ||
		run.code.Body().Kind != shimast.KindBlock || makesGenerator(run.code) {
		return false
	}

	// The first statement that pays or goes on decides.
	statements := run.code.Body().AsBlock().Statements.Nodes
	index := slices.IndexFunc(statements, func(statement *shimast.Node) bool {
		return proof.paysAt(run, statement) || calling[statement]
	})

	return index != notFound && proof.paysAt(run, statements[index])
}

// paysAt reports whether a statement of a function puts the value of a call into a Set that did not have
// it when the call was made.
func (proof *visitedProof) paysAt(run graphRun, statement *shimast.Node) bool {
	if statement.Kind != shimast.KindExpressionStatement {
		return false
	}

	inserted := proof.walk.found.storesIndex().insertionAt(skipOuter(statement.Expression()))

	return inserted != nil && proof.isBounded(inserted) && proof.isAbsentBefore(run, inserted, statement)
}

// isAbsentBefore reports whether a call was tested to give a value that a Set does not have, and the
// function keeps this until it puts the value there.
func (proof *visitedProof) isAbsentBefore(run graphRun, inserted *insertion, statement *shimast.Node) bool {
	test := proof.walk.newTest(inserted.value, inserted.kept)
	if test == nil {
		return false
	}

	statements := run.code.Body().AsBlock().Statements.Nodes
	if !allHold(statements[:slices.Index(statements, statement)], test.keeps) ||
		!allHold(run.code.Parameters(), test.keeps) {
		return false
	}

	value, isValue := proof.givenBy(run, test.value)
	kept, isKept := proof.givenBy(run, test.kept)

	return isValue && isKept && (&visitedTest{
		walk: proof.walk, value: value, kept: kept, set: inserted.kept, asked: nil,
	}).holdsAt(run.site)
}

// givenBy is what a reading in a function reads where the function is called.
func (proof *visitedProof) givenBy(run graphRun, read reading) (reading, bool) {
	found := proof.walk.found

	var given *shimast.Node

	switch {
	case read.variable == nil:
		callee := skipOuter(run.site.Expression())
		if !isMemberAccess(callee) {
			return read, false
		}

		given = callee.Expression()
	case read.variable.ValueDeclaration() != nil && read.variable.ValueDeclaration().Parent == run.code:
		if given = found.argumentOf(run, read.variable.ValueDeclaration()).value; given == nil {
			return read, false
		}
	default:
		return read, read.variable.ValueDeclaration() != nil && !isInside(read.variable.ValueDeclaration(), run.code)
	}

	object, isRead := found.readingOf(given)
	object.fields = slices.Concat(object.fields, read.fields)

	return object, isRead
}

// hasCircle reports whether some calls can follow each other without an end.
func hasCircle(runs []graphRun) bool {
	following := map[*shimast.Node][]*shimast.Node{}
	codes := make([]*shimast.Node, len(runs))

	for index, run := range runs {
		codes[index] = run.from
		following[run.from] = append(following[run.from], run.code)
	}

	parts := partsOfCalls(codes, following)

	return slices.ContainsFunc(runs, func(run graphRun) bool { return parts[run.from] == parts[run.code] })
}
