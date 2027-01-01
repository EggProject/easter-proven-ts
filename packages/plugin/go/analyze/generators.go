package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// makesGenerator reports whether a call of a function only makes an iterator,
// whose steps run its body.
func makesGenerator(function *shimast.Node) bool {
	return function.BodyData() != nil && function.BodyData().AsteriskToken != nil
}

// calledGenerator is the generator of the project that a call makes, or nil when
// another function could run or the node is no call, such as the pattern [first].
func (analyzer *Analyzer) calledGenerator(call *shimast.Node) *shimast.Node {
	if call.Kind != shimast.KindCallExpression {
		return nil
	}

	callee := skipOuter(call.Expression())

	function := analyzer.functionValue(callee)
	if function == nil {
		function = analyzer.ownMethod(callee)
	}

	if function == nil {
		function = analyzer.methodOfOwnObject(callee)
	}

	if function == nil || !makesGenerator(function) {
		return nil
	}

	return function
}

// methodOfOwnObject is the only function that a member such as box.items stands for when the
// program makes every object that can stand in front of it, or nil. An object from outside of the
// program can have another method under this name, and so can one of a class that such code extends.
func (analyzer *Analyzer) methodOfOwnObject(callee *shimast.Node) *shimast.Node {
	if !isMemberAccess(callee) || callee.Flags&shimast.NodeFlagsOptionalChain != noFlags ||
		analyzer.recursion == nil || !analyzer.makesEvery(callee.Expression()) {
		return nil
	}

	functions := analyzer.objectsOf(callee)
	if len(functions) != singleMember || functions[settings.FirstElement].kind != functionEntity {
		return nil
	}

	return functions[settings.FirstElement].node
}

// makesEvery reports whether the program itself makes every object that an expression can stand
// for, and keeps it from all other code, which could give it another method.
func (analyzer *Analyzer) makesEvery(expression *shimast.Node) bool {
	object := analyzer.constantObject(skipOuter(expression))
	if object.Kind == shimast.KindNewExpression {
		return analyzer.makesOwnObject(object)
	}

	objects := analyzer.objectsOf(expression)

	return len(objects) > settings.EmptyLength && !slices.ContainsFunc(objects, func(made *entity) bool {
		return made.kind != objectEntity || made.origin != nil || analyzer.canPublish(made)
	})
}

// ownIterator is the method [Symbol.iterator] of a new object of a class of the
// project, or nil. Only new names the class for certain: another value of its
// type can have another method.
func (analyzer *Analyzer) ownIterator(expression *shimast.Node) *shimast.Node {
	if expression.Kind != shimast.KindNewExpression || !analyzer.makesOwnObject(expression) {
		return nil
	}

	member := analyzer.checker.GetPropertyOfType(
		analyzer.checker.GetTypeAtLocation(expression),
		shimchecker.Checker_getPropertyNameForKnownSymbolName(analyzer.checker, "iterator"),
	)
	if member == nil || len(member.Declarations()) != singleDeclaration {
		return nil
	}

	method := member.Declarations()[settings.FirstElement]
	if method.Kind != shimast.KindMethodDeclaration || method.Body() == nil ||
		!analyzer.isProjectFile(sourceFileOf(method)) {
		return nil
	}

	return method
}

// endOfIterator is why the iterator that a method returns may not end: the
// generator itself, or each value that the method returns.
func (search *traversalSearch) endOfIterator(method *shimast.Node) string {
	if makesGenerator(method) {
		return search.endOfGenerator(method, nil)
	}

	reason, returns := "", false

	holdsOutsideFunctions(method.Body(), func(node *shimast.Node) bool {
		if node.Kind == shimast.KindReturnStatement {
			returns = true

			if node.Expression() == nil {
				reason = unknownIterator
			} else {
				reason = search.endOf(node.Expression())
			}
		}

		return reason != ""
	})

	if !returns {
		return unknownIterator
	}

	return reason
}

