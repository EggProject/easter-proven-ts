package analyze

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// outerAssertion returns the outermost type assertion (value as Type,
// <Type> value, not as const) among the parentheses, non-null assertions and
// satisfies expressions around a value, or nil.
func outerAssertion(node *shimast.Node) *shimast.Node {
	for {
		switch {
		case assertedType(node) != nil:
			return node
		case node.Kind == shimast.KindParenthesizedExpression || node.Kind == shimast.KindNonNullExpression ||
			node.Kind == shimast.KindSatisfiesExpression || node.Kind == shimast.KindAsExpression ||
			node.Kind == shimast.KindTypeAssertionExpression:
			node = node.Expression()
		default:
			return nil
		}
	}
}

func skipOuter(node *shimast.Node) *shimast.Node {
	for {
		switch node.Kind {
		case shimast.KindParenthesizedExpression:
			node = node.AsParenthesizedExpression().Expression
		case shimast.KindAsExpression,
			shimast.KindSatisfiesExpression,
			shimast.KindNonNullExpression,
			shimast.KindTypeAssertionExpression:
			// Type assertions do not change the value. They get no special
			// handling: the value is proven or checked like any other.
			node = node.Expression()
		default:
			return node
		}
	}
}

// condition evaluates a branch condition. A number is true unless it is zero or NaN,
// and a text unless it is empty
// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-toboolean).
func (prover *prover) condition(node *shimast.Node) smt.Term {
	result := prover.value(node)

	if (result.object != nil || result.array != nil) && !prover.analyzer.canBePrimitive(node) {
		// An object or array is truthy; undefined is not.
		return smt.Not(absentTerm(result))
	}

	if result.isScalar() {
		if isTrue, isKnown := truthOfScalar(result.term); isKnown {
			return smt.And(smt.Not(absentTerm(result)), isTrue)
		}
	}

	return prover.opaqueValue(smt.Boolean, "truthiness of "+nodeText(prover.file, node)).term
}

// truthOfScalar is whether a present value counts as true in a condition. False means that its
// sort does not say it.
func truthOfScalar(value smt.Term) (smt.Term, bool) {
	switch value.Sort {
	case smt.Boolean:
		return value, true
	case smt.Float:
		nothing := smt.Number(settings.Zero)

		return smt.Or(
			smt.Compare(settings.LessThan, value, nothing),
			smt.Compare(settings.GreaterThan, value, nothing),
		), true
	case smt.String:
		return smt.IsNotEmpty(value), true
	default:
		return value, false
	}
}

// canBePrimitive reports whether a text or another primitive value fits the type of an
// expression that says an object, as "" fits { readonly length: number }, and no check of the
// function at its entry has refused it.
func (analyzer *Analyzer) canBePrimitive(expression *shimast.Node) bool {
	checker := analyzer.checker

	if symbol := analyzer.namedVariable(expression); symbol != nil && symbol.ValueDeclaration() != nil &&
		symbol.ValueDeclaration().Kind == shimast.KindParameter && !analyzer.isGivenAgain(symbol) {
		return false
	}

	primitives := []*shimchecker.Type{
		checker.GetStringType(), checker.GetNumberType(), checker.GetBooleanType(), checker.GetBigIntType(),
	}

	members := unionMembers(checker.GetTypeAtLocation(expression))

	return slices.ContainsFunc(members, func(member *shimchecker.Type) bool {
		return member.Flags()&shimchecker.TypeFlagsObject != noFlags &&
			slices.ContainsFunc(primitives, func(primitive *shimchecker.Type) bool {
				return checker.IsTypeAssignableTo(primitive, member)
			})
	})
}

