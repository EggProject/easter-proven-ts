package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// takenElement is an element that every round of a loop takes from a list before it uses it.
type takenElement struct {
	// list is the name of the list in the call of pop or shift.
	list *shimast.Node
	// variable gets the element.
	variable *shimast.Symbol
	// place is the statement of the body that takes the element, or nil when the head does.
	place *shimast.Node
	// paths lead to the parts of the element that a round puts into the list.
	paths []*structuralPath
	// isByPlace says that the element stays in the list (takenByPlace).
	isByPlace bool
}

// repeats is how often the parts behind one field of the element can go into the list in one round.
// Two parts behind different fields stand on different ways, which the emitted code counts apart. The
// element that is a list, or whose fields all are read, has no field that tells the ways apart.
func (search *stepSearch) repeats(paths []*structuralPath) int {
	all, most, byName := settings.EmptyLength, singleArgument, map[string]int{}

	for _, path := range paths {
		all += path.times

		for _, name := range path.names {
			byName[name] += path.times
			most = max(most, byName[name])
		}
	}

	if byName[everyField] > settings.EmptyLength || slices.ContainsFunc(paths, func(path *structuralPath) bool {
		return search.mayBeList(path.root)
	}) {
		return max(all, singleArgument)
	}

	return most
}

// walkedList finds a list that loses an element in every round and gets only lower parts
// of it. The heights of its elements then fall in the order of finite multisets by
// Dershowitz and Manna, which has no endless way down
// (https://en.wikipedia.org/wiki/Dershowitz%E2%80%93Manna_ordering).
func (found *structures) walkedList(loop *shimast.Node) *loopWalk {
	var taking []*takenElement
	if loop.Kind != shimast.KindForOfStatement {
		taking = found.takenIn(loop)
	}

	for _, taken := range slices.Concat(taking, found.takenByPlace(loop)) {
		list := found.listVariable(taken.list)
		if list == nil || !found.endsWhenTaken(loop, taken, list) {
			continue
		}

		if walked := found.walkFrom(loop, taken, list); walked != nil {
			return walked
		}
	}

	return nil
}

// isWalkOver tells a walk from a traversal: a loop that reads a list by place and adds no part itself.
// Unknown code counts as an addition there, so either each call makes the list anew, or no such code
// runs.
func (found *structures) isWalkOver(loop *shimast.Node, taken *takenElement, list *shimast.Symbol) bool {
	return !taken.isByPlace || len(taken.paths) > settings.EmptyLength || found.isMadeFor(list, loop) ||
		!waitsIn(loop) && !found.analyzer.growthIn(loop).unknown
}

// endsWhenTaken reports whether a loop ends when its list has no element that no round has had.
func (found *structures) endsWhenTaken(loop *shimast.Node, taken *takenElement, list *shimast.Symbol) bool {
	return taken.isByPlace || found.endsWithout(loop, taken, list)
}

// takenIn are the elements that every round of a loop takes from a list.
func (found *structures) takenIn(loop *shimast.Node) []*takenElement {
	if taken := found.takenByStep(loop); taken != nil {
		return []*takenElement{taken}
	}

	return slices.Concat(found.takenByCondition(loop), found.takenInBody(loop))
}

// takenByStep is the element of a loop whose variable gets one in front of every round, as in
// for (let node = stack.pop(); node !== undefined; node = stack.pop()). The element of the round
// belongs to the list then: a round puts lower parts of it in its place.
func (found *structures) takenByStep(loop *shimast.Node) *takenElement {
	symbol := found.stepVariable(loop)
	if symbol == nil {
		return nil
	}

	next := found.assignmentWith(loop.AsForStatement().Incrementor, func(target *shimast.Node) bool {
		return found.analyzer.valueSymbol(target) == symbol
	}).AsBinaryExpression().Right

	list := found.listVariable(poppedList(next))
	if list == nil || !found.takesFrom(skipOuter(next), list) ||
		!found.takesFrom(skipOuter(symbol.ValueDeclaration().Initializer()), list) {
		return nil
	}

	return &takenElement{list: poppedList(next), variable: symbol, place: nil, paths: nil, isByPlace: false}
}

