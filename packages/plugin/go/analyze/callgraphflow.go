package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// programFlow finds for every place of the program the functions, the classes and
// the objects that it can hold: an inclusion-based points-to analysis without the
// order of the statements. It reads no type to exclude a value, so an assertion
// or any cannot hide one. Numbers, texts and booleans are no entities.
type programFlow struct {
	graph       *callGraph
	expressions map[*shimast.Node]*valueCell
	variables   map[*shimast.Symbol]*valueCell
	functions   map[*shimast.Node]*functionCells
	classes     map[*shimast.Node]*classFlow
	// subclasses are the classes whose heritage names a class of the project.
	subclasses map[*shimast.Node][]*shimast.Node
	// made are the objects that the library makes in a call, by the call.
	made  map[*shimast.Node]*entity
	moves map[cellMove]bool
	// kinds are the ways in which the expressions of each kind of syntax flow.
	kinds   map[shimast.Kind]func(node *shimast.Node, into *valueCell)
	unknown *entity
	outside *entity
	// anyLibrary stands for each value of the library where only its kind counts.
	anyLibrary *entity
	// runners are the codes of places that another code runs than the one around
	// them: the base of a class without a constructor runs in its construction.
	runners map[*shimast.Node]*shimast.Node
	library map[*shimast.Node]*entity
	// global is the object that globalThis names, nil until a file names it.
	global *entity
	// thrown is what a throw statement of the project throws.
	thrown *valueCell
	// ignored takes what a call gives that nothing reads, and stays empty: the text of
	// a conversion, for example.
	ignored *valueCell
	// handled are the results of what a place makes of a value.
	handled   map[handling]*valueCell
	resolvers map[*shimast.Node]*entity
	// hidden are the members that the language and the library read of an entity.
	hidden    map[hiddenName]*hiddenMember
	ending    map[string]endingFunction
	bounds    map[*entity]*entity
	callbacks map[*shimast.Node]*callbackRuns
	// given follows where the values from outside come from. It is nil for the calls: they
	// only ask whether a value comes from there.
	given *givenValues
	// groups let the places that read one big set share it.
	groups *valueGroups
	// patterns are the objects that the patterns of declarations take apart.
	patterns map[*shimast.Node]*valueCell
	// plain are the types of which no value has a method of the project, or can have one.
	plain map[*shimchecker.Type]bool
	// waiting are the cells with watchers that do not know all entities.
	waiting []*valueCell
	calls   []*callFlow
	// trees are the calls of functions of the library that read whole trees.
	trees []*shimast.Node
	// ownLists says that a class of the project extends a list of the library.
	ownLists bool
	// reloads says that the project can change the cache of require.
	reloads bool
}

// functionCells is what a function gets and gives.
type functionCells struct {
	held *entity
	// this holds the receivers, passed every argument of every call.
	this   *valueCell
	passed *valueCell
	result *valueCell
	yields *valueCell
	// iterator is the generator object that a call of a generator gives.
	iterator   *entity
	parameters []*valueCell
}

// classFlow is a class: the value of its name, its instances and its base.
type classFlow struct {
	held     *entity
	instance *entity
	base     *valueCell
	// self and statics are what this holds in its members: the instances and the
	// class, and those of every class that extends it.
	self    *valueCell
	statics *valueCell
	// passed are the arguments that a class without a constructor passes on.
	passed *valueCell
}

func (analyzer *Analyzer) newValueFlow(graph *callGraph, files []*shimast.SourceFile) *programFlow {
	flow := &programFlow{
		graph:       graph,
		expressions: map[*shimast.Node]*valueCell{},
		variables:   map[*shimast.Symbol]*valueCell{},
		functions:   map[*shimast.Node]*functionCells{},
		classes:     map[*shimast.Node]*classFlow{},
		subclasses:  map[*shimast.Node][]*shimast.Node{},
		made:        map[*shimast.Node]*entity{},
		moves:       map[cellMove]bool{},
		waiting:     nil,
		calls:       nil,
		patterns:    map[*shimast.Node]*valueCell{},
		kinds:       nil,
		unknown:     newEntity(unknownEntity, nil),
		outside:     newEntity(outsideEntity, nil),
		anyLibrary:  newEntity(libraryEntity, nil),
		library:     map[*shimast.Node]*entity{},
		global:      nil,
		thrown:      newCell(),
		ignored:     newCell(),
		handled:     map[handling]*valueCell{},
		resolvers:   map[*shimast.Node]*entity{},
		hidden:      map[hiddenName]*hiddenMember{},
		ending:      endingFunctions(),
		bounds:      map[*entity]*entity{},
		callbacks:   map[*shimast.Node]*callbackRuns{},
		given:       nil,
		groups:      newValueGroups(),
		ownLists:    false,
		reloads:     false,
		trees:       nil,
		runners:     map[*shimast.Node]*shimast.Node{},
		plain:       map[*shimchecker.Type]bool{},
	}
	flow.put(flow.thrown, flow.outside)
	flow.ownLists = analyzer.hasOwnLists(files)
	flow.kinds = flow.expressionKinds()

	return flow
}

