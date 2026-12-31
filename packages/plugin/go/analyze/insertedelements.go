package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// cloningMethod copies a node (https://dom.spec.whatwg.org/#dom-node-clonenode).
const cloningMethod = "cloneNode"

// foundElements are the own elements that some expressions can be.
type foundElements struct {
	// names are the names of the elements that are made there, and classes their classes.
	names   []string
	classes []*shimast.Node
	// isAny says that each element of the page can be one of them.
	isAny bool
	// isCopy says that they are copies of a template, and isText that they come from a text of which
	// the program calculates a part.
	isCopy, isText bool
	// isHeld says that they are elements which the program made earlier: only when it moves the nodes
	// of the page somewhere can an own element stand inside of them that has not run there.
	isHeld bool
}

// elementSearch follows expressions back to the places that make their values.
type elementSearch struct {
	flow *programFlow
	site *shimast.Node
	// class is the class of this, or nil when it can be each one.
	class *shimast.Node
	found *foundElements
	seen  map[*shimast.Node]bool
}

func (flow *programFlow) newElementSearch(site, class *shimast.Node) *elementSearch {
	return &elementSearch{
		flow: flow, site: site, class: class, seen: map[*shimast.Node]bool{},
		found: &foundElements{names: nil, classes: nil, isAny: false, isCopy: false, isText: false, isHeld: false},
	}
}

// elementsIn are the own elements that the nodes of some expressions can be.
func (flow *programFlow) elementsIn(site, this *shimast.Node, nodes ...*shimast.Node) *foundElements {
	search := flow.newElementSearch(site, this)
	for _, node := range nodes {
		search.nodeOrList(node)
	}

	return search.found
}

func (search *elementSearch) nodeOrList(node *shimast.Node) {
	if isSpread(node) {
		search.list(node.Expression())
	} else {
		search.node(node)
	}
}

// node follows an expression that gives a node of a page, or a text.
func (search *elementSearch) node(expression *shimast.Node) {
	expression = skipOuter(expression)
	if search.seen[expression] || search.hasNoElements(expression) {
		return
	}

	search.seen[expression] = true

	if choices := choicesOf(expression); choices != nil {
		search.eachOf(choices, search.node)

		return
	}

	switch expression.Kind {
	case shimast.KindNewExpression:
		search.made(expression)
	case shimast.KindThisKeyword:
		search.this(expression)
	case shimast.KindIdentifier, shimast.KindPropertyAccessExpression:
		search.variable(expression, search.node)
	case shimast.KindCallExpression:
		search.call(expression)
	default:
		search.found.isAny = true
	}
}

// hasNoElements reports whether an expression gives a text, or a node that never holds an element.
func (search *elementSearch) hasNoElements(expression *shimast.Node) bool {
	analyzer := search.flow.graph.analyzer
	members := presentMembers(analyzer.checker.GetTypeAtLocation(expression))

	return all(members, func(member *shimchecker.Type) bool {
		return isPrimitiveType(member) || member.Symbol() != nil && isPlatformSymbol(member.Symbol()) &&
			slices.Contains(listedNames("Attr Comment ProcessingInstruction Text"), member.Symbol().Name())
	})
}

// this is the element whose code runs, or one of a class that extends its class. What stands in it
// moves with it.
func (search *elementSearch) this(expression *shimast.Node) {
	function := functionOfThis(expression)
	if function != nil && !isClass(function) {
		function = function.Parent
	}

	if expression.Parent == search.site || function == nil || !isClass(function) {
		search.found.isAny = true

		return
	}

	if search.class != nil {
		search.found.classes = append(search.found.classes, search.class)

		return
	}

	search.found.classes = append(search.found.classes, search.flow.withDescendants([]*shimast.Node{function})...)
}

// made is a new expression. The constructors of the platform make empty nodes.
func (search *elementSearch) made(expression *shimast.Node) {
	class := skipOuter(expression.Expression())

	for _, declaration := range search.flow.declarationsOf(class) {
		if base := declaredBase(declaration); base != nil && isClass(base) {
			search.found.classes = append(search.found.classes, base)
		} else if !isPlatformFile(sourceFileOf(declaration)) {
			search.found.isAny = true
		}
	}

	if len(search.flow.declarationsOf(class)) == settings.EmptyLength {
		search.found.isAny = true
	}
}

