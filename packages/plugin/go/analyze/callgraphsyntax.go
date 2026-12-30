package analyze

import (
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimscanner "github.com/microsoft/typescript-go/shim/scanner"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The members of the project that syntax and the library run without a call in
// the source.
const (
	toStringMember = "toString"
	valueOfMember  = "valueOf"
	toJSONMember   = "toJSON"
	nextName       = "next"
	throwMember    = "throw"
	doneMember     = "done"
	// asyncDisposeName and asyncIteratorName name well-known symbols.
	asyncDisposeName  = "asyncDispose"
	asyncIteratorName = "asyncIterator"
	returnMember      = "return"
	doneValueMember   = "value"
	ancestorMember    = "__proto__"
	// keptByLibrary is the way to what an object of the library calls when it is disposed of.
	keptByLibrary = "kept"
	// onlyRead is the way to what a function of the library reads and does not give, and
	// readAndGiven the way to what it reads and gives in a new object.
	onlyRead     = "read"
	readAndGiven = "read and given"
)

// followedSymbols are the well-known symbols whose members the graph runs where
// the language runs them, except toStringTag, which is only read.
func followedSymbols() map[string]bool {
	return map[string]bool{
		symbolMember("iterator"): true, symbolMember(asyncIteratorName): true, symbolMember("hasInstance"): true,
		symbolMember("toPrimitive"): true, symbolMember("dispose"): true, symbolMember(asyncDisposeName): true,
		symbolMember("toStringTag"): true,
	}
}

// thisValue is what this can hold: the receivers of the function around it, or
// the instances of the class whose field it initializes.
func (flow *programFlow) thisValue(node *shimast.Node, into *valueCell) {
	child := node

	for parent := node.Parent; parent != nil; child, parent = parent, parent.Parent {
		if parent.Kind == shimast.KindArrowFunction || child == parent.Name() {
			continue
		}

		if held := flow.receiversOf(parent, child); held != nil {
			flow.move(held, into)

			return
		}
	}
}

// receiversOf is what this holds directly inside of a node, or nil when the node
// does not change this.
func (flow *programFlow) receiversOf(node, child *shimast.Node) *valueCell {
	switch {
	case isCode(node):
		return flow.function(node).this
	case node.Kind == shimast.KindClassStaticBlockDeclaration:
		return flow.class(node.Parent).statics
	case node.Kind == shimast.KindPropertyDeclaration && child == node.Initializer():
		if isStaticMember(node) {
			return flow.class(node.Parent).statics
		}

		return flow.class(node.Parent).self
	default:
		return nil
	}
}

// superValue is the object of super.member: what the instances, or the class,
// inherit from.
func (flow *programFlow) superValue(node *shimast.Node, into *valueCell) {
	child := node

	for parent := node.Parent; parent != nil; child, parent = parent, parent.Parent {
		switch {
		case isClass(parent) && isStaticMember(child):
			flow.move(flow.class(parent).held.parents, into)

			return
		case isClass(parent):
			flow.move(flow.class(parent).instance.parents, into)

			return
		case parent.Kind == shimast.KindObjectLiteralExpression && isCode(child):
			flow.of(parent)
			flow.move(flow.made[parent].parents, into)

			return
		default:
		}
	}
}

// objectLiteral is a new object with the members that the literal names.
func (flow *programFlow) objectLiteral(node *shimast.Node, into *valueCell) {
	if isTargetPattern(node) {
		return
	}

	held := newEntity(objectEntity, node)
	flow.made[node] = held
	flow.put(into, held)

	for _, property := range node.Properties() {
		switch property.Kind {
		case shimast.KindSpreadAssignment:
			flow.copyMembers(property, held, flow.of(property.Expression()))
		case shimast.KindShorthandPropertyAssignment:
			flow.identifier(property.Name(), flow.memberCell(held, property, ""))
		case shimast.KindPropertyAssignment:
			flow.move(flow.of(property.Initializer()), flow.memberCell(held, property, ""))
		default:
			flow.method(held, property, flow.only(held))
		}
	}
}

// isTargetPattern reports whether a literal is the target of an assignment.
func isTargetPattern(node *shimast.Node) bool { return isWriteTarget(node) }

// memberCell is the cell of the member that a declaration names, or the cell of
// every member when the name is not known.
func (flow *programFlow) memberCell(held *entity, declaration *shimast.Node, prefix string) *valueCell {
	name, known := flow.memberName(declaration.Name())
	if !known {
		if declaration.Name().Kind == shimast.KindComputedPropertyName {
			flow.convert(declaration, declaration.Name().Expression())
		}

		return flow.member(held, prefix+anyMember)
	}

	if namesParent(name, declaration) {
		return held.parents
	}

	if !flow.isPlainMember(declaration) {
		flow.refuseSymbol(declaration, name)
	}

	return flow.member(held, prefix+name)
}

// namesParent reports whether a member of a literal gives the object its prototype. A name in
// brackets, a shorthand and a method make a member with the name __proto__ (https://tc39.es/
// ecma262/multipage/ecmascript-language-expressions.html#sec-runtime-semantics-propertydefinitionevaluation).
func namesParent(name string, declaration *shimast.Node) bool {
	return name == ancestorMember && declaration.Kind == shimast.KindPropertyAssignment &&
		declaration.Name().Kind != shimast.KindComputedPropertyName
}

// isPlainMember reports whether a member of a literal or a field holds no object.
func (flow *programFlow) isPlainMember(declaration *shimast.Node) bool {
	if declaration.Kind != shimast.KindPropertyAssignment && declaration.Kind != shimast.KindPropertyDeclaration {
		return false
	}

	initial := declaration.Initializer()

	return initial != nil && flow.graph.analyzer.isPrimitive(initial) && flow.isChecked(initial)
}

// refuseSymbol refuses a member with a well-known symbol that the graph does not run where the
// library does. A constant such as true is no code.
func (flow *programFlow) refuseSymbol(site *shimast.Node, name string) {
	if strings.HasPrefix(name, symbolPrefix) && !followedSymbols()[name] {
		flow.undecideOnce(site, false, "the library runs "+name+" where the call graph does not follow it")
	}
}

// method adds a method or an accessor to an entity; this holds its receivers.
func (flow *programFlow) method(held *entity, declaration *shimast.Node, this *valueCell) {
	if !isCode(declaration) {
		return
	}

	prefix := ""

	switch declaration.Kind {
	case shimast.KindGetAccessor:
		prefix = getterPrefix
	case shimast.KindSetAccessor:
		prefix = setterPrefix
	default:
	}

	made := flow.function(declaration)
	flow.move(this, made.this)
	flow.put(flow.memberCell(held, declaration, prefix), made.held)
}

// arrayLiteral is a new list with the values of the elements.
func (flow *programFlow) arrayLiteral(node *shimast.Node, into *valueCell) {
	if isTargetPattern(node) {
		return
	}

	elements := newCell()
	flow.put(into, flow.listOf(node, elements))

	for _, element := range node.AsArrayLiteralExpression().Elements.Nodes {
		if element.Kind == shimast.KindSpreadElement {
			flow.move(flow.iterate(element, flow.of(element.Expression())), elements)
		} else {
			flow.move(flow.of(element), elements)
		}
	}
}

func (flow *programFlow) conditional(node *shimast.Node, into *valueCell) {
	conditional := node.AsConditionalExpression()
	flow.move(flow.of(conditional.WhenTrue), into)
	flow.move(flow.of(conditional.WhenFalse), into)
}

// binary is an operator with two operands: an assignment, a choice between the
// operands, or an operator that converts them.
func (flow *programFlow) binary(node *shimast.Node, into *valueCell) {
	expression := node.AsBinaryExpression()
	left, right := expression.Left, expression.Right

	switch expression.OperatorToken.Kind {
	case shimast.KindCommaToken:
		flow.move(flow.of(right), into)
	case shimast.KindEqualsToken:
		flow.assign(left, flow.of(right))
		flow.move(flow.of(right), into)
	case shimast.KindAmpersandAmpersandEqualsToken, shimast.KindBarBarEqualsToken,
		shimast.KindQuestionQuestionEqualsToken:
		flow.assign(left, flow.of(right))
		flow.move(flow.of(left), into)
		flow.move(flow.of(right), into)
	case shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken, shimast.KindQuestionQuestionToken:
		flow.move(flow.of(left), into)
		flow.move(flow.of(right), into)
	case shimast.KindInKeyword:
		if left.Kind != shimast.KindPrivateIdentifier {
			flow.convert(node, left)
		}
	case shimast.KindInstanceOfKeyword:
		flow.runMember(node, flow.of(right), symbolMember("hasInstance"), []*valueCell{flow.of(left)}, flow.ignored)
	default:
		if flow.graph.analyzer.convertsOperands(expression) {
			flow.calculate(node, expression)
		}
	}
}

// calculate is an operator that converts its operands, and one such as += that also
// writes its result.
func (flow *programFlow) calculate(node *shimast.Node, expression *shimast.BinaryExpression) {
	flow.convert(node, expression.Left)
	flow.convert(node, expression.Right)

	if isAssignmentOperator(expression.OperatorToken.Kind) {
		flow.assign(expression.Left, newCell())
	}
}

func (flow *programFlow) unary(node *shimast.Node, _ *valueCell) {
	if isNegation(node) {
		return
	}

	flow.convert(node, unaryOperand(node))

	if isIncrement(node) {
		flow.assign(unaryOperand(node), newCell())
	}
}

// isNegation reports whether an expression is the operator !, which converts nothing.
func isNegation(node *shimast.Node) bool {
	return node.Kind == shimast.KindPrefixUnaryExpression &&
		node.AsPrefixUnaryExpression().Operator == shimast.KindExclamationToken
}

func (flow *programFlow) template(node *shimast.Node, _ *valueCell) {
	for _, span := range node.AsTemplateExpression().TemplateSpans.Nodes {
		flow.convert(span, span.Expression())
	}
}

// convert runs what the conversion of an expression to a text or a number runs.
func (flow *programFlow) convert(site, expression *shimast.Node) {
	flow.convertValue(site, flow.of(expression))
}

// convertValue runs what the conversion of a value to a text or a number runs. A
// list converts its elements.
func (flow *programFlow) convertValue(site *shimast.Node, value *valueCell) {
	if _, isNew := flow.result(site, value, toStringMember); !isNew {
		return
	}

	converted := value
	if flow.given == nil {
		converted = flow.listGroup(flow.groupOf(value)).held.cell
	}

	for _, name := range conversionMembers() {
		flow.runMember(site, converted, name, noArguments(), flow.ignored)
		flow.runStanding(site, value, name, noArguments(), flow.ignored)
	}

	if flow.given == nil {
		return
	}

	flow.each(value, func(held *entity) {
		if flow.convertsElements(held) {
			flow.convertValue(site, flow.member(held, elementsName))
		}
	})
}

// conversionMembers are the members that a conversion of an object runs.
func conversionMembers() []string {
	return []string{toStringMember, valueOfMember, symbolMember("toPrimitive"), symbolMember("toStringTag")}
}

// convertsElements reports whether the conversion of an object converts its elements too. That of
// an element of a page gives its name and asks nothing that it holds.
func (flow *programFlow) convertsElements(held *entity) bool {
	return held.kind == objectEntity && !isClass(held.node) && !flow.isPageObject(held)
}

// handling is a value that a place of the source handles in one way.
type handling struct {
	site  *shimast.Node
	value *valueCell
	way   string
}

// result is the cell of what a place makes of a value in one way, and whether
// it is new.
func (flow *programFlow) result(site *shimast.Node, value *valueCell, way string) (*valueCell, bool) {
	step := handling{site: site, value: value, way: way}
	if cell, found := flow.handled[step]; found {
		return cell, false
	}

	cell := newCell()
	flow.handled[step] = cell

	return cell, true
}

// iterate is what the iteration of a value gives. An iterator of the project
// runs in it.
func (flow *programFlow) iterate(site *shimast.Node, value *valueCell) *valueCell {
	elements, isNew := flow.result(site, value, nextName)
	if !isNew {
		return elements
	}

	if flow.given == nil {
		flow.move(flow.groupElements(flow.groupOf(value)), elements)
	} else {
		flow.each(value, func(held *entity) { flow.elementsOf(held, elements) })
	}

	flow.readElements(site, value, elements)

	for _, name := range iteratorMembers() {
		iterators, _ := flow.result(site, value, name)
		flow.runMember(site, value, name, noArguments(), iterators)
		flow.eachOrGroup(iterators, func(held *entity) { flow.elementsOf(held, elements) })
		flow.runIterator(site, iterators, name, []string{nextName, returnMember}, elements)
	}

	return elements
}

// readElements runs the getters that stand under an index.
func (flow *programFlow) readElements(site *shimast.Node, value, elements *valueCell) {
	if !flow.hasElementGetter {
		return
	}

	flow.each(value, func(held *entity) {
		flow.each(flow.hiddenMember(held, elementsName).getters, func(getter *entity) {
			flow.runHidden(site, getter, flow.only(held), nil, elements)
		})
	})
}

// iteratorMembers are the methods that give an iterator.
func iteratorMembers() []string {
	return []string{symbolMember("iterator"), symbolMember(asyncIteratorName)}
}

// delegate is yield*: it is an iteration, and what throw gives the generator goes to the
// throw of the iterator
// (https://tc39.es/ecma262/multipage/ecmascript-language-functions-and-classes.html#sec-generator-function-definitions)
func (flow *programFlow) delegate(node *shimast.Node, value *valueCell) *valueCell {
	elements := flow.iterate(node, value)

	for _, name := range iteratorMembers() {
		iterators, _ := flow.result(node, value, name)
		flow.runIterator(node, iterators, name, []string{throwMember}, elements)
	}

	return elements
}

// elementsOf adds the elements of an entity.
func (flow *programFlow) elementsOf(held *entity, elements *valueCell) {
	switch held.kind {
	case groupEntity:
		flow.move(flow.groupElements(held), elements)

		return
	case outsideEntity, unknownEntity, packageEntity:
		flow.put(elements, flow.partOf(held, elementsName))
	default:
		if flow.given != nil {
			flow.putKept(held, elementsName, elements)
		}
	}

	flow.move(flow.readable(held, elementsName), elements)
	flow.move(flow.readable(held, anyMember), elements)
}

// runIterator runs methods of iterators, and adds the values that they give to elements. The
// language awaits what an asynchronous iterator gives, and reads done and value of it
// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-operations-on-iterator-objects).
func (flow *programFlow) runIterator(
	site *shimast.Node, iterators *valueCell, kind string, methods []string, elements *valueCell,
) {
	rounds := newCell()

	for _, method := range methods {
		arguments := noArguments()
		if method == throwMember {
			arguments = []*valueCell{flow.grouped(flow.thrown)}
		}

		flow.runMember(site, iterators, method, arguments, rounds)
	}

	if kind == symbolMember(asyncIteratorName) {
		rounds = flow.settle(site, rounds)
	}

	for name, into := range map[string]*valueCell{doneMember: flow.ignored, doneValueMember: elements} {
		use := flow.newUse(site, rounds, into)
		use.name, use.named = name, true

		flow.eachOrGroup(rounds, func(held *entity) { flow.read(held, use) })
	}
}

// dispose runs what leaving the block of a using declaration runs, and awaits what an
// asynchronous disposal gives
// (https://tc39.es/proposal-explicit-resource-management/#sec-dispose).
func (flow *programFlow) dispose(site *shimast.Node, value *valueCell) {
	flow.runDisposal(site, value)

	if kept, isNew := flow.result(site, value, keptByLibrary); isNew {
		flow.gatherKept(value, kept)
		flow.gatherKept(kept, kept)
		flow.runCallbacks(flow.newCall(site, value, flow.ignored), kept, []*valueCell{kept})
		flow.runDisposal(site, kept)
	}
}

// runDisposal runs the methods of the program that dispose of a value.
func (flow *programFlow) runDisposal(site *shimast.Node, value *valueCell) {
	disposed, _ := flow.result(site, value, symbolMember(asyncDisposeName))
	flow.runMember(site, value, symbolMember("dispose"), noArguments(), flow.ignored)
	flow.runMember(site, value, symbolMember(asyncDisposeName), noArguments(), disposed)
	flow.settle(site, disposed)
}

// gatherKept adds what the objects of the library among some values keep: a DisposableStack
// calls it when it is disposed of, and no method of the program stands for that
// (https://tc39.es/proposal-explicit-resource-management/#sec-disposablestack.prototype.defer).
func (flow *programFlow) gatherKept(value, kept *valueCell) {
	flow.each(value, func(held *entity) {
		flow.family(held, map[*entity]bool{}, func(owner *entity) {
			if owner.mixed || owner.kind == libraryEntity {
				flow.membersOf(held, kept)
			}
		})
	})
}

// settle is what awaiting a value gives. The method then of an object of the
// project runs in it.
func (flow *programFlow) settle(site *shimast.Node, value *valueCell) *valueCell {
	settled, isNew := flow.result(site, value, thenMethod)
	if isNew {
		flow.move(value, settled)
		flow.runMember(site, value, thenMethod, []*valueCell{flow.only(flow.resolver(site, settled))}, settled)
	}

	return settled
}

// resolver is a function that settles a Promise at a place with what it gets.
func (flow *programFlow) resolver(site *shimast.Node, settles *valueCell) *entity {
	held, found := flow.resolvers[site]
	if !found {
		held = newEntity(resolverEntity, site)
		held.settles = newCell()
		flow.resolvers[site] = held
	}

	flow.move(held.settles, settles)

	return held
}

func (flow *programFlow) await(node *shimast.Node, into *valueCell) {
	flow.move(flow.settle(node, flow.of(node.Expression())), into)
}

// yield hands a value to the code that reads the generator, and gives what that
// code passes to next.
func (flow *programFlow) yield(node *shimast.Node, into *valueCell) {
	flow.put(into, flow.givenAt(node))

	function := nearestFunction(node)
	if function == nil {
		return
	}

	made := flow.function(function)
	flow.move(flow.member(made.iterator, elementsName), into)

	operand := node.Expression()

	switch {
	case operand == nil:
	case node.AsYieldExpression().AsteriskToken != nil:
		flow.move(flow.delegate(node, flow.of(operand)), made.yields)
	case isAsync(function):
		flow.move(flow.settle(node, flow.of(operand)), made.yields)
	default:
		flow.move(flow.of(operand), made.yields)
	}
}

// jsx is an element: a package creates it and runs the component. The elements
// inside of an element belong to its report.
func (flow *programFlow) jsx(node *shimast.Node, into *valueCell) {
	flow.put(into, flow.foreign(node))

	if !isInsideElement(node) {
		flow.undecideOnce(node, true, "a package creates and renders the element")
	}

	tag := node
	if node.Kind == shimast.KindJsxElement {
		tag = node.AsJsxElement().OpeningElement
	}

	if tag.Kind == shimast.KindJsxFragment {
		return
	}

	component := tag.TagName()
	if component.Kind != shimast.KindPropertyAccessExpression &&
		(component.Kind != shimast.KindIdentifier || shimscanner.IsIntrinsicJsxName(component.Text())) {
		return
	}

	flow.each(flow.of(component), func(target *entity) {
		flow.runHidden(node, target, newCell(), []*valueCell{flow.only(flow.attributes())}, flow.ignored)
	})
}

// isInsideElement reports whether an element is a part of another element, and no
// function stands between them.
func isInsideElement(node *shimast.Node) bool {
	for parent := node.Parent; parent != nil && !isCode(parent); parent = parent.Parent {
		if parent.Kind == shimast.KindJsxElement || parent.Kind == shimast.KindJsxSelfClosingElement ||
			parent.Kind == shimast.KindJsxFragment {
			return true
		}
	}

	return false
}

// visit follows a node and everything in it. Types and declarations of what
// exists elsewhere run nothing.
func (flow *programFlow) visit(node *shimast.Node) {
	if isOnlyDescription(node) {
		return
	}

	switch {
	case isCode(node):
		flow.function(node)
	case isClass(node):
		flow.class(node)
	default:
		flow.statement(node)
	}

	if _, isExpression := flow.kinds[node.Kind]; isExpression && !isSimpleName(node) {
		flow.of(node)
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		flow.visit(child)

		return false
	})
}