// follow reads the files, spreads the values, and tells the graph of every call
// whose target or whose end is not known.
func (flow *programFlow) follow(files []*shimast.SourceFile) {
	for _, file := range files {
		flow.findSubclasses(file.AsNode())
	}

	for _, file := range files {
		flow.visit(file.AsNode())
	}

	flow.spread()
	flow.readAgain()

	for _, call := range flow.calls {
		flow.decide(call)
		flow.noteCall(call)
	}
}

// expressionKinds are the kinds of expressions that the flow follows. Any other
// kind gives an unknown value.
func (flow *programFlow) expressionKinds() map[shimast.Kind]func(node *shimast.Node, into *valueCell) {
	inner := func(node *shimast.Node, into *valueCell) { flow.move(flow.of(node.Expression()), into) }
	nothing := func(*shimast.Node, *valueCell) {}
	function := func(node *shimast.Node, into *valueCell) { flow.put(into, flow.function(node).held) }
	class := func(node *shimast.Node, into *valueCell) { flow.put(into, flow.class(node).held) }

	return map[shimast.Kind]func(node *shimast.Node, into *valueCell){
		shimast.KindIdentifier:                    flow.identifier,
		shimast.KindThisKeyword:                   flow.thisValue,
		shimast.KindSuperKeyword:                  flow.superValue,
		shimast.KindFunctionExpression:            function,
		shimast.KindArrowFunction:                 function,
		shimast.KindClassExpression:               class,
		shimast.KindObjectLiteralExpression:       flow.objectLiteral,
		shimast.KindArrayLiteralExpression:        flow.arrayLiteral,
		shimast.KindPropertyAccessExpression:      flow.access,
		shimast.KindElementAccessExpression:       flow.access,
		shimast.KindCallExpression:                flow.callExpression,
		shimast.KindNewExpression:                 flow.callExpression,
		shimast.KindTaggedTemplateExpression:      flow.taggedTemplate,
		shimast.KindParenthesizedExpression:       inner,
		shimast.KindAsExpression:                  inner,
		shimast.KindTypeAssertionExpression:       inner,
		shimast.KindNonNullExpression:             inner,
		shimast.KindSatisfiesExpression:           inner,
		shimast.KindExpressionWithTypeArguments:   inner,
		shimast.KindConditionalExpression:         flow.conditional,
		shimast.KindBinaryExpression:              flow.binary,
		shimast.KindAwaitExpression:               flow.await,
		shimast.KindYieldExpression:               flow.yield,
		shimast.KindTemplateExpression:            flow.template,
		shimast.KindPrefixUnaryExpression:         flow.unary,
		shimast.KindPostfixUnaryExpression:        flow.unary,
		shimast.KindJsxElement:                    flow.jsx,
		shimast.KindJsxSelfClosingElement:         flow.jsx,
		shimast.KindJsxFragment:                   flow.jsx,
		shimast.KindMetaProperty:                  nothing,
		shimast.KindStringLiteral:                 nothing,
		shimast.KindNumericLiteral:                nothing,
		shimast.KindBigIntLiteral:                 nothing,
		shimast.KindNoSubstitutionTemplateLiteral: nothing,
		shimast.KindRegularExpressionLiteral:      flow.pattern,
		shimast.KindTrueKeyword:                   nothing,
		shimast.KindFalseKeyword:                  nothing,
		shimast.KindNullKeyword:                   nothing,
		shimast.KindTypeOfExpression:              nothing,
		shimast.KindVoidExpression:                nothing,
		shimast.KindDeleteExpression:              nothing,
		shimast.KindOmittedExpression:             nothing,
	}
}

