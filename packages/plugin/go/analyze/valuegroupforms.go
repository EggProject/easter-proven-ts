package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// formReaders reads each form that does more than evaluate its parts.
func (reader *groupReader) formReaders() map[shimast.Kind]func(node *shimast.Node) {
	function := func(node *shimast.Node) { reader.nested = append(reader.nested, node) }
	call := func(node *shimast.Node) { reader.resultOf(node) }
	component := func(*shimast.Node) { reader.unseen() }

	return map[shimast.Kind]func(node *shimast.Node){
		shimast.KindFunctionDeclaration:     function,
		shimast.KindFunctionExpression:      function,
		shimast.KindMethodDeclaration:       function,
		shimast.KindConstructor:             function,
		shimast.KindGetAccessor:             function,
		shimast.KindSetAccessor:             function,
		shimast.KindArrowFunction:           reader.arrowFunction,
		shimast.KindParameter:               reader.parameter,
		shimast.KindVariableDeclarationList: reader.declarationList,
		shimast.KindVariableDeclaration:     reader.declaration,
		shimast.KindBindingElement:          reader.bindingElement,
		shimast.KindPropertyDeclaration:     reader.field,
		shimast.KindReturnStatement:         reader.returnStatement,
		shimast.KindThrowStatement:          reader.throwStatement,
		shimast.KindCatchClause:             reader.catchClause,
		shimast.KindForOfStatement:          reader.iteration,
		shimast.KindForInStatement:          reader.iteration,
		shimast.KindBinaryExpression:        reader.binary,
		shimast.KindPrefixUnaryExpression:   reader.unary,
		shimast.KindPostfixUnaryExpression: func(node *shimast.Node) {
			reader.converted(node.AsPostfixUnaryExpression().Operand)
			reader.write(node.AsPostfixUnaryExpression().Operand)
		},
		shimast.KindComputedPropertyName:     func(node *shimast.Node) { reader.converted(node.Expression()) },
		shimast.KindHeritageClause:           reader.heritage,
		shimast.KindDeleteExpression:         func(node *shimast.Node) { reader.write(node.Expression()) },
		shimast.KindPropertyAccessExpression: reader.access,
		shimast.KindElementAccessExpression:  reader.access,
		shimast.KindCallExpression:           call,
		shimast.KindNewExpression:            call,
		shimast.KindTaggedTemplateExpression: call,
		shimast.KindAsExpression:             func(node *shimast.Node) { reader.groupOf(node) },
		shimast.KindTypeAssertionExpression:  func(node *shimast.Node) { reader.groupOf(node) },
		shimast.KindTemplateExpression:       reader.template,
		shimast.KindSpreadElement:            reader.spread,
		shimast.KindSpreadAssignment:         reader.spreadFields,
		shimast.KindAwaitExpression:          reader.await,
		shimast.KindYieldExpression:          reader.yield,
		shimast.KindJsxExpression:            reader.element,
		shimast.KindJsxSpreadAttribute:       reader.element,
		shimast.KindIdentifier:               reader.identifier,
		shimast.KindJsxElement:               component,
		shimast.KindJsxSelfClosingElement:    component,
		shimast.KindJsxFragment:              component,
	}
}

