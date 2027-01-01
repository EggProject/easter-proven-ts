package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A loop can also go along the nodes of a page: it takes the children of a node away one after
// the other, or it walks from a node to its parents or to its siblings. The nodes of a page are a
// tree, and a tree has no cycle and an end: to put a node into itself or below itself is an error
// (https://dom.spec.whatwg.org/#concept-tree, https://dom.spec.whatwg.org/#concept-node-ensure-pre-insertion-validity).
// So such a loop ends as long as the page does not change against it, which any code can do. The
// proof looks whether every round takes something away or goes on, and the emitted code measures it:
// the number of the children falls in every round, or the loop has no more rounds than there were
// nodes on its way.

// pageLoopKind says how the emitted code measures a loop along the nodes of a page.
type pageLoopKind int

const (
	// emptiesNode is a loop from which every round takes a child of a node.
	emptiesNode pageLoopKind = iota
	// followsLink is a walk that reads the same member of each node, such as parentElement.
	followsLink
	// walksNodes is every other walk from one node to another one.
	walksNodes
)

// pageLoop is a loop along the nodes of a page.
type pageLoop struct {
	// part is the part of the condition that asks whether there is a further node: it is evaluated
	// in every round.
	part *shimast.Node
	// held is the node whose children a loop takes, or the variable that holds the node of a walk.
	held *shimast.Node
	// member is the list of the children that get fewer, or the member that a walk follows.
	member string
	kind   pageLoopKind
}

// endsOnPage reports whether a loop goes along the nodes of a page, and notes its check.
func (analyzer *Analyzer) endsOnPage(loop *shimast.Node) bool {
	condition := goesOnWhile(loop)
	if condition == nil {
		return false
	}

	for _, part := range conjunctsOf(condition) {
		if analyzer.changesPageLength(loop, part) {
			return true
		}

		if found, isKnown := analyzer.pageLoopOf(loop, part); isKnown {
			analyzer.guards.pageLoops[loop] = found

			return true
		}
	}

	return false
}

// pageLoopOf finds how a loop goes on along the nodes of a page by a part of its condition.
func (analyzer *Analyzer) pageLoopOf(loop, part *shimast.Node) (pageLoop, bool) {
	asked := askedForValue(part)
	if isPlainAssignment(asked) {
		asked = skipOuter(asked.AsBinaryExpression().Right)
	}

	if analyzer.stepsWalker(asked) {
		return pageLoop{kind: walksNodes, part: part, held: asked, member: ""}, true
	}

	if children := analyzer.childrenAsked(asked); children.parent != nil {
		found := pageLoop{kind: emptiesNode, part: part, held: children.parent, member: children.list}

		return found, analyzer.inEveryRound(loop, analyzer.takesNodeOf(children.parent))
	}

	variable := analyzer.variableOf(asked)
	if variable == nil || !analyzer.holdsNode(asked) {
		return pageLoop{kind: walksNodes, part: nil, held: nil, member: ""}, false
	}

	return analyzer.pageWalkOf(loop, part, asked, variable)
}

// askedForValue is the expression of which a condition asks whether it has a value: node in node,
// node !== null and node instanceof Element.
func askedForValue(condition *shimast.Node) *shimast.Node {
	condition = skipOuter(condition)
	if condition.Kind != shimast.KindBinaryExpression {
		return condition
	}

	comparison := condition.AsBinaryExpression()

	switch comparison.OperatorToken.Kind {
	case shimast.KindInstanceOfKeyword:
		return skipOuter(comparison.Left)
	case shimast.KindExclamationEqualsToken, shimast.KindExclamationEqualsEqualsToken:
		if isMissingValue(comparison.Right) {
			return skipOuter(comparison.Left)
		}

		if isMissingValue(comparison.Left) {
			return skipOuter(comparison.Right)
		}
	default:
	}

	return condition
}

// isMissingValue reports whether an expression is null or undefined.
func isMissingValue(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	return expression.Kind == shimast.KindNullKeyword ||
		expression.Kind == shimast.KindIdentifier && expression.Text() == undefinedText
}

