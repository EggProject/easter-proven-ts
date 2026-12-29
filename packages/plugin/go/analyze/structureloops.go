package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// loopStructure is a loop that walks a structure. The program does not change the objects
// during the walk, but other programs can: the emitted code counts the objects in front of
// the loop, and stops it when it has more rounds.
type loopStructure struct {
	// value names the variable that is counted.
	value *shimast.Node
	// missing is what keeps the loop from being proven to end, when only this is missing.
	missing *obstacle
	// taken declares the element that a round takes from a walked list, or is nil.
	taken *shimast.Node
	names []string
	// repeats is how often a round can put the same part into the walked list, or 0 when the
	// walked variable is no list.
	repeats int
	isEnded bool
}

// ofLoop decides whether a loop ends because it walks a structure: a variable gets a part
// of its own value in every round, or a list gives away an element in every round and
// gets only parts of it.
func (found *structures) ofLoop(loop *shimast.Node) loopStructure {
	if known, isKnown := found.loops[loop]; isKnown {
		return known
	}

	judged := loopStructure{
		value: nil, names: nil, missing: nil, taken: nil, isEnded: false, repeats: settings.EmptyLength,
	}

	if loop.Kind == shimast.KindWhileStatement || loop.Kind == shimast.KindForStatement ||
		loop.Kind == shimast.KindDoStatement {
		if walked := found.walkIn(loop); walked != nil {
			judged = found.judgeWalk(loop, walked)
		}
	}

	found.loops[loop] = judged

	return judged
}

// walkIn finds the walk of a loop, or nil.
func (found *structures) walkIn(loop *shimast.Node) *loopWalk {
	for _, find := range []func(*shimast.Node) *loopWalk{found.walkedVariable, found.walkedList, found.walkedTaken} {
		if walked := find(loop); walked != nil {
			return walked
		}
	}

	return nil
}

// loopWalk is a variable whose value, or whose elements, get lower in every round.
type loopWalk struct {
	variable *shimast.Node
	// taken declares the element that a round takes from a list, or is nil.
	taken   *shimast.Node
	names   []string
	repeats int
}

func (found *structures) judgeWalk(loop *shimast.Node, walked *loopWalk) loopStructure {
	judged := loopStructure{
		value: walked.variable, names: walked.names, missing: found.unchangedNames(walked.names), isEnded: false,
		repeats: walked.repeats, taken: walked.taken,
	}

	if judged.missing == nil && walked.repeats > settings.EmptyLength {
		judged.missing = found.filledElsewhere(loop, walked.variable)
	}

	if judged.missing == nil {
		judged.missing = found.cycleIn(walked.variable, walked.names, true)
	}

	judged.isEnded = judged.missing == nil

	return judged
}

const fillsWalkedList = "can put something into the list that the loop walks"

// filledElsewhere is the first place that can make the list of a loop longer while the loop runs,
// under another name than that of its variable, or nil when there is none.
func (found *structures) filledElsewhere(loop, list *shimast.Node) *obstacle {
	symbol := found.analyzer.valueSymbol(list)
	if value := symbol.ValueDeclaration().Initializer(); value != nil && found.analyzer.makesValue(value) {
		return nil
	}

	running := found.analyzer.growthIn(loop)

	for _, grown := range found.partsIndex().grown {
		if found.analyzer.variableOf(skipOuter(grown)) != symbol &&
			(running.unknown || isInside(grown, loop) || running.runs(grown)) && found.analyzer.canMeet(grown, list) {
			return &obstacle{node: grown.Parent, reason: fillsWalkedList}
		}
	}

	return nil
}