// assignmentWith is the plain assignment to a variable that is asked for among the parts of an
// expression which always run, or nil.
func (found *structures) assignmentWith(
	expression *shimast.Node, asked func(target *shimast.Node) bool,
) *shimast.Node {
	return firstPart(expression, func(node *shimast.Node) bool {
		target := writtenVariable(node)

		return target != nil && asked(target) &&
			found.analyzer.newPathSearch(func(part *shimast.Node) bool { return part == node }).always(expression)
	})
}

// takenByCondition are the elements that the condition of a loop takes in front of every round, as in
// while ((node = stack.pop()) !== undefined).
func (found *structures) takenByCondition(loop *shimast.Node) []*takenElement {
	condition := guardOf(loop)
	if condition == nil {
		return nil
	}

	var all []*takenElement

	for _, part := range conjunctsOf(condition) {
		if taken := found.takenBy(loop, found.assignmentWith(part, isAnyVariable), nil); taken != nil {
			all = append(all, taken)
		}
	}

	return all
}

func isAnyVariable(*shimast.Node) bool { return true }

// takenInBody are the elements that statements of the body take, as long as none of them can start the
// next round.
func (found *structures) takenInBody(loop *shimast.Node) []*takenElement {
	if loop.Statement().Kind != shimast.KindBlock {
		return nil
	}

	var all []*takenElement

	for _, statement := range loop.Statement().AsBlock().Statements.Nodes {
		all = append(all, found.takenByStatement(loop, statement)...)

		if found.continues(statement, loop) {
			break
		}
	}

	return all
}

// takenByStatement are the elements that a statement keeps in a new or in an outer variable.
func (found *structures) takenByStatement(loop, statement *shimast.Node) []*takenElement {
	if statement.Kind == shimast.KindExpressionStatement {
		if taken := found.takenBy(loop, skipOuter(statement.Expression()), statement); taken != nil {
			return []*takenElement{taken}
		}
	}

	var all []*takenElement

	for _, declaration := range declaredBy(statement) {
		if found.keepsTaken(declaration) {
			all = append(all, &takenElement{
				list: poppedList(declaration.Initializer()), variable: declaration.Symbol(),
				place: statement, paths: nil, isByPlace: false,
			})
		}
	}

	return all
}

// takenBy is the element that an assignment to a variable from outside of a loop takes, or nil. Every
// other use of the variable in the loop stands behind it, so it reads the element of its own round.
func (found *structures) takenBy(loop, assignment, place *shimast.Node) *takenElement {
	if assignment == nil || writtenVariable(assignment) == nil || !found.takes(assignment.AsBinaryExpression().Right) {
		return nil
	}

	target := writtenVariable(assignment)

	symbol := found.analyzer.valueSymbol(target)
	if symbol == nil || !slices.Equal(found.assignmentsIn(loop, symbol), []*shimast.Node{assignment}) ||
		!isOwnVariable(symbol, loop) && found.runsAgain(loop, loop) || !found.isUsedBehind(symbol, assignment, loop) {
		return nil
	}

	return &takenElement{
		list: poppedList(assignment.AsBinaryExpression().Right), variable: symbol, place: place, paths: nil,
		isByPlace: false,
	}
}

// isUsedBehind reports whether every other use of a variable in a loop stands behind an assignment.
func (found *structures) isUsedBehind(symbol *shimast.Symbol, assignment, loop *shimast.Node) bool {
	return found.analyzer.everyMention(symbol, func(mention *shimast.Node) bool {
		return isInside(mention, assignment) || !isInside(mention, loop) || mention.Pos() > assignment.End()
	})
}

// takes reports whether an expression takes an element from the list of a variable.
func (found *structures) takes(expression *shimast.Node) bool {
	list := poppedList(expression)

	return list != nil && found.takesFrom(skipOuter(expression), found.analyzer.valueSymbol(list))
}

