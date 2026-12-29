package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// parseFloatName is the function that reads the number at the start of a text.
const parseFloatName = "parseFloat"

// booleanObject is the function that makes a boolean of a value.
const booleanObject = "Boolean"

// The methods of a text that take a regular expression.
const (
	replaceMethod    = "replace"
	replaceAllMethod = "replaceAll"
	searchMethod     = "search"
)

// parseIntegerName is the function that reads the integer at the start of a text.
const parseIntegerName = "parseInt"

// call follows a call of a function of JavaScript itself whose result is known by its
// name (ECMAScript, Function Properties of the Global Object, and the constructors and
// the Math object). Every other call gives an unknown value.
func (evaluator *packageEvaluator) call(node *shimast.Node) packageValue {
	callee := skipOuter(node.Expression())

	switch {
	case node.AsCallExpression().QuestionDotToken != nil || slices.ContainsFunc(node.Arguments(), isSpread):
		return evaluator.skip(node)
	case evaluator.isGlobal(callee):
		return evaluator.globalCall(node, callee.Text(), evaluator.arguments(node))
	case callee.Kind == shimast.KindPropertyAccessExpression &&
		callee.AsPropertyAccessExpression().QuestionDotToken == nil:
		return evaluator.memberCall(node, callee)
	default:
		return evaluator.skip(node)
	}
}

// memberCall follows a call of a member of Math, of Number, or of a value.
func (evaluator *packageEvaluator) memberCall(node, callee *shimast.Node) packageValue {
	object, method := skipOuter(callee.Expression()), callee.Name().Text()

	switch {
	case !evaluator.isGlobal(object):
		return evaluator.methodCall(node, object, method)
	case object.Text() == mathObject && evaluator.isFunctionOfMath(callee.Name()):
		return evaluator.mathCall(node, method, evaluator.arguments(node))
	case object.Text() == numberObject:
		return evaluator.numberCall(node, method, evaluator.arguments(node))
	default:
		return evaluator.skip(node)
	}
}

// isFunctionOfMath reports whether a member of Math is one that Math itself declares. The
// methods of every object, such as toString, give no number.
func (evaluator *packageEvaluator) isFunctionOfMath(name *shimast.Node) bool {
	if !evaluator.analyzer.isGlobalLibrary(name) {
		return false
	}

	declarations := evaluator.analyzer.checker.GetSymbolAtLocation(name).Declarations()

	return !slices.ContainsFunc(declarations, func(declaration *shimast.Node) bool {
		return declaration.Kind != shimast.KindMethodSignature || !isNamed(declaration.Parent.Name(), mathObject) ||
			slices.ContainsFunc(declaration.Parameters(), takesList)
	})
}

// takesList reports whether a parameter takes a list as one argument, as in
// Math.sumPrecise(prices), which throws for a number.
func takesList(parameter *shimast.Node) bool {
	return parameter.Type() == nil || !isRestParameter(parameter) && parameter.Type().Kind != shimast.KindNumberKeyword
}

// isGlobal reports whether an expression is the name of a value of JavaScript itself.
func (evaluator *packageEvaluator) isGlobal(node *shimast.Node) bool {
	return node.Kind == shimast.KindIdentifier && evaluator.analyzer.isGlobalLibrary(node)
}

// globalCall is the result of a global function.
func (evaluator *packageEvaluator) globalCall(node *shimast.Node, name string, given []packageValue) packageValue {
	if len(given) != singleArgument && (name != parseIntegerName || len(given) == settings.EmptyLength) {
		evaluator.doubt()

		return evaluator.unknown(node)
	}

	first := given[settings.FirstArgument]
	if test, tests := numberMethods()[name]; tests {
		return knownTerm(test(evaluator.converted(node, first).term))
	}

	switch name {
	case "String":
		return evaluator.written(node, first)
	case booleanObject:
		return knownTerm(evaluator.truth(node, first))
	case numberObject:
		return evaluator.converted(node, first)
	case parseFloatName, parseIntegerName:
		return evaluator.parsed(node, name, given)
	default:
		return evaluator.skip(node)
	}
}

// written is the text that String makes of a value.
func (evaluator *packageEvaluator) written(node *shimast.Node, given packageValue) packageValue {
	if text, found := evaluator.textOf(node, given); found {
		return knownTerm(text)
	}

	evaluator.doubt()

	return evaluator.opaque(node, smt.String)
}

// converted is the number that Number makes of a value.
func (evaluator *packageEvaluator) converted(node *shimast.Node, given packageValue) packageValue {
	if number, found := evaluator.numberOf(node, given); found {
		return knownTerm(number)
	}

	evaluator.doubt()

	return evaluator.opaque(node, smt.Float)
}

