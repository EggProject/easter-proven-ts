package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// statementExecutors are the statements that an execution knows. Every other one
// stops the run.
func (run *execution) statementExecutors() map[shimast.Kind]func(statement *shimast.Node) completion {
	goesOn := func(*shimast.Node) completion { return normalCompletion() }

	return map[shimast.Kind]func(statement *shimast.Node) completion{
		shimast.KindBlock: func(statement *shimast.Node) completion {
			leave := run.enter(run.scope)
			defer leave()

			return run.executeAll(statement.AsBlock().Statements.Nodes)
		},
		shimast.KindExpressionStatement: func(statement *shimast.Node) completion {
			if _, known := run.evaluate(statement.Expression()); !known {
				return run.pending
			}

			return normalCompletion()
		},
		shimast.KindVariableStatement: func(statement *shimast.Node) completion {
			return run.executeDeclarations(statement.AsVariableStatement().DeclarationList)
		},
		shimast.KindIfStatement:       run.executeIf,
		shimast.KindSwitchStatement:   run.executeSwitch,
		shimast.KindTryStatement:      run.executeTry,
		shimast.KindReturnStatement:   run.executeLeaving,
		shimast.KindThrowStatement:    run.executeLeaving,
		shimast.KindBreakStatement:    executeJump,
		shimast.KindContinueStatement: executeJump,
		shimast.KindLabeledStatement:  run.executeLabeled,
		shimast.KindForStatement:      run.executeFor,
		shimast.KindWhileStatement:    run.executeWhile,
		shimast.KindDoStatement:       run.executeWhile,
		shimast.KindForOfStatement:    run.executeForOf,
		shimast.KindEmptyStatement:    goesOn,
		// These run nothing where they stand; functions are declared before.
		shimast.KindFunctionDeclaration:  goesOn,
		shimast.KindInterfaceDeclaration: goesOn,
		shimast.KindTypeAliasDeclaration: goesOn,
		shimast.KindImportDeclaration:    goesOn,
		shimast.KindExportDeclaration:    goesOn,
	}
}

func (run *execution) execute(statement *shimast.Node) completion {
	execute, found := run.statements[statement.Kind]
	if !found || !run.countStep(singleStep) {
		return undecided()
	}

	return execute(statement)
}

// executeAll runs statements, whose functions are declared before the first one
// runs.
func (run *execution) executeAll(statements []*shimast.Node) completion {
	for _, statement := range statements {
		if statement.Kind == shimast.KindFunctionDeclaration && statement.Body() != nil && statement.Symbol() != nil &&
			len(statement.Symbol().Declarations()) == singleDeclaration {
			run.declare(statement.Symbol(), functionValue(statement, run.scope))
		}
	}

	for _, statement := range statements {
		if last := run.execute(statement); last.kind != endsNormally {
			return last
		}
	}

	return normalCompletion()
}

// executeBody runs the body of a function: a block, or the expression of an arrow
// function.
func (run *execution) executeBody(function *shimast.Node) completion {
	if function.Body().Kind == shimast.KindBlock {
		return run.executeAll(function.Body().AsBlock().Statements.Nodes)
	}

	returned, known := run.evaluateReturned(function.Body())
	if !known {
		return run.pending
	}

	return completion{target: nil, value: returned, kind: endsWithReturn}
}

// evaluateReturned is a returned value. A caller that waits for the call waits for
// the promise that it returns, too.
func (run *execution) evaluateReturned(expression *shimast.Node) (executedValue, bool) {
	if run.caller == callerGoesOn {
		return run.evaluate(expression)
	}

	return run.evaluateAwaited(expression)
}

// evaluateAwaited evaluates an expression whose promise the code waits for.
func (run *execution) evaluateAwaited(expression *shimast.Node) (executedValue, bool) {
	awaited := run.awaited
	run.awaited = skipOuter(expression)

	defer func() { run.awaited = awaited }()

	return run.evaluate(expression)
}

func (run *execution) executeDeclarations(list *shimast.Node) completion {
	if list.Flags&(shimast.NodeFlagsLet|shimast.NodeFlagsConst) == noFlags ||
		list.Flags&shimast.NodeFlagsUsing == shimast.NodeFlagsUsing {
		return undecided()
	}

	for _, declaration := range list.AsVariableDeclarationList().Declarations.Nodes {
		content, known := run.firstContent(declaration)
		if !known {
			return run.pending
		}

		if last := run.bind(declaration.Name(), content); last.kind != endsNormally {
			return last
		}
	}

	return normalCompletion()
}

// firstContent is what the initializer of a declaration gives, or undefined.
func (run *execution) firstContent(declaration *shimast.Node) (executedValue, bool) {
	if declaration.Initializer() == nil {
		return undefinedValue(), true
	}

	return run.evaluate(declaration.Initializer())
}

// condition evaluates a condition; without one the answer is true.
func (run *execution) condition(expression *shimast.Node) answer {
	if expression == nil {
		return answered(true)
	}

	evaluated, known := run.evaluate(expression)
	if !known {
		return notKnown()
	}

	truth := evaluated.truth()
	if !truth.isKnown {
		run.pending = undecided()
	}

	return truth
}

