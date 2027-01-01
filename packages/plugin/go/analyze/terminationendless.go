package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// endlessValues are the values with which a run reaches a loop and never leaves
// it, and whether there are any. The states of such a run are a recurrent set: each
// one leads to another one of the set. Two of them are searched. One is a single
// state, the first one of the loop, when a round gives back exactly the same bits:
// 0 and -0 are not the same, because 1 / value tells them apart. Only the variables
// that decide whether the loop goes on have to come back. The other one is every
// state that the invariants allow, when all of them lead into the next round. The code in
// front of the loop and in it must be known exactly: the result of a call, a field, or
// what an earlier loop leaves is one of many values for the prover, and only one of them
// is real.
func (prover *prover) endlessValues(current *loop, node *shimast.Node) (string, bool) {
	if !prover.isReachedExactly(node) || !prover.isExactLoop(node) {
		return "", false
	}

	round, isExact := prover.roundOf(current)
	if !isExact {
		return "", false
	}

	deciding, isKnown := decidingSlots(current, round)
	if !isKnown {
		return "", false
	}

	if values, found := prover.repeatsState(current, round, deciding); found {
		return values, true
	}

	invariants := slices.Concat(current.entryPath, candidateTerms(current.kept))
	if !prover.proves(prover.allPositions(), invariants, smt.And(round.conditions...)) {
		return "", false
	}

	return prover.reachable(current, current.entryPath, smt.BooleanLiteral(false))
}

// exactRound is one round of a loop in terms of the state at its start.
type exactRound struct {
	// next are the values of the state at the end of the round.
	next []smt.Term
	// conditions are those under which another round follows.
	conditions []smt.Term
}

// roundOf is a round of a loop, and whether the prover knows everything in it and in
// front of it exactly.
func (prover *prover) roundOf(current *loop) (*exactRound, bool) {
	round := &exactRound{next: nil, conditions: nil}
	terms := slices.Clone(current.entryPath)

	for index := range current.slots {
		slot := &current.slots[index]
		round.next = append(round.next, prover.overState(slot.next, current))
		terms = append(terms, slot.initial)
	}

	for _, condition := range current.endPath {
		round.conditions = append(round.conditions, prover.overState(condition, current))
	}

	return round, prover.areExact(current, slices.Concat(terms, round.next, round.conditions))
}

// repeatsState gives the values with which the first round of a loop gives back the
// parts of the state that decide whether the loop goes on, and whether there are any.
func (prover *prover) repeatsState(current *loop, round *exactRound, deciding []int) (string, bool) {
	initial := map[string]smt.Term{}
	for index := range current.slots {
		initial[current.slots[index].state.Text] = current.slots[index].initial
	}

	path := slices.Clone(current.entryPath)
	for _, condition := range round.conditions {
		path = append(path, smt.Substitute(condition, initial))
	}

	same := make([]smt.Term, settings.EmptyLength, len(deciding))
	for _, index := range deciding {
		same = append(same, smt.Equal(smt.Substitute(round.next[index], initial), current.slots[index].initial))
	}

	return prover.reachable(current, path, smt.Not(smt.And(same...)))
}

// decidingSlots are the parts of the state that decide whether a loop goes on: those
// that a condition mentions under which a round comes back to the start, and every
// one that such a part is calculated from. The others never reach an exit. It is
// not known when another one is a text, because a text that gets longer in every
// round ends the program at the limit of the engine.
func decidingSlots(current *loop, round *exactRound) ([]int, bool) {
	deciding := namedSlots(current, round)

	var positions []int

	for index := range current.slots {
		slot := &current.slots[index]

		switch {
		case deciding[index]:
			positions = append(positions, index)
		case slot.state.Sort == smt.String && round.next[index].Text != slot.state.Text:
			return nil, false
		default:
		}
	}

	return positions, true
}

// namedSlots are the parts of the state that the conditions of a round mention, and
// those that such a part is calculated from.
func namedSlots(current *loop, round *exactRound) map[int]bool {
	names := map[string]bool{}
	for _, condition := range round.conditions {
		addConstants(names, condition)
	}

	named := map[int]bool{}
	for changed := true; changed; {
		changed = round.addNamed(current, named, names)
	}

	return named
}

// addNamed adds the parts of the state with one of the names, and the names that such a
// part is calculated from, and reports whether there was one.
func (round *exactRound) addNamed(current *loop, named map[int]bool, names map[string]bool) bool {
	changed := false

	for index := range current.slots {
		if !named[index] && names[current.slots[index].state.Text] {
			named[index], changed = true, true
			addConstants(names, round.next[index])
		}
	}

	return changed
}