// variable follows what a variable, or a field of a class, gets anywhere.
func (search *elementSearch) variable(expression *shimast.Node, follow func(value *shimast.Node)) {
	analyzer := search.flow.graph.analyzer

	symbol := analyzer.checker.GetSymbolAtLocation(expression)
	if expression.Kind == shimast.KindPropertyAccessExpression {
		symbol = analyzer.checker.GetSymbolAtLocation(expression.Name())
	}

	symbol = analyzer.withoutAlias(symbol)
	if symbol == nil || symbol.ValueDeclaration() == nil || symbol.ValueDeclaration().Name() == nil ||
		symbol.ValueDeclaration().Name().Kind == shimast.KindObjectBindingPattern ||
		symbol.ValueDeclaration().Name().Kind == shimast.KindArrayBindingPattern {
		search.found.isAny = true

		return
	}

	switch declaration := symbol.ValueDeclaration(); declaration.Kind {
	case shimast.KindParameter:
		search.parameter(symbol, follow)
	case shimast.KindVariableDeclaration, shimast.KindPropertyDeclaration:
		search.values(symbol, follow)
	default:
		search.found.isAny = true
	}
}

// values follows the values that a variable gets.
func (search *elementSearch) values(symbol *shimast.Symbol, follow func(value *shimast.Node)) {
	declaration := symbol.ValueDeclaration()

	places, isKnown := search.flow.graph.analyzer.placesNaming(symbol)
	if !isKnown || isAmbient(declaration) {
		search.found.isAny = true

		return
	}

	search.first(declaration, follow)

	places = placesOfMember(usesAmong(places))
	for _, place := range places {
		search.written(place, follow)
	}

	insertions := len(slices.DeleteFunc(places, func(place *shimast.Node) bool { return !isArgument(place) }))
	search.found.isHeld = search.found.isHeld || insertions > singleArgument ||
		enclosingFunction(declaration) != enclosingFunction(search.site)
}

// placesOfMember are the places of a name, for a member the whole access.
func placesOfMember(places []*shimast.Node) []*shimast.Node {
	for index, place := range places {
		if isMemberAccess(place.Parent) && place.Parent.Name() == place {
			places[index] = place.Parent
		}
	}

	return places
}

// first follows the value that a declaration gives a variable, in a loop each element of its list.
func (search *elementSearch) first(declaration *shimast.Node, follow func(value *shimast.Node)) {
	loop := declaration.Parent.Parent

	switch {
	case declaration.Initializer() != nil:
		follow(declaration.Initializer())
	case loop.Kind == shimast.KindForOfStatement:
		search.list(loop.Expression())
	case loop.Kind == shimast.KindForInStatement:
		search.found.isAny = true
	default:
	}
}

// written follows what a place writes to the variable that it names.
func (search *elementSearch) written(place *shimast.Node, follow func(value *shimast.Node)) {
	value, isWritten := writtenValue(place)
	if value != nil {
		follow(value)
	} else if isWritten {
		search.found.isAny = true
	}
}

// isArgument reports whether a call gets an expression as an argument.
func isArgument(expression *shimast.Node) bool {
	outer := withOuter(expression)

	return outer.Parent != nil && isCallKind(outer.Parent.Kind) && slices.Contains(argumentsOf(outer.Parent), outer)
}

// eachOf follows several expressions in the same way.
func (*elementSearch) eachOf(nodes []*shimast.Node, follow func(node *shimast.Node)) {
	for _, node := range nodes {
		follow(node)
	}
}

// parameter follows the arguments of the calls in the program. What another program gives is an
// element that the page has already.
func (search *elementSearch) parameter(symbol *shimast.Symbol, follow func(value *shimast.Node)) {
	search.found.isHeld = true

	isFollowed := search.flow.givenTo(symbol, func(given *shimast.Node) bool {
		follow(given)

		return true
	})
	search.found.isAny = search.found.isAny || !isFollowed
}

