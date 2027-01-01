package analyze

import (
	"math"
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// This file asks z3 whether list[index] = value stands at an index below the length of the
// list, so that the write adds no element. What is known comes from the conditions in front of
// the write alone, as in
// https://www.classes.cs.uchicago.edu/archive/2004/fall/32630-1/papers/p321-bodik.pdf, and from the numbers that a
// counter can have.

// boundsQuestion collects what the conditions in front of a write say. A variable stands for
// one value in all of them, because nothing writes it between a condition and the write. A
// length does not: each condition has a constant of its own for it.
type boundsQuestion struct {
	analyzer *Analyzer
	target   *shimast.Node
	numbers  map[*shimast.Symbol]smt.Term
	// lengths are those of the list of the write that the conditions read.
	lengths []smt.Term
	// shown are the texts of the conditions, which often are the goal itself.
	shown []string
	query smt.Query
}

// atPlace is where an expression was evaluated, and the end of the code that can have run from
// there to the write.
type atPlace struct {
	start *shimast.Node
	end   int
}

// staysInBounds reports whether a write at an index adds no element to a list. The list can have
// lost elements since the condition, and the write then puts one back: it still gets no longer
// than it was at the condition. For a list that loses elements in the loop, the caller counts
// the write as one that adds an element all the same.
func (found *growth) staysInBounds(target, index *shimast.Node, list *shimast.Symbol) bool {
	if known, isKnown := found.analyzer.bounds[target]; isKnown {
		return known
	}

	question := &boundsQuestion{
		analyzer: found.analyzer, target: target, numbers: map[*shimast.Symbol]smt.Term{},
		query: smt.Query{
			Declarations: nil, Hypotheses: nil, Goal: smt.BooleanLiteral(false), Observe: nil,
		},
		lengths: nil, shown: nil,
	}
	end := endOfStatement(target)

	for node := target; node.Parent != nil && !shimast.IsFunctionLike(node.Parent); node = node.Parent {
		// A round of a loop around the write runs after the round before it.
		end = max(end, endOfRepetition(node))

		for _, shown := range question.analyzer.conditionsBefore(node) {
			question.addCondition(shown, atPlace{start: shown.expression, end: end}, list)
		}
	}

	isBelow := len(question.lengths) > settings.EmptyLength && question.isBelowOne(index)
	found.analyzer.bounds[target] = isBelow

	return isBelow
}

// isBelowOne reports whether an index is proven to be below one of the lengths. NaN and a
// fraction name no element, so a write there makes no list longer.
func (question *boundsQuestion) isBelowOne(index *shimast.Node) bool {
	position, isKnown := question.numberAt(index, atPlace{start: index, end: endOfStatement(question.target)}, nil)
	if !isKnown {
		return false
	}

	goals := make([]smt.Term, settings.EmptyLength, len(question.lengths))
	for _, length := range question.lengths {
		if slices.Contains(question.shown, smt.Compare(settings.LessThan, position, length).Text) {
			return true
		}

		goals = append(goals, smt.Not(smt.Compare(settings.GreaterOrEqual, position, length)))
	}

	question.query.Goal = smt.Or(goals...)
	result, solveError := question.analyzer.solver.WithLimit(settings.DirectProofLimit).Check(&question.query)

	return solveError == nil && result.Status == smt.Proved
}

// addCondition adds what a condition in front of the write says about numbers, when it names a
// length.
func (question *boundsQuestion) addCondition(shown shownCondition, place atPlace, list *shimast.Symbol) {
	lengths := map[*shimast.Symbol]smt.Term{}

	for _, fact := range factsOf(shown) {
		if !fact.compares() {
			continue
		}

		left, isLeft := question.numberAt(fact.left, place, lengths)
		right, isRight := question.numberAt(fact.right, place, lengths)

		if isLeft && isRight {
			stated := fact.asTerm(left, right)
			question.query.Hypotheses = append(question.query.Hypotheses, stated)
			question.shown = append(question.shown, stated.Text)
		}
	}

	if length, isKnown := lengths[list]; isKnown {
		question.lengths = append(question.lengths, length)
	}
}

// asTerm is what a comparison that was true, or false, says about its sides: a false one also
// holds for NaN.
func (fact shownFact) asTerm(left, right smt.Term) smt.Term {
	operator, opposite := settings.LessThan, settings.LessOrEqual
	if fact.relation == isAtMost {
		operator, opposite = opposite, operator
	}

	if fact.isOpposite {
		return smt.Not(smt.Compare(opposite, right, left))
	}

	return smt.Compare(operator, left, right)
}

// numberAt is the value of an expression that was evaluated at a place, and reports whether it
// is known and still the same one at the write. The lengths are nil where none can be read.
func (question *boundsQuestion) numberAt(
	expression *shimast.Node, place atPlace, lengths map[*shimast.Symbol]smt.Term,
) (smt.Term, bool) {
	expression = skipOuter(expression)

	if number, isNumber := signedNumber(expression); isNumber {
		return smt.Number(number), true
	}

	switch expression.Kind {
	case shimast.KindIdentifier:
		return question.variableAt(expression, place)
	case shimast.KindPropertyAccessExpression:
		return question.lengthAt(expression, place, lengths)
	case shimast.KindBinaryExpression:
		operation := expression.AsBinaryExpression()

		operator, isCalculation := map[shimast.Kind]string{
			shimast.KindPlusToken: addition, shimast.KindMinusToken: settings.Subtraction,
		}[operation.OperatorToken.Kind]
		if !isCalculation {
			return smt.Number(settings.Zero), false
		}

		left, isLeft := question.numberAt(operation.Left, place, lengths)
		right, isRight := question.numberAt(operation.Right, place, lengths)

		return smt.Arithmetic(operator, left, right), isLeft && isRight
	default:
		return smt.Number(settings.Zero), false
	}
}

// lengthAt is numberAt for the length of a list. Without a map for the lengths it is not known.
func (question *boundsQuestion) lengthAt(
	read *shimast.Node, place atPlace, lengths map[*shimast.Symbol]smt.Term,
) (smt.Term, bool) {
	list := question.analyzer.lengthOwner(read)
	if lengths == nil || list == nil || !question.isSteady(list, place) ||
		!question.analyzer.isArrayLike(question.analyzer.checker.GetTypeAtLocation(read.Expression())) {
		return smt.Number(settings.Zero), false
	}

	if _, isKnown := lengths[list]; !isKnown {
		lengths[list] = question.newNumber(lengthFact)
	}

	return lengths[list], true
}

// variableAt is numberAt for a variable. A constant is what its declaration calculates, when
// this is still the same.
func (question *boundsQuestion) variableAt(name *shimast.Node, place atPlace) (smt.Term, bool) {
	symbol := question.analyzer.variableOf(name)
	if symbol == nil || !question.isSteady(symbol, place) || !question.analyzer.givesNumber(name) {
		return smt.Number(settings.Zero), false
	}

	if known, isKnown := question.numbers[symbol]; isKnown {
		return known, true
	}

	value, isKnown := question.constantAt(symbol.ValueDeclaration(), place)
	if !isKnown {
		value = question.newNumber(question.analyzer.factOfInteger(name))
	}

	question.numbers[symbol] = value

	return value, true
}

// factOfInteger is what the program proves about a variable: that it is an integer and which one
// it is at least, or nothing.
func (analyzer *Analyzer) factOfInteger(name *shimast.Node) func(number smt.Term) smt.Term {
	return func(number smt.Term) smt.Term {
		if least, isInteger := analyzer.leastInteger(name, map[*shimast.Symbol]bool{}); isInteger {
			return smt.And(smt.IsInteger(number), smt.Compare(settings.GreaterOrEqual, number, smt.Number(least)))
		}

		return smt.BooleanLiteral(true)
	}
}

// constantAt is numberAt for the value in the declaration of a constant of the same function.
func (question *boundsQuestion) constantAt(declaration *shimast.Node, place atPlace) (smt.Term, bool) {
	if declaration.Kind != shimast.KindVariableDeclaration || !isConstantDeclaration(declaration) ||
		outerFunction(declaration) != outerFunction(question.target) {
		return smt.Number(settings.Zero), false
	}

	return question.numberAt(declaration.Initializer(), atPlace{start: declaration, end: place.end}, nil)
}

// newNumber is a constant of the query for which a fact holds.
func (question *boundsQuestion) newNumber(fact func(number smt.Term) smt.Term) smt.Term {
	name := settings.ConstantNamePrefix + strconv.Itoa(len(question.query.Declarations))
	question.query.Declarations = append(question.query.Declarations, smt.Declaration{Name: name, Sort: smt.Float})
	number := smt.Variable(name, smt.Float)
	question.query.Hypotheses = append(question.query.Hypotheses, fact(number))

	return number
}

// isSteady reports whether nothing can write a variable between a place and the write that is
// judged. Code of another function can run at every place. The incrementor of a for statement
// stands behind its condition and runs in front of it.
func (question *boundsQuestion) isSteady(symbol *shimast.Symbol, place atPlace) bool {
	start := place.start

	return symbol.ValueDeclaration() != nil &&
		!slices.ContainsFunc(question.analyzer.usesOf(symbol), func(use *shimast.Node) bool {
			return isWriteTarget(use) && (outerFunction(use) != outerFunction(question.target) ||
				!isInIncrementor(use, start) && use.End() > start.Pos() && use.Pos() < place.end)
		})
}

// isInIncrementor reports whether a node stands in the last part of the for loop whose condition
// is given: it runs before the condition.
func isInIncrementor(node, condition *shimast.Node) bool {
	loop := condition.Parent

	return loop.Kind == shimast.KindForStatement && loop.AsForStatement().Condition == condition &&
		loop.AsForStatement().Incrementor != nil && isInside(node, loop.AsForStatement().Incrementor)
}

// leastInteger is a number that an expression is never below, and reports whether the expression
// always gives an integer. A counter that starts at an integer and only gets integers added
// stays one: Float64 rounds the sum of two integers to an integer.
func (analyzer *Analyzer) leastInteger(expression *shimast.Node, seen map[*shimast.Symbol]bool) (float64, bool) {
	expression = skipOuter(expression)

	if number, isNumber := signedNumber(expression); isNumber {
		return number, finiteInteger(number)
	}

	if list := analyzer.lengthOwner(expression); list != nil {
		return settings.Zero, analyzer.isArrayLike(analyzer.checker.GetTypeAtLocation(expression.Expression()))
	}

	symbol := analyzer.variableOf(expression)
	if symbol == nil || symbol.ValueDeclaration() == nil || seen[symbol] ||
		symbol.ValueDeclaration().Kind != shimast.KindVariableDeclaration ||
		symbol.ValueDeclaration().Initializer() == nil {
		return settings.Zero, false
	}

	seen[symbol] = true

	least, isInteger := analyzer.leastInteger(symbol.ValueDeclaration().Initializer(), seen)

	return least, isInteger && !slices.ContainsFunc(analyzer.usesOf(symbol), func(use *shimast.Node) bool {
		return isWriteTarget(use) && !addsInteger(use)
	})
}

// addsInteger reports whether a write of a variable is ++, or += with a written integer that is
// not negative.
func addsInteger(use *shimast.Node) bool {
	switch write := withOuter(use).Parent; write.Kind {
	case shimast.KindPrefixUnaryExpression:
		return write.AsPrefixUnaryExpression().Operator == shimast.KindPlusPlusToken
	case shimast.KindPostfixUnaryExpression:
		return write.AsPostfixUnaryExpression().Operator == shimast.KindPlusPlusToken
	case shimast.KindBinaryExpression:
		number, isNumber := literalNumber(write.AsBinaryExpression().Right)

		return write.AsBinaryExpression().OperatorToken.Kind == shimast.KindPlusEqualsToken && isNumber &&
			finiteInteger(number)
	default:
		return false
	}
}

// finiteInteger reports whether a number is an integer that Float64 has without a gap below it.
func finiteInteger(number float64) bool {
	return number == math.Trunc(number) && math.Abs(number) <= smt.LargestSafeInteger
}