func (run *execution) executeIf(node *shimast.Node) completion {
	statement := node.AsIfStatement()
	condition := run.condition(statement.Expression)

	switch {
	case !condition.isKnown:
		return run.pending
	case condition.isTrue:
		return run.execute(statement.ThenStatement)
	case statement.ElseStatement != nil:
		return run.execute(statement.ElseStatement)
	default:
		return normalCompletion()
	}
}

func (run *execution) executeSwitch(node *shimast.Node) completion {
	selected, known := run.evaluate(node.Expression())
	if !known {
		return run.pending
	}

	clauses := node.AsSwitchStatement().CaseBlock.AsCaseBlock().Clauses.Nodes

	first, known := run.selectClause(clauses, selected)
	if !known {
		return run.pending
	}

	last := run.executeClauses(clauses[first:])
	if last.kind == endsWithBreak && last.target == node {
		return normalCompletion()
	}

	return last
}

// executeClauses runs the clauses of a switch one after the other, until one leaves.
func (run *execution) executeClauses(clauses []*shimast.Node) completion {
	leave := run.enter(run.scope)
	defer leave()

	for _, clause := range clauses {
		if last := run.executeAll(clause.Statements()); last.kind != endsNormally {
			return last
		}
	}

	return normalCompletion()
}

// selectClause is the position of the clause where a switch starts, or the number
// of clauses when none fits.
func (run *execution) selectClause(clauses []*shimast.Node, selected executedValue) (int, bool) {
	otherwise := len(clauses)

	for position, clause := range clauses {
		if clause.Kind == shimast.KindDefaultClause {
			otherwise = position

			continue
		}

		if fits := run.fitsClause(clause, selected); !fits.isKnown || fits.isTrue {
			return position, fits.isKnown
		}
	}

	return otherwise, true
}

// fitsClause compares the value of a switch with the one of a clause.
func (run *execution) fitsClause(clause *shimast.Node, selected executedValue) answer {
	tried, known := run.evaluate(clause.Expression())
	if !known {
		return notKnown()
	}

	same := sameValue(selected, tried)
	if !same.isKnown {
		run.pending = undecided()
	}

	return same
}

func (run *execution) executeTry(node *shimast.Node) completion {
	statement := node.AsTryStatement()

	run.guarded++
	last := run.execute(statement.TryBlock)
	run.guarded--

	if last.kind == endsWithThrow && statement.CatchClause != nil {
		last = run.executeCatch(statement.CatchClause.AsCatchClause(), last.value)
	}

	if statement.FinallyBlock == nil || last.kind == endsUndecided {
		return last
	}

	if closing := run.execute(statement.FinallyBlock); closing.kind != endsNormally {
		return closing
	}

	return last
}

func (run *execution) executeCatch(clause *shimast.CatchClause, thrown executedValue) completion {
	leave := run.enter(run.scope)
	defer leave()

	if clause.VariableDeclaration != nil {
		if last := run.bind(clause.VariableDeclaration.Name(), thrown); last.kind != endsNormally {
			return last
		}
	}

	return run.execute(clause.Block)
}

func (run *execution) executeLeaving(statement *shimast.Node) completion {
	last := completion{target: nil, value: undefinedValue(), kind: endsWithReturn}
	if statement.Kind == shimast.KindThrowStatement {
		last.kind = endsWithThrow
	}

	if statement.Expression() != nil {
		evaluated, known := run.evaluateReturned(statement.Expression())
		if !known {
			return run.pending
		}

		last.value = evaluated
	}

	return last
}

func executeJump(statement *shimast.Node) completion {
	last := completion{target: jumpedStatement(statement), value: undefinedValue(), kind: endsWithBreak}
	if statement.Kind == shimast.KindContinueStatement {
		last.kind = endsWithContinue
	}

	return last
}

func (run *execution) executeLabeled(node *shimast.Node) completion {
	last := run.execute(node.AsLabeledStatement().Statement)
	if last.kind == endsWithBreak && last.target == node {
		return normalCompletion()
	}

	return last
}

// afterRound says what follows a round of a loop: another one, or the way in
// which the loop ends.
func afterRound(loop *shimast.Node, last completion) (completion, bool) {
	switch {
	case last.kind == endsNormally || last.kind == endsWithContinue && last.target == loop:
		return normalCompletion(), true
	case last.kind == endsWithBreak && last.target == loop:
		return normalCompletion(), false
	default:
		return last, false
	}
}

// startRound says whether a further round of a loop begins, or the way in which the loop
// ends before it.
func (run *execution) startRound(rounds *repetition, condition *shimast.Node) (completion, bool) {
	if !run.goesOn(rounds) {
		return undecided(), false
	}

	checked := run.condition(condition)
	if !checked.isKnown {
		return run.pending, false
	}

	return normalCompletion(), checked.isTrue
}