// evaluatedForms do nothing but evaluate their parts, and choose which of
// them run.
func evaluatedForms() []shimast.Kind {
	return []shimast.Kind{
		shimast.KindSourceFile, shimast.KindEndOfFile, shimast.KindBlock, shimast.KindModuleBlock,
		shimast.KindVariableStatement, shimast.KindExpressionStatement, shimast.KindEmptyStatement,
		shimast.KindIfStatement, shimast.KindDoStatement, shimast.KindWhileStatement, shimast.KindForStatement,
		shimast.KindBreakStatement, shimast.KindContinueStatement, shimast.KindLabeledStatement,
		shimast.KindSwitchStatement, shimast.KindCaseBlock, shimast.KindCaseClause, shimast.KindDefaultClause,
		shimast.KindTryStatement, shimast.KindDebuggerStatement, shimast.KindClassDeclaration,
		shimast.KindClassExpression, shimast.KindClassStaticBlockDeclaration,
		shimast.KindExpressionWithTypeArguments,
		shimast.KindSemicolonClassElement, shimast.KindIndexSignature, shimast.KindInterfaceDeclaration,
		shimast.KindTypeAliasDeclaration, shimast.KindEnumDeclaration, shimast.KindEnumMember,
		shimast.KindModuleDeclaration, shimast.KindExportAssignment, shimast.KindParenthesizedExpression,
		shimast.KindNonNullExpression, shimast.KindSatisfiesExpression, shimast.KindConditionalExpression,
		shimast.KindTypeOfExpression, shimast.KindVoidExpression, shimast.KindArrayLiteralExpression,
		shimast.KindObjectLiteralExpression, shimast.KindPropertyAssignment,
		shimast.KindShorthandPropertyAssignment, shimast.KindOmittedExpression,
		shimast.KindObjectBindingPattern, shimast.KindArrayBindingPattern, shimast.KindTemplateSpan,
		shimast.KindMetaProperty,
		shimast.KindJsxOpeningElement, shimast.KindJsxClosingElement,
		shimast.KindJsxOpeningFragment, shimast.KindJsxClosingFragment, shimast.KindJsxAttributes,
		shimast.KindJsxAttribute, shimast.KindJsxText, shimast.KindJsxTextAllWhiteSpaces,
		shimast.KindJsxNamespacedName,
	}
}

// isEvaluated reports whether a node does nothing itself: a form that only
// evaluates its parts, a type, or a token.
func isEvaluated(node *shimast.Node) bool {
	return node.Kind <= shimast.KindLastToken || node.Kind == shimast.KindPrivateIdentifier ||
		slices.Contains(evaluatedForms(), node.Kind)
}

// read reads a node and everything in it.
func (reader *groupReader) read(node *shimast.Node) {
	reader.exported(node)

	if isTypeNode(node) && node.Kind != shimast.KindExpressionWithTypeArguments || isModuleLink(node) {
		return
	}

	if readForm, found := reader.readers[node.Kind]; found {
		readForm(node)
	} else if !isEvaluated(node) {
		reader.unknownForm(node)
	}

	reader.readParts(node)
}

// isModuleLink reports whether a statement only names what another module
// has, or what this one gives.
func isModuleLink(node *shimast.Node) bool {
	return node.Kind == shimast.KindImportDeclaration || node.Kind == shimast.KindImportEqualsDeclaration ||
		node.Kind == shimast.KindExportDeclaration
}

func (reader *groupReader) readParts(node *shimast.Node) {
	node.ForEachChild(func(child *shimast.Node) bool {
		reader.read(child)

		return false
	})
}

// unknownForm handles a form without a rule: everything in it is given to
// code that is not seen.
func (reader *groupReader) unknownForm(node *shimast.Node) {
	reader.unseen()

	captured := newValueGroup()
	reader.joinCaptured(captured, node)
	reader.unseen(captured)
	captured.lost(reader.unproven(node))
}

func (reader *groupReader) arrowFunction(node *shimast.Node) {
	reader.nested = append(reader.nested, node)

	if node.Body().Kind != shimast.KindBlock {
		reader.returnedBy(node, node.Body())
	}
}

func (reader *groupReader) identifier(node *shimast.Node) {
	if node.Text() == evalFunction && reader.symbolGroup(reader.symbolOf(node)) == reader.outside {
		// The text it runs can use every name in sight.
		reader.unseen(reader.entered()...)

		for _, entry := range reader.entered() {
			entry.lost(reader.unproven(node))
		}
	}

	disturbed := reader.analyzer.disturbedByGlobal(node)
	reader.others = reader.others || disturbed.others
	reader.throws = reader.throws || disturbed.throws
}

func (reader *groupReader) parameter(node *shimast.Node) {
	if node.Initializer() != nil {
		reader.bind(node.Name(), reader.groupOf(node.Initializer()))
	}

	if node.Parent != reader.scope && node.Parent.Kind == shimast.KindConstructor {
		// A parameter property of a nested class.
		reader.bind(node.Name(), reader.outside)
	}
}

func (reader *groupReader) declarationList(node *shimast.Node) {
	if node.Flags&shimast.NodeFlagsUsing == noFlags {
		return
	}

	if isAwaitUsing(node) {
		reader.suspend(blockOfUsing(node))
	}

	// using runs Symbol.dispose at the end of the block.
	for _, declaration := range node.AsVariableDeclarationList().Declarations.Nodes {
		value := declaration.Initializer()
		if value == nil {
			// for (using value of values)
			value = declaration.Name()
		}

		reader.unseen(reader.groupOf(value))
		reader.implicitly(reader.groupOf(value), reader.analyzer.disposingFunctions(value))
	}
}

