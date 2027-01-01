package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// around takes over what a node says about its part: the part runs only behind its conditions.
func (search *stateSearch) around(parent, child *shimast.Node) {
	switch parent.Kind {
	case shimast.KindIfStatement:
		choice := parent.AsIfStatement()
		search.branch(choice.Expression, child == choice.ThenStatement, child == choice.ElseStatement)
	case shimast.KindConditionalExpression:
		choice := parent.AsConditionalExpression()
		search.branch(choice.Condition, child == choice.WhenTrue, child == choice.WhenFalse)
	case shimast.KindBinaryExpression:
		search.besideOperator(parent.AsBinaryExpression(), child)
	case shimast.KindBlock:
		search.behind(parent.AsBlock().Statements.Nodes, child)
	case shimast.KindCaseClause, shimast.KindDefaultClause:
		search.behind(parent.Statements(), child)
	case shimast.KindCaseBlock:
		if child.Kind == shimast.KindDefaultClause || !isInside(search.site, child.Expression()) {
			search.inClause(parent, child)
		}
	default:
	}
}

// besideOperator takes over what the left side says about the right one, which runs only behind it.
func (search *stateSearch) besideOperator(operation *shimast.BinaryExpression, child *shimast.Node) {
	operator := operation.OperatorToken.Kind
	if child == operation.Right {
		search.branch(operation.Left,
			operator == shimast.KindAmpersandAmpersandToken, operator == shimast.KindBarBarToken)
	}
}

// branch takes over a condition for the code that runs when it is true, or when it is false.
func (search *stateSearch) branch(condition *shimast.Node, isForTrue, isForFalse bool) {
	switch {
	case isForTrue:
		search.holds(condition, yes)
	case isForFalse:
		search.holds(condition, no)
	default:
	}
}

// behind takes over the conditions of the statements in front of one that leave the code around them.
func (search *stateSearch) behind(statements []*shimast.Node, place *shimast.Node) {
	for _, statement := range statements[:max(slices.Index(statements, place), settings.FirstElement)] {
		if statement.Kind != shimast.KindIfStatement {
			continue
		}

		choice := statement.AsIfStatement()
		search.branch(choice.Expression,
			choice.ElseStatement != nil && jumpsAway(choice.ElseStatement), jumpsAway(choice.ThenStatement))
	}
}

// inClause takes over that a clause of a switch runs only for its own values, and for those of the
// clauses in front of it that go on into it.
func (search *stateSearch) inClause(block, clause *shimast.Node) {
	clauses := block.AsCaseBlock().Clauses.Nodes
	tested := block.Parent.AsSwitchStatement().Expression
	first := slices.Index(clauses, clause)

	for first > settings.FirstElement && !leavesClause(clauses[first-singleMember]) {
		first--
	}

	entered := clauses[first : slices.Index(clauses, clause)+singleMember]
	for symbol, known := range search.own {
		search.own[symbol] = known.and(search.valuesEntering(symbol, tested, clauses, entered))
	}
}

// valuesEntering are the values of a parameter with which a switch goes to some of its clauses.
func (search *stateSearch) valuesEntering(
	symbol *shimast.Symbol, tested *shimast.Node, clauses, entered []*shimast.Node,
) testedValues {
	if !slices.ContainsFunc(entered, isDefaultClause) {
		values := onlyKinds(noKind)
		for _, clause := range entered {
			values = values.or(search.when(symbol, tested, clause.Expression(), yes))
		}

		return values
	}

	values := everyValue()

	for _, clause := range clauses {
		if !isDefaultClause(clause) && !slices.Contains(entered, clause) {
			values = values.and(search.when(symbol, tested, clause.Expression(), no))
		}
	}

	return values
}

func leavesClause(clause *shimast.Node) bool {
	statements := clause.Statements()

	return len(statements) > settings.EmptyLength && jumpsAway(statements[len(statements)-singleMember])
}

func (search *stateSearch) holds(condition *shimast.Node, given answer) {
	for symbol, known := range search.own {
		search.own[symbol] = known.and(search.whenHolds(symbol, condition, given))
	}
}

// whenHolds are the values that a parameter can have when a condition is true, or false.
func (search *stateSearch) whenHolds(symbol *shimast.Symbol, condition *shimast.Node, given answer) testedValues {
	condition = skipOuter(condition)
	search.steps--

	if search.steps < settings.FirstElement {
		return everyValue()
	}

	switch condition.Kind {
	case shimast.KindPrefixUnaryExpression:
		if negation := condition.AsPrefixUnaryExpression(); negation.Operator == shimast.KindExclamationToken {
			return search.whenHolds(symbol, negation.Operand, given.not())
		}
	case shimast.KindIdentifier:
		return search.whenNamed(symbol, condition, given)
	case shimast.KindCallExpression:
		if search.asksForList(symbol, condition) {
			return whenEqual(onlyKinds(listKind), given)
		}
	case shimast.KindBinaryExpression:
		return search.whenOperation(symbol, condition.AsBinaryExpression(), given)
	default:
	}

	return everyValue()
}

// asksForList reports whether a call is Array.isArray for a parameter.
func (search *stateSearch) asksForList(symbol *shimast.Symbol, call *shimast.Node) bool {
	return len(call.Arguments()) == singleArgument && isMethodCall(call, isArrayMethod) &&
		search.found.isLibraryObject(skipOuter(call.Expression()).Expression(), arrayTypeName) &&
		search.names(symbol, call.Arguments()[settings.FirstArgument])
}

