package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

const (
	nextMethod   = "next"
	doneProperty = "done"
)

// endOfLiteral is why the iterator that an object literal is, or that its method
// [Symbol.iterator] gives, may not end.
func (search *traversalSearch) endOfLiteral(literal *shimast.Node) string {
	next := search.analyzer.functionInLiteral(literal, nextMethod)
	method := search.analyzer.functionInLiteral(literal, iteratorSymbol)

	switch {
	case method != nil && !returnsOnlyThis(method):
		return search.inside(method, nil).endOfIterator(method)
	case next != nil && search.stepsEnd(literal, next):
		return ""
	default:
		return unknownIterator
	}
}

// startedFunction is a function that runs once for a traversal before its first element, with its
// call, or nil for one that the language calls.
type startedFunction struct {
	function *shimast.Node
	call     *shimast.Node
}

// inside is the search in the code of a function that starts for this traversal. The parameters of
// the function stand for the arguments of the call.
func (search *traversalSearch) inside(function, call *shimast.Node) *traversalSearch {
	inner := *search
	inner.started = append(slices.Clone(search.started), startedFunction{function: function, call: call})

	return &inner
}

// isStarted reports whether a function has run for this traversal alone. What a call made for a
// constant can have been read before, and then its variables are no longer at their first value.
func (search *traversalSearch) isStarted(function *shimast.Node) bool {
	return slices.ContainsFunc(search.started, func(started startedFunction) bool {
		return started.function == function && (started.call == nil || search.reader == nil)
	})
}

// endOfProjectCall is endOf for a call of a function of the project that returns object literals.
func (search *traversalSearch) endOfProjectCall(call *shimast.Node) (string, bool) {
	function := search.analyzer.functionValue(call.Expression())
	if function == nil || !isPlainFunction(function) || function.Body() == nil {
		return "", false
	}

	returned := []*shimast.Node{function.Body()}
	if function.Body().Kind == shimast.KindBlock {
		returned = returnedBy(function)
	}

	if len(returned) == settings.EmptyLength || !all(returned, func(expression *shimast.Node) bool {
		return skipOuter(expression).Kind == shimast.KindObjectLiteralExpression
	}) {
		return "", false
	}

	inner := search.inside(function, call)

	reasons := make([]string, settings.EmptyLength, len(returned))
	for _, expression := range returned {
		reasons = append(reasons, inner.endOf(expression))
	}

	return firstReason(reasons...), true
}

// literalOfConstant is the object literal that a constant holds, or nil. Every use of the constant
// only reads its elements, so no code gives the object another iterator.
func (analyzer *Analyzer) literalOfConstant(identifier *shimast.Node) *shimast.Node {
	symbol := analyzer.variableOf(identifier)
	if symbol == nil || !isNamedConstant(symbol.ValueDeclaration()) ||
		analyzer.isVisibleOutside(symbol.ValueDeclaration()) {
		return nil
	}

	literal := skipOuter(symbol.ValueDeclaration().Initializer())
	if literal.Kind != shimast.KindObjectLiteralExpression ||
		!analyzer.everyMention(symbol, func(use *shimast.Node) bool {
			return use == symbol.ValueDeclaration().Name() || analyzer.onlyReadsElements(withOuter(use))
		}) {
		return nil
	}

	return literal
}

// onlyReadsElements reports whether what stands around an expression reads its elements and does
// nothing else with it.
func (analyzer *Analyzer) onlyReadsElements(expression *shimast.Node) bool {
	switch place := expression.Parent; place.Kind {
	case shimast.KindForOfStatement:
		return place.Expression() == expression
	case shimast.KindYieldExpression:
		return place.AsYieldExpression().AsteriskToken != nil
	case shimast.KindSpreadElement:
		return true
	case shimast.KindCallExpression, shimast.KindNewExpression:
		return place.Expression() != expression && place.Arguments()[settings.FirstArgument] == expression &&
			analyzer.readsAtOnce(place)
	default:
		return false
	}
}

// functionInLiteral is the function that an object literal has under a name, or nil. A spread and
// a calculated name can replace it.
func (analyzer *Analyzer) functionInLiteral(literal *shimast.Node, name string) *shimast.Node {
	properties := literal.Properties()
	named := slices.DeleteFunc(slices.Clone(properties), func(property *shimast.Node) bool {
		current := analyzer.nameInLiteral(property)

		return current != "" && current != name
	})

	if len(named) != singleMember || analyzer.nameInLiteral(named[settings.FirstElement]) == "" {
		return nil
	}

	found := named[settings.FirstElement]
	if found.Kind == shimast.KindPropertyAssignment {
		found = skipOuter(found.Initializer())
	}

	if !isPlainMember(found) {
		return nil
	}

	return found
}

