package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// pathSearch follows the paths through code that do not pass a certain
// expression: a yield in a round of a generator, an await in a round of
// runForever. A path that the code never takes counts too, so a search without
// a result is a proof, and one with a result is none of the opposite.
type pathSearch struct {
	analyzer *Analyzer
	// passes reports whether the evaluation of a node is what a path has to pass.
	passes func(node *shimast.Node) bool
	// reached gets every statement and expression that such a path can reach.
	reached func(node *shimast.Node)
	// leaves says for a function whether every call of it is left with an error. One whose
	// answer is still looked for counts as such a function: a call of itself that ends
	// normally would have to end in another way first.
	leaves map[*shimast.Node]leavingState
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
func (analyzer *Analyzer) newPathSearch(passes func(node *shimast.Node) bool) *pathSearch {
	return &pathSearch{
		analyzer: analyzer, passes: passes, reached: func(*shimast.Node) {},
		leaves: map[*shimast.Node]leavingState{},
	}
}

// everyWay is a search for all paths.
func (analyzer *Analyzer) everyWay() *pathSearch {
	return analyzer.newPathSearch(func(*shimast.Node) bool { return false })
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

// in follows one statement.
func (search *pathSearch) in(statement *shimast.Node) exits {
	if search.passes(statement) {
		found := newExits()
		found.throws = statement.Kind != shimast.KindReturnStatement || search.evaluate(statement.Expression()).throws

		return found
	}

	return search.inside(statement)
}

// inside follows a statement that is not itself what a path has to pass. One of
// another kind only goes on: a path through it that passes nothing is assumed.
func (search *pathSearch) inside(statement *shimast.Node) exits {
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

// inExpression follows an expression, or a statement that consists of them.
func (search *pathSearch) inExpression(node *shimast.Node) exits {
	result := search.evaluate(node)
	found := newExits()
	found.falls, found.throws = result.falls, result.throws

	return found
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

// inSwitch follows a switch from each clause that can be chosen, and from there into the
// next one. The expressions of the clauses run one after the other until one is the value,
// and default is chosen behind all of them (https://tc39.es/ecma262/#sec-runtime-semantics-caseblockevaluation).
func (search *pathSearch) inSwitch(statement *shimast.Node) exits {
	found := search.inExpression(statement.Expression())
	if !found.falls {
		return found
	}

	clauses := statement.AsSwitchStatement().CaseBlock.AsCaseBlock().Clauses.Nodes
	entered := search.enteredClauses(clauses, &found)
	isUnmatched := found.falls && !search.analyzer.namesEveryValue(statement)
	found.falls = false

	if position := slices.IndexFunc(clauses, isDefaultClause); isUnmatched && position != notFound {
		entered[position] = true
		isUnmatched = false
	}

	search.inClauses(clauses, entered, &found)

	found.falls = found.falls || isUnmatched || found.breaks[statement]
	delete(found.breaks, statement)

	return found
}

// inClauses follows the statements of the clauses that are entered. Those of the clause before go
// on into the next one.
func (search *pathSearch) inClauses(clauses []*shimast.Node, entered []bool, found *exits) {
	for position, clause := range clauses {
		if found.falls || entered[position] {
			found.falls = false
			found.add(search.inAll(clause.Statements()))
		}
	}
}

func isDefaultClause(clause *shimast.Node) bool { return clause.Kind == shimast.KindDefaultClause }

// enteredClauses says for each clause of a switch whether its expression can be the value, and
// lets the exits go on as when no expression is.
func (search *pathSearch) enteredClauses(clauses []*shimast.Node, found *exits) []bool {
	entered := make([]bool, len(clauses))

	for position, clause := range clauses {
		if found.falls && clause.Kind == shimast.KindCaseClause {
			found.follow(search.inExpression(clause.Expression()))
			entered[position] = found.falls
		}
	}

	return entered
}

// absentFlags are the flags of undefined and null.
const absentFlags = shimchecker.TypeFlagsUndefined | shimchecker.TypeFlagsNull

// namesEveryValue reports whether the clauses of a switch name every value that the checked
// type of its expression has, so that one of them is always chosen.
func (analyzer *Analyzer) namesEveryValue(statement *shimast.Node) bool {
	// The call graph asks before it is known what the checks of the types rest on.
	if analyzer.recursion == nil {
		return false
	}

	current := analyzer.checker.GetTypeAtLocation(statement.Expression())

	trust := analyzer.trustOf(statement.Expression())
	if current == nil || !trust.checked || trust.absent && !analyzer.acceptsAbsent(current) {
		return false
	}

	named := analyzer.valuesNamed(statement)

	return all(analyzer.unionParts(current), func(part *shimchecker.Type) bool {
		return analyzer.isNamedValue(part, named)
	})
}

// isNamedValue reports whether a type has one value, which is one of those that are named.
func (analyzer *Analyzer) isNamedValue(part *shimchecker.Type, named []*shimchecker.Type) bool {
	if part.Flags()&absentFlags != noFlags {
		return slices.ContainsFunc(named, func(value *shimchecker.Type) bool {
			return value.Flags()&part.Flags()&absentFlags != noFlags
		})
	}

	return part.Flags()&shimchecker.TypeFlagsUnit != noFlags &&
		slices.Contains(named, shimchecker.Checker_getRegularTypeOfLiteralType(analyzer.checker, part))
}

// valuesNamed are the types of the values that the clauses of a switch name.
func (analyzer *Analyzer) valuesNamed(statement *shimast.Node) []*shimchecker.Type {
	var named []*shimchecker.Type

	for _, clause := range statement.AsSwitchStatement().CaseBlock.AsCaseBlock().Clauses.Nodes {
		if clause.Kind == shimast.KindCaseClause {
			value := analyzer.checker.GetTypeAtLocation(clause.Expression())
			named = append(named, shimchecker.Checker_getRegularTypeOfLiteralType(analyzer.checker, value))
		}
	}

	return named
}

// inTry follows a try statement: an error of its block leads into the catch
// clause, and the block of finally runs on every way out.
func (search *pathSearch) inTry(statement *shimast.TryStatement) exits {
	found := search.in(statement.TryBlock)

	if statement.CatchClause != nil && found.throws {
		found.throws = false
		found.add(search.inCatch(statement.CatchClause.AsCatchClause()))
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

// inCatch follows a catch clause. Its pattern takes the error apart first, and that can throw
// (https://tc39.es/ecma262/#sec-runtime-semantics-catchclauseevaluation).
func (search *pathSearch) inCatch(clause *shimast.CatchClause) exits {
	found := search.inExpression(clause.VariableDeclaration)
	if found.falls {
		found.follow(search.in(clause.Block))
	}

	return found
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

	target := jumpedStatement(statement)
	if statement.Kind == shimast.KindBreakStatement {
		found.breaks[target] = true
	} else {
		found.continues[target] = true
	}

	return found
}

// jumpedStatement is the statement that a break leaves or the loop that a continue
// repeats.
func jumpedStatement(jump *shimast.Node) *shimast.Node {
	isBreak := jump.Kind == shimast.KindBreakStatement

	if label := jump.Label(); label != nil {
		return labelTarget(jump, label.Text())
	}

	for current := jump.Parent; current != nil; current = current.Parent {
		if isLoop(current) || isBreak && current.Kind == shimast.KindSwitchStatement {
			return current
		}
	}

	return nil
}

// labelTarget is jumpedStatement for a jump that names a label.
func labelTarget(jump *shimast.Node, label string) *shimast.Node {
	labeled := jump.Parent
	for labeled != nil && (labeled.Kind != shimast.KindLabeledStatement || labeled.Label().Text() != label) {
		labeled = labeled.Parent
	}

	if labeled == nil || jump.Kind == shimast.KindBreakStatement {
		return labeled
	}

	return unlabeled(labeled)
}

// unlabeled is the statement behind its labels.
func unlabeled(statement *shimast.Node) *shimast.Node {
	for statement.Kind == shimast.KindLabeledStatement {
		statement = statement.AsLabeledStatement().Statement
	}

	return statement
}

// loopParts are the parts of a loop: the code that runs once before it, the
// condition of a round, nil when there is none, what each round gives an element to, the
// body, and the code between two rounds.
type loopParts struct {
	before    *shimast.Node
	target    *shimast.Node
	condition *shimast.Node
	body      *shimast.Node
	between   *shimast.Node
}

func partsOfLoop(loop *shimast.Node) loopParts {
	switch loop.Kind {
	case shimast.KindForStatement:
		statement := loop.AsForStatement()

		return loopParts{
			before: statement.Initializer, condition: statement.Condition, target: nil, body: statement.Statement,
			between: statement.Incrementor,
		}
	case shimast.KindWhileStatement:
		statement := loop.AsWhileStatement()

		return loopParts{
			before: nil, condition: statement.Expression, target: nil, body: statement.Statement, between: nil,
		}
	case shimast.KindDoStatement:
		statement := loop.AsDoStatement()

		return loopParts{
			before: nil, condition: statement.Expression, target: nil, body: statement.Statement, between: nil,
		}
	default:
		statement := loop.AsForInOrOfStatement()

		return loopParts{
			before: statement.Expression, condition: nil, target: statement.Initializer, body: statement.Statement,
			between: nil,
		}
	}
}

// runsForever reports whether the condition of a loop never ends it: there is
// none, or it is written as true.
func (parts loopParts) runsForever(loop *shimast.Node) bool {
	return !takesElements(loop) &&
		(parts.condition == nil || skipOuter(parts.condition).Kind == shimast.KindTrueKeyword)
}

// takesElements reports whether a loop is a for...of or a for...in statement.
func takesElements(loop *shimast.Node) bool {
	return loop.Kind == shimast.KindForOfStatement || loop.Kind == shimast.KindForInStatement
}

// beforeRounds follows the code of a loop in front of its first round.
func (search *pathSearch) beforeRounds(loop *shimast.Node, parts loopParts) exits {
	found := search.inExpression(parts.before)
	if found.falls && loop.Kind != shimast.KindDoStatement {
		found.follow(search.inExpression(parts.condition))
	}

	return found
}

// inRound follows a round of a loop to the start of the next one. An iterator can throw when
// it takes a step, and for...in when it reads the keys.
func (search *pathSearch) inRound(loop *shimast.Node, parts loopParts) exits {
	round := search.inExpression(parts.target)
	if round.falls {
		round.follow(search.in(parts.body))
	}

	round.throws = round.throws || takesElements(loop)

	if round.falls || round.continues[loop] {
		round.follow(search.inExpression(parts.between))
	}

	if round.falls {
		round.follow(search.inExpression(parts.condition))
	}

	return round
}

// inLoop follows a loop. Every loop with a condition can end at once, and a loop
// over elements can have none.
func (search *pathSearch) inLoop(loop *shimast.Node) exits {
	parts := partsOfLoop(loop)

	found := search.beforeRounds(loop, parts)
	if !found.falls {
		return found
	}

	search.reached(loop)

	round := search.inRound(loop, parts)
	goesOn := round.falls
	left := round.breaks[loop]

	delete(round.breaks, loop)
	delete(round.continues, loop)

	found.falls, round.falls = false, false
	found.add(round)

	switch {
	case parts.runsForever(loop):
		found.falls = left
	case loop.Kind == shimast.KindDoStatement:
		found.falls = left || goesOn
	default:
		found.falls = true
	}

	return found
}

// everyRound reports whether every round of a loop that is followed by another one passes
// what the search looks for.
func (search *pathSearch) everyRound(loop *shimast.Node) bool {
	return !search.inRound(loop, partsOfLoop(loop)).falls
}

// inEveryRound reports whether every round of a loop that is followed by another one runs a
// node that is asked for, on each way through its code.
func (analyzer *Analyzer) inEveryRound(loop *shimast.Node, asked func(node *shimast.Node) bool) bool {
	return analyzer.newPathSearch(asked).everyRound(loop)
}