// isOnlyDescription reports whether a node is a type, or a declaration of what exists
// elsewhere.
func isOnlyDescription(node *shimast.Node) bool {
	return isTypeNode(node) || node.Kind == shimast.KindInterfaceDeclaration ||
		node.Kind == shimast.KindTypeAliasDeclaration || isStatement(node) && isAmbient(node)
}

func isSimpleName(node *shimast.Node) bool {
	return node.Kind == shimast.KindIdentifier || node.Kind == shimast.KindThisKeyword ||
		node.Kind == shimast.KindSuperKeyword
}

// statement follows a statement or a declaration.
func (flow *programFlow) statement(node *shimast.Node) {
	switch node.Kind {
	case shimast.KindVariableDeclaration:
		flow.variableDeclaration(node)
	case shimast.KindReturnStatement:
		flow.returnStatement(node)
	case shimast.KindThrowStatement:
		flow.move(flow.of(node.Expression()), flow.thrown)
	case shimast.KindCatchClause:
		flow.catchClause(node)
	case shimast.KindForOfStatement:
		flow.forOf(node)
	case shimast.KindForInStatement:
		flow.forIn(node)
	case shimast.KindExportAssignment:
		flow.exportAssignment(node)
	case shimast.KindDecorator:
		flow.decorator(node)
	default:
	}
}

