package analyze

import (
	"maps"

	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// pathSearch follows the paths through code that do not pass a certain
// expression: a yield in a round of a generator, an await in a round of
// runForever. A path that the code never takes counts too, so a search without
// a result is a proof, and one with a result is none of the opposite.
type pathSearch struct {
	// passes reports whether the evaluation of a node is what a path has to pass.
	passes func(node *shimast.Node) bool
	// reached gets every statement and expression that such a path can reach.
	reached func(node *shimast.Node)
}

// exits are the ways in which a path can leave code without passing the
// expression.
type exits struct {
	// breaks and continues are the statements that a jump leaves or repeats.
	breaks    map[*shimast.Node]bool
	continues map[*shimast.Node]bool
	// falls says that the code behind runs next.
	falls   bool
	returns bool
	throws  bool
}

func newExits() exits {
	return exits{
		breaks: map[*shimast.Node]bool{}, continues: map[*shimast.Node]bool{},
		falls: false, returns: false, throws: false,
	}
}

// fallsThrough are the exits of code that only goes on, or throws.
func fallsThrough(throws bool) exits {
	found := newExits()
	found.falls, found.throws = true, throws

	return found
}

// add joins the exits of code that runs in another case.
func (found *exits) add(other exits) {
	maps.Copy(found.breaks, other.breaks)
	maps.Copy(found.continues, other.continues)

	found.falls = found.falls || other.falls
	found.returns = found.returns || other.returns
	found.throws = found.throws || other.throws
}

// follow joins the exits of the code behind: it decides alone whether the path
// goes on.
func (found *exits) follow(next exits) {
	found.falls = false
	found.add(next)
}

// newPathSearch is a search for paths that pass no such node.
func newPathSearch(passes func(node *shimast.Node) bool) *pathSearch {
	return &pathSearch{passes: passes, reached: func(*shimast.Node) {}}
}

// inAll follows statements in their order.
func (search *pathSearch) inAll(statements []*shimast.Node) exits {
	found := fallsThrough(false)

	for _, statement := range statements {
		if !found.falls {
			break
		}

		found.follow(search.in(statement))
	}

	return found
}

// in follows one statement. A statement of another kind only goes on: a path
// through it that passes nothing is assumed.
func (search *pathSearch) in(statement *shimast.Node) exits {
	search.reached(statement)

	if search.passes(statement) {
		return search.stopped(statement)
	}

	switch statement.Kind {
	case shimast.KindBlock:
		return search.inAll(statement.AsBlock().Statements.Nodes)
	case shimast.KindIfStatement:
		return search.inIf(statement.AsIfStatement())
	case shimast.KindSwitchStatement:
		return search.inSwitch(statement)
	case shimast.KindTryStatement:
		return search.inTry(statement.AsTryStatement())
	case shimast.KindLabeledStatement:
		return search.inLabeled(statement)
	case shimast.KindBreakStatement, shimast.KindContinueStatement:
		return jumpExits(statement)
	case shimast.KindReturnStatement, shimast.KindThrowStatement:
		return search.inLeaving(statement)
	case shimast.KindForStatement, shimast.KindWhileStatement, shimast.KindDoStatement,
		shimast.KindForOfStatement, shimast.KindForInStatement:
		return search.inLoop(statement)
	default:
		return search.inExpression(statement)
	}
}

// stopped are the exits of code on which every path passes the expression: only
// an error can leave it before.
func (*pathSearch) stopped(code *shimast.Node) exits {
	found := newExits()
	found.throws = !isCalm(code)

	return found
}

// inExpression follows an expression, or a statement that consists of them.
func (search *pathSearch) inExpression(node *shimast.Node) exits {
	if node == nil {
		return fallsThrough(false)
	}

	if search.always(node) {
		return search.stopped(node)
	}

	return fallsThrough(!isCalm(node))
}

func (search *pathSearch) inLeaving(statement *shimast.Node) exits {
	found := search.inExpression(statement.Expression())
	if !found.falls {
		return found
	}

	found.falls = false

	if statement.Kind == shimast.KindReturnStatement {
		found.returns = true
	} else {
		found.throws = true
	}

	return found
}

func (search *pathSearch) inIf(statement *shimast.IfStatement) exits {
	found := search.inExpression(statement.Expression)
	if !found.falls {
		return found
	}

	otherwise := fallsThrough(false)
	if statement.ElseStatement != nil {
		otherwise = search.in(statement.ElseStatement)
	}

	found.follow(search.in(statement.ThenStatement))
	found.add(otherwise)

	return found
}

// inSwitch follows a switch from each of its clauses, because the search does
// not know which one is chosen.
func (search *pathSearch) inSwitch(statement *shimast.Node) exits {
	found := search.inExpression(statement.Expression())
	if !found.falls {
		return found
	}

	clauses := statement.AsSwitchStatement().CaseBlock.AsCaseBlock().Clauses.Nodes
	hasDefault := false
	found.falls = false

	for first := range clauses {
		hasDefault = hasDefault || clauses[first].Kind == shimast.KindDefaultClause

		var statements []*shimast.Node
		for _, clause := range clauses[first:] {
			statements = append(statements, clause.Statements()...)
		}

		found.add(search.inAll(statements))
	}

	found.falls = found.falls || !hasDefault || found.breaks[statement]
	delete(found.breaks, statement)

	return found
}

// inTry follows a try statement: an error of its block leads into the catch
// clause, and the block of finally runs on every way out.
func (search *pathSearch) inTry(statement *shimast.TryStatement) exits {
	found := search.in(statement.TryBlock)

	if statement.CatchClause != nil && found.throws {
		found.throws = false
		found.add(search.in(statement.CatchClause.AsCatchClause().Block))
	}

	if statement.FinallyBlock == nil {
		return found
	}

	last := search.in(statement.FinallyBlock)
	if last.falls {
		last.falls = false
		last.add(found)
	}

	return last
}

func (search *pathSearch) inLabeled(statement *shimast.Node) exits {
	found := search.in(statement.AsLabeledStatement().Statement)
	found.falls = found.falls || found.breaks[statement]
	delete(found.breaks, statement)

	return found
}

// jumpExits are the exits of break and continue.
func jumpExits(statement *shimast.Node) exits {
	found := newExits()

	target := jumpTarget(statement)
	if statement.Kind == shimast.KindBreakStatement {
		found.breaks[target] = true
	} else {
		found.continues[target] = true
	}

	return found
}

// jumpTarget is the statement that a break leaves or the loop that a continue
// repeats.
func jumpTarget(jump *shimast.Node) *shimast.Node {
	isBreak := jump.Kind == shimast.KindBreakStatement
	label := jump.Label()

	for current := jump.Parent; current != nil; current = current.Parent {
		switch {
		case label != nil:
			if current.Kind != shimast.KindLabeledStatement || current.Label().Text() != label.Text() {
				continue
			}

			if isBreak {
				return current
			}

			return unlabeled(current)
		case isLoop(current) || isBreak && current.Kind == shimast.KindSwitchStatement:
			return current
		default:
		}
	}

	return nil
}

// unlabeled is the statement behind its labels.
func unlabeled(statement *shimast.Node) *shimast.Node {
	for statement.Kind == shimast.KindLabeledStatement {
		statement = statement.AsLabeledStatement().Statement
	}

	return statement
}

func isLoop(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindForStatement, shimast.KindWhileStatement, shimast.KindDoStatement,
		shimast.KindForOfStatement, shimast.KindForInStatement:
		return true
	default:
		return false
	}
}

