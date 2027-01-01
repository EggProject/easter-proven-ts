package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// reading is an expression that gives the same value again as long as nothing writes its variable or
// one of its fields, such as node, this.seen or step.item.id.
type reading struct {
	// variable is nil for this.
	variable *shimast.Symbol
	fields   []string
}

func (read reading) equals(other reading) bool {
	return read.variable == other.variable && slices.Equal(read.fields, other.fields)
}

// readingOf is the reading of an expression, and false for every other one.
func (found *structures) readingOf(expression *shimast.Node) (reading, bool) {
	expression = skipOuter(expression)

	switch {
	case expression.Kind == shimast.KindThisKeyword:
		return reading{variable: nil, fields: nil}, true
	case expression.Kind == shimast.KindIdentifier:
		variable := found.analyzer.valueSymbol(expression)

		return reading{variable: variable, fields: nil}, variable != nil
	case !isMemberAccess(expression) || expression.Flags&shimast.NodeFlagsOptionalChain != noFlags:
		return reading{variable: nil, fields: nil}, false
	default:
	}

	name, isKnown := found.analyzer.accessedName(expression)
	if !isKnown || found.runsCodeToRead(expression, name) {
		return reading{variable: nil, fields: nil}, false
	}

	object, isRead := found.readingOf(expression.Expression())
	object.fields = append(slices.Clone(object.fields), name)

	return object, isRead
}

// runsCodeToRead reports whether a member can give another value at each read.
func (found *structures) runsCodeToRead(access *shimast.Node, name string) bool {
	member := found.memberSymbol(access, name)

	return member == nil && !isNumberName(name) || member != nil && !isNumberName(name) &&
		slices.ContainsFunc(member.Declarations(), func(declaration *shimast.Node) bool {
			return isPlatformFile(sourceFileOf(declaration))
		}) ||
		len(found.analyzer.accessorsNamed(name, readAccess, access.Expression())) > settings.EmptyLength
}

// visitedTest asks whether a value is known not to be in a Set or a Map.
type visitedTest struct {
	walk *visitedWalk
	// set is an expression that stands for the Set or the Map.
	set *shimast.Node
	// asked is the constant that holds the answer of the test, when a condition reads one. The test
	// was made where the constant is declared.
	asked       *shimast.Node
	value, kept reading
}

// finding is what the code around a place says about a test.
type finding int

const (
	// isOpen leaves the answer to the code further out.
	isOpen finding = iota
	isAbsent
	isUnknown
)

// newTest is the test for an expression and a Set, or nil when one of them can give another value.
func (walk *visitedWalk) newTest(value, set *shimast.Node) *visitedTest {
	valueRead, isValue := walk.found.readingOf(value)
	keptRead, isKept := walk.found.readingOf(set)

	if !isValue || !isKept {
		return nil
	}

	return &visitedTest{walk: walk, value: valueRead, kept: keptRead, set: set, asked: nil}
}

// holdsAt reports whether every way to a node comes from a test that did not find the value, and
// nothing between the two puts it into the Set or changes what the names stand for.
func (test *visitedTest) holdsAt(node *shimast.Node) bool {
	if node.Kind == shimast.KindCallExpression && !allHold(node.Arguments(), test.keeps) {
		return false
	}

	test.asked = nil

	for child, parent := node, node.Parent; parent != nil; child, parent = parent, parent.Parent {
		if found := test.holdsIn(parent, child); found != isOpen {
			return found == isAbsent
		}
	}

	return false
}

