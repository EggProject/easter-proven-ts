package analyze

import (
	"slices"
	"strconv"
	"strings"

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
	// readings are how many places have read a variable (readVariable).
	readings  map[*shimast.Symbol]int
	functions map[*shimast.Node]*functionCells
	classes   map[*shimast.Node]*classFlow
	// subclasses are the classes whose heritage names a class of the project.
	subclasses map[*shimast.Node][]*shimast.Node
	// holders are the classes of the project that declare a member, by its name.
	holders map[string][]*shimast.Node
	// standing are the entities of the project that a value from outside can be.
	standing       map[standingKey]*valueCell
	standingShapes map[shapeKey]*valueCell
	classShapes    map[string]*standingClasses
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
	// together are the calls of the groups whose functions run together.
	together map[*entity]*togetherCalls
	// keys are the names of the members that the keys in brackets give.
	keys map[*shimast.Node]knownKey
	// modules are the objects of the modules and the namespaces of the project.
	modules map[*shimast.Symbol]*entity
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
	hidden map[hiddenName]*hiddenMember
	ending map[string]endingFunction
	// fields are the fields of a page whose write ends.
	fields map[string]pageFields
	// reacting are the functions of a page that run the methods of own elements.
	reacting  map[string]reactingWay
	bounds    map[*entity]*entity
	callbacks map[*shimast.Node]*callbackRuns
	// given follows where the values from outside come from. It is nil for the calls: they
	// only ask whether a value comes from there.
	given *givenValues
	// events are the listeners of the program.
	events *pageEvents
	// groups let the places that read one big set share it.
	groups *valueGroups
	// patterns are the objects that the patterns of declarations take apart.
	patterns map[*shimast.Node]*valueCell
	// plain are the types of which no value has a method of the project, or can have one.
	plain map[*shimchecker.Type]bool
	// typed keeps for a constant whether its value has the declared type.
	typed map[*shimast.Node]bool
	// waiting are the cells with watchers that do not know all entities.
	waiting []*valueCell
	calls   []*callFlow
	// trees are the calls of functions of the library that read whole trees.
	trees []*shimast.Node
	// numbered is how many cells have a number (numberOf).
	numbered int
	// hasElementGetter says that an accessor of the project stands under an index.
	hasElementGetter bool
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
		graph:          graph,
		expressions:    map[*shimast.Node]*valueCell{},
		variables:      map[*shimast.Symbol]*valueCell{},
		readings:       map[*shimast.Symbol]int{},
		functions:      map[*shimast.Node]*functionCells{},
		classes:        map[*shimast.Node]*classFlow{},
		subclasses:     map[*shimast.Node][]*shimast.Node{},
		holders:        map[string][]*shimast.Node{},
		standing:       map[standingKey]*valueCell{},
		standingShapes: map[shapeKey]*valueCell{},
		classShapes:    map[string]*standingClasses{},
		made:           map[*shimast.Node]*entity{},
		moves:          map[cellMove]bool{},
		numbered:       settings.EmptyLength,
		waiting:        nil,
		calls:          nil,
		patterns:       map[*shimast.Node]*valueCell{},
		kinds:          nil,
		unknown:        newEntity(unknownEntity, nil),
		outside:        newEntity(outsideEntity, nil),
		anyLibrary:     newEntity(libraryEntity, nil),
		library:        map[*shimast.Node]*entity{},
		modules:        map[*shimast.Symbol]*entity{},
		together:       map[*entity]*togetherCalls{},
		keys:           map[*shimast.Node]knownKey{},

		hasElementGetter: false,
		global:           newEntity(libraryEntity, nil),
		thrown:           newCell(),
		ignored:          newCell(),
		handled:          map[handling]*valueCell{},
		resolvers:        map[*shimast.Node]*entity{},
		hidden:           map[hiddenName]*hiddenMember{},
		ending:           followedFunctions(),
		fields:           fieldsOfPage(),
		reacting:         reactingFunctions(),
		bounds:           map[*entity]*entity{},
		callbacks:        map[*shimast.Node]*callbackRuns{},
		given:            nil,
		groups:           newValueGroups(),
		events:           newPageEvents(),
		ownLists:         false,
		reloads:          false,
		trees:            nil,
		runners:          map[*shimast.Node]*shimast.Node{},
		plain:            map[*shimchecker.Type]bool{},
		typed:            map[*shimast.Node]bool{},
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
		shimast.KindMetaProperty:                  flow.metaProperty,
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
		shimast.KindDeleteExpression:              flow.deletion,
		shimast.KindOmittedExpression:             nothing,
	}
}