// holdsNode reports whether every value of an expression is a node of a page.
func (analyzer *Analyzer) holdsNode(expression *shimast.Node) bool {
	members := presentMembers(analyzer.checker.GetTypeAtLocation(expression))

	return len(members) > settings.EmptyLength && all(members, func(member *shimchecker.Type) bool {
		return member.Symbol() != nil && len(member.Symbol().Declarations()) > settings.EmptyLength &&
			all(member.Symbol().Declarations(), isOfPage) &&
			analyzer.checker.GetPropertyOfType(member, "parentNode") != nil
	})
}

// stepsWalker reports whether an expression calls a method with which an object of the platform
// goes to its next node, such as nextNode of a TreeWalker
// (https://dom.spec.whatwg.org/#interface-treewalker).
func (analyzer *Analyzer) stepsWalker(expression *shimast.Node) bool {
	if expression.Kind != shimast.KindCallExpression {
		return false
	}

	callee := skipOuter(expression.Expression())
	name := accessedName(callee)

	return name != nil && slices.Contains([]string{"iterateNext", "nextNode", "previousNode"}, name.Text()) &&
		analyzer.belongsToPage(callee.Expression())
}

// askedChildren are the children of a node in one of its lists.
type askedChildren struct {
	parent *shimast.Node
	list   string
}

// childrenAsked are the children of which an expression reads the first or the last one. Without them
// there is no parent.
func (analyzer *Analyzer) childrenAsked(expression *shimast.Node) askedChildren {
	name := "hasChildNodes"
	access := expression

	if expression.Kind == shimast.KindCallExpression {
		access = skipOuter(expression.Expression())
	} else if accessed := accessedName(expression); accessed != nil {
		name = accessed.Text()
	}

	children, isKnown := map[string]string{
		"firstChild": childNodesList, "lastChild": childNodesList, "hasChildNodes": childNodesList,
		"firstElementChild": childrenList, "lastElementChild": childrenList,
	}[name]

	if !isKnown || access.Kind != shimast.KindPropertyAccessExpression || access.Name().Text() != name ||
		!analyzer.belongsToPage(access.Expression()) || !isRepeatablePath(access.Expression()) {
		return askedChildren{parent: nil, list: ""}
	}

	return askedChildren{parent: access.Expression(), list: children}
}

// isRepeatablePath reports whether an expression is a variable or this, or a member of one: it can be
// read again.
func isRepeatablePath(expression *shimast.Node) bool {
	expression = skipOuter(expression)
	for expression.Kind == shimast.KindPropertyAccessExpression &&
		expression.Flags&shimast.NodeFlagsOptionalChain == noFlags {
		expression = skipOuter(expression.Expression())
	}

	return expression.Kind == shimast.KindIdentifier || expression.Kind == shimast.KindThisKeyword
}

// takesNodeOf reports for a node of the code whether it can take a child of a node of the page away:
// it removes one, puts it somewhere else, or gives it to a function of the program. The emitted code
// checks that the number of the children falls, so nothing rests on this answer: it only finds a loop
// that takes nothing before it runs.
func (analyzer *Analyzer) takesNodeOf(held *shimast.Node) func(node *shimast.Node) bool {
	return func(node *shimast.Node) bool {
		node = chainOf(node)

		if written, isWritten := analyzer.writtenMember(node); isWritten {
			return slices.Contains([]string{markupMember, "innerText", lengthProperty, "textContent"}, written)
		}

		return node.Kind == shimast.KindCallExpression && analyzer.takesByCall(node, held)
	}
}

// isInsertion reports whether a function puts nodes among the children of its object.
func isInsertion(name string) bool {
	return slices.Contains([]string{appendMethod, appendingChild, insertingBefore, "prepend"}, name)
}

