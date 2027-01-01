package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

const (
	isFiniteName = "isFinite"
	isNaNName    = "isNaN"
)

// numberMethods encodes the Number functions with one argument.
func numberMethods() map[string]func(operand smt.Term) smt.Term {
	return map[string]func(operand smt.Term) smt.Term{
		isFiniteName:    smt.IsFinite,
		"isInteger":     smt.IsInteger,
		isNaNName:       smt.IsNaN,
		"isSafeInteger": smt.IsSafeInteger,
	}
}

// builtin encodes the functions of Math and Number the prover models with their
// ECMAScript semantics, Date.now() and Number(value) of a bigint.
func (prover *prover) builtin(node, callee *shimast.Node) (value, bool) {
	if converted, found := prover.fromBigInteger(node, callee); found {
		return converted, true
	}

	object := prover.analyzer.libraryObject(node, callee)
	if object == "" {
		return unknownValue(), false
	}

	method := callee.AsPropertyAccessExpression().Name().Text()

	result := prover.numberCall(node, object, method)

	prover.ranReplaced(node, callee, node.Arguments()...)

	return result, true
}

// ranReplaced starts a new epoch after a call of a function of the library that
// the prover models when code of the project can run in it: the conversion of an
// argument, the iterator that Math.sumPrecise goes through, a function in the
// place of the one of the library, or one that a method of a text reaches.
func (prover *prover) ranReplaced(node, callee *shimast.Node, arguments ...*shimast.Node) {
	if !prover.analyzer.ownership || !isMemberAccess(callee) {
		return
	}

	name, known := prover.analyzer.accessedName(callee)
	disturbed := prover.analyzer.disturbedByMethod(callee, name)

	if !known || !disturbed.changesNothing() || prover.analyzer.conversionRuns(arguments...) ||
		prover.analyzer.expressionRuns(callee, name, arguments) ||
		name == preciseSumMethod && slices.ContainsFunc(arguments, prover.analyzer.iterationRuns) {
		// The arguments are converted when all of them are evaluated.
		prover.obligateBorrowedBefore(node, nil)
		prover.nextEpoch()
	}
}

// numberCall is the result of a method of Math, Number or Date, which is known
// when all arguments are numbers.
func (prover *prover) numberCall(node *shimast.Node, object, method string) value {
	arguments := prover.numberArguments(node)
	if arguments.areNumbers {
		if result, found := prover.describedCall(node, object, method, arguments.numbers); found {
			return result
		}

		if result, encoded := builtinCall(object, method, arguments); encoded {
			return scalarValue(result)
		}
	}

	return prover.opaqueOf(node, nodeText(prover.file, node)+" (its declared type has no contract)")
}

// builtinCall encodes a call of a method of Math or Number on numbers.
func builtinCall(object, method string, arguments *numberArguments) (smt.Term, bool) {
	if object == mathObject {
		return smt.MathCall(method, arguments.numbers)
	}

	encode, encoded := numberMethods()[method]
	if !encoded || len(arguments.numbers) != singleArgument {
		var none smt.Term

		return none, false
	}

	// The methods of Number convert nothing, and undefined is no number.
	result := encode(arguments.numbers[settings.FirstElement])

	return smt.And(append(arguments.present, result)...), true
}

// libraryObject returns the global object (Math, Number or Date) whose method a
// call names, or "" when the project can put another function there.
func (analyzer *Analyzer) libraryObject(node, callee *shimast.Node) string {
	if node.Kind != shimast.KindCallExpression || callee.Kind != shimast.KindPropertyAccessExpression {
		return ""
	}

	object := skipOuter(callee.AsPropertyAccessExpression().Expression)
	if object.Kind != shimast.KindIdentifier || !builtinObjects()[object.Text()] ||
		!analyzer.isGlobalLibrary(object) || !analyzer.isKeptMember(callee) {
		return ""
	}

	return object.Text()
}

// numberArguments are the arguments of a call of a method of Math or Number.
type numberArguments struct {
	// numbers are the arguments as an operator sees them, NaN for undefined.
	numbers []smt.Term
	// present are the conditions under which none of them is undefined.
	present []smt.Term
	// areNumbers says that every argument is a number the prover knows.
	areNumbers bool
}

