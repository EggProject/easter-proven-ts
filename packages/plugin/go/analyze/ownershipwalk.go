package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// statementWalkers walks each statement the ownership rules look into and
// reports whether every path through it stopped. Any other statement is walked
// as parts that may or may not run.
func (walker *ownershipWalker) statementWalkers() map[shimast.Kind]func(statement *shimast.Node) bool {
	noEffect := func(*shimast.Node) bool { return false }
	loop := func(statement *shimast.Node) bool {
		walker.loop(statement)

		return walker.arrive(statement, false)
	}
	nested := func(statement *shimast.Node) bool {
		walker.nested(statement)

		return false
	}

	return map[shimast.Kind]func(statement *shimast.Node) bool{
		shimast.KindBlock: func(statement *shimast.Node) bool {
			return walker.statements(statement.AsBlock().Statements.Nodes)
		},
		shimast.KindVariableStatement: func(statement *shimast.Node) bool {
			walker.declarations(statement.AsVariableStatement().DeclarationList)

			return false
		},
		shimast.KindExpressionStatement: func(statement *shimast.Node) bool {
			walker.expression(statement.AsExpressionStatement().Expression)

			return false
		},
		shimast.KindReturnStatement:         walker.returnStatement,
		shimast.KindThrowStatement:          walker.throwStatement,
		shimast.KindBreakStatement:          walker.jumps,
		shimast.KindContinueStatement:       walker.jumps,
		shimast.KindTryStatement:            walker.tryStatement,
		shimast.KindSwitchStatement:         walker.switchStatement,
		shimast.KindLabeledStatement:        walker.labeledStatement,
		shimast.KindIfStatement:             walker.ifStatement,
		shimast.KindForStatement:            loop,
		shimast.KindForOfStatement:          loop,
		shimast.KindForInStatement:          loop,
		shimast.KindWhileStatement:          loop,
		shimast.KindDoStatement:             loop,
		shimast.KindFunctionDeclaration:     nested,
		shimast.KindClassDeclaration:        nested,
		shimast.KindInterfaceDeclaration:    noEffect,
		shimast.KindTypeAliasDeclaration:    noEffect,
		shimast.KindImportDeclaration:       noEffect,
		shimast.KindImportEqualsDeclaration: noEffect,
		shimast.KindEmptyStatement:          noEffect,
		shimast.KindDebuggerStatement:       noEffect,
	}
}

// statements walks statements in order and reports whether every path
// through them stopped.
func (walker *ownershipWalker) statements(statements []*shimast.Node) bool {
	for index, statement := range statements {
		if walker.statement(statement) {
			walker.neverRun(statements[index+singleArgument:])

			return true
		}

		if last := walker.disposal(statement); last != nil {
			further := statements[index+singleArgument:]

			return walker.guarded(func() bool { return walker.statements(further) }, nil, last)
		}
	}

	return false
}

// neverRun records statements that stand behind the end of every path.
func (walker *ownershipWalker) neverRun(statements []*shimast.Node) {
	for _, statement := range statements {
		walker.visited[statement] = true
	}
}

func (walker *ownershipWalker) statement(statement *shimast.Node) bool {
	if walk, found := walker.statementKinds[statement.Kind]; found {
		return walk(statement)
	}

	statement.ForEachChild(func(child *shimast.Node) bool {
		walker.part(child)

		return false
	})

	return false
}

func (walker *ownershipWalker) returnStatement(statement *shimast.Node) bool {
	if expression := statement.AsReturnStatement().Expression; expression != nil {
		walker.expression(expression)
		walker.returned(expression)
		walker.exitWith(expression)
	} else {
		walker.exit()
	}

	return true
}

func (walker *ownershipWalker) throwStatement(statement *shimast.Node) bool {
	value := statement.AsThrowStatement().Expression
	walker.expression(value)
	walker.throws(walker.holdersOf(value))
	walker.throwsValue(value, walker.holdersOf(value))
	walker.exitWith(value)

	return true
}

// declarations binds the variables of a declaration list.
func (walker *ownershipWalker) declarations(list *shimast.Node) {
	if list.Flags&shimast.NodeFlagsUsing != noFlags && walker.analyzer.disposalRuns(list) {
		// using runs Symbol.dispose at the end of the block.
		walker.unanalysedCall()
	}

	for _, declaration := range list.AsVariableDeclarationList().Declarations.Nodes {
		var from []*holder

		if initializer := declaration.Initializer(); initializer != nil {
			walker.expression(initializer)
			from = walker.holdersOf(initializer)
		}

		walker.bindTo(declaration.Name(), from)
		walker.holdsParts(declaration.Name(), declaration.Initializer())
	}
}

func (walker *ownershipWalker) ifStatement(node *shimast.Node) bool {
	statement := node.AsIfStatement()
	walker.expression(statement.Expression)
	before := walker.state.copied()
	thenStopped := walker.statement(statement.ThenStatement)
	afterThen := walker.state

	walker.state = before.copied()

	elseStopped := false
	if statement.ElseStatement != nil {
		elseStopped = walker.statement(statement.ElseStatement)
	}

	return walker.either(thenStopped, afterThen, elseStopped)
}

// loop walks a loop until a pass finds nothing new, so that every iteration
// sees what the ones before it did; afterwards a binding belongs to the
// holders of every pass and of no pass at all. A pass only adds, and a function
// has finitely many holders, so the passes end.
func (walker *ownershipWalker) loop(statement *shimast.Node) {
	switch statement.Kind {
	case shimast.KindForStatement:
		if initializer := statement.AsForStatement().Initializer; initializer != nil {
			walker.part(initializer)
		}
	case shimast.KindForOfStatement, shimast.KindForInStatement:
		// A loop asks for its iterator once.
		iterated := statement.AsForInOrOfStatement().Expression
		walker.expression(iterated)
		walker.implicitCode(statement)
	default:
	}

	merged := walker.state.copied()
	for grown := true; grown; {
		walker.loopPass(statement)
		grown = merged.add(walker.state)
		walker.state = merged.copied()
	}

	walker.state = merged
}