// endOfGenerator is why a generator that is read to its end may not end, or ""
// when it does: every loop of it comes to its end, and every iterable that it
// passes on. The code that reads it runs at each yield, and its parameters stand
// for the arguments of the call, or for values that are not known without one.
func (search *traversalSearch) endOfGenerator(function, call *shimast.Node) string {
	name := functionName(function)

	if search.generators[function] {
		if search.analyzer.endsAgain(function, call) {
			return ""
		}

		return "the generator " + name + " starts itself again, so its elements may never come to an end"
	}

	inner := *search
	inner.generators = map[*shimast.Node]bool{function: true}
	maps.Copy(inner.generators, search.generators)

	inner.lent = search.withArguments(function, call)
	inner.others = search.others || function.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags &&
		search.analyzer.runsOthers([]*shimast.Node{function.Body()}, nil)

	reason := ""

	holdsOutsideFunctions(function.Body(), func(node *shimast.Node) bool {
		reason = inner.endOfPart(node)

		return reason != ""
	})

	if reason == "" {
		return ""
	}

	return "the generator " + name + " may never end: " + reason
}

// endsAgain reports whether a generator that starts itself again in its body ends there too:
// the recursion is proven to end, and each argument is one for which the loops of the body
// were judged already, or to which no reader can add.
func (analyzer *Analyzer) endsAgain(function, call *shimast.Node) bool {
	part := analyzer.recursion.graph.component(function)
	if part == nil || call == nil {
		return false
	}

	// A walk that gives an element before each call needs a value without a cycle only when a
	// reader goes to its end.
	wasRead := analyzer.recursion.readToEnd[part]
	analyzer.recursion.readToEnd[part] = true

	if ends, _ := analyzer.recursion.wouldEnd(part); !ends {
		analyzer.recursion.readToEnd[part] = wasRead

		return false
	}

	arguments, isKnown := analyzer.argumentsGiven(call)

	return isKnown && slices.ContainsFunc(part.runs, func(run graphRun) bool {
		return run.direct && run.code == function && run.site == call &&
			!slices.ContainsFunc(parametersOf(function), func(parameter *shimast.Node) bool {
				return !analyzer.keepsLoops(run, parameter, arguments)
			})
	})
}

// keepsLoops reports whether a generator that gets an argument again can loop over it as over
// the first one: it is the same value, a number or a text, a new list, a node to which a walk goes on
// from the first one, or a part of the first one that nothing in the program changes.
func (analyzer *Analyzer) keepsLoops(run graphRun, parameter *shimast.Node, arguments []*shimast.Node) bool {
	position := slices.Index(parametersOf(run.code), parameter)
	if position >= len(arguments) || isRestParameter(parameter) {
		return false
	}

	argument := arguments[position]
	if analyzer.arePrimitive([]*shimast.Node{argument}) || analyzer.isListMadeHere(argument) {
		return true
	}

	// The emitted code counts the loops over the nodes of a page, whoever changes them.
	if step := analyzer.structures.pageArc(run, parameter); step != nil && step.from == parameter {
		return true
	}

	arc := analyzer.structures.arcInto(run, parameter)

	return arc != nil && arc.from == parameter && analyzer.structures.unchangedNames(arc.names) == nil
}

// withArguments adds the parameters of a function that stand for the arguments
// of a call. What an earlier call gave to them holds no longer.
func (search *traversalSearch) withArguments(function, call *shimast.Node) map[*shimast.Symbol]*shimast.Node {
	lent := map[*shimast.Symbol]*shimast.Node{}
	maps.Copy(lent, search.lent)

	for _, parameter := range function.Parameters() {
		delete(lent, parameter.Symbol())

		if call == nil || parameter.Symbol() == nil || parameter.Name().Kind != shimast.KindIdentifier {
			continue
		}

		if given, isKnown := search.analyzer.valueGiven(call, parameter); isKnown && given != nil {
			lent[parameter.Symbol()] = given
		}
	}

	return lent
}