func (reader *groupReader) declaration(node *shimast.Node) {
	if node.Initializer() == nil || reader.analyzer.functionInConstant(node) != nil {
		return
	}

	reader.bind(node.Name(), reader.groupOf(node.Initializer()))
}

func (reader *groupReader) bindingElement(node *shimast.Node) {
	if node.Initializer() != nil && node.Name() != nil {
		reader.bind(node.Name(), reader.groupOf(node.Initializer()))
	}
}

// field reads the value of a field of a class: the object holds it.
func (reader *groupReader) field(node *shimast.Node) {
	if node.Initializer() == nil {
		return
	}

	group := reader.groupOf(node.Initializer())
	if isInstanceField(node) && node.Parent == reader.constructedClass() {
		joinGroups(reader.receiver, group)
		reader.stored(group, reader.receiver, node.Initializer())
	} else if group != nil {
		group.hold()
	}
}

// functionAround is the function a node belongs to.
func functionAround(node *shimast.Node) *shimast.Node {
	for current := node.Parent; current != nil; current = current.Parent {
		if shimast.IsFunctionLike(current) || current.Kind == shimast.KindClassStaticBlockDeclaration ||
			current.Kind == shimast.KindPropertyDeclaration {
			return current
		}
	}

	return nil
}

func (reader *groupReader) returnStatement(node *shimast.Node) {
	if returned := node.AsReturnStatement().Expression; returned != nil {
		reader.returnedBy(functionAround(node), returned)
	}
}

// returnedBy records what the function read, or one in it, returns.
func (reader *groupReader) returnedBy(function, returned *shimast.Node) {
	group := reader.groupOf(returned)
	if group == nil {
		return
	}

	if function == reader.scope {
		group.root().returned = true
		reader.resultGroup(function).givenBack = true
	}

	joinGroups(reader.resultGroup(function), group)
	reader.copied(group, reader.resultGroup(function))
}

// resultGroup is the group of what a nested function returns.
func (reader *groupReader) resultGroup(function *shimast.Node) *valueGroup {
	if known, found := reader.results[function]; found {
		return known
	}

	reader.results[function] = newValueGroup()

	return reader.results[function]
}

func (reader *groupReader) throwStatement(node *shimast.Node) {
	reader.throws = true

	group := reader.groupOf(node.AsThrowStatement().Expression)
	if group == nil {
		return
	}

	group.hold()
	reader.copied(group, reader.thrown)

	if function := functionAround(node); isAsynchronous(function) {
		// The promise it returns is rejected with the error.
		reader.copied(group, reader.resultGroup(function))
	}
}

func (reader *groupReader) catchClause(node *shimast.Node) {
	if variable := node.AsCatchClause().VariableDeclaration; variable != nil {
		reader.bind(variable.Name(), reader.outside)

		for _, name := range boundNames(variable.Name()) {
			reader.partOf(reader.thrown, reader.symbolGroup(reader.symbolOf(name)))
		}
	}
}

// isAsynchronous reports whether a function is declared with async.
func isAsynchronous(function *shimast.Node) bool {
	return function != nil && shimast.IsFunctionLike(function) &&
		function.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags
}

func (reader *groupReader) iteration(node *shimast.Node) {
	loop := node.AsForInOrOfStatement()

	var group *valueGroup

	if node.Kind == shimast.KindForOfStatement {
		group = reader.elementOf(loop.Expression)
	} else {
		reader.ranByLibrary([]*shimast.Node{loop.Expression}, proxyMember)
	}

	if isForAwait(node) {
		reader.suspend(node)
	}

	if loop.Initializer.Kind != shimast.KindVariableDeclarationList {
		reader.assign(loop.Initializer, group, loop.Initializer)

		return
	}

	for _, declaration := range loop.Initializer.AsVariableDeclarationList().Declarations.Nodes {
		reader.bind(declaration.Name(), group)
	}
}