// loopPass walks the condition, the body and the step of a loop once.
func (walker *ownershipWalker) loopPass(statement *shimast.Node) {
	switch statement.Kind {
	case shimast.KindForStatement:
		loop := statement.AsForStatement()
		walker.optionalExpression(loop.Condition)
		walker.loopBody(loop.Statement)
		walker.optionalExpression(loop.Incrementor)
	case shimast.KindForOfStatement, shimast.KindForInStatement:
		if isForAwait(statement) {
			walker.awaits(statement)
		}

		walker.iteration(statement.AsForInOrOfStatement())
	case shimast.KindWhileStatement:
		loop := statement.AsWhileStatement()
		walker.expression(loop.Expression)
		walker.loopBody(loop.Statement)
	case shimast.KindDoStatement:
		loop := statement.AsDoStatement()
		walker.loopBody(loop.Statement)
		walker.expression(loop.Expression)
	default:
	}
}

// iteration binds the variable of a for...of or for...in loop to the holders
// of what it iterates and walks the body.
func (walker *ownershipWalker) iteration(loop *shimast.ForInOrOfStatement) {
	from := walker.holdersOf(loop.Expression)

	if loop.Initializer.Kind == shimast.KindVariableDeclarationList {
		for _, declaration := range loop.Initializer.AsVariableDeclarationList().Declarations.Nodes {
			walker.bindTo(declaration.Name(), from)
			walker.iterates(declaration.Name(), from)
		}
	} else {
		walker.assigned(loop.Initializer, loop.Expression)
	}

	// The value of a using declaration goes before the iterator.
	walker.beforeLast(walker.closing(loop.AsNode()), func() {
		walker.beforeLast(walker.disposal(loop.Initializer), func() { walker.loopBody(loop.Statement) })
	})
}

// beforeLast walks code, and after it what runs at last, if there is something.
func (walker *ownershipWalker) beforeLast(last *lastCode, walk func()) {
	if last == nil {
		walk()

		return
	}

	walker.guarded(func() bool {
		walk()

		return false
	}, nil, last)
}

// iterates records what a for...of loop goes through for each name it binds.
func (walker *ownershipWalker) iterates(name *shimast.Node, from []*holder) {
	for _, bound := range boundNames(name) {
		if own := walker.holderOf(walker.symbolOf(bound)); own != nil {
			own.iterated = unionOfHolders(own.iterated, from)
		}
	}
}

func (walker *ownershipWalker) optionalExpression(node *shimast.Node) {
	if node != nil {
		walker.expression(node)
	}
}

// part walks a statement or an expression that is part of a statement.
func (walker *ownershipWalker) part(node *shimast.Node) {
	switch {
	case node.Kind == shimast.KindVariableDeclarationList:
		walker.declarations(node)
	case isStatement(node):
		walker.statement(node)
	case isTypeNode(node):
	default:
		walker.expression(node)
	}
}

// expressionWalkers walks each expression the ownership rules look into.
// Any other expression is walked through its parts.
func (walker *ownershipWalker) expressionWalkers() map[shimast.Kind]func(expression *shimast.Node) {
	return map[shimast.Kind]func(expression *shimast.Node){
		shimast.KindIdentifier: func(expression *shimast.Node) {
			walker.usesArguments(expression)
			walker.used(expression, walker.symbolOf(expression))
			walker.namesLocal(expression)
		},
		shimast.KindThisKeyword: func(expression *shimast.Node) {
			walker.usedHolders(expression, walker.receiverHolders(expression))
		},
		shimast.KindPropertyAccessExpression: func(expression *shimast.Node) {
			walker.expression(expression.Expression())
		},
		shimast.KindYieldExpression:          walker.yieldExpression,
		shimast.KindCallExpression:           walker.call,
		shimast.KindNewExpression:            walker.call,
		shimast.KindTaggedTemplateExpression: walker.call,
		shimast.KindBinaryExpression:         walker.binary,
		shimast.KindConditionalExpression:    walker.conditional,
		shimast.KindPrefixUnaryExpression:    walker.changed,
		shimast.KindPostfixUnaryExpression:   walker.changed,
		shimast.KindDeleteExpression:         walker.changed,
		shimast.KindArrowFunction:            walker.nested,
		shimast.KindFunctionExpression:       walker.nested,
		shimast.KindClassExpression:          walker.nested,
		shimast.KindArrayLiteralExpression: func(expression *shimast.Node) {
			moves := walker.moves
			walker.parts(expression)
			walker.operandsMoved(moves, expression.Elements())
		},
		shimast.KindObjectLiteralExpression: walker.objectLiteral,
		shimast.KindShorthandPropertyAssignment: func(expression *shimast.Node) {
			walker.used(expression.Name(), walker.symbolOf(expression.Name()))
			walker.namesLocal(expression.Name())
			// ({ name = value } = source) has a default value.
			walker.optionalExpression(expression.AsShorthandPropertyAssignment().ObjectAssignmentInitializer)
		},
		shimast.KindJsxElement:            walker.element,
		shimast.KindJsxSelfClosingElement: walker.element,
		shimast.KindJsxFragment:           walker.element,
		shimast.KindAwaitExpression:       walker.awaitExpression,
	}
}

// awaitExpression walks await operand: the operand runs first, and the code
// after it can run after the function returned its promise.
func (walker *ownershipWalker) awaitExpression(node *shimast.Node) {
	started := walker.state.started.copied()
	operand := node.Expression()
	walker.expression(operand)
	walker.settles(operand)

	// The calls among the operands have settled.
	walker.state.started = walker.stillStarted(operand, started)
	walker.awaits(node)
}

// awaits records an await: the first on the path is the one messages name.
func (walker *ownershipWalker) awaits(node *shimast.Node) {
	if walker.state.awaited == nil {
		walker.state.awaited = node
	}
}

// expression walks an expression in evaluation order.
func (walker *ownershipWalker) expression(node *shimast.Node) {
	if asserted := assertedType(node); asserted != nil {
		given := walker.analyzer.assertedValue(asserted)
		walker.retypes(walker.holdersOf(node.Expression()), given)
	}

	if _, visited := walker.visited[node]; !visited {
		walker.visited[node] = false
	}

	if walk, found := walker.expressionKinds[node.Kind]; found {
		walk(node)
	} else {
		walker.parts(node)
	}

	walker.implicitCode(node)
}

// parts walks the parts of an expression in order.
func (walker *ownershipWalker) parts(node *shimast.Node) {
	node.ForEachChild(func(child *shimast.Node) bool {
		walker.part(child)

		return false
	})
}