// of is what an expression can hold.
func (flow *programFlow) of(node *shimast.Node) *valueCell {
	if cell, found := flow.expressions[node]; found {
		return cell
	}

	cell, all := newCell(), newCell()
	flow.expressions[node] = cell

	flow.eachOrGroup(all, func(held *entity) {
		switch {
		case held.kind == groupEntity:
			flow.put(cell, flow.without(held, flow.exclusionsOf(node)))
		case !flow.isExcluded(node, held):
			flow.put(cell, held)
		default:
		}
	})

	if follow, found := flow.kinds[node.Kind]; found {
		follow(node, all)
	} else {
		flow.put(all, flow.unknown)
	}

	return cell
}

// pattern is the object of a regular expression, to which the program can give an exec or a
// lastIndex of its own.
func (flow *programFlow) pattern(node *shimast.Node, into *valueCell) {
	flow.put(into, flow.madeBy(node))
}

// identifier is a use of a variable, a function, a class or an import.
func (flow *programFlow) identifier(node *shimast.Node, into *valueCell) {
	checker := flow.graph.analyzer.checker

	symbol := checker.GetSymbolAtLocation(node)
	if symbol == nil {
		if node.Text() != undefinedName {
			flow.put(into, flow.unknown)
		}

		return
	}

	if node.Text() == argumentsName && len(symbol.Declarations()) == settings.EmptyLength {
		flow.put(into, flow.listOf(node, flow.function(nearestFunction(node)).passed))

		return
	}

	if node.Text() == globalObject && len(symbol.Declarations()) == settings.EmptyLength {
		flow.put(into, flow.globalValue(node))

		return
	}

	flow.symbolValue(node, checker.SkipAlias(symbol), into)
}

// globalValue is the object that holds Math, Set and everything else that every module
// can name. One entity stands for it at each place that names globalThis.
func (flow *programFlow) globalValue(node *shimast.Node) *entity {
	if flow.global == nil {
		flow.global = newEntity(libraryEntity, node)
	}

	return flow.global
}

// addsGlobal reports whether a write to the global object gives it a member that the
// library does not have, such as a cache of the program: it replaces nothing.
func (flow *programFlow) addsGlobal(held *entity, use *memberUse) bool {
	if held != flow.global || !use.named {
		return false
	}

	checker := flow.graph.analyzer.checker
	member := checker.GetPropertyOfType(checker.GetTypeAtLocation(held.node), use.name)

	return member == nil || !slices.ContainsFunc(member.Declarations(), func(declaration *shimast.Node) bool {
		return isPlatformFile(sourceFileOf(declaration))
	})
}

// undefinedName, argumentsName and globalObject are identifiers that no declaration of the
// project makes.
const (
	undefinedName = "undefined"
	globalObject  = "globalThis"
)

// listOf is an object whose elements are what a cell holds, one for each node.
func (flow *programFlow) listOf(node *shimast.Node, elements *valueCell) *entity {
	list, found := flow.made[node]
	if !found {
		list = newEntity(objectEntity, node)
		flow.made[node] = list
	}

	flow.move(elements, flow.member(list, elementsName))

	return list
}

// symbolValue is the value of a name: what was written to the variable, and the
// declarations of the name.
func (flow *programFlow) symbolValue(node *shimast.Node, symbol *shimast.Symbol, into *valueCell) {
	flow.moveDeclared(node, flow.variable(symbol), into)

	for _, declaration := range symbol.Declarations() {
		switch {
		case isPlatformFile(sourceFileOf(declaration)):
			flow.libraryValue(node, declaration, into)
		case flow.isForeign(declaration):
			if !flow.graph.analyzer.isPrimitive(node) {
				flow.put(into, flow.foreign(declaration))
			}
		default:
			flow.declaredValue(declaration, into)
		}
	}
}

// moveDeclared is move, but a value of a package that the place declares as a
// number, a text or a boolean is no entity.
func (flow *programFlow) moveDeclared(node *shimast.Node, from, into *valueCell) {
	flow.eachOrGroup(from, func(held *entity) {
		switch {
		case held.kind == groupEntity && flow.graph.analyzer.isPrimitive(node):
			filter := groupFilter{outside: false, library: false, packages: true, functions: false, methods: false}
			flow.put(into, flow.without(held, filter))
		case held.kind != packageEntity || !flow.graph.analyzer.isPrimitive(node):
			flow.put(into, held)
		default:
		}
	})
}