func (flow *programFlow) returnStatement(node *shimast.Node) {
	if function := nearestFunction(node); node.Expression() != nil && function != nil {
		flow.returned(node, function, node.Expression())
	}
}

func (flow *programFlow) catchClause(node *shimast.Node) {
	if caught := node.AsCatchClause().VariableDeclaration; caught != nil {
		flow.bind(caught.Name(), flow.grouped(flow.thrown))
	}
}

func (flow *programFlow) forIn(node *shimast.Node) {
	if target := node.AsForInOrOfStatement().Initializer; target.Kind != shimast.KindVariableDeclarationList {
		flow.assign(target, newCell())
	}
}

func (flow *programFlow) exportAssignment(node *shimast.Node) {
	if symbol := node.Symbol(); symbol != nil {
		flow.move(flow.of(node.Expression()), flow.variable(symbol))
	}
}

func (flow *programFlow) decorator(node *shimast.Node) {
	flow.undecideOnce(node, false, "a decorator is not analysed")
	flow.each(flow.of(node.Expression()), func(target *entity) {
		flow.runHidden(node, target, newCell(), []*valueCell{flow.only(flow.outside)}, flow.ignored)
	})
}

// variableDeclaration gives the initializer to the names. Leaving the block of a
// using declaration runs the method that disposes of the value.
func (flow *programFlow) variableDeclaration(node *shimast.Node) {
	if node.Initializer() == nil {
		return
	}

	value := flow.of(node.Initializer())
	flow.bind(node.Name(), value)

	if node.Parent != nil && node.Parent.Flags&shimast.NodeFlagsUsing != noFlags {
		flow.dispose(node, value)
	}
}

