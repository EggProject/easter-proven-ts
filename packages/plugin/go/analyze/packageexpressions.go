package analyze

import (
	"math"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// evaluate follows an expression in the code of a package.
func (evaluator *packageEvaluator) evaluate(node *shimast.Node) packageValue {
	return evaluator.evaluateForm(skipOuter(node))
}

// evaluateForm follows a literal, or an expression by its form.
func (evaluator *packageEvaluator) evaluateForm(node *shimast.Node) packageValue {
	switch node.Kind {
	case shimast.KindNumericLiteral, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral,
		shimast.KindTrueKeyword, shimast.KindFalseKeyword:
		return known(evaluator.prover.expressions[node.Kind](node))
	case shimast.KindNullKeyword:
		return ofKind(nullKind)
	case shimast.KindFunctionExpression, shimast.KindArrowFunction, shimast.KindRegularExpressionLiteral:
		return ofKind(objectKind)
	case shimast.KindObjectLiteralExpression, shimast.KindArrayLiteralExpression, shimast.KindNewExpression,
		shimast.KindClassExpression:
		evaluator.skip(node)

		return ofKind(objectKind)
	default:
		return evaluator.evaluateOperation(node)
	}
}

// evaluateOperation follows the expressions that have others inside.
func (evaluator *packageEvaluator) evaluateOperation(node *shimast.Node) packageValue {
	switch node.Kind {
	case shimast.KindIdentifier:
		return evaluator.identifier(node)
	case shimast.KindConditionalExpression:
		return evaluator.conditional(node)
	case shimast.KindBinaryExpression:
		return evaluator.binary(node)
	case shimast.KindTemplateExpression:
		return evaluator.template(node)
	case shimast.KindPropertyAccessExpression:
		return evaluator.property(node)
	case shimast.KindCallExpression:
		return evaluator.call(node)
	default:
		return evaluator.evaluateUnary(node)
	}
}

// evaluateUnary follows the operators with one operand.
func (evaluator *packageEvaluator) evaluateUnary(node *shimast.Node) packageValue {
	switch node.Kind {
	case shimast.KindPrefixUnaryExpression:
		return evaluator.prefix(node)
	case shimast.KindPostfixUnaryExpression:
		postfix := node.AsPostfixUnaryExpression()

		return evaluator.increment(node, postfix.Operand, postfix.Operator).before
	case shimast.KindTypeOfExpression:
		return evaluator.typeOf(node)
	case shimast.KindVoidExpression:
		evaluator.evaluate(node.Expression())

		return known(absentValue())
	default:
		return evaluator.skip(node)
	}
}

// identifier is the value of a variable of the function, of a constant of a module that
// is written as a number or text, or of a global constant.
func (evaluator *packageEvaluator) identifier(node *shimast.Node) packageValue {
	symbol := evaluator.analyzer.checker.GetSymbolAtLocation(node)
	if current, found := evaluator.state.get(symbol); found {
		return current
	}

	if evaluator.prover.isUndefinedIdentifier(node) {
		return known(absentValue())
	}

	if number, found := evaluator.prover.globalNumber(node); found {
		return known(number)
	}

	if written := evaluator.writtenConstant(symbol); written != nil {
		// The constant can stand in another file, and a node counts its place from the start
		// of its own.
		using := evaluator.prover.file
		evaluator.prover.file = sourceFileOf(written)
		constant := evaluator.evaluate(written)
		evaluator.prover.file = using

		return constant
	}

	// A variable that is read before its declaration throws.
	evaluator.doubt()

	return evaluator.unknown(node)
}

// writtenConstant is the literal that a constant of a module holds, or nil.
func (evaluator *packageEvaluator) writtenConstant(symbol *shimast.Symbol) *shimast.Node {
	constant := evaluator.analyzer.withoutAlias(symbol)
	if constant == nil || !isConstant(constant) || len(constant.Declarations()) != singleDeclaration ||
		evaluator.isLocal(constant) {
		return nil
	}

	// TypeScript follows a name from a CommonJS file to one of the values that it can get.
	if constant != symbol && (!isEcmaScriptModule(sourceFileOf(constant.ValueDeclaration())) ||
		evaluator.analyzer.commonModuleBetween(symbol) != nil) {
		return nil
	}

	written := constant.ValueDeclaration().Initializer()
	if written == nil || !isWrittenOut(written) {
		return nil
	}

	return written
}

// isWrittenOut reports whether an expression is a literal, or a number with a sign.
func isWrittenOut(node *shimast.Node) bool {
	node = skipOuter(node)

	switch node.Kind {
	case shimast.KindNumericLiteral, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral,
		shimast.KindTrueKeyword, shimast.KindFalseKeyword:
		return true
	case shimast.KindPrefixUnaryExpression:
		return !isIncrement(node) && isWrittenOut(node.AsPrefixUnaryExpression().Operand)
	default:
		return false
	}
}

func (evaluator *packageEvaluator) conditional(node *shimast.Node) packageValue {
	expression := node.AsConditionalExpression()

	return evaluator.branches(node, evaluator.condition(expression.Condition),
		func() packageValue { return evaluator.evaluate(expression.WhenTrue) },
		func() packageValue { return evaluator.evaluate(expression.WhenFalse) })
}

// condition is what an expression is as a condition.
func (evaluator *packageEvaluator) condition(node *shimast.Node) smt.Term {
	return evaluator.truth(node, evaluator.evaluate(node))
}

func (evaluator *packageEvaluator) binary(node *shimast.Node) packageValue {
	expression := node.AsBinaryExpression()
	operator := expression.OperatorToken.Kind

	switch {
	case operator == shimast.KindCommaToken:
		evaluator.evaluate(expression.Left)

		return evaluator.evaluate(expression.Right)
	case isAssignmentOperator(operator):
		return evaluator.assignment(node)
	case givesEither(operator):
		return evaluator.either(node, operator, evaluator.evaluate(expression.Left))
	default:
	}

	left, right := evaluator.evaluate(expression.Left), evaluator.evaluate(expression.Right)

	if operation, found := arithmeticOperators()[operator]; found {
		return evaluator.arithmetic(node, operation, left, right)
	}

	if relation, found := relationOperators()[operator]; found {
		return evaluator.relation(node, relation, left, right)
	}

	return evaluator.equality(node, operator, left, right)
}

// either follows &&, || and ??, and the assignments with them. The right side runs only
// when the left one asks for it.
func (evaluator *packageEvaluator) either(node *shimast.Node, operator shimast.Kind, left packageValue) packageValue {
	expression := node.AsBinaryExpression()
	keepsLeft := evaluator.keepsLeft(node, operator, left)

	return evaluator.branches(node, keepsLeft,
		func() packageValue { return left },
		func() packageValue { return evaluator.evaluate(expression.Right) })
}

// keepsLeft is the condition under which a logical operator gives its left side.
func (evaluator *packageEvaluator) keepsLeft(
	node *shimast.Node, operator shimast.Kind, left packageValue,
) smt.Term {
	switch operator {
	case shimast.KindAmpersandAmpersandToken, shimast.KindAmpersandAmpersandEqualsToken:
		return negatedCondition(evaluator.truth(node, left))
	case shimast.KindBarBarToken, shimast.KindBarBarEqualsToken:
		return evaluator.truth(node, left)
	default:
		return negatedCondition(evaluator.isNullish(node, left))
	}
}

// negatedCondition is the negation of a condition, which stays a constant when the condition is one.
func negatedCondition(condition smt.Term) smt.Term {
	switch condition.Text {
	case settings.TrueText:
		return smt.BooleanLiteral(false)
	case settings.FalseText:
		return smt.BooleanLiteral(true)
	default:
		return smt.Not(condition)
	}
}

// isNullish is the condition under which a value is undefined or null.
func (evaluator *packageEvaluator) isNullish(node *shimast.Node, current packageValue) smt.Term {
	switch {
	case current.kind != unknownKind:
		return smt.BooleanLiteral(current.kind == nullKind)
	case current.isUnknown():
		return evaluator.opaque(node, smt.Boolean).term
	default:
		return absentTerm(*current.value)
	}
}

// assignment follows an assignment to a variable. An assignment to a field, an element
// or a pattern is not followed.
func (evaluator *packageEvaluator) assignment(node *shimast.Node) packageValue {
	expression := node.AsBinaryExpression()
	operator := expression.OperatorToken.Kind

	name := skipOuter(expression.Left)
	if name.Kind != shimast.KindIdentifier {
		return evaluator.skip(node)
	}

	var stored packageValue

	switch operation, calculates := compoundOperators()[operator]; {
	case operator == shimast.KindEqualsToken:
		stored = evaluator.evaluate(expression.Right)
	case calculates:
		left := evaluator.evaluate(name)
		stored = evaluator.arithmetic(node, operation, left, evaluator.evaluate(expression.Right))
	default:
		stored = evaluator.either(node, operator, evaluator.evaluate(name))
	}

	evaluator.assign(name, stored)

	return stored
}

// assign gives a variable another value. The assignment can throw, as one to a constant
// does, unless the variable is one of the file that is there already and can change.
func (evaluator *packageEvaluator) assign(name *shimast.Node, stored packageValue) {
	symbol := evaluator.analyzer.checker.GetSymbolAtLocation(name)
	if symbol == nil || !canBeAssigned(symbol, name) {
		evaluator.doubt()
	}

	if symbol == nil || !isConstant(symbol) {
		evaluator.store(name, stored)
	}
}

// canBeAssigned reports whether an assignment to a variable surely succeeds. One to an
// imported name throws, and so does one to a variable of let before its declaration.
func canBeAssigned(symbol *shimast.Symbol, name *shimast.Node) bool {
	return len(symbol.Declarations()) > settings.EmptyLength &&
		!slices.ContainsFunc(symbol.Declarations(), func(declaration *shimast.Node) bool {
			return !keepsAssignedValue(declarationAround(declaration)) ||
				isReadonlyVariable(declarationAround(declaration)) ||
				sourceFileOf(declaration) != sourceFileOf(name) ||
				isBlockScoped(symbol) && enclosingFunction(declaration) == enclosingFunction(name) &&
					name.Pos() < declaration.End()
		})
}

// declarationAround is the variable or the parameter in whose pattern a name stands.
func declarationAround(declaration *shimast.Node) *shimast.Node {
	for declaration.Kind == shimast.KindBindingElement {
		declaration = declaration.Parent.Parent
	}

	return declaration
}

// isReadonlyVariable reports whether an assignment to a variable throws: one of const or of
// using, also in a pattern.
func isReadonlyVariable(declaration *shimast.Node) bool {
	const fixed = shimast.NodeFlagsConst | shimast.NodeFlagsUsing

	return declaration.Kind == shimast.KindVariableDeclaration && declaration.Parent.Flags&fixed != noFlags
}

func keepsAssignedValue(declaration *shimast.Node) bool {
	return declaration.Kind == shimast.KindVariableDeclaration || declaration.Kind == shimast.KindParameter ||
		declaration.Kind == shimast.KindFunctionDeclaration
}

func isBlockScoped(symbol *shimast.Symbol) bool {
	return symbol.Flags()&shimast.SymbolFlagsBlockScopedVariable != noFlags
}

func (evaluator *packageEvaluator) prefix(node *shimast.Node) packageValue {
	unary := node.AsPrefixUnaryExpression()
	if isIncrement(node) {
		return evaluator.increment(node, unary.Operand, unary.Operator).after
	}

	operand := evaluator.evaluate(unary.Operand)
	if unary.Operator == shimast.KindExclamationToken {
		return knownTerm(smt.Not(evaluator.truth(node, operand)))
	}

	if number, found := evaluator.numberOf(node, operand); found {
		result, _ := unaryOperation(unary.Operator, number)

		return knownTerm(result)
	}

	// - and ~ of a bigint give a bigint, and + of one throws.
	evaluator.doubt()

	if unary.Operator == shimast.KindPlusToken {
		return evaluator.opaque(node, smt.Float)
	}

	return evaluator.unknown(node)
}

// incremented is a number before and after ++ or --.
type incremented struct{ before, after packageValue }

// increment follows ++ and -- of a variable.
func (evaluator *packageEvaluator) increment(
	node, changed *shimast.Node, operator shimast.Kind,
) incremented {
	name := skipOuter(changed)
	if name.Kind != shimast.KindIdentifier {
		return incremented{before: evaluator.skip(node), after: evaluator.unknown(node)}
	}

	number, found := evaluator.numberOf(node, evaluator.evaluate(name))
	if !found {
		return incremented{before: evaluator.skip(node), after: evaluator.unknown(node)}
	}

	operation := addition
	if operator == shimast.KindMinusMinusToken {
		operation = settings.Subtraction
	}

	updated := knownTerm(smt.Arithmetic(operation, number, smt.Number(incrementStep)))
	evaluator.assign(name, updated)

	return incremented{before: knownTerm(number), after: updated}
}

// numberOf is the number that a value is converted to (ECMAScript, ToNumber).
func (evaluator *packageEvaluator) numberOf(node *shimast.Node, current packageValue) (smt.Term, bool) {
	switch {
	case current.kind == nullKind:
		return smt.Number(settings.Zero), true
	case isUndefined(*current.value) && current.kind == unknownKind:
		return smt.Number(math.NaN()), true
	case !current.isScalar():
		return smt.Number(math.NaN()), false
	default:
	}

	number := current.term

	switch current.term.Sort {
	case smt.Boolean:
		number = smt.IfThenElse(current.term, smt.Number(settings.NumberOfTrue), smt.Number(settings.Zero))
	case smt.String:
		number = evaluator.numberInText(node, numberObject, current.term)
	default:
	}

	if current.mayBeAbsent() {
		number = smt.IfThenElse(*current.absent, smt.Number(math.NaN()), number)
	}

	return number, true
}

// numberInText is the number that a text is read as. The solver does not know the
// grammar of numbers, so a counterexample counts only for a text whose number is written
// here: of -1, of a text that is no number, and of the empty text, which Number reads as
// 0 and parseFloat as NaN (ECMAScript, StringToNumber and parseFloat).
func (evaluator *packageEvaluator) numberInText(
	node *shimast.Node, reader string, text smt.Term,
) smt.Term {
	ofEmpty := smt.Number(math.NaN())
	if reader == numberObject {
		ofEmpty = smt.Number(settings.Zero)
	}

	return evaluator.prover.approximated(node, reader, []smt.Term{text}, func(result smt.Term) smt.Approximation {
		reads := func(written string, number smt.Term) smt.Term {
			return smt.And(smt.Equal(text, smt.StringLiteral(written)), smt.Equal(result, number))
		}

		return smt.Approximation{Facts: nil, Witness: smt.Or(
			reads("", ofEmpty), reads("-1", smt.Number(settings.NegativeSign)), reads("-", smt.Number(math.NaN())),
		)}
	}).term
}

// arithmetic follows the operators that give a number, and + with a text.
func (evaluator *packageEvaluator) arithmetic(
	node *shimast.Node, operation string, left, right packageValue,
) packageValue {
	if operation == addition && (canBeText(left) || canBeText(right)) {
		return evaluator.sum(node, left, right)
	}

	leftNumber, leftFound := evaluator.numberOf(node, left)
	rightNumber, rightFound := evaluator.numberOf(node, right)

	if leftFound && rightFound {
		return known(evaluator.prover.calculation(node, operation, leftNumber, rightNumber))
	}

	evaluator.doubt()

	// A bigint and a number together throw, and so does every >>> of a bigint.
	if leftFound || rightFound ||
		operation == arithmeticOperators()[shimast.KindGreaterThanGreaterThanGreaterThanToken] {
		return evaluator.opaque(node, smt.Float)
	}

	return evaluator.unknown(node)
}

// canBeText reports whether + can join a value as a text.
func canBeText(current packageValue) bool {
	return current.kind == objectKind || current.isUnknown() || current.isScalar() && current.term.Sort == smt.String
}

// sum follows + where a side can be a text. It joins two texts as soon as one side is a
// text for sure.
func (evaluator *packageEvaluator) sum(node *shimast.Node, left, right packageValue) packageValue {
	isText := func(current packageValue) bool { return current.isPresent() && current.term.Sort == smt.String }
	if !isText(left) && !isText(right) {
		evaluator.doubt()

		return evaluator.unknown(node)
	}

	leftText, leftFound := evaluator.textOf(node, left)
	rightText, rightFound := evaluator.textOf(node, right)

	if leftFound && rightFound {
		return knownTerm(smt.Concatenate(leftText, rightText))
	}

	evaluator.doubt()

	return evaluator.opaque(node, smt.String)
}

// textOf is the text that a value is converted to (ECMAScript, ToString).
func (evaluator *packageEvaluator) textOf(node *shimast.Node, current packageValue) (smt.Term, bool) {
	if current.kind == nullKind {
		return smt.StringLiteral("null"), true
	}

	return evaluator.prover.textOf(node, *current.value)
}

// relation follows <, <=, > and >=, which compare two texts as texts and everything else
// as numbers.
func (evaluator *packageEvaluator) relation(
	node *shimast.Node, relation string, left, right packageValue,
) packageValue {
	if left.isScalar() && right.isScalar() && left.term.Sort == smt.String && right.term.Sort == smt.String {
		return evaluator.opaque(node, smt.Boolean)
	}

	leftNumber, leftFound := evaluator.numberOf(node, left)
	rightNumber, rightFound := evaluator.numberOf(node, right)

	if !leftFound || !rightFound {
		evaluator.doubt()

		return evaluator.opaque(node, smt.Boolean)
	}

	return knownTerm(smt.Compare(relation, leftNumber, rightNumber))
}

// equality follows ===, !==, == and !=. Every other operator that is left, in and
// instanceof, gives a boolean or throws.
func (evaluator *packageEvaluator) equality(
	node *shimast.Node, operator shimast.Kind, left, right packageValue,
) packageValue {
	var (
		equal smt.Term
		found bool
	)

	switch operator {
	case shimast.KindEqualsEqualsEqualsToken, shimast.KindExclamationEqualsEqualsToken:
		equal, found = strictlyEqual(left, right)
	case shimast.KindEqualsEqualsToken, shimast.KindExclamationEqualsToken:
		equal, found = evaluator.looselyEqual(node, left, right)
		if !found {
			evaluator.doubt()
		}
	default:
		evaluator.doubt()
	}

	switch {
	case !found:
		return evaluator.opaque(node, smt.Boolean)
	case operator == shimast.KindExclamationEqualsEqualsToken || operator == shimast.KindExclamationEqualsToken:
		return knownTerm(smt.Not(equal))
	default:
		return knownTerm(equal)
	}
}

// strictlyEqual is ===, or false when it is not known (ECMAScript, IsStrictlyEqual).
func strictlyEqual(left, right packageValue) (smt.Term, bool) {
	switch {
	case left.isUnknown() || right.isUnknown() || left.kind == objectKind && right.kind == objectKind:
		return smt.BooleanLiteral(false), false
	case left.kind != unknownKind || right.kind != unknownKind:
		return smt.BooleanLiteral(left.kind == right.kind), true
	case isUndefined(*left.value):
		return absentTerm(*right.value), true
	case isUndefined(*right.value):
		return absentTerm(*left.value), true
	default:
		return strictEqualValues(*left.value, *right.value), true
	}
}

// isNothing reports whether a value is null or undefined for sure.
func isNothing(current packageValue) bool {
	return current.kind == nullKind || current.kind == unknownKind && isUndefined(*current.value)
}

// looselyEqual is ==, or false when it is not known: undefined and null equal each other
// and nothing else, and values of two sorts are compared as numbers (ECMAScript,
// IsLooselyEqual).
func (evaluator *packageEvaluator) looselyEqual(
	node *shimast.Node, left, right packageValue,
) (smt.Term, bool) {
	switch {
	case isNothing(left):
		return evaluator.isNullish(node, right), true
	case isNothing(right):
		return evaluator.isNullish(node, left), true
	case left.isUnknown() || right.isUnknown() || left.kind != unknownKind || right.kind != unknownKind:
		return smt.BooleanLiteral(false), false
	case left.term.Sort == right.term.Sort:
		return strictEqualValues(*left.value, *right.value), true
	default:
		return evaluator.equalNumbers(node, left, right), true
	}
}

// equalNumbers is == of values of two sorts: undefined equals only undefined, and
// everything else is compared as numbers.
func (evaluator *packageEvaluator) equalNumbers(node *shimast.Node, left, right packageValue) smt.Term {
	leftNumber, _ := evaluator.numberOf(node, knownTerm(left.term))
	rightNumber, _ := evaluator.numberOf(node, knownTerm(right.term))
	leftAbsent, rightAbsent := absentTerm(*left.value), absentTerm(*right.value)

	return smt.Or(
		smt.And(leftAbsent, rightAbsent),
		smt.And(smt.Not(leftAbsent), smt.Not(rightAbsent), smt.Compare("===", leftNumber, rightNumber)),
	)
}

// typeOf follows typeof. It never throws for a global value, also when nobody declares it.
func (evaluator *packageEvaluator) typeOf(node *shimast.Node) packageValue {
	asked := skipOuter(node.Expression())
	if asked.Kind == shimast.KindIdentifier && evaluator.analyzer.isUseOfGlobal(asked) &&
		!evaluator.prover.isUndefinedIdentifier(asked) {
		return evaluator.opaque(node, smt.String)
	}

	operand := evaluator.evaluate(node.Expression())

	switch {
	case operand.kind == nullKind:
		return knownTerm(smt.StringLiteral("object"))
	case operand.kind == unknownKind && isUndefined(*operand.value):
		return knownTerm(smt.StringLiteral(undefinedText))
	case !operand.isScalar():
		return evaluator.opaque(node, smt.String)
	default:
	}

	names := map[smt.Sort]string{
		smt.Float: settings.NumberName, smt.String: settings.StringName, smt.Boolean: primitiveBoolean,
	}

	name := smt.StringLiteral(names[operand.term.Sort])
	if operand.mayBeAbsent() {
		name = smt.IfThenElse(*operand.absent, smt.StringLiteral(undefinedText), name)
	}

	return knownTerm(name)
}

func (evaluator *packageEvaluator) template(node *shimast.Node) packageValue {
	expression := node.AsTemplateExpression()
	joined, isKnown := smt.StringLiteral(expression.Head.Text()), true

	for _, span := range expression.TemplateSpans.Nodes {
		part, found := evaluator.textOf(span, evaluator.evaluate(span.Expression()))
		if !found {
			evaluator.doubt()

			isKnown = false

			continue
		}

		joined = smt.Concatenate(
			smt.Concatenate(joined, part), smt.StringLiteral(span.AsTemplateSpan().Literal.Text()))
	}

	if !isKnown {
		return evaluator.opaque(node, smt.String)
	}

	return knownTerm(joined)
}

// property follows the length of a text. Every other property can run a getter. The length of
// a text that can be undefined is that of the text, because undefined throws.
func (evaluator *packageEvaluator) property(node *shimast.Node) packageValue {
	access := node.AsPropertyAccessExpression()
	if access.QuestionDotToken != nil || access.Name().Text() != lengthProperty {
		return evaluator.skip(node)
	}

	owner := evaluator.evaluate(access.Expression)
	if owner.mayBeAbsent() || !owner.isScalar() || owner.term.Sort != smt.String {
		evaluator.doubt()
	}

	if !owner.isScalar() || owner.term.Sort != smt.String {
		return evaluator.unknown(node)
	}

	return knownTerm(evaluator.prover.lengthOfText(owner.term, nodeText(evaluator.prover.file, node)))
}

// arguments follows the arguments of a call without a spread.
func (evaluator *packageEvaluator) arguments(node *shimast.Node) []packageValue {
	given := make([]packageValue, settings.EmptyLength, len(node.Arguments()))
	for _, argument := range node.Arguments() {
		given = append(given, evaluator.evaluate(argument))
	}

	return given
}