// numberArguments evaluates the arguments of a call.
func (prover *prover) numberArguments(node *shimast.Node) *numberArguments {
	arguments := &numberArguments{
		numbers: make([]smt.Term, settings.EmptyLength, len(node.Arguments())), present: nil, areNumbers: true,
	}

	for _, argument := range node.Arguments() {
		current := prover.value(argument)
		if !current.isScalar() || current.term.Sort != smt.Float || argument.Kind == shimast.KindSpreadElement {
			arguments.areNumbers = false

			continue
		}

		arguments.numbers = append(arguments.numbers, operandOf(current))

		if current.mayBeAbsent() {
			arguments.present = append(arguments.present, smt.Not(*current.absent))
		}
	}

	return arguments
}

// dateObject is the global Date.
const dateObject = "Date"

// builtinObjects are the global objects whose functions the prover models.
func builtinObjects() map[string]bool {
	return map[string]bool{mathObject: true, numberObject: true, dateObject: true}
}

// describedCall evaluates the functions of Math and Date that have no exact
// term: a logarithm, Math.random() and Date.now().
func (prover *prover) describedCall(
	node *shimast.Node,
	object, method string,
	arguments []smt.Term,
) (value, bool) {
	const noArguments = 0

	switch {
	case object == mathObject && len(arguments) == singleArgument:
		return prover.logarithm(node, method, arguments[settings.FirstArgument])
	case object == mathObject && method == "random" && len(arguments) == noArguments:
		return prover.random(node), true
	case object == dateObject && method == "now" && len(arguments) == noArguments:
		return prover.now(node), true
	default:
		return unknownValue(), false
	}
}

func (prover *prover) logarithm(node *shimast.Node, method string, argument smt.Term) (value, bool) {
	if _, found := smt.Logarithm(method, argument, argument); !found {
		return unknownValue(), false
	}

	return prover.approximated(node, method, []smt.Term{argument}, func(result smt.Term) smt.Approximation {
		description, _ := smt.Logarithm(method, argument, result)

		return description
	}), true
}

// random is Math.random(): each call can give every number from +0 to below 1
// (ECMAScript, Math.random), so a counterexample can choose it.
func (prover *prover) random(node *shimast.Node) value {
	const bound = 1

	result := scalarValue(prover.freshVariable(smt.Float))
	text := nodeText(prover.file, node)

	prover.assume([]smt.Term{
		smt.Not(smt.IsNegative(result.term)),
		smt.Compare(settings.LessThan, result.term, smt.Number(bound)),
	}, text+": a number from 0 to below 1")
	prover.observeValue(text, result)

	return result
}

// now is Date.now(): the time value of the clock, an integer of at most
// 8.64e15 milliseconds before or after 1970 (ECMAScript, Time Values and Time
// Range). The clock is outside the program.
func (prover *prover) now(node *shimast.Node) value {
	const farthestTime = 8.64e15

	return prover.described(node, smt.Float, "the clock of the computer, an integer within 8.64e15",
		func(result smt.Term) []smt.Term {
			return []smt.Term{
				smt.IsInteger(result),
				smt.Compare(settings.GreaterOrEqual, result, smt.Number(-farthestTime)),
				smt.Compare(settings.LessOrEqual, result, smt.Number(farthestTime)),
			}
		})
}

// bindBigInteger records a parameter of the type bigint that the function does
// not assign.
func (prover *prover) bindBigInteger(
	declaration *shimast.ParameterDeclaration,
	symbol *shimast.Symbol,
	name string,
) {
	if symbol != nil && declaration.Type.Kind == shimast.KindBigIntKeyword && !prover.assigned[name] {
		prover.bigIntegers[symbol] = name
	}
}