// of is what an expression can hold.
func (flow *programFlow) of(node *shimast.Node) *valueCell {
	if cell, found := flow.expressions[node]; found {
		return cell
	}

	cell, all := typedCell(node), newCell()
	flow.expressions[node] = cell

	if flow.graph.analyzer.isTestedPrimitive(node) {
		return cell
	}

	// Most expressions leave nothing out, and an inclusion shares the memory for the entities.
	if filter := flow.exclusionsOf(node); filter == keepsEverything() {
		flow.move(all, cell)
	} else {
		flow.moveFiltered(all, cell, filter)
	}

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
	symbol := flow.graph.analyzer.valueSymbol(node)
	if symbol == nil {
		if node.Text() != undefinedName {
			flow.put(into, flow.unknown)
		}

		return
	}

	if node.Text() == argumentsName && len(symbol.Declarations()) == settings.EmptyLength {
		flow.put(into, flow.listOf(node, flow.function(functionWithThis(node)).passed))

		return
	}

	if node.Text() == globalObjectName && len(symbol.Declarations()) == settings.EmptyLength {
		flow.put(into, flow.globalValue(node))

		return
	}

	flow.symbolValue(node, symbol, into)
}

// globalValue is the object that holds Math, Set and everything else that every module
// can name. One entity stands for it at each place that names globalThis.
func (flow *programFlow) globalValue(node *shimast.Node) *entity {
	if flow.global.node == nil {
		flow.global.node = node
	}

	return flow.global
}

// addsGlobal reports whether a write to the global object gives it a member that the
// library does not have, such as a cache of the program: it replaces nothing.
func (flow *programFlow) addsGlobal(held *entity, use *memberUse) bool {
	if held != flow.global || held.node == nil || !use.named {
		return false
	}

	checker := flow.graph.analyzer.checker
	member := checker.GetPropertyOfType(checker.GetTypeAtLocation(held.node), use.name)

	return member == nil || !slices.ContainsFunc(member.Declarations(), func(declaration *shimast.Node) bool {
		return isPlatformFile(sourceFileOf(declaration))
	})
}

// undefinedName, argumentsName and globalObjectName are identifiers that no declaration of the
// project makes.
const (
	undefinedName = "undefined"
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
	flow.moveDeclared(node, flow.readVariable(symbol), into)

	for _, declaration := range symbol.Declarations() {
		switch {
		case isExtensionOfFile(symbol, declaration):
		case isPlatformFile(sourceFileOf(declaration)):
			flow.libraryValue(node, declaration, into)
			flow.move(flow.member(flow.global, symbol.Name()), into)
		case flow.isForeign(declaration):
			if !flow.graph.analyzer.isPrimitive(node) {
				flow.put(into, flow.foreign(declaration))
			}
		default:
			flow.declaredValue(declaration, into)
		}
	}
}

// isExtensionOfFile reports whether a declaration of a module, such as declare module "./a",
// extends a file that is loaded: the file gives the value, and what only the extension declares
// is asked with the member.
func isExtensionOfFile(module *shimast.Symbol, declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindModuleDeclaration && declaration.Name().Kind == shimast.KindStringLiteral &&
		slices.ContainsFunc(module.Declarations(), func(other *shimast.Node) bool {
			return other.Kind == shimast.KindSourceFile
		})
}

// moveDeclared is move, but a value of a package that the place declares as a
// number, a text or a boolean is no entity.
func (flow *programFlow) moveDeclared(node *shimast.Node, from, into *valueCell) {
	if flow.graph.analyzer.isPrimitive(node) {
		filter := keepsEverything()
		filter.packages = true
		flow.moveFiltered(from, into, filter)
	} else {
		flow.move(from, into)
	}
}