// holdsIn is holdsAt for one node around a place.
func (test *visitedTest) holdsIn(parent, child *shimast.Node) finding {
	switch parent.Kind {
	case shimast.KindBlock:
		return test.holdsBehind(parent.AsBlock().Statements.Nodes, child)
	case shimast.KindSourceFile:
		return test.holdsBehind(parent.AsSourceFile().Statements.Nodes, child)
	case shimast.KindIfStatement:
		choice := parent.AsIfStatement()

		return test.holdsInBranch(choice.Expression, choice.ThenStatement, child)
	case shimast.KindConditionalExpression:
		choice := parent.AsConditionalExpression()

		return test.holdsInBranch(choice.Condition, choice.WhenTrue, child)
	case shimast.KindWhileStatement, shimast.KindForStatement:
		return test.holdsInRound(parent, child)
	case shimast.KindBinaryExpression:
		return test.holdsBeside(parent, child)
	case shimast.KindTryStatement:
		return test.isOpenBehind(parent.AsTryStatement().TryBlock, child)
	default:
		return test.holdsBetween(parent, child)
	}
}

// isOpenBehind leaves the answer to the code further out for the block of a try. Its other parts can run
// after each statement of the block.
func (*visitedTest) isOpenBehind(block, child *shimast.Node) finding {
	if child == block {
		return isOpen
	}

	return isUnknown
}

// holdsBetween is holdsIn for a node that makes no test itself. A place in another function, in another
// loop or in a clause of a switch runs at other times than the code around it.
func (test *visitedTest) holdsBetween(parent, child *shimast.Node) finding {
	switch parent.Kind {
	case shimast.KindDoStatement, shimast.KindForInStatement, shimast.KindForOfStatement, shimast.KindCaseClause,
		shimast.KindDefaultClause:
		return isUnknown
	default:
		if isCode(parent) || isClass(parent) || !test.keepsBefore(parent, child) {
			return isUnknown
		}

		return isOpen
	}
}

// holdsInRound is holdsIn for a loop with a condition. A constant in front of the loop would hold the
// answer from before the first round.
func (test *visitedTest) holdsInRound(loop, child *shimast.Node) finding {
	condition := guardOf(loop)

	if child == loop.Statement() && condition != nil && test.asked == nil &&
		test.isAbsentIn(condition, yes) && test.asked == nil {
		return isAbsent
	}

	return isUnknown
}

// keepsBefore reports whether the parts of a node in front of one of them keep the answer.
func (test *visitedTest) keepsBefore(parent, child *shimast.Node) bool {
	isKept := true

	parent.ForEachChild(func(part *shimast.Node) bool {
		if part == child {
			return true
		}

		isKept = isTypeNode(part) || test.keeps(part)

		return !isKept
	})

	return isKept
}

// holdsInBranch is holdsIn for a part of a choice.
func (test *visitedTest) holdsInBranch(condition, whenTrue, child *shimast.Node) finding {
	switch child {
	case condition:
		return isOpen
	case whenTrue:
		return test.holdsBehindAnswer(condition, yes)
	default:
		return test.holdsBehindAnswer(condition, no)
	}
}

// holdsBehindAnswer is holdsIn for code that runs only when a condition gave one of its answers.
func (test *visitedTest) holdsBehindAnswer(condition *shimast.Node, given answer) finding {
	if test.asked == nil && test.tellsAbsent(condition, given) && test.asked == nil {
		return isAbsent
	}

	return test.openBehind(condition)
}

// openBehind leaves the answer to the code further out when a node that runs before the place keeps it.
func (test *visitedTest) openBehind(node *shimast.Node) finding {
	if test.keeps(node) {
		return isOpen
	}

	return isUnknown
}

// holdsBeside is holdsIn for the right side of an operator that chooses whether it runs.
func (test *visitedTest) holdsBeside(operation, child *shimast.Node) finding {
	binary := operation.AsBinaryExpression()

	switch operator := binary.OperatorToken.Kind; {
	case child == binary.Left:
		return isOpen
	case operator == shimast.KindAmpersandAmpersandToken:
		return test.holdsBehindAnswer(binary.Left, yes)
	case operator == shimast.KindBarBarToken:
		return test.holdsBehindAnswer(binary.Left, no)
	default:
		return test.openBehind(binary.Left)
	}
}