// element walks a JSX element, which calls code a summary does not see. The
// element holds the values of its attributes and its children, and the
// component reads them when it is rendered.
func (walker *ownershipWalker) element(node *shimast.Node) {
	walker.unanalysedCall()
	walker.parts(node)

	for _, value := range elementValues(node) {
		record := moveRecord{
			at: value, into: "a JSX element", location: walker.analyzer.location(walker.file, value), stores: "",
			later: false, declared: nil, element: nil, by: nil,
		}
		holders := walker.holdersOf(value)
		walker.keep(holders, value, walker.placeOf(value), nil)

		mutable := slices.DeleteFunc(holders, func(current *holder) bool { return !current.mutable })
		walker.moveInto(value, mutable, &record, "pass a new object with the same fields")
	}
}

// elementValues are the expressions whose values a JSX element holds: of its
// attributes and of its children, without the elements written inside it.
func elementValues(node *shimast.Node) []*shimast.Node {
	var values []*shimast.Node

	var collect func(part *shimast.Node) bool

	collect = func(part *shimast.Node) bool {
		switch part.Kind {
		case shimast.KindJsxOpeningElement, shimast.KindJsxAttributes, shimast.KindJsxAttribute:
			part.ForEachChild(collect)
		case shimast.KindJsxExpression, shimast.KindJsxSpreadAttribute:
			if part.Expression() != nil {
				values = append(values, part.Expression())
			}
		default:
		}

		return false
	}

	node.ForEachChild(collect)

	return values
}

func (walker *ownershipWalker) conditional(node *shimast.Node) {
	conditional := node.AsConditionalExpression()
	walker.expression(conditional.Condition)
	walker.alternatives(conditional.WhenTrue, conditional.WhenFalse)
}

// alternatives walks two expressions of which one runs and joins their states.
func (walker *ownershipWalker) alternatives(first, second *shimast.Node) {
	before := walker.state.copied()
	walker.expression(first)

	afterFirst := walker.state
	walker.state = before
	walker.expression(second)
	walker.state = afterFirst.mergedWith(walker.state)
}

func (walker *ownershipWalker) binary(node *shimast.Node) {
	expression := node.AsBinaryExpression()

	switch operator := expression.OperatorToken.Kind; {
	case operator == shimast.KindEqualsToken:
		walker.assignment(skipOuter(expression.Left), expression.Right)
	case givesEither(operator):
		walker.expression(expression.Left)

		before := walker.state.copied()
		walker.expression(expression.Right)

		if isLogicalAssignment(operator) {
			walker.assignedTo(skipOuter(expression.Left), expression.Right)
		}

		walker.state = before.mergedWith(walker.state)
	default:
		walker.expression(expression.Left)
		walker.expression(expression.Right)

		switch {
		case isAssignmentOperator(operator):
			walker.changedMember(expression.Left)
		case operator == shimast.KindInstanceOfKeyword:
			walker.retypes(walker.holdersOf(expression.Left), walker.analyzer.valueOfClass(expression.Right))
		case operator == shimast.KindInKeyword:
			// It chooses among the types that the declared one names.
			walker.retypes(walker.holdersOf(expression.Right), walker.analyzer.plainValue)
		default:
		}
	}
}

// changed walks ++, -- and delete, which write their operand.
func (walker *ownershipWalker) changed(node *shimast.Node) {
	operand := unaryOperand(node)
	walker.expression(operand)

	switch {
	case node.Kind == shimast.KindDeleteExpression:
		walker.written(operand)
	case isIncrement(node):
		walker.changedMember(operand)
	default:
	}
}

// changedMember handles a write of a value that is no object: it runs the setter
// behind the member.
func (walker *ownershipWalker) changedMember(target *shimast.Node) {
	walker.written(target)

	if target = skipOuter(target); isMemberAccess(target) {
		walker.accessed(target, setterMember, nil)
	}
}

// unaryOperand is the operand of a unary expression or of delete.
func unaryOperand(node *shimast.Node) *shimast.Node {
	switch node.Kind {
	case shimast.KindPrefixUnaryExpression:
		return node.AsPrefixUnaryExpression().Operand
	case shimast.KindPostfixUnaryExpression:
		return node.AsPostfixUnaryExpression().Operand
	default:
		return node.Expression()
	}
}

// isIncrement reports whether a unary expression is ++ or --.
func isIncrement(node *shimast.Node) bool {
	if node.Kind == shimast.KindPostfixUnaryExpression {
		return true
	}

	operator := node.AsPrefixUnaryExpression().Operator

	return operator == shimast.KindPlusPlusToken || operator == shimast.KindMinusMinusToken
}

func (walker *ownershipWalker) objectLiteral(node *shimast.Node) {
	moves := walker.moves
	defer func() { walker.operandsMoved(moves, propertyValues(node)) }()

	for _, property := range node.Properties() {
		if name := property.Name(); name != nil && name.Kind == shimast.KindComputedPropertyName {
			walker.expression(name)
		}

		switch property.Kind {
		case shimast.KindPropertyAssignment:
			walker.expression(property.Initializer())
		case shimast.KindShorthandPropertyAssignment:
			walker.expression(property)
		case shimast.KindSpreadAssignment:
			walker.expression(property.Expression())
			walker.implicitCode(property)
		default:
			walker.nested(property)
		}
	}
}

// propertyValues are the values an object literal lists or spreads.
func propertyValues(literal *shimast.Node) []*shimast.Node {
	var values []*shimast.Node

	for _, property := range literal.Properties() {
		switch property.Kind {
		case shimast.KindPropertyAssignment:
			values = append(values, property.Initializer())
		case shimast.KindShorthandPropertyAssignment:
			values = append(values, property.Name())
		case shimast.KindSpreadAssignment:
			values = append(values, property)
		default:
			// The function of a method or an accessor holds what it captures.
		}
	}

	return values
}

// operandsMoved reports the operands of an expression that a later operand
// moved after they were read: [item, keep(item)] holds the item that keep has.
// moves is the number of moves before the first operand.
func (walker *ownershipWalker) operandsMoved(moves int, operands []*shimast.Node) {
	if walker.moves == moves || walker.summary != nil {
		return
	}

	for index, operand := range operands {
		walker.operandMoved(operand, operands[index+singleArgument:])
	}
}

func (walker *ownershipWalker) operandMoved(operand *shimast.Node, later []*shimast.Node) {
	if walker.reported[operand] {
		return
	}

	for _, current := range walker.spreadOrValueHolders(operand) {
		record, moved := walker.state.moved.get(current)
		if moved && slices.ContainsFunc(later, func(other *shimast.Node) bool { return inside(record.at, other) }) {
			walker.reportUseAfterMove(operand, nodeText(walker.file, operand), &record)

			return
		}
	}
}

