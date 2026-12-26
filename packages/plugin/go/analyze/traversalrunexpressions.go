package analyze

import (
	"math"
	"unicode/utf16"

	shimast "github.com/microsoft/typescript-go/shim/ast"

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
	if !found || !run.countStep(1) {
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
		return numberValue(math.Inf(1)), true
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
	text, isKnown := template.Head.Text(), true

	for _, span := range template.TemplateSpans.Nodes {
		part, known := run.evaluatePrimitive(span.AsTemplateSpan().Expression)
		if !known {
			return part, false
		}

		written, hasText := part.asText()
		isKnown = isKnown && hasText
		text += written + span.AsTemplateSpan().Literal.Text()
	}

	if !isKnown {
		return unknownExecuted(), true
	}

	return textValue(text), true
}

// evaluatePrimitive evaluates an operand that becomes a number or a text. An
// object would run its own code for that, so it stops the run.
func (run *execution) evaluatePrimitive(expression *shimast.Node) (executedValue, bool) {
	evaluated, known := run.evaluate(expression)
	if known && (evaluated.kind == objectKind || evaluated.kind == unknownKind && !run.analyzer.isPrimitive(expression)) {
		return run.stop()
	}

	return evaluated, known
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
		if expression.Kind != shimast.KindSpreadElement {
			element, known := run.evaluate(expression)
			if !known {
				return nil, false
			}

			evaluated = append(evaluated, element)

			continue
		}

		iterable, known := run.evaluate(expression.Expression())
		if !known {
			return nil, false
		}

		last := run.each(expression, iterable, func(element executedValue) completion {
			evaluated = append(evaluated, element)

			return normalCompletion()
		})
		if last.kind != endsNormally {
			run.pending = last

			return nil, false
		}
	}

	return evaluated, true
}

// iteratorField is the name of the field for Symbol.iterator. No text of a
// program is the same, because it begins with a character of its own.
const iteratorField = "\x00Symbol.iterator"

func (run *execution) evaluateObject(node *shimast.Node) (executedValue, bool) {
	object := newObject(plainForm)

	for _, property := range node.AsObjectLiteralExpression().Properties.Nodes {
		name, isName := run.fieldName(property.Name())
		if !isName {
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

	isTrue, known := run.condition(choice.Condition)

	switch {
	case !known:
		return unknownExecuted(), false
	case isTrue:
		return run.evaluate(choice.WhenTrue)
	default:
		return run.evaluate(choice.WhenFalse)
	}
}

func (run *execution) evaluatePrefix(node *shimast.Node) (executedValue, bool) {
	expression := node.AsPrefixUnaryExpression()

	switch expression.Operator {
	case shimast.KindPlusPlusToken, shimast.KindMinusMinusToken:
		_, changed, known := run.step(expression.Operand, expression.Operator)

		return changed, known
	case shimast.KindExclamationToken:
		evaluated, known := run.evaluate(expression.Operand)
		if !known {
			return evaluated, false
		}

		isTrue, known := evaluated.truth()
		if !known {
			return unknownExecuted(), true
		}

		return booleanValue(!isTrue), true
	default:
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
}

func (run *execution) evaluatePostfix(node *shimast.Node) (executedValue, bool) {
	expression := node.AsPostfixUnaryExpression()
	before, _, known := run.step(expression.Operand, expression.Operator)

	return before, known
}

// step adds 1 to a variable or a field, or takes 1 away.
func (run *execution) step(target *shimast.Node, operator shimast.Kind) (before, changed executedValue, known bool) {
	before, known = run.evaluatePrimitive(target)
	if !known {
		return before, before, false
	}

	changed = unknownExecuted()

	if before.kind == numberKind {
		amount := 1.0
		if operator == shimast.KindMinusMinusToken {
			amount = -1
		}

		changed = numberValue(before.number + amount)
	}

	return before, changed, run.assign(target, changed)
}

// assign writes a variable, a field or an element.
func (run *execution) assign(target *shimast.Node, content executedValue) bool {
	target = skipOuter(target)

	switch target.Kind {
	case shimast.KindIdentifier:
		if variable := run.variable(run.analyzer.namedVariable(target)); variable != nil {
			variable.content = content

			return true
		}
	case shimast.KindPropertyAccessExpression:
		object, known := run.evaluate(target.Expression())
		if !known {
			return false
		}

		if object.is(plainForm) {
			object.object.write(target.Name().Text(), content)

			return true
		}
	case shimast.KindElementAccessExpression:
		return run.assignElement(target, content)
	default:
	}

	run.pending = undecided()

	return false
}

// assignElement writes an element of an array, or adds one directly behind the
// last.
func (run *execution) assignElement(target *shimast.Node, content executedValue) bool {
	list, known := run.evaluate(target.Expression())
	if !known {
		return false
	}

	index, known := run.evaluate(target.AsElementAccessExpression().ArgumentExpression)
	if !known {
		return false
	}

	if !list.is(listForm) || index.kind != numberKind || index.number != math.Trunc(index.number) || index.number < 0 ||
		index.number > float64(len(list.object.elements)) {
		run.pending = undecided()

		return false
	}

	if position := int(index.number); position < len(list.object.elements) {
		list.object.elements[position] = content
	} else {
		list.object.elements = append(list.object.elements, content)
	}

	return true
}

func (run *execution) evaluateProperty(node *shimast.Node) (executedValue, bool) {
	const lengthName = "length"

	object, known := run.evaluate(node.Expression())
	if !known {
		return object, false
	}

	name := node.Name().Text()

	switch {
	case object.kind == unknownKind:
		if run.analyzer.runsAccessor(node) {
			return run.stop()
		}

		return unknownExecuted(), true
	case object.kind == textKind && name == lengthName:
		return numberValue(float64(len(utf16.Encode([]rune(object.text))))), true
	case object.is(listForm) && name == lengthName:
		return numberValue(float64(len(object.object.elements))), true
	case (object.is(setForm) || object.is(mapForm)) && name == "size":
		return numberValue(float64(len(object.object.live()))), true
	case object.is(plainForm):
		if content, found := object.object.fields[name]; found {
			return content, true
		}

		return undefinedValue(), true
	default:
		return run.stop()
	}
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

	if !list.is(listForm) || index.kind != numberKind {
		return run.stop()
	}

	if index.number != math.Trunc(index.number) || index.number < 0 ||
		index.number >= float64(len(list.object.elements)) {
		return undefinedValue(), true
	}

	return list.object.elements[int(index.number)], true
}

// evaluateAwait waits for a promise that is settled with the microtasks. Other
// code can run in between, so what it can change is forgotten.
func (run *execution) evaluateAwait(node *shimast.Node) (executedValue, bool) {
	awaited := skipOuter(node.Expression())
	if !run.analyzer.callsRunForever(awaited) && !run.analyzer.endsWithMicrotasks(awaited, nil) {
		return run.stop()
	}

	settled, known := run.evaluateReturned(node.Expression())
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