// takesByCall is takesNodeOf for a call.
func (analyzer *Analyzer) takesByCall(call, held *shimast.Node) bool {
	callee := skipOuter(call.Expression())
	name := accessedName(callee)
	hasArguments := len(call.Arguments()) > settings.EmptyLength

	if name == nil || !analyzer.belongsToPage(callee.Expression()) {
		return hasArguments && !analyzer.callsPlatform(call)
	}

	putsBack := isInsertion(name.Text()) &&
		analyzer.isSamePath(callee.Expression(), held)

	return slices.Contains(emptyingMethods(), name.Text()) ||
		slices.Contains(puttingMethods(), name.Text()) && hasArguments && !putsBack
}

// chainOf is the call of an optional chain for the expression in front of its ?., and every other
// node itself. A child that is missing cannot be taken, and the emitted check finds such a round.
func chainOf(node *shimast.Node) *shimast.Node {
	if mayNotRun(node) || node.Parent == nil || !mayNotRun(node.Parent) || !goesOnBehind(node.Parent, node) {
		return node
	}

	chain := node.Parent
	for chain.Parent != nil && mayNotRun(chain.Parent) && goesOnBehind(chain.Parent, chain) {
		chain = chain.Parent
	}

	return chain
}

// goesOnBehind reports whether an optional chain goes on behind a part of it.
func goesOnBehind(chain, part *shimast.Node) bool {
	return (isMemberAccess(chain) || chain.Kind == shimast.KindCallExpression) && chain.Expression() == part
}

// writtenMember is the name of the member of a page that an assignment writes.
func (analyzer *Analyzer) writtenMember(node *shimast.Node) (string, bool) {
	var target *shimast.Node

	switch {
	case isPlainAssignment(node):
		target = skipOuter(node.AsBinaryExpression().Left)
	case lowersByOne(node):
		target = skipOuter(assignedOperand(node))
	default:
		return "", false
	}

	name := accessedName(target)
	if name == nil || !analyzer.belongsToPage(target.Expression()) {
		return "", false
	}

	return name.Text(), true
}

// lowersByOne reports whether an expression is -- on some value.
func lowersByOne(node *shimast.Node) bool {
	return node.Kind == shimast.KindPostfixUnaryExpression &&
		node.AsPostfixUnaryExpression().Operator == shimast.KindMinusMinusToken ||
		node.Kind == shimast.KindPrefixUnaryExpression &&
			node.AsPrefixUnaryExpression().Operator == shimast.KindMinusMinusToken
}

// assignedOperand is the operand of ++, -- and of every other operator with one side.
func assignedOperand(node *shimast.Node) *shimast.Node {
	if node.Kind == shimast.KindPostfixUnaryExpression {
		return node.AsPostfixUnaryExpression().Operand
	}

	return node.AsPrefixUnaryExpression().Operand
}

// emptyingMethods are the functions that take something out of a page or of a storage.
func emptyingMethods() []string {
	return []string{
		clearMethod, "deleteCaption", "deleteCell", "deleteRow", "deleteTFoot", "deleteTHead", "extractContents",
		removeMethod, removingChild, "removeItem", "replaceChildren",
	}
}

// puttingMethods are the functions that put a node into a page: one that is there already moves.
func puttingMethods() []string {
	return []string{
		"adoptNode",
		"after",
		appendMethod,
		appendingChild,
		"before",
		"insertAdjacentElement",
		"insertBefore",
		"insertNode",
		"moveBefore",
		"prepend",
	}
}

// pageWalkOf is pageLoopOf for a variable that gets another node in every round.
func (analyzer *Analyzer) pageWalkOf(
	loop, part, name *shimast.Node, variable *shimast.Symbol,
) (pageLoop, bool) {
	var members []string

	followed := &pageLoop{kind: walksNodes, part: part, held: name, member: ""}
	goesOn := func(node *shimast.Node) bool {
		if !isPlainAssignment(node) || analyzer.variableOf(node.AsBinaryExpression().Left) != variable {
			return false
		}

		given := analyzer.behindConstant(skipOuter(node.AsBinaryExpression().Right))
		if children := analyzer.childrenAsked(given); children.parent != nil &&
			!analyzer.startsWith(children.parent, variable) {
			followed.kind, followed.held, followed.member = emptiesNode, children.parent, children.list

			return analyzer.inEveryRound(loop, analyzer.takesNodeOf(children.parent))
		}

		members = append(members, analyzer.linkFrom(given, variable))

		return holdsNode(given, analyzer.readsNode)
	}

	if !analyzer.inEveryRound(loop, goesOn) {
		return *followed, false
	}

	slices.Sort(members)

	return *followed, followed.goesAlong(slices.Compact(members))
}