// holdsBehind goes back over the statements in front of a place.
func (test *visitedTest) holdsBehind(statements []*shimast.Node, place *shimast.Node) finding {
	for _, statement := range slices.Backward(statements[:slices.Index(statements, place)]) {
		if test.isMadeIn(statement) {
			return isAbsent
		}

		if !test.keeps(statement) {
			return isUnknown
		}
	}

	return isOpen
}

// isMadeIn reports whether the test is made in a statement: it declares the constant with the answer, or
// it leaves the code around it when the Set has the value.
func (test *visitedTest) isMadeIn(statement *shimast.Node) bool {
	if test.asked != nil {
		return slices.Contains(declaredBy(statement), test.asked)
	}

	return test.leavesWhenFound(statement) && test.asked == nil
}

// leavesWhenFound reports whether a statement leaves the code around it when the Set has the value.
func (test *visitedTest) leavesWhenFound(statement *shimast.Node) bool {
	if statement.Kind != shimast.KindIfStatement {
		return false
	}

	choice := statement.AsIfStatement()

	return jumpsAway(choice.ThenStatement) && (choice.ElseStatement == nil || test.keeps(choice.ElseStatement)) &&
		test.tellsAbsent(choice.Expression, no)
}

// tellsAbsent is isAbsentIn, and notes the constant that holds the answer only when it tells something.
func (test *visitedTest) tellsAbsent(condition *shimast.Node, given answer) bool {
	isTold := test.isAbsentIn(condition, given)
	if !isTold {
		test.asked = nil
	}

	return isTold
}

// jumpsAway reports whether no way goes on behind a statement: it ends with a jump.
func jumpsAway(statement *shimast.Node) bool {
	switch statement.Kind {
	case shimast.KindReturnStatement, shimast.KindThrowStatement, shimast.KindContinueStatement,
		shimast.KindBreakStatement:
		return true
	case shimast.KindBlock:
		statements := statement.AsBlock().Statements.Nodes

		return len(statements) > settings.EmptyLength && jumpsAway(statements[len(statements)-singleMember])
	default:
		return false
	}
}

// isAbsentIn reports whether the Set does not have the value when a condition gives an answer.
func (test *visitedTest) isAbsentIn(condition *shimast.Node, given answer) bool {
	condition = skipOuter(condition)

	switch condition.Kind {
	case shimast.KindPrefixUnaryExpression:
		negation := condition.AsPrefixUnaryExpression()

		return negation.Operator == shimast.KindExclamationToken && test.isAbsentIn(negation.Operand, given.not())
	case shimast.KindBinaryExpression:
		return test.isAbsentInOperation(condition.AsBinaryExpression(), given)
	default:
		return given == no && (test.asks(condition, hasMethod) ||
			test.asks(condition, getMethod) && test.isFound(falsyValues()))
	}
}

func (test *visitedTest) isAbsentInOperation(operation *shimast.BinaryExpression, given answer) bool {
	// One side of && or || is enough when both have to have the answer of the condition.
	switch operator := operation.OperatorToken.Kind; {
	case given == yes && operator == shimast.KindAmpersandAmpersandToken,
		given == no && operator == shimast.KindBarBarToken:
		return test.isAbsentInSide(operation, given)
	default:
		missing, isEqual := missingWhen(operator, given)

		return isEqual && test.isAbsentWhenEqual(operation, missing)
	}
}

// missingWhen are the values that are equal to undefined for a comparison, when its answer says that its
// sides are equal.
func missingWhen(operator shimast.Kind, given answer) (testedValues, bool) {
	comparisons := map[shimast.Kind]valueKind{
		shimast.KindEqualsEqualsEqualsToken: undefinedKind,
		shimast.KindEqualsEqualsToken:       absentKinds,
	}
	if given == no {
		comparisons = map[shimast.Kind]valueKind{
			shimast.KindExclamationEqualsEqualsToken: undefinedKind,
			shimast.KindExclamationEqualsToken:       absentKinds,
		}
	}

	missing, isEqual := comparisons[operator]

	return onlyKinds(missing), isEqual
}