// walkedVariable finds a variable that gets a lower part of its value in every round.
func (found *structures) walkedVariable(loop *shimast.Node) *loopWalk {
	tried := map[*shimast.Symbol]bool{}

	var walked *loopWalk

	hasPart(loop, func(part *shimast.Node) bool {
		target := writtenVariable(part)
		if target == nil {
			return false
		}

		symbol := found.analyzer.valueSymbol(target)
		if symbol == nil || tried[symbol] {
			return false
		}

		tried[symbol] = true
		walked = found.walkOf(loop, target, symbol)

		return walked != nil
	})

	return walked
}

// writtenVariable is the variable that a plain assignment writes, or nil.
func writtenVariable(node *shimast.Node) *shimast.Node {
	if node.Kind != shimast.KindBinaryExpression ||
		node.AsBinaryExpression().OperatorToken.Kind != shimast.KindEqualsToken {
		return nil
	}

	target := skipOuter(node.AsBinaryExpression().Left)
	if target.Kind != shimast.KindIdentifier {
		return nil
	}

	return target
}

// walkOf judges the assignments of a variable in a loop. With more than one of them a
// constant can hold a part of an earlier value, so only parts of the variable itself count.
func (found *structures) walkOf(loop, target *shimast.Node, symbol *shimast.Symbol) *loopWalk {
	assignments := found.assignmentsIn(loop, symbol)
	if len(assignments) == settings.EmptyLength || !isAssignedInEveryRound(loop, symbol, found.analyzer) {
		return nil
	}

	names := found.stepsDown(loop, assignments, symbol)
	if names == nil {
		return nil
	}

	return &loopWalk{variable: target, taken: nil, names: names, repeats: settings.EmptyLength}
}

// stepsDown are the fields over which every assignment gives a variable a lower part of its
// own value, or nil when one does not.
func (found *structures) stepsDown(loop *shimast.Node, assignments []*shimast.Node, symbol *shimast.Symbol) []string {
	search := &stepSearch{
		found: found, home: loop.Statement(), isRoot: func(other *shimast.Symbol) bool { return other == symbol },
		passes: func(*shimast.Node) bool { return false }, isInBranch: false,
		isFilled: len(assignments) == singleArgument && found.asksForElement(loop, symbol),
	}

	var names []string

	for _, assignment := range assignments {
		if len(assignments) > singleArgument {
			search.home = assignment
		}

		path := search.of(assignment.AsBinaryExpression().Right)
		if path == nil || !path.isLower {
			return nil
		}

		names = withNames(names, path.names...)
	}

	return names
}

// asksForElement reports whether a loop asks in front of each round whether a list has an element.
func (found *structures) asksForElement(loop *shimast.Node, list *shimast.Symbol) bool {
	condition := goesOnWhile(loop)

	return condition != nil && loop.Kind != shimast.KindDoStatement &&
		slices.ContainsFunc(conjunctsOf(condition), func(part *shimast.Node) bool {
			named := filledList(part)

			return named != nil && found.analyzer.valueSymbol(named) == list
		})
}

// assignmentsIn are the assignments of a variable in a loop, or nothing when something else
// than a plain assignment in the same function can write the variable.
func (found *structures) assignmentsIn(loop *shimast.Node, symbol *shimast.Symbol) []*shimast.Node {
	if symbol.ValueDeclaration() == nil || isInside(symbol.ValueDeclaration(), loop.Statement()) {
		return nil
	}

	var assignments []*shimast.Node

	isPlain := found.analyzer.everyUse(symbol, func(mention *shimast.Node) bool {
		if !isWriteTarget(mention) || mention.Parent.Name() == mention {
			return true
		}

		assignment := withOuter(mention).Parent
		assignments = append(assignments, assignment)

		return outerFunction(mention) == outerFunction(loop) && writtenVariable(assignment) == mention
	})
	if !isPlain {
		return nil
	}

	return slices.DeleteFunc(assignments, func(assignment *shimast.Node) bool { return !isInside(assignment, loop) })
}