// endsWithout reports whether a loop has no next round when its list has no element left: it asks for
// one in front of each round, or it leaves when it got none.
func (found *structures) endsWithout(loop *shimast.Node, taken *takenElement, list *shimast.Symbol) bool {
	if found.asksForElement(loop, list) {
		return true
	}

	isTaken := func(node *shimast.Node) bool {
		if target := writtenVariable(node); target != nil {
			node = target
		}

		return node.Kind == shimast.KindIdentifier && found.analyzer.valueSymbol(node) == taken.variable
	}

	if taken.place == nil {
		return found.isDefinedIn(guardOf(loop), isTaken)
	}

	return found.leavesWithout(loop, taken.place, isTaken)
}

// leavesWithout reports whether a statement behind the one that takes an element leaves the loop when
// the element is undefined.
func (found *structures) leavesWithout(loop, place *shimast.Node, isTaken func(node *shimast.Node) bool) bool {
	statements := loop.Statement().AsBlock().Statements.Nodes

	for _, statement := range statements[slices.Index(statements, place)+singleMember:] {
		if statement.Kind == shimast.KindIfStatement && found.leavesBy(statement.AsIfStatement(), loop, isTaken) {
			return true
		}

		if found.continues(statement, loop) {
			return false
		}
	}

	return false
}

// leavesBy reports whether a choice leaves a loop when an expression that is asked for is undefined.
func (found *structures) leavesBy(
	choice *shimast.IfStatement, loop *shimast.Node, isTaken func(node *shimast.Node) bool,
) bool {
	return found.isMissingIn(choice.Expression, isTaken) && found.leavesLoop(choice.ThenStatement, loop) ||
		found.isDefinedIn(choice.Expression, isTaken) && found.leavesLoop(choice.ElseStatement, loop)
}

// stepVariable is the variable that a for loop declares with a value and that only its last
// part writes, when the loop has a condition, or nil.
func (found *structures) stepVariable(loop *shimast.Node) *shimast.Symbol {
	if loop.Kind != shimast.KindForStatement {
		return nil
	}

	head := loop.AsForStatement()
	if head.Initializer == nil || head.Condition == nil || head.Incrementor == nil {
		return nil
	}

	step := found.assignmentWith(head.Incrementor, isAnyVariable)
	if step == nil {
		return nil
	}

	symbol := found.analyzer.valueSymbol(writtenVariable(step))
	if symbol == nil || len(found.assignmentsIn(loop, symbol)) != singleArgument ||
		!startsIn(symbol.ValueDeclaration(), head.Initializer) {
		return nil
	}

	return symbol
}

// startsIn reports whether a list of declarations with let declares a variable with a value.
func startsIn(declaration, list *shimast.Node) bool {
	return declaration != nil && declaration.Kind == shimast.KindVariableDeclaration &&
		declaration.Parent == list && isBlockVariable(declaration) && declaration.Initializer() != nil
}

// poppedList is the variable of the list that a call such as stack.pop() is made on, or nil.
func poppedList(call *shimast.Node) *shimast.Node {
	call = skipOuter(call)
	if call.Kind != shimast.KindCallExpression || !isMemberAccess(skipOuter(call.Expression())) {
		return nil
	}

	list := skipOuter(skipOuter(call.Expression()).Expression())
	if list.Kind != shimast.KindIdentifier {
		return nil
	}

	return list
}

// declaredBy are the variables that a statement declares.
func declaredBy(statement *shimast.Node) []*shimast.Node {
	if statement.Kind != shimast.KindVariableStatement {
		return nil
	}

	return statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes
}

// keepsTaken reports whether a declaration is a constant with an element that it takes from
// a list.
func (found *structures) keepsTaken(declaration *shimast.Node) bool {
	return declaration.Name().Kind == shimast.KindIdentifier && declaration.Initializer() != nil &&
		isBlockVariable(declaration) && !found.getsOtherValues(declaration.Symbol()) &&
		found.takes(declaration.Initializer())
}