// elementOf is the group of what iterating a value gives.
func (reader *groupReader) elementOf(value *shimast.Node) *valueGroup {
	group := reader.groupOf(value)
	disturbed := reader.iterated(value)

	if group == nil {
		return nil
	}

	element := newValueGroup()
	joinGroups(element, group)
	reader.partOf(group, element)
	reader.implicitly(group, reader.analyzer.iterationFunctions(value))

	if !disturbed.changesNothing() {
		// The iterator can give a value that comes from anywhere.
		reader.copied(reader.outside, element)
	}

	return element
}

// implicitly applies what functions that run without a call do with the
// object they belong to.
func (reader *groupReader) implicitly(object *valueGroup, functions []memberFunction) {
	if object != nil {
		reader.applied(object, reader.analyzer.implicitEffect(functions))
	}
}

// applied records who has a value after code that got it.
func (reader *groupReader) applied(group *valueGroup, effect parameterEffect) {
	if effect.escaped != nil {
		group.lost(effect.escaped)
	}

	if effect.thrown {
		reader.copied(group, reader.thrown)
	}
}

func (reader *groupReader) binary(node *shimast.Node) {
	expression := node.AsBinaryExpression()
	operator := expression.OperatorToken.Kind

	switch {
	case operator == shimast.KindEqualsToken, isLogicalAssignment(operator):
		reader.assign(expression.Left, reader.groupOf(expression.Right), expression.Right)

		return
	case operator == shimast.KindInstanceOfKeyword:
		reader.ranByLibrary([]*shimast.Node{expression.Left, expression.Right}, instanceMember)
		reader.testedInstance(expression)

		return
	case operator == shimast.KindInKeyword:
		reader.converted(expression.Left)
		reader.ranByLibrary([]*shimast.Node{expression.Right}, proxyMember)

		return
	case isAssignmentOperator(operator):
		reader.write(expression.Left)
	default:
	}

	if reader.analyzer.convertsOperands(expression) {
		reader.converted(expression.Left, expression.Right)
	}
}

// testedInstance applies what Symbol.hasInstance does with the value it
// tests.
func (reader *groupReader) testedInstance(expression *shimast.BinaryExpression) {
	tested := reader.groupOf(expression.Left)

	for _, member := range reader.analyzer.instanceTests(expression.Right) {
		if tested != nil {
			reader.applied(tested, reader.analyzer.effectsBehind(member).at(settings.FirstElement))
		}
	}
}

func (reader *groupReader) unary(node *shimast.Node) {
	unary := node.AsPrefixUnaryExpression()

	switch {
	case isIncrement(node):
		reader.converted(unary.Operand)
		reader.write(unary.Operand)
	case unary.Operator != shimast.KindExclamationToken:
		reader.converted(unary.Operand)
	default:
	}
}

// converted handles values that are converted to a number or a text: that
// runs valueOf, toString or Symbol.toPrimitive of an object.
func (reader *groupReader) converted(values ...*shimast.Node) {
	reader.ranByLibrary(values, convertedMember)

	for _, value := range values {
		reader.implicitly(reader.groupOf(value), reader.analyzer.conversionFunctions(value))
	}
}

// ranByLibrary applies what the code of the project does that the language or
// the standard library runs for some values.
func (reader *groupReader) ranByLibrary(values []*shimast.Node, kinds ...memberKind) {
	disturbed := reader.analyzer.disturbedByLibrary(values, kinds...)
	reader.ranFor(values, &disturbed)
}

// ranFor applies a disturbance whose receiver can be each of some values.
func (reader *groupReader) ranFor(values []*shimast.Node, disturbed *disturbance) {
	reader.others = reader.others || disturbed.others
	reader.throws = reader.throws || disturbed.throws

	var linked *valueGroup

	for _, value := range values {
		group := reader.argumentGroup(value)
		group.disturb(disturbed.receiver)

		if disturbed.receiver.linked {
			linked = joinGroups(linked, group)
		}
	}
}

func (reader *groupReader) iterated(value *shimast.Node) *disturbance {
	disturbed := reader.analyzer.disturbedByIteration(value)
	reader.ranFor([]*shimast.Node{value}, &disturbed)

	return &disturbed
}

// heritage handles the class or the other expression a class extends: only a
// name that stands for a class is known to run nothing.
func (reader *groupReader) heritage(node *shimast.Node) {
	clause := node.AsHeritageClause()
	if clause.Token != shimast.KindExtendsKeyword || !isClass(node.Parent) {
		return
	}

	for _, extended := range clause.Types.Nodes {
		if base := skipOuter(extended.Expression()); !reader.analyzer.namesClass(base) &&
			!reader.analyzer.namesLibrary(base) {
			reader.unseen(reader.groupOf(base))
		}
	}
}

