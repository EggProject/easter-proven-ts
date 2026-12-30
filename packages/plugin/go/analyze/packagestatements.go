package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// run follows the function from its parameters to its end. declaration is its signature
// in the types of the package, which types reads.
func (evaluator *packageEvaluator) run(declaration *shimast.Node, types *Analyzer) {
	evaluator.bindParameters(declaration, types)

	body := evaluator.function.Body()
	if body.Kind != shimast.KindBlock {
		evaluator.give(body)

		return
	}

	if !evaluator.executeAll(body.AsBlock().Statements.Nodes) {
		evaluator.addReturn(evaluator.function, known(absentValue()))
	}
}

// bindParameters gives every parameter a value of its declared type: the calls of the
// project are checked against it. A parameter that the types do not show is unknown.
// TypeScript also makes a parameter from the comment @this, which gets no argument.
func (evaluator *packageEvaluator) bindParameters(declaration *shimast.Node, types *Analyzer) {
	declared := argumentParameters(declaration)

	for index, parameter := range argumentParameters(evaluator.function) {
		given := evaluator.unknown(parameter)
		if index < len(declared) {
			given = evaluator.parameterValue(parameter.Name(), declared[index], types)
		}

		evaluator.bind(parameter, given)
	}
}

// bind gives a parameter its value, or the default value in the place of undefined.
func (evaluator *packageEvaluator) bind(parameter *shimast.Node, given packageValue) {
	switch {
	case parameter.Name().Kind != shimast.KindIdentifier || isRestParameter(parameter):
		evaluator.skip(parameter)
	case parameter.Initializer() != nil:
		evaluator.store(parameter.Name(), evaluator.withDefault(parameter, given))
	default:
		evaluator.store(parameter.Name(), given)
	}
}

// parameterValue is a value of the declared type of a parameter.
func (evaluator *packageEvaluator) parameterValue(name, declared *shimast.Node, types *Analyzer) packageValue {
	if name.Kind != shimast.KindIdentifier || declared.Type() == nil || isRestParameter(declared) {
		return evaluator.unknown(name)
	}

	written := types.shapeOf(declared.Type())

	inner, isOptional := optionalInner(written)
	if inner.kind != shapeScalar {
		return evaluator.unknown(name)
	}

	if declared.QuestionToken() != nil && !isOptional {
		written = optionalShape(inner)
	}

	given := evaluator.prover.assumeFresh(written, name.Text(), name)
	evaluator.prover.observeValue(name.Text(), given)

	if given.term.Sort == smt.Float {
		evaluator.numbers = append(evaluator.numbers, given.term)
	}

	return known(given)
}

// withDefault is the value of a parameter with a default value, which undefined starts.
func (evaluator *packageEvaluator) withDefault(parameter *shimast.Node, given packageValue) packageValue {
	isMissing := smt.BooleanLiteral(false)

	switch {
	case given.isUnknown():
		isMissing = evaluator.opaque(parameter, smt.Boolean).term
	case given.mayBeAbsent():
		isMissing = *given.absent
		given = knownTerm(given.term)
	default:
	}

	return evaluator.branches(parameter, isMissing,
		func() packageValue { return evaluator.evaluate(parameter.Initializer()) },
		func() packageValue { return given })
}

// give follows a returned expression, each side of a condition on a path of its own.
func (evaluator *packageEvaluator) give(node *shimast.Node) {
	node = skipOuter(node)
	if node.Kind != shimast.KindConditionalExpression {
		evaluator.addReturn(node, evaluator.evaluate(node))

		return
	}

	expression := node.AsConditionalExpression()
	condition := evaluator.condition(expression.Condition)
	state, path := evaluator.state.copied(), evaluator.prover.path

	evaluator.prover.path = appendTerm(path, condition)
	evaluator.give(expression.WhenTrue)

	evaluator.state, evaluator.prover.path = state, appendTerm(path, smt.Not(condition))
	evaluator.give(expression.WhenFalse)
	evaluator.prover.path = path
}

func (evaluator *packageEvaluator) addReturn(node *shimast.Node, given packageValue) {
	evaluator.returns = append(evaluator.returns, packageReturn{
		node: node, value: given, path: evaluator.prover.path, doubts: evaluator.doubts,
	})
}

// executeAll follows statements in their order, and reports whether the end of them
// cannot be reached.
func (evaluator *packageEvaluator) executeAll(statements []*shimast.Node) bool {
	return slices.ContainsFunc(statements, evaluator.execute)
}