// givenTo tells of each argument that the calls of the program give a parameter. It is false when some
// are not known.
func (flow *programFlow) givenTo(symbol *shimast.Symbol, watch func(given *shimast.Node) bool) bool {
	parameter := symbol.ValueDeclaration()
	function := parameter.Parent

	return !isPatternOrRest(parameter) && isCode(function) && !mentionsArguments(function) &&
		!flow.graph.analyzer.assignsParameter(parameter) &&
		(parameter.Initializer() == nil || watch(parameter.Initializer())) &&
		flow.graph.analyzer.isOnlyCalled(function, func(call *shimast.Node) bool {
			given := argumentGiven(call, symbol)

			return !slices.ContainsFunc(call.Arguments(), isSpread) && (given == nil || watch(given))
		})
}

// call follows what a call gives.
func (search *elementSearch) call(call *shimast.Node) {
	callee := skipOuter(call.Expression())
	if function := search.ownFunction(call); function != nil {
		search.eachOf(resultsIn(function), search.node)

		return
	}

	name := accessedName(callee)
	if name == nil || !search.flow.graph.analyzer.belongsToPlatform(callee.Expression()) {
		search.found.isAny = true

		return
	}

	switch arguments := call.Arguments(); name.Text() {
	case "attachShadow", "createComment", "createDocumentFragment", "createTextNode":
	case "createElement", "createElementNS":
		search.named(arguments, name.Text())
	case appendingChild, insertingBefore, removingChild, "replaceChild":
		search.eachOf(arguments, search.nodeOrList)
	case cloningMethod:
		search.copied(callee.Expression())
	case "importNode":
		search.eachOf(arguments[:min(len(arguments), singleArgument)], search.copied)
	default:
		search.found.isAny = true
	}
}

// ownFunction is the function of the program that a call always runs, and whose results are its values.
func (search *elementSearch) ownFunction(call *shimast.Node) *shimast.Node {
	analyzer := search.flow.graph.analyzer
	callee := skipOuter(call.Expression())

	if search.class != nil && callee.Kind == shimast.KindPropertyAccessExpression &&
		callee.Expression().Kind == shimast.KindThisKeyword {
		return analyzer.methodOfClass(search.class, callee.Name().Text())
	}

	function := analyzer.calledFunction(call, callee)
	if function == nil {
		function = analyzer.ownMethod(callee)
	}

	if function == nil || function.Body() == nil || leavesStack(function) {
		return nil
	}

	return function
}

// named follows the name of a new element.
func (search *elementSearch) named(arguments []*shimast.Node, function string) {
	position := settings.FirstArgument
	if strings.HasSuffix(function, "NS") {
		position = settings.SecondArgument
	}

	if position >= len(arguments) || slices.ContainsFunc(arguments, isSpread) ||
		!search.flow.isNoneOf(arguments[position], func(name string) bool {
			search.addName(name)

			return false
		}, map[*shimast.Node]bool{}) && !search.hasTextType(arguments[position]) {
		search.found.isAny = true
	}
}

// hasTextType takes the names of an element from the type of an argument, such as "li" | "my-own".
func (search *elementSearch) hasTextType(argument *shimast.Node) bool {
	return all(presentMembers(search.flow.graph.analyzer.checker.GetTypeAtLocation(argument)),
		func(member *shimchecker.Type) bool {
			if member.Flags()&shimchecker.TypeFlagsStringLiteral == noFlags {
				return false
			}

			if name, isText := member.AsLiteralType().Value().(string); isText {
				search.addName(name)
			}

			return true
		})
}

// addName adds a name, when it can be the one of an own element: it has a hyphen
// (https://html.spec.whatwg.org/multipage/custom-elements.html#valid-custom-element-name).
func (search *elementSearch) addName(name string) {
	if name = strings.ToLower(name); strings.Contains(name, nameHyphen) && !slices.Contains(search.found.names, name) {
		search.found.names = append(search.found.names, name)
	}
}

// copied follows the object of a copy: the content of a template, whose elements are none of the page,
// or an element of the page with everything in it.
func (search *elementSearch) copied(object *shimast.Node) {
	if search.isTemplatePart(object) {
		search.found.isCopy = true
	} else {
		search.found.isAny = true
	}
}