// endOfPart is why a part of a generator may not end: a loop or a yield*.
func (search *traversalSearch) endOfPart(node *shimast.Node) string {
	switch {
	case node.Kind == shimast.KindYieldExpression && node.AsYieldExpression().AsteriskToken != nil:
		inner := *search
		inner.reader = nil

		return inner.endOf(node.Expression())
	case !isLoop(node) || search.analyzer.leavesFirstRound(node) || search.analyzer.endingLoops[node]:
		return ""
	case node.Kind == shimast.KindForOfStatement && !search.analyzer.waitsForInput(node):
		inner := *search
		inner.others = search.others || isForAwait(node)
		inner.code = append(slices.Clone(search.code), codeOfRound(node)...)
		inner.present, inner.reader = nil, nil

		return inner.endOf(node.Expression())
	default:
		return search.analyzer.endOfLoop(node)
	}
}

// endOfLoop is why a loop may not end, or "" when it does.
func (analyzer *Analyzer) endOfLoop(loop *shimast.Node) string {
	if analyzer.endingLoops[loop] || analyzer.structures.ofLoop(loop).isEnded {
		return ""
	}

	return "nothing proves that its loop at " + analyzer.location(sourceFileOf(loop), loop) + " ends"
}

// yieldsInEveryRound reports whether every round of a loop that another one
// follows gives an element to the reader of the generator. Such a loop need not
// end: each step of the generator does, and the reader has to stop.
func (analyzer *Analyzer) yieldsInEveryRound(loop *shimast.Node) bool {
	function := outerFunction(loop)

	return function != nil && makesGenerator(function) && analyzer.inEveryRound(loop, analyzer.givesElement)
}

// generatorLoopEnds reports whether a loop belongs directly to a generator and every
// step of the generator through it is proven to end. It decides two cases: every
// round that another one follows gives an element, or the loop reads a value to
// which neither its own code nor a reader in the program can add. Every other
// loop is not decided here and has to end by the rules for all loops. A loop
// without an end is right only for a reader that stops, so this is no answer to
// the question whether the generator can be read to its end: endOfGenerator asks
// that for each reader.
func (prover *prover) generatorLoopEnds(loop *shimast.Node) bool {
	analyzer := prover.analyzer

	function := outerFunction(loop)
	if !isLoop(loop) || function == nil || !makesGenerator(function) {
		return false
	}

	isEnding := prover.endsByMeasure(loop, nil)
	endsForProgram := isEnding

	if !isEnding {
		given := prover.numbersGiven(function)
		endsForProgram = len(given) > settings.EmptyLength && prover.endsByMeasure(loop, given)
	}

	analyzer.noteEnd(loop, endsForProgram)

	return isEnding || endsForProgram && !analyzer.isCalledOutside(function) || analyzer.yieldsInEveryRound(loop) ||
		analyzer.endsForEveryReader(loop, function)
}

// noteEnd remembers whether a value of a loop ends it. A loop that is judged in more than
// one state, such as one in a finally block, has to end from each of them.
func (analyzer *Analyzer) noteEnd(loop *shimast.Node, isEnding bool) {
	before, isJudged := analyzer.endingLoops[loop]
	analyzer.endingLoops[loop] = isEnding && (before || !isJudged)
}

// endsByMeasure reports whether the loop that the prover runs ends by the rules for
// all loops, with what else is known about its values: then the generator can be read to its end
// as well.
func (prover *prover) endsByMeasure(loop *shimast.Node, given []smt.Term) bool {
	if loop.Kind == shimast.KindForInStatement {
		return prover.endOfKeys(loop, loop.Expression()).reason == ""
	}

	if len(prover.loops) == settings.EmptyLength ||
		loop.Kind == shimast.KindForOfStatement && !prover.analyzer.mayReadWithoutEnd(loop) {
		return false
	}

	current := *prover.loops[len(prover.loops)-singleMember]
	current.entryPath, current.endPath = slices.Concat(current.entryPath, given), slices.Concat(current.endPath, given)

	if !prover.movesList(loop) && !prover.hasMeasure(&current, loop) {
		return false
	}

	prover.analyzer.noteLimits(loop)

	return true
}