// goesAlong reports whether a walk is one that a rule follows, and notes the link of a walk that always
// reads the same one.
func (loop *pageLoop) goesAlong(members []string) bool {
	if loop.kind == emptiesNode {
		return len(members) == settings.EmptyLength
	}

	if len(members) == singleMember && members[settings.FirstElement] != "" {
		loop.kind, loop.member = followsLink, members[settings.FirstElement]
	}

	return true
}

// startsWith reports whether a path starts with a variable.
func (analyzer *Analyzer) startsWith(path *shimast.Node, variable *shimast.Symbol) bool {
	path = skipOuter(path)
	for path.Kind == shimast.KindPropertyAccessExpression {
		path = skipOuter(path.Expression())
	}

	return analyzer.variableOf(path) == variable
}

// linkFrom is the member of the node in a variable that an expression reads, when it leads always
// into one direction of the tree, or "".
func (analyzer *Analyzer) linkFrom(given *shimast.Node, variable *shimast.Symbol) string {
	name := accessedName(given)
	if name == nil || given.Kind != shimast.KindPropertyAccessExpression ||
		analyzer.variableOf(given.Expression()) != variable || !slices.Contains(nodeLinks(), name.Text()) {
		return ""
	}

	return name.Text()
}

// nodeLinks are the members of a node that hold another one
// (https://dom.spec.whatwg.org/#interface-node).
func nodeLinks() []string {
	return []string{
		"firstChild", "firstElementChild", "lastChild", "lastElementChild", "nextElementSibling", "nextSibling",
		"offsetParent", "parentElement", "parentNode", "previousElementSibling", "previousSibling",
	}
}

// readsNode reports whether an expression reads a node of a page from another object of it.
func (analyzer *Analyzer) readsNode(expression *shimast.Node) bool {
	if analyzer.stepsWalker(expression) {
		return true
	}

	name := accessedName(expression)

	return name != nil && analyzer.belongsToPage(expression.Expression()) &&
		slices.Contains(append(nodeLinks(), "assignedSlot", "closest", "host"), name.Text())
}

// changesPageLength reports whether a part of the condition of a loop compares the length of a
// collection of a page, or of a storage, and every round makes it shorter, or longer up to the other
// side. The emitted code checks that the length moves in every round.
func (analyzer *Analyzer) changesPageLength(loop, part *shimast.Node) bool {
	length, direction := lengthCompared(part)
	if length == nil || !analyzer.isPageLength(length) || !isRepeatablePath(length) {
		return false
	}

	moves := analyzer.takesNodeOf(parentOfCollection(length.Expression()))
	if direction == risesAlways {
		moves = analyzer.putsNode
	} else if analyzer.pageGrowthIn(loop, length.Expression()) != nil {
		return false
	}

	if !analyzer.inEveryRound(loop, moves) {
		return false
	}

	if analyzer.guards.reads[loop] == nil {
		analyzer.guards.reads[loop] = map[*shimast.Node]limitGuard{}
	}

	analyzer.guards.reads[loop][length] = direction

	return true
}

// parentOfCollection is the object whose member a collection is, such as node of node.children, or
// the collection itself.
func parentOfCollection(collection *shimast.Node) *shimast.Node {
	collection = skipOuter(collection)
	if collection.Kind != shimast.KindPropertyAccessExpression {
		return collection
	}

	return collection.Expression()
}

