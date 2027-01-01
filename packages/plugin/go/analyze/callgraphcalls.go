package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// callFlow is a call: what it passes, what it gives, and what it can run.
type callFlow struct {
	site *shimast.Node
	// runner is the code that makes the call.
	runner   *shimast.Node
	receiver *valueCell
	result   *valueCell
	// entered are the targets that were followed, values those of them that the
	// callee itself can hold. The others are only declared by its type.
	entered   []*entity
	values    []*entity
	arguments []*valueCell
	missing   []missingEnd
	// known says that the call runs a target whose code the graph follows, outside
	// that it can run a function that comes from outside of the project, unknown
	// that its target can be a value that the graph does not follow.
	known   bool
	outside bool
	unknown bool
	// runsGroup says that it runs functions of the project which a group has. They run by shared edges and
	// do not stand in values.
	runsGroup bool
	// spread says that every argument can go to every parameter.
	spread bool
	direct bool
	// constructs marks new and super.
	constructs bool
}

// missingEnd is a target of which nothing shows that it ends.
type missingEnd struct {
	target *entity
	reason string
}

// newCall is a call at a place without arguments.
func (flow *programFlow) newCall(site *shimast.Node, receiver, result *valueCell) *callFlow {
	return &callFlow{
		site: site, runner: flow.runnerOf(site), receiver: receiver, result: result,
		entered: nil, values: nil, arguments: noArguments(), missing: nil,
		known: false, outside: false, unknown: false, runsGroup: false, spread: false, direct: false,
		constructs: false,
	}
}

// runnerOf is the code that makes the calls of a place.
func (flow *programFlow) runnerOf(site *shimast.Node) *shimast.Node {
	if runner, found := flow.runners[site]; found {
		return runner
	}

	return flow.graph.runner(site)
}

// callExpression is a call or a new expression. The code of a module runs once,
// so import() and require() repeat nothing.
func (flow *programFlow) callExpression(node *shimast.Node, into *valueCell) {
	callee := skipOuter(node.Expression())

	switch {
	case callee.Kind == shimast.KindImportKeyword:
		flow.importCall(node, into)
	case flow.isRequire(node, callee):
		flow.loadedModule(node, into)
	default:
		flow.runCall(node, callee, into)
	}
}

// runCall follows a call or a new expression that runs a value.
func (flow *programFlow) runCall(node, callee *shimast.Node, into *valueCell) {
	call := flow.newCall(node, newCell(), into)
	call.constructs = node.Kind == shimast.KindNewExpression || callee.Kind == shimast.KindSuperKeyword
	call.direct = true
	flow.calls = append(flow.calls, call)
	flow.passArguments(call, node.Arguments())

	if callee.Kind == shimast.KindSuperKeyword {
		flow.superCall(call, node)

		return
	}

	flow.receive(call, callee)

	if flow.callsIndirectly(call, callee) {
		return
	}

	flow.writeUnnamed(call, callee)
	flow.enterAll(call, flow.of(callee))
	flow.declaredCallee(call)

	if call.constructs {
		flow.constructStanding(call, callee)
	}
}

// constructStanding constructs the classes that a value from outside can be.
func (flow *programFlow) constructStanding(call *callFlow, callee *shimast.Node) {
	flow.eachStanding(flow.of(callee), flow.statedTypes(callee), constructorMember, func(held *entity) {
		flow.each(flow.only(held), func(target *entity) {
			if target.kind == classEntity {
				flow.enter(call, target)
			}
		})
	})
}

// importCall is a call of import(). A name with another query runs the code of the same
// module once more.
func (flow *programFlow) importCall(node *shimast.Node, into *valueCell) {
	if arguments := node.Arguments(); len(arguments) == settings.EmptyLength ||
		!isWrittenText(arguments[settings.FirstElement]) {
		flow.undecideOnce(node, false, "the module that it loads is not known")
		flow.put(into, flow.unknown)

		return
	}

	flow.loadedModule(node, into)
}

// loadedModule gives the object of the module that a call names.
func (flow *programFlow) loadedModule(node *shimast.Node, into *valueCell) {
	module := flow.graph.analyzer.checker.GetSymbolAtLocation(node.Arguments()[settings.FirstElement])
	if module == nil {
		flow.put(into, flow.unknown)

		return
	}

	declaration := flow.graph.analyzer.withoutAlias(module).ValueDeclaration()
	if declaration == nil {
		flow.put(into, flow.unknown)
	} else {
		flow.moduleValue(declaration, into)
	}
}