// isAbsentInSide is isAbsentIn for two sides that have the same answer. The right one runs last.
func (test *visitedTest) isAbsentInSide(operation *shimast.BinaryExpression, given answer) bool {
	return test.isAbsentIn(operation.Right, given) ||
		test.isAbsentIn(operation.Left, given) && test.keeps(operation.Right)
}

// isAbsentWhenEqual is isAbsentIn for map.get(value) === undefined and set.has(value) === false, when the
// sides are equal. The missing values are those that are equal to undefined.
func (test *visitedTest) isAbsentWhenEqual(operation *shimast.BinaryExpression, missing testedValues) bool {
	for _, operators := range [][]shimast.Kind{
		{shimast.KindEqualsEqualsEqualsToken, shimast.KindEqualsEqualsToken},
		{shimast.KindExclamationEqualsEqualsToken, shimast.KindExclamationEqualsToken},
	} {
		strict, loose := operators[settings.FirstElement], operators[singleMember]
		if compared := test.walk.found.comparedWithNothing(operation, strict, loose); compared != nil {
			return test.asks(compared, getMethod) && test.isFound(missing)
		}
	}

	return operation.Right.Kind == shimast.KindFalseKeyword && test.asks(operation.Left, hasMethod)
}

// asks reports whether an expression is a call such as seen.has(value), or a constant that holds
// what one gave.
func (test *visitedTest) asks(expression *shimast.Node, method string) bool {
	expression = skipOuter(expression)

	if expression.Kind == shimast.KindIdentifier {
		answer := constantInitializer(test.walk.found.analyzer.valueSymbol(expression))
		if answer == nil || !test.calls(skipOuter(answer), method) {
			return false
		}

		test.asked = test.walk.found.analyzer.valueSymbol(expression).ValueDeclaration()

		return true
	}

	return test.calls(expression, method)
}

func (test *visitedTest) calls(call *shimast.Node, method string) bool {
	if !isMethodCall(call, method) || len(call.Arguments()) != singleArgument ||
		call.Flags&shimast.NodeFlagsOptionalChain != noFlags {
		return false
	}

	found := test.walk.found
	value, isValue := found.readingOf(call.Arguments()[settings.FirstArgument])
	kept, isKept := found.readingOf(skipOuter(call.Expression()).Expression())

	return isValue && isKept && value.equals(test.value) && kept.equals(test.kept)
}

// isFound reports whether a Map has a value for each key that is none of undefined, or of the values
// that a condition takes for false: only then does get tell whether the key is there.
func (test *visitedTest) isFound(missing testedValues) bool {
	walk := test.walk
	objects := walk.heldBy(test.set)

	return walk.found.everySource(test.set, func(source *shimast.Node) bool {
		return isParameterOrField(source) || len(source.Arguments()) == settings.EmptyLength
	}) && !slices.ContainsFunc(walk.found.storesIndex().insertions, func(inserted *insertion) bool {
		return inserted.isMap && walk.meets(inserted.kept, objects) &&
			(inserted.result == nil || !walk.isSurelyThere(inserted.result, missing))
	})
}

// valuesOf are the values that an expression can have, as far as the code shows them itself: a type is no
// proof of them, because an assertion can say each one.
func (found *structures) valuesOf(expression *shimast.Node) testedValues {
	search := &stateSearch{
		found: found, site: expression, steps: settings.StateQuestionLimit, own: map[*shimast.Symbol]testedValues{},
	}

	if expression.Kind != shimast.KindIdentifier {
		return search.of(expression)
	}

	values, symbol := search.of(expression), found.analyzer.valueSymbol(expression)
	if symbol == nil || symbol.ValueDeclaration() == nil || found.getsOtherValues(symbol) {
		return values
	}

	// The conditions in front of the name say something about a value that nothing changes.
	search.own[symbol] = values
	search.addConditions(outerFunction(symbol.ValueDeclaration()))

	return search.own[symbol]
}