// loopParts are the parts of a loop: the code that runs once before it, the
// condition of a round, nil when there is none, the body, and the code between
// two rounds.
type loopParts struct {
	before    *shimast.Node
	condition *shimast.Node
	body      *shimast.Node
	between   *shimast.Node
}

func partsOfLoop(loop *shimast.Node) loopParts {
	switch loop.Kind {
	case shimast.KindForStatement:
		statement := loop.AsForStatement()

		return loopParts{
			before: statement.Initializer, condition: statement.Condition, body: statement.Statement,
			between: statement.Incrementor,
		}
	case shimast.KindWhileStatement:
		statement := loop.AsWhileStatement()

		return loopParts{before: nil, condition: statement.Expression, body: statement.Statement, between: nil}
	case shimast.KindDoStatement:
		statement := loop.AsDoStatement()

		return loopParts{before: nil, condition: statement.Expression, body: statement.Statement, between: nil}
	default:
		statement := loop.AsForInOrOfStatement()

		return loopParts{before: statement.Expression, condition: nil, body: statement.Statement, between: nil}
	}
}

// runsForever reports whether the condition of a loop never ends it: there is
// none, or it is written as true.
func (parts loopParts) runsForever(loop *shimast.Node) bool {
	if loop.Kind == shimast.KindForOfStatement || loop.Kind == shimast.KindForInStatement {
		return false
	}

	return parts.condition == nil || skipOuter(parts.condition).Kind == shimast.KindTrueKeyword
}