// execute follows a statement, and reports whether the code behind it cannot be reached.
func (evaluator *packageEvaluator) execute(statement *shimast.Node) bool {
	switch statement.Kind {
	case shimast.KindReturnStatement, shimast.KindThrowStatement, shimast.KindBreakStatement,
		shimast.KindContinueStatement:
		evaluator.executeLeaving(statement)

		return true
	case shimast.KindBlock:
		return evaluator.executeAll(statement.AsBlock().Statements.Nodes)
	case shimast.KindIfStatement:
		return evaluator.executeIf(statement)
	case shimast.KindExpressionStatement:
		evaluator.evaluate(statement.Expression())
	case shimast.KindVariableStatement:
		evaluator.declare(statement.AsVariableStatement().DeclarationList)
	case shimast.KindEmptyStatement, shimast.KindFunctionDeclaration:
	default:
		return evaluator.executeRepeated(statement)
	}

	return false
}

// executeLeaving follows a statement that ends the code around it.
func (evaluator *packageEvaluator) executeLeaving(statement *shimast.Node) {
	switch {
	case statement.Kind == shimast.KindThrowStatement:
		evaluator.evaluate(statement.Expression())
	case statement.Kind != shimast.KindReturnStatement:
	case statement.Expression() == nil:
		evaluator.addReturn(statement, known(absentValue()))
	default:
		evaluator.give(statement.Expression())
	}
}

// declare follows the declarations of a statement.
func (evaluator *packageEvaluator) declare(list *shimast.Node) {
	isVariable := list.Flags&shimast.NodeFlagsBlockScoped == noFlags
	isUsing := list.Flags&shimast.NodeFlagsUsing != noFlags

	for _, declaration := range list.AsVariableDeclarationList().Declarations.Nodes {
		name, written := declaration.Name(), declaration.Initializer()

		switch {
		case name.Kind != shimast.KindIdentifier || isUsing:
			// using calls a method of its value, now or at the end of the block, or throws.
			evaluator.skip(declaration)
		case written != nil:
			evaluator.store(name, evaluator.evaluate(written))
		case !isVariable || evaluator.repeated == notRepeated && !evaluator.holds(name):
			// var name; leaves the value that the variable has.
			evaluator.store(name, known(absentValue()))
		default:
		}
	}
}

// notRepeated is the number of repeated statements around code that runs once.
const notRepeated = 0

// holds reports whether the function names a variable before its declaration, so that
// it can have a value there.
func (evaluator *packageEvaluator) holds(name *shimast.Node) bool {
	uses := evaluator.analyzer.usesInside(evaluator.function, name.Text())

	return len(uses) > settings.EmptyLength && uses[settings.FirstElement].End() < name.End()
}

// executeIf follows both branches of an if statement. The path behind it says which of
// them came to its end.
func (evaluator *packageEvaluator) executeIf(statement *shimast.Node) bool {
	branch := statement.AsIfStatement()
	condition := evaluator.condition(branch.Expression)
	before, path := evaluator.state.copied(), evaluator.prover.path

	evaluator.prover.path = appendTerm(path, condition)
	thenEnds := evaluator.execute(branch.ThenStatement)
	afterThen, thenPath := evaluator.state, evaluator.prover.path

	evaluator.state, evaluator.prover.path = before, appendTerm(path, smt.Not(condition))
	elseEnds := branch.ElseStatement != nil && evaluator.execute(branch.ElseStatement)

	switch {
	case thenEnds:
	case elseEnds:
		evaluator.state, evaluator.prover.path = afterThen, thenPath
	default:
		evaluator.state = evaluator.mergedState(statement, condition, afterThen, evaluator.state)
		evaluator.prover.path = joinedPath(path, thenPath, evaluator.prover.path)
	}

	return thenEnds && elseEnds
}

// onlyCondition is the length of the path of a branch that found out nothing but its condition.
const onlyCondition = 1

// joinedPath is the path behind two branches that both come to their end. Two that found out
// nothing but their condition add nothing: it holds or it does not.
func joinedPath(before, left, right []smt.Term) []smt.Term {
	left, right = left[len(before):], right[len(before):]
	if len(left) == onlyCondition && len(right) == onlyCondition {
		return before
	}

	return appendTerm(before, smt.Or(smt.And(left...), smt.And(right...)))
}

