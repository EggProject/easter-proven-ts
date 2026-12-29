package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// yieldedVariable is a variable whose value a generator gives in every round of its last loop, and
// what changes the variable between two of these elements.
type yieldedVariable struct {
	declaration *shimast.Node
	// first are the changes from the start of the loop to its first element.
	first []*shimast.Node
	// updates are the changes from one element to the next one, in their order.
	updates []*shimast.Node
}

// withElement adds the element of a loop to what the loop carries from round to round, when the
// generator that the loop reads calculates each element from the one before. Generator and reader
// run in turns, so they are one loop over the state of both
// (https://arxiv.org/abs/2412.15768). An element that rises in every round is then a measure
// like every other number.
func (prover *prover) withElement(current *loop, loopNode *shimast.Node) *loop {
	if loopNode.Kind != shimast.KindForOfStatement || isForAwait(loopNode) {
		return current
	}

	element := prover.elementOfRound(loopNode)
	call := skipOuter(loopNode.Expression())
	generator := prover.analyzer.calledGenerator(call)

	if element == nil || generator == nil {
		return current
	}

	yielded := prover.analyzer.yieldedBy(generator)
	if yielded == nil {
		return current
	}

	known, _ := prover.state.get(element)
	start, next, facts, isCalculated := prover.elementsBetween(call, generator, yielded, known.term)

	if !isCalculated {
		return current
	}

	extended := *current
	extended.entryPath = slices.Concat(current.entryPath, facts)
	extended.endPath = slices.Concat(current.endPath, facts)
	extended.bindings = append(slices.Clone(current.bindings), loopBinding{
		symbol: element, name: element.Name(), value: len(current.slots), absent: len(current.slots) + singleArgument,
	})
	present := smt.BooleanLiteral(false)
	extended.slots = append(slices.Clone(current.slots),
		loopSlot{state: known.term, initial: start, next: next, label: element.Name()},
		loopSlot{state: present, initial: present, next: present, label: element.Name() + " is undefined"},
	)

	return &extended
}

// elementOfRound is the variable that a loop makes for its element, when it is a number that no
// code assigns, or nil.
func (prover *prover) elementOfRound(loop *shimast.Node) *shimast.Symbol {
	name := loopVariable(loop.Initializer())
	if name == nil {
		return nil
	}

	symbol := name.Parent.Symbol()
	if symbol == nil || prover.analyzer.isAssignedAnywhere(symbol) {
		return nil
	}

	known, isKnown := prover.state.get(symbol)
	if !isKnown || !known.isScalar() || known.mayBeAbsent() || known.term.Sort != smt.Float {
		return nil
	}

	return symbol
}

// elementsBetween is the first element that a call of a generator gives, and the one behind an
// element, with what is known about the parameters of the generator.
func (prover *prover) elementsBetween(
	call, generator *shimast.Node, yielded *yieldedVariable, element smt.Term,
) (smt.Term, smt.Term, []smt.Term, bool) {
	before, obligations, observe, reads := prover.state, len(prover.obligations), len(prover.observe), len(prover.reads)
	prover.state = before.copied()

	defer func() {
		prover.state, prover.obligations = before, prover.obligations[:obligations]
		prover.observe, prover.reads = prover.observe[:observe], prover.reads[:reads]
	}()

	hypotheses := len(prover.hypotheses)
	facts := prover.bindGiven(generator, call)

	symbol := yielded.declaration.Symbol()
	prover.state.set(symbol, prover.value(yielded.declaration.Initializer()))
	start, startsWithNumber := prover.numberAfter(symbol, yielded.first)
	prover.state.set(symbol, scalarValue(element))
	next, givesNumber := prover.numberAfter(symbol, yielded.updates)

	// What is known about a calculation such as next % 10 holds in every round.
	return start, next, slices.Concat(facts, prover.hypotheses[hypotheses:]), startsWithNumber && givesNumber
}