// parsed is the result of parseInt and parseFloat, which read a value as a text.
func (evaluator *packageEvaluator) parsed(node *shimast.Node, name string, given []packageValue) packageValue {
	first := given[settings.FirstArgument]
	if name == parseFloatName && first.isPresent() && first.term.Sort == smt.String {
		return knownTerm(evaluator.numberInText(node, name, first.term))
	}

	evaluator.doubt()

	return evaluator.opaque(node, smt.Float)
}

// mathCall is the result of a method of Math: a number, or an error for a value that has
// none.
func (evaluator *packageEvaluator) mathCall(node *shimast.Node, method string, given []packageValue) packageValue {
	numbers := make([]smt.Term, settings.EmptyLength, len(given))

	for _, one := range given {
		number, found := evaluator.numberOf(node, one)
		if !found {
			evaluator.doubt()

			return evaluator.opaque(node, smt.Float)
		}

		numbers = append(numbers, number)
	}

	if result, found := evaluator.prover.describedCall(node, mathObject, method, numbers); found {
		return known(result)
	}

	if result, found := smt.MathCall(method, numbers); found {
		return knownTerm(result)
	}

	return evaluator.opaque(node, smt.Float)
}

// numberCall is the result of a function of Number. isFinite and the ones like it
// convert nothing: a value that is no number gives false.
func (evaluator *packageEvaluator) numberCall(node *shimast.Node, method string, given []packageValue) packageValue {
	test, tests := numberMethods()[method]

	switch {
	case tests && len(given) == singleArgument:
	case (method == parseFloatName || method == parseIntegerName) && len(given) > settings.EmptyLength:
		return evaluator.parsed(node, method, given)
	default:
		return evaluator.skip(node)
	}

	return evaluator.tested(node, given[settings.FirstArgument], test)
}

// tested is what a test of numbers says about a value.
func (evaluator *packageEvaluator) tested(
	node *shimast.Node, first packageValue, test func(operand smt.Term) smt.Term,
) packageValue {
	switch {
	case first.isUnknown():
		return evaluator.opaque(node, smt.Boolean)
	case !first.isScalar() || first.term.Sort != smt.Float:
		return knownTerm(smt.BooleanLiteral(false))
	case first.mayBeAbsent():
		return knownTerm(smt.And(smt.Not(*first.absent), test(first.term)))
	default:
		return knownTerm(test(first.term))
	}
}

// textMethods are the methods of a text that always give a value of one sort
// (ECMAScript, Properties of the String Prototype Object).
func textMethods() map[string]smt.Sort {
	return map[string]smt.Sort{
		"charAt": smt.String, "concat": smt.String, "normalize": smt.String, "padEnd": smt.String,
		"padStart": smt.String, "repeat": smt.String, "slice": smt.String, "substring": smt.String,
		"toLocaleLowerCase": smt.String, "toLocaleUpperCase": smt.String, "toLowerCase": smt.String,
		"toString": smt.String, "toUpperCase": smt.String, "toWellFormed": smt.String, "trim": smt.String,
		"trimEnd": smt.String, "trimStart": smt.String, "valueOf": smt.String,
		"charCodeAt": smt.Float, "indexOf": smt.Float, "lastIndexOf": smt.Float, "localeCompare": smt.Float,
		"endsWith": smt.Boolean, "includes": smt.Boolean, "isWellFormed": smt.Boolean, "startsWith": smt.Boolean,
	}
}

// searchMethods are the methods of a text that call a method of their first argument
// when it has one, which can give anything.
func searchMethods() map[string]smt.Sort {
	return map[string]smt.Sort{replaceMethod: smt.String, replaceAllMethod: smt.String, searchMethod: smt.Float}
}

// numericMethods are the methods of a number that always give a text.
func numericMethods() []string {
	return []string{"toExponential", "toFixed", "toLocaleString", "toPrecision", "toString"}
}

// methodCall is the result of a method of a text or a number. Its sort is known, its
// value is not. The call can throw.
func (evaluator *packageEvaluator) methodCall(node, object *shimast.Node, method string) packageValue {
	owner := evaluator.evaluate(object)
	if !owner.isScalar() {
		// The object, which can be a long chain of calls, was followed already.
		return evaluator.skipArguments(node)
	}

	given := evaluator.arguments(node)
	evaluator.doubt()

	sort, found := textMethods()[method]
	if searched, searches := searchMethods()[method]; searches && len(given) > settings.EmptyLength {
		pattern := skipOuter(node.Arguments()[settings.FirstArgument])
		sort = searched
		found = pattern.Kind == shimast.KindRegularExpressionLiteral || given[settings.FirstArgument].isPresent()
	}

	switch {
	case owner.term.Sort == smt.String && found:
		return evaluator.opaque(node, sort)
	case owner.term.Sort == smt.Float && slices.Contains(numericMethods(), method):
		return evaluator.opaque(node, smt.String)
	default:
		return evaluator.unknown(node)
	}
}