func (found *structures) takesFrom(call *shimast.Node, list *shimast.Symbol) bool {
	if !isMethodCall(call, popMethod) && !isMethodCall(call, shiftMethod) {
		return false
	}

	object := skipOuter(skipOuter(call.Expression()).Expression())

	return object.Kind == shimast.KindIdentifier && found.analyzer.valueSymbol(object) == list &&
		found.isPlainArray(object)
}

// walkFrom judges what a list gets in a loop whose rounds take an element from it.
func (found *structures) walkFrom(loop *shimast.Node, taken *takenElement, list *shimast.Symbol) *loopWalk {
	search := &stepSearch{
		found: found, home: loop.Statement(),
		isRoot: func(other *shimast.Symbol) bool { return other == taken.variable },
		passes: func(*shimast.Node) bool { return true }, isFilled: false, isInBranch: false,
		isInList: false, isSpread: false, followed: nil,
	}
	walked := &loopWalk{variable: taken.list, taken: taken, names: nil, repeats: singleArgument}

	if !found.analyzer.everyMention(list, func(mention *shimast.Node) bool {
		return mention.Parent == list.ValueDeclaration() || search.keepsWalk(mention, loop, walked)
	}) {
		return nil
	}

	if !found.isWalkOver(loop, taken, list) {
		return nil
	}

	walked.repeats = search.repeats(taken.paths)

	return walked
}

// listVariable is the variable of a list that always holds the same list, or nil. What a caller does
// with the list of a parameter is asked where the loop is judged (filledElsewhere).
func (found *structures) listVariable(list *shimast.Node) *shimast.Symbol {
	if list == nil {
		return nil
	}

	symbol := found.analyzer.valueSymbol(list)
	if symbol == nil || symbol.ValueDeclaration() == nil || found.getsOtherValues(symbol) {
		return nil
	}

	switch declaration := symbol.ValueDeclaration(); declaration.Kind {
	case shimast.KindVariableDeclaration:
		return symbol
	case shimast.KindParameter:
		if mentionsArguments(declaration.Parent) || declaration.Initializer() != nil {
			return nil
		}

		return symbol
	default:
		return nil
	}
}

// keepsWalk judges one use of a list: it only looks at the list, puts parts into it, or gives it away
// when the loop is over.
func (search *stepSearch) keepsWalk(mention, loop *shimast.Node, walked *loopWalk) bool {
	if !search.found.runsInPlace(mention, loop) || isWriteTarget(mention) ||
		walked.taken.isByPlace && isInside(mention, loop) && movesElements(mention) {
		return false
	}

	growth := search.found.growthBy(mention)
	if growth == nil {
		return search.found.onlyLooksAt(mention) || search.found.isOver(mention, loop)
	}

	return !isInside(growth, loop) || search.addParts(growth, loop, walked)
}

// isOver reports whether a loop has ended for good when a place gets its list: the place stands behind
// the loop or in a return, and the list is made anew in front of each run of the loop.
func (found *structures) isOver(mention, loop *shimast.Node) bool {
	declaration := found.analyzer.valueSymbol(mention).ValueDeclaration()

	if declaration.Kind != shimast.KindVariableDeclaration || outerFunction(declaration) == nil ||
		outerFunction(declaration) != outerFunction(loop) || outerFunction(mention) != outerFunction(loop) ||
		!isMadeInEveryRound(declaration, loop) {
		return false
	}

	return !isInside(mention, loop) && mention.Pos() > loop.End() || isReturned(mention, loop)
}

// isReturned reports whether a place in a loop or in a function runs only when a return leaves it.
// Behind a return, a finally can still start the next round.
func isReturned(place, outer *shimast.Node) bool {
	isReturning := false

	for node := place; node != outer; node = node.Parent {
		if node == nil || node.Kind == shimast.KindTryStatement {
			return false
		}

		isReturning = isReturning || node.Kind == shimast.KindReturnStatement
	}

	return isReturning
}