// isAssignedInEveryRound reports whether every way through a round of a loop writes a
// variable.
func isAssignedInEveryRound(loop *shimast.Node, symbol *shimast.Symbol, analyzer *Analyzer) bool {
	writes := func(expression *shimast.Node) bool {
		target := writtenVariable(skipOuter(expression))

		return target != nil && analyzer.valueSymbol(target) == symbol
	}

	if loop.Kind == shimast.KindForStatement {
		if step := loop.AsForStatement().Incrementor; step != nil && writes(step) {
			return true
		}
	}

	return !skipsRest(loop.Statement()) && alwaysDoes(loop.Statement(), writes)
}

// alwaysDoes reports whether every way to the end of a statement runs an expression that
// is asked for.
func alwaysDoes(statement *shimast.Node, asked func(expression *shimast.Node) bool) bool {
	switch statement.Kind {
	case shimast.KindExpressionStatement:
		return asked(statement.Expression())
	case shimast.KindReturnStatement, shimast.KindThrowStatement:
		return true
	case shimast.KindBlock:
		return slices.ContainsFunc(statement.AsBlock().Statements.Nodes, func(part *shimast.Node) bool {
			return alwaysDoes(part, asked)
		})
	case shimast.KindIfStatement:
		choice := statement.AsIfStatement()

		return choice.ElseStatement != nil && alwaysDoes(choice.ThenStatement, asked) &&
			alwaysDoes(choice.ElseStatement, asked)
	default:
		return false
	}
}

// walkedList finds a list that loses an element in every round and gets only lower parts
// of it. The heights of its elements then fall in the order of finite multisets by
// Dershowitz and Manna, which has no endless way down.
func (found *structures) walkedList(loop *shimast.Node) *loopWalk {
	condition := goesOnWhile(loop)
	if condition == nil || loop.Kind == shimast.KindDoStatement || loop.Statement().Kind != shimast.KindBlock {
		return nil
	}

	for _, part := range conjunctsOf(condition) {
		if walked := found.walkOfList(loop, filledList(part)); walked != nil {
			return walked
		}
	}

	return nil
}

// walkedTaken finds the list of a loop whose variable gets an element of it in front of every
// round, as in for (let node = stack.pop(); node !== undefined; node = stack.pop()). The
// element of the round belongs to the list then: a round puts lower parts of it in its place.
func (found *structures) walkedTaken(loop *shimast.Node) *loopWalk {
	if loop.Kind != shimast.KindForStatement {
		return nil
	}

	head := loop.AsForStatement()

	symbol := found.stepVariable(loop)
	if symbol == nil || !found.isThere(head.Condition, symbol) {
		return nil
	}

	next := skipOuter(skipOuter(head.Incrementor).AsBinaryExpression().Right)
	list := poppedList(next)

	listSymbol := found.listVariable(list)
	if listSymbol == nil || !found.takesFrom(next, listSymbol) ||
		!found.takesFrom(skipOuter(symbol.ValueDeclaration().Initializer()), listSymbol) {
		return nil
	}

	return found.walkFrom(loop, list, listSymbol, symbol)
}

// stepVariable is the variable that a for loop declares with a value and that only its last
// part writes, when the loop has a condition, or nil.
func (found *structures) stepVariable(loop *shimast.Node) *shimast.Symbol {
	head := loop.AsForStatement()
	if head.Initializer == nil || head.Condition == nil || head.Incrementor == nil {
		return nil
	}

	written := writtenVariable(skipOuter(head.Incrementor))
	if written == nil {
		return nil
	}

	symbol := found.analyzer.valueSymbol(written)
	if symbol == nil || len(found.assignmentsIn(loop, symbol)) != singleArgument {
		return nil
	}

	if !startsIn(symbol.ValueDeclaration(), head.Initializer) {
		return nil
	}

	return symbol
}

