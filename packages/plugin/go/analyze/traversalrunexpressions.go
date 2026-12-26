package analyze

import (
	"math"
	"slices"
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
	place, known := run.placeOf(target)
	if !known {
		return unknownExecuted(), unknownExecuted(), false
	}

	before = place.read()
	if !run.isOperand(target, before) {
		_, known = run.stop()

		return before, before, known
	}

	changed = unknownExecuted()

	if before.kind == numberKind {
		amount := 1.0
		if operator == shimast.KindMinusMinusToken {
			amount = -1
		}

		changed = numberValue(before.number + amount)
	}

	place.write(changed)

	return before, changed, true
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
	nowhere := executedPlace{read: nil, write: nil}

	switch target.Kind {
	case shimast.KindIdentifier:
		if variable := run.variable(run.analyzer.namedVariable(target)); variable != nil {
			return executedPlace{
				read:  func() executedValue { return variable.content },
				write: func(content executedValue) { variable.content = content },
			}, true
		}
	case shimast.KindPropertyAccessExpression:
		object, known := run.evaluate(target.Expression())
		if !known {
			return nowhere, false
		}

		name := target.Name().Text()

		if current, found := object.fieldOf(name); found {
			return executedPlace{
				read:  func() executedValue { return current },
				write: func(content executedValue) { object.object.write(name, content) },
			}, true
		}
	case shimast.KindElementAccessExpression:
		return run.elementPlace(target)
	default:
	}

	run.pending = undecided()

	return nowhere, false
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
		run.pending = undecided()

		return nowhere, false
	}

	position := int(index.number)

	return executedPlace{
		read: func() executedValue { return list.object.element(position) },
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
	return current.kind == numberKind && current.number == math.Trunc(current.number) && current.number >= 0
}

// element is an element of an array, or undefined behind the last one.
func (object *executedObject) element(position int) executedValue {
	if position >= len(object.elements) {
		return undefinedValue()
	}

	return object.elements[position]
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

		place.write(content.object.element(position))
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
		return run.readUnknown(node)
	case object.kind == textKind && name == lengthName:
		return numberValue(float64(len(utf16.Encode([]rune(object.text))))), true
	case object.is(listForm) && name == lengthName:
		return numberValue(float64(len(object.object.elements))), true
	case (object.is(setForm) || object.is(mapForm)) && name == "size":
		return numberValue(float64(len(object.object.live()))), true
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

// readUnknown reads a field of a value that is not known. A getter can stand
// behind it: one that is declared stops the run, and what another one could change
// is forgotten. Where an error of it would lead to other code, the run stops.
func (run *execution) readUnknown(access *shimast.Node) (executedValue, bool) {
	if run.analyzer.isPrimitive(access.Expression()) {
		return unknownExecuted(), true
	}

	if run.guarded > 0 || run.analyzer.runsAccessor(access) || !run.forgetOuter() {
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
