package analyze

import (
	"math"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// sameNumber compares two numbers as === does: NaN equals nothing.
const sameNumber = "==="

func (prover *prover) prefixUnary(node *shimast.Node) value {
	unary := node.AsPrefixUnaryExpression()

	if isIncrement(node) {
		defer prover.forgetTarget(prover.evaluateTarget(unary.Operand))
	}

	operand := prover.value(unary.Operand)
	if isIncrement(node) {
		return prover.increment(unary.Operand, unary.Operator, operand)
	}

	if result, found := prover.unaryResult(unary, operand); found {
		return scalarValue(result)
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// unaryResult is the result of a unary operator without side effects of its own.
func (prover *prover) unaryResult(unary *shimast.PrefixUnaryExpression, operand value) (smt.Term, bool) {
	if operand.isScalar() {
		if result, found := unaryOperation(unary.Operator, operandOf(operand)); found {
			return result, true
		}
	}

	if unary.Operator != shimast.KindExclamationToken {
		return smt.BooleanLiteral(false), false
	}

	return prover.isFalsy(unary.Operand, operand)
}

// isFalsy says when an operand of ! converts to false.
func (prover *prover) isFalsy(node *shimast.Node, operand value) (smt.Term, bool) {
	if operand.isScalar() {
		return smt.Or(absentTerm(operand), isEmptyValue(operand.term)), true
	}

	there, isTaken := prover.isThere(node)

	return smt.Not(there), isTaken
}

// isEmptyValue says that a number or a text converts to false: 0, NaN and the empty text
// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-toboolean).
func isEmptyValue(term smt.Term) smt.Term {
	if term.Sort == smt.String {
		return smt.Not(smt.IsNotEmpty(term))
	}

	return smt.Or(
		smt.Compare(sameNumber, term, smt.Number(settings.Zero)), smt.Not(smt.Compare(sameNumber, term, term)),
	)
}

// unaryOperation encodes unary -, unary +, ~ and ! on a known operand.
func unaryOperation(operator shimast.Kind, operand smt.Term) (smt.Term, bool) {
	switch {
	case operator == shimast.KindMinusToken && operand.Sort == smt.Float:
		return negated(operand), true
	case operator == shimast.KindPlusToken && operand.Sort == smt.Float:
		return operand, true
	case operator == shimast.KindTildeToken && operand.Sort == smt.Float:
		return smt.BitwiseNot(operand), true
	case operator == shimast.KindExclamationToken && operand.Sort == smt.Boolean:
		return smt.Not(operand), true
	default:
		return operand, false
	}
}

// negated is unary -. The operand of -1 is a number that is known, and so is
// the result.
func negated(operand smt.Term) smt.Term {
	if number, literal := operand.NumberLiteral(); literal {
		return smt.Number(-number)
	}

	return smt.Negate(operand)
}

// increment applies ++ or -- to target and returns the new value.
func (prover *prover) increment(target *shimast.Node, operator shimast.Kind, old value) value {
	updated := unknownValue()

	if old.isScalar() && old.term.Sort == smt.Float {
		operation := addition
		if operator == shimast.KindMinusMinusToken {
			operation = settings.Subtraction
		}

		updated = scalarValue(smt.Arithmetic(operation, operandOf(old), smt.Number(incrementStep)))
	}

	prover.assign(target, updated)

	return updated
}

// assign stores a value in an assignment target. A binding, field or element
// declared with a type gets the obligations of that type for the stored value.
func (prover *prover) assign(assigned *shimast.Node, stored value) {
	assigned = skipOuter(assigned)
	if assigned.Kind != shimast.KindIdentifier {
		prover.assignMember(assigned, stored)

		return
	}

	symbol := prover.assignedSymbol(assigned)
	if symbol == nil {
		return
	}

	declared, found := prover.declared[symbol]
	if found {
		prover.obligateShape(declared, stored, place{
			node:      assigned.Parent,
			target:    target("value assigned to "+assigned.Text(), "", storesText+assigned.Text(), equalsText),
			path:      "",
			condition: nil,
			optional:  false,
			written:   false,
		})
	} else {
		declared = anythingShape()
	}

	if prover.state.has(symbol) {
		prover.state.set(symbol, prover.bound(stored, declared, assigned.Text()))
		prover.escape(assigned.Text(), stored)
	}
}

// evaluateTarget evaluates the object and the key of the member an assignment
// writes. They run once, before the right side, so the write finds their values
// in targets until the function it returns is called.
func (prover *prover) evaluateTarget(assigned *shimast.Node) []*shimast.Node {
	assigned = skipOuter(assigned)
	if !isMemberAccess(assigned) {
		return nil
	}

	parts := targetPartsOf(assigned)
	for _, part := range parts {
		prover.targets[part] = prover.value(part)
	}

	return parts
}

// forgetTarget ends what evaluateTarget began: the parts are evaluated again
// where they are read the next time.
func (prover *prover) forgetTarget(parts []*shimast.Node) {
	for _, part := range parts {
		delete(prover.targets, part)
	}
}

// assignedSymbol is the variable an identifier names where it is assigned. A
// shorthand property { name } of a pattern names a property too.
func (prover *prover) assignedSymbol(identifier *shimast.Node) *shimast.Symbol {
	if property := identifier.Parent; property != nil && property.Kind == shimast.KindShorthandPropertyAssignment {
		return prover.analyzer.checker.GetShorthandAssignmentValueSymbol(property)
	}

	return prover.symbolOf(identifier)
}

// arithmeticOperators maps the JavaScript arithmetic operators to their
// SMT operation.
func arithmeticOperators() map[shimast.Kind]string {
	return map[shimast.Kind]string{
		shimast.KindPlusToken: addition, shimast.KindMinusToken: settings.Subtraction,
		shimast.KindAsteriskToken: multiplication, shimast.KindSlashToken: division,
		shimast.KindPercentToken: remainder, shimast.KindAsteriskAsteriskToken: power,
		shimast.KindAmpersandToken: "&", shimast.KindBarToken: "|", shimast.KindCaretToken: "^",
		shimast.KindLessThanLessThanToken: "<<", shimast.KindGreaterThanGreaterThanToken: ">>",
		shimast.KindGreaterThanGreaterThanGreaterThanToken: ">>>",
	}
}

// compoundOperators maps the compound assignments to their arithmetic.
func compoundOperators() map[shimast.Kind]string {
	return map[shimast.Kind]string{
		shimast.KindPlusEqualsToken: addition, shimast.KindMinusEqualsToken: settings.Subtraction,
		shimast.KindAsteriskEqualsToken: multiplication, shimast.KindSlashEqualsToken: division,
		shimast.KindPercentEqualsToken: remainder, shimast.KindAsteriskAsteriskEqualsToken: power,
		shimast.KindAmpersandEqualsToken: "&", shimast.KindBarEqualsToken: "|", shimast.KindCaretEqualsToken: "^",
		shimast.KindLessThanLessThanEqualsToken: "<<", shimast.KindGreaterThanGreaterThanEqualsToken: ">>",
		shimast.KindGreaterThanGreaterThanGreaterThanEqualsToken: ">>>",
	}
}

// relationOperators maps the JavaScript relational operators to their
// comparison.
func relationOperators() map[shimast.Kind]string {
	return map[shimast.Kind]string{
		shimast.KindLessThanToken:          settings.LessThan,
		shimast.KindLessThanEqualsToken:    settings.LessOrEqual,
		shimast.KindGreaterThanToken:       settings.GreaterThan,
		shimast.KindGreaterThanEqualsToken: settings.GreaterOrEqual,
	}
}

func (prover *prover) binary(node *shimast.Node) value {
	expression := node.AsBinaryExpression()

	switch expression.OperatorToken.Kind {
	case shimast.KindEqualsToken:
		defer prover.forgetTarget(prover.evaluateTarget(expression.Left))

		stored := prover.value(expression.Right)
		prover.assign(expression.Left, stored)

		return prover.assignedValue(expression.Left, stored)
	case shimast.KindCommaToken:
		prover.value(expression.Left)

		return prover.value(expression.Right)
	case shimast.KindAmpersandAmpersandToken, shimast.KindBarBarToken:
		return prover.logical(node)
	case shimast.KindQuestionQuestionToken:
		return prover.nullish(node)
	default:
		if isAssignmentOperator(expression.OperatorToken.Kind) {
			return prover.compoundAssignment(node)
		}

		return prover.operation(node)
	}
}

// assignedValue is the value of an assignment. A literal in it is the object that
// the variable holds from then on, under the type of the variable.
func (prover *prover) assignedValue(assigned *shimast.Node, stored value) value {
	assigned = skipOuter(assigned)
	if identityOf(stored) == nil || assigned.Kind != shimast.KindIdentifier {
		return stored
	}

	if held, found := prover.state.get(prover.assignedSymbol(assigned)); found {
		return held
	}

	return stored
}

// compoundAssignment evaluates the compound assignments. The logical ones store
// what the operator gives: the old value again when the right side does not run.
func (prover *prover) compoundAssignment(node *shimast.Node) value {
	expression := node.AsBinaryExpression()
	defer prover.forgetTarget(prover.evaluateTarget(expression.Left))

	operation, modelled := compoundOperators()[expression.OperatorToken.Kind]
	if !modelled {
		stored := prover.logicalAssigned(node)
		if !stored.isKnown() {
			stored.source = node
		}

		prover.assign(expression.Left, stored)

		return stored
	}

	left := prover.value(expression.Left)
	right := prover.value(expression.Right)

	stored := unknownValue()
	if left.isScalar() && right.isScalar() {
		stored = prover.arithmetic(node, operation, left, right)
	}

	prover.assign(expression.Left, stored)

	return stored
}

// logicalAssigned is the value that &&=, ||= or ??= stores.
func (prover *prover) logicalAssigned(node *shimast.Node) value {
	if node.AsBinaryExpression().OperatorToken.Kind == shimast.KindQuestionQuestionEqualsToken {
		return prover.nullish(node)
	}

	return prover.logical(node)
}

// operation evaluates a binary operator without side effects of its own.
func (prover *prover) operation(node *shimast.Node) value {
	expression := node.AsBinaryExpression()
	operator := expression.OperatorToken.Kind

	left := prover.value(expression.Left)

	right := prover.value(expression.Right)
	if comparison, found := prover.comparedWithUndefined(node, left, right); found {
		return scalarValue(comparison)
	}

	if !left.isScalar() || !right.isScalar() {
		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	if operation, found := arithmeticOperators()[operator]; found {
		return prover.arithmetic(node, operation, left, right)
	}

	prover.compareLengths(left.term, right.term)

	relation, found := relationOperators()[operator]
	if found && left.term.Sort == smt.Float && right.term.Sort == smt.Float {
		return scalarValue(smt.Compare(relation, operandOf(left), operandOf(right)))
	}

	if equality, found := equalityOperators()[operator]; found {
		return scalarValue(equality(
			prover.comparedWith(expression.Left, left, right), prover.comparedWith(expression.Right, right, left),
		))
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// comparedWith is a value as === has to see it beside another one. An element of a list and a
// value under a key can be undefined where their type does not say so. Equal to a value that can
// be undefined, such a value does not show that either of them is there. A field that a type
// declares is there: every object is checked for it where it gets the type.
func (prover *prover) comparedWith(node *shimast.Node, compared, other value) value {
	if compared.mayBeAbsent() || !other.mayBeAbsent() || prover.analyzer.isDeclaredField(node) ||
		prover.analyzer.isPresentAt(node) {
		return compared
	}

	return compared.withAbsent(prover.opaqueValue(smt.Boolean, nodeText(prover.file, node)+" is undefined").term)
}

// isDeclaredField reports whether an expression is a field that a type declares without undefined,
// or a constant that is made of one, in an object that was checked for that type.
func (analyzer *Analyzer) isDeclaredField(node *shimast.Node) bool {
	node = skipOuter(node)

	symbol := analyzer.variableOf(node)
	if symbol == nil {
		return node.Kind == shimast.KindPropertyAccessExpression && analyzer.isInCheckedObject(node)
	}

	declaration := symbol.ValueDeclaration()

	switch {
	case declaration == nil:
		return false
	case declaration.Kind == shimast.KindBindingElement:
		return analyzer.isDeclaredPart(declaration)
	case !isConstant(symbol) || declaration.Initializer() == nil:
		return false
	default:
		field := skipOuter(declaration.Initializer())

		return field.Kind == shimast.KindPropertyAccessExpression && analyzer.isInCheckedObject(field)
	}
}

// isDeclaredPart is isDeclaredField for a name of a pattern, as in const { price } = item.
func (analyzer *Analyzer) isDeclaredPart(element *shimast.Node) bool {
	pattern := element.Parent
	if pattern.Kind != shimast.KindObjectBindingPattern || element.AsBindingElement().DotDotDotToken != nil ||
		pattern.Parent.Kind != shimast.KindVariableDeclaration || !isConstantDeclaration(pattern.Parent) ||
		pattern.Parent.Initializer() == nil {
		return false
	}

	object := pattern.Parent.Initializer()
	name, isKnown := analyzer.propertyName(keyOfPart(element))

	return isKnown && analyzer.isInCheckedObject(object) && analyzer.isAlwaysThere(
		analyzer.checker.GetPropertyOfType(analyzer.checker.GetTypeAtLocation(object), name))
}

// isInCheckedObject reports whether a name is a variable with a written type, which its value is
// checked for, or a field that is always there in such an object. An assertion is not checked.
func (analyzer *Analyzer) isInCheckedObject(node *shimast.Node) bool {
	for node.Kind == shimast.KindPropertyAccessExpression {
		if !analyzer.isAlwaysThere(analyzer.valueSymbol(node.Name())) {
			return false
		}

		node = node.Expression()
	}

	return node.Kind == shimast.KindThisKeyword ||
		node.Kind == shimast.KindIdentifier && hasWrittenType(analyzer.variableOf(node))
}

// isAlwaysThere reports whether the declaration of a field says that it always has a value. A
// class can declare one with an exclamation mark that never gets a value.
func (analyzer *Analyzer) isAlwaysThere(field *shimast.Symbol) bool {
	return field != nil && len(field.Declarations()) != settings.EmptyLength &&
		analyzer.kindsOfType(analyzer.checker.GetTypeOfSymbol(field))&undefinedValues == noValues &&
		all(field.Declarations(), func(declaration *shimast.Node) bool {
			mark := declaration.PostfixToken()

			return mark == nil || mark.Kind != shimast.KindExclamationToken
		})
}

func hasWrittenType(symbol *shimast.Symbol) bool {
	if symbol == nil || len(symbol.Declarations()) != singleDeclaration {
		return false
	}

	declaration := symbol.Declarations()[settings.FirstElement]

	return declaration.Type() != nil &&
		(declaration.Kind == shimast.KindParameter || declaration.Kind == shimast.KindVariableDeclaration)
}

// undefinedComparison evaluates value === undefined and value !== undefined
// (and == and !=, since no known value is null) for a known value.
func undefinedComparison(operator shimast.Kind, left, right value) (smt.Term, bool) {
	var none smt.Term

	if isUndefined(left) {
		left, right = right, left
	}

	if !isUndefined(right) || !left.isKnown() && !isUndefined(left) {
		return none, false
	}

	switch operator {
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindEqualsEqualsToken:
		return absentTerm(left), true
	case shimast.KindExclamationEqualsEqualsToken, shimast.KindExclamationEqualsToken:
		return smt.Not(absentTerm(left)), true
	default:
		return none, false
	}
}

// isUndefined reports whether a value is undefined itself.
func isUndefined(current value) bool {
	return !current.isScalar() && current.object == nil && current.array == nil && current.mayBeAbsent() &&
		current.absent.Text == settings.TrueText
}

// equalityOperators maps === and !== to their encoding.
func equalityOperators() map[shimast.Kind]func(left, right value) smt.Term {
	return map[shimast.Kind]func(left, right value) smt.Term{
		shimast.KindEqualsEqualsEqualsToken: strictEqualValues,
		shimast.KindExclamationEqualsEqualsToken: func(left, right value) smt.Term {
			return smt.Not(strictEqualValues(left, right))
		},
	}
}

// operandOf is what an operator on numbers or booleans sees of a value: the
// number that undefined converts to is NaN, and its boolean is false
// (ECMAScript, ToNumber and ToBoolean).
func operandOf(current value) smt.Term {
	if !current.mayBeAbsent() {
		return current.term
	}

	switch current.term.Sort {
	case smt.Float:
		return smt.IfThenElse(*current.absent, smt.Number(math.NaN()), current.term)
	case smt.Boolean:
		return smt.And(smt.Not(*current.absent), current.term)
	default:
		return current.term
	}
}

// strictEqualValues is === on two values: undefined equals undefined and
// nothing else (ECMAScript, IsStrictlyEqual).
func strictEqualValues(left, right value) smt.Term {
	equal := strictEqual(left.term, right.term)
	if !left.mayBeAbsent() && !right.mayBeAbsent() {
		return equal
	}

	leftAbsent, rightAbsent := absentTerm(left), absentTerm(right)

	return smt.Or(
		smt.And(leftAbsent, rightAbsent),
		smt.And(smt.Not(leftAbsent), smt.Not(rightAbsent), equal),
	)
}

// strictEqual evaluates ===. Values of different types are never strictly
// equal.
func strictEqual(left, right smt.Term) smt.Term {
	if left.Sort != right.Sort {
		return smt.BooleanLiteral(false)
	}

	if left.Sort == smt.Float {
		return smt.Compare(sameNumber, left, right)
	}

	return smt.Equal(left, right)
}

// arithmetic encodes the arithmetic and bitwise operators on two numbers, and +
// with a text.
func (prover *prover) arithmetic(node *shimast.Node, operation string, left, right value) value {
	switch {
	case left.term.Sort == smt.Float && right.term.Sort == smt.Float:
		return prover.calculation(node, operation, operandOf(left), operandOf(right))
	case operation == addition && (left.term.Sort == smt.String || right.term.Sort == smt.String):
		return prover.joined(node, left, right)
	}

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// logical evaluates && and ||. The right operand runs only when the left one
// lets it, so its obligations get that guard. The left operand decides by its
// boolean, which is false for undefined, and the result is the operand itself,
// which can still be undefined (ECMAScript, Binary Logical Operators).
func (prover *prover) logical(node *shimast.Node) value {
	expression := node.AsBinaryExpression()
	left := prover.value(expression.Left)
	path := prover.path
	isCondition := left.isScalar() && left.term.Sort == smt.Boolean

	var decided smt.Term

	if isCondition {
		decided = operandOf(left)
		prover.path = appendTerm(path, rightRuns(expression, decided))
	}

	before := prover.state.copied()
	right := prover.value(expression.Right)
	after := prover.state

	prover.path = path
	if !isCondition || !right.isScalar() || right.term.Sort != smt.Boolean {
		ran := prover.opaqueValue(smt.Boolean, "whether "+nodeText(prover.file, expression.Right)+" ran").term
		prover.state = mergeState(ran, after, before)

		return prover.unknownOperand(node, left, right, ran)
	}

	if isAnd(expression) {
		prover.state = mergeState(decided, after, before)

		return withAbsentOperand(scalarValue(smt.And(decided, right.term)), left, right, decided)
	}

	prover.state = mergeState(decided, before, after)

	return withAbsentOperand(scalarValue(smt.Or(decided, right.term)), unknownValue(), right, smt.Not(decided))
}

// isAnd reports whether an operator is && or &&=, not || or ||=.
func isAnd(expression *shimast.BinaryExpression) bool {
	return expression.OperatorToken.Kind == shimast.KindAmpersandAmpersandToken ||
		expression.OperatorToken.Kind == shimast.KindAmpersandAmpersandEqualsToken
}

// rightRuns is the condition under which the right operand of && or || runs,
// given the boolean of the left one.
func rightRuns(expression *shimast.BinaryExpression, decided smt.Term) smt.Term {
	if isAnd(expression) {
		return decided
	}

	return smt.Not(decided)
}

// unknownOperand is the result of && or || on operands whose boolean the prover
// does not follow. ran is the condition under which the right one ran.
func (prover *prover) unknownOperand(node *shimast.Node, left, right value, ran smt.Term) value {
	result := prover.chosen(node, left, right)
	if !result.isScalar() {
		return result
	}

	operator := node.AsBinaryExpression().OperatorToken.Kind
	if operator == shimast.KindBarBarToken || operator == shimast.KindBarBarEqualsToken {
		// A left operand that is undefined is never the result of ||.
		left = unknownValue()
	}

	return withAbsentOperand(result, left, right, ran)
}

// withAbsentOperand is the result of a logical operator, undefined when the
// operand it stands for is: the left one, or the right one when it ran.
func withAbsentOperand(result, left, right value, ran smt.Term) value {
	if left.mayBeAbsent() {
		result = result.withAbsent(*left.absent)
	}

	if right.mayBeAbsent() {
		result = result.withAbsent(smt.And(ran, *right.absent))
	}

	return result
}

// nullish evaluates left ?? right, an unknown value that is undefined only when
// both operands are. The right one runs when the left one is undefined or null, so
// its obligations get that guard, and what it assigns is assigned only then.
func (prover *prover) nullish(node *shimast.Node) value {
	expression := node.AsBinaryExpression()
	left, path := prover.value(expression.Left), prover.path

	ran := absentTerm(left)
	if !left.mayBeAbsent() {
		ran = prover.opaqueValue(smt.Boolean, "whether "+nodeText(prover.file, expression.Right)+" ran").term
	}

	before := prover.state.copied()
	prover.path = appendTerm(path, ran)
	right := prover.value(expression.Right)
	prover.state, prover.path = mergeState(ran, prover.state, before), path

	result := prover.chosen(node, left, right)
	if !result.isScalar() || left.isKnown() && !left.mayBeAbsent() {
		return result
	}

	return withAbsentOperand(result, unknownValue(), right, ran)
}

func (prover *prover) conditional(node *shimast.Node) value {
	expression := node.AsConditionalExpression()
	condition := prover.condition(expression.Condition)
	before, path := prover.state.copied(), prover.path
	prover.path = appendTerm(path, condition)
	whenTrue := prover.value(expression.WhenTrue)
	trueState := prover.state
	prover.state, prover.path = before.copied(), appendTerm(path, smt.Not(condition))
	whenFalse := prover.value(expression.WhenFalse)

	prover.state, prover.path = mergeState(condition, trueState, prover.state), path
	if whenTrue.isScalar() && whenFalse.isScalar() && whenTrue.term.Sort == whenFalse.term.Sort {
		return mergeValue(condition, whenTrue, whenFalse)
	}

	return prover.chosen(node, whenTrue, whenFalse)
}

// calculation encodes the arithmetic and bitwise operators on two numbers.
func (prover *prover) calculation(node *shimast.Node, operation string, left, right smt.Term) value {
	switch operation {
	case addition, settings.Subtraction, multiplication, division:
		return scalarValue(smt.Arithmetic(operation, left, right))
	case remainder:
		return prover.approximated(node, operation, []smt.Term{left, right},
			func(result smt.Term) smt.Approximation { return smt.Remainder(left, right, result) })
	case power:
		return prover.approximated(node, operation, []smt.Term{left, right},
			func(result smt.Term) smt.Approximation { return smt.Power(left, right, result) })
	default:
		return scalarValue(smt.Bitwise(operation, left, right))
	}
}

// joined encodes + where one operand is a text.
func (prover *prover) joined(node *shimast.Node, left, right value) value {
	expression := node.AsBinaryExpression()
	leftText, _ := prover.textOf(expression.Left, left)
	rightText, _ := prover.textOf(expression.Right, right)

	return scalarValue(smt.Concatenate(leftText, rightText))
}