// numbersGiven is what holds for the parameters of a generator that are numbers: each of them has
// one of the values that the calls in the program give, as in range(3) and range(list.length). It
// is empty when one of these calls is not known. A call outside of the program can give Infinity.
// This is the propagation of constants over calls
// (https://pages.cs.wisc.edu/~fischer/cs701.f14/INTERPROCEDURAL-ANALYSIS-AUX/SummaryFns.html).
func (prover *prover) numbersGiven(function *shimast.Node) []smt.Term {
	var given []smt.Term

	for _, parameter := range parametersOf(function) {
		if number, isNumber := prover.numberOf(parameter.Symbol()); isNumber {
			given = append(given, prover.analyzer.valuesGiven(function, parameter, number)...)
		}
	}

	return given
}

// numberOf is the number that a variable holds, and whether it is one for certain.
func (prover *prover) numberOf(symbol *shimast.Symbol) (smt.Term, bool) {
	known, isKnown := prover.state.get(symbol)

	return known.term, isKnown && known.isScalar() && !known.mayBeAbsent() && known.term.Sort == smt.Float
}

// valuesGiven says that the number of a parameter is one of those that the calls give, or nothing
// when a call is not known.
func (analyzer *Analyzer) valuesGiven(function, parameter *shimast.Node, number smt.Term) []smt.Term {
	var values []smt.Term

	isKnown := analyzer.everyReader(function, map[*shimast.Node]bool{}, func(call *shimast.Node) bool {
		argument, isGiven := analyzer.valueGiven(call, parameter)
		if !isGiven || argument == nil {
			return false
		}

		value, isBounded := analyzer.numberGiven(argument, number)
		if !slices.Contains(values, value) {
			values = append(values, value)
		}

		return isBounded
	})
	if !isKnown || len(values) == settings.EmptyLength {
		return nil
	}

	return []smt.Term{smt.Or(values...)}
}

// numberGiven is what an argument says about the parameter that gets it: its value, the range of
// a length, or the condition of its type.
func (analyzer *Analyzer) numberGiven(argument *shimast.Node, parameter smt.Term) (smt.Term, bool) {
	argument = skipOuter(argument)

	if number, isFinite := analyzer.finiteNumber(argument); isFinite {
		return smt.And(
			smt.Compare(settings.GreaterOrEqual, parameter, smt.Number(number)),
			smt.Compare(settings.LessOrEqual, parameter, smt.Number(number)),
		), true
	}

	if analyzer.readsSize(argument) {
		return smt.And(
			smt.IsInteger(parameter), smt.Compare(settings.GreaterOrEqual, parameter, smt.Number(settings.Zero)),
			smt.Compare(settings.LessOrEqual, parameter, smt.Number(smt.LargestSafeInteger)),
		), true
	}

	if condition := analyzer.checkedCondition(argument); condition != nil {
		return smt.ApplyPredicate(condition, parameter), true
	}

	return parameter, false
}

// mayReadWithoutEnd reports whether a loop is a for...of statement whose elements are not
// proven to come to an end, so that a value of the loop has to end it.
func (analyzer *Analyzer) mayReadWithoutEnd(loop *shimast.Node) bool {
	return loop.Kind == shimast.KindForOfStatement && !isForAwait(loop) &&
		analyzer.endOfTraversal(analyzer.loopTraversal(sourceFileOf(loop), loop)) != ""
}

// endsForEveryReader reports whether every step of a generator through a for...of
// statement ends, and with it the loop, for every reader in the program.
func (analyzer *Analyzer) endsForEveryReader(loop, function *shimast.Node) bool {
	if loop.Kind != shimast.KindForOfStatement || isForAwait(loop) ||
		analyzer.endOfTraversal(analyzer.loopTraversal(sourceFileOf(loop), loop)) != "" {
		return false
	}

	viewed, _ := analyzer.viewOf(loop.Expression())

	return analyzer.makesCollection(viewed) ||
		analyzer.collectionOf(analyzer.checker.GetTypeAtLocation(viewed)) == fixedCollection ||
		analyzer.isBeyondReaders(viewed) ||
		analyzer.knownReadersEnd(function)
}