// passArguments are the values of the arguments of a call. After a spread the
// positions are not known.
func (flow *programFlow) passArguments(call *callFlow, arguments []*shimast.Node) {
	for _, argument := range arguments {
		if argument.Kind == shimast.KindSpreadElement {
			call.spread = true
			call.arguments = append(call.arguments, flow.iterate(argument, flow.of(argument.Expression())))
		} else {
			call.arguments = append(call.arguments, flow.of(argument))
		}
	}
}

// receive notes the object of a method call: for super.method() it is this.
func (flow *programFlow) receive(call *callFlow, callee *shimast.Node) {
	if callee.Kind != shimast.KindPropertyAccessExpression && callee.Kind != shimast.KindElementAccessExpression {
		return
	}

	if callee.Expression().Kind == shimast.KindSuperKeyword {
		flow.thisValue(call.site, call.receiver)
	} else {
		call.receiver = flow.of(callee.Expression())
	}
}

// superCall runs the constructor of the base class on the same instance. The base is what the
// class inherits from when the call runs, not what its declaration names
// (https://tc39.es/ecma262/multipage/ecmascript-language-expressions.html#sec-getsuperconstructor).
func (flow *programFlow) superCall(call *callFlow, node *shimast.Node) {
	for parent := node.Parent; parent != nil; parent = parent.Parent {
		if isClass(parent) {
			made := flow.class(parent)
			call.receiver = made.self
			flow.each(made.held.parents, func(target *entity) { flow.enter(call, target) })

			return
		}
	}
}

// taggedTemplate is a call of the tag with the texts and the values.
func (flow *programFlow) taggedTemplate(node *shimast.Node, into *valueCell) {
	tagged := node.AsTaggedTemplateExpression()
	call := flow.newCall(node, newCell(), into)
	call.direct = true
	call.arguments = append(call.arguments, newCell())
	flow.calls = append(flow.calls, call)

	if tagged.Template.Kind == shimast.KindTemplateExpression {
		for _, span := range tagged.Template.AsTemplateExpression().TemplateSpans.Nodes {
			call.arguments = append(call.arguments, flow.of(span.Expression()))
		}
	}

	tag := skipOuter(tagged.Tag)
	flow.receive(call, tag)
	flow.writeUnnamed(call, tag)
	flow.each(flow.of(tag), func(target *entity) { flow.enter(call, target) })
	flow.declaredCallee(call)
}

// declaredCallee adds the function that the type checker finds for a call.
func (flow *programFlow) declaredCallee(call *callFlow) {
	signature := flow.graph.analyzer.checker.GetResolvedSignature(call.site)
	if signature == nil || signature.Declaration() == nil {
		return
	}

	declaration := signature.Declaration()

	switch {
	case isPlatformFile(sourceFileOf(declaration)):
		flow.run(call, flow.libraryFunction(declaration))
	case flow.isForeign(declaration):
		flow.run(call, flow.foreign(declaration))
	case declaration.Kind == shimast.KindConstructor:
		flow.run(call, flow.class(declaration.Parent).held)
	case isCode(declaration):
		flow.run(call, flow.function(declaration).held)
	default:
	}
}

// isForeign reports whether a declaration describes code that the project does
// not contain.
func (flow *programFlow) isForeign(declaration *shimast.Node) bool {
	file := sourceFileOf(declaration)

	return !flow.graph.analyzer.isProjectFile(file) || file.IsDeclarationFile ||
		isAmbient(declaration) && !flow.isDeclaredField(declaration) && !isOfInterface(declaration)
}

// isOfInterface reports whether a declaration is an interface or one of its members. In an
// extension of a module of the project it states only a type, and the module has the code.
func isOfInterface(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindInterfaceDeclaration ||
		declaration.Parent != nil && declaration.Parent.Kind == shimast.KindInterfaceDeclaration
}

// isDeclaredField reports whether a declaration is a field with the word declare in a class of
// the project: it states a type for a member that the class gets from another one.
func (*programFlow) isDeclaredField(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindPropertyDeclaration && !isAmbient(declaration.Parent)
}