// whenNamed is whenHolds for the parameter itself, and for a constant that holds a condition.
func (search *stateSearch) whenNamed(symbol *shimast.Symbol, name *shimast.Node, given answer) testedValues {
	if !search.names(symbol, name) {
		if condition := constantInitializer(search.found.analyzer.valueSymbol(name)); condition != nil &&
			skipOuter(condition).Kind != shimast.KindIdentifier {
			return search.whenHolds(symbol, condition, given)
		}

		return everyValue()
	}

	if given == yes {
		return truthyValues()
	}

	return falsyValues()
}

func (search *stateSearch) names(symbol *shimast.Symbol, expression *shimast.Node) bool {
	expression = skipOuter(expression)

	return expression.Kind == shimast.KindIdentifier && search.found.analyzer.valueSymbol(expression) == symbol
}

func (search *stateSearch) whenOperation(
	symbol *shimast.Symbol, operation *shimast.BinaryExpression, given answer,
) testedValues {
	left, right := operation.Left, operation.Right

	switch operator := operation.OperatorToken.Kind; operator {
	case shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken:
		first, second := search.whenHolds(symbol, left, given), search.whenHolds(symbol, right, given)
		if (given == yes) == (operator == shimast.KindAmpersandAmpersandToken) {
			return first.and(second)
		}

		return first.or(second)
	case shimast.KindExclamationEqualsEqualsToken:
		return search.whenEqualTo(symbol, left, right, given.not())
	case shimast.KindEqualsEqualsEqualsToken:
		return search.whenEqualTo(symbol, left, right, given)
	case shimast.KindExclamationEqualsToken:
		return search.whenLooselyEqualTo(symbol, left, right, given.not())
	case shimast.KindEqualsEqualsToken:
		return search.whenLooselyEqualTo(symbol, left, right, given)
	default:
		return search.whenObject(symbol, operation, given)
	}
}

// whenObject is whenOperation for the operators that ask an object.
func (search *stateSearch) whenObject(
	symbol *shimast.Symbol, operation *shimast.BinaryExpression, given answer,
) testedValues {
	switch operator := operation.OperatorToken.Kind; {
	case operator == shimast.KindInstanceOfKeyword && search.names(symbol, operation.Left):
		return search.whenInstance(operation.Right, given)
	case operator == shimast.KindInKeyword && given == yes && search.names(symbol, operation.Right):
		return onlyKinds(objectKinds)
	default:
		return everyValue()
	}
}

// whenInstance are the values for which instanceof says yes, or no. The program can give a class of its
// own another answer (Symbol.hasInstance).
func (search *stateSearch) whenInstance(class *shimast.Node, given answer) testedValues {
	class = skipOuter(class)
	if class.Kind != shimast.KindIdentifier || !search.found.isLibraryObject(class, class.Text()) ||
		!search.keepsPrototypes() {
		return everyValue()
	}

	switch kind := kindOfClass(class.Text()); {
	case kind != noKind:
		return whenEqual(onlyKinds(kind), given)
	case given == yes:
		return onlyKinds(objectKinds)
	default:
		return everyValue()
	}
}

// keepsPrototypes reports whether nothing in the program can give an object another class.
func (search *stateSearch) keepsPrototypes() bool {
	index := search.found.storesIndex()

	return len(index.general) == settings.EmptyLength && len(index.named[ancestorMember]) == settings.EmptyLength
}

func whenEqual(values testedValues, given answer) testedValues {
	if given == yes {
		return values
	}

	return values.others()
}

// whenEqualTo are the values of a parameter when two sides are, or are not, strictly equal.
func (search *stateSearch) whenEqualTo(symbol *shimast.Symbol, left, right *shimast.Node, given answer) testedValues {
	return search.when(symbol, left, right, given).and(search.when(symbol, right, left, given))
}

// whenLooselyEqualTo is whenEqualTo for == and !=.
func (search *stateSearch) whenLooselyEqualTo(
	symbol *shimast.Symbol, left, right *shimast.Node, given answer,
) testedValues {
	return search.whenLoose(symbol, left, right, given).and(search.whenLoose(symbol, right, left, given))
}

// when are the values of a parameter when an expression is, or is not, strictly equal to another one.
func (search *stateSearch) when(symbol *shimast.Symbol, tested, other *shimast.Node, given answer) testedValues {
	tested, other = skipOuter(tested), skipOuter(other)

	if tested.Kind == shimast.KindTypeOfExpression && search.names(symbol, tested.Expression()) {
		if kinds, isKnown := kindsNamed(other); isKnown {
			return whenEqual(kinds, given)
		}

		return everyValue()
	}

	if !search.names(symbol, tested) {
		return everyValue()
	}

	values := search.of(other)
	if given == yes || values.isSingle() {
		return whenEqual(values, given)
	}

	return everyValue()
}

// whenLoose is when for == and !=: null and undefined are equal to each other and to nothing else
// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-islooselyequal).
func (search *stateSearch) whenLoose(symbol *shimast.Symbol, tested, other *shimast.Node, given answer) testedValues {
	if skipOuter(tested).Kind == shimast.KindTypeOfExpression {
		return search.when(symbol, tested, other, given)
	}

	if values := search.of(other); search.names(symbol, tested) && values.isSingle() &&
		values.kinds&absentKinds != noKind {
		return whenEqual(onlyKinds(absentKinds), given)
	}

	return everyValue()
}

// kindsNamed are the values for which typeof gives a written name.
func kindsNamed(name *shimast.Node) (testedValues, bool) {
	if !isWrittenText(name) {
		return everyValue(), false
	}

	kinds, isKnown := map[string]valueKind{
		"undefined": undefinedKind, "boolean": booleanKinds, "number": numberKind, "bigint": bigintKind,
		"symbol": symbolKind, "function": functionKind, "object": nullValueKind | ownObjectKinds, "string": noKind,
	}[name.Text()]

	return testedValues{kinds: kinds, texts: nil, isOther: kinds == noKind}, isKnown
}