// declaredValue is the value that a declaration of the project itself gives.
func (flow *programFlow) declaredValue(declaration *shimast.Node, into *valueCell) {
	switch {
	case isCode(declaration) && declaration.Kind != shimast.KindConstructor:
		flow.put(into, flow.function(declaration).held)
	case isClass(declaration):
		flow.put(into, flow.class(declaration).held)
	default:
	}
}

// variable is what a variable, a parameter or an exported name holds.
func (flow *programFlow) variable(symbol *shimast.Symbol) *valueCell {
	if cell, found := flow.variables[symbol]; found {
		return cell
	}

	cell := newCell()
	flow.variables[symbol] = cell

	return cell
}

// libraryValue is a function of the library that is used as a value, such as
// values.map(String), or an object of the library, such as Math.
func (flow *programFlow) libraryValue(node, declaration *shimast.Node, into *valueCell) {
	used := flow.graph.analyzer.checker.GetTypeAtLocation(node)
	if used == nil {
		return
	}

	called := flow.calledDeclarations(used)
	for _, function := range called {
		flow.put(into, flow.libraryFunction(function))
	}

	if len(called) == settings.EmptyLength && used.Flags()&shimchecker.TypeFlagsObject != noFlags {
		flow.put(into, flow.libraryFunction(declaration))
	}
}

// calledDeclarations are the declarations that a call of a value of a type, or its
// construction, runs.
func (flow *programFlow) calledDeclarations(used *shimchecker.Type) []*shimast.Node {
	checker := flow.graph.analyzer.checker

	var declarations []*shimast.Node

	for _, signature := range slices.Concat(
		shimchecker.Checker_getSignaturesOfType(checker, used, shimchecker.SignatureKindCall),
		shimchecker.Checker_getSignaturesOfType(checker, used, shimchecker.SignatureKindConstruct),
	) {
		if signature.Declaration() != nil {
			declarations = append(declarations, signature.Declaration())
		}
	}

	return declarations
}

// libraryFunction is the entity of a function or an object that a declaration of
// the library describes.
func (flow *programFlow) libraryFunction(declaration *shimast.Node) *entity {
	held, found := flow.library[declaration]
	if !found {
		held = newEntity(libraryEntity, declaration)
		flow.library[declaration] = held
	}

	return held
}

// foreign is a value that a package, or a declaration without a body, gives.
func (flow *programFlow) foreign(declaration *shimast.Node) *entity {
	held, found := flow.library[declaration]
	if !found {
		held = newEntity(packageEntity, declaration)
		flow.library[declaration] = held
	}

	return held
}

// memberName is the name of a member, or false when it is not known. An array
// index is the same member for every index.
func (flow *programFlow) memberName(name *shimast.Node) (string, bool) {
	switch name.Kind {
	case shimast.KindIdentifier, shimast.KindPrivateIdentifier:
		return name.Text(), true
	case shimast.KindComputedPropertyName:
		return flow.keyName(name.Expression())
	default:
		return flow.keyName(name)
	}
}

// keyName is the name of a member that an expression gives, or false.
func (flow *programFlow) keyName(key *shimast.Node) (string, bool) {
	key = skipOuter(key)

	switch key.Kind {
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral, shimast.KindNumericLiteral:
		if isNumber(key.Text()) {
			return elementsName, true
		}

		return key.Text(), true
	case shimast.KindPropertyAccessExpression:
		if object := key.Expression(); object.Kind == shimast.KindIdentifier && object.Text() == symbolTypeName &&
			flow.graph.analyzer.isGlobalLibrary(object) {
			return symbolMember(key.Name().Text()), true
		}
	default:
	}

	return "", false
}

func isNumber(text string) bool {
	_, parseError := strconv.ParseFloat(text, settings.DoubleBits)

	return parseError == nil
}

// symbolTypeName is the global object with the well-known symbols.
const symbolTypeName = "Symbol"

// symbolPrefix begins the name of every member with a well-known symbol.
const symbolPrefix = "[" + symbolTypeName + "."

// symbolMember is the name of a member with a well-known symbol.
func symbolMember(name string) string { return symbolPrefix + name + "]" }

// nearestFunction is the function whose this, arguments and return a node uses,
// or nil at the top level.
func nearestFunction(node *shimast.Node) *shimast.Node {
	for parent := node.Parent; parent != nil; parent = parent.Parent {
		if isCode(parent) {
			return parent
		}
	}

	return nil
}