// bindGiven gives the parameters of a function the numbers that a call gives them, and says what is
// known about these. Every other parameter stays unknown.
func (prover *prover) bindGiven(function, call *shimast.Node) []smt.Term {
	var facts []smt.Term

	for _, parameter := range parametersOf(function) {
		if parameter.Symbol() == nil || parameter.Name().Kind != shimast.KindIdentifier {
			continue
		}

		argument, isGiven := prover.analyzer.valueGiven(call, parameter)
		if !isGiven || argument == nil {
			continue
		}

		given := prover.freshVariable(smt.Float)

		if fact, isBounded := prover.analyzer.numberGiven(argument, given); isBounded {
			prover.state.set(parameter.Symbol(), scalarValue(given))
			facts = append(facts, fact)
		}
	}

	return facts
}

// numberAfter is the number that a variable has after some changes.
func (prover *prover) numberAfter(symbol *shimast.Symbol, changes []*shimast.Node) (smt.Term, bool) {
	for _, change := range changes {
		prover.value(change)
	}

	known, isKnown := prover.state.get(symbol)

	return known.term, isKnown && known.isScalar() && !known.mayBeAbsent() && known.term.Sort == smt.Float
}

// yieldedBy is the variable whose value each round of the last loop of a generator gives, or nil.
// The generator gives nothing before this loop, and the changes of the variable are the only ones
// in the program. What ends the generator earlier only leaves elements out.
func (analyzer *Analyzer) yieldedBy(generator *shimast.Node) *yieldedVariable {
	statements := generator.Body().Statements()
	if len(statements) == settings.EmptyLength || generator.ModifierFlags()&shimast.ModifierFlagsAsync != noFlags {
		return nil
	}

	last := len(statements) - singleMember
	loop := statements[last]

	if loop.Kind != shimast.KindWhileStatement && loop.Kind != shimast.KindForStatement ||
		loop.Statement().Kind != shimast.KindBlock || !yieldsAtOnePlace(generator) {
		return nil
	}

	round := loop.Statement().Statements()

	position := slices.IndexFunc(round, func(statement *shimast.Node) bool { return yieldedName(statement) != nil })
	if position == notFound {
		return nil
	}

	symbol := analyzer.variableOf(yieldedName(round[position]))
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	found := &yieldedVariable{declaration: symbol.ValueDeclaration(), first: nil, updates: nil}

	if !isStartedOnce(found.declaration, loop, statements[:last]) ||
		contains(loop, func(part *shimast.Node) bool { return part.Kind == shimast.KindContinueStatement }) {
		return nil
	}

	found.first = changesIn(round[:position])
	found.updates = changesIn(round[position:])

	if loop.Kind == shimast.KindForStatement && loop.AsForStatement().Incrementor != nil {
		found.updates = append(found.updates, loop.AsForStatement().Incrementor)
	}

	found.updates = append(found.updates, found.first...)

	return analyzer.onlyChangedBy(symbol, found)
}

// onlyChangedBy leaves out the changes of other variables. It is nil when other code changes the
// variable, or when a change is more than a calculation.
func (analyzer *Analyzer) onlyChangedBy(symbol *shimast.Symbol, found *yieldedVariable) *yieldedVariable {
	isOther := func(change *shimast.Node) bool { return analyzer.variableOf(changedName(change)) != symbol }
	found.first = slices.DeleteFunc(found.first, isOther)
	found.updates = slices.DeleteFunc(found.updates, isOther)

	for _, use := range analyzer.usesOf(symbol) {
		if isWriteTarget(use) && !slices.ContainsFunc(found.updates, func(change *shimast.Node) bool {
			return changedName(change) == use
		}) {
			return nil
		}
	}

	if !isPlainCalculation(found.declaration.Initializer()) || !all(found.updates, isPlainCalculation) {
		return nil
	}

	return found
}

// isStartedOnce reports whether a variable gets its first value directly before a loop.
func isStartedOnce(declaration, loop *shimast.Node, before []*shimast.Node) bool {
	if declaration.Kind != shimast.KindVariableDeclaration || declaration.Initializer() == nil {
		return false
	}

	list := declaration.Parent

	return list.Parent == loop || slices.Contains(before, list.Parent)
}

// yieldsAtOnePlace reports whether a generator has a single yield.
func yieldsAtOnePlace(generator *shimast.Node) bool {
	places := settings.EmptyLength

	contains(generator, func(part *shimast.Node) bool {
		if part.Kind == shimast.KindYieldExpression {
			places++
		}

		return false
	})

	return places == singleMember
}