// isBeyondReaders reports whether no reader of a generator can add an element to a
// value: a constant of a module that nothing makes larger, or one of the generator
// that nothing else holds.
func (analyzer *Analyzer) isBeyondReaders(viewed *shimast.Node) bool {
	root := analyzer.rootOf(viewed)
	if root.symbol == nil || root.isPath {
		return false
	}

	return root.origin == moduleOrigin && analyzer.neverGrows(root.symbol) ||
		analyzer.isHeldAlone(root)
}

// everyReaderEnds reports whether every reader of a generator in the program is known
// and is proven to come to its end, with the code that it runs between two elements.
// A reader outside of the program is asked for nothing: when it adds an element after
// each one that it gets, the loop without an end is its own.
func (analyzer *Analyzer) everyReaderEnds(function *shimast.Node, visited map[*shimast.Node]bool) bool {
	return analyzer.everyReader(function, visited, func(call *shimast.Node) bool {
		// A generator that reads it has readers of its own.
		around := outerFunction(call)
		if around != nil && makesGenerator(around) && !analyzer.everyReaderEnds(around, visited) {
			return false
		}

		return analyzer.readEnds(call, withOuter(call).Parent)
	})
}

// isReadOnlyOutside reports whether only another program reads a generator: no code of
// this one does, but for generators that pass its elements on and that only another
// program reads.
func (analyzer *Analyzer) isReadOnlyOutside(function *shimast.Node, visited map[*shimast.Node]bool) bool {
	return analyzer.everyReader(function, visited, func(call *shimast.Node) bool {
		passed, around := withOuter(call).Parent, outerFunction(call)

		return passed.Kind == shimast.KindYieldExpression && makesGenerator(around) &&
			analyzer.isReadOnlyOutside(around, visited)
	})
}

// everyReader reports whether every mention of a generator in the program is a call that
// is accepted, or an import or an export of its name. It asks each generator once.
func (analyzer *Analyzer) everyReader(
	function *shimast.Node, visited map[*shimast.Node]bool, accepts func(call *shimast.Node) bool,
) bool {
	if visited[function] {
		return true
	}

	visited[function] = true

	if function.Kind == shimast.KindMethodDeclaration {
		return analyzer.everyCallOfMethod(function, accepts)
	}

	if call := callOfWhole(function); call != nil && function.Name() == nil {
		return accepts(call)
	}

	return analyzer.everyCallOfNamed(function, accepts)
}

// everyCallOfNamed is everyReader for a function that a declaration or a constant names.
func (analyzer *Analyzer) everyCallOfNamed(function *shimast.Node, accepts func(call *shimast.Node) bool) bool {
	declaration := declarationOfFunction(function)
	if declaration == nil || declaration.Symbol() == nil || declaration != function && function.Name() != nil {
		return false
	}

	return analyzer.everyMention(declaration.Symbol(), func(mention *shimast.Node) bool {
		call := callOfWhole(mention)

		return mention.Parent == declaration || isModuleName(mention) || call != nil && accepts(call)
	})
}

// callOfWhole is the call whose callee is an expression, or nil.
func callOfWhole(callee *shimast.Node) *shimast.Node {
	whole := withOuter(callee)
	if whole.Parent == nil || whole.Parent.Kind != shimast.KindCallExpression || whole.Parent.Expression() != whole {
		return nil
	}

	return whole.Parent
}

// everyCallOfMethod is everyReader for a method. Each call of a method with this name counts, and
// the call graph has the calls that do not name it, as in box[key]().
func (analyzer *Analyzer) everyCallOfMethod(method *shimast.Node, accepts func(call *shimast.Node) bool) bool {
	if analyzer.recursion == nil || method.Name().Kind == shimast.KindComputedPropertyName {
		return false
	}

	calls := map[*shimast.Node]bool{}

	return analyzer.everyNaming(method.Name(), func(name *shimast.Node) bool {
		return declaresName(name) || isCalledName(name, func(call *shimast.Node) bool {
			calls[call] = true

			return accepts(call)
		})
	}) && !slices.ContainsFunc(analyzer.graphRuns().callersOf(method), func(run graphRun) bool {
		return !run.direct || !calls[run.site]
	})
}