// executeRepeated follows a statement whose code can run any number of times, start at
// several places or stop at any point. What it assigns is unknown when each part of it
// starts, and behind it.
func (evaluator *packageEvaluator) executeRepeated(statement *shimast.Node) bool {
	if statement.Kind == shimast.KindForStatement {
		if initial := statement.AsForStatement().Initializer; initial != nil {
			evaluator.executeInitializer(initial)
		}
	}

	evaluator.repeated++
	evaluator.forget(statement)
	evaluator.doubt()

	path, state := evaluator.prover.path, evaluator.state.copied()
	part := func(run func() bool) bool {
		evaluator.state, evaluator.prover.path = state.copied(), path

		return run()
	}

	ends := evaluator.executeParts(statement, part)

	evaluator.state, evaluator.prover.path = state, path
	evaluator.repeated--

	return ends
}

func (evaluator *packageEvaluator) executeInitializer(initial *shimast.Node) {
	if initial.Kind == shimast.KindVariableDeclarationList {
		evaluator.declare(initial)
	} else {
		evaluator.evaluate(initial)
	}
}

// executeParts follows each part of a loop, a labelled statement, a switch or a try
// statement on its own. A statement of another kind is not followed.
func (evaluator *packageEvaluator) executeParts(statement *shimast.Node, part func(run func() bool) bool) bool {
	executes := func(body *shimast.Node) func() bool { return func() bool { return evaluator.execute(body) } }

	switch statement.Kind {
	case shimast.KindForStatement:
		loop := statement.AsForStatement()

		return evaluator.executeGuarded(loop.Condition, loop.Statement, part)
	case shimast.KindWhileStatement:
		loop := statement.AsWhileStatement()

		return evaluator.executeGuarded(loop.Expression, loop.Statement, part)
	case shimast.KindDoStatement:
		loop := statement.AsDoStatement()
		part(executes(loop.Statement))

		return runsForever(loop.Expression, loop.Statement)
	case shimast.KindForOfStatement, shimast.KindForInStatement, shimast.KindLabeledStatement:
		part(executes(statement.Statement()))
	case shimast.KindSwitchStatement:
		return evaluator.executeSwitch(statement, part)
	case shimast.KindTryStatement:
		return evaluator.executeTry(statement, part)
	default:
	}

	return false
}

// executeGuarded follows the body of a loop that starts when a condition holds.
func (evaluator *packageEvaluator) executeGuarded(
	condition, body *shimast.Node, part func(run func() bool) bool,
) bool {
	part(func() bool {
		if condition != nil {
			evaluator.prover.path = appendTerm(evaluator.prover.path, evaluator.condition(condition))
		}

		return evaluator.execute(body)
	})

	return runsForever(condition, body)
}

// runsForever reports whether the end of a loop is out of reach: nothing but the code of the
// body can leave the loop, and does not.
func runsForever(condition, body *shimast.Node) bool {
	return (condition == nil || condition.Kind == shimast.KindTrueKeyword) && !leaves(body)
}

// executeSwitch follows every clause of a switch from its start. The end is out of reach
// only when a default is there, no clause leaves, and the last one ends.
func (evaluator *packageEvaluator) executeSwitch(statement *shimast.Node, part func(run func() bool) bool) bool {
	hasDefault, lastEnds := false, false

	for _, clause := range statement.AsSwitchStatement().CaseBlock.AsCaseBlock().Clauses.Nodes {
		hasDefault = hasDefault || clause.Kind == shimast.KindDefaultClause
		lastEnds = part(func() bool {
			return evaluator.executeAll(clause.Statements())
		})
	}

	return hasDefault && lastEnds && !leaves(statement.AsSwitchStatement().CaseBlock)
}

func (evaluator *packageEvaluator) executeTry(statement *shimast.Node, part func(run func() bool) bool) bool {
	parts := statement.AsTryStatement()
	executes := func(body *shimast.Node) bool { return part(func() bool { return evaluator.execute(body) }) }

	ends := executes(parts.TryBlock)
	if parts.CatchClause != nil {
		ends = executes(parts.CatchClause.AsCatchClause().Block) && ends
	}

	if parts.FinallyBlock != nil {
		ends = executes(parts.FinallyBlock) || ends
	}

	return ends
}

// leaves reports whether a break inside a statement leaves it.
func leaves(statement *shimast.Node) bool {
	return firstNode(statement, func(node *shimast.Node) bool {
		return node.Kind == shimast.KindBreakStatement && !isInside(jumpTarget(node), statement)
	}) != nil
}