// yieldedName is the name in a statement such as yield next, or nil.
func yieldedName(statement *shimast.Node) *shimast.Node {
	if statement.Kind != shimast.KindExpressionStatement {
		return nil
	}

	given := skipOuter(statement.Expression())
	if given.Kind != shimast.KindYieldExpression || given.AsYieldExpression().AsteriskToken != nil ||
		given.Expression() == nil || skipOuter(given.Expression()).Kind != shimast.KindIdentifier {
		return nil
	}

	return skipOuter(given.Expression())
}

// changesIn are the statements among others that only change a variable, such as next += 1.
func changesIn(statements []*shimast.Node) []*shimast.Node {
	var changes []*shimast.Node

	for _, statement := range statements {
		if statement.Kind == shimast.KindExpressionStatement && changedName(statement.Expression()) != nil {
			changes = append(changes, skipOuter(statement.Expression()))
		}
	}

	return changes
}

// changedName is the name of the variable that an assignment, ++ or -- changes, or nil.
func changedName(change *shimast.Node) *shimast.Node {
	change = skipOuter(change)

	var target *shimast.Node

	switch change.Kind {
	case shimast.KindBinaryExpression:
		if isAssignmentOperator(change.AsBinaryExpression().OperatorToken.Kind) {
			target = change.AsBinaryExpression().Left
		}
	case shimast.KindPrefixUnaryExpression:
		if isUpdate(change.AsPrefixUnaryExpression().Operator) {
			target = change.AsPrefixUnaryExpression().Operand
		}
	case shimast.KindPostfixUnaryExpression:
		target = change.AsPostfixUnaryExpression().Operand
	default:
	}

	if target == nil || target.Kind != shimast.KindIdentifier {
		return nil
	}

	return target
}

func isUpdate(operator shimast.Kind) bool {
	return operator == shimast.KindPlusPlusToken || operator == shimast.KindMinusMinusToken
}

// isPlainCalculation reports whether an expression has only names, numbers and operators, so that it
// runs no other code.
func isPlainCalculation(expression *shimast.Node) bool {
	switch expression.Kind {
	case shimast.KindIdentifier, shimast.KindNumericLiteral:
		return true
	case shimast.KindBinaryExpression, shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression,
		shimast.KindParenthesizedExpression:
		return !expression.ForEachChild(func(part *shimast.Node) bool {
			return !shimast.IsTokenKind(part.Kind) && !isPlainCalculation(part)
		})
	default:
		return false
	}
}

// comparedCandidates are the limits that a loop reaches only by a comparison with one value: in a
// round that goes on behind if (value === 3) { break; }, a number that starts below 3 and rises by
// one stays at most 3.
func (prover *prover) comparedCandidates(current *loop) []candidate {
	var candidates []candidate

	if current.node == nil {
		return nil
	}

	contains(current.node, func(part *shimast.Node) bool {
		if part.Kind == shimast.KindBinaryExpression && isEquality(part.AsBinaryExpression().OperatorToken.Kind) {
			compared := part.AsBinaryExpression()
			candidates = append(candidates, prover.limitsBy(current, compared.Left, compared.Right)...)
			candidates = append(candidates, prover.limitsBy(current, compared.Right, compared.Left)...)
		}

		return false
	})

	return candidates
}

// limitsBy are both limits of a number of a loop that is compared with a constant.
func (prover *prover) limitsBy(current *loop, compared, limit *shimast.Node) []candidate {
	symbol := prover.analyzer.variableOf(skipOuter(compared))
	number, isFinite := prover.analyzer.finiteNumber(limit)

	position := slices.IndexFunc(current.bindings, func(binding loopBinding) bool { return binding.symbol == symbol })
	if symbol == nil || !isFinite || position == notFound {
		return nil
	}

	state := current.slots[current.bindings[position].value].state
	if state.Sort != smt.Float {
		return nil
	}

	return []candidate{
		{term: smt.Compare(settings.LessOrEqual, state, smt.Number(number)), text: ""},
		{term: smt.Compare(settings.GreaterOrEqual, state, smt.Number(number)), text: ""},
	}
}