// inLoop follows a loop. Every loop with a condition can end at once, and a loop
// over elements can have none.
func (search *pathSearch) inLoop(loop *shimast.Node) exits {
	parts := partsOfLoop(loop)

	found := search.inExpression(parts.before)
	if !found.falls {
		return found
	}

	if loop.Kind != shimast.KindDoStatement {
		found.follow(search.inExpression(parts.condition))

		if !found.falls {
			return found
		}
	}

	round := search.in(parts.body)
	goesOn := round.falls || round.continues[loop]
	left := round.breaks[loop]
	// The steps of an iterator and a pattern in the head can throw.
	round.throws = round.throws || loop.Kind == shimast.KindForOfStatement || loop.Kind == shimast.KindForInStatement ||
		goesOn && !(isCalm(parts.between) && isCalm(parts.condition))

	delete(round.breaks, loop)
	delete(round.continues, loop)

	found.falls, round.falls = false, false
	found.add(round)

	switch {
	case parts.runsForever(loop):
		found.falls = left
	case loop.Kind == shimast.KindDoStatement:
		found.falls = left || goesOn && !search.always(parts.condition)
	default:
		found.falls = true
	}

	return found
}

// everyRound reports whether every round of a loop that is followed by another
// one passes the expression.
func (search *pathSearch) everyRound(loop *shimast.Node) bool {
	parts := partsOfLoop(loop)
	if search.always(parts.condition) || search.always(parts.between) {
		return true
	}

	round := search.in(parts.body)

	return !round.falls && !round.continues[loop]
}

// always reports whether every evaluation of an expression that ends normally
// passes the expression the search looks for. A function that is written there
// does not run.
func (search *pathSearch) always(node *shimast.Node) bool {
	if node == nil || shimast.IsFunctionLike(node) || isTypeNode(node) {
		return false
	}

	search.reached(node)

	if search.passes(node) {
		return true
	}

	switch node.Kind {
	case shimast.KindConditionalExpression:
		choice := node.AsConditionalExpression()

		return search.always(choice.Condition) || search.always(choice.WhenTrue) && search.always(choice.WhenFalse)
	case shimast.KindBinaryExpression:
		if skipsRightSide(node.AsBinaryExpression().OperatorToken.Kind) {
			return search.always(node.AsBinaryExpression().Left)
		}
	case shimast.KindBindingElement:
		// The default value of a pattern runs only for undefined.
		return false
	default:
		if node.Flags&shimast.NodeFlagsOptionalChain != noFlags {
			return search.always(node.Expression())
		}
	}

	return search.alwaysInParts(node)
}

func (search *pathSearch) alwaysInParts(node *shimast.Node) bool {
	found := false

	node.ForEachChild(func(part *shimast.Node) bool {
		found = search.always(part) || found

		return false
	})

	return found
}

// skipsRightSide reports whether an operator may leave its right side out.
func skipsRightSide(operator shimast.Kind) bool {
	switch operator {
	case shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken, shimast.KindQuestionQuestionToken,
		shimast.KindAmpersandAmpersandEqualsToken, shimast.KindBarBarEqualsToken,
		shimast.KindQuestionQuestionEqualsToken:
		return true
	default:
		return false
	}
}

// isCalm reports whether code cannot throw: it consists of written values,
// variables, comparisons and assignments of variables. Everything else can.
func isCalm(node *shimast.Node) bool {
	if node == nil {
		return true
	}

	switch node.Kind {
	case shimast.KindIdentifier, shimast.KindNumericLiteral, shimast.KindStringLiteral,
		shimast.KindNoSubstitutionTemplateLiteral, shimast.KindTrueKeyword, shimast.KindFalseKeyword,
		shimast.KindNullKeyword, shimast.KindArrowFunction, shimast.KindFunctionExpression:
		return true
	case shimast.KindBinaryExpression:
		expression := node.AsBinaryExpression()

		return isCalmOperator(expression.OperatorToken.Kind) && isCalm(expression.Left) && isCalm(expression.Right)
	case shimast.KindBlock, shimast.KindExpressionStatement, shimast.KindVariableStatement,
		shimast.KindVariableDeclarationList, shimast.KindVariableDeclaration, shimast.KindParenthesizedExpression,
		shimast.KindYieldExpression, shimast.KindConditionalExpression, shimast.KindReturnStatement,
		shimast.KindEmptyStatement, shimast.KindIfStatement, shimast.KindBreakStatement,
		shimast.KindContinueStatement:
		return areCalmParts(node)
	default:
		// The asterisk of yield* is one of these: it runs another iterator.
		return isTypeNode(node)
	}
}

func areCalmParts(node *shimast.Node) bool {
	calm := true

	node.ForEachChild(func(part *shimast.Node) bool {
		calm = isCalm(part)

		return !calm
	})

	return calm
}

// isCalmOperator reports whether an operator runs no code of its operands: a
// strict comparison, a logical operator, a comma or a plain assignment.
func isCalmOperator(operator shimast.Kind) bool {
	switch operator {
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindExclamationEqualsEqualsToken, shimast.KindEqualsToken,
		shimast.KindCommaToken:
		return true
	default:
		return skipsRightSide(operator)
	}
}
