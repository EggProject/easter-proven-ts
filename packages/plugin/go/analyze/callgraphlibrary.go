package analyze

import (
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// callbackRuns stand for all calls that the functions of the library make at one
// place: what their callbacks get, what they give back, and which ones run.
type callbackRuns struct {
	given, returned *valueCell
	entered         map[*entity]bool
}

// enterLibrary runs a function of ECMAScript or of the platform: its callbacks
// get what it gathers, and it can give back all of that. An object of the
// library, such as Math, is no function: the declaration of its member names the
// function that runs.
func (flow *valueFlow) enterLibrary(call *callFlow, target *entity) {
	if !shimast.IsFunctionLike(target.node) {
		return
	}

	name := libraryName(target.node)

	owner, _, _ := strings.Cut(name, memberSeparator)
	if protocols()[owner] {
		call.known = true
		flow.put(call.result, flow.outside)

		return
	}

	behaviour, listed := flow.ending[listedName(name)]
	if listed {
		call.known = true
	} else {
		behaviour = behaving(runsCallbacks).runningOwn().makingSame().naming()
		call.missing = append(call.missing, missingEnd{
			target: target, reason: name + " is not in the list of the functions that end",
		})
	}

	if name == assigningFunction {
		flow.mix(call)
	}

	made := flow.madeBy(call.site)
	made.named = made.named || behaviour.named
	contents := flow.member(made, elementsMember)

	if behaviour.simple {
		flow.put(call.result, made)
	} else {
		flow.put(contents, made)
	}

	given := flow.callbacksAt(call.site, contents).given
	if name == promiseFunction || !listed {
		flow.put(given, flow.resolver(call.site, contents))
	}

	// A callback of a Promise can get everything that is thrown. Any other callback
	// gets what the function holds or makes.
	if strings.HasPrefix(name, promiseTypeName) || !listed {
		flow.move(flow.thrown, given)
	}

	flow.gather(call.receiver, contents, behaviour)
	flow.each(call.receiver, func(held *entity) {
		// Object.keys and Array.from give nothing that is Object or Array.
		if held.kind != libraryEntity || !shimast.IsFunctionLike(held.node) {
			flow.put(contents, held)
		}
	})

	for _, argument := range call.arguments {
		flow.gatherArgument(call, behaviour, argument, contents)
	}

	if behaviour.reveals {
		flow.put(call.result, flow.unknown)
	}

	if name == resolversFunction {
		flow.put(contents, flow.resolver(call.site, contents))
	}

	if behaviour.callbacks == runsCallbacks {
		flow.runCallbacks(call, contents, call.arguments)
	}

	if behaviour.held {
		flow.runCallbacks(call, contents, []*valueCell{contents})
		flow.runMember(call.site, contents, symbolMember("dispose"), noArguments(), newCell())
		flow.runMember(call.site, contents, symbolMember("asyncDispose"), noArguments(), newCell())
	}

	flow.runOwn(call, behaviour, contents)

	if behaviour.deep && !slices.Contains(flow.trees, call.site) {
		flow.trees = append(flow.trees, call.site)
	}

	if behaviour.flattens {
		flow.flatten(call.site)
	}

	if !givesPrimitive(target.node) {
		flow.move(contents, call.result)
	}
}

const (
	// assigningFunction writes the members of its later arguments to the first one.
	assigningFunction = "ObjectConstructor.assign"
	// promiseFunction gives its callback the functions that settle the new Promise.
	promiseFunction = "PromiseConstructor.new"
	// resolversFunction gives these functions back.
	resolversFunction = "PromiseConstructor.withResolvers"
)

// mix gives the members of every argument of Object.assign to the first one, and
// runs the setters of the first one.
func (flow *valueFlow) mix(call *callFlow) {
	for _, argument := range call.arguments {
		flow.each(call.arguments[0], func(target *entity) {
			flow.refuseShared(call.site, target)
			flow.each(argument, func(held *entity) { flow.put(target.copies, held) })
			flow.each(target.setters, func(accessor *entity) {
				flow.runHidden(
					call.site,
					accessor,
					call.arguments[0],
					[]*valueCell{flow.singleValue(flow.outside)},
					newCell(),
				)
			})
		})
	}
}

// madeBy is the object that the library makes at a place. The names of its
// members are not known.
func (flow *valueFlow) madeBy(site *shimast.Node) *entity {
	held, found := flow.made[site]
	if !found {
		held = newEntity(objectEntity, site)
		held.mixed = true
		flow.made[site] = held
	}

	return held
}

// givesPrimitive reports whether a declaration of the library gives a number, a
// text, a boolean or nothing, whatever its arguments are.
func givesPrimitive(declaration *shimast.Node) bool {
	if declaration.Type() == nil {
		return false
	}

	switch declaration.Type().Kind {
	case shimast.KindNumberKeyword, shimast.KindStringKeyword, shimast.KindBooleanKeyword, shimast.KindVoidKeyword,
		shimast.KindBigIntKeyword, shimast.KindTypePredicate:
		return true
	default:
		return false
	}
}

// membersOf adds the members of an entity to a cell, also those that it has from
// other entities.
func (flow *valueFlow) membersOf(held *entity, into *valueCell) {
	flow.family(held, map[*entity]bool{}, func(owner *entity) { flow.move(owner.every, into) })
}

// family tells watch of an entity, and of every entity whose members it has too.
func (flow *valueFlow) family(held *entity, seen map[*entity]bool, watch func(owner *entity)) {
	if seen[held] {
		return
	}

	seen[held] = true

	watch(held)
	flow.each(held.parents, func(parent *entity) { flow.family(parent, seen, watch) })
	flow.each(held.copies, func(copied *entity) { flow.family(copied, seen, watch) })
}

// gather adds the members of the values of a cell to contents, and for a function
// that reads whole trees the members of those members too.
func (flow *valueFlow) gather(value, contents *valueCell, behaviour endingFunction) {
	flow.each(value, func(held *entity) { flow.membersOf(held, contents) })

	if behaviour.deep {
		flow.each(contents, func(held *entity) { flow.membersOf(held, contents) })
	}
}

// gatherArgument adds an argument to what a function of the library holds. A
// function that is called at once is no value of the result.
func (flow *valueFlow) gatherArgument(
	call *callFlow, behaviour endingFunction, argument, contents *valueCell,
) {
	flow.gather(argument, contents, behaviour)
	flow.each(argument, func(held *entity) {
		if held.kind != functionEntity || behaviour.callbacks == keepsCallbacks {
			flow.put(contents, held)
		}
	})

	if behaviour.callbacks != keepsCallbacks {
		return
	}

	flow.each(call.receiver, func(held *entity) {
		kept := flow.member(held, elementsMember)
		flow.move(argument, kept)
		flow.each(argument, func(given *entity) { flow.membersOf(given, kept) })
	})
}

// callbacksAt are the calls of callbacks at a place.
func (flow *valueFlow) callbacksAt(site *shimast.Node, contents *valueCell) *callbackRuns {
	runs, found := flow.callbacks[site]
	if found {
		return runs
	}

	runs = &callbackRuns{given: newCell(), returned: newCell(), entered: map[*entity]bool{}}
	flow.callbacks[site] = runs
	flow.move(contents, runs.given)
	flow.move(flow.settle(site, runs.returned), contents)

	return runs
}

// runCallbacks runs the functions among some values of a call of the library that
// calls them before it returns, or in the queue of microtasks.
func (flow *valueFlow) runCallbacks(call *callFlow, contents *valueCell, callbacks []*valueCell) {
	runs := flow.callbacksAt(call.site, contents)

	for _, argument := range callbacks {
		flow.each(argument, func(held *entity) {
			if !isFunctionValue(held) || runs.entered[held] {
				return
			}

			runs.entered[held] = true
			run := flow.newCall(call.site, runs.returned)
			run.arguments, run.spread, run.receiver = []*valueCell{runs.given}, true, runs.given
			flow.enter(run, held)

			if flow.isCallable(call.site, held) {
				flow.calls = append(flow.calls, run)
			}
		})
	}
}

// isFunctionValue reports whether an entity can be called. An object of the
// library, such as Math, cannot.
func isFunctionValue(held *entity) bool {
	switch held.kind {
	case functionEntity, classEntity, packageEntity, unknownEntity:
		return true
	case libraryEntity:
		return shimast.IsFunctionLike(held.node)
	case objectEntity, outsideEntity, resolverEntity:
		return false
	default:
		return true
	}
}

// isCallable reports whether a value that is given to the library can be a
// function: a value of a package that is declared as a number or an object
// without a call signature is not.
func (flow *valueFlow) isCallable(site *shimast.Node, held *entity) bool {
	if held.kind != packageEntity {
		return true
	}

	checker := flow.graph.analyzer.checker

	return slices.ContainsFunc(site.Arguments(), func(argument *shimast.Node) bool {
		given := checker.GetTypeAtLocation(argument)

		return flow.of(argument).holds[held] && (given == nil || len(shimchecker.Checker_getSignaturesOfType(
			checker, given, shimchecker.SignatureKindCall,
		)) > 0 || given.Flags()&shimchecker.TypeFlagsAnyOrUnknown != 0)
	})
}

// runOwn runs the methods of the project that a function of the library runs on
// what it gets: conversions, accessors, iterators, and what a class that extends
// a class of the library overrides.
func (flow *valueFlow) runOwn(call *callFlow, behaviour endingFunction, contents *valueCell) {
	if behaviour.converts {
		flow.touch(call.site, contents)
	}

	for name := range strings.FieldsSeq(behaviour.calls) {
		if name == thenMethod {
			flow.move(flow.settle(call.site, contents), contents)
		} else {
			flow.runMember(call.site, contents, name, noArguments(), contents)
		}
	}

	flow.convertNumbers(call)

	for _, value := range append([]*valueCell{call.receiver}, call.arguments...) {
		flow.each(value, func(held *entity) { flow.runOverridden(call.site, behaviour, held) })
	}
}

// convertNumbers runs the conversion of an object that an assertion passes as a
// number or a text, such as the index of at: a function of the library converts it.
func (flow *valueFlow) convertNumbers(call *callFlow) {
	if call.spread || call.site.Kind != shimast.KindCallExpression && call.site.Kind != shimast.KindNewExpression {
		return
	}

	checker := flow.graph.analyzer.checker

	for _, argument := range call.site.Arguments() {
		current := checker.GetTypeAtLocation(argument)
		if isPrimitiveType(current) || isAnyType(current) {
			flow.convertValue(call.site, flow.of(argument))
		}
	}
}

// touch runs everything that the library can run on a value that it reads: its
// conversions, its accessors, toJSON and its iterator. What these give is read in
// turn.
func (flow *valueFlow) touch(site *shimast.Node, value *valueCell) {
	if _, isNew := flow.result(site, value, toJSONMember); !isNew {
		return
	}

	flow.convertValue(site, value)
	flow.runMember(site, value, toJSONMember, noArguments(), value)
	flow.move(flow.iterate(site, value), value)
	flow.each(value, func(held *entity) { flow.runGetters(site, held, value) })
}

// runGetters runs all accessors of an entity that give a value.
func (flow *valueFlow) runGetters(site *shimast.Node, held *entity, result *valueCell) {
	flow.family(held, map[*entity]bool{}, func(owner *entity) {
		flow.each(owner.getters, func(accessor *entity) {
			flow.runHidden(site, accessor, flow.singleValue(held), noArguments(), result)
		})
	})
}

// runOverridden runs the members of a class that override a member of the class
// of the library that it extends, and its constructor when the function makes a
// new object of the same class.
func (flow *valueFlow) runOverridden(site *shimast.Node, behaviour endingFunction, held *entity) {
	isStatic := held.kind == classEntity
	if !isStatic && held.kind != objectEntity || !isClass(held.node) ||
		!flow.extendsLibrary(held.node, map[*shimast.Node]bool{}) {
		return
	}

	// Array.from and Promise.all make an object of the class that they are called on.
	if behaviour.species || isStatic {
		flow.runHidden(site, flow.class(held.node).held, newCell(), noArguments(), newCell())
	}

	if !behaviour.overrides && !isStatic {
		return
	}

	for _, member := range held.node.Members() {
		if isStaticMember(member) == isStatic && flow.overridesLibrary(held.node, member) {
			flow.runHidden(
				site, flow.function(member).held, flow.singleValue(held),
				[]*valueCell{flow.singleValue(flow.outside)}, newCell(),
			)
		}
	}
}

// extendsLibrary reports whether a class extends, at any distance, a class of the
// library or something that is not known.
func (flow *valueFlow) extendsLibrary(class *shimast.Node, seen map[*shimast.Node]bool) bool {
	heritage := baseExpression(class)
	if heritage == nil || seen[class] {
		return false
	}

	seen[class] = true
	declarations := flow.declarationsOf(skipOuter(heritage))

	return len(declarations) == settings.EmptyLength || slices.ContainsFunc(
		declarations, func(declaration *shimast.Node) bool {
			return !isClass(declaration) || flow.isForeign(declaration) || flow.extendsLibrary(declaration, seen)
		},
	)
}

// overridesLibrary reports whether a member of a class has the name of a member
// of the class that it extends.
func (flow *valueFlow) overridesLibrary(class, member *shimast.Node) bool {
	if !isCode(member) || member.Kind == shimast.KindConstructor {
		return false
	}

	name, known := flow.memberName(member.Name())
	if !known || strings.HasPrefix(name, symbolPrefix) {
		return true
	}

	checker := flow.graph.analyzer.checker

	extended := baseClause(class)
	if isStaticMember(member) {
		extended = baseExpression(class)
	}

	base := checker.GetTypeAtLocation(extended)

	return base == nil || shimchecker.Checker_getTypeOfPropertyOfType(checker, base, name) != nil
}
