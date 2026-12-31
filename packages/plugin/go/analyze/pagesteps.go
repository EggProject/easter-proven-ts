package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// nodeStep says how a value comes from the node in a parameter.
type nodeStep struct {
	// root is the parameter, or nil for a value that comes from an earlier one of the same variable.
	root *shimast.Node
	// members are the members of the nodes on the way.
	members []string
	// isLower says that the way goes on by at least one node, and canBeMissing that it can also come to
	// undefined or null without one.
	isLower, canBeMissing bool
}

// through is the step that goes on with a member.
func (step *nodeStep) through(member string, isLower bool) *nodeStep {
	if step == nil {
		return nil
	}

	return &nodeStep{
		root: step.root, members: withNames(step.members, member), isLower: step.isLower || isLower,
		canBeMissing: step.canBeMissing,
	}
}

// or is the step to one of two values.
func (step *nodeStep) or(other *nodeStep) *nodeStep {
	if step == nil || other == nil || step.root != nil && other.root != nil && step.root != other.root {
		return nil
	}

	root := step.root
	if root == nil {
		root = other.root
	}

	return &nodeStep{
		root: root, members: withNames(step.members, other.members...), isLower: step.isLower && other.isLower,
		canBeMissing: step.canBeMissing || other.canBeMissing,
	}
}

// pageStep looks for the parameter of a code from whose node an expression comes. What it does not
// know gives nil.
type pageStep struct {
	found *structures
	from  *shimast.Node
	// followed are the variables whose values the search looks for now.
	followed []*shimast.Symbol
}

// node is the step to the node that an expression gives.
func (search *pageStep) node(expression *shimast.Node) *nodeStep {
	expression = skipOuter(expression)

	if isMissingValue(expression) {
		return nothingThere()
	}

	switch expression.Kind {
	case shimast.KindIdentifier:
		return search.variable(search.found.analyzer.valueSymbol(expression))
	case shimast.KindConditionalExpression:
		choice := expression.AsConditionalExpression()

		return search.node(choice.WhenTrue).or(search.node(choice.WhenFalse))
	case shimast.KindBinaryExpression:
		return search.operation(expression.AsBinaryExpression())
	case shimast.KindElementAccessExpression:
		return search.element(expression)
	case shimast.KindPropertyAccessExpression:
		return search.member(expression, nodesBelow+settings.Space+hiddenNodes+settings.Space+nodesAbove+
			settings.Space+hostAbove+settings.Space+nodesBehind+settings.Space+nodesInFront)
	case shimast.KindCallExpression:
		return search.call(expression)
	default:
		return nil
	}
}

// element is the step to an element of a list at a place.
func (search *pageStep) element(access *shimast.Node) *nodeStep {
	if !search.found.analyzer.readsElement(access) {
		return nil
	}

	return search.list(access.Expression())
}

// nothingThere is the step to undefined or null, where a walk ends unless it was there before.
func nothingThere() *nodeStep {
	return &nodeStep{root: nil, members: nil, isLower: true, canBeMissing: true}
}

// operation is the step to what an operator gives. The value behind ?? and || stands in for a missing one,
// so null adds nothing there.
func (search *pageStep) operation(operation *shimast.BinaryExpression) *nodeStep {
	switch operation.OperatorToken.Kind {
	case shimast.KindBarBarToken, shimast.KindQuestionQuestionToken:
		if search.found.hasNoParts(operation.Right) {
			return search.node(operation.Left)
		}

		return search.node(operation.Left).or(search.node(operation.Right))
	case shimast.KindEqualsToken:
		return search.node(operation.Right)
	default:
		return nil
	}
}

// member is the step to a member of a node with one of some names. Without a node a member behind ?. is
// undefined.
func (search *pageStep) member(access *shimast.Node, names string) *nodeStep {
	analyzer := search.found.analyzer
	object, name := access.Expression(), access.Name().Text()

	if !slices.Contains(listedNames(names), name) || !analyzer.holdsNode(object) ||
		len(analyzer.accessorsNamed(name, readAccess, nil)) > settings.EmptyLength {
		return nil
	}

	step := search.node(object)
	if step != nil && access.Flags&shimast.NodeFlagsOptionalChain != noFlags {
		step.canBeMissing = true
	}

	// The search of closest begins with the node itself.
	return step.through(name, name != closestMethod)
}

// call is the step to the node that a call gives.
func (search *pageStep) call(call *shimast.Node) *nodeStep {
	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindPropertyAccessExpression {
		return nil
	}

	if slices.Contains(append(partsOfLists(), "item"), callee.Name().Text()) {
		return search.list(callee.Expression())
	}

	return search.member(callee, "closest querySelector")
}