// asserted is the value of an expression that an assertion gives another type.
func (prover *prover) asserted(node, assertion *shimast.Node) value {
	result := prover.value(assertion.Expression())
	prover.obligateAsserted(assertion, result)
	prover.obligateHeldAssertion(assertion, result)
	prover.exposeTo(prover.analyzer.shapeOf(assertedType(assertion)), result)

	// A class that extends this one can ask for more than its own conditions.
	if prover.analyzer.thisIn(assertedType(assertion)) != nil &&
		skipOuter(assertion.Expression()).Kind != shimast.KindThisKeyword {
		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	return result
}

// value evaluates an expression: its obligations are recorded, its effects on
// local bindings are applied, and its value is returned.
func (prover *prover) value(node *shimast.Node) value {
	if evaluated, found := prover.targets[node]; found {
		return evaluated
	}

	if assertion := outerAssertion(node); assertion != nil {
		return prover.asserted(node, assertion)
	}

	node = skipOuter(node)
	if evaluate, found := prover.expressions[node.Kind]; found {
		return prover.evaluated(node, evaluate)
	}

	return prover.unmodelledValue(node)
}

func (prover *prover) evaluated(node *shimast.Node, evaluate func(node *shimast.Node) value) value {
	var result value
	if isWholeChain(node) {
		result = prover.chain(node, evaluate)
	} else {
		result = evaluate(node)
	}

	prover.implicitRun(node)

	if !result.isKnown() || result.source == nil && prover.isGivenByCall(node, result) {
		result.source = node
	}

	return result
}

// isGivenByCall reports whether a value is an object that a call gives, or a part of
// one. The declared type of the result does not show which object it is: the function
// can give back what it got, or a part of it.
func (prover *prover) isGivenByCall(node *shimast.Node, result value) bool {
	if result.object == nil && result.array == nil {
		return false
	}

	switch read := containerRead(node); read.Kind {
	case shimast.KindCallExpression, shimast.KindTaggedTemplateExpression:
		return true
	case shimast.KindIdentifier:
		return read != node && prover.state.at(prover.symbolOf(read)).source != nil
	default:
		return false
	}
}

// unmodelledValue is the value of an expression that the prover knows nothing
// about.
func (prover *prover) unmodelledValue(node *shimast.Node) value {
	prover.walk(node)
	prover.implicitRun(node)

	if node.Kind != shimast.KindThisKeyword {
		prover.nextEpoch()

		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	prover.nextOwnEpoch()

	this := prover.opaqueOf(node, nodeText(prover.file, node))
	this.source = node

	return this
}

// expressionEvaluators evaluates each expression the prover models.
// Functions and classes are analysed as functions of their own.
func (prover *prover) expressionEvaluators() map[shimast.Kind]func(node *shimast.Node) value {
	literal := func(node *shimast.Node) value { return scalarValue(smt.StringLiteral(node.Text())) }
	ownFunction := func(*shimast.Node) value { return unknownValue() }

	return map[shimast.Kind]func(node *shimast.Node) value{
		shimast.KindNumericLiteral:                prover.numericLiteral,
		shimast.KindStringLiteral:                 literal,
		shimast.KindNoSubstitutionTemplateLiteral: literal,
		// Nothing is known of null but its source, which obligateParts asks for.
		shimast.KindNullKeyword: func(*shimast.Node) value { return unknownValue() },
		shimast.KindTrueKeyword: func(*shimast.Node) value {
			return scalarValue(smt.BooleanLiteral(true))
		},
		shimast.KindFalseKeyword: func(*shimast.Node) value {
			return scalarValue(smt.BooleanLiteral(false))
		},
		shimast.KindIdentifier:               prover.read,
		shimast.KindPrefixUnaryExpression:    prover.prefixUnary,
		shimast.KindPostfixUnaryExpression:   prover.postfixUnary,
		shimast.KindBinaryExpression:         prover.binary,
		shimast.KindConditionalExpression:    prover.conditional,
		shimast.KindPropertyAccessExpression: prover.propertyAccess,
		shimast.KindElementAccessExpression:  prover.elementAccess,
		shimast.KindCallExpression:           prover.call,
		shimast.KindNewExpression:            prover.call,
		shimast.KindArrayLiteralExpression:   prover.arrayLiteral,
		shimast.KindObjectLiteralExpression:  prover.objectLiteral,
		shimast.KindDeleteExpression:         prover.deleteExpression,
		shimast.KindAwaitExpression:          prover.awaitExpression,
		shimast.KindYieldExpression:          prover.yieldExpression,
		shimast.KindTemplateExpression:       prover.template,
		shimast.KindTaggedTemplateExpression: prover.taggedTemplate,
		shimast.KindVoidExpression:           prover.voidExpression,
		shimast.KindTypeOfExpression:         prover.typeOfExpression,
		shimast.KindArrowFunction:            ownFunction,
		shimast.KindFunctionExpression:       ownFunction,
		shimast.KindClassExpression: func(node *shimast.Node) value {
			prover.evaluatedClass(node)

			return unknownValue()
		},
	}
}

// voidExpression evaluates void operand: the operand runs, and the result is undefined
// (https://tc39.es/ecma262/#sec-void-operator).
func (prover *prover) voidExpression(node *shimast.Node) value {
	prover.value(node.Expression())

	return absentValue()
}

// typeOfExpression evaluates typeof operand: the operand runs, and to ask for its type runs no
// code (https://tc39.es/ecma262/#sec-typeof-operator).
func (prover *prover) typeOfExpression(node *shimast.Node) value {
	prover.value(node.Expression())

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

// deleteExpression evaluates delete object.name: the object changes without a
// proof, so its facts are unknown from now on.
func (prover *prover) deleteExpression(node *shimast.Node) value {
	operand := skipOuter(node.Expression())
	if operand.Kind == shimast.KindPropertyAccessExpression || operand.Kind == shimast.KindElementAccessExpression {
		object := prover.value(operand.Expression())

		if operand.Kind == shimast.KindElementAccessExpression {
			key := operand.AsElementAccessExpression().ArgumentExpression
			prover.value(key)
			prover.runsImplicitly(key, implicitRun{act: converts, value: key})
		}

		prover.exposeValue(object)
	} else {
		prover.value(operand)
	}

	prover.nextEpoch()

	return prover.opaqueOf(node, nodeText(prover.file, node))
}

func (prover *prover) numericLiteral(node *shimast.Node) value {
	number, parseError := parseNumericLiteral(node.Text())
	if parseError != nil {
		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	return scalarValue(smt.Number(number))
}

// postfixUnary evaluates value++ and value--, whose result is the number the old
// value converts to, NaN for undefined (ECMAScript, Postfix Increment Operator).
func (prover *prover) postfixUnary(node *shimast.Node) value {
	unary := node.AsPostfixUnaryExpression()
	defer prover.forgetTarget(prover.evaluateTarget(unary.Operand))

	old := prover.value(unary.Operand)
	prover.increment(unary.Operand, unary.Operator, old)

	if !old.isScalar() || old.term.Sort != smt.Float {
		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	return scalarValue(operandOf(old))
}

// walk evaluates every child expression of a construct the prover does not
// model, so that the obligations and assignments inside it are not missed.
func (prover *prover) walk(node *shimast.Node) {
	node.ForEachChild(func(child *shimast.Node) bool {
		if !shimast.IsFunctionLike(child) && child.Kind != shimast.KindClassExpression && !isTypeNode(child) {
			prover.value(child)
		}

		return false
	})
}

func (prover *prover) read(identifier *shimast.Node) value {
	return prover.readSymbol(identifier, prover.symbolOf(identifier))
}

// readShorthand reads the variable a shorthand property { name } names.
func (prover *prover) readShorthand(property *shimast.Node) value {
	return prover.readSymbol(property.Name(), prover.analyzer.checker.GetShorthandAssignmentValueSymbol(property))
}

// readSymbol reads the binding symbol an identifier refers to.
func (prover *prover) readSymbol(identifier *shimast.Node, symbol *shimast.Symbol) value {
	prover.followCaptured(symbol)

	name := identifier.Text()
	if prover.volatile[name] {
		return prover.opaqueOf(identifier, name+" (assigned in a nested function)")
	}

	if current, found := prover.state.get(symbol); found && symbol != nil {
		return current
	}

	if global, found := prover.globalNumber(identifier); found {
		return global
	}

	if prover.isUndefinedIdentifier(identifier) {
		return absentValue()
	}

	if constant := prover.analyzer.withoutAlias(symbol); constant != nil && isConstant(constant) {
		return prover.outerConstant(identifier, constant)
	}

	return prover.opaqueOf(identifier, name+" (declared outside this function)")
}

// globalNumber is the value of the global NaN or Infinity of the standard
// library.
func (prover *prover) globalNumber(identifier *shimast.Node) (value, bool) {
	if !prover.analyzer.isGlobalLibrary(identifier) {
		return unknownValue(), false
	}

	globals := map[string]float64{"NaN": math.NaN(), infinityName: math.Inf(settings.PositiveSign)}

	number, found := globals[identifier.Text()]
	if !found {
		return unknownValue(), false
	}

	return scalarValue(smt.Number(number)), true
}

// outerConstant is a constant declared outside the function: the number or the text that the
// program writes for it, or an unanalysed value, the same one at every read.
func (prover *prover) outerConstant(identifier *shimast.Node, symbol *shimast.Symbol) value {
	if cached, found := prover.outerConstants[symbol]; found {
		return cached
	}

	cached, isWritten := prover.analyzer.writtenConstant(identifier)
	if !isWritten || prover.analyzer.readsEarly(identifier, symbol.ValueDeclaration()) {
		cached = prover.trustedValue(identifier, symbol)
	}

	prover.outerConstants[symbol] = cached

	return cached
}

// writtenConstant is the value of a constant for which the program writes a finite number, a
// calculation of such numbers, or a text. The type has to agree: an assertion can hide the value.
func (analyzer *Analyzer) writtenConstant(identifier *shimast.Node) (value, bool) {
	sort, found := analyzer.sortOfType(identifier)
	if !found {
		return unknownValue(), false
	}

	if number, isFinite := analyzer.finiteNumber(identifier); isFinite {
		return scalarValue(smt.Number(number)), sort == smt.Float
	}

	symbol := analyzer.valueSymbol(identifier)
	if symbol == nil || !isNamedConstant(symbol.ValueDeclaration()) {
		return unknownValue(), false
	}

	written := skipOuter(symbol.ValueDeclaration().Initializer())
	if written.Kind != shimast.KindStringLiteral && written.Kind != shimast.KindNoSubstitutionTemplateLiteral {
		return unknownValue(), false
	}

	return scalarValue(smt.StringLiteral(written.Text())), sort == smt.String
}

func isConstant(symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()

	return declaration != nil && declaration.Kind == shimast.KindVariableDeclaration &&
		isConstantDeclaration(declaration)
}

// isConstantDeclaration reports whether a variable declaration is in a const
// declaration list.
func isConstantDeclaration(declaration *shimast.Node) bool {
	return declaration.Parent != nil && declaration.Parent.Flags&shimast.NodeFlagsConst != noFlags
}

func (prover *prover) propertyAccess(node *shimast.Node) value {
	access := node.AsPropertyAccessExpression()

	object := prover.value(access.Expression)
	prover.obligateTakenMethod(node)
	prover.recordChainStart(node, object)
	prover.givenByAccessor(object, node)

	if access.QuestionDotToken != nil || access.Name() == nil {
		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	name := access.Name().Text()

	switch {
	case name == lengthProperty && (object.object == nil || prover.analyzer.hasListClass(access.Expression)):
		return prover.lengthOf(node, access.Expression, object)
	case object.object != nil:
		return prover.readField(object.object, name, node)
	default:
		return prover.opaqueOf(node, nodeText(prover.file, node))
	}
}

// lengthOf is the value of the length of an expression, which a node reads, as in values.length and in
// const { length } = values: known for a text and for an array of the prover, a length for every other
// list, and nothing for anything else.
func (prover *prover) lengthOf(node, expression *shimast.Node, object value) value {
	switch {
	case object.isScalar() && object.term.Sort == smt.String:
		length := prover.lengthOfText(object.term, nodeText(prover.file, node))

		return scalarValue(prover.whenPresent(node, absentTerm(object), length))
	case object.array != nil:
		return scalarValue(prover.snapshotOf(object.array).length)
	case prover.analyzer.isCertainList(expression) || prover.analyzer.isCertainPageLength(node):
		// The elements are not known. The type of the length can be a union such as 0 | 2,
		// which has no sort of its own.
		length := prover.opaqueValue(smt.Float, nodeText(prover.file, node))
		prover.assume([]smt.Term{textLengthFact(length.term)}, nodeText(prover.file, node)+": a length")

		return length
	default:
		return prover.opaqueOf(node, nodeText(prover.file, node))
	}
}

// hasLengthOfList reports whether every value of an expression is a list or a text, so
// that its length is an integer from 0 to 2 ** 53 - 1, whatever the type says further
// (https://tc39.es/ecma262/multipage/abstract-operations.html#sec-lengthofarraylike).
func (analyzer *Analyzer) hasLengthOfList(expression *shimast.Node) bool {
	current := analyzer.checker.GetTypeAtLocation(expression)
	if current == nil {
		return false
	}

	return !slices.ContainsFunc(unionMembers(current), func(member *shimchecker.Type) bool {
		kind := analyzer.collectionOf(member)

		return kind != listCollection && kind != fixedCollection
	})
}

// literalIndex returns the array index a value is when it is a number
// literal (written in place or held by a constant), or false.
func literalIndex(index value) (int, bool) {
	position, found := index.term.NumberLiteral()
	if !found || position != math.Trunc(position) || position < settings.FirstElement || position > longestLength {
		return settings.FirstElement, false
	}

	return int(position), true
}

// lengthProperty is the property every string and array has.
const lengthProperty = "length"

// elementAccess reads values[index] for a literal index, and object["name"].
func (prover *prover) elementAccess(node *shimast.Node) value {
	access := node.AsElementAccessExpression()
	object := prover.value(access.Expression)
	prover.obligateTakenMethod(node)
	prover.recordChainStart(node, object)
	prover.givenByAccessor(object, node)

	index := skipOuter(access.ArgumentExpression)

	if access.QuestionDotToken == nil && object.object != nil && (index.Kind == shimast.KindStringLiteral ||
		index.Kind == shimast.KindNoSubstitutionTemplateLiteral) {
		return prover.readField(object.object, nameText(index), node)
	}

	indexValue := prover.value(access.ArgumentExpression)
	if access.QuestionDotToken != nil || object.array == nil {
		prover.noteLetter(node, object, indexValue)

		return prover.opaqueOf(node, nodeText(prover.file, node)+" (index not proven in bounds)")
	}

	return prover.elementAt(object.array, indexValue, node)
}

// elementAt reads values[index]: at a literal index, at a number, or as an
// unanalysed value for any other index.
func (prover *prover) elementAt(handle *arrayHandle, index value, node *shimast.Node) value {
	if position, found := literalIndex(index); found {
		return prover.indexRead(handle, position, node)
	}

	if index.isScalar() && index.term.Sort == smt.Float {
		return prover.symbolicIndexRead(handle, index, node)
	}

	return prover.opaqueOf(node, nodeText(prover.file, node)+" (index not proven in bounds)")
}

// parseNumericLiteral reads a JavaScript numeric literal exactly as the
// engine does (decimal, exponent, hex, octal, binary, separators).
func parseNumericLiteral(text string) (float64, error) {
	// The bases of the prefixed literals, and the size of the numbers read.
	const octal, integerBits = 8, 64

	digits := strings.ReplaceAll(text, "_", "")

	lower := strings.ToLower(digits)
	for _, prefix := range []struct {
		text string
		base int
	}{{"0x", settings.HexadecimalBase}, {"0o", octal}, {"0b", settings.BinaryBase}} {
		if strings.HasPrefix(lower, prefix.text) {
			parsed, parseError := strconv.ParseUint(digits[len(prefix.text):], prefix.base, integerBits)
			if parseError != nil {
				return settings.NoNumber, fmt.Errorf("numeric literal %q: %w", text, parseError)
			}

			return float64(parsed), nil
		}
	}

	parsed, parseError := strconv.ParseFloat(digits, settings.DoubleBits)
	if parseError != nil {
		return settings.NoNumber, fmt.Errorf("numeric literal %q: %w", text, parseError)
	}

	return parsed, nil
}