// isCalledOutside reports whether code outside of the program can call a function.
func (analyzer *Analyzer) isCalledOutside(function *shimast.Node) bool {
	declaration := declarationOfFunction(function)

	return function.Kind == shimast.KindMethodDeclaration ||
		declaration != nil && analyzer.isVisibleOutside(declaration)
}

// isModuleName reports whether a name only stands in an import or an export. Code that
// uses the value under the new name names it there.
func isModuleName(name *shimast.Node) bool {
	switch name.Parent.Kind {
	case shimast.KindImportSpecifier, shimast.KindExportSpecifier, shimast.KindImportClause,
		shimast.KindExportAssignment:
		return true
	default:
		return false
	}
}

// readsAtOnce reports whether a call or a new reads an iterable to its end before it returns. Many
// other functions of the library, such as Iterator.from, only keep it for a later reader.
func (analyzer *Analyzer) readsAtOnce(call *shimast.Node) bool {
	if call.Kind == shimast.KindNewExpression {
		return analyzer.copiesElements(skipOuter(call.Expression()))
	}

	return call.Kind == shimast.KindSpreadElement || slices.Contains([]string{
		"ArrayConstructor.from", "ObjectConstructor.fromEntries", "ObjectConstructor.groupBy", "MapConstructor.groupBy",
		"PromiseConstructor.all", "PromiseConstructor.allSettled", "PromiseConstructor.any", "PromiseConstructor.race",
	}, analyzer.libraryCall(call))
}

// yieldsToReaders reports whether the program shows all code that runs at a yield of the generator
// around a loop until its next step, and searches it: what the readers of the generator run between
// two elements. A reader that is a generator itself runs its own readers there too. For a loop that
// has to end, a reader outside of the program is asked for nothing (everyReaderEnds), and what such
// a reader changes is checked like everything that only other code can do.
func (found *growth) yieldsToReaders(node *shimast.Node) bool {
	generator := outerFunction(node)
	if node.AsYieldExpression().AsteriskToken != nil || found.isHidden || generator == nil {
		return false
	}

	codes, isKnown := found.analyzer.codeOfReaders(generator, generator, map[*shimast.Node]bool{})
	if !isKnown {
		return false
	}

	// What the readers name was there before the generator started, or belongs to another call.
	found.isHidden = true

	for _, code := range codes {
		found.inReader(code)
	}

	found.isHidden = false

	for symbol := range found.enlarged {
		found.captured[symbol] = true
	}

	return !slices.ContainsFunc(codes, func(code *shimast.Node) bool { return found.isSearched(outerFunction(code)) })
}

// inReader searches code that a reader runs between two elements.
func (found *growth) inReader(code *shimast.Node) {
	function := skipOuter(code)
	found.readers = append(found.readers, code)

	switch {
	case found.analyzer.isFunctionFromElsewhere(code):
		found.unknown = true
	case isFunctionExpression(function):
		found.inFunction(function)
	default:
		found.search(code)
	}

	if code.Kind != shimast.KindVariableDeclarationList && isLoop(code.Parent) &&
		assignedExpression(code.Parent) == code {
		forEachTarget(code, found.inTarget)
	}
}

// codeOfReaders is the code that the readers of a generator in the program run between two
// elements, and whether all of it is known. Code that waits lets everything else run, and the
// generator around the loop, first, may not read itself.
func (analyzer *Analyzer) codeOfReaders(
	generator, first *shimast.Node, visited map[*shimast.Node]bool,
) ([]*shimast.Node, bool) {
	var codes []*shimast.Node

	isKnown := generator.ModifierFlags()&shimast.ModifierFlagsAsync == noFlags &&
		analyzer.everyReader(generator, visited, func(call *shimast.Node) bool {
			code, isRead := analyzer.codeOfReader(call)
			codes = append(codes, code...)

			around := outerFunction(call)
			if !isRead || analyzer.runsOthers(code, nil) || around == first {
				return false
			}

			isPassedOn := withOuter(call).Parent.Kind == shimast.KindYieldExpression ||
				slices.ContainsFunc(code, holdsYield)
			if !isPassedOn {
				return true
			}

			further, isKnown := analyzer.codeOfReaders(around, first, visited)
			codes = append(codes, further...)

			return isKnown
		})

	return codes, isKnown
}