// callsThrough follows call, apply and bind of a function: the target is the
// receiver, and every argument can go to every parameter and to this.
func (flow *programFlow) callsThrough(call *callFlow, callee *shimast.Node) bool {
	method := flow.functionMethod(call.site, callee)
	if method == "" {
		return false
	}

	call.spread = true
	targets, given := call.receiver, newCell()
	call.receiver = given

	for _, argument := range call.arguments {
		flow.move(argument, given)

		// Only apply reads a list
		// (https://tc39.es/ecma262/multipage/fundamental-objects.html#sec-function.prototype.call).
		if method == applyMethod {
			flow.move(flow.iterate(call.site, argument), given)
		}
	}

	call.arguments = []*valueCell{given}

	flow.each(targets, func(target *entity) {
		if method == bindMethod {
			flow.bindFunction(call, target)
		} else {
			flow.enter(call, target)
			flow.touchBorrowing(call, target)
		}
	})

	return true
}

// functionMethod is call, apply or bind when a call runs one of these methods of a function,
// or nothing. An object such as the handler of a Proxy can have an apply of its own.
func (flow *programFlow) functionMethod(site, callee *shimast.Node) string {
	if callee.Kind != shimast.KindPropertyAccessExpression || !flow.graph.analyzer.callsPlatform(site) {
		return ""
	}

	signature := flow.graph.analyzer.checker.GetResolvedSignature(site)
	owner, method, _ := strings.Cut(libraryName(signature.Declaration()), memberSeparator)

	methods := []string{callMethod, applyMethod, bindMethod}
	if slices.Contains(functionOwners(), owner) && slices.Contains(methods, method) {
		return method
	}

	return ""
}

// touchBorrowing runs what a function of the library reads of an object that is not its own:
// map reads the length and the elements of every object
// (https://tc39.es/ecma262/multipage/indexed-collections.html#sec-array.prototype.map).
func (flow *programFlow) touchBorrowing(call *callFlow, target *entity) {
	if !target.isMethod() {
		return
	}

	borrowed, isNew := flow.result(call.site, call.receiver, "borrowed")
	if !isNew {
		return
	}

	flow.move(call.receiver, borrowed)
	flow.eachOrGroup(call.receiver, func(held *entity) { flow.membersOf(held, borrowed) })
	flow.touch(call.site, borrowed)
}

// callsIndirectly follows a call whose function is an argument or the receiver of another
// one, and reports whether it is such a call.
func (flow *programFlow) callsIndirectly(call *callFlow, callee *shimast.Node) bool {
	return flow.callsReflected(call, callee) || flow.callsThrough(call, callee)
}

// The arguments of Reflect.apply and of Reflect.construct in front of the list: the
// function, and for apply the value of this.
const (
	reflectObject     = "Reflect"
	constructFunction = "construct"
	listOfConstruct   = 1
	listOfApply       = 2
)

// reflectedList is the list of arguments that a call of Reflect.apply or of
// Reflect.construct gives its first argument, or nil. A list that is written in the call
// has no getter, no length and no iterator of its own, so nothing else runs
// (https://tc39.es/ecma262/multipage/reflection.html#sec-reflect.apply). Every other list,
// a spread in front of it, and a third argument of construct, whose prototype is read,
// leave the end of the call unknown.
func (flow *programFlow) reflectedList(call *callFlow, callee *shimast.Node) *shimast.Node {
	analyzer := flow.graph.analyzer
	if callee.Kind != shimast.KindPropertyAccessExpression || !analyzer.callsPlatform(call.site) || call.spread {
		return nil
	}

	object := skipOuter(callee.Expression())
	if object.Kind != shimast.KindIdentifier || object.Text() != reflectObject || !analyzer.isGlobalLibrary(object) {
		return nil
	}

	position, isKnown := map[string]int{
		applyMethod: listOfApply, constructFunction: listOfConstruct,
	}[callee.Name().Text()]
	if !isKnown || len(call.arguments) != position+singleArgument {
		return nil
	}

	list := skipOuter(call.site.Arguments()[position])
	if list.Kind != shimast.KindArrayLiteralExpression {
		return nil
	}

	return list
}