// reachable asks for the values in front of a loop with which a path is taken and a
// goal is false.
func (prover *prover) reachable(current *loop, path []smt.Term, goal smt.Term) (string, bool) {
	observed := slices.Clone(prover.observe[:current.observeStart])
	for _, binding := range current.bindings {
		observed = append(observed,
			smt.Observed{Label: binding.name, Term: current.slots[binding.value].initial},
			smt.Observed{Label: absentLabel + binding.name, Term: current.slots[binding.absent].initial},
		)
	}

	result, solveError := prover.decide(&question{
		replacements: nil, known: prover.knownAtStart(current), path: path, observe: observed, goal: goal, shown: goal,
		limit: settings.DirectProofLimit,
	})
	if solveError != nil || result.Status != smt.Disproved {
		return "", false
	}

	return renderModel(result.Model, ""), true
}

// areExact reports whether terms mention only the state of a loop and the
// parameters of the function whose value the prover knows to be any value of their
// type.
func (prover *prover) areExact(current *loop, terms []smt.Term) bool {
	unknown := map[string]bool{}
	for _, opaque := range prover.opaque {
		unknown[opaque.name] = true
	}

	return !slices.ContainsFunc(terms, func(term smt.Term) bool {
		return slices.ContainsFunc(smt.Symbols(term), func(symbol string) bool {
			index, isConstant := constantIndex(symbol)

			isInput := prover.inputsStart <= index && index < prover.inputsEnd && !unknown[symbol]

			return isConstant && !current.stateNames[symbol] && !isInput
		})
	})
}

// isReachedExactly reports whether the prover knows exactly under which condition a
// run reaches a loop: only exact statements stand in front of it, up to the start
// of the function that is proven or of the module. A callback that runs in the function
// begins where its call stands.
func (prover *prover) isReachedExactly(node *shimast.Node) bool {
	for prover.entersExactly(node) {
		function := node.Parent.Parent

		switch {
		case node.Parent.Kind == shimast.KindSourceFile:
			return true
		case !shimast.IsFunctionLike(function):
			node = node.Parent
		case !hasExactStart(function) || function == prover.scope:
			return hasExactStart(function)
		default:
			call := prover.exactTraversal(function)
			if call == nil {
				return false
			}

			node = call.Parent
		}
	}

	return false
}

// exactTraversal is the call that runs a callback for the elements of a list that the
// caller can choose, or nil: a statement such as values.forEach(callback) for a parameter.
func (prover *prover) exactTraversal(callback *shimast.Node) *shimast.Node {
	call := withOuter(callback).Parent
	if !isMethodCall(call, forEachMethod) || !prover.analyzer.callsStandardLibrary(call) ||
		call.Parent.Kind != shimast.KindExpressionStatement {
		return nil
	}

	list := prover.analyzer.variableOf(skipOuter(call.Expression()).Expression())
	if list == nil || functionOfParameter(list) != prover.scope || prover.analyzer.isAssignedIn(list, prover.scope) {
		return nil
	}

	return call
}

// entersExactly reports whether the prover knows exactly under which condition a run
// that reaches the statement around a node reaches the node.
func (prover *prover) entersExactly(node *shimast.Node) bool {
	switch parent := node.Parent; parent.Kind {
	case shimast.KindBlock, shimast.KindSourceFile:
		return prover.followsExactly(node, statementsOf(parent))
	case shimast.KindIfStatement:
		return prover.isExactExpression(parent.AsIfStatement().Expression)
	case shimast.KindLabeledStatement, shimast.KindExpressionStatement:
		return true
	default:
		return false
	}
}

// followsExactly reports whether only exact statements stand in front of one of the
// statements of a block.
func (prover *prover) followsExactly(node *shimast.Node, statements []*shimast.Node) bool {
	for _, statement := range statements {
		if statement == node {
			break
		}

		if !prover.isExactStatement(statement) {
			return false
		}
	}

	return true
}

// statementsOf are the statements of a block or of a module.
func statementsOf(node *shimast.Node) []*shimast.Node {
	if node.Kind == shimast.KindBlock {
		return node.AsBlock().Statements.Nodes
	}

	return node.AsSourceFile().Statements.Nodes
}

// hasExactStart reports whether nothing runs in front of the body of a function: it
// has no default value and no pattern, is no constructor, whose class can have
// fields, and no generator.
func hasExactStart(function *shimast.Node) bool {
	return function.Kind != shimast.KindConstructor &&
		(function.BodyData() == nil || function.BodyData().AsteriskToken == nil) &&
		!slices.ContainsFunc(function.Parameters(), func(parameter *shimast.Node) bool {
			return parameter.Initializer() != nil || parameter.Name().Kind != shimast.KindIdentifier
		})
}

