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
// state that the invariants allow, when all of them lead into the next round. The code in front of the loop and in it must be known exactly: the result
// of a call, a field, or what an earlier loop leaves is one of many values for the
// prover, and only one of them is real.
func (prover *prover) endlessValues(current *loop, node *shimast.Node) (string, bool) {
	if !prover.isReachedExactly(node) || !prover.isExactLoop(node) {
		return "", false
	}

	initial := map[string]smt.Term{}

	var (
		next  []smt.Term
		same  []smt.Term
		exact = slices.Clone(current.entryPath)
	)

	for index := range current.slots {
		slot := &current.slots[index]
		initial[slot.state.Text] = slot.initial
		next = append(next, prover.overState(slot.next, current))
		exact = append(exact, slot.initial)
	}

	round := make([]smt.Term, settings.EmptyLength, len(current.endPath))
	for _, condition := range current.endPath {
		round = append(round, prover.overState(condition, current))
	}

	if !prover.areExact(current, slices.Concat(exact, next, round)) {
		return "", false
	}

	path := slices.Clone(current.entryPath)
	for _, condition := range round {
		path = append(path, smt.Substitute(condition, initial))
	}

	deciding, isKnown := decidingSlots(current, next, round)
	for _, index := range deciding {
		same = append(same, smt.Equal(smt.Substitute(next[index], initial), current.slots[index].initial))
	}

	if !isKnown {
		return "", false
	}

	if values, found := prover.reachable(current, path, smt.Not(smt.And(same...))); found {
		return values, true
	}

	invariants := slices.Concat(current.entryPath, candidateTerms(current.kept))
	if !prover.proves(prover.allPositions(), invariants, smt.And(round...)) {
		return "", false
	}

	return prover.reachable(current, current.entryPath, smt.BooleanLiteral(false))
}

// decidingSlots are the parts of the state that decide whether a loop goes on: those
// that a condition mentions under which a round comes back to the start, and every
// one that such a part is calculated from. The others never reach an exit. It is
// not known when another one is a text, because a text that gets longer in every
// round ends the program at the limit of the engine.
func decidingSlots(current *loop, next, round []smt.Term) ([]int, bool) {
	names := map[string]bool{}
	for _, condition := range round {
		addConstants(names, condition)
	}

	deciding := map[int]bool{}

	for changed := true; changed; {
		changed = false

		for index := range current.slots {
			if !deciding[index] && names[current.slots[index].state.Text] {
				deciding[index], changed = true, true
				addConstants(names, next[index])
			}
		}
	}

	var positions []int

	for index := range current.slots {
		slot := &current.slots[index]

		switch {
		case deciding[index]:
			positions = append(positions, index)
		case slot.state.Sort == smt.String && next[index].Text != slot.state.Text:
			return nil, false
		default:
		}
	}

	return positions, true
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

			return isConstant && !current.stateNames[symbol] && (index >= prover.inputs || unknown[symbol])
		})
	})
}

// isReachedExactly reports whether the prover knows exactly under which condition a
// run reaches a loop: only exact statements stand in front of it, up to the start
// of the function or of the module.
func (prover *prover) isReachedExactly(node *shimast.Node) bool {
	for ; ; node = node.Parent {
		parent := node.Parent

		switch parent.Kind {
		case shimast.KindBlock, shimast.KindSourceFile:
			for _, statement := range statementsOf(parent) {
				if statement == node {
					break
				}

				if !prover.isExactStatement(statement) {
					return false
				}
			}
		case shimast.KindIfStatement:
			if !prover.isExactExpression(parent.AsIfStatement().Expression) {
				return false
			}
		case shimast.KindLabeledStatement:
		default:
			return false
		}

		if parent.Kind == shimast.KindSourceFile {
			return true
		}

		if shimast.IsFunctionLike(parent.Parent) {
			return hasExactStart(parent.Parent)
		}
	}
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
		hasIdentifierParameters(function) &&
		!slices.ContainsFunc(function.Parameters(), func(parameter *shimast.Node) bool {
			return parameter.Initializer() != nil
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
		branches := statement.AsIfStatement()

		return prover.isExactExpression(branches.Expression) && prover.isExactStatement(branches.ThenStatement) &&
			(branches.ElseStatement == nil || prover.isExactStatement(branches.ElseStatement))
	default:
		return false
	}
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
		shimast.KindTrueKeyword, shimast.KindFalseKeyword:
		return true
	case shimast.KindArrowFunction, shimast.KindFunctionExpression:
		// It runs only when it is called, and an exact loop calls nothing.
		return true
	case shimast.KindIdentifier:
		return !prover.volatile[expression.Text()] && prover.analyzer.isPrimitive(expression)
	case shimast.KindPrefixUnaryExpression:
		return prover.isExactExpression(expression.AsPrefixUnaryExpression().Operand)
	case shimast.KindPostfixUnaryExpression:
		return prover.isExactExpression(expression.AsPostfixUnaryExpression().Operand)
	case shimast.KindBinaryExpression:
		sides := expression.AsBinaryExpression()

		return prover.isExactExpression(sides.Left) && prover.isExactExpression(sides.Right) &&
			prover.analyzer.isPrimitive(sides.Left) && prover.analyzer.isPrimitive(sides.Right)
	case shimast.KindConditionalExpression:
		branches := expression.AsConditionalExpression()

		return prover.isExactExpression(branches.Condition) && prover.isExactExpression(branches.WhenTrue) &&
			prover.isExactExpression(branches.WhenFalse)
	case shimast.KindPropertyAccessExpression:
		return expression.Name().Text() == lengthProperty && prover.isExactExpression(expression.Expression())
	case shimast.KindCallExpression:
		return isMethodCall(expression, sliceMethod) && prover.analyzer.callsStandardLibrary(expression) &&
			prover.isExactExpression(skipOuter(expression.Expression()).Expression()) &&
			!slices.ContainsFunc(expression.Arguments(), func(argument *shimast.Node) bool {
				_, isNumber := literalNumber(argument)

				return !isNumber
			})
	default:
		return false
	}
}

// sliceMethod is the method that gives a part of a text.
const sliceMethod = "slice"