// isSurelyThere reports whether an expression is none of some values, such as undefined.
func (walk *visitedWalk) isSurelyThere(expression *shimast.Node, missing testedValues) bool {
	expression = skipOuter(expression)

	if walk.found.valuesOf(expression).and(missing).isNothing() {
		return true
	}

	switch expression.Kind {
	case shimast.KindIdentifier:
		return walk.holdsSurely(walk.found.analyzer.valueSymbol(expression), missing)
	case shimast.KindPropertyAccessExpression:
		return walk.storesSurely(expression, missing)
	default:
		return false
	}
}

// storesSurely is isSurelyThere for everything that the program stores under the name of a field. What
// other code stores there is counted. A field that gets its own value is asked only once.
func (walk *visitedWalk) storesSurely(access *shimast.Node, missing testedValues) bool {
	name, index := access.Name().Text(), walk.found.storesIndex()
	question := valueQuestion{node: walk.found.memberDeclaration(access), read: valuePlace(name), path: missing.text()}

	if question.node == nil || walk.found.runsCodeToRead(access, name) || len(index.general) > settings.EmptyLength ||
		!walk.found.valuesOfDeclared(access).and(missing).isNothing() {
		return false
	}

	return walk.ask(question, func() bool {
		return !slices.ContainsFunc(index.storedAt(valuePlace(name)), func(stored storedPlace) bool {
			return stored.value == nil || !walk.isSurelyThere(stored.value, missing)
		})
	})
}

// valuesOfDeclared are the values of the type of an expression.
func (found *structures) valuesOfDeclared(expression *shimast.Node) testedValues {
	return found.analyzer.valuesOfType(found.analyzer.checker.GetTypeAtLocation(expression))
}

// memberDeclaration is where the member of an access is declared, or nil.
func (found *structures) memberDeclaration(access *shimast.Node) *shimast.Node {
	member := found.memberSymbol(access, access.Name().Text())
	if member == nil || len(member.Declarations()) != singleDeclaration {
		return nil
	}

	return member.Declarations()[settings.FirstElement]
}

// holdsSurely is isSurelyThere for everything that the program puts into a variable.
func (walk *visitedWalk) holdsSurely(symbol *shimast.Symbol, missing testedValues) bool {
	declaration := singleDeclarationOf(symbol)
	if declaration == nil || declaration.Kind != shimast.KindVariableDeclaration || declaration.Initializer() == nil {
		return false
	}

	return walk.ask(valueQuestion{node: declaration, read: "", path: missing.text()}, func() bool {
		return walk.isSurelyThere(declaration.Initializer(), missing) &&
			walk.found.analyzer.everyMention(symbol, func(mention *shimast.Node) bool {
				return !isWriteTarget(mention) || isDeclaredName(mention) || walk.writesSurely(mention, missing)
			})
	})
}

// writesSurely is isSurelyThere for what a write gives its variable. A calculated number or text is
// never undefined or null, but it can be 0 or empty.
func (walk *visitedWalk) writesSurely(target *shimast.Node, missing testedValues) bool {
	if value := assignedPlainly(target); value != nil {
		return walk.isSurelyThere(value, missing)
	}

	return calculatesValue(target) && missing.kinds&^absentKinds == noKind && !missing.isOther
}

// singleDeclarationOf is the only place that declares a name, or nil.
func singleDeclarationOf(symbol *shimast.Symbol) *shimast.Node {
	if symbol == nil || len(symbol.Declarations()) != singleDeclaration {
		return nil
	}

	return symbol.ValueDeclaration()
}

// keeps reports whether code neither puts something into the Set nor writes one of the names of the
// test. What only code outside of the program does is counted.
func (test *visitedTest) keeps(node *shimast.Node) bool {
	found := test.walk.found
	part, index := found.partOfCode(node), found.storesIndex()

	if waitsIn(node) || pausesIn(node) ||
		slices.ContainsFunc(index.general, part.has) || test.isWritten(part) {
		return false
	}

	objects := test.walk.heldBy(test.set)

	return !slices.ContainsFunc(index.insertions, func(inserted *insertion) bool {
		return part.has(inserted.call) && test.walk.meets(inserted.kept, objects)
	})
}