// declaredValue is the value that a declaration of the project itself gives.
func (flow *programFlow) declaredValue(declaration *shimast.Node, into *valueCell) {
	switch {
	case isCode(declaration) && declaration.Kind != shimast.KindConstructor:
		flow.put(into, flow.function(declaration).held)
	case isClass(declaration):
		flow.put(into, flow.class(declaration).held)
	case declaration.Kind == shimast.KindModuleDeclaration || declaration.Kind == shimast.KindSourceFile:
		flow.moduleValue(declaration, into)
	default:
	}
}

// moduleValue is the object of a module or a namespace. Its members are the variables that it
// exports, so what the program writes to one of them is written to the variable
// (https://tc39.es/ecma262/multipage/ecmascript-language-scripts-and-modules.html#sec-getmodulenamespace).
func (flow *programFlow) moduleValue(declaration *shimast.Node, into *valueCell) {
	symbol := declaration.Symbol()
	if symbol == nil {
		return
	}

	// What a package exports as a whole is the member default of the object that import() gives.
	if whole := symbol.Exports().Get(exportEquals); whole != nil && !flow.isForeign(declaration) {
		flow.symbolValue(declaration, flow.graph.analyzer.withoutAlias(whole), into)
	}

	module, found := flow.modules[symbol]
	if found {
		flow.put(into, module)

		return
	}

	module = newEntity(objectEntity, declaration)
	flow.modules[symbol] = module
	flow.put(into, module)
	flow.exportMembers(symbol, module)
}

// exportMembers gives the object of a module the variables that it exports.
func (flow *programFlow) exportMembers(symbol *shimast.Symbol, module *entity) {
	for _, exported := range exportsOf(flow.graph.analyzer.checker, symbol) {
		target := flow.graph.analyzer.withoutAlias(exported)
		if target == nil || target.ValueDeclaration() == nil {
			continue
		}

		member := flow.variable(target)
		module.members[nameOfKey(exported.Name())] = member
		flow.move(member, module.every)
		flow.symbolValue(target.ValueDeclaration(), target, member)
		flow.rewriteMember(module, nameOfKey(exported.Name()), target)
	}
}

// rewriteMember gives a variable what the program writes to the object of its module in a form that does not
// name it: under a name that is not known, or with Object.assign. By the standard a write to the object of
// a module throws
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html#sec-module-namespace-exotic-objects),
// but in JavaScript for CommonJS every import reads the member of this object, also under its own name
// (https://www.typescriptlang.org/docs/handbook/modules/reference.html#commonjs).
func (flow *programFlow) rewriteMember(module *entity, name string, symbol *shimast.Symbol) {
	member := module.members[name]
	flow.move(flow.member(module, anyMember), member)

	use := flow.newUse(symbol.ValueDeclaration(), flow.only(module), member)
	use.name, use.named, use.hidden = name, true, true

	flow.each(module.copies, func(copied *entity) { flow.read(copied, use) })

	flow.each(member, func(held *entity) {
		if !isValueOf(symbol, held) {
			flow.graph.rewritten[symbol] = true
		}
	})
}

// isValueOf reports whether an entity is the function, the class or the namespace that a symbol declares, or
// the function or the class with which its variable begins.
func isValueOf(symbol *shimast.Symbol, held *entity) bool {
	return slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return held.node == declaration || declaration.Kind == shimast.KindVariableDeclaration &&
			declaration.Initializer() != nil && held.node == skipOuter(declaration.Initializer())
	})
}

// isRewritten reports whether the program gives a function or a class another value through the object of its
// module. The call graph then shows what its name can stand for.
func (analyzer *Analyzer) isRewritten(symbol *shimast.Symbol) bool {
	return analyzer.recursion != nil && analyzer.recursion.graph.rewritten[symbol]
}

// metaProperty is import.meta, which the platform gives, or new.target: the class that is
// constructed, or the function that new runs.
func (flow *programFlow) metaProperty(node *shimast.Node, into *valueCell) {
	function := functionWithThis(node)

	switch {
	case node.AsMetaProperty().KeywordToken == shimast.KindImportKeyword:
		flow.put(into, flow.outside)
	case function == nil:
	case function.Kind == shimast.KindConstructor:
		flow.move(flow.class(function.Parent).statics, into)
	default:
		flow.put(into, flow.function(function).held)
	}
}

