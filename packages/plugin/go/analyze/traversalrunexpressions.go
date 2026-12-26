package analyze

import (
	"math"
	"slices"
	"strings"
	"unicode/utf16"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// expressionEvaluators are the expressions that an execution knows. Every other
// one stops the run, also this, whose object it does not know.
func (run *execution) expressionEvaluators() map[shimast.Kind]func(expression *shimast.Node) (executedValue, bool) {
	constant := func(content executedValue) func(*shimast.Node) (executedValue, bool) {
		return func(*shimast.Node) (executedValue, bool) { return content, true }
	}
	text := func(node *shimast.Node) (executedValue, bool) { return textValue(node.Text()), true }
	function := func(node *shimast.Node) (executedValue, bool) { return functionValue(node, run.scope), true }

	return map[shimast.Kind]func(expression *shimast.Node) (executedValue, bool){
		shimast.KindNumericLiteral:                run.evaluateNumber,
		shimast.KindStringLiteral:                 text,
		shimast.KindNoSubstitutionTemplateLiteral: text,
		shimast.KindTemplateExpression:            run.evaluateTemplate,
		shimast.KindTrueKeyword:                   constant(booleanValue(true)),
		shimast.KindFalseKeyword:                  constant(booleanValue(false)),
		shimast.KindNullKeyword:                   constant(plainValue(nullKind)),
		shimast.KindIdentifier:                    run.evaluateIdentifier,
		shimast.KindArrowFunction:                 function,
		shimast.KindFunctionExpression:            function,
		shimast.KindArrayLiteralExpression:        run.evaluateArray,
		shimast.KindObjectLiteralExpression:       run.evaluateObject,
		shimast.KindPrefixUnaryExpression:         run.evaluatePrefix,
		shimast.KindPostfixUnaryExpression:        run.evaluatePostfix,
		shimast.KindBinaryExpression:              run.evaluateBinary,
		shimast.KindConditionalExpression:         run.evaluateConditional,
		shimast.KindVoidExpression:                run.evaluateVoid,
		shimast.KindPropertyAccessExpression:      run.evaluateProperty,
		shimast.KindElementAccessExpression:       run.evaluateElement,
		shimast.KindCallExpression:                run.evaluateCall,
		shimast.KindNewExpression:                 run.evaluateNew,
		shimast.KindAwaitExpression:               run.evaluateAwait,
		shimast.KindYieldExpression:               run.evaluateYield,
	}
}

func (run *execution) evaluate(expression *shimast.Node) (executedValue, bool) {
	expression = skipOuter(expression)

	evaluate, found := run.expressions[expression.Kind]
	if !found || !run.countStep(singleStep) {
		return run.stop()
	}

	return evaluate(expression)
}

func (run *execution) evaluateNumber(node *shimast.Node) (executedValue, bool) {
	number, parseError := parseNumericLiteral(node.Text())
	if parseError != nil {
		return run.stop()
	}

	return numberValue(number), true
}

func (run *execution) evaluateIdentifier(node *shimast.Node) (executedValue, bool) {
	const (
		notNumber = "NaN"
		unlimited = "Infinity"
	)

	switch name := node.Text(); {
	case name == undefinedText:
		return undefinedValue(), true
	case name == notNumber && run.analyzer.isGlobalLibrary(node):
		return numberValue(math.NaN()), true
	case name == unlimited && run.analyzer.isGlobalLibrary(node):
		return numberValue(math.Inf(settings.PositiveSign)), true
	default:
	}

	variable := run.variable(run.analyzer.namedVariable(node))
	if variable == nil {
		return run.stop()
	}

	return variable.content, true
}

func (run *execution) evaluateTemplate(node *shimast.Node) (executedValue, bool) {
	template := node.AsTemplateExpression()
	isKnown := true

	var text strings.Builder

	text.WriteString(template.Head.Text())

	for _, span := range template.TemplateSpans.Nodes {
		part, known := run.evaluatePrimitive(span.AsTemplateSpan().Expression)
		if !known {
			return part, false
		}

		written, hasText := part.asText()
		isKnown = isKnown && hasText

		text.WriteString(written + span.AsTemplateSpan().Literal.Text())
	}

	if !isKnown {
		return unknownExecuted(), true
	}

	return textValue(text.String()), true
}

// evaluatePrimitive evaluates an operand that becomes a number or a text. An
// object would run its own code for that, and an operation on a bigint can throw,
// so both stop the run.
func (run *execution) evaluatePrimitive(expression *shimast.Node) (executedValue, bool) {
	evaluated, known := run.evaluate(expression)
	if known && !run.isOperand(expression, evaluated) {
		return run.stop()
	}

	return evaluated, known
}

// isOperand reports whether an operator can take a value without an error.
func (run *execution) isOperand(expression *shimast.Node, evaluated executedValue) bool {
	if evaluated.kind != unknownKind {
		return evaluated.kind != objectKind
	}

	return isOperandType(run.analyzer.checker.GetTypeAtLocation(expression))
}

func isOperandType(current *shimchecker.Type) bool {
	const operandFlags = shimchecker.TypeFlagsNumberLike | shimchecker.TypeFlagsStringLike |
		shimchecker.TypeFlagsBooleanLike

	if current == nil {
		return false
	}

	if current.Flags()&shimchecker.TypeFlagsUnion != noFlags {
		return !slices.ContainsFunc(
			current.Types(),
			func(member *shimchecker.Type) bool { return !isOperandType(member) },
		)
	}

	return current.Flags()&operandFlags != noFlags
}

func (run *execution) evaluateArray(node *shimast.Node) (executedValue, bool) {
	elements, known := run.evaluateAll(node.AsArrayLiteralExpression().Elements.Nodes)
	if !known {
		return unknownExecuted(), false
	}

	return listValue(elements), true
}

// evaluateAll evaluates the elements of an array literal or the arguments of a
// call, with every element of a spread.
func (run *execution) evaluateAll(expressions []*shimast.Node) ([]executedValue, bool) {
	evaluated := make([]executedValue, settings.EmptyLength, len(expressions))

	for _, expression := range expressions {
		extended, known := run.extend(evaluated, expression)
		if !known {
			return nil, false
		}

		evaluated = extended
	}

	return evaluated, true
}

// extend adds the value of an expression to a list, or every element of a spread.
func (run *execution) extend(values []executedValue, expression *shimast.Node) ([]executedValue, bool) {
	if expression.Kind != shimast.KindSpreadElement {
		element, known := run.evaluate(expression)

		return append(values, element), known
	}

	iterable, known := run.evaluate(expression.Expression())
	if !known {
		return nil, false
	}

	last := run.each(expression, iterable, func(element executedValue) completion {
		values = append(values, element)

		return normalCompletion()
	})
	if last.kind != endsNormally {
		run.pending = last

		return nil, false
	}

	return values, true
}

// iteratorField is the name of the field for Symbol.iterator. No text of a
// program is the same, because it begins with a character of its own.
const iteratorField = "\x00Symbol.iterator"

func (run *execution) evaluateObject(node *shimast.Node) (executedValue, bool) {
	object := newObject(plainForm)

	for _, property := range node.AsObjectLiteralExpression().Properties.Nodes {
		// The name __proto__ sets the object that others are looked up in.
		name, isName := run.fieldName(property.Name())
		if !isName || name == "__proto__" {
			return run.stop()
		}

		content, known := run.evaluateField(property)
		if !known {
			return content, false
		}

		object.write(name, content)
	}

	return valueOfObject(object), true
}

func (run *execution) evaluateField(property *shimast.Node) (executedValue, bool) {
	switch property.Kind {
	case shimast.KindPropertyAssignment:
		return run.evaluate(property.Initializer())
	case shimast.KindMethodDeclaration:
		return functionValue(property, run.scope), true
	case shimast.KindShorthandPropertyAssignment:
		symbol := run.analyzer.checker.GetShorthandAssignmentValueSymbol(property)
		if symbol == nil {
			return run.stop()
		}

		variable := run.variable(run.analyzer.checker.SkipAlias(symbol))
		if variable == nil {
			return run.stop()
		}

		return variable.content, true
	default:
		return run.stop()
	}
}

func (run *execution) fieldName(name *shimast.Node) (string, bool) {
	switch {
	case name == nil:
		return "", false
	case name.Kind == shimast.KindIdentifier || name.Kind == shimast.KindStringLiteral:
		return name.Text(), true
	case name.Kind == shimast.KindComputedPropertyName && run.analyzer.isIteratorName(name.Expression()):
		return iteratorField, true
	default:
		return "", false
	}
}

func (run *execution) evaluateVoid(node *shimast.Node) (executedValue, bool) {
	if evaluated, known := run.evaluate(node.Expression()); !known {
		return evaluated, false
	}

	return undefinedValue(), true
}

func (run *execution) evaluateConditional(node *shimast.Node) (executedValue, bool) {
	choice := node.AsConditionalExpression()

	condition := run.condition(choice.Condition)

	switch {
	case !condition.isKnown:
		return unknownExecuted(), false
	case condition.isTrue:
		return run.evaluate(choice.WhenTrue)
	default:
		return run.evaluate(choice.WhenFalse)
	}
}

func (run *execution) evaluatePrefix(node *shimast.Node) (executedValue, bool) {
	expression := node.AsPrefixUnaryExpression()

	switch expression.Operator {
	case shimast.KindPlusPlusToken, shimast.KindMinusMinusToken:
		stepped, known := run.step(expression.Operand, expression.Operator)

		return stepped.changed, known
	case shimast.KindExclamationToken:
		return run.evaluateNot(expression.Operand)
	default:
		return run.evaluateSign(expression)
	}
}

func (run *execution) evaluateNot(operand *shimast.Node) (executedValue, bool) {
	evaluated, known := run.evaluate(operand)
	if !known {
		return evaluated, false
	}

	truth := evaluated.truth()
	if !truth.isKnown {
		return unknownExecuted(), true
	}

	return booleanValue(!truth.isTrue), true
}

// evaluateSign is the operator + or -. The result of any other one is not known.
func (run *execution) evaluateSign(expression *shimast.PrefixUnaryExpression) (executedValue, bool) {
	evaluated, known := run.evaluatePrimitive(expression.Operand)

	switch {
	case !known:
		return evaluated, false
	case evaluated.kind == numberKind && expression.Operator == shimast.KindMinusToken:
		return numberValue(-evaluated.number), true
	case evaluated.kind == numberKind && expression.Operator == shimast.KindPlusToken:
		return evaluated, true
	default:
		return unknownExecuted(), true
	}
}

func (run *execution) evaluatePostfix(node *shimast.Node) (executedValue, bool) {
	expression := node.AsPostfixUnaryExpression()
	stepped, known := run.step(expression.Operand, expression.Operator)

	return stepped.before, known
}

// steppedValue is what a place holds before and after ++ or --.
type steppedValue struct {
	before, changed executedValue
}

// step adds 1 to a variable or a field, or takes 1 away.
func (run *execution) step(target *shimast.Node, operator shimast.Kind) (steppedValue, bool) {
	place, known := run.placeOf(target)
	if !known {
		return steppedValue{before: unknownExecuted(), changed: unknownExecuted()}, false
	}

	before := place.read()
	if !run.isOperand(target, before) {
		_, known = run.stop()

		return steppedValue{before: before, changed: before}, known
	}

	changed := unknownExecuted()
	if before.kind == numberKind {
		changed = numberValue(before.number + amountOfStep(operator))
	}

	place.write(changed)

	return steppedValue{before: before, changed: changed}, true
}

// amountOfStep is what ++ or -- adds.
func amountOfStep(operator shimast.Kind) float64 {
	const (
		oneMore = 1.0
		oneLess = -1.0
	)

	if operator == shimast.KindMinusMinusToken {
		return oneLess
	}

	return oneMore
}

// executedPlace is a variable, a field or an element that an assignment writes.
type executedPlace struct {
	read  func() executedValue
	write func(content executedValue)
}

// placeOf finds the place that an expression names, once and before the assigned
// value is evaluated, as JavaScript does.
func (run *execution) placeOf(target *shimast.Node) (executedPlace, bool) {
	target = skipOuter(target)

	switch target.Kind {
	case shimast.KindIdentifier:
		return run.variablePlace(target)
	case shimast.KindPropertyAccessExpression:
		return run.fieldPlace(target)
	case shimast.KindElementAccessExpression:
		return run.elementPlace(target)
	default:
		return run.nowhere()
	}
}

// nowhere stops the run at a place that it does not know.
func (run *execution) nowhere() (executedPlace, bool) {
	run.pending = undecided()

	return executedPlace{read: nil, write: nil}, false
}

func (run *execution) variablePlace(name *shimast.Node) (executedPlace, bool) {
	variable := run.variable(run.analyzer.namedVariable(name))
	if variable == nil {
		return run.nowhere()
	}

	return executedPlace{
		read:  func() executedValue { return variable.content },
		write: func(content executedValue) { variable.content = content },
	}, true
}

// fieldPlace is a field that an object has.
func (run *execution) fieldPlace(target *shimast.Node) (executedPlace, bool) {
	object, known := run.evaluate(target.Expression())
	if !known {
		return executedPlace{read: nil, write: nil}, false
	}

	name := target.Name().Text()

	current, found := object.fieldOf(name)
	if !found {
		return run.nowhere()
	}

	return executedPlace{
		read:  func() executedValue { return current },
		write: func(content executedValue) { object.object.write(name, content) },
	}, true
}

// fieldOf is a field that an object has.
func (current *executedValue) fieldOf(name string) (executedValue, bool) {
	if !current.is(plainForm) {
		return unknownExecuted(), false
	}

	content, found := current.object.fields[name]

	return content, found
}

// elementPlace is an element of an array, or the place directly behind the last.
func (run *execution) elementPlace(target *shimast.Node) (executedPlace, bool) {
	nowhere := executedPlace{read: nil, write: nil}

	list, known := run.evaluate(target.Expression())
	if !known {
		return nowhere, false
	}

	index, known := run.evaluate(target.AsElementAccessExpression().ArgumentExpression)
	if !known {
		return nowhere, false
	}

	if !list.is(listForm) || !index.isIndex() || index.number > float64(len(list.object.elements)) {
		return run.nowhere()
	}

	position := int(index.number)

	return executedPlace{
		read: func() executedValue { return valueAt(list.object.elements, position) },
		write: func(content executedValue) {
			if position < len(list.object.elements) {
				list.object.elements[position] = content
			} else {
				list.object.elements = append(list.object.elements, content)
			}
		},
	}, true
}

// isIndex reports whether a value is a number that can name an element.
func (current *executedValue) isIndex() bool {
	return current.kind == numberKind && current.number == math.Trunc(current.number) && current.number >= settings.Zero
}

// valueAt is an element of a list, or undefined behind the last one.
func valueAt(values []executedValue, position int) executedValue {
	if position >= len(values) {
		return undefinedValue()
	}

	return values[position]
}

// assignElements takes an array apart into places, such as [left, right] =
// [right, left].
func (run *execution) assignElements(pattern *shimast.Node, content executedValue) bool {
	if !content.is(listForm) {
		run.pending = undecided()

		return false
	}

	for position, target := range pattern.AsArrayLiteralExpression().Elements.Nodes {
		if target.Kind == shimast.KindOmittedExpression {
			continue
		}

		place, known := run.placeOf(target)
		if !known {
			return false
		}

		place.write(valueAt(content.object.elements, position))
	}

	return true
}

func (run *execution) evaluateProperty(node *shimast.Node) (executedValue, bool) {
	object, known := run.evaluate(node.Expression())
	if !known {
		return object, false
	}

	if object.kind == unknownKind {
		return run.readUnknown(node)
	}

	name := node.Name().Text()

	if size, hasSize := object.sizeOf(name); hasSize {
		return numberValue(float64(size)), true
	}

	if content, found := object.fieldOf(name); found {
		return content, true
	}

	// A field that the object does not have can be one of its prototype.
	if object.is(plainForm) && !run.analyzer.isGlobalLibrary(node.Name()) {
		return undefinedValue(), true
	}

	return run.stop()
}

// sizeOf is the length of a text or an array, or the size of a Set or a Map.
func (current *executedValue) sizeOf(name string) (int, bool) {
	const (
		lengthName = "length"
		sizeName   = "size"
	)

	switch {
	case current.kind == textKind && name == lengthName:
		return len(utf16.Encode([]rune(current.text))), true
	case current.is(listForm) && name == lengthName:
		return len(current.object.elements), true
	case (current.is(setForm) || current.is(mapForm)) && name == sizeName:
		return len(current.object.live()), true
	default:
		return settings.Zero, false
	}
}

// readUnknown reads a field of a value that is not known. A getter can stand
// behind it: one that is declared stops the run, and what another one could change
// is forgotten. Where an error of it would lead to other code, the run stops.
func (run *execution) readUnknown(access *shimast.Node) (executedValue, bool) {
	if run.analyzer.isPrimitive(access.Expression()) {
		return unknownExecuted(), true
	}

	if run.guarded > settings.Zero || run.analyzer.runsAccessor(access) || !run.forgetOuter() {
		return run.stop()
	}

	return unknownExecuted(), true
}

func (run *execution) evaluateElement(node *shimast.Node) (executedValue, bool) {
	list, known := run.evaluate(node.Expression())
	if !known {
		return list, false
	}

	index, known := run.evaluate(node.AsElementAccessExpression().ArgumentExpression)
	if !known {
		return index, false
	}

	switch {
	case !list.is(listForm) || index.kind != numberKind:
		return run.stop()
	case !index.isIndex() || index.number >= float64(len(list.object.elements)):
		return undefinedValue(), true
	default:
		return list.object.elements[int(index.number)], true
	}
}

// evaluateAwait waits for a promise that is settled with the microtasks. Other
// code can run in between, so what it can change is forgotten.
func (run *execution) evaluateAwait(node *shimast.Node) (executedValue, bool) {
	awaited := skipOuter(node.Expression())
	if !run.analyzer.callsRunForever(awaited) && !run.analyzer.endsWithMicrotasks(awaited, nil) {
		return run.stop()
	}

	settled, known := run.evaluateAwaited(node.Expression())
	if !known {
		return settled, false
	}

	return run.settle(settled)
}

// settle is what an await gives for a promise that is settled.
func (run *execution) settle(settled executedValue) (executedValue, bool) {
	if !run.forgetOuter() {
		return run.stop()
	}

	if !settled.is(promiseForm) {
		return settled, true
	}

	if settled.object.finished {
		run.pending = completion{target: nil, value: *settled.object.viewed, kind: endsWithThrow}

		return unknownExecuted(), false
	}

	return *settled.object.viewed, true
}