// isExactLoop reports whether the prover knows exactly what a round of a loop does.
func (prover *prover) isExactLoop(node *shimast.Node) bool {
	parts := []*shimast.Node{goesOnWhile(node)}
	if node.Kind == shimast.KindForStatement {
		parts = append(parts, node.AsForStatement().Incrementor)

		if initializer := node.AsForStatement().Initializer; initializer != nil &&
			initializer.Kind != shimast.KindVariableDeclarationList {
			parts = append(parts, initializer)
		} else if initializer != nil && !prover.areExactDeclarations(initializer) {
			return false
		}
	}

	return prover.isExactStatement(node.Statement()) && !slices.ContainsFunc(parts, func(part *shimast.Node) bool {
		return part != nil && !prover.isExactExpression(part)
	})
}

// isExactStatement reports whether the prover knows exactly what a statement does.
// A statement that leaves the function is not a part of an endless run, whatever it
// gives back.
func (prover *prover) isExactStatement(statement *shimast.Node) bool {
	switch statement.Kind {
	case shimast.KindEmptyStatement, shimast.KindFunctionDeclaration, shimast.KindInterfaceDeclaration,
		shimast.KindTypeAliasDeclaration, shimast.KindReturnStatement, shimast.KindThrowStatement,
		shimast.KindBreakStatement:
		return true
	case shimast.KindImportDeclaration:
		clause := statement.AsImportDeclaration().ImportClause

		return clause != nil && clause.IsTypeOnly()
	case shimast.KindBlock:
		return !slices.ContainsFunc(statement.AsBlock().Statements.Nodes, func(part *shimast.Node) bool {
			return !prover.isExactStatement(part)
		})
	case shimast.KindExpressionStatement:
		return prover.isExactExpression(statement.AsExpressionStatement().Expression)
	case shimast.KindVariableStatement:
		return prover.areExactDeclarations(statement.AsVariableStatement().DeclarationList)
	case shimast.KindIfStatement:
		return prover.isExactIf(statement.AsIfStatement())
	default:
		return false
	}
}

func (prover *prover) isExactIf(branches *shimast.IfStatement) bool {
	return prover.isExactExpression(branches.Expression) && prover.isExactStatement(branches.ThenStatement) &&
		(branches.ElseStatement == nil || prover.isExactStatement(branches.ElseStatement))
}

// areExactDeclarations reports whether each variable of a declaration list has a
// name and an exact value.
func (prover *prover) areExactDeclarations(list *shimast.Node) bool {
	return list.Flags&shimast.NodeFlagsUsing == noFlags &&
		!slices.ContainsFunc(list.AsVariableDeclarationList().Declarations.Nodes, func(declaration *shimast.Node) bool {
			return declaration.Name().Kind != shimast.KindIdentifier || declaration.Initializer() == nil ||
				!prover.isExactExpression(declaration.Initializer())
		})
}

// isExactExpression reports whether the prover knows exactly what an expression
// gives and changes: it calculates with numbers, texts and booleans in variables
// that no other function assigns, and calls nothing but slice of a text.
func (prover *prover) isExactExpression(expression *shimast.Node) bool {
	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindNumericLiteral, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral,
		shimast.KindTrueKeyword, shimast.KindFalseKeyword,
		// A function runs only when it is called, and an exact loop calls nothing.
		shimast.KindArrowFunction, shimast.KindFunctionExpression:
		return true
	case shimast.KindIdentifier:
		return !prover.volatile[expression.Text()] && prover.analyzer.isPrimitive(expression)
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression:
		return prover.isExactExpression(unaryOperand(expression))
	case shimast.KindBinaryExpression:
		sides := expression.AsBinaryExpression()

		return prover.areExactParts(sides.Left, sides.Right) &&
			prover.analyzer.arePrimitive([]*shimast.Node{sides.Left, sides.Right})
	case shimast.KindConditionalExpression:
		branches := expression.AsConditionalExpression()

		return prover.areExactParts(branches.Condition, branches.WhenTrue, branches.WhenFalse)
	case shimast.KindPropertyAccessExpression, shimast.KindCallExpression:
		return prover.isExactRead(expression)
	default:
		return false
	}
}

func (prover *prover) areExactParts(parts ...*shimast.Node) bool {
	return !slices.ContainsFunc(parts, func(part *shimast.Node) bool { return !prover.isExactExpression(part) })
}

// isExactRead is isExactExpression for the length and for a part of a text.
func (prover *prover) isExactRead(expression *shimast.Node) bool {
	if expression.Kind == shimast.KindPropertyAccessExpression {
		return expression.Name().Text() == lengthProperty && prover.isExactExpression(expression.Expression())
	}

	return isMethodCall(expression, sliceMethod) && prover.analyzer.callsStandardLibrary(expression) &&
		prover.isExactExpression(skipOuter(expression.Expression()).Expression()) &&
		!slices.ContainsFunc(expression.Arguments(), func(argument *shimast.Node) bool {
			_, isNumber := literalNumber(argument)

			return !isNumber
		})
}