// isTemplatePart reports whether an expression reads the content of a template, or a node in it.
func (search *elementSearch) isTemplatePart(object *shimast.Node) bool {
	analyzer := search.flow.graph.analyzer

	for {
		object = analyzer.behindConstant(skipOuter(object))

		switch {
		case accessedNameIs(object, "content"):
			current := analyzer.checker.GetTypeAtLocation(object.Expression())

			return all(presentMembers(current), func(member *shimchecker.Type) bool {
				return member.Symbol() != nil && isPlatformSymbol(member.Symbol()) &&
					member.Symbol().Name() == "HTMLTemplateElement"
			})
		case object.Kind == shimast.KindCallExpression || isMemberAccess(object):
			object = object.Expression()
		default:
			return false
		}
	}
}

// list follows an expression that gives a list of nodes.
func (search *elementSearch) list(expression *shimast.Node) {
	expression = skipOuter(expression)
	if search.seen[expression] {
		return
	}

	search.seen[expression] = true

	switch expression.Kind {
	case shimast.KindArrayLiteralExpression:
		for _, element := range expression.AsArrayLiteralExpression().Elements.Nodes {
			search.nodeOrList(element)
		}
	case shimast.KindIdentifier:
		search.variable(expression, search.list)
		search.additions(expression)
	case shimast.KindCallExpression:
		search.listOfCall(expression)
	default:
		search.found.isAny = true
	}
}

// additions follows what is put into a list that a variable holds. Every use that is no known one can
// put something in.
func (search *elementSearch) additions(list *shimast.Node) {
	analyzer := search.flow.graph.analyzer

	places, isKnown := analyzer.placesNaming(analyzer.variableOf(list))
	search.found.isAny = search.found.isAny || !isKnown

	for _, place := range usesAmong(places) {
		if use := withOuter(place).Parent; accessedNameIs(use, pushMethod) && callOf(use) != nil {
			search.eachOf(callOf(use).Arguments(), search.nodeOrList)
		} else {
			search.found.isAny = search.found.isAny || !onlyReadsList(use) && !isWriteTarget(place)
		}
	}
}

// onlyReadsList reports whether a use of a list puts nothing into it.
func onlyReadsList(use *shimast.Node) bool {
	return isSpread(use) || use.Kind == shimast.KindForOfStatement ||
		accessedNameIs(use, lengthProperty) && !isWriteTarget(use) ||
		callOf(use) != nil && (accessedNameIs(use, mapMethod) || accessedNameIs(use, forEachMethod) ||
			accessedNameIs(use, joinMethod))
}

// listOfCall follows a call that gives a list: the results of a callback, or those of a function.
func (search *elementSearch) listOfCall(call *shimast.Node) {
	if function := search.ownFunction(call); function != nil {
		search.eachOf(resultsIn(function), search.list)

		return
	}

	callback := search.flow.callbackOf(call)
	if callback == nil {
		search.found.isAny = true

		return
	}

	for _, result := range resultsIn(callback) {
		search.node(result)
	}
}

// callbackOf is the function that makes the elements of the list which map or Array.from gives, or nil.
func (flow *programFlow) callbackOf(call *shimast.Node) *shimast.Node {
	analyzer := flow.graph.analyzer

	position, isKnown := map[string]int{
		"Array.map": settings.FirstArgument, "ReadonlyArray.map": settings.FirstArgument,
		"ArrayConstructor.from": settings.SecondArgument,
	}[analyzer.platformFunction(call)]
	if !isKnown || position >= len(call.Arguments()) {
		return nil
	}

	callback := skipOuter(call.Arguments()[position])
	if !isFunctionExpression(callback) {
		callback = analyzer.functionOfSymbol(analyzer.variableOf(callback))
	}

	if callback == nil || callback.Body() == nil || leavesStack(callback) {
		return nil
	}

	return callback
}

// platformFunction is the name of the function of the platform that a call names, or "".
func (analyzer *Analyzer) platformFunction(call *shimast.Node) string {
	declaration := analyzer.declarationOfCall(call)
	if declaration == nil || !isPlatformFile(sourceFileOf(declaration)) {
		return ""
	}

	return libraryName(declaration)
}