// fromBigInteger evaluates Number(value) for a value of the type bigint. A
// parameter can have every value, and a comparison of it is a value the prover
// does not analyse, so a counterexample can choose it unless the path or a
// hypothesis depends on such a comparison.
func (prover *prover) fromBigInteger(node, callee *shimast.Node) (value, bool) {
	if node.Kind != shimast.KindCallExpression || callee.Kind != shimast.KindIdentifier ||
		callee.Text() != numberObject || len(node.Arguments()) != singleArgument ||
		!prover.analyzer.isGlobalLibrary(callee) {
		return unknownValue(), false
	}

	argument := skipOuter(node.Arguments()[settings.FirstArgument])
	if prover.analyzer.checker.GetTypeAtLocation(argument).Flags()&shimchecker.TypeFlagsBigIntLike == noFlags {
		return unknownValue(), false
	}

	if argument.Kind == shimast.KindIdentifier {
		if name, found := prover.bigIntegers[prover.symbolOf(argument)]; found {
			return prover.fromBigIntegerParameter(node, name), true
		}
	}

	prover.value(argument)

	return prover.described(node, smt.Float, "an integer or an infinite number",
		func(result smt.Term) []smt.Term { return smt.FromBigInteger(result).Facts }), true
}

func (prover *prover) fromBigIntegerParameter(node *shimast.Node, name string) value {
	known := len(prover.results)

	result := prover.approximated(node, numberObject+settings.Space+name, nil, smt.FromBigInteger)
	if len(prover.results) > known {
		prover.observeValue(name, scalarValue(smt.AsBigInteger(result.term)))
	}

	return result
}

// The class Intl.NumberFormat and its method that gives the text of a number.
const (
	numberFormatName = "NumberFormat"
	formatMethod     = "format"
)

// numberFormat evaluates format of an Intl.NumberFormat: the text of a finite
// number is never empty, because every pattern contains the number, which has
// at least one digit (ECMA-402, PartitionNumberPattern). Which text it is, the
// standard leaves to the implementation.
func (prover *prover) numberFormat(node, callee *shimast.Node, _ value) (value, bool) {
	if len(node.Arguments()) != singleArgument || !prover.analyzer.isNumberFormat(callee) {
		return unknownValue(), false
	}

	argument := node.Arguments()[settings.FirstArgument]
	if sort, found := prover.analyzer.sortOfType(argument); !found || sort != smt.Float {
		return unknownValue(), false
	}

	number := prover.value(argument)

	return prover.described(node, smt.String, "the text of a number, which the implementation chooses",
		func(result smt.Term) []smt.Term {
			if !number.isScalar() || number.mayBeAbsent() || number.term.Sort != smt.Float {
				return nil
			}

			return []smt.Term{implies(smt.IsFinite(number.term), smt.IsNotEmpty(result))}
		}), true
}

// isNumberFormat reports whether a callee is the method format of an
// Intl.NumberFormat.
func (analyzer *Analyzer) isNumberFormat(callee *shimast.Node) bool {
	if callee.Kind != shimast.KindPropertyAccessExpression ||
		callee.AsPropertyAccessExpression().QuestionDotToken != nil {
		return false
	}

	name := callee.AsPropertyAccessExpression().Name()

	return name.Text() == formatMethod && analyzer.isNumberFormatMember(name) &&
		analyzer.isNewNumberFormat(callee.Expression())
}

// isNewNumberFormat reports whether an object is made by new Intl.NumberFormat,
// in place or as the initial value of a constant that nothing changes. Any other
// value of that type can be an object with a method format of its own.
func (analyzer *Analyzer) isNewNumberFormat(object *shimast.Node) bool {
	made := analyzer.builtInObject(object)
	if made.Kind != shimast.KindNewExpression ||
		skipOuter(made.Expression()).Kind != shimast.KindPropertyAccessExpression {
		return false
	}

	name := skipOuter(made.Expression()).AsPropertyAccessExpression().Name()

	return name.Text() == numberFormatName && analyzer.isGlobalLibrary(name) &&
		analyzer.namesLibraryClass(skipOuter(made.Expression()))
}

// isNumberFormatMember reports whether a name is a member of the interface
// Intl.NumberFormat of the standard library.
func (analyzer *Analyzer) isNumberFormatMember(name *shimast.Node) bool {
	if !analyzer.isGlobalLibrary(name) {
		return false
	}

	for _, declaration := range analyzer.checker.GetSymbolAtLocation(name).Declarations() {
		parent := declaration.Parent
		if parent == nil || parent.Name() == nil || parent.Name().Text() != numberFormatName {
			return false
		}
	}

	return true
}