// codeOfReader is the code that the reader of a generator runs between two elements.
func (analyzer *Analyzer) codeOfReader(call *shimast.Node) ([]*shimast.Node, bool) {
	place := withOuter(call).Parent

	switch place.Kind {
	case shimast.KindForOfStatement:
		return codeOfRound(place), !isForAwait(place)
	case shimast.KindYieldExpression:
		return nil, true
	case shimast.KindVariableDeclaration:
		return []*shimast.Node{place.Name()}, place.Name().Kind == shimast.KindArrayBindingPattern
	case shimast.KindSpreadElement, shimast.KindCallExpression, shimast.KindNewExpression:
		found := analyzer.traversalsOf(sourceFileOf(call), place)
		position := slices.IndexFunc(found, func(read *traversal) bool { return skipOuter(read.iterable) == call })

		if position == notFound || found[position].waits || found[position].isShared || !analyzer.readsAtOnce(place) {
			return nil, false
		}

		return found[position].code, true
	default:
		return nil, false
	}
}

// readEnds reports whether what stands around the call of a generator reads it and
// comes to its end.
func (analyzer *Analyzer) readEnds(call, place *shimast.Node) bool {
	file := sourceFileOf(call)

	switch place.Kind {
	case shimast.KindYieldExpression:
		return true
	case shimast.KindForOfStatement:
		return analyzer.leavesFirstRound(place) || analyzer.endOfTraversal(analyzer.loopTraversal(file, place)) == ""
	case shimast.KindVariableDeclaration:
		return place.Name().Kind == shimast.KindArrayBindingPattern &&
			analyzer.everyEnds(patternTraversal(file, place.Name()))
	case shimast.KindSpreadElement, shimast.KindCallExpression, shimast.KindNewExpression:
		found := analyzer.traversalsOf(file, place)

		return slices.ContainsFunc(found, func(read *traversal) bool { return skipOuter(read.iterable) == call }) &&
			analyzer.everyEnds(found)
	default:
		return false
	}
}

func (analyzer *Analyzer) everyEnds(traversals []*traversal) bool {
	return !slices.ContainsFunc(traversals, func(read *traversal) bool { return analyzer.endOfTraversal(read) != "" })
}

// givesElement reports whether a node is a yield, or a yield* of a written array
// that is not empty. Every other yield* can give nothing.
func (*Analyzer) givesElement(node *shimast.Node) bool {
	if node.Kind != shimast.KindYieldExpression {
		return false
	}

	if node.AsYieldExpression().AsteriskToken == nil {
		return true
	}

	passed := skipOuter(node.Expression())

	return passed.Kind == shimast.KindArrayLiteralExpression &&
		slices.ContainsFunc(passed.AsArrayLiteralExpression().Elements.Nodes, func(element *shimast.Node) bool {
			return element.Kind != shimast.KindSpreadElement
		})
}

// restartOf is the place where a generator starts itself again before it gave an
// element, also through other generators, or nil: one step of it is a recursion. A recursion
// that is proven to end like that of every other function has only finite steps.
func (analyzer *Analyzer) restartOf(function *shimast.Node) *shimast.Node {
	restart := analyzer.startOf(function, function, map[*shimast.Node]bool{})
	if restart == nil {
		return nil
	}

	if part := analyzer.recursion.graph.component(function); part != nil {
		if ends, _ := analyzer.recursion.wouldEnd(part); ends {
			return nil
		}
	}

	return restart
}

