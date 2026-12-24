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
			reader.write(node.AsPostfixUnaryExpression().Operand)
		},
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
		shimast.KindClassExpression, shimast.KindClassStaticBlockDeclaration, shimast.KindHeritageClause,
		shimast.KindExpressionWithTypeArguments,
		shimast.KindSemicolonClassElement, shimast.KindIndexSignature, shimast.KindInterfaceDeclaration,
		shimast.KindTypeAliasDeclaration, shimast.KindEnumDeclaration, shimast.KindEnumMember,
		shimast.KindModuleDeclaration, shimast.KindExportAssignment, shimast.KindParenthesizedExpression,
		shimast.KindNonNullExpression, shimast.KindSatisfiesExpression, shimast.KindConditionalExpression,
		shimast.KindTypeOfExpression, shimast.KindVoidExpression, shimast.KindArrayLiteralExpression,
		shimast.KindObjectLiteralExpression, shimast.KindPropertyAssignment,
		shimast.KindShorthandPropertyAssignment, shimast.KindComputedPropertyName, shimast.KindOmittedExpression,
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
	}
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

	// using runs Symbol.dispose at the end of the block.
	for _, declaration := range node.AsVariableDeclarationList().Declarations.Nodes {
		reader.unseen(reader.groupOf(declaration.Initializer()))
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
	if reader.scope.Kind == shimast.KindConstructor && node.Parent == reader.scope.Parent {
		joinGroups(reader.receiver, group)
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

	if function != reader.scope {
		reader.results[function] = joinGroups(reader.resultGroup(function), group)

		return
	}

	group.root().returned = true
	reader.results[function] = joinGroups(reader.resultGroup(function), group)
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

	if group := reader.groupOf(node.AsThrowStatement().Expression); group != nil {
		group.hold()
	}
}

func (reader *groupReader) catchClause(node *shimast.Node) {
	if variable := node.AsCatchClause().VariableDeclaration; variable != nil {
		reader.bind(variable.Name(), reader.outside)
	}
}

func (reader *groupReader) iteration(node *shimast.Node) {
	loop := node.AsForInOrOfStatement()

	var group *valueGroup

	if node.Kind == shimast.KindForOfStatement {
		group = reader.groupOf(loop.Expression)
		if reader.analyzer.iterationRuns(loop.Expression) {
			reader.unseen(group)
		}
	}

	if isForAwait(node) {
		reader.suspend(node)
	}

	if loop.Initializer.Kind != shimast.KindVariableDeclarationList {
		reader.assign(loop.Initializer, group)

		return
	}

	for _, declaration := range loop.Initializer.AsVariableDeclarationList().Declarations.Nodes {
		reader.bind(declaration.Name(), group)
	}
}

func (reader *groupReader) binary(node *shimast.Node) {
	expression := node.AsBinaryExpression()
	operator := expression.OperatorToken.Kind

	switch {
	case operator == shimast.KindEqualsToken, operator == shimast.KindAmpersandAmpersandEqualsToken,
		operator == shimast.KindBarBarEqualsToken, operator == shimast.KindQuestionQuestionEqualsToken:
		reader.assign(expression.Left, reader.groupOf(expression.Right))

		return
	case operator == shimast.KindInstanceOfKeyword:
		if reader.analyzer.hasMember(memberKey{name: symbolNameSign + "hasInstance", kind: calledMember}) {
			reader.unseen(reader.groupOf(expression.Left), reader.groupOf(expression.Right))
		}

		return
	case isAssignmentOperator(operator):
		reader.write(expression.Left)
	default:
	}

	if convertsOperands(operator) && !choosesOperand(operator) {
		reader.converted(expression.Left, expression.Right)
	}
}

// choosesOperand reports whether an operator gives one of its operands.
func choosesOperand(operator shimast.Kind) bool {
	return operator == shimast.KindAmpersandAmpersandToken || operator == shimast.KindBarBarToken ||
		operator == shimast.KindQuestionQuestionToken
}

func (reader *groupReader) unary(node *shimast.Node) {
	unary := node.AsPrefixUnaryExpression()

	switch {
	case isIncrement(node):
		reader.write(unary.Operand)
	case unary.Operator != shimast.KindExclamationToken:
		reader.converted(unary.Operand)
	default:
	}
}

// converted handles values that are converted to a number or a text: that
// runs valueOf, toString or Symbol.toPrimitive of an object.
func (reader *groupReader) converted(values ...*shimast.Node) {
	for _, value := range values {
		if reader.analyzer.conversionRuns(value) {
			reader.unseen(reader.groupOf(value))
		}
	}
}

// assign handles a write of a value into a target.
func (reader *groupReader) assign(target *shimast.Node, group *valueGroup) {
	target = skipOuter(target)

	switch target.Kind {
	case shimast.KindIdentifier:
		reader.assignName(target, group)
	case shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression:
		reader.write(target)

		if holder := reader.groupOf(target.Expression()); group != nil {
			joinGroups(holder, group)
		}
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		if reader.analyzer.patternRuns(target) {
			reader.unseen(group)
		}

		target.ForEachChild(func(part *shimast.Node) bool {
			reader.assignPart(part, group)

			return false
		})
	default:
		reader.assignPart(target, group)
	}
}

// assignPart handles a part of a pattern that is assigned to.
func (reader *groupReader) assignPart(part *shimast.Node, group *valueGroup) {
	switch part.Kind {
	case shimast.KindOmittedExpression:
	case shimast.KindPropertyAssignment:
		reader.assign(part.Initializer(), group)
	case shimast.KindShorthandPropertyAssignment:
		reader.assignName(part.Name(), group)

		if value := part.AsShorthandPropertyAssignment().ObjectAssignmentInitializer; value != nil {
			reader.assignName(part.Name(), reader.groupOf(value))
		}
	case shimast.KindSpreadAssignment, shimast.KindSpreadElement:
		reader.assign(part.Expression(), group)
	case shimast.KindBinaryExpression:
		// target = value: the value is read as an assignment of its own.
		reader.assign(part.AsBinaryExpression().Left, group)
	case shimast.KindIdentifier, shimast.KindPropertyAccessExpression, shimast.KindElementAccessExpression,
		shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression,
		shimast.KindParenthesizedExpression, shimast.KindAsExpression, shimast.KindNonNullExpression,
		shimast.KindSatisfiesExpression, shimast.KindTypeAssertionExpression:
		reader.assign(part, group)
	default:
		reader.unseen(group)
	}
}

func (reader *groupReader) assignName(name *shimast.Node, group *valueGroup) {
	held := reader.symbolGroup(reader.symbolOf(name))
	if held == reader.outside {
		reader.others = true
	}

	if group != nil {
		joinGroups(held, group)
	}
}

// write handles a target that gets a value which is no object.
func (reader *groupReader) write(target *shimast.Node) {
	target = skipOuter(target)

	switch target.Kind {
	case shimast.KindIdentifier:
		reader.assignName(target, nil)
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

	name, known := reader.analyzer.accessedName(node)
	if !known {
		if !reader.analyzer.isArrayLikeNode(node.Expression()) && reader.analyzer.accessorsChange(kind) {
			reader.unseen(object)
		}

		return
	}

	if effects := reader.analyzer.accessorEffects(node, name, kind); effects != nil {
		reader.ranAccessor(object, &effects.disturbed)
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
	if reader.analyzer.iterationRuns(node.Expression()) {
		reader.unseen(reader.groupOf(node.Expression()))
	}
}

func (reader *groupReader) spreadFields(node *shimast.Node) {
	if reader.analyzer.fieldsRun(node.Expression()) {
		reader.unseen(reader.groupOf(node.Expression()))
	}
}

func (reader *groupReader) await(node *shimast.Node) {
	reader.suspend(node)

	if reader.analyzer.hasMember(memberKey{name: "then", kind: calledMember}) &&
		!reader.analyzer.foreignType(reader.analyzer.checker.GetTypeAtLocation(node.Expression())) {
		reader.unseen(reader.groupOf(node.Expression()))
	}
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

		return
	}

	if function != nil {
		captured := newValueGroup()
		reader.joinCaptured(captured, function)
		captured.hold()
	}
}

func (reader *groupReader) yield(node *shimast.Node) {
	reader.others, reader.throws = true, true

	if yielded := node.AsYieldExpression().Expression; yielded != nil {
		if group := reader.groupOf(yielded); group != nil {
			group.hold()
		}

		if node.AsYieldExpression().AsteriskToken != nil {
			reader.unseen(reader.groupOf(yielded))
		}
	}
}

// element handles a value a JSX element gets: the component it is made of
// uses it when it is rendered.
func (reader *groupReader) element(node *shimast.Node) {
	if node.Expression() != nil {
		reader.unseen(reader.groupOf(node.Expression()))
	} else {
		reader.unseen()
	}
}

// accessorsChange reports whether an accessor of the project does more than
// read or write its object.
func (analyzer *Analyzer) accessorsChange(kind memberKind) bool {
	for key, functions := range analyzer.memberIndex().functions {
		if key.kind == kind && slices.ContainsFunc(functions, func(member memberFunction) bool {
			return member.declaration == nil || !analyzer.isPlainAccessor(member.declaration, kind)
		}) {
			return true
		}
	}

	return false
}

func (analyzer *Analyzer) isPlainAccessor(declaration *shimast.Node, kind memberKind) bool {
	disturbed := analyzer.effectsOf(declaration).disturbed

	return !disturbed.others && (kind == setterMember || !disturbed.receiver.changed)
}