// callsReflected follows Reflect.apply and Reflect.construct, which run their first
// argument with the elements of a list.
func (flow *programFlow) callsReflected(call *callFlow, callee *shimast.Node) bool {
	list := flow.reflectedList(call, callee)
	if list == nil {
		return false
	}

	reflected := flow.newCall(call.site, newCell(), call.result)
	reflected.constructs = callee.Name().Text() == constructFunction
	reflected.direct = !reflected.constructs
	flow.passArguments(reflected, list.AsArrayLiteralExpression().Elements.Nodes)

	if !reflected.constructs {
		reflected.receiver = call.arguments[settings.SecondArgument]
	}

	flow.each(call.arguments[settings.FirstElement], func(target *entity) {
		flow.enterReflected(call, reflected, target)
	})

	return true
}

// enterReflected runs one function that Reflect.apply or Reflect.construct gets, which can be
// one of the library.
func (flow *programFlow) enterReflected(call, reflected *callFlow, target *entity) {
	runsLibrary := target.kind == libraryEntity && !reflected.constructs
	if target.kind != functionEntity && target.kind != classEntity && !runsLibrary {
		flow.enter(call, flow.unknown)

		return
	}

	if !call.known {
		flow.calls = append(flow.calls, reflected)
	}

	call.known = true

	flow.enter(reflected, target)

	if runsLibrary {
		flow.touchBorrowing(reflected, target)
	}
}

// bindFunction gives the arguments of bind to a function without running it. The
// bound function gets the arguments of its calls at other positions.
func (flow *programFlow) bindFunction(call *callFlow, target *entity) {
	call.known = true

	switch target.kind {
	case functionEntity:
		flow.pass(call, flow.function(target.node))
		flow.put(call.result, flow.boundOf(target))
	case classEntity:
		flow.passToClass(call, target)
		flow.put(call.result, flow.boundOf(target))
	default:
		flow.put(call.result, target)
		flow.touchBorrowing(call, target)
		flow.bindUnfollowed(call)

		// A function of the library hands what it gets to no other code.
		if flow.given != nil && target.kind != libraryEntity {
			flow.giveAway(call)
		}
	}
}

// passToClass gives the arguments of bind to the constructor of a class. The new object is
// its this, whatever bind gets for it.
func (flow *programFlow) passToClass(call *callFlow, target *entity) {
	made := flow.class(target.node)
	for _, argument := range append([]*valueCell{call.receiver}, call.arguments...) {
		flow.move(argument, made.passed)
	}

	if constructor := constructorOf(target.node); constructor != nil {
		passing := *call
		passing.receiver = made.self
		flow.pass(&passing, flow.function(constructor))
	}
}

// boundOf is the value of a function after bind.
func (flow *programFlow) boundOf(target *entity) *entity {
	if target.bound {
		return target
	}

	held, found := flow.bounds[target]
	if !found {
		held = newEntity(target.kind, target.node)
		held.bound = true
		flow.put(held.copies, target)
		flow.bounds[target] = held
	}

	return held
}

// callsPlatform reports whether a call resolves to a function of ECMAScript or of
// the platform.
func (analyzer *Analyzer) callsPlatform(node *shimast.Node) bool {
	signature := analyzer.checker.GetResolvedSignature(node)

	return signature != nil && signature.Declaration() != nil && isPlatformFile(sourceFileOf(signature.Declaration()))
}

// enter lets a call run one of the values that its callee can hold.
func (flow *programFlow) enter(call *callFlow, target *entity) {
	if !slices.Contains(call.values, target) {
		call.values = append(call.values, target)
	}

	flow.run(call, target)
}

// run lets a call run a target once.
func (flow *programFlow) run(call *callFlow, target *entity) {
	if slices.Contains(call.entered, target) {
		return
	}

	call.entered = append(call.entered, target)

	switch target.kind {
	case functionEntity:
		flow.enterFunction(call, target)
	case classEntity:
		flow.enterClass(call, target)
	case libraryEntity:
		flow.enterLibrary(call, target)
	case packageEntity:
		flow.enterPackage(call, target)
	case resolverEntity:
		flow.enterResolver(call, target)
	case outsideEntity, unknownEntity:
		flow.enterOutside(call, target)
	default:
		// An object that is no function cannot be called: the call throws.
	}
}