// addParts adds the fields over which the arguments of a method are lower than the root,
// and reports false when one of them is not, or when nothing shows how often a round gives
// the same part: the emitted code could not count the rounds then.
func (search *stepSearch) addParts(growth, loop *shimast.Node, walked *loopWalk) bool {
	if !isMethodCall(growth, pushMethod) && !isMethodCall(growth, unshiftMethod) {
		return false
	}

	return !slices.ContainsFunc(valuesGiven(growth), func(argument *shimast.Node) bool {
		sources := search.found.handedOfList([]*shimast.Node{argument})

		return (!sources.givesNothing() || !search.isAboveNothing(growth, loop, walked)) &&
			!search.addPart(search.ofSources(sources), growth, loop, walked)
	})
}

// addPart is addParts for the path to one argument.
func (search *stepSearch) addPart(path *structuralPath, growth, loop *shimast.Node, walked *loopWalk) bool {
	if path == nil || !path.isLower || path.times == settings.EmptyLength ||
		!search.found.isGivenOnce(growth, loop, path) {
		return false
	}

	walked.names = withNames(walked.names, path.names...)
	walked.taken.paths = append(walked.taken.paths, path)

	return true
}

// isAboveNothing reports whether the element of a round is an object where a round puts undefined or null
// into the list. The round of such an element puts nothing there, and it does not count as one.
func (search *stepSearch) isAboveNothing(growth, loop *shimast.Node, walked *loopWalk) bool {
	root := walked.taken.variable

	return !search.mayBeList(root) && (search.found.isObjectAt(search.namingRoot(root, growth, growth)) ||
		search.found.isObjectBehind(growth, root)) && search.found.isGivenOnce(growth, loop, whatItHeld(growth))
}

// isObjectBehind is isObjectAt for a place that does not name the variable: the conditions around the
// place and in front of it say that the value is there.
func (found *structures) isObjectBehind(place *shimast.Node, variable *shimast.Symbol) bool {
	if variable.ValueDeclaration() == nil || found.getsOtherValues(variable) {
		return false
	}

	missing, isAbsentUnseen := onlyKinds(undefinedKind), found.analyzer.trustOfName(variable).absent

	declared := shimchecker.Checker_getTypeOfSymbol(found.analyzer.checker, variable)
	for _, part := range found.analyzer.unionParts(declared) {
		switch flags := part.Flags(); {
		case flags&shimchecker.TypeFlagsUndefined != noFlags:
		case flags&shimchecker.TypeFlagsNull != noFlags:
			isAbsentUnseen = true
		case isPrimitiveType(part):
			return false
		default:
		}
	}

	if isAbsentUnseen {
		missing = onlyKinds(absentKinds)
	}

	search := &stateSearch{
		found: found, site: place, steps: settings.StateQuestionLimit,
		own: map[*shimast.Symbol]testedValues{variable: missing},
	}
	search.addConditions(outerFunction(place))

	return search.own[variable].isNothing()
}

// isGivenOnce reports whether every run of a place in one round of a loop gives another
// part: the path goes through the variable of each loop and callback around the place.
func (found *structures) isGivenOnce(place, loop *shimast.Node, path *structuralPath) bool {
	for outer := place.Parent; outer != loop; outer = outer.Parent {
		if !repeats(outer, place) {
			continue
		}

		if variable := found.variableOfRound(outer); variable == nil || !slices.Contains(path.through, variable) {
			return false
		}
	}

	return true
}

// repeats reports whether a node around a place can run the place more than once.
func repeats(outer, place *shimast.Node) bool {
	if outer.Kind == shimast.KindForOfStatement {
		return isInside(place, outer.Statement())
	}

	return isFunctionExpression(outer) || isLoop(outer)
}