// assign handles a write of a value, which is written at place, into a target.
func (reader *groupReader) assign(target *shimast.Node, group *valueGroup, place *shimast.Node) {
	target = skipOuter(target)

	switch target.Kind {
	case shimast.KindIdentifier:
		reader.assignName(target, group, place)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		reader.write(target)
		reader.assignMember(target, group, place)
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		if reader.analyzer.patternRuns(target) {
			reader.unseen(group)
		}

		reader.implicitly(group, reader.analyzer.patternMembers(target))

		if group != nil {
			part := newValueGroup()
			joinGroups(part, group)
			reader.partOf(group, part)
			group = part
		}

		target.ForEachChild(func(part *shimast.Node) bool {
			reader.assignPart(part, group, place)

			return false
		})
	default:
		reader.assignPart(target, group, place)
	}
}

// assignMember stores a value in the object a member belongs to.
func (reader *groupReader) assignMember(target *shimast.Node, group *valueGroup, place *shimast.Node) {
	if group == nil {
		return
	}

	holder := reader.groupOf(target.Expression())
	if holder == nil {
		group.lost(reader.unproven(target))

		return
	}

	joinGroups(holder, group)
	reader.stored(group, holder, place)

	name, known := reader.analyzer.accessedName(target)
	if !known {
		for _, member := range reader.analyzer.accessorFunctions(target, setterMember) {
			reader.applied(group, reader.analyzer.effectsBehind(member).at(settings.FirstElement))
		}
	} else if effects := reader.analyzer.accessorEffects(target, name, setterMember); effects != nil {
		reader.applied(group, effects.at(settings.FirstElement))
	}
}

// assignPart handles a part of a pattern that is assigned to.
func (reader *groupReader) assignPart(part *shimast.Node, group *valueGroup, place *shimast.Node) {
	switch part.Kind {
	case shimast.KindOmittedExpression:
	case shimast.KindPropertyAssignment:
		reader.assign(part.Initializer(), group, place)
	case shimast.KindShorthandPropertyAssignment:
		reader.assignName(part.Name(), group, place)

		if value := part.AsShorthandPropertyAssignment().ObjectAssignmentInitializer; value != nil {
			reader.assignName(part.Name(), reader.groupOf(value), value)
		}
	case shimast.KindSpreadAssignment, shimast.KindSpreadElement:
		reader.assign(part.Expression(), group, place)
	case shimast.KindBinaryExpression:
		// target = value: the value is read as an assignment of its own.
		reader.assign(part.AsBinaryExpression().Left, group, place)
	case shimast.KindIdentifier, shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression,
		shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression,
		shimast.KindParenthesizedExpression, shimast.KindAsExpression, shimast.KindNonNullExpression,
		shimast.KindSatisfiesExpression, shimast.KindTypeAssertionExpression:
		reader.assign(part, group, place)
	default:
		reader.unseen(group)
		group.lost(reader.unproven(part))
	}
}

func (reader *groupReader) assignName(name *shimast.Node, group *valueGroup, place *shimast.Node) {
	held := reader.symbolGroup(reader.symbolOf(name))
	if held == reader.outside {
		reader.rebound(reader.symbolOf(name))
	}

	if reader.isGiven(name) {
		reader.reassigns = true
	}

	if group == nil {
		return
	}

	joinGroups(held, group)

	switch {
	case held == reader.outside:
		reader.stored(group, held, place)
	case reader.analyzer.isReference(name):
		reader.copied(group, held)
	default:
		// The part a pattern reads into this name is no object.
	}
}

// rebound records that a variable declared outside the function gets a value.
func (reader *groupReader) rebound(variable *shimast.Symbol) {
	if variable != nil && variable.ValueDeclaration() != nil && functionAround(variable.ValueDeclaration()) != nil {
		reader.closes = true
	} else {
		reader.rebinds = true
	}
}

// write handles a target that gets a value which is no object.
func (reader *groupReader) write(target *shimast.Node) {
	target = skipOuter(target)

	switch target.Kind {
	case shimast.KindIdentifier:
		reader.assignName(target, nil, target)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		if holder := reader.groupOf(target.Expression()); holder != nil {
			holder.change()
		} else if reader.analyzer.isReference(target.Expression()) {
			reader.unseen()
		}

		reader.accessor(target, setterMember)
	default:
		reader.unseen()
	}
}