// enterResolver is a call of a function that settles a Promise.
func (flow *programFlow) enterResolver(call *callFlow, target *entity) {
	call.known = true

	for _, argument := range call.arguments {
		flow.move(flow.settle(call.site, argument), target.settles)
		// The function that rejects a Promise throws at each await of it.
		flow.move(argument, flow.thrown)
	}
}

// enterOutside is a call of a function that comes from outside of the project, or that is
// not known.
func (flow *programFlow) enterOutside(call *callFlow, target *entity) {
	call.outside = call.outside || target.kind == outsideEntity
	call.unknown = call.unknown || target.kind == unknownEntity
	flow.giveAway(call)
	flow.writeUnknown(call, target)
	flow.answer(call, target)
}

// enterPackage is a call of a function without a body in the project. Nothing
// shows that it ends, unless it belongs to the library of the plugin or to a
// package that the project excludes.
func (flow *programFlow) enterPackage(call *callFlow, target *entity) {
	file := sourceFileOf(target.node)

	if flow.graph.analyzer.excludedPackage(target.node) != "" ||
		file != nil && flow.graph.analyzer.isLibraryFile(file) {
		call.known = true
	} else {
		call.missing = append(call.missing, missingEnd{
			target: target, reason: "no analysis of the package shows that " + foreignName(target.node) + " ends",
		})
	}

	flow.giveAway(call)

	if !flow.graph.analyzer.isPrimitive(call.site) {
		flow.answer(call, target)
	}
}

// giveAway runs every function of the project that a call gives to code that the
// graph does not see, also inside of an object: that code can run it at once.
func (flow *programFlow) giveAway(call *callFlow) {
	for _, argument := range flow.handedOver(call) {
		flow.passOn(argument)

		if flow.given == nil {
			flow.handOver(call.site, flow.groupOf(argument))
		} else {
			flow.giveKept(call.site, argument)
		}
	}
}

// giveKept is giveAway for one argument in the search for shared objects.
func (flow *programFlow) giveKept(site *shimast.Node, argument *valueCell) {
	given, isNew := flow.result(site, argument, "given")
	if !isNew {
		return
	}

	flow.move(argument, given)
	flow.keep(given)
	flow.given.handings = append(flow.given.handings, handing{site: site, values: given})
	flow.each(given, func(held *entity) {
		flow.membersOf(held, given)

		if held.kind == functionEntity {
			flow.runHidden(site, held, flow.only(flow.outside), flow.giveBack(), flow.ignored)
		}
	})
}

// enterFunction adds the edge to a function, and connects the arguments with its
// parameters and its result with the result of the call.
func (flow *programFlow) enterFunction(call *callFlow, target *entity) {
	made := flow.function(target.node)
	passing := *call
	passing.direct, passing.spread = flow.isDirect(call, target), call.spread || target.bound
	call.known = true

	flow.addRun(call.runner, call.site, target.node, passing.direct)
	flow.pass(&passing, made)
	flow.takeResult(call, target)
}

// isDirect reports whether a call gives its arguments to the parameters of a target by their
// position.
func (flow *programFlow) isDirect(call *callFlow, target *entity) bool {
	analyzer := flow.graph.analyzer

	return call.direct && (!target.bound || analyzer.functionBound(call.site) == target.node) &&
		analyzer.givesByPosition(call.site, target.node)
}

// addRun adds the edge to a function, unless a place starts a new turn of the function that
// it stands in.
func (flow *programFlow) addRun(runner, site, function *shimast.Node, isDirect bool) {
	run := graphRun{from: runner, code: function, site: site, direct: isDirect}

	if function != nearestFunction(site) || !flow.startsNewTurn(site) {
		flow.graph.add(run)
	} else {
		calls := flow.graph.callsAt(site)
		calls.turns = append(calls.turns, run)
	}
}

// takeResult gives a call what a function returns.
func (flow *programFlow) takeResult(call *callFlow, target *entity) {
	switch made := flow.function(target.node); {
	case call.constructs:
		flow.put(call.result, flow.unknown)
	case isGenerator(target.node):
		flow.put(call.result, made.iterator)
	default:
		flow.move(made.result, call.result)
	}
}

// pass connects the arguments of a call with the parameters of a function.
func (flow *programFlow) pass(call *callFlow, made *functionCells) {
	first := leadingThisParameters(made.held.node)

	for index, argument := range call.arguments {
		flow.move(argument, made.passed)

		switch position := index + first; {
		case call.spread:
			for _, parameter := range made.parameters {
				flow.move(argument, parameter)
			}
		case position < len(made.parameters):
			flow.move(argument, made.parameters[position])
		default:
		}
	}

	flow.move(call.receiver, made.this)
}