// isPlainMember reports whether a node is a method or a function with a body.
func isPlainMember(node *shimast.Node) bool {
	return (node.Kind == shimast.KindMethodDeclaration || isFunctionExpression(node)) && node.Body() != nil
}

// nameInLiteral is the name of a property, with @@iterator for Symbol.iterator, or "" for one
// that is calculated.
func (analyzer *Analyzer) nameInLiteral(property *shimast.Node) string {
	if name := property.Name(); name != nil && name.Kind == shimast.KindComputedPropertyName &&
		analyzer.isIteratorName(name.Expression()) {
		return iteratorSymbol
	}

	return nameOfMember(property)
}

// returnsOnlyThis reports whether a method only returns its object, as every iterator of the
// library does.
func returnsOnlyThis(method *shimast.Node) bool {
	body := method.Body()
	if body.Kind != shimast.KindBlock {
		return false
	}

	statements := body.Statements()

	return len(statements) == singleMember && statements[settings.FirstElement].Kind == shimast.KindReturnStatement &&
		statements[settings.FirstElement].Expression() != nil &&
		skipOuter(statements[settings.FirstElement].Expression()).Kind == shimast.KindThisKeyword
}

// stepsEnd reports whether next of an iterator that is written by hand says after finitely many
// calls that it is done. for...of calls it until then
// (https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Iteration_protocols),
// so its body is the round of a loop over the variables that it leaves for the next call. Such a
// loop ends by the rule for all loops.
func (search *traversalSearch) stepsEnd(literal, next *shimast.Node) bool {
	analyzer := search.analyzer
	if !isPlainFunction(next) || next.Body().Kind != shimast.KindBlock || search.others ||
		len(next.Parameters()) != settings.EmptyLength || analyzer.recursion == nil {
		return false
	}

	carried, isKnown := search.leftForNextCall(literal, next)
	if !isKnown || !calculatesEnd(next) {
		return false
	}

	// No other code has the variables of the iterator, and next itself is reached by nobody else.
	found := analyzer.growthIn(next)
	found.unknown, found.foreign = false, false

	prover := analyzer.newProver(sourceFileOf(next), nextMethod, next, next.Body())
	prover.unjudged = true
	prover.path = slices.Concat(search.bindStarted(prover), prover.bindConstants(next))

	for _, symbol := range carried {
		prover.state.set(symbol, prover.value(symbol.ValueDeclaration().Initializer()))
	}

	specification := &loopSpecification{
		iteration:       func() bool { return prover.runStep(next) },
		iterationLength: nil, node: next, guard: nil, kind: "", unrollReason: "",
		carried: carried, guardAfterBody: false, changes: false, run: unseenRun(), entered: prover.epoch,
	}
	current := prover.startLoop(specification)
	prover.runMainIteration(current, specification)
	prover.loops = append(prover.loops, current)
	prover.inferInvariant(current)

	return prover.hasMeasure(current, next)
}

// leftForNextCall are the variables that a call of next leaves for the next one. Each one is made
// for this traversal, starts with a number and changes only in next. It reports false when next
// changes something else, or when a finally block can change a variable behind return.
func (search *traversalSearch) leftForNextCall(literal, next *shimast.Node) ([]*shimast.Symbol, bool) {
	if hasPart(next.Body(), leavesStepUnknown) {
		return nil, false
	}

	var carried []*shimast.Symbol

	isKnown := all(identifiersAssignedBy(next), func(name *shimast.Node) bool {
		symbol := search.analyzer.variableOf(name)
		if symbol == nil || symbol.ValueDeclaration() == nil {
			return false
		}

		if isInside(symbol.ValueDeclaration(), next) || slices.Contains(carried, symbol) {
			return true
		}

		carried = append(carried, symbol)

		return search.startsWith(symbol, literal, next)
	})

	return carried, isKnown
}

// leavesStepUnknown reports whether a part of next can change the iterator in another way than by
// an assignment in front of its result.
func leavesStepUnknown(part *shimast.Node) bool {
	return part.Kind == shimast.KindThisKeyword || part.Kind == shimast.KindTryStatement || shimast.IsFunctionLike(part)
}

// identifiersAssignedBy are the names that the code of a function assigns.
func identifiersAssignedBy(function *shimast.Node) []*shimast.Node {
	var names []*shimast.Node

	contains(function.Body(), func(node *shimast.Node) bool {
		if node.Kind == shimast.KindIdentifier && isWriteTarget(node) {
			names = append(names, node)
		}

		return false
	})

	return names
}

