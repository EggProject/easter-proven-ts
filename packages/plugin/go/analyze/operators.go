package analyze

import (
	"math"
	"slices"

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

	if unary.Operator == shimast.KindExclamationToken {
		return scalarValue(smt.Not(prover.truthiness(unary.Operand, operand)))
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
	prover.assignChosen(assigned, stored, stored)
}

// assignChosen is assign for a target that holds one value afterwards, and has the obligations
// for the one that it is given.
func (prover *prover) assignChosen(assigned *shimast.Node, given, stored value) {
	assigned = skipOuter(assigned)
	if assigned.Kind != shimast.KindIdentifier {
		prover.assignMember(assigned, given, stored)

		return
	}

	symbol := prover.assignedSymbol(assigned)
	if symbol == nil {
		return
	}

	_, isMet := prover.declared[symbol]
	declared := prover.declaredOf(symbol)

	switch {
	case declared == nil:
		declared = anythingShape()
	case !isMet && prover.keepsCaptured(assigned, declared, given), prover.analyzer.keepsTuplePart(assigned, declared):
	default:
		prover.obligateShape(declared, given, place{
			node:      assigned.Parent,
			target:    target("value assigned to "+assigned.Text(), "", storesText+assigned.Text(), equalsText),
			path:      "",
			condition: nil,
			optional:  false,
			written:   !isMet,
		})
	}

	if prover.state.has(symbol) {
		prover.state.set(symbol, prover.bound(stored, declared, assigned.Text()))
		prover.escape(assigned.Text(), stored)
	} else {
		prover.setOutside(symbol, stored)
	}

	prover.recordVariableWrite(symbol, assigned.Text())
}

// keepsCaptured is keepsWritten for a name that a function around this one declares: what is
// assigned to it is often captured, too, and every value of a captured name has its type.
func (prover *prover) keepsCaptured(assigned *shimast.Node, declared *shape, stored value) bool {
	if !isGivenRight(assigned) {
		return false
	}

	right := skipOuter(assigned.Parent.AsBinaryExpression().Right)
	if right.Kind == shimast.KindIdentifier && !prover.state.has(prover.symbolOf(right)) {
		stored = unknownValue()
	}

	return prover.keepsWritten(declared, right, stored)
}

// keepsTuplePart reports whether a name in an array pattern gets the member of a tuple whose
// type asks for all that the type of the name does: [first] = pair. A list can be shorter.
func (analyzer *Analyzer) keepsTuplePart(assigned *shimast.Node, declared *shape) bool {
	pattern := assigned.Parent
	if pattern.Kind != shimast.KindArrayLiteralExpression || !analyzer.hasConditions(declared) {
		return false
	}

	source := sourceOfPattern(pattern)
	if source == nil {
		return false
	}

	whole, position := analyzer.checkedType(source), slices.Index(pattern.Elements(), assigned)

	return whole != nil && whole.kind == shapeTuple && position != notFound && position < len(whole.members) &&
		analyzer.fulfils(whole.members[position], declared, map[shapePair]bool{})
}

// isGivenRight reports whether the right operand of an assignment is what a target gets.
func isGivenRight(assigned *shimast.Node) bool {
	parent := assigned.Parent
	if parent.Kind != shimast.KindBinaryExpression || parent.AsBinaryExpression().Left != assigned {
		return false
	}

	operator := parent.AsBinaryExpression().OperatorToken.Kind
	_, computes := compoundOperators()[operator]

	return isAssignmentOperator(operator) && !computes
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
		chosen := prover.logicalAssigned(node)

		return prover.assignLogically(expression, &chosen)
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

// assignLogically stores what &&=, ||= or ??= gives. Only the right operand is a new value, and
// only when it ran: the left one has the type of its place already.
func (prover *prover) assignLogically(expression *shimast.BinaryExpression, chosen *chosenOperand) value {
	stored, path := chosen.result, prover.path
	if !stored.isKnown() {
		stored.source = expression.AsNode()
	}

	if chosen.right.source == nil {
		chosen.right.source = expression.Right
	}

	prover.path = appendTerm(path, chosen.ran)
	prover.assignChosen(expression.Left, chosen.right, stored)
	prover.path = path

	return stored
}

// logicalAssigned is the value that &&=, ||= or ??= stores.
func (prover *prover) logicalAssigned(node *shimast.Node) chosenOperand {
	if node.AsBinaryExpression().OperatorToken.Kind == shimast.KindQuestionQuestionEqualsToken {
		return prover.nullishOperand(node)
	}

	return prover.logicalOperand(node)
}

// chosenOperand is the result of &&, || or ??, and what the right operand gives when it ran.
type chosenOperand struct {
	result value
	right  value
	ran    smt.Term
}

// operation evaluates a binary operator without side effects of its own.
func (prover *prover) operation(node *shimast.Node) value {
	expression := node.AsBinaryExpression()
	operator := expression.OperatorToken.Kind

	left := prover.value(expression.Left)

	right := prover.value(expression.Right)
	prover.testedInstance(expression, left)

	if comparison, found := prover.comparedWithUndefined(node, left, right); found {
		return scalarValue(comparison)
	}

	if !left.isScalar() || !right.isScalar() {
		result := prover.opaqueOf(node, nodeText(prover.file, node))
		prover.learnInstance(expression, left, result)

		return result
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
// checked for, or a field that is always there in such an object. An assertion is not checked. A field
// of this counts only when no method can read it before it has its value.
func (analyzer *Analyzer) isInCheckedObject(node *shimast.Node) bool {
	for node.Kind == shimast.KindPropertyAccessExpression {
		field := analyzer.valueSymbol(node.Name())
		if !analyzer.isAlwaysThere(field) {
			return false
		}

		node = node.Expression()
		if node.Kind == shimast.KindThisKeyword {
			return analyzer.isSetForMethods(node, field)
		}
	}

	return node.Kind == shimast.KindIdentifier && hasWrittenType(analyzer.variableOf(node))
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
func (prover *prover) logical(node *shimast.Node) value { return prover.logicalOperand(node).result }

func (prover *prover) logicalOperand(node *shimast.Node) chosenOperand {
	expression := node.AsBinaryExpression()
	left := prover.value(expression.Left)
	path := prover.path
	isCondition := left.isScalar() && left.term.Sort == smt.Boolean

	var decided smt.Term

	if isCondition {
		decided = operandOf(left)
		prover.path = appendTerm(path, rightRuns(expression, decided))
	}

	before := prover.branching()
	right := prover.value(expression.Right)
	after := prover.here()

	prover.path = path
	if !isCondition || !right.isScalar() || right.term.Sort != smt.Boolean {
		ran := prover.opaqueValue(smt.Boolean, "whether "+nodeText(prover.file, expression.Right)+" ran").term
		prover.joinPaths(ran, after, before)

		return chosenOperand{result: prover.unknownOperand(node, left, right, ran), right: right, ran: ran}
	}

	ran := rightRuns(expression, decided)

	if isAnd(expression) {
		prover.joinPaths(decided, after, before)

		return chosenOperand{
			result: withAbsentOperand(scalarValue(smt.And(decided, right.term)), left, right, ran),
			right:  right, ran: ran,
		}
	}

	prover.joinPaths(decided, before, after)

	return chosenOperand{
		result: withAbsentOperand(scalarValue(smt.Or(decided, right.term)), unknownValue(), right, ran),
		right:  right, ran: ran,
	}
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
func (prover *prover) nullish(node *shimast.Node) value { return prover.nullishOperand(node).result }

func (prover *prover) nullishOperand(node *shimast.Node) chosenOperand {
	expression := node.AsBinaryExpression()
	left, path := prover.value(expression.Left), prover.path

	ran := absentTerm(left)
	if !left.mayBeAbsent() {
		ran = prover.opaqueValue(smt.Boolean, "whether "+nodeText(prover.file, expression.Right)+" ran").term
	}

	before := prover.branching()
	prover.path = appendTerm(path, ran)
	right := prover.value(expression.Right)
	prover.joinPaths(ran, prover.here(), before)
	prover.path = path

	result := prover.chosen(node, left, right)
	if result.isScalar() && (!left.isKnown() || left.mayBeAbsent()) {
		result = withAbsentOperand(result, unknownValue(), right, ran)
	}

	return chosenOperand{result: result, right: right, ran: ran}
}

func (prover *prover) conditional(node *shimast.Node) value {
	expression := node.AsConditionalExpression()
	condition := prover.condition(expression.Condition)
	start, path := prover.branching(), prover.path
	prover.path = appendTerm(path, condition)
	whenTrue := prover.value(expression.WhenTrue)
	trueEnd := prover.here()
	prover.startFrom(start)
	prover.path = appendTerm(path, smt.Not(condition))
	whenFalse := prover.value(expression.WhenFalse)

	prover.joinPaths(condition, trueEnd, prover.here())
	prover.path = path
	prover.chooseError(node, condition, whenTrue, whenFalse)

	if whenTrue.isScalar() && whenFalse.isScalar() && whenTrue.term.Sort == whenFalse.term.Sort ||
		whenTrue.object != nil && whenFalse.object != nil {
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