// lengthCompared is the length that a condition compares, and how it has to move so that the
// condition is false in the end, or nil.
func lengthCompared(condition *shimast.Node) (*shimast.Node, limitGuard) {
	if sides := lessThan(condition); sides.larger != nil {
		return lengthBetween(skipOuter(sides.smaller), skipOuter(sides.larger))
	}

	condition = skipOuter(condition)
	if condition.Kind == shimast.KindBinaryExpression {
		condition = differentFromZero(condition.AsBinaryExpression())
	}

	if condition == nil || !accessedNameIs(condition, lengthProperty) {
		return nil, staysSame
	}

	return condition, fallsAlways
}

// lengthBetween is lengthCompared for a condition that asks whether one value is less than another one.
func lengthBetween(smaller, larger *shimast.Node) (*shimast.Node, limitGuard) {
	switch {
	case accessedNameIs(larger, lengthProperty):
		return larger, fallsAlways
	case accessedNameIs(smaller, lengthProperty):
		return smaller, risesAlways
	default:
		return nil, staysSame
	}
}

// differentFromZero is what a comparison asks to be another number than 0, or nil.
func differentFromZero(comparison *shimast.BinaryExpression) *shimast.Node {
	isDifferent := comparison.OperatorToken.Kind == shimast.KindExclamationEqualsEqualsToken ||
		comparison.OperatorToken.Kind == shimast.KindExclamationEqualsToken
	if !isDifferent || !isWrittenZero(skipOuter(comparison.Right)) {
		return nil
	}

	return skipOuter(comparison.Left)
}

// putsNode reports whether a node of the code can put something into a page.
func (analyzer *Analyzer) putsNode(node *shimast.Node) bool {
	if node.Kind != shimast.KindCallExpression {
		return false
	}

	callee := skipOuter(node.Expression())
	name := accessedName(callee)

	if name == nil || !analyzer.belongsToPage(callee.Expression()) {
		return len(node.Arguments()) > settings.EmptyLength && !analyzer.callsPlatform(node)
	}

	return slices.Contains(puttingMethods(), name.Text()) || slices.Contains([]string{
		addMethod, "insertAdjacentHTML", "insertCell", "insertRow", "setItem",
	}, name.Text())
}

// guardPageLoop writes the check of a loop along the nodes of a page into its condition.
func (analyzer *Analyzer) guardPageLoop(edits *fileEdits, loop *shimast.Node, found pageLoop) {
	state := edits.stateName()
	place := analyzer.guardedName(edits, found.held)
	text := nodeText(edits.file, found.held)
	before := settings.OpenParenthesis + state + assignment + edits.prefix

	if found.kind == emptiesNode {
		edits.checksLimits = true
		edits.wrapLoop(loop, state+anyAnnotation+assignment+strconv.Itoa(longestArray+nextElement))
		edits.wrap(found.part, before+limitHelper+settings.OpenParenthesis+text+memberSeparator+found.member+
			memberSeparator+lengthProperty+argumentSeparator+state+argumentSeparator+strconv.Itoa(int(fallsAlways))+
			argumentSeparator+place+argumentSeparator, settings.CloseParenthesis)

		return
	}

	edits.checksWalks = true
	held := text

	if found.kind == walksNodes {
		held = missingValue
	}

	edits.wrapLoop(loop, state+anyAnnotation)
	edits.wrap(found.part, before+walkHelper+settings.OpenParenthesis+held+argumentSeparator+
		javaScriptString(found.member)+argumentSeparator+state+argumentSeparator+place+argumentSeparator,
		settings.CloseParenthesis)
}

// walkSource is the helper that counts the rounds of a walk down. Before the first round it counts
// the nodes on the way, or takes the largest number that a walk may have.
func (edits *fileEdits) walkSource() string {
	largest := strconv.Itoa(settings.StructureSizeLimit)

	return functionKeyword + edits.prefix + walkHelper + "(held: any, member: string, left: any, " + violationPlace +
		"): number { if (left !== " + edits.missing() + ") { return left > 0 ? left - 1 : " + edits.stops() + "} " +
		"if (held === " + edits.missing() + ") { return " + largest + "; } " +
		"let size = 0; for (let node = held; node !== null && node !== " + edits.missing() +
		"; node = node[member]) { size++; if (size > " + largest + ") { " + edits.stops() + "} } return size; } "
}