// startsWith reports whether a variable is made with a number for the traversal that an iterator
// belongs to, and changes only in its method next.
func (search *traversalSearch) startsWith(symbol *shimast.Symbol, literal, next *shimast.Node) bool {
	declaration := symbol.ValueDeclaration()
	home := outerFunction(literal)

	if !search.isStarted(home) || declaration.Kind != shimast.KindVariableDeclaration ||
		declaration.Initializer() == nil ||
		!isPlainCalculation(declaration.Initializer()) || home.Body().Kind != shimast.KindBlock ||
		!slices.Contains(home.Body().Statements(), declaration.Parent.Parent) {
		return false
	}

	return all(search.analyzer.usesOf(symbol), func(use *shimast.Node) bool {
		return !isWriteTarget(use) || isInside(use, next)
	})
}

// calculatesEnd reports whether next decides with numbers alone whether it is done. The value that
// it gives can come from everywhere, but a list whose length decides could get longer.
func calculatesEnd(next *shimast.Node) bool {
	return !contains(next.Body(), func(node *shimast.Node) bool {
		return !isInGivenValue(node, next) && (isMemberRead(node) || node.Kind == shimast.KindCallExpression ||
			node.Kind == shimast.KindNewExpression || node.Kind == shimast.KindTaggedTemplateExpression ||
			node.Kind == shimast.KindSpreadAssignment || isLoop(node))
	})
}

// isInGivenValue reports whether a node belongs to a property of a result of next that does not
// say whether it is done.
func isInGivenValue(node, next *shimast.Node) bool {
	for ; node != next; node = node.Parent {
		if node.Kind == shimast.KindPropertyAssignment {
			return nameOfMember(node) != doneProperty && nameOfMember(node) != ""
		}
	}

	return false
}

// bindStarted gives the parameters of the functions that start for a traversal what their calls
// give, and says what is known about these numbers.
func (search *traversalSearch) bindStarted(prover *prover) []smt.Term {
	var facts []smt.Term

	for _, started := range search.started {
		if started.call != nil {
			facts = append(facts, prover.bindGiven(started.function, started.call)...)
		}
	}

	return facts
}

// bindConstants says which numbers the constants from around a function hold.
func (prover *prover) bindConstants(function *shimast.Node) []smt.Term {
	var facts []smt.Term

	bound := map[*shimast.Symbol]bool{}

	contains(function.Body(), func(node *shimast.Node) bool {
		if node.Kind != shimast.KindIdentifier {
			return false
		}

		symbol := prover.analyzer.variableOf(node)
		if symbol == nil || bound[symbol] || !isNamedConstant(symbol.ValueDeclaration()) ||
			isInside(symbol.ValueDeclaration(), function) {
			return false
		}

		bound[symbol] = true
		facts = append(facts, prover.bindNumber(symbol, symbol.ValueDeclaration().Initializer())...)

		return false
	})

	return facts
}

// runStep runs the body of next as the round of a loop: a result that is not known to be done
// leads into the next round.
func (prover *prover) runStep(next *shimast.Node) bool {
	prover.statements[shimast.KindReturnStatement] = func(statement *shimast.Node) bool {
		if statement.Expression() != nil {
			prover.endStep(statement.Expression())
		}

		return true
	}

	return prover.runRound(next, next.Body())
}

// endStep notes the paths on which a result of next is not done.
func (prover *prover) endStep(result *shimast.Node) {
	result = skipOuter(result)
	path := prover.path

	switch result.Kind {
	case shimast.KindConditionalExpression:
		choice := result.AsConditionalExpression()
		condition := prover.condition(choice.Condition)
		state := prover.state

		prover.state, prover.path = state.copied(), appendTerm(path, condition)
		prover.endStep(choice.WhenTrue)

		prover.state, prover.path = state, appendTerm(path, smt.Not(condition))
		prover.endStep(choice.WhenFalse)
		prover.path = path

		return
	case shimast.KindObjectLiteralExpression:
		for _, property := range result.Properties() {
			switch {
			case property.Kind != shimast.KindPropertyAssignment:
			case nameOfMember(property) == doneProperty:
				prover.path = appendTerm(prover.path, smt.Not(prover.condition(property.Initializer())))
			default:
				prover.value(property.Initializer())
			}
		}
	default:
		prover.value(result)
	}

	round := prover.rounds[len(prover.rounds)-singleMember]
	round.ends = append(round.ends, roundEnd{state: prover.state.copied(), path: prover.path})
	prover.path = path
}