// enterClass adds the edge to the constructor of a class and the initializers of
// its fields.
func (flow *programFlow) enterClass(call *callFlow, target *entity) {
	made := flow.class(target.node)
	constructor := constructorOf(target.node)
	passing := *call
	passing.receiver = made.self
	passing.direct = flow.isDirect(call, target) && constructor != nil
	passing.spread = call.spread || target.bound
	call.known = true
	flow.graph.add(graphRun{from: call.runner, code: target.node, site: call.site, direct: passing.direct})
	flow.put(call.result, made.instance)

	for _, argument := range call.arguments {
		flow.move(argument, made.passed)
	}

	if constructor == nil {
		return
	}

	function := flow.function(constructor)
	flow.pass(&passing, function)
	flow.move(function.result, call.result)
}

// runMember runs a member of a value that the language or the library runs
// without a call in the source.
func (flow *programFlow) runMember(
	site *shimast.Node, receivers *valueCell, name string, arguments []*valueCell, result *valueCell,
) {
	if flow.given == nil {
		flow.runGroupMember(site, flow.groupOf(receivers), name, arguments, result)
	} else {
		flow.each(receivers, func(held *entity) { flow.runMemberOf(site, held, name, arguments, result) })
	}

	flow.runStanding(site, receivers, name, arguments, result)
}

// runStanding is runMember for what a value from outside can be by the type of its place: the
// member that the type declares, and those of the classes with this type.
func (flow *programFlow) runStanding(
	site *shimast.Node, receivers *valueCell, name string, arguments []*valueCell, result *valueCell,
) {
	if receivers.source == nil || len(flow.holders[name]) == settings.EmptyLength {
		return
	}

	stated := flow.statedTypes(receivers.source)

	for _, current := range stated {
		flow.each(flow.statedMember(site, receivers, current, name), func(target *entity) {
			flow.runHidden(site, target, receivers, arguments, result)
		})
	}

	flow.eachStanding(receivers, stated, name, func(held *entity) {
		if held.kind == groupEntity {
			flow.runGroupMember(site, held, name, arguments, result)
		} else {
			flow.runMemberOf(site, held, name, arguments, result)
		}
	})
}

// statedMember is what the project declares for a member of a type.
func (flow *programFlow) statedMember(
	site *shimast.Node, receivers *valueCell, current *shimchecker.Type, name string,
) *valueCell {
	use := flow.newUse(site, receivers, newCell())

	if symbol := flow.memberOfType(current, name); symbol != nil {
		for _, declaration := range symbol.Declarations() {
			if !flow.isForeign(declaration) {
				flow.ownMember(declaration, use)
			}
		}
	}

	return use.into
}

// enterAll lets a call run every value of its callee.
func (flow *programFlow) enterAll(call *callFlow, callees *valueCell) {
	others := newCell()

	flow.eachOrGroup(callees, func(target *entity) {
		if target.runsTogether && !call.spread && !call.constructs {
			flow.enterTogether(call, target)
		} else {
			flow.put(others, target)
		}
	})
	flow.each(others, func(target *entity) {
		if target.kind == classEntity && isPlainCall(call.site) {
			call.known = true

			return
		}

		flow.enter(call, target)
	})
}

// isPlainCall reports whether a site is a call without new and no super(): with a class it
// throws, and runs nothing of it
// (https://tc39.es/ecma262/multipage/ordinary-and-exotic-objects-behaviours.html, [[Call]]).
func isPlainCall(site *shimast.Node) bool {
	return site.Kind == shimast.KindCallExpression && site.Expression().Kind != shimast.KindSuperKeyword
}

// togetherCalls are the calls of a group whose functions run together. A function has the same
// parameters for each of its calls, so the calls give their arguments once to all functions.
type togetherCalls struct {
	calls *sharedCalls
	// others are the values that are no function of the project.
	others *valueCell
}