// assignment walks target = value. The object and the key of a member run
// before the value. When they run no code, they are looked at after it instead,
// which also finds an object that the value gives away; otherwise only the name
// of the object is looked at again.
func (walker *ownershipWalker) assignment(target, value *shimast.Node) {
	if !isMemberAccess(target) || all(targetPartsOf(target), walker.runsNoCode) {
		walker.expression(value)
		walker.assigned(target, value)

		return
	}

	walker.targetParts(target)
	walker.expression(value)

	if named := containerRead(resultingOperand(target.Expression())); named.Kind == shimast.KindIdentifier {
		walker.expression(named)
	}

	walker.assignedTo(target, value)
}

// targetPartsOf are the object and the key of a member, in the order they run.
func targetPartsOf(target *shimast.Node) []*shimast.Node {
	if target.Kind == shimast.KindElementAccessExpression {
		return []*shimast.Node{target.Expression(), target.AsElementAccessExpression().ArgumentExpression}
	}

	return []*shimast.Node{target.Expression()}
}

// resultingOperand is the last operand of the comma operator, or the expression
// itself.
func resultingOperand(expression *shimast.Node) *shimast.Node {
	expression = skipOuter(expression)
	for expression.Kind == shimast.KindBinaryExpression &&
		expression.AsBinaryExpression().OperatorToken.Kind == shimast.KindCommaToken {
		expression = skipOuter(expression.AsBinaryExpression().Right)
	}

	return expression
}

// runsNoCode reports whether an expression only reads names, constants and
// members without a getter of the project.
func (walker *ownershipWalker) runsNoCode(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindIdentifier, shimast.KindThisKeyword, shimast.KindSuperKeyword,
		shimast.KindStringLiteral, shimast.KindNumericLiteral:
		return true
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		return all(targetPartsOf(expression), walker.runsNoCode) &&
			len(walker.analyzer.accessorFunctions(expression, getterMember)) == settings.EmptyLength
	default:
		return false
	}
}

// targetParts walks the object and the key of a member that is written.
func (walker *ownershipWalker) targetParts(target *shimast.Node) {
	for _, part := range targetPartsOf(target) {
		walker.expression(part)
	}

	if target.Kind == shimast.KindElementAccessExpression {
		walker.converted(target.AsElementAccessExpression().ArgumentExpression)
	}
}

// assigned walks the target of an assignment of value.
func (walker *ownershipWalker) assigned(target, value *shimast.Node) {
	target = skipOuter(target)

	switch target.Kind {
	case shimast.KindIdentifier:
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		walker.targetParts(target)
	default:
		walker.expression(target)
	}

	walker.assignedTo(target, value)
}

// assignedTo stores value in the target of an assignment whose parts are
// walked already.
func (walker *ownershipWalker) assignedTo(target, value *shimast.Node) {
	switch target.Kind {
	case shimast.KindIdentifier:
		walker.assignedName(target, value)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		walker.written(target)
		walker.accessed(target, setterMember, value)
		walker.storedIn(value, target.Expression(), nodeText(walker.file, target), walker.analyzer.writtenType(target))
	default:
		walker.assignedPattern(target, value)
	}
}

// assignedName assigns value to a binding: a binding of the function now
// holds it; a variable declared outside the function outlives the call.
func (walker *ownershipWalker) assignedName(target, value *shimast.Node) {
	walker.visited[target] = true
	symbol := walker.symbolOf(target)

	current := walker.holderOf(symbol)
	switch {
	case current == nil:
	case walker.isLocal(symbol) || current.kind == holderLocal:
		walker.bindTo(target, walker.holdersOf(value))
		walker.holdsParts(target, value)
	default:
		walker.storedOutside(value, target.Text()+", a variable declared outside this function", current.declared)
		walker.renewsCaptured(target, current)
	}
}

// renewsCaptured handles a captured variable that gets another object: what the
// variable held is no part of it, and the other names of the old object keep it.
func (walker *ownershipWalker) renewsCaptured(target *shimast.Node, current *holder) {
	if !current.isCaptured() {
		return
	}

	walker.rebinds(target, current.symbol, walker.symbolHolders(current.symbol), nil)
	walker.state.holders.set(current.symbol, listOf([]*holder{current}))
	walker.state.reached.remove(current.symbol)
}

// assignedPattern assigns a part of value to every target of a destructuring
// assignment. The part is not worked out: every target that can hold an object
// gets the holders of the whole value.
func (walker *ownershipWalker) assignedPattern(pattern, value *shimast.Node) {
	holders := walker.holdersOf(value)
	walker.destructured(pattern, holders)

	defer func() { walker.sharesParts(pattern, walker.assignedNames(pattern), holders) }()

	if pattern.Kind == shimast.KindArrayLiteralExpression {
		for _, element := range pattern.Elements() {
			walker.assignedPart(element, value)
		}

		return
	}

	for _, property := range pattern.Properties() {
		walker.assignedProperty(property, value)
	}
}

func (walker *ownershipWalker) assignedProperty(property, value *shimast.Node) {
	switch property.Kind {
	case shimast.KindShorthandPropertyAssignment:
		walker.assignedPart(property.Name(), value)

		if standard := property.AsShorthandPropertyAssignment().ObjectAssignmentInitializer; standard != nil {
			walker.assignedPart(property.Name(), standard)
		}
	case shimast.KindPropertyAssignment:
		walker.assignedPart(property.Initializer(), value)
	default:
		walker.assignedPart(property.Expression(), value)
	}
}

// assignedPart assigns a part of value to one target of a pattern, which can
// be a pattern itself, a rest element or a target with a default value.
func (walker *ownershipWalker) assignedPart(target, value *shimast.Node) {
	target = skipOuter(target)

	switch target.Kind {
	case shimast.KindOmittedExpression:
	case shimast.KindSpreadElement:
		walker.assignedPart(target.Expression(), value)
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		walker.assignedPattern(target, value)
	case shimast.KindBinaryExpression:
		binary := target.AsBinaryExpression()
		walker.assignedPart(binary.Left, value)
		walker.assignedPart(binary.Left, binary.Right)
	default:
		if !walker.analyzer.isReferenceType(walker.analyzer.checker.GetTypeAtLocation(target)) {
			walker.changedMember(target)

			return
		}

		walker.assigned(target, value)
	}
}