// forOf gives the elements of the iterated value to the variable of the loop.
func (flow *programFlow) forOf(node *shimast.Node) {
	loop := node.AsForInOrOfStatement()

	elements := flow.iterate(node, flow.of(loop.Expression))
	if isForAwait(node) {
		elements = flow.settle(node, elements)
	}

	if loop.Initializer.Kind != shimast.KindVariableDeclarationList {
		flow.assign(loop.Initializer, elements)

		return
	}

	if loop.Initializer.Flags&shimast.NodeFlagsUsing != noFlags {
		flow.dispose(node, elements)
	}

	for _, declaration := range loop.Initializer.AsVariableDeclarationList().Declarations.Nodes {
		flow.bind(declaration.Name(), elements)
	}
}

// returned gives an expression to the result of a function.
func (flow *programFlow) returned(site, function, expression *shimast.Node) {
	made, value := flow.function(function), flow.of(expression)
	if isAsync(function) {
		value = flow.settle(site, value)
	}

	if isGenerator(function) {
		flow.move(value, made.yields)
	} else {
		flow.move(value, made.result)
	}
}

// function is what a function of the project gets and gives. The first use
// connects its parameters with the names that they declare.
func (flow *programFlow) function(node *shimast.Node) *functionCells {
	if made, found := flow.functions[node]; found {
		return made
	}

	made := &functionCells{
		held: newEntity(functionEntity, node), this: newCell(), passed: newCell(), parameters: nil,
		result: newCell(), yields: newCell(), iterator: newEntity(objectEntity, node),
	}
	flow.functions[node] = made
	flow.move(made.yields, flow.member(made.iterator, elementsName))
	flow.put(made.passed, flow.givenAt(node))

	for _, parameter := range node.Parameters() {
		flow.parameter(made, parameter)
	}

	if body := node.Body(); body.Kind != shimast.KindBlock {
		flow.returned(body, node, body)
	}

	return made
}

// parameter connects a parameter of a function with the names that it declares. Other code gives
// it a value too, and with a parameter named this the object of the call.
func (flow *programFlow) parameter(made *functionCells, parameter *shimast.Node) {
	cell := flow.singleValue(flow.givenAt(parameter))
	made.parameters = append(made.parameters, cell)
	flow.put(made.passed, flow.givenAt(parameter))

	if isThisParameter(parameter) {
		flow.move(cell, made.this)
	}

	value := newCell()
	if parameter.AsParameterDeclaration().DotDotDotToken != nil {
		flow.put(value, flow.listOf(parameter, made.passed))
	} else {
		flow.move(cell, value)
	}

	if parameter.Initializer() != nil {
		flow.move(flow.of(parameter.Initializer()), value)
	}

	flow.bind(parameter.Name(), value)
}

// leadingThisParameters is how many parameters named this stand before the first one that
// gets an argument.
func leadingThisParameters(function *shimast.Node) int {
	if parameters := function.Parameters(); len(parameters) > settings.EmptyLength &&
		isThisParameter(parameters[settings.FirstElement]) {
		return singleParameter
	}

	return settings.EmptyLength
}