func (run *execution) executeWhile(loop *shimast.Node) completion {
	parts := partsOfLoop(loop)
	rounds := newRepetition(loop)

	condition := parts.condition
	if loop.Kind == shimast.KindDoStatement {
		// The first round of do begins without the condition.
		condition = nil
	}

	for {
		if last, starts := run.startRound(rounds, condition); !starts {
			return last
		}

		if last, another := afterRound(loop, run.execute(parts.body)); !another {
			return last
		}

		condition = parts.condition
	}
}

func (run *execution) executeFor(loop *shimast.Node) completion {
	parts := partsOfLoop(loop)
	leave := run.enter(run.scope)

	defer leave()

	if last := run.executeInitializer(parts.before); last.kind != endsNormally {
		return last
	}

	return run.executeRounds(loop, parts)
}

// executeRounds runs the rounds of a for loop.
func (run *execution) executeRounds(loop *shimast.Node, parts loopParts) completion {
	for rounds := newRepetition(loop); ; {
		if last, starts := run.startRound(rounds, parts.condition); !starts {
			return last
		}

		if last, another := afterRound(loop, run.execute(parts.body)); !another {
			return last
		}

		run.renewVariables()

		if last := run.executeInitializer(parts.between); last.kind != endsNormally {
			return last
		}
	}
}

// executeInitializer runs what stands before the first round of a for loop, or between two
// rounds.
func (run *execution) executeInitializer(initializer *shimast.Node) completion {
	switch {
	case initializer == nil:
		return normalCompletion()
	case initializer.Kind == shimast.KindVariableDeclarationList:
		return run.executeDeclarations(initializer)
	default:
		if _, known := run.evaluate(initializer); !known {
			return run.pending
		}

		return normalCompletion()
	}
}

// renewVariables gives the next round of a for loop variables of its own: a
// function that an earlier round made keeps the ones that it saw.
func (run *execution) renewVariables() {
	renewed := &executionScope{parent: run.scope.parent, variables: nil}
	for _, variable := range run.scope.variables {
		renewed.variables = append(
			renewed.variables, &executedVariable{symbol: variable.symbol, content: variable.content})
	}

	run.active[len(run.active)-singleMember] = renewed
	run.scope = renewed
}

func (run *execution) executeForOf(loop *shimast.Node) completion {
	statement := loop.AsForInOrOfStatement()
	if isForAwait(loop) || statement.Initializer.Kind != shimast.KindVariableDeclarationList {
		return undecided()
	}

	iterable, known := run.evaluate(statement.Expression)
	if !known {
		return run.pending
	}

	scope := run.scope

	last := run.each(statement.Expression, iterable, func(element executedValue) completion {
		return run.executeElement(loop, scope, element)
	})
	if last.kind == endsWithBreak && last.target == loop {
		return normalCompletion()
	}

	return last
}

// executeElement runs a round of a for of loop with its element.
func (run *execution) executeElement(loop *shimast.Node, scope *executionScope, element executedValue) completion {
	statement := loop.AsForInOrOfStatement()
	name := statement.Initializer.AsVariableDeclarationList().Declarations.Nodes[settings.FirstElement].Name()

	leave := run.enter(scope)
	defer leave()

	if bound := run.bind(name, element); bound.kind != endsNormally {
		return bound
	}

	round, another := afterRound(loop, run.execute(statement.Statement))
	if another || round.kind != endsNormally {
		return round
	}

	return completion{target: loop, value: undefinedValue(), kind: endsWithBreak}
}

// bind gives the names of a declaration their values.
func (run *execution) bind(name *shimast.Node, content executedValue) completion {
	switch name.Kind {
	case shimast.KindIdentifier:
		run.declare(run.analyzer.checker.GetSymbolAtLocation(name), content)

		return normalCompletion()
	case shimast.KindArrayBindingPattern:
		return run.bindElements(name, content)
	default:
		return run.bindFields(name, content)
	}
}

// bindFields takes an object apart. A field that is computed, a rest and a value
// that is not known stop the run.
func (run *execution) bindFields(pattern *shimast.Node, content executedValue) completion {
	if !content.is(plainForm) {
		return undecided()
	}

	for _, element := range pattern.AsBindingPattern().Elements.Nodes {
		if last := run.bindField(element, content.object); last.kind != endsNormally {
			return last
		}
	}

	return normalCompletion()
}

func (run *execution) bindField(element *shimast.Node, object *executedObject) completion {
	property := element.PropertyName()
	if property == nil {
		property = element.Name()
	}

	if element.AsBindingElement().DotDotDotToken != nil || property.Kind != shimast.KindIdentifier {
		return undecided()
	}

	field, found := object.fields[property.Text()]
	if !found {
		field = undefinedValue()
	}

	return run.bindElement(element, field)
}

// bindElement binds one part of a pattern, with its default for undefined.
func (run *execution) bindElement(element *shimast.Node, content executedValue) completion {
	if element.Initializer() != nil {
		switch content.kind {
		case unknownKind:
			return undecided()
		case undefinedKind:
			evaluated, known := run.evaluate(element.Initializer())
			if !known {
				return run.pending
			}

			content = evaluated
		default:
		}
	}

	return run.bind(element.Name(), content)
}