// deletion takes a member away, so that the inherited one shows, and converts its key.
func (flow *programFlow) deletion(node *shimast.Node, _ *valueCell) {
	if operand := skipOuter(node.Expression()); isMemberAccess(operand) {
		flow.accessedName(operand)
		flow.writeData(operand)
		flow.each(flow.objectOf(operand), func(held *entity) { flow.move(held.parents, held.uncovered) })
	}
}

// readVariable is what a place that reads a variable gets. Behind the first places, the others share
// one group for all values: a variable with many writes and many reads takes the product of
// both otherwise. A group for every variable costs more than it saves, because the groups go into the
// variables that get the value, and each of these looks into all of them again.
func (flow *programFlow) readVariable(symbol *shimast.Symbol) *valueCell {
	flow.readings[symbol]++
	if flow.readings[symbol] <= settings.ReadingsWithoutGroup {
		return flow.variable(symbol)
	}

	return flow.grouped(flow.variable(symbol))
}

// variable is what a variable, a parameter or an exported name holds.
func (flow *programFlow) variable(symbol *shimast.Symbol) *valueCell {
	if cell, found := flow.variables[symbol]; found {
		return cell
	}

	cell := newCell()
	flow.variables[symbol] = cell

	if declaration := symbol.ValueDeclaration(); declaration != nil && isAmbient(declaration) &&
		declaration.Kind == shimast.KindVariableDeclaration {
		flow.declaredGlobal(symbol, declaration, cell)
	}

	return cell
}

// declaredGlobal gives a variable that is only declared what the program writes to the member of
// the global object with its name, and what the variable holds that another file makes with this
// name. The three are one variable for the code that runs (https://tc39.es/ecma262/multipage/
// executable-code-and-execution-contexts.html#sec-global-environment-records-getbindingvalue-n-s).
func (flow *programFlow) declaredGlobal(symbol *shimast.Symbol, declaration *shimast.Node, cell *valueCell) {
	for _, name := range []string{symbol.Name(), anyMember} {
		flow.move(flow.member(flow.global, name), cell)
	}

	flow.move(cell, flow.member(flow.global, symbol.Name()))

	other := flow.graph.analyzer.checker.GetGlobalSymbol(symbol.Name(), shimast.SymbolFlagsValue, nil)
	if other != nil && other != symbol {
		flow.symbolValue(declaration, other, cell)
	}
}

// libraryValue is a function of the library that is used as a value, such as
// values.map(String), or an object of the library, such as Math.
func (flow *programFlow) libraryValue(node, declaration *shimast.Node, into *valueCell) {
	flow.libraryTyped(flow.graph.analyzer.checker.GetTypeAtLocation(node), declaration, into)
}

// libraryTyped is libraryValue for a value of a type.
func (flow *programFlow) libraryTyped(used *shimchecker.Type, declaration *shimast.Node, into *valueCell) {
	if used == nil {
		return
	}

	if isGlobalType(used) {
		flow.put(into, flow.globalValue(declaration))

		return
	}

	// What an object of the library keeps for the program, such as the value of an
	// IteratorResult, has a type of the program: its value is what the object holds.
	called := flow.calledDeclarations(used)
	for _, function := range called {
		if isPlatformFile(sourceFileOf(function)) {
			flow.put(into, flow.libraryFunction(function))
		} else {
			flow.put(into, flow.outside)
		}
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
	case shimast.KindIdentifier:
		return nameOfKey(name.Text()), true
	case shimast.KindPrivateIdentifier:
		return name.Text(), true
	case shimast.KindComputedPropertyName:
		return flow.keyName(name.Expression())
	default:
		return flow.keyName(name)
	}
}

// keyName is the name of a member that an expression gives, or false. A constant gives the
// name of its initial value.
func (flow *programFlow) keyName(key *shimast.Node) (string, bool) {
	key = skipOuter(key)

	known, found := flow.keys[key]
	if !found {
		// A constant that leads back to itself has no name.
		flow.keys[key] = knownKey{name: "", isKnown: false}
		known.name, known.isKnown = flow.findKeyName(key)
		flow.keys[key] = known
	}

	return known.name, known.isKnown
}

