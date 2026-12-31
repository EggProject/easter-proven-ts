package analyze

import (
	"slices"
	"strings"
	"unicode"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// elementsOfMarkup are the own elements whose names stand in the markup of some texts.
func (flow *programFlow) elementsOfMarkup(this *shimast.Node, texts []*shimast.Node) *foundElements {
	search := flow.newElementSearch(nil, this)
	for _, text := range texts {
		search.markup(text)
	}

	return search.found
}

// markup follows an expression that gives a text. What a text from outside holds is no code of the
// program.
func (search *elementSearch) markup(text *shimast.Node) {
	text = skipOuter(text)
	if search.seen[text] {
		return
	}

	search.seen[text] = true

	if isSum(text) || text.Kind == shimast.KindTemplateExpression || isTextLiteral(text) {
		search.tags(joinedText(text))
		search.gaps(text)

		return
	}

	switch choices := choicesOf(text); {
	case choices != nil:
		search.eachOf(choices, search.markup)
	case text.Kind == shimast.KindCallExpression:
		search.markupOfCall(text)
	default:
		search.kept(text)
	}
}

// canHoldText reports whether an expression can give a text that is not written in its type.
func (search *elementSearch) canHoldText(expression *shimast.Node) bool {
	return !all(presentMembers(search.flow.graph.analyzer.checker.GetTypeAtLocation(expression)),
		func(member *shimchecker.Type) bool {
			return isPrimitiveType(member) && member.Flags()&(shimchecker.TypeFlagsString|
				shimchecker.TypeFlagsStringLiteral|shimchecker.TypeFlagsTemplateLiteral) == noFlags
		})
}

// tags adds the names of the own elements in a markup. A name that a calculated part ends, or that goes
// on in the next text, can be each.
func (search *elementSearch) tags(markup string) {
	for _, part := range strings.Split(markup, tagStart)[singleMember:] {
		if part != "" && !beginsName(part) {
			continue
		}

		end := strings.IndexAny(part, " \t\n\f\r/>")
		if end < settings.FirstElement || strings.Contains(part[:end], textGap) {
			search.found.isAny = true
		} else {
			search.addName(part[:end])
		}
	}
}

// beginsName reports whether a text behind < begins with a letter, or with a calculated part.
func beginsName(text string) bool {
	return strings.HasPrefix(text, textGap) || unicode.IsLetter(rune(text[settings.FirstElement]))
}

// tagStart begins a tag in a markup.
const tagStart = "<"

// gaps follows the calculated parts of a sum or of a template.
func (search *elementSearch) gaps(text *shimast.Node) {
	switch {
	case isSum(text):
		search.markup(text.AsBinaryExpression().Left)
		search.markup(text.AsBinaryExpression().Right)
	case text.Kind == shimast.KindTemplateExpression:
		for _, span := range text.AsTemplateExpression().TemplateSpans.Nodes {
			search.markup(span.Expression())
		}
	default:
	}
}

// kept follows a text in a variable, in a member, or from any other expression. One that the platform
// keeps comes from outside, except for the markup of an element, which has the elements in it.
func (search *elementSearch) kept(text *shimast.Node) {
	analyzer := search.flow.graph.analyzer

	if !search.canHoldText(text) {
		return
	}

	if text.Kind != shimast.KindIdentifier && text.Kind != shimast.KindPropertyAccessExpression {
		search.found.isText = true

		return
	}

	if text.Kind == shimast.KindPropertyAccessExpression && analyzer.belongsToPlatform(text.Expression()) &&
		skipOuter(text.Expression()).Kind != shimast.KindThisKeyword {
		search.found.isAny = search.found.isAny || strings.HasSuffix(text.Name().Text(), "HTML")

		return
	}

	inner := search.flow.newElementSearch(text, search.class)
	inner.seen = search.seen
	inner.variable(text, search.markup)

	if inner.found.isAny {
		search.outside(text)
	}
}

// outside is a text of which not every value is known. The parameter of a callback gets a part of what
// its call reads.
func (search *elementSearch) outside(text *shimast.Node) {
	symbol := search.flow.graph.analyzer.variableOf(text)
	if symbol == nil || symbol.ValueDeclaration() == nil || symbol.ValueDeclaration().Kind != shimast.KindParameter {
		search.found.isText = true

		return
	}

	call := withOuter(symbol.ValueDeclaration().Parent).Parent
	if call != nil && call.Kind == shimast.KindCallExpression && search.flow.callbackOf(call) != nil {
		search.read(call)
	} else {
		search.found.isText = true
	}
}

// read follows what a method reads: its object and its arguments.
func (search *elementSearch) read(call *shimast.Node) {
	if callee := skipOuter(call.Expression()); isMemberAccess(callee) {
		search.markup(callee.Expression())
	}

	for _, argument := range call.Arguments() {
		if !isFunctionExpression(skipOuter(argument)) {
			search.markup(argument)
		}
	}
}

// markupOfCall follows the text that a call gives.
func (search *elementSearch) markupOfCall(call *shimast.Node) {
	flow := search.flow

	if function := search.ownFunction(call); function != nil {
		search.eachOf(resultsIn(function), search.markup)

		return
	}

	name := flow.graph.analyzer.platformFunction(call)
	callback := flow.callbackOf(call)

	switch {
	case name == "":
		search.found.isText = true
	case strings.HasSuffix(name, ".getHTML"):
		search.found.isAny = true
	case callback != nil:
		search.eachOf(resultsIn(callback), search.markup)
	default:
		search.read(call)
	}
}

// keptMarkup says what becomes of a markup of the program.
type keptMarkup uint8

const (
	// makesElements is a markup that only makes elements of the page, where the search sees it.
	makesElements keptMarkup = iota
	// fillsTemplate is a markup that can go into a template too, whose copies have its elements.
	fillsTemplate
	// goesAnywhere is every other one: each text that is calculated can hold it.
	goesAnywhere
)

// elementsKept are the elements whose names stand in the markup of the program that goes at least as
// far as given.
func (flow *programFlow) elementsKept(least keptMarkup) *foundElements {
	search := flow.newElementSearch(nil, nil)

	var visit func(node *shimast.Node) bool

	visit = func(node *shimast.Node) bool {
		if isWholeText(node) && strings.Contains(joinedText(node), tagStart) &&
			flow.usedAs(node, map[*shimast.Node]bool{}) >= least {
			search.tags(joinedText(node))
		}

		return node.ForEachChild(visit)
	}

	for _, file := range flow.graph.analyzer.followedFiles() {
		file.AsNode().ForEachChild(visit)
	}

	return search.found
}

// isWholeText reports whether a node is a text of the program that is no part of a sum.
func isWholeText(node *shimast.Node) bool {
	return isWrittenText(node) || node.Kind == shimast.KindTemplateExpression || isSum(node) && !isPartOfSum(node)
}

// usedAs follows a text to the places that read it.
func (flow *programFlow) usedAs(text *shimast.Node, seen map[*shimast.Node]bool) keptMarkup {
	text = withOuter(text)
	if seen[text] {
		return makesElements
	}

	seen[text] = true
	use := text.Parent

	switch {
	case use.Kind == shimast.KindTemplateSpan:
		return flow.usedAs(use.Parent, seen)
	case isSum(use), use.Kind == shimast.KindArrayLiteralExpression, choicesOf(use) != nil:
		return flow.usedAs(use, seen)
	case use.Kind == shimast.KindBinaryExpression:
		return flow.writtenAs(use.AsBinaryExpression())
	case use.Kind == shimast.KindVariableDeclaration && use.Initializer() == text:
		return flow.namedAs(use, seen)
	case isResult(text, use):
		return flow.returnedAs(enclosingFunction(text), seen)
	default:
		return flow.givenAs(text, use, seen)
	}
}

// isResult reports whether an expression is what the function around it gives.
func isResult(expression, use *shimast.Node) bool {
	return use.Kind == shimast.KindReturnStatement || shimast.IsFunctionLike(use) && use.Body() == expression
}

// givenAs is usedAs for a text that is the object or an argument of a call.
func (flow *programFlow) givenAs(text, use *shimast.Node, seen map[*shimast.Node]bool) keptMarkup {
	if accessedNameIs(use, joinMethod) {
		if call := callOf(use); call != nil {
			return flow.usedAs(call, seen)
		}
	}

	if use.Kind != shimast.KindCallExpression || !slices.Contains(use.Arguments(), text) {
		return goesAnywhere
	}

	switch flow.reacting[listedName(flow.graph.analyzer.platformFunction(use))] {
	case putsMarkup, replacesMarkup:
		return flow.filledAs(skipOuter(use.Expression()).Expression())
	default:
		return goesAnywhere
	}
}

// writtenAs is usedAs for the right side of an operator.
func (flow *programFlow) writtenAs(expression *shimast.BinaryExpression) keptMarkup {
	target := skipOuter(expression.Left)
	if isAssignmentOperator(expression.OperatorToken.Kind) && isMemberAccess(target) &&
		(accessedNameIs(target, markupMember) || accessedNameIs(target, "outerHTML")) {
		return flow.filledAs(target.Expression())
	}

	return goesAnywhere
}

// filledAs says whether an element that gets a markup can be a template.
func (flow *programFlow) filledAs(element *shimast.Node) keptMarkup {
	canBeTemplate := listedNames("Element HTMLElement HTMLTemplateElement")
	element = skipOuter(element)

	if element.Kind != shimast.KindThisKeyword && !accessedNameIs(element, "body") && slices.ContainsFunc(
		presentMembers(flow.graph.analyzer.checker.GetTypeAtLocation(element)), func(member *shimchecker.Type) bool {
			return member.Symbol() == nil || !isPlatformSymbol(member.Symbol()) ||
				slices.Contains(canBeTemplate, member.Symbol().Name())
		}) {
		return fillsTemplate
	}

	return makesElements
}

// namedAs is usedAs for the value of a variable.
func (flow *programFlow) namedAs(declaration *shimast.Node, seen map[*shimast.Node]bool) keptMarkup {
	places, isKnown := flow.graph.analyzer.placesNaming(declaration.Symbol())
	if !isKnown || declaration.Name().Kind != shimast.KindIdentifier {
		return goesAnywhere
	}

	furthest := makesElements
	for _, place := range usesAmong(places) {
		furthest = max(furthest, flow.usedAs(place, seen))
	}

	return furthest
}

// returnedAs is usedAs for what a function gives.
func (flow *programFlow) returnedAs(function *shimast.Node, seen map[*shimast.Node]bool) keptMarkup {
	// The call of a method that another class has too names the method of that class.
	if function == nil || !isCode(function) || leavesStack(function) ||
		isClass(function.Parent) && !isPrivateMember(function) {
		return goesAnywhere
	}

	call := withOuter(function).Parent
	if call.Kind == shimast.KindCallExpression && flow.callbackOf(call) == function {
		return flow.usedAs(call, seen)
	}

	furthest := makesElements

	isKnown := flow.graph.analyzer.isOnlyCalled(function, func(call *shimast.Node) bool {
		furthest = max(furthest, flow.usedAs(call, seen))

		return true
	})
	if !isKnown {
		return goesAnywhere
	}

	return furthest
}
