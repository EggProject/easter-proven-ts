package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// statementWalkers walks each statement the ownership rules look into and
// reports whether every path through it stopped. Any other statement
// (switch, try, labels) is walked as parts that may or may not run.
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
	return slices.ContainsFunc(statements, walker.statement)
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
	}

	walker.exit()

	return true
}

func (walker *ownershipWalker) throwStatement(statement *shimast.Node) bool {
	walker.expression(statement.AsThrowStatement().Expression)
	walker.exit()

	return true
}

// declarations binds the variables of a declaration list.
func (walker *ownershipWalker) declarations(list *shimast.Node) {
	if list.Flags&shimast.NodeFlagsUsing != noFlags {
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
		walker.expression(statement.AsForInOrOfStatement().Expression)
	default:
	}

	merged := walker.state.copied()
	for before := -singleArgument; before != merged.size(); {
		before = merged.size()

		walker.loopPass(statement)
		merged = merged.mergedWith(walker.state)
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
	if loop.AsNode().Kind == shimast.KindForOfStatement {
		walker.iterated(loop.Expression)
	}

	if loop.Initializer.Kind == shimast.KindVariableDeclarationList {
		for _, declaration := range loop.Initializer.AsVariableDeclarationList().Declarations.Nodes {
			walker.bindTo(declaration.Name(), from)
			walker.iterates(declaration.Name(), from)
		}
	} else {
		walker.assigned(loop.Initializer, loop.Expression)
	}

	walker.loopBody(loop.Statement)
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
		},
		shimast.KindThisKeyword: func(expression *shimast.Node) {
			walker.usedHolders(expression, walker.receiverHolders(expression))
		},
		shimast.KindPropertyAccessExpression: func(expression *shimast.Node) {
			walker.expression(expression.Expression())
			walker.accessed(expression, getterMember, nil)
		},
		shimast.KindElementAccessExpression: func(expression *shimast.Node) {
			walker.parts(expression)
			walker.accessed(expression, getterMember, nil)
		},
		shimast.KindTemplateExpression: func(expression *shimast.Node) {
			walker.parts(expression)
			walker.converted(templateValues(expression)...)
		},
		shimast.KindSpreadElement: func(expression *shimast.Node) {
			walker.parts(expression)
			walker.iterated(expression.Expression())
		},
		shimast.KindTaggedTemplateExpression: func(expression *shimast.Node) {
			walker.parts(expression)
			walker.taggedCall(expression)
		},
		shimast.KindYieldExpression:         walker.yieldExpression,
		shimast.KindCallExpression:          walker.call,
		shimast.KindNewExpression:           walker.call,
		shimast.KindBinaryExpression:        walker.binary,
		shimast.KindConditionalExpression:   walker.conditional,
		shimast.KindPrefixUnaryExpression:   walker.changed,
		shimast.KindPostfixUnaryExpression:  walker.changed,
		shimast.KindDeleteExpression:        walker.changed,
		shimast.KindArrowFunction:           walker.nested,
		shimast.KindFunctionExpression:      walker.nested,
		shimast.KindClassExpression:         walker.nested,
		shimast.KindObjectLiteralExpression: walker.objectLiteral,
		shimast.KindShorthandPropertyAssignment: func(expression *shimast.Node) {
			walker.used(expression.Name(), walker.symbolOf(expression.Name()))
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
	walker.expression(node.Expression())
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
	if walker.summary != nil && assertedType(node) != nil {
		walker.assertedHolders(walker.holdersOf(node.Expression()))
	}

	if walk, found := walker.expressionKinds[node.Kind]; found {
		walk(node)

		return
	}

	walker.parts(node)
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
			later: false, declared: nil, element: nil,
		}
		holders := walker.holdersOf(value)
		walker.keep(holders, walker.placeOf(value), nil)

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
		walker.expression(expression.Right)
		walker.assigned(expression.Left, expression.Right)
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

		if walker.analyzer.convertsOperands(expression) {
			walker.converted(expression.Left, expression.Right)
		}

		if isAssignmentOperator(operator) {
			walker.written(expression.Left)
		}
	}
}