// togetherFor finds the calls of a group once.
func (flow *programFlow) togetherFor(group *entity) *togetherCalls {
	if together, found := flow.together[group]; found {
		return together
	}

	together := &togetherCalls{calls: newSharedCalls(noArguments()), others: newCell()}
	flow.together[group] = together
	flow.each(group.held.cell, func(target *entity) {
		if target.kind == functionEntity && !target.bound {
			flow.share(together.calls, target, newCell())
		} else {
			flow.put(together.others, target)
		}
	})

	return together
}

// takeArguments makes room for the arguments of a call that gives more than those before it.
func (flow *programFlow) takeArguments(calls *sharedCalls, count int) {
	for len(calls.arguments) < count {
		calls.arguments = append(calls.arguments, newCell())
		flow.each(calls.functions, func(target *entity) {
			passing := flow.newGiving(target.node, flow.ignored)
			passing.arguments = calls.arguments
			flow.pass(passing, flow.function(target.node))
		})
	}
}

// enterTogether lets a call run the functions of a group with one shared edge.
func (flow *programFlow) enterTogether(call *callFlow, group *entity) {
	together := flow.togetherFor(group)
	calls := together.calls
	flow.takeArguments(calls, len(call.arguments))

	for position, argument := range call.arguments {
		flow.move(argument, calls.arguments[position])
	}

	flow.each(calls.functions, func(*entity) { call.known, call.runsGroup = true, true })
	flow.move(calls.result, call.result)
	flow.each(together.others, func(target *entity) { flow.enter(call, target) })
	flow.graph.addShared(sharedRun{from: call.runner, site: call.site, runs: calls.runs, isCall: call.direct})
}

// runMemberOf is runMember for one entity.
func (flow *programFlow) runMemberOf(
	site *shimast.Node, held *entity, name string, arguments []*valueCell, result *valueCell,
) {
	if held.kind == outsideEntity || held.kind == libraryEntity {
		return
	}

	// this is the object that has the method, and no other one of the place.
	owner := flow.only(held)
	member := flow.hiddenMember(held, name)
	flow.each(member.getters, func(getter *entity) { flow.runHidden(site, getter, owner, nil, member.values) })
	flow.runFound(site, member, func(target *entity) { flow.runHidden(site, target, owner, arguments, result) })
}

// runFound runs what a member is, and what stands for the whole object where the place
// can be an object of code outside of the project.
func (flow *programFlow) runFound(site *shimast.Node, member *hiddenMember, run func(target *entity)) {
	flow.each(member.values, run)
	flow.each(member.whole, func(whole *entity) {
		if whole.kind == outsideEntity || !flow.graph.analyzer.isPrimitive(site) {
			run(whole)
		}
	})
}

// outsideCall is a call of a function from outside of the program that no source shows.
type outsideCall struct {
	site              *shimast.Node
	receivers, result *valueCell
	// first and count are the arguments, as the caller made the list.
	first **valueCell
	count int
}

func newOutsideCall(site *shimast.Node, receivers *valueCell, arguments []*valueCell, result *valueCell) outsideCall {
	call := outsideCall{site: site, receivers: receivers, result: result, first: nil, count: len(arguments)}
	if call.count > settings.EmptyLength {
		call.first = &arguments[settings.FirstElement]
	}

	return call
}

// hasAsked reports whether the search for shared objects has followed such a call before. It gives the
// same values away and gets the same answer for every function from outside, and there are as many of
// these as ways to a value from outside.
func (flow *programFlow) hasAsked(call outsideCall) bool {
	if flow.given == nil || flow.given.asked[call] {
		return flow.given != nil
	}

	flow.given.asked[call] = true

	return false
}

// runHidden runs a function at a place that does not call it by its arguments: an
// accessor, a callback of the library, a conversion.
func (flow *programFlow) runHidden(
	site *shimast.Node, target *entity, receivers *valueCell, arguments []*valueCell, result *valueCell,
) {
	if target.kind == outsideEntity && flow.hasAsked(newOutsideCall(site, receivers, arguments, result)) {
		return
	}

	call := flow.newCall(site, receivers, result)
	call.arguments = arguments

	if flow.runsLibrary(call, target) {
		return
	}

	flow.enter(call, target)

	if call.unknown || len(call.missing) > settings.EmptyLength {
		flow.undecideOnce(site, !call.unknown, hiddenRun)
	}
}

// hiddenRun is the reason for a place that runs a function which is not known
// without a call in the source.
const hiddenRun = "it runs code that is not known"