func (flow *programFlow) findKeyName(key *shimast.Node) (string, bool) {
	switch key.Kind {
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral, shimast.KindNumericLiteral:
		return nameOfKey(key.Text()), true
	case shimast.KindPropertyAccessExpression:
		if flow.isSymbolLibrary(key.Expression()) {
			return symbolMember(key.Name().Text()), true
		}
	case shimast.KindIdentifier:
		symbol := flow.graph.analyzer.valueSymbol(key)
		if symbol != nil && isNamedConstant(symbol.ValueDeclaration()) {
			return flow.keyName(symbol.ValueDeclaration().Initializer())
		}
	default:
	}

	if flow.isNumber(key) {
		return elementsName, true
	}

	return "", false
}

// isSymbolLibrary reports whether an object is Symbol, which has the well-known symbols.
func (flow *programFlow) isSymbolLibrary(object *shimast.Node) bool {
	return object.Kind == shimast.KindIdentifier && object.Text() == symbolTypeName &&
		flow.graph.analyzer.isGlobalLibrary(object)
}

// knownKey is the name that a key gives, as far as it is known.
type knownKey struct {
	name    string
	isKnown bool
}

// isNumber reports whether the value of a key is a number whatever comes from outside: then
// it names an element, and no other member.
func (flow *programFlow) isNumber(key *shimast.Node) bool {
	current := flow.graph.analyzer.checker.GetTypeAtLocation(key)

	return current != nil && current.Flags()&shimchecker.TypeFlagsNumberLike != noFlags && flow.isChecked(key)
}

// nameOfKey is the name of a member that a text as a key gives. The texts of numbers name an
// element, because a key that is a number can be each of them
// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-canonicalnumericindexstring).
func nameOfKey(text string) string {
	_, parseError := strconv.ParseFloat(text, settings.DoubleBits)
	isNumber := parseError == nil

	switch digits := strings.TrimPrefix(text, "-"); {
	case digits == "Infinity" || digits == "NaN",
		isNumber && digits != "" && isDigit(digits[settings.FirstElement]):
		return elementsName
	case strings.HasPrefix(text, symbolPrefix):
		return hiddenPrefix + text
	default:
		return text
	}
}

func isDigit(character byte) bool { return character >= '0' && character <= '9' }

// symbolPrefix begins the name of every member with a well-known symbol, and symbolSuffix
// ends it.
const (
	symbolPrefix = "[" + symbolTypeName + "."
	symbolSuffix = "]"
)

// symbolMember is the name of a member with a well-known symbol.
func symbolMember(name string) string { return symbolPrefix + name + symbolSuffix }

// isGlobalType reports whether a type is the one of globalThis. The library gives it to the
// further names of this object: window, self and global.
func isGlobalType(current *shimchecker.Type) bool {
	if current.Flags()&shimchecker.TypeFlagsIntersection != noFlags {
		return slices.ContainsFunc(current.Types(), isGlobalType)
	}

	return current.Symbol() != nil && current.Symbol().Name() == globalObjectName
}

// nearestFunction is the function whose return and yield a node uses, or nil at the top
// level. The computed name and the decorators of a method run in the code around it.
func nearestFunction(node *shimast.Node) *shimast.Node {
	child := node

	for parent := node.Parent; parent != nil; child, parent = parent, parent.Parent {
		if isCode(parent) && child != parent.Name() && child.Kind != shimast.KindDecorator {
			return parent
		}
	}

	return nil
}

// functionWithThis is the function whose arguments and new.target a node uses, or nil at the
// top level: an arrow function has none of its own
// (https://tc39.es/ecma262/multipage/ecmascript-language-functions-and-classes.html#sec-arrow-function-definitions).
func functionWithThis(node *shimast.Node) *shimast.Node {
	function := nearestFunction(node)
	for function != nil && function.Kind == shimast.KindArrowFunction {
		function = nearestFunction(function)
	}

	return function
}