func (analyzer *Analyzer) startOf(function, wanted *shimast.Node, visited map[*shimast.Node]bool) *shimast.Node {
	if visited[function] {
		return nil
	}

	visited[function] = true

	var found *shimast.Node

	search := analyzer.newPathSearch(func(node *shimast.Node) bool {
		return node.Kind == shimast.KindYieldExpression && node.AsYieldExpression().AsteriskToken == nil
	})
	search.reached = func(node *shimast.Node) {
		if slices.ContainsFunc(startedIterables(node), func(iterable *shimast.Node) bool {
			return found == nil && analyzer.leadsTo(iterable, wanted, visited)
		}) {
			found = node
		}
	}
	search.in(function.Body())

	return found
}

// leadsTo reports whether an iterable is a generator that starts the wanted one
// before it gives an element, or is that one.
func (analyzer *Analyzer) leadsTo(iterable, wanted *shimast.Node, visited map[*shimast.Node]bool) bool {
	started := skipOuter(iterable)
	if started.Kind != shimast.KindCallExpression {
		return false
	}

	generator := analyzer.calledGenerator(started)

	return generator != nil && (generator == wanted || analyzer.startOf(generator, wanted, visited) != nil)
}

// givesBetween reports whether the codes of a part are generators that start each
// other only with yield*, each time behind an element of their own. A generator
// that a step starts gives an element before it starts another one, so a step has
// no endless chain of these calls, and between two steps the reader decides.
// Whether a reader stops is asked where it reads: endOfGenerator refuses every
// generator that starts itself again.
//
// Every call of the part has to be such a yield*. With another one, a reader that
// belongs to the part could run a whole generator inside of one step.
func (proof *recursionProof) givesBetween(part *recursivePart) bool {
	return !slices.ContainsFunc(part.runs, func(run graphRun) bool { return !proof.analyzer.passesOn(run) })
}

// passesOn reports whether a generator runs another one, or itself, as what it
// passes on with yield*, behind an element of its own.
func (analyzer *Analyzer) passesOn(run graphRun) bool {
	if !run.direct || run.site.Kind != shimast.KindCallExpression || !makesGenerator(run.from) ||
		analyzer.calledGenerator(run.site) != run.code {
		return false
	}

	passed := withOuter(run.site).Parent

	return passed.Kind == shimast.KindYieldExpression && passed.AsYieldExpression().AsteriskToken != nil &&
		outerFunction(passed) == run.from && analyzer.isBehindElement(passed, run.from)
}

// isBehindElement reports whether a generator has given an element whenever it
// comes to a node: a statement in front of it, in a block around it, cannot go on
// without a yield. restartOf looks for the opposite, a path without a yield, and
// misses the places that its search does not follow, such as the right side of
// && and the operand of a yield, so it proves nothing here.
func (analyzer *Analyzer) isBehindElement(node, generator *shimast.Node) bool {
	search := analyzer.newPathSearch(func(node *shimast.Node) bool {
		return node.Kind == shimast.KindYieldExpression && node.AsYieldExpression().AsteriskToken == nil
	})

	for current := node; current != generator; current = current.Parent {
		if current.Parent.Kind == shimast.KindBlock && !search.inAll(statementsBefore(current)).falls {
			return true
		}
	}

	return false
}

// statementsBefore are the statements of a block that stand in front of one of them.
func statementsBefore(statement *shimast.Node) []*shimast.Node {
	statements := statement.Parent.AsBlock().Statements.Nodes

	return statements[:slices.Index(statements, statement)]
}

// startedIterables are the iterables whose first step runs at a node.
func startedIterables(node *shimast.Node) []*shimast.Node {
	switch node.Kind {
	case shimast.KindForOfStatement, shimast.KindSpreadElement:
		return []*shimast.Node{node.Expression()}
	case shimast.KindYieldExpression:
		if node.AsYieldExpression().AsteriskToken != nil {
			return []*shimast.Node{node.Expression()}
		}

		return nil
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return node.Arguments()
	case shimast.KindVariableDeclaration:
		if node.Name().Kind == shimast.KindArrayBindingPattern && node.Initializer() != nil {
			return []*shimast.Node{node.Initializer()}
		}

		return nil
	default:
		return nil
	}
}