// access handles what reading a member runs.
func (reader *groupReader) access(node *shimast.Node) {
	reader.accessor(node, getterMember)

	if node.Kind == shimast.KindElementAccessExpression {
		reader.converted(node.AsElementAccessExpression().ArgumentExpression)
	}
}

// accessor handles the getters or setters of the project that can be behind
// a member.
func (reader *groupReader) accessor(node *shimast.Node, kind memberKind) {
	object := reader.groupOf(node.Expression())

	reader.implicitly(object, reader.analyzer.accessorFunctions(node, kind))

	name, known := reader.analyzer.accessedName(node)
	if !known {
		reader.ranByLibrary([]*shimast.Node{node.Expression()}, reader.analyzer.membersBehind(node, kind))

		return
	}

	if effects := reader.analyzer.accessorEffects(node, name, kind); effects != nil {
		reader.ranAccessor(object, &effects.disturbed)

		if effects.disturbed.gives && kind == getterMember {
			reader.copied(reader.outside, reader.groupOf(node))
		}
	}
}

// ranAccessor applies what an accessor can do. The object holds the value a
// setter is given already.
func (reader *groupReader) ranAccessor(object *valueGroup, disturbed *disturbance) {
	reader.others = reader.others || disturbed.others
	reader.throws = reader.throws || disturbed.throws

	if object == nil {
		return
	}

	object.disturb(disturbed.receiver)
	object.disturb(disturbed.at(settings.FirstElement))

	if disturbed.gives {
		joinGroups(object, reader.outside)
	}
}

func (reader *groupReader) template(node *shimast.Node) {
	reader.converted(templateValues(node)...)
}

func (reader *groupReader) spread(node *shimast.Node) {
	reader.iterated(node.Expression())
	reader.implicitly(reader.groupOf(node.Expression()), reader.analyzer.iterationFunctions(node.Expression()))
}

func (reader *groupReader) spreadFields(node *shimast.Node) {
	reader.ranByLibrary(
		[]*shimast.Node{node.Expression()}, reader.analyzer.unnamedMembers(node.Expression(), getterMember))
	reader.implicitly(reader.groupOf(node.Expression()), reader.analyzer.everyAccessor(
		reader.analyzer.checker.GetTypeAtLocation(node.Expression()), getterMember))
}

func (reader *groupReader) await(node *shimast.Node) {
	reader.suspend(node)

	reader.ranByLibrary([]*shimast.Node{node.Expression()}, promiseMember)
	reader.implicitly(reader.groupOf(node.Expression()), reader.analyzer.settlingFunctions(node.Expression()))
}

// suspend handles a place where other code runs before the function goes on:
// its caller, or the caller of the nested function, does not wait for it.
func (reader *groupReader) suspend(node *shimast.Node) {
	reader.others, reader.throws = true, true

	function := functionAround(node)
	if function == reader.scope {
		for _, group := range reader.entered() {
			group.root().later = true
		}

		reader.awaits = append(reader.awaits, node)

		return
	}

	if function != nil {
		captured := newValueGroup()
		reader.joinCaptured(captured, function)
		captured.hold()
		captured.lost(reader.heldAt(function))
	}
}

func (reader *groupReader) yield(node *shimast.Node) {
	reader.yields, reader.throws = true, true
	reader.others = reader.others || functionAround(node) != reader.scope

	if yielded := node.AsYieldExpression().Expression; yielded != nil {
		if group := reader.groupOf(yielded); group != nil {
			group.hold()
			reader.copied(group, reader.resultGroup(functionAround(node)))
		}

		if node.AsYieldExpression().AsteriskToken != nil {
			reader.unseen(reader.groupOf(yielded))
			reader.implicitly(reader.groupOf(yielded), reader.analyzer.iterationFunctions(yielded))
		}
	}
}

// element handles a value a JSX element gets: the component it is made of
// uses it when it is rendered.
func (reader *groupReader) element(node *shimast.Node) {
	if node.Expression() != nil {
		reader.unseen(reader.groupOf(node.Expression()))
		reader.groupOf(node.Expression()).lost(reader.heldAt(node.Expression()))
	} else {
		reader.unseen()
	}
}