// changed walks ++, -- and delete, which write their operand.
func (walker *ownershipWalker) changed(node *shimast.Node) {
	operand := unaryOperand(node)
	walker.expression(operand)

	switch {
	case node.Kind == shimast.KindDeleteExpression || isIncrement(node):
		walker.written(operand)
	case node.AsPrefixUnaryExpression().Operator != shimast.KindExclamationToken:
		walker.converted(operand)
	default:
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
	for _, property := range node.Properties() {
		switch property.Kind {
		case shimast.KindPropertyAssignment:
			walker.expression(property.Initializer())
		case shimast.KindShorthandPropertyAssignment:
			walker.expression(property)
		case shimast.KindSpreadAssignment:
			walker.expression(property.Expression())
			walker.readFields(property.Expression())
		default:
			walker.nested(property)
		}
	}
}

// assigned walks the target of an assignment of value.
func (walker *ownershipWalker) assigned(target, value *shimast.Node) {
	target = skipOuter(target)

	switch target.Kind {
	case shimast.KindIdentifier:
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		walker.expression(target.Expression())

		if target.Kind == shimast.KindElementAccessExpression {
			walker.expression(target.AsElementAccessExpression().ArgumentExpression)
		}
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
	symbol := walker.symbolOf(target)

	current := walker.holderOf(symbol)
	switch {
	case current == nil:
	case walker.isLocal(symbol) || current.kind == holderLocal:
		walker.bindTo(target, walker.holdersOf(value))
	default:
		walker.storedOutside(value, target.Text()+", a variable declared outside this function", current.declared)
	}
}

// assignedPattern assigns a part of value to every target of a destructuring
// assignment. The part is not worked out: every target that can hold an object
// gets the holders of the whole value.
func (walker *ownershipWalker) assignedPattern(pattern, value *shimast.Node) {
	walker.destructured(pattern)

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
			walker.written(target)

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

// writtenThrough records in a summary a change of the object an expression
// evaluates to.
func (walker *ownershipWalker) writtenThrough(container *shimast.Node) {
	if walker.summary == nil {
		return
	}

	if skipOuter(container).Kind == shimast.KindSuperKeyword {
		walker.changedHolders([]*holder{walker.receiver})

		return
	}

	walker.changedHolders(walker.containerHolders(container))
}

// changedHolders records in a summary that the values of holders are changed:
// an argument, a variable declared outside the function, or an object of
// which nobody knows whose it is.
func (walker *ownershipWalker) changedHolders(holders []*holder) {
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
			walker.effectOn(current).changed = true
		case holderOuter, holderCaptured:
			walker.summary.written[current.symbol] = true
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

	if !mayHold(containers, added) {
		walker.storedOutside(value, place, declared)

		return
	}

	if slices.ContainsFunc(containers, func(current *holder) bool { return current.kind != holderLocal }) {
		walker.keep(slices.DeleteFunc(slices.Clone(added), func(current *holder) bool {
			return slices.Contains(containers, current)
		}), walker.placeOf(value), declared)
	}

	for symbol, holders := range walker.state.holders {
		if sharesHolder(holders, containers) {
			walker.state.holders[symbol] = unionOfHolders(holders, added)
		}
	}
}

// mayHold reports whether a container with these holders may also hold a
// value with the holders added.
func mayHold(containers, added []*holder) bool {
	if len(containers) == settings.EmptyLength || slices.ContainsFunc(containers, (*holder).heldElsewhere) {
		return false
	}

	captured := slices.ContainsFunc(containers, func(current *holder) bool { return current.kind == holderCaptured })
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
	return !current.owned() && current.kind != holderCaptured && current.kind != holderConstructed
}

// nested walks a nested function or class: what it captures is used at this
// point. A function that can run after the call returns holds the mutable
// values it captures: a value the function owns moves into it, any other
// value cannot (CP402). A function that runs only during the call (a local
// function that is only called) keeps the values it captures from being
// moved afterwards. A summary walks its body as code of the function.
func (walker *ownershipWalker) nested(node *shimast.Node) {
	captured := walker.captures(node)
	for _, identifier := range captured {
		walker.usedHolders(identifier, walker.capturedHolders(identifier))
	}

	switch {
	case walker.function != nil && walker.holdsLater(node):
		walker.capturedByLaterFunction(node, captured)
	case walker.runsOnlyHere(node):
		walker.capturedInside(node)
	default:
		walker.capturedInside(node)
		walker.capture(node, captured)
	}

	if walker.summary != nil {
		walker.summarizeNested(node)
	}
}

// capturedInside handles the functions written in a function that runs only
// during the call: one of them can still run later, and holds from then on what
// it captures of the function walked.
func (walker *ownershipWalker) capturedInside(node *shimast.Node) {
	if walker.function == nil {
		return
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		if (shimast.IsFunctionLike(child) || isClass(child)) && walker.holdsLater(child) {
			walker.capturedByLaterFunction(child, walker.captures(child))
		} else {
			walker.capturedInside(child)
		}

		return false
	})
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
	if placed.parent == nil || resumesLater(node) ||
		placed.parent.Kind != shimast.KindCallExpression && placed.parent.Kind != shimast.KindNewExpression {
		return false
	}

	index := slices.Index(placed.parent.Arguments(), placed.child)
	declaration := walker.analyzer.projectCallee(placed.parent)

	if index < settings.FirstElement || declaration == nil {
		return false
	}

	effect := walker.analyzer.calledEffects(placed.parent, declaration).at(index)

	return effect.kept == nil && !effect.returned && (effect.awaited == nil || walker.settlesHere(placed.parent))
}

// capturedByLaterFunction moves the mutable values a function that can run
// after the call returns captures into it: using them afterwards is a second
// holder (CP403), and a value the function does not own cannot move (CP402).
func (walker *ownershipWalker) capturedByLaterFunction(function *shimast.Node, captured []*shimast.Node) {
	location := walker.analyzer.location(walker.file, function)
	handled := map[*holder]bool{}

	for _, identifier := range captured {
		if walker.analyzer.isReference(identifier) {
			walker.keepCaptured(walker.capturedHolders(identifier), walker.placeOf(function))
		}

		holders := walker.newlyCaptured(identifier, handled)
		record := moveRecord{
			at: identifier, location: location, later: true, stores: "", element: nil,
			declared: walker.analyzer.writtenType(identifier),
			into:     "the function at " + location + ", which can run after " + walker.ending(),
		}
		walker.moveInto(identifier, holders, &record,
			"capture a new object with the same fields")
	}
}

// keepCaptured records in a summary that a function that can run later holds
// arguments: it writes them through the types they have here.
func (walker *ownershipWalker) keepCaptured(holders []*holder, place *keptPlace) {
	for _, current := range holders {
		walker.keep([]*holder{current}, place, current.declared)
	}
}

// newlyCaptured are the holders of the mutable values a captured identifier
// names that are not handled yet, marked as handled: a function captures a
// value once, however often it names it.
func (walker *ownershipWalker) newlyCaptured(identifier *shimast.Node, handled map[*holder]bool) []*holder {
	if !walker.analyzer.isReference(identifier) {
		return nil
	}

	var holders []*holder

	for _, current := range walker.capturedHolders(identifier) {
		if current.mutable && !handled[current] {
			handled[current] = true
			holders = append(holders, current)
		}
	}

	return holders
}

// capture records the holders a function that runs during the call but not
// only where it is written captured: they cannot be moved afterwards.
func (walker *ownershipWalker) capture(function *shimast.Node, captured []*shimast.Node) {
	for _, identifier := range captured {
		for _, current := range walker.capturedHolders(identifier) {
			if _, found := walker.state.captured[current]; !found {
				walker.state.captured[current] = function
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

	return walker.state.holders[walker.symbolOf(identifier)]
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
	case walker.runsArguments(placed.parent):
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

// captures returns the identifiers in a nested function that name bindings
// of the function walked.
func (walker *ownershipWalker) captures(node *shimast.Node) []*shimast.Node {
	var captured []*shimast.Node

	node.ForEachChild(func(child *shimast.Node) bool {
		captured = walker.capturedIn(child, captured)

		return false
	})

	return captured
}

func (walker *ownershipWalker) capturedIn(node *shimast.Node, captured []*shimast.Node) []*shimast.Node {
	if isTypeNode(node) {
		return captured
	}

	if identifier := walker.capturedIdentifier(node); identifier != nil {
		captured = append(captured, identifier)
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		captured = walker.capturedIn(child, captured)

		return false
	})

	return captured
}

// capturedIdentifier is the identifier a node reads a binding of the
// function walked through, or the this of the function walked, or nil.
func (walker *ownershipWalker) capturedIdentifier(node *shimast.Node) *shimast.Node {
	switch node.Kind {
	case shimast.KindThisKeyword, shimast.KindSuperKeyword:
		return walker.capturedThis(node)
	case shimast.KindIdentifier:
		if !isDeclarationName(node) && walker.isLocal(walker.symbolOf(node)) {
			return node
		}
	default:
	}

	return nil
}

// capturedThis is a this keyword that names the this of the function walked,
// or nil.
func (walker *ownershipWalker) capturedThis(node *shimast.Node) *shimast.Node {
	if walker.function != nil && thisOwner(node) == walker.function {
		return node
	}

	return nil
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

	return !resumesLater(node) && placed.parent != nil && placed.parent.Kind == shimast.KindCallExpression &&
		(placed.parent.Expression() == placed.child || walker.runsArguments(placed.parent) ||
			walker.analyzer.runsBeforeReturn(placed.parent))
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

// containsAwait reports whether node or a node in it, outside nested
// functions, is an await or a for await...of loop.
func containsAwait(node *shimast.Node) bool {
	if node.Kind == shimast.KindAwaitExpression || isForAwait(node) {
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
	if resumesLater(node) {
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

// localFunction is the binding of a function inside another function, or
// inside a file.
type localFunction struct {
	scope  *shimast.Node
	symbol *shimast.Symbol
}

// localFunctionEscapes reports whether a local function binding is used
// other than by calling it.
func (walker *ownershipWalker) localFunctionEscapes(symbol *shimast.Symbol) bool {
	if symbol == nil {
		return true
	}

	scope := walker.function
	if scope == nil {
		scope = walker.file.AsNode()
	}

	binding := localFunction{scope: scope, symbol: symbol}
	if known, found := walker.analyzer.escapingFunctions[binding]; found {
		return known
	}

	escapes := walker.usedOtherThanCalled(scope, symbol)
	walker.analyzer.escapingFunctions[binding] = escapes

	return escapes
}

// usedOtherThanCalled reports whether node or a node in it names the binding
// other than as the function a call calls.
func (walker *ownershipWalker) usedOtherThanCalled(node *shimast.Node, symbol *shimast.Symbol) bool {
	if node.Kind == shimast.KindIdentifier && !isDeclarationName(node) && walker.symbolOf(node) == symbol {
		parent := node.Parent

		return parent == nil || parent.Kind != shimast.KindCallExpression || parent.Expression() != node
	}

	found := false

	node.ForEachChild(func(child *shimast.Node) bool {
		found = walker.usedOtherThanCalled(child, symbol)

		return found
	})

	return found
}