// startsIn reports whether a list of declarations with let declares a variable with a value.
func startsIn(declaration, list *shimast.Node) bool {
	return declaration != nil && declaration.Kind == shimast.KindVariableDeclaration &&
		declaration.Parent == list && isBlockScoped(declaration) && declaration.Initializer() != nil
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

// isThere reports whether a condition holds only when a variable is not undefined.
func (found *structures) isThere(condition *shimast.Node, symbol *shimast.Symbol) bool {
	return slices.ContainsFunc(conjunctsOf(condition), func(part *shimast.Node) bool {
		part = skipOuter(part)
		if part.Kind == shimast.KindBinaryExpression {
			part = found.differsFromUndefined(part.AsBinaryExpression())
		}

		return part != nil && part.Kind == shimast.KindIdentifier && found.analyzer.valueSymbol(part) == symbol
	})
}

// differsFromUndefined is the left side of a comparison that holds only when this side is not
// undefined, or nil.
func (found *structures) differsFromUndefined(comparison *shimast.BinaryExpression) *shimast.Node {
	isUndefined := found.analyzer.checker.GetTypeAtLocation(comparison.Right).Flags()&
		shimchecker.TypeFlagsUndefined != noFlags
	differs := comparison.OperatorToken.Kind == shimast.KindExclamationEqualsEqualsToken ||
		comparison.OperatorToken.Kind == shimast.KindExclamationEqualsToken

	if !isUndefined || !differs {
		return nil
	}

	return skipOuter(comparison.Left)
}

// filledList is the variable of a list that a condition proves to have an element.
func filledList(condition *shimast.Node) *shimast.Node {
	condition = skipOuter(condition)
	length := condition

	if condition.Kind == shimast.KindBinaryExpression {
		comparison := condition.AsBinaryExpression()
		right := skipOuter(comparison.Right)

		if right.Kind != shimast.KindNumericLiteral || right.Text() != "0" || !slices.Contains([]shimast.Kind{
			shimast.KindGreaterThanToken, shimast.KindExclamationEqualsEqualsToken, shimast.KindExclamationEqualsToken,
		}, comparison.OperatorToken.Kind) {
			return nil
		}

		length = skipOuter(comparison.Left)
	}

	if !accessedNameIs(length, lengthProperty) || skipOuter(length.Expression()).Kind != shimast.KindIdentifier {
		return nil
	}

	return skipOuter(length.Expression())
}

// takenElement is the constant that gets the element which every round takes from a list.
func (found *structures) takenElement(loop *shimast.Node, list *shimast.Symbol) *shimast.Symbol {
	keepsTaken := func(declaration *shimast.Node) bool { return found.keepsTaken(declaration, list) }

	for _, statement := range loop.Statement().AsBlock().Statements.Nodes {
		declarations := declaredBy(statement)

		if index := slices.IndexFunc(declarations, keepsTaken); index >= settings.FirstElement {
			return declarations[index].Symbol()
		}

		if skipsRest(statement) {
			return nil
		}
	}

	return nil
}

// skipsRest reports whether a statement can start the next round of a loop.
func skipsRest(statement *shimast.Node) bool {
	isContinue := func(part *shimast.Node) bool { return part.Kind == shimast.KindContinueStatement }

	return isContinue(statement) || contains(statement, isContinue)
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
func (found *structures) keepsTaken(declaration *shimast.Node, list *shimast.Symbol) bool {
	return declaration.Name().Kind == shimast.KindIdentifier && declaration.Initializer() != nil &&
		isBlockScoped(declaration) && !found.getsOtherValues(declaration.Symbol()) &&
		found.takesFrom(skipOuter(declaration.Initializer()), list)
}

func (found *structures) takesFrom(call *shimast.Node, list *shimast.Symbol) bool {
	if !isMethodCall(call, popMethod) && !isMethodCall(call, shiftMethod) {
		return false
	}

	object := skipOuter(skipOuter(call.Expression()).Expression())

	return object.Kind == shimast.KindIdentifier && found.analyzer.valueSymbol(object) == list &&
		found.isPlainArray(object)
}

// walkOfList judges what a list gets in a loop.
func (found *structures) walkOfList(loop, list *shimast.Node) *loopWalk {
	symbol := found.listVariable(list)
	if symbol == nil {
		return nil
	}

	taken := found.takenElement(loop, symbol)
	if taken == nil {
		return nil
	}

	return found.walkFrom(loop, list, symbol, taken)
}

// walkFrom judges what a list gets in a loop whose rounds take the element taken from it.
func (found *structures) walkFrom(loop, list *shimast.Node, symbol, taken *shimast.Symbol) *loopWalk {
	search := &stepSearch{
		found: found, home: loop.Statement(), isRoot: func(other *shimast.Symbol) bool { return other == taken },
		passes: func(*shimast.Node) bool { return true }, isFilled: false, isInBranch: false,
	}
	walked := &loopWalk{variable: list, taken: taken.ValueDeclaration(), names: nil, repeats: singleArgument}

	if !found.analyzer.everyUse(symbol, func(mention *shimast.Node) bool {
		return mention.Parent == symbol.ValueDeclaration() || search.keepsWalk(mention, loop, walked)
	}) {
		return nil
	}

	return walked
}

// listVariable is the variable of a list that always holds the same list, or nil.
func (found *structures) listVariable(list *shimast.Node) *shimast.Symbol {
	if list == nil {
		return nil
	}

	symbol := found.analyzer.valueSymbol(list)
	if symbol == nil || symbol.ValueDeclaration() == nil ||
		symbol.ValueDeclaration().Kind != shimast.KindVariableDeclaration || found.getsOtherValues(symbol) {
		return nil
	}

	return symbol
}

// keepsWalk judges one use of a list: it only looks at the list, or puts parts into it.
func (search *stepSearch) keepsWalk(mention, loop *shimast.Node, walked *loopWalk) bool {
	if !search.found.runsInPlace(mention, loop) || isWriteTarget(mention) {
		return false
	}

	growth := search.found.growthBy(mention)
	if growth == nil {
		return search.found.onlyLooksAt(mention)
	}

	return !isInside(growth, loop) || search.addParts(growth, loop, walked)
}

// addParts adds the fields over which the arguments of a method are lower than the root,
// and reports false when one of them is not, or when nothing shows how often a round gives
// the same part: the emitted code could not count the rounds then.
func (search *stepSearch) addParts(growth, loop *shimast.Node, walked *loopWalk) bool {
	if !isMethodCall(growth, pushMethod) && !isMethodCall(growth, unshiftMethod) {
		return false
	}

	for _, argument := range valuesGiven(growth) {
		path := search.ofArgument(argument)
		if path == nil || !path.isLower || !search.found.isGivenOnce(growth, loop, path) {
			return false
		}

		walked.names = withNames(walked.names, path.names...)
		walked.repeats++
	}

	return true
}

// ofArgument is the path to an argument, or to the elements of a list that is spread.
func (search *stepSearch) ofArgument(argument *shimast.Node) *structuralPath {
	if isSpread(argument) {
		return search.ofElement(argument.Expression())
	}

	return search.of(argument)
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

	if !found.analyzer.everyUse(counter, func(mention *shimast.Node) bool {
		return mention.Parent.Name() == mention || !isWriteTarget(mention) || mention == counted
	}) {
		return nil
	}

	return counter.ValueDeclaration()
}

// countedBy is what ++ or -- writes, or nil for every other expression.
func countedBy(step *shimast.Node) *shimast.Node {
	if step == nil {
		return nil
	}

	var counted *shimast.Node

	switch step.Kind {
	case shimast.KindPostfixUnaryExpression:
		counted = skipOuter(step.AsPostfixUnaryExpression().Operand)
	case shimast.KindPrefixUnaryExpression:
		counted = skipOuter(step.AsPrefixUnaryExpression().Operand)
	default:
		return nil
	}

	if !isWriteTarget(counted) {
		return nil
	}

	return counted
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