// isFollowed reports whether a call has a target that needs no other proof here: its code
// is followed, or code outside of the project gives it.
func (call *callFlow) isFollowed() bool { return call.known || call.outside }

// decide tells the graph why the target or the end of a call is not known.
func (flow *programFlow) decide(call *callFlow) {
	for _, missing := range call.missing {
		if slices.Contains(call.values, missing.target) || !call.isFollowed() {
			flow.undecideOnce(call.site, true, missing.reason)
		}
	}

	if call.unknown || !call.isFollowed() && len(call.missing) == settings.EmptyLength {
		flow.undecideOnce(call.site, false, "the function that it calls is not known")
	}
}

// isRequire reports whether a call of a JavaScript file loads a module: TypeScript
// takes require with a text for an import, unless the project declares the name.
func (flow *programFlow) isRequire(node, callee *shimast.Node) bool {
	if flow.reloads || !looksLikeRequire(node, callee) {
		return false
	}

	symbol := flow.graph.analyzer.checker.GetSymbolAtLocation(callee)

	return symbol == nil || !slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
		return !flow.isForeign(declaration)
	})
}

// looksLikeRequire reports whether a call of a JavaScript file is require with one text.
func looksLikeRequire(node, callee *shimast.Node) bool {
	return node.Kind == shimast.KindCallExpression && node.Flags&shimast.NodeFlagsJavaScriptFile != noFlags &&
		callee.Kind == shimast.KindIdentifier && callee.Text() == "require" &&
		len(node.Arguments()) == singleMember && isWrittenText(node.Arguments()[settings.FirstElement])
}

func isWrittenText(node *shimast.Node) bool {
	return node.Kind == shimast.KindStringLiteral || node.Kind == shimast.KindNoSubstitutionTemplateLiteral
}

// isRequireOnly reports whether the name require stands where it cannot reach the
// cache of the modules: without its entry the code of a module runs again.
func isRequireOnly(name *shimast.Node) bool {
	switch parent := name.Parent; parent.Kind {
	case shimast.KindCallExpression:
		return parent.Expression() == name
	case shimast.KindPropertyAccessExpression:
		return parent.Name().Text() == "resolve" || parent.Name().Text() == "main"
	default:
		return false
	}
}

// foreignName names a function of a package, or a function without a body.
func foreignName(declaration *shimast.Node) string {
	if name := libraryName(declaration); name != "" {
		return name
	}

	return "a function without a body"
}

// libraryName names a function by its declaration: the interface and the member,
// new for a constructor, call for a call of the object itself, or the plain name.
func libraryName(declaration *shimast.Node) string {
	name := ""

	switch declaration.Kind {
	case shimast.KindCallSignature:
		name = "call"
	case shimast.KindConstructSignature, shimast.KindConstructor:
		name = "new"
	case shimast.KindFunctionType, shimast.KindConstructorType, shimast.KindTypeLiteral, shimast.KindParenthesizedType:
		if declaration.Parent != nil {
			return libraryName(declaration.Parent)
		}
	default:
		if declared := declaration.Name(); declared != nil {
			name = nodeText(sourceFileOf(declaration), declared)
		}
	}

	return ownerPrefix(declaration.Parent) + name
}

// globalScope is the name of the block in which a module declares names that are
// known everywhere: declare global.
const globalScope = "global"

// ownerPrefix is the name of the interface, the class or the object type around a
// declaration, followed by a point, or nothing.
func ownerPrefix(owner *shimast.Node) string {
	switch name := ownerName(owner); {
	case name == nil:
		return ""
	case name.Kind == shimast.KindIdentifier || name.Kind == shimast.KindStringLiteral:
		return name.Text() + memberSeparator
	default:
		return nodeText(sourceFileOf(name), name) + memberSeparator
	}
}

func ownerName(owner *shimast.Node) *shimast.Node {
	switch {
	case owner == nil:
		return nil
	case owner.Kind == shimast.KindInterfaceDeclaration || isClass(owner):
		return owner.Name()
	case owner.Kind == shimast.KindTypeLiteral && owner.Parent != nil,
		owner.Kind == shimast.KindModuleBlock && owner.Parent.Name().Text() != globalScope:
		return owner.Parent.Name()
	default:
		return nil
	}
}