// written records a write through a field or an element in a summary.
func (walker *ownershipWalker) written(target *shimast.Node) {
	target = skipOuter(target)
	if target.Kind == shimast.KindPropertyAccessExpression || target.Kind == shimast.KindElementAccessExpression {
		walker.writtenThrough(target.Expression())
	}
}

// writtenThrough handles a change of the object an expression evaluates to:
// a summary records it, and otherwise a call that still uses the object, or a
// caller that gets it, must not see the change.
func (walker *ownershipWalker) writtenThrough(container *shimast.Node) {
	if walker.summary == nil {
		holders := walker.containerHolders(container)
		walker.disturbsStarted(container, holders)
		walker.changesPending(container, holders, walker.analyzer.writtenType(container))
		walker.breaksLent(container, holders, walker.analyzer.writtenType(container))

		return
	}

	if skipOuter(container).Kind == shimast.KindSuperKeyword {
		walker.changedHolders([]*holder{walker.receiver}, true)
		walker.changedAs([]*holder{walker.receiver}, nil)

		return
	}

	holders := walker.containerHolders(container)
	walker.changedHolders(holders, true)
	walker.changedAt(container, holders, atItself)
	walker.changedAs(holders, walker.analyzer.writtenType(container))
}

// isParameterItself reports whether an expression names a parameter of the function that
// always stands for the argument, so that a write through it is one to a field of the argument itself.
func (walker *ownershipWalker) isParameterItself(expression *shimast.Node) bool {
	expression = skipOuter(expression)
	if expression.Kind != shimast.KindIdentifier || walker.symbolOf(expression) == nil {
		return false
	}

	declaration := walker.symbolOf(expression).ValueDeclaration()

	return declaration != nil && declaration.Kind == shimast.KindParameter && !isRest(declaration) &&
		declaration.Initializer() == nil &&
		declaration.Parent == walker.function &&
		!walker.analyzer.assignedAnywhere(declaration.Parent)[expression.Text()]
}

// changedAt records in a summary which objects inside the values of holders a change can
// reach: places inside what an expression gives.
func (walker *ownershipWalker) changedAt(expression *shimast.Node, holders []*holder, places writtenPlaces) {
	name, path := walker.pathTo(expression)
	if name != nil && !walker.isParameterItself(name) {
		name = nil
	}

	for _, current := range holders {
		effect := walker.effectOn(current)

		switch {
		case effect == nil:
		case name == nil || walker.holderOf(walker.symbolOf(name)) != current:
			effect.places = effect.places.joined(anywhere)
		default:
			effect.places = effect.places.joined(places.under(path))
		}
	}
}

// changedAnywhere is changedAt for a change that can reach every object.
func (walker *ownershipWalker) changedAnywhere(holders []*holder) {
	for _, current := range holders {
		if effect := walker.effectOn(current); effect != nil {
			effect.places = effect.places.joined(anywhere)
		}
	}
}

// changedHolders records in a summary that the values of holders are changed:
// an argument, a variable declared outside the function, or an object of
// which nobody knows whose it is. written is false when only a method without a
// visible body can do it, and a readonly type stands before it.
func (walker *ownershipWalker) changedHolders(holders []*holder, written bool) {
	if walker.summary == nil {
		return
	}

	if len(holders) == settings.EmptyLength {
		walker.summary.unknown = true
	}

	for _, current := range holders {
		switch current.kind {
		case holderLocal, holderConstructed:
		case holderParameter:
			effect := walker.effectOn(current)
			effect.changed, effect.written = true, effect.written || written
		case holderOuter, holderCaptured:
			walker.summary.addWritten(current.symbol)
		default:
			walker.summary.unknown = true
		}
	}
}

// storedIn handles a value stored in a field or an element of container:
// where the function owns every holder of the container, the container now
// also holds the value; otherwise the value outlives the call there. A
// container the function holds because it captured it from the function it
// is written in (holderCaptured) may get only values the function holds too:
// the function is their one holder either way. For the caller, an argument
// stored in another argument or in the new object of a constructor is given
// away, but a value nobody gave the function gets a second holder there.
func (walker *ownershipWalker) storedIn(value, container *shimast.Node, place string, declared *shape) {
	containers := walker.containerHolders(container)
	added := walker.holdersOf(value)

	if len(added) > settings.EmptyLength {
		// From here on the object stands under two names inside the container.
		walker.changedAnywhere(containers)
	}

	if !mayHold(containers, added) || walker.namesItself(added, declared) {
		walker.storedOutside(value, place, declared)

		return
	}

	walker.namesCaptured(containers)

	own := walker.ownHolders(container, containers)
	if slices.ContainsFunc(containers, func(current *holder) bool { return current.kind != holderLocal }) {
		walker.keptInside(containers, own, added, placedValue{
			declared: declared, at: value, from: value, into: place, lent: false, written: "",
		})
	}

	if skipOuter(container).Kind == shimast.KindIdentifier {
		containers = own
	}

	if walker.summary == nil {
		walker.storesParts(container, value, containers)
	}

	walker.state.stores(containers, added)
}

// namesCaptured gives the captured variables among the holders of a container an
// entry in the state: the variable holds from now on what is stored in it, as
// every other name of the container does.
func (walker *ownershipWalker) namesCaptured(containers []*holder) {
	for _, current := range containers {
		if current.isCaptured() && !walker.state.holders.has(current.symbol) &&
			current == walker.holderOf(current.symbol) {
			walker.state.holders.set(current.symbol, listOf([]*holder{current}))
		}
	}
}

// ownHolders are the holders of a container without those of the values stored in
// it: a value goes into this object, and not into the others.
func (walker *ownershipWalker) ownHolders(container *shimast.Node, containers []*holder) []*holder {
	name, _ := walker.pathTo(container)
	if name == nil {
		return containers
	}

	return walker.state.reachedBy(walker.symbolOf(name))
}

// keptInside records that a container that lives on holds a value. own are the
// holders of the container itself. A captured one also has a place for a value
// that it already holds, because no other rule sees the two places together.
func (walker *ownershipWalker) keptInside(containers, own, added []*holder, place placedValue) {
	walker.keep(slices.DeleteFunc(slices.Clone(added), func(current *holder) bool {
		return slices.Contains(containers, current) && !walker.isLoosened(current, place.at, place.declared)
	}), place.at, walker.placeOf(place.at), place.declared)

	if slices.ContainsFunc(own, (*holder).isCaptured) {
		containers = own
	}

	walker.places(slices.DeleteFunc(slices.Clone(added), func(current *holder) bool {
		return slices.Contains(containers, current)
	}), place)
}