// list is the step to each element of a list, or of a collection of the page.
func (search *pageStep) list(list *shimast.Node) *nodeStep {
	list = search.found.analyzer.behindConstant(skipOuter(list))

	switch list.Kind {
	case shimast.KindArrayLiteralExpression:
		return search.written(list.Elements())
	case shimast.KindPropertyAccessExpression:
		return search.member(list, collectionsBelow)
	case shimast.KindCallExpression:
		return search.listOfCall(list)
	default:
		return nil
	}
}

// written is the step to each element of a list in the code.
func (search *pageStep) written(elements []*shimast.Node) *nodeStep {
	step := &nodeStep{root: nil, members: nil, isLower: true, canBeMissing: false}

	for _, element := range elements {
		if isSpread(element) {
			step = step.or(search.list(element.Expression()))
		} else {
			step = step.or(search.node(element))
		}
	}

	return step
}

// listOfCall is the step to each element of the list that a call gives.
func (search *pageStep) listOfCall(call *shimast.Node) *nodeStep {
	callee, arguments := skipOuter(call.Expression()), call.Arguments()
	if callee.Kind != shimast.KindPropertyAccessExpression {
		return nil
	}

	object, name := callee.Expression(), callee.Name().Text()

	switch {
	case search.found.isLibraryObject(object, arrayTypeName) && name == fromMethod && len(arguments) == singleArgument:
		return search.list(arguments[settings.FirstArgument])
	case search.found.isPlainArray(object) &&
		slices.Contains(append(listsOfParts(), sortMethod, reverseMethod), name),
		search.found.analyzer.belongsToPage(object) && name == valuesMethod:
		return search.list(object)
	default:
		return search.member(callee, collectionsBelow)
	}
}

// variable is the step to each value that a variable of the code gets. A value that comes from an earlier
// one of the variable goes on from there, so it is lower when every other one is.
func (search *pageStep) variable(symbol *shimast.Symbol) *nodeStep {
	if symbol == nil || len(symbol.Declarations()) != singleDeclaration || symbol.ValueDeclaration() == nil {
		return nil
	}

	if slices.Contains(search.followed, symbol) {
		return &nodeStep{root: nil, members: nil, isLower: true, canBeMissing: false}
	}

	outer := search.followed
	search.followed = append(slices.Clone(outer), symbol)

	defer func() { search.followed = outer }()

	places, isKnown := search.found.analyzer.placesNaming(symbol)
	if !isKnown {
		return nil
	}

	step := search.first(symbol.ValueDeclaration())

	for _, place := range usesAmong(places) {
		if value, isWritten := writtenValue(place); isWritten {
			step = step.or(search.given(place, value))
		}
	}

	return step
}

// given is the step to the value that a place writes into its variable.
func (search *pageStep) given(place, value *shimast.Node) *nodeStep {
	if value == nil || !search.isOwn(place) {
		return nil
	}

	return search.node(value)
}

// isOwn reports whether the code runs a place itself, so that its variables are those of the same call.
func (search *pageStep) isOwn(place *shimast.Node) bool {
	return search.found.analyzer.recursion.graph.runner(place) == search.from
}

// first is the step to the value that a declaration gives its variable.
func (search *pageStep) first(declaration *shimast.Node) *nodeStep {
	if declaration.Kind == shimast.KindParameter {
		return search.parameter(declaration)
	}

	if declaration.Kind != shimast.KindVariableDeclaration || declaration.Name().Kind != shimast.KindIdentifier ||
		!search.isOwn(declaration) {
		return nil
	}

	loop := declaration.Parent.Parent

	switch {
	case declaration.Initializer() != nil:
		return search.node(declaration.Initializer())
	case loop.Kind == shimast.KindForOfStatement:
		return search.list(loop.Expression())
	case loop.Kind == shimast.KindForInStatement:
		return nil
	default:
		return nothingThere()
	}
}

// parameter is the step to a parameter of the code itself, or of a callback that runs as a part of it.
func (search *pageStep) parameter(parameter *shimast.Node) *nodeStep {
	function := parameter.Parent
	if !isPlainParameter(parameter) {
		return nil
	}

	if slices.Contains(parametersOf(search.from), parameter) {
		return &nodeStep{root: parameter, members: nil, isLower: false, canBeMissing: false}
	}

	given := search.found.pageCallback(withOuter(function).Parent)
	if given == nil || skipOuter(given.callback) != function || !search.isOwn(function.Body()) ||
		slices.Index(parametersOf(function), parameter) != given.position {
		return nil
	}

	return search.list(given.list)
}