// pausesIn reports whether code gives a value out of a generator: other code runs before it goes on.
func pausesIn(code *shimast.Node) bool {
	pauses := func(node *shimast.Node) bool { return node.Kind == shimast.KindYieldExpression }

	return pauses(code) || hasPart(code, pauses)
}

// isWritten reports whether a part of the program writes a variable or a field of the test.
func (test *visitedTest) isWritten(part *codePart) bool {
	return slices.ContainsFunc([]reading{test.value, test.kept}, func(read reading) bool {
		return read.variable != nil && part.writesVariable(read.variable) ||
			slices.ContainsFunc(read.fields, part.writesField)
	})
}

// codePart is a node with the code that it runs.
type codePart struct {
	found *structures
	node  *shimast.Node
	codes map[*shimast.Node]bool
}

func (part *codePart) has(place *shimast.Node) bool {
	return isInside(place, part.node) || part.codes[part.found.analyzer.recursion.graph.runner(place)]
}

func (part *codePart) writesVariable(variable *shimast.Symbol) bool {
	return !part.found.analyzer.everyMention(variable, func(mention *shimast.Node) bool {
		return !isWriteTarget(mention) || !part.has(mention) || isDeclaredName(mention)
	})
}

// writesField reports whether a part writes a field of an object that is there already.
func (part *codePart) writesField(field string) bool {
	stores := part.found.storesIndex().storedAt(valuePlace(field))

	return slices.ContainsFunc(stores, func(stored storedPlace) bool {
		return part.has(stored.place) &&
			(stored.object == nil || skipOuter(stored.object).Kind != shimast.KindObjectLiteralExpression)
	})
}

// partOfCode finds what a node runs, once.
func (found *structures) partOfCode(node *shimast.Node) *codePart {
	if known := found.codeParts[node]; known != nil {
		return known
	}

	part := &codePart{found: found, node: node, codes: found.reachedBy(found.codesIn(node))}
	found.codeParts[node] = part

	for site := range found.openCalls() {
		if part.has(site) {
			part.codes = found.reachedBy(slices.Concat(found.codesIn(node), found.handedFunctions()))

			break
		}
	}

	return part
}

// reachedBy are some codes and all that they run. Nobody changes the answer.
//
// The codes of one strongly connected part reach the same, so the part answers for all of them
// (https://www.cs.hut.fi/~enu/thesis.pdf). A recursion with many reported calls is judged again after each of
// them, and each time that is a smaller piece of the same part. Only the last answer is kept: all of them
// together would grow with the square of the program.
func (found *structures) reachedBy(codes []*shimast.Node) map[*shimast.Node]bool {
	graph := found.analyzer.recursion.graph

	part := commonPart(graph, codes)
	if part != nil && part == found.reached.part {
		return found.reached.codes
	}

	seen := map[*shimast.Node]bool{}
	reached := reachedFrom(codes, func(code *shimast.Node) []*shimast.Node { return graph.newRuns(code, seen) })

	if part != nil {
		found.reached = reachedCodes{part: part, codes: reached}
	}

	return reached
}

// reachedCodes are the codes that a strongly connected part of the call graph runs.
type reachedCodes struct {
	part  *recursivePart
	codes map[*shimast.Node]bool
}

// commonPart is the strongly connected part that holds all of some codes, or nil.
func commonPart(graph *callGraph, codes []*shimast.Node) *recursivePart {
	if len(codes) == settings.EmptyLength {
		return nil
	}

	part := graph.component(codes[settings.FirstElement])
	if slices.ContainsFunc(codes, func(code *shimast.Node) bool { return graph.component(code) != part }) {
		return nil
	}

	return part
}