// namesItself reports whether a constructor stores the new object in itself,
// in a place of a type that lacks a condition of the object: whoever gets it
// could write through that place. A method that does so gives this away.
func (walker *ownershipWalker) namesItself(added []*holder, declared *shape) bool {
	return walker.receiver.kind == holderConstructed && slices.Contains(added, walker.receiver) &&
		walker.isLoosened(walker.receiver, nil, declared)
}

// mayHold reports whether a container with these holders may also hold a
// value with the holders added.
func mayHold(containers, added []*holder) bool {
	if len(containers) == settings.EmptyLength || slices.ContainsFunc(containers, (*holder).heldElsewhere) {
		return false
	}

	captured := slices.ContainsFunc(containers, (*holder).isCaptured)
	if captured && slices.ContainsFunc(added, (*holder).heldElsewhere) {
		return false
	}

	heldByCaller := slices.ContainsFunc(containers, func(current *holder) bool {
		return current.kind == holderParameter || current.kind == holderConstructed
	})

	return !heldByCaller || !slices.ContainsFunc(added, func(current *holder) bool {
		return !current.owned() && current.mutable && !slices.Contains(containers, current)
	})
}

// heldElsewhere reports whether something other than the function, the
// function around it or the object a constructor makes holds the value.
func (current *holder) heldElsewhere() bool {
	return !current.owned() && !current.isCaptured() && current.kind != holderConstructed
}

// isCaptured reports whether this function took the value from the one around it.
func (current *holder) isCaptured() bool {
	return current.kind == holderCaptured
}

// nested walks a nested function or class: what it captures is used at this
// point. A function that can run after the call returns holds the mutable
// values it captures: a value the function owns moves into it, any other
// value cannot (CP402). A function that runs only during the call (a local
// function that is only called) keeps the values it captures from being
// moved afterwards. A summary walks its body as code of the function.
func (walker *ownershipWalker) nested(node *shimast.Node) {
	walker.visited[node] = true

	captured := walker.captures(node)
	for _, current := range captured {
		walker.usedIn(node, current)
	}

	switch {
	case walker.function != nil && walker.holdsLater(node):
		walker.capturedByLaterFunction(node, node, captured)
	case walker.runsOnlyHere(node):
		walker.capturedInside(node, nil)
	default:
		walker.capturedInside(node, nil)
		walker.capture(node, captured)
	}

	if walker.summary != nil {
		walker.summarizeNested(node)
	}
}

// usedIn is the use of a captured name where the nested function is made.
func (walker *ownershipWalker) usedIn(nested *shimast.Node, captured capturedName) {
	if captured.at == captured.name {
		walker.usedHolders(captured.name, walker.capturedHolders(captured.name))
	} else {
		walker.usedThrough(captured.at, captured.name, nested)
	}

	if len(walker.sharedParts) > settings.EmptyLength {
		walker.loosens(nested, walker.capturedHolders(captured.name), walker.capturedType(nested, captured.name))
	}
}

// reachedInside are a function and the local functions that it names, directly
// or through another one of them.
func (walker *ownershipWalker) reachedInside(function *shimast.Node) []*shimast.Node {
	reached := []*shimast.Node{function}
	seen := map[*shimast.Node]bool{function: true}

	// The list grows while it is read.
	for index := settings.FirstElement; index < len(reached); index++ {
		for _, local := range walker.laterInside(reached[index]).named {
			if !seen[local] {
				seen[local] = true
				reached = append(reached, local)
			}
		}
	}

	return reached
}

// capturedInside handles the functions written in a function that runs only
// during the call, or in one that it calls: one of them can still run later, and
// holds from then on what it captures of the function walked. place is where the
// function is made or named.
func (walker *ownershipWalker) capturedInside(node, place *shimast.Node) {
	if walker.function == nil {
		return
	}

	for _, reached := range walker.reachedInside(node) {
		for _, function := range walker.laterInside(reached).later {
			walker.capturedByLaterFunction(function, eitherNode(place, function), walker.captures(function))
		}
	}
}

// laterCode is what the code of a function that runs during the call has: the
// functions made there that can run later, and the local functions it names.
type laterCode struct {
	later []*shimast.Node
	named []*shimast.Node
}

// addNamed adds a function that the code names, once.
func (code *laterCode) addNamed(function *shimast.Node) {
	if function != nil && !slices.Contains(code.named, function) {
		code.named = append(code.named, function)
	}
}

func (walker *ownershipWalker) laterInside(function *shimast.Node) *laterCode {
	if known, found := walker.laterFunctions[function]; found {
		return known
	}

	code := &laterCode{later: nil, named: nil}
	walker.laterFunctions[function] = code

	var read func(node *shimast.Node) bool

	read = func(node *shimast.Node) bool {
		if (shimast.IsFunctionLike(node) || isClass(node)) && walker.holdsLater(node) {
			code.later = append(code.later, node)

			return false
		}

		code.addNamed(walker.localFunctionAt(node))

		node.ForEachChild(read)

		return false
	}
	function.ForEachChild(read)

	return code
}

// holdsLater reports whether a nested function holds what it captures after
// the call returns: it can run then, and it is not written as an argument of
// a function of the project.
func (walker *ownershipWalker) holdsLater(node *shimast.Node) bool {
	return walker.escapes(node) && !walker.passedToProjectFunction(node)
}

// passedToProjectFunction reports whether a nested function is written as an
// argument of a call of a function of the project that runs it only during
// the call: it neither stores nor returns the function.
func (walker *ownershipWalker) passedToProjectFunction(node *shimast.Node) bool {
	placed := outerParent(node)
	if placed.parent == nil || walker.goesOnLater(node) ||
		placed.parent.Kind != shimast.KindCallExpression && placed.parent.Kind != shimast.KindNewExpression {
		return false
	}

	index := slices.Index(placed.parent.Arguments(), placed.child)
	declaration := walker.analyzer.projectCallee(placed.parent)

	if index < settings.FirstElement || declaration == nil {
		return false
	}

	effect := walker.analyzer.atArgument(
		walker.analyzer.calledEffects(placed.parent, declaration), placed.parent.Arguments(), index)

	return effect.kept == nil && !effect.returned && (effect.awaited == nil || walker.settlesHere(placed.parent))
}

