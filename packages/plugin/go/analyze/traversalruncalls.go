package analyze

import (
	"math"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// countCall reports whether the run may nest a further call.
func (run *execution) countCall() bool {
	if run.depth >= settings.ExecutionDepthLimit {
		return false
	}

	run.depth++

	return true
}

func (run *execution) evaluateCall(node *shimast.Node) (executedValue, bool) {
	caller := callerGoesOn
	if run.awaited == node {
		caller = callerWaits
	}

	callee := skipOuter(node.Expression())

	switch {
	case node.AsCallExpression().QuestionDotToken != nil:
		return run.stop()
	case run.isForever(callee):
		return run.evaluateForever(node, caller)
	case callee.Kind == shimast.KindPropertyAccessExpression:
		return run.evaluateMethod(node, callee, caller)
	case callee.Kind == shimast.KindElementAccessExpression && run.analyzer.isIteratorAccess(callee):
		object, known := run.evaluate(callee.Expression())
		if !known {
			return object, false
		}

		return run.iteratorOf(object)
	}

	called, known := run.evaluate(callee)
	if !known {
		return called, false
	}

	arguments, known := run.evaluateAll(node.Arguments())
	if !known {
		return unknownExecuted(), false
	}

	return run.call(called, arguments, caller)
}

func (run *execution) isForever(callee *shimast.Node) bool {
	known, found := run.forever[callee]
	if !found {
		known = run.analyzer.isRunForever(callee)
		run.forever[callee] = known
	}

	return known
}

// call runs a function. An asynchronous one goes on after its first await only
// when its caller waits, so every other call of it stops the run.
func (run *execution) call(called executedValue, arguments []executedValue, caller callerWay) (executedValue, bool) {
	if !called.isFunction() || called.object.function.Body() == nil {
		return run.stop()
	}

	function := called.object.function
	isAsync := function.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags

	if isAsync && !canWaitFor(function, caller) || !run.countCall() {
		return run.stop()
	}

	leave := run.enter(called.object.scope)
	reader, awaited, outer := run.reader, run.awaited, run.caller
	run.reader, run.awaited, run.caller = nil, nil, caller

	defer func() {
		run.depth--
		run.reader, run.awaited, run.caller = reader, awaited, outer

		leave()
	}()

	if last := run.bindParameters(function, arguments); last.kind != endsNormally {
		run.pending = last

		return unknownExecuted(), false
	}

	if makesGenerator(function) {
		generator := newObject(generatorForm)
		generator.function, generator.scope = function, run.scope

		return valueOfObject(generator), true
	}

	return run.returned(run.executeBody(function), isAsync)
}

// canWaitFor reports whether a run can follow an asynchronous function to its end.
func canWaitFor(function *shimast.Node, caller callerWay) bool {
	return !makesGenerator(function) &&
		(caller == callerWaits || !runsOthers([]*shimast.Node{function.Body()}))
}

// returned is the value of a call whose body has ended.
func (run *execution) returned(last completion, isAsync bool) (executedValue, bool) {
	switch {
	case last.kind == endsWithThrow && isAsync:
		return settledValue(last.value, true), true
	case last.kind != endsNormally && last.kind != endsWithReturn:
		run.pending = last

		return unknownExecuted(), false
	case isAsync && !last.value.is(promiseForm):
		return settledValue(last.value, false), true
	default:
		return last.value, true
	}
}

func (run *execution) bindParameters(function *shimast.Node, arguments []executedValue) completion {
	for position, parameter := range function.Parameters() {
		if parameter.AsParameterDeclaration().DotDotDotToken != nil {
			return run.bind(parameter.Name(), listValue(slices.Clone(arguments[min(position, len(arguments)):])))
		}

		if last := run.bindElement(parameter, valueAt(arguments, position)); last.kind != endsNormally {
			return last
		}
	}

	return normalCompletion()
}

// evaluateForever runs the rounds of runForever, for a caller that waits for it.
func (run *execution) evaluateForever(node *shimast.Node, caller callerWay) (executedValue, bool) {
	if caller == callerGoesOn || len(node.Arguments()) != singleArgument {
		return run.stop()
	}

	round, known := run.evaluate(node.Arguments()[settings.FirstArgument])
	if !known {
		return round, false
	}

	open := len(run.traversals)
	run.traversals = append(run.traversals, node)

	defer func() { run.traversals = run.traversals[:open] }()

	for rounds := newRepetition(node); ; {
		if thrown, known := run.awaitRound(rounds, round); !known {
			return thrown, false
		}
	}
}

// awaitRound calls the callback of runForever for a further round, and waits for its
// promise.
func (run *execution) awaitRound(rounds *repetition, round executedValue) (executedValue, bool) {
	if !run.goesOn(rounds) {
		return run.stop()
	}

	settled, known := run.call(round, nil, callerWaits)
	if !known {
		return settled, false
	}

	if !settled.is(promiseForm) {
		return run.stop()
	}

	return run.settle(settled)
}

// iteratorOf is what the method [Symbol.iterator] of an object returns.
func (run *execution) iteratorOf(object executedValue) (executedValue, bool) {
	switch {
	case object.is(listForm) || object.is(setForm):
		return viewValue(object, valuesMethod), true
	case object.is(mapForm):
		return viewValue(object, entriesMethod), true
	case object.is(generatorForm) || object.is(viewForm):
		return object, true
	case object.is(plainForm):
		return run.call(object.object.fields[iteratorField], nil, callerGoesOn)
	default:
		return run.stop()
	}
}

func viewValue(viewed executedValue, view string) executedValue {
	object := newObject(viewForm)
	object.viewed, object.view = &viewed, view

	return valueOfObject(object)
}

// evaluateNew makes a Set, a Map or an error. Every other class stops the run.
func (run *execution) evaluateNew(node *shimast.Node) (executedValue, bool) {
	class := skipOuter(node.Expression())
	if class.Kind != shimast.KindIdentifier || !run.analyzer.isGlobalLibrary(class) {
		return run.stop()
	}

	switch class.Text() {
	case setTypeName:
		return run.fill(node, newObject(setForm))
	case mapTypeName:
		return run.fill(node, newObject(mapForm))
	case errorTypeName, rangeErrorTypeName, typeErrorTypeName:
		_, known := run.evaluateAll(node.Arguments())

		return unknownExecuted(), known
	default:
		return run.stop()
	}
}

// fill gives a new Set or Map the elements of the argument.
func (run *execution) fill(node *shimast.Node, collection *executedObject) (executedValue, bool) {
	arguments := node.Arguments()
	if len(arguments) == settings.EmptyLength {
		return valueOfObject(collection), true
	}

	iterable, known := run.evaluate(arguments[settings.FirstArgument])
	if !known {
		return iterable, false
	}

	last := run.each(arguments[settings.FirstArgument], iterable, func(element executedValue) completion {
		if !collection.add(element) {
			return undecided()
		}

		return normalCompletion()
	})
	if last.kind != endsNormally {
		run.pending = last

		return unknownExecuted(), false
	}

	return valueOfObject(collection), true
}

// An entry of a Map is an array with its key and its content.
const (
	keyOfEntry     = 0
	contentOfEntry = 1
	partsOfEntry   = 2
)

// add adds an element to a Set, or an entry to a Map. It reports false when the entry or
// the keys are not known.
func (object *executedObject) add(element executedValue) bool {
	if object.kind != mapForm {
		return object.set(element, element)
	}

	return element.is(listForm) && len(element.object.elements) == partsOfEntry &&
		object.set(element.object.elements[keyOfEntry], element.object.elements[contentOfEntry])
}

// set adds an entry or replaces the content of the one that has the key. It
// reports whether the keys are known.
func (object *executedObject) set(key, content executedValue) bool {
	if key.kind == numberKind && key.number == settings.Zero {
		// The key -0 becomes 0.
		key.number = settings.Zero
	}

	entry, known := object.find(key)
	if !known {
		return false
	}

	if entry != nil {
		entry.content = content

		return true
	}

	object.entries = append(object.entries, &executedEntry{key: key, content: content, isRemoved: false})

	return true
}

// evaluateMethod calls a method: of an object that the run made, or a function of
// the standard library.
func (run *execution) evaluateMethod(node, callee *shimast.Node, caller callerWay) (executedValue, bool) {
	name := callee.Name().Text()

	owner := skipOuter(callee.Expression())
	if owner.Kind == shimast.KindIdentifier && run.analyzer.isGlobalLibrary(owner) {
		return run.callStatic(node, owner.Text()+"."+name)
	}

	object, known := run.evaluate(callee.Expression())
	if !known {
		return object, false
	}

	arguments, known := run.evaluateAll(node.Arguments())
	if !known {
		return unknownExecuted(), false
	}

	if object.is(plainForm) {
		return run.call(object.object.fields[name], arguments, caller)
	}

	return run.callKnown(callee, object, arguments)
}

// callKnown calls a method of an array, a Set or a Map.
func (run *execution) callKnown(
	callee *shimast.Node,
	object executedValue,
	arguments []executedValue,
) (executedValue, bool) {
	if object.kind != objectKind || !run.countStep(len(object.object.elements)+len(object.object.entries)) {
		return run.stop()
	}

	method, found := run.methods(callee, object)[callee.Name().Text()]
	if !found {
		return run.stop()
	}

	return method(arguments)
}

// callStatic calls a function of an object of the standard library, such as
// Array.from.
func (run *execution) callStatic(node *shimast.Node, name string) (executedValue, bool) {
	arguments := node.Arguments()

	switch name {
	case "Array.from":
		return run.collect(arguments)
	case "console.log", "console.info", "console.warn", "console.error", "console.debug":
		_, known := run.evaluateAll(arguments)

		return undefinedValue(), known
	case "Promise.resolve":
		return run.resolved(arguments)
	default:
		return run.callMath(arguments, name)
	}
}

// resolved is Promise.resolve.
func (run *execution) resolved(arguments []*shimast.Node) (executedValue, bool) {
	evaluated, known := run.evaluateAll(arguments)
	if !known {
		return unknownExecuted(), false
	}

	content := valueAt(evaluated, settings.FirstArgument)
	if content.is(promiseForm) {
		return content, true
	}

	return settledValue(content, false), true
}

// callMath calls a function of Math that Go calculates alike.
func (run *execution) callMath(arguments []*shimast.Node, name string) (executedValue, bool) {
	single := map[string]func(float64) float64{
		"Math.floor": math.Floor, "Math.ceil": math.Ceil, "Math.trunc": math.Trunc, "Math.abs": math.Abs,
	}
	joined := map[string]func(left, right float64) float64{"Math.max": math.Max, "Math.min": math.Min}

	evaluated, known := run.evaluateAll(arguments)
	if !known {
		return unknownExecuted(), false
	}

	isKnown := len(evaluated) > settings.EmptyLength &&
		!slices.ContainsFunc(evaluated, func(argument executedValue) bool {
			return argument.kind != numberKind
		})
	if !isKnown {
		return run.stop()
	}

	result := evaluated[settings.FirstArgument].number

	if calculate, found := single[name]; found && len(evaluated) == singleArgument {
		return numberValue(calculate(result)), true
	}

	calculate, found := joined[name]
	if !found {
		return run.stop()
	}

	for _, argument := range evaluated[singleArgument:] {
		result = calculate(result, argument.number)
	}

	return numberValue(result), true
}

// collect is Array.from.
func (run *execution) collect(arguments []*shimast.Node) (executedValue, bool) {
	evaluated, known := run.evaluateAll(arguments)
	if !known || len(evaluated) == settings.EmptyLength {
		return run.stop()
	}

	var elements []executedValue

	read := func(element executedValue) completion {
		elements = append(elements, element)

		return normalCompletion()
	}
	index := settings.FirstElement

	if len(evaluated) > singleArgument {
		read = run.mapped(evaluated[settings.SecondArgument], &index, read)

		if evaluated[settings.SecondArgument].isFunction() {
			counted := run.count(&index)
			defer counted()
		}
	}

	last := run.each(arguments[settings.FirstArgument], evaluated[settings.FirstArgument], read)
	if last.kind != endsNormally {
		run.pending = last

		return unknownExecuted(), false
	}

	return listValue(elements), true
}

// mapped gives a reader what a function makes of each element and of its index.
func (run *execution) mapped(
	function executedValue,
	index *int,
	read func(element executedValue) completion,
) func(element executedValue) completion {
	return func(element executedValue) completion {
		made, known := run.call(function, []executedValue{element, numberValue(float64(*index))}, callerGoesOn)
		if !known {
			return run.pending
		}

		*index++

		return read(made)
	}
}

// executedMethod is a method of an object that a run made.
type executedMethod = func(arguments []executedValue) (executedValue, bool)

// methods are the methods of an array, a Set or a Map that an execution knows.
func (run *execution) methods(callee *shimast.Node, object executedValue) map[string]executedMethod {
	found := map[string]executedMethod{}

	for _, view := range []string{keysMethod, valuesMethod, entriesMethod} {
		found[view] = func([]executedValue) (executedValue, bool) { return viewValue(object, view), true }
	}

	switch object.object.kind {
	case listForm:
		found[pushMethod] = func(arguments []executedValue) (executedValue, bool) {
			object.object.elements = append(object.object.elements, arguments...)

			return numberValue(float64(len(object.object.elements))), true
		}
		found[unshiftMethod] = func(arguments []executedValue) (executedValue, bool) {
			object.object.elements = append(slices.Clone(arguments), object.object.elements...)

			return numberValue(float64(len(object.object.elements))), true
		}
		found[popMethod] = func([]executedValue) (executedValue, bool) { return object.object.takeLast(), true }
		found[shiftMethod] = func([]executedValue) (executedValue, bool) { return object.object.takeFirst(), true }
	case setForm, mapForm:
		run.addKeyedMethods(found, callee, object)
	default:
		return nil
	}

	return found
}

// takeFirst removes the first element of an array and returns it.
func (object *executedObject) takeFirst() executedValue {
	taken := valueAt(object.elements, settings.FirstElement)
	object.elements = slices.Clone(object.elements[min(singleMember, len(object.elements)):])

	return taken
}

// takeLast removes the last element of an array and returns it.
func (object *executedObject) takeLast() executedValue {
	if len(object.elements) == settings.EmptyLength {
		return undefinedValue()
	}

	last := len(object.elements) - singleMember
	taken := object.elements[last]
	object.elements = object.elements[:last]

	return taken
}

// addKeyedMethods adds the methods of a Set or a Map.
func (run *execution) addKeyedMethods(
	found map[string]executedMethod,
	callee *shimast.Node,
	object executedValue,
) {
	collection := object.object

	found[hasMethod] = run.withEntry(collection, isEntry)
	found["delete"] = run.withEntry(collection, removeEntry)
	found["clear"] = func([]executedValue) (executedValue, bool) {
		for _, entry := range collection.entries {
			entry.isRemoved = true
		}

		return undefinedValue(), true
	}
	found[forEachMethod] = func(arguments []executedValue) (executedValue, bool) {
		return run.visitEntries(callee.Expression(), object, arguments)
	}

	if collection.kind == mapForm {
		found[getMethod] = run.withEntry(collection, readEntry)
		found["set"] = run.settingEntry(object)
	} else {
		found[addMethod] = run.settingEntry(object)
	}
}

// withEntry is a method that uses the entry with the key that it gets.
func (run *execution) withEntry(
	collection *executedObject,
	use func(entry *executedEntry) executedValue,
) executedMethod {
	return func(arguments []executedValue) (executedValue, bool) {
		if len(arguments) != singleArgument {
			return run.stop()
		}

		entry, known := collection.find(arguments[settings.FirstArgument])
		if !known {
			return run.stop()
		}

		return use(entry), true
	}
}

func isEntry(entry *executedEntry) executedValue { return booleanValue(entry != nil) }

func removeEntry(entry *executedEntry) executedValue {
	if entry != nil {
		entry.isRemoved = true
	}

	return booleanValue(entry != nil)
}

func readEntry(entry *executedEntry) executedValue {
	if entry == nil {
		return undefinedValue()
	}

	return entry.content
}

// settingEntry is add of a Set and set of a Map.
func (run *execution) settingEntry(object executedValue) executedMethod {
	return func(arguments []executedValue) (executedValue, bool) {
		if len(arguments) == settings.EmptyLength ||
			!object.object.set(arguments[settings.FirstArgument], arguments[len(arguments)-singleArgument]) {
			return run.stop()
		}

		return object, true
	}
}

// visitEntries is forEach of a Set or a Map.
func (run *execution) visitEntries(
	place *shimast.Node,
	object executedValue,
	arguments []executedValue,
) (executedValue, bool) {
	if len(arguments) != singleArgument {
		return run.stop()
	}

	last := run.eachVisited(place, object, func(key, content executedValue) completion {
		_, known := run.call(
			arguments[settings.FirstArgument], []executedValue{content, key, object}, callerGoesOn,
		)
		if !known {
			return run.pending
		}

		return normalCompletion()
	})
	if last.kind != endsNormally {
		run.pending = last

		return unknownExecuted(), false
	}

	return undefinedValue(), true
}

// eachVisited gives the key and the content of every entry to a function.
func (run *execution) eachVisited(
	place *shimast.Node,
	object executedValue,
	visit func(key, content executedValue) completion,
) completion {
	return run.each(place, viewValue(object, entriesMethod), func(entry executedValue) completion {
		return visit(entry.object.elements[keyOfEntry], entry.object.elements[contentOfEntry])
	})
}