// variableOfRound is the variable that has another value in every run of a loop or of a
// callback, or nil.
func (found *structures) variableOfRound(repeated *shimast.Node) *shimast.Node {
	switch {
	case isFunctionExpression(repeated):
		parameters := parametersOf(repeated)

		given := found.callbackCall(withOuter(repeated).Parent)
		if given == nil || given.position >= len(parameters) {
			return nil
		}

		return parameters[given.position]
	case repeated.Kind == shimast.KindForOfStatement:
		if repeated.Initializer().Kind != shimast.KindVariableDeclarationList {
			return nil
		}

		return repeated.Initializer().AsVariableDeclarationList().Declarations.Nodes[settings.FirstElement]
	case repeated.Kind == shimast.KindForStatement:
		return found.countedVariable(repeated)
	default:
		return nil
	}
}

// countedVariable is the variable that a for statement raises or lowers by one behind
// every round, and that nothing else writes, or nil.
func (found *structures) countedVariable(loop *shimast.Node) *shimast.Node {
	counted := countedBy(loop.AsForStatement().Incrementor)
	if counted == nil {
		return nil
	}

	counter := found.analyzer.variableOf(counted)
	if counter == nil || counter.ValueDeclaration() == nil ||
		counter.ValueDeclaration().Parent.Parent != loop {
		return nil
	}

	if !found.analyzer.everyMention(counter, func(mention *shimast.Node) bool {
		return mention.Parent.Name() == mention || !isWriteTarget(mention) || mention == counted
	}) {
		return nil
	}

	return counter.ValueDeclaration()
}

// countedBy is what a step such as i++, i -= 2 or i = i + 1 writes, or nil for every other expression.
func countedBy(step *shimast.Node) *shimast.Node {
	if step == nil {
		return nil
	}

	var counted *shimast.Node

	switch step = skipOuter(step); step.Kind {
	case shimast.KindPostfixUnaryExpression:
		counted = skipOuter(step.AsPostfixUnaryExpression().Operand)
	case shimast.KindPrefixUnaryExpression:
		counted = skipOuter(step.AsPrefixUnaryExpression().Operand)
	case shimast.KindBinaryExpression:
		counted = countedByOperator(step.AsBinaryExpression())
	default:
		return nil
	}

	if counted == nil || !isWriteTarget(counted) {
		return nil
	}

	return counted
}

// countedByOperator is the variable that gets a whole number more or less, or nil.
func countedByOperator(step *shimast.BinaryExpression) *shimast.Node {
	switch step.OperatorToken.Kind {
	case shimast.KindPlusEqualsToken, shimast.KindMinusEqualsToken:
		if isWholeStep(step.Right) {
			return skipOuter(step.Left)
		}
	case shimast.KindEqualsToken:
		sum := skipOuter(step.Right)
		if sum.Kind == shimast.KindBinaryExpression && addsTo(sum.AsBinaryExpression(), skipOuter(step.Left)) {
			return skipOuter(step.Left)
		}
	default:
	}

	return nil
}

// addsTo reports whether a calculation adds a whole number to a variable or takes one away.
func addsTo(sum *shimast.BinaryExpression, variable *shimast.Node) bool {
	operator, first := sum.OperatorToken.Kind, skipOuter(sum.Left)

	return (operator == shimast.KindPlusToken || operator == shimast.KindMinusToken) && isWholeStep(sum.Right) &&
		variable.Kind == shimast.KindIdentifier && first.Kind == shimast.KindIdentifier &&
		first.Text() == variable.Text()
}

// isWholeStep reports whether an expression is a written whole number other than 0.
func isWholeStep(step *shimast.Node) bool {
	step = skipOuter(step)
	if step.Kind != shimast.KindNumericLiteral {
		return false
	}

	number, parseError := strconv.Atoi(step.Text())

	return parseError == nil && number > settings.Zero
}

// runsInPlace reports whether a place runs in the same call of the function as a loop: it
// stands in the function itself, or in callbacks that a method of an array runs at once.
func (found *structures) runsInPlace(place, loop *shimast.Node) bool {
	home := outerFunction(loop)

	for function := outerFunction(place); function != home; function = outerFunction(function) {
		if function == nil {
			return false
		}

		given := found.callbackCall(withOuter(function).Parent)
		if given == nil || skipOuter(given.callback) != function {
			return false
		}
	}

	return true
}