// capturedByLaterFunction moves the mutable values a function that can run
// after the call returns captures into it: using them afterwards is a second
// holder (CP403), and a value the function does not own cannot move (CP402).
// place is where the function is made, or named before that. A variable that the
// function walked captured itself stays with the function that declares it.
func (walker *ownershipWalker) capturedByLaterFunction(function, place *shimast.Node, captured []capturedName) {
	location := walker.analyzer.location(walker.file, function)
	handled := map[*holder]bool{}

	mutable := slices.DeleteFunc(slices.Clone(captured), func(current capturedName) bool {
		return !walker.analyzer.isReference(current.name) || walker.isCapturedName(current.name)
	})

	for _, current := range mutable {
		walker.keep(walker.capturedHolders(current.name), current.name, walker.placeOf(function),
			walker.analyzer.writtenType(current.name))

		holders := walker.newlyCaptured(current.name, function, handled)
		record := moveRecord{
			at: current.at, location: location, later: true, stores: "", element: nil,
			declared: walker.capturedType(function, current.name), by: function,
			into: "the function at " + location + ", which can run after " + walker.ending(),
		}

		suggestion := "capture a new object with the same fields"
		if current.name.Kind == shimast.KindThisKeyword {
			suggestion = receiverAdvice(suggestion)
		}

		walker.moveInto(current.name, holders, &record, suggestion)

		if symbol := walker.symbolOf(current.name); symbol != nil && walker.isWritable(symbol) {
			walker.state.released.set(symbol, releasedVariable{record: record, place: place})
		}
	}
}

// isWritable reports whether a variable can get a value after a function
// captured it: a constant only has one to come where it is not declared yet.
func (walker *ownershipWalker) isWritable(symbol *shimast.Symbol) bool {
	return !walker.isLocal(symbol) || !isConstantDeclaration(symbol.ValueDeclaration())
}

// newlyCaptured are the holders of the mutable values a captured identifier
// names that are not handled yet, marked as handled: a function captures a
// value once, however often it names it and however often it is named.
func (walker *ownershipWalker) newlyCaptured(
	identifier, function *shimast.Node, handled map[*holder]bool,
) []*holder {
	var holders []*holder

	for _, current := range walker.capturedHolders(identifier) {
		if current.mutable && !handled[current] && !walker.holdsAlready(function, walker.state.moved.at(current).by) {
			handled[current] = true
			holders = append(holders, current)
		}
	}

	return holders
}

// capture records the holders a function that runs during the call but not
// only where it is written captured: they cannot be moved afterwards.
func (walker *ownershipWalker) capture(function *shimast.Node, captured []capturedName) {
	for _, name := range captured {
		for _, current := range walker.capturedHolders(name.name) {
			if !walker.state.captured.has(current) {
				walker.state.captured.set(current, function)
			}
		}
	}
}

// capturedHolders are the holders of what a captured identifier names: a
// binding, the name of a shorthand property, or this.
func (walker *ownershipWalker) capturedHolders(identifier *shimast.Node) []*holder {
	if identifier.Kind == shimast.KindThisKeyword || identifier.Kind == shimast.KindSuperKeyword {
		return walker.receiverHolders(identifier)
	}

	return walker.state.heldBy(walker.symbolOf(identifier))
}

// summarizeNested walks the body of a nested function, or of the members of
// a nested class, as code of the function summarized. The parameters of a
// function that a function of the standard library runs are what that function
// gives it; other parameters belong to nobody the summary knows. What the
// nested function awaits or returns says nothing about the function
// summarized.
func (walker *ownershipWalker) summarizeNested(node *shimast.Node) {
	if shimast.IsFunctionLike(node) && node.Body() != nil {
		awaited := walker.state.awaited
		walker.nesting++
		walker.walkNested(node)
		walker.nesting--
		walker.state.awaited = awaited

		return
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		if shimast.IsFunctionLike(child) || child.Kind == shimast.KindPropertyDeclaration {
			walker.summarizeNested(child)
		}

		return false
	})
}

// elementsGivenTo are the holders of what a function of the standard library
// gives a function written as its argument.
func (walker *ownershipWalker) elementsGivenTo(function *shimast.Node) []*holder {
	placed := outerParent(function)

	switch {
	case placed.parent == nil || placed.parent.Kind != shimast.KindCallExpression:
		return nil
	case walker.analyzer.isArrayMethodCall(placed.parent) && walker.analyzer.isCallback(function):
	case walker.analyzer.runsCallbacks(placed.parent):
		return walker.argumentHolders(placed.parent, skipOuter(placed.parent.Expression()))
	default:
		return nil
	}

	holders := walker.containerHolders(skipOuter(placed.parent.Expression()).Expression())

	for _, argument := range placed.parent.Arguments() {
		if skipOuter(argument) != function {
			holders = unionOfHolders(holders, walker.holdersOf(argument))
		}
	}

	return holders
}

// thisOwner is the function whose this a this keyword is: the nearest
// function around it that is not an arrow function, a class static block or
// a field initializer, or nil at the top level of a module.
func thisOwner(node *shimast.Node) *shimast.Node {
	for current := node.Parent; current != nil; current = current.Parent {
		if shimast.IsFunctionLike(current) && current.Kind != shimast.KindArrowFunction && current.Body() != nil ||
			current.Kind == shimast.KindClassStaticBlockDeclaration || current.Kind == shimast.KindPropertyDeclaration {
			return current
		}
	}

	return nil
}

// isDeclarationName reports whether an identifier is the name a
// declaration introduces, or the name of a property. The name of a shorthand
// property is neither: it reads the variable.
func isDeclarationName(identifier *shimast.Node) bool {
	parent := identifier.Parent
	if parent == nil {
		return false
	}

	switch parent.Kind {
	case shimast.KindPropertyAccessExpression, shimast.KindPropertyAssignment, shimast.KindVariableDeclaration,
		shimast.KindParameter, shimast.KindBindingElement, shimast.KindFunctionDeclaration,
		shimast.KindFunctionExpression, shimast.KindClassDeclaration, shimast.KindMethodDeclaration,
		shimast.KindPropertyDeclaration, shimast.KindPropertySignature:
		return parent.Name() == identifier
	default:
		return false
	}
}

// placement is a node, or the outermost parentheses around it (child), and
// their parent.
type placement struct {
	child  *shimast.Node
	parent *shimast.Node
}

// outerParent is the placement of a node in the code around it.
func outerParent(node *shimast.Node) placement {
	child, parent := node, node.Parent
	for parent != nil && parent.Kind == shimast.KindParenthesizedExpression {
		child, parent = parent, parent.Parent
	}

	return placement{child: child, parent: parent}
}

// runsOnlyHere reports whether a nested function runs only where it is
// written: called right there, or a callback that a function of the standard
// library runs before it returns, and not an async function that awaits.
func (walker *ownershipWalker) runsOnlyHere(node *shimast.Node) bool {
	placed := outerParent(node)

	return !walker.goesOnLater(node) && placed.parent != nil && placed.parent.Kind == shimast.KindCallExpression &&
		(placed.parent.Expression() == placed.child || walker.runsAsCallback(node))
}

// resumesLater reports whether a function is async and awaits: the part
// after its first await runs after the call that started it returned, so the
// function can run later wherever it is written. The whole function is
// taken as that part: what it captures before its first await is held too.
func resumesLater(function *shimast.Node) bool {
	if !shimast.IsFunctionLike(function) || function.Body() == nil ||
		function.ModifierFlags()&shimast.ModifierFlagsAsync == noFlags {
		return false
	}

	return containsAwait(function.Body())
}

// goesOnLater reports whether the code of a function can run after the call of
// the function returned: the part after an await, the body of a generator,
// which runs when something asks its iterator for a value, and a function
// expression that gives itself away.
func (walker *ownershipWalker) goesOnLater(function *shimast.Node) bool {
	return resumesLater(function) || walker.givesItselfAway(function) ||
		isGenerator(function) && !walker.isIteratedHere(function)
}

// givesItselfAway reports whether a function expression uses its own name, which
// only its own code can see, other than by letting it run right there.
func (walker *ownershipWalker) givesItselfAway(function *shimast.Node) bool {
	if function.Kind != shimast.KindFunctionExpression || function.Name() == nil {
		return false
	}

	places := walker.analyzer.usesIn(walker.file).places[walker.symbolOf(function.Name())]

	return slices.ContainsFunc(places, func(name *shimast.Node) bool {
		return !isCallee(name) && !walker.runsAsCallback(name) && !walker.passedToProjectFunction(name)
	})
}

// isIteratedHere reports whether everything that uses a nested generator
// function calls it where its iterator is run to its end: for (const value of
// values()), [...values()], yield* values().
func (walker *ownershipWalker) isIteratedHere(function *shimast.Node) bool {
	placed := outerParent(function)
	if placed.parent != nil && placed.parent.Kind == shimast.KindCallExpression &&
		placed.parent.Expression() == placed.child {
		return isIterated(placed.parent)
	}

	declaration := function
	if function.Kind == shimast.KindFunctionExpression {
		declaration = placed.parent
	}

	if !isNamedOnce(declaration) {
		return false
	}

	return walker.isIteratedByName(declaration.Name()) &&
		(function.Name() == nil || walker.isIteratedByName(function.Name()))
}

// isNamedOnce reports whether a node declares a name that always stands for one
// function: a function declaration, or a constant.
func isNamedOnce(declaration *shimast.Node) bool {
	return declaration != nil && (declaration.Kind == shimast.KindFunctionDeclaration ||
		declaration.Kind == shimast.KindVariableDeclaration && isConstantDeclaration(declaration)) &&
		declaration.Name() != nil
}

func (walker *ownershipWalker) isIteratedByName(name *shimast.Node) bool {
	if name.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := walker.symbolOf(name)

	return symbol != nil && !walker.analyzer.usesIn(walker.file).kept[symbol]
}

// isIterated reports whether the iterator an expression gives is run to its end
// where it is written.
func isIterated(iterator *shimast.Node) bool {
	placed := outerParent(iterator)

	switch placed.parent.Kind {
	case shimast.KindForOfStatement:
		return placed.parent.AsForInOrOfStatement().Expression == placed.child
	case shimast.KindSpreadElement:
		return true
	case shimast.KindYieldExpression:
		return placed.parent.AsYieldExpression().AsteriskToken != nil
	default:
		return false
	}
}

// containsAwait reports whether node or a node in it, outside nested
// functions, is an await, a for await...of loop or an await using declaration.
func containsAwait(node *shimast.Node) bool {
	if node.Kind == shimast.KindAwaitExpression || isForAwait(node) || isAwaitUsing(node) {
		return true
	}

	found := false

	node.ForEachChild(func(child *shimast.Node) bool {
		found = !shimast.IsFunctionLike(child) && child.Kind != shimast.KindClassExpression &&
			child.Kind != shimast.KindClassDeclaration && containsAwait(child)

		return found
	})

	return found
}

// escapes reports whether a nested function can run after the call of the
// function walked returns. An async function that awaits can (resumesLater).
// Otherwise a callback of an array method of the standard library runs
// during that call, a function called where it is written runs there, and a
// local function that is only ever called runs when it is called; anything
// else (an argument of any other call, a returned or stored function) can
// run later.
func (walker *ownershipWalker) escapes(node *shimast.Node) bool {
	if walker.goesOnLater(node) {
		return true
	}

	if node.Kind == shimast.KindFunctionDeclaration && node.Name() != nil {
		return walker.localFunctionEscapes(walker.symbolOf(node.Name()))
	}

	if walker.runsOnlyHere(node) {
		return false
	}

	if parent := outerParent(node).parent; parent != nil && parent.Kind == shimast.KindVariableDeclaration &&
		parent.Name().Kind == shimast.KindIdentifier && isConstantDeclaration(parent) {
		return walker.localFunctionEscapes(walker.symbolOf(parent.Name()))
	}

	return true
}

// localFunctionEscapes reports whether a local function binding is used
// other than by calling it. A callback of an array counts as such a use: the
// type of the array does not show whether it has a forEach of its own.
func (walker *ownershipWalker) localFunctionEscapes(symbol *shimast.Symbol) bool {
	return symbol == nil || walker.analyzer.usesIn(walker.file).escaping[symbol]
}

// runsAsCallback reports whether a function, or its own name, is written as a
// callback that runs before the call it is given to returns.
func (walker *ownershipWalker) runsAsCallback(function *shimast.Node) bool {
	return walker.analyzer.isCallback(function) && !walker.analyzer.keepsCallback(function)
}
