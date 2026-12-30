package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The code of a package is proven for arguments of the declared types, and TypeScript gives a
// type also to a value that has another one: prices["a"] of a Record<string, number> and
// the name in const [first] = prices can be undefined, an assertion gives every type, and any
// goes everywhere. So a condition that only the code of the package shows counts for an
// argument whose kinds of values are worked out here from the places that give it its value. The
// same search says where a test has ruled out that a variable is undefined.

// typedValues follows an argument to those places.
type typedValues struct {
	analyzer *Analyzer
	// answers has for an open question what the types say. It is taken back when a place of the
	// code shows that they are wrong.
	answers map[kindsQuestion]valueKinds
	// order are the questions whose answer can be taken back, in the order in which they were met.
	order []kindsQuestion
}

// kindsQuestion asks for the kinds of all values of a variable, or for those that a test in
// front of its name can rule out.
type kindsQuestion struct {
	symbol *shimast.Symbol
	// tested is the file of the tests, or nil for the kinds of all values.
	tested *shimast.SourceFile
}

// takesDeclaredTypes reports whether every argument of a call has the type that the function
// declares. The arguments of a spread are not known.
func (analyzer *Analyzer) takesDeclaredTypes(declaration *shimast.Node, arguments []*shimast.Node) bool {
	parameters := argumentParameters(declaration)

	for index, argument := range arguments {
		if isSpread(argument) || index < len(parameters) && !analyzer.hasDeclaredType(parameters[index], argument) {
			return false
		}
	}

	return true
}

// hasDeclaredType reports whether an argument is one of the values that parameterValue of a
// packageEvaluator stands for. A parameter of another type than a number, text or boolean is
// unknown there.
func (analyzer *Analyzer) hasDeclaredType(parameter, argument *shimast.Node) bool {
	if parameter.Type() == nil || isRestParameter(parameter) {
		return true
	}

	declared := analyzer.shapeOf(parameter.Type())
	if inner, _ := optionalInner(declared); inner.kind != shapeScalar {
		return true
	}

	values := typedValues{analyzer: analyzer, answers: map[kindsQuestion]valueKinds{}, order: nil}

	return values.kindsOf(argument).within(checkedKinds(declared) | optionalKinds(parameter))
}

// isPresentAt reports whether an expression, such as a variable where it is named, certainly has
// a value other than undefined.
func (analyzer *Analyzer) isPresentAt(expression *shimast.Node) bool {
	values := typedValues{analyzer: analyzer, answers: map[kindsQuestion]valueKinds{}, order: nil}

	return values.kindsOf(expression)&undefinedValues == noValues
}

func optionalKinds(parameter *shimast.Node) valueKinds {
	if parameter.QuestionToken() != nil {
		return undefinedValues
	}

	return noValues
}

// kindsOf are the kinds of values of an expression. An assertion around it changes none.
func (values *typedValues) kindsOf(node *shimast.Node) valueKinds {
	node = skipOuter(node)

	switch node.Kind {
	case shimast.KindNumericLiteral:
		return numberValues
	case shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral, shimast.KindTemplateExpression,
		shimast.KindTypeOfExpression:
		return textValues
	case shimast.KindTrueKeyword, shimast.KindFalseKeyword:
		return booleanValues
	case shimast.KindNullKeyword:
		return nullValues
	case shimast.KindIdentifier:
		return values.kindsOfName(node)
	case shimast.KindCallExpression:
		return values.kindsOfCall(node) | chainKinds(node)
	case shimast.KindPropertyAccessExpression:
		return values.kindsOfMember(node) | chainKinds(node)
	default:
		return values.kindsOfOperation(node)
	}
}

// chainKinds has undefined for an access or a call behind ?., which stops there.
func chainKinds(node *shimast.Node) valueKinds {
	if node.Flags&shimast.NodeFlagsOptionalChain != noFlags {
		return undefinedValues
	}

	return noValues
}

func (values *typedValues) kindsOfOperation(node *shimast.Node) valueKinds {
	switch node.Kind {
	case shimast.KindPrefixUnaryExpression:
		expression := node.AsPrefixUnaryExpression()

		return values.kindsOfPrefix(expression.Operator, expression.Operand)
	case shimast.KindPostfixUnaryExpression:
		return values.kindsOfPrefix(shimast.KindMinusToken, node.AsPostfixUnaryExpression().Operand)
	case shimast.KindConditionalExpression:
		conditional := node.AsConditionalExpression()

		return values.kindsOf(conditional.WhenTrue) | values.kindsOf(conditional.WhenFalse)
	case shimast.KindBinaryExpression:
		expression := node.AsBinaryExpression()

		left, right := values.kindsOf(expression.Left), values.kindsOf(expression.Right)

		return combinedKinds(expression.OperatorToken.Kind, left, right)
	default:
		return anyValues
	}
}

// kindsOfPrefix are the kinds of an operator with one value. Only + refuses a bigint.
func (values *typedValues) kindsOfPrefix(operator shimast.Kind, operand *shimast.Node) valueKinds {
	switch operator {
	case shimast.KindExclamationToken:
		return booleanValues
	case shimast.KindPlusToken:
		return numberValues
	default:
		kinds := values.kindsOf(operand)

		return numberKinds(kinds, kinds)
	}
}

// kindsOfCall are the kinds that a function lets through which checks its own result at run
// time, or the declared one of a function of the library whose declared result is always the
// real one. The library does not say so of every function: JSON.stringify(undefined) gives
// undefined, and toJSON of a date that is none gives null, and both are declared as string.
func (values *typedValues) kindsOfCall(call *shimast.Node) valueKinds {
	if values.analyzer.checksName(call) {
		return checkedKinds(values.analyzer.shapeOf(values.analyzer.functionValue(call.Expression()).Type()))
	}

	signature := values.analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil || signature.Declaration().Type() == nil ||
		!isStandardLibraryFile(sourceFileOf(signature.Declaration())) ||
		!values.isExactFunction(call, skipOuter(call.Expression())) {
		return anyValues
	}

	switch signature.Declaration().Type().Kind {
	case shimast.KindNumberKeyword, shimast.KindStringKeyword, shimast.KindBooleanKeyword:
		return values.analyzer.kindsOfType(values.analyzer.checker.GetTypeAtLocation(signature.Declaration().Type()))
	default:
		return anyValues
	}
}

// isExactFunction reports whether a function of the library is one that converts or
// calculates, or a method of a number, text or boolean that gives a value of its own.
func (values *typedValues) isExactFunction(call, callee *shimast.Node) bool {
	if callee.Kind == shimast.KindPropertyAccessExpression {
		return values.isLibraryNameOf(callee.Expression(), mathObject, numberObject, stringObject, dateObject) ||
			values.holdsOneKind(callee.Expression()) && values.isExactMethod(call, callee.Name().Text())
	}

	return values.isLibraryNameOf(callee, numberObject, stringObject, booleanTypeName,
		"parseInt", "parseFloat", "isNaN", "isFinite")
}

// isExactMethod reports whether a method of a number, text or boolean gives a value of its own.
// A method that searches a text gives what a method of its argument gives, when it has one.
func (values *typedValues) isExactMethod(call *shimast.Node, method string) bool {
	if _, searches := searchMethods()[method]; searches {
		if len(call.Arguments()) == settings.EmptyLength {
			return false
		}

		pattern := skipOuter(call.Arguments()[settings.FirstArgument])

		return pattern.Kind == shimast.KindRegularExpressionLiteral ||
			values.kindsOf(pattern).within(anyValues&^objectValues)
	}

	_, isOfText := textMethods()[method]

	return isOfText || slices.Contains(numericMethods(), method)
}

// holdsOneKind reports whether an object of an access is a number, a text or a boolean, and the
// one that TypeScript takes the member from. An access to undefined throws or ends a chain.
func (values *typedValues) holdsOneKind(object *shimast.Node) bool {
	kinds := values.kindsOf(object) &^ undefinedValues
	typed := values.analyzer.kindsOfType(values.analyzer.checker.GetTypeAtLocation(object)) &^ undefinedValues

	return kinds == typed && slices.Contains([]valueKinds{numberValues, textValues, booleanValues}, kinds)
}

func (values *typedValues) isLibraryNameOf(node *shimast.Node, names ...string) bool {
	return node.Kind == shimast.KindIdentifier && slices.Contains(names, node.Text()) &&
		values.analyzer.isLibraryName(node)
}

// kindsOfMember are the kinds of the length of a text, of a member of an enum, and of a constant
// such as Math.PI.
func (values *typedValues) kindsOfMember(access *shimast.Node) valueKinds {
	isConstantOfLibrary := values.isLibraryNameOf(access.Expression(), mathObject, numberObject) &&
		inStandardLibrary(values.analyzer.valueSymbol(access.Name()))
	isLengthOfText := access.Name().Text() == lengthName &&
		values.kindsOf(access.Expression()).within(textValues|undefinedValues)

	if values.analyzer.isMemberOfEnum(access) {
		return values.kindsOfName(access.Name())
	}

	switch {
	case isLengthOfText:
		return numberValues
	case isConstantOfLibrary:
		return values.analyzer.kindsOfType(values.analyzer.checker.GetTypeAtLocation(access)) &^ undefinedValues
	default:
		return anyValues
	}
}

// kindsOfName are the kinds of a variable where it is named.
func (values *typedValues) kindsOfName(name *shimast.Node) valueKinds {
	symbol := values.analyzer.valueSymbol(name)

	switch {
	case values.isLibraryNameOf(name, "NaN", "Infinity"):
		return numberValues
	case symbol != nil && len(symbol.Declarations()) == singleDeclaration:
		return values.kindsOfVariable(symbol, name) &^ values.excludedKinds(symbol, name)
	case name.Text() == undefinedText && (symbol == nil || len(symbol.Declarations()) == settings.EmptyLength):
		return undefinedValues
	default:
		return anyValues
	}
}

// kindsOfVariable are the kinds of all values of a variable: those of its type, when every
// place that gives it a value keeps to them.
func (values *typedValues) kindsOfVariable(symbol *shimast.Symbol, name *shimast.Node) valueKinds {
	declared := values.analyzer.kindsOfType(values.analyzer.checker.GetTypeOfSymbol(symbol))

	return values.answered(kindsQuestion{symbol: symbol, tested: nil}, declared, anyValues, func() bool {
		return values.keepsKinds(symbol, name, declared)
	})
}

// answered is the assumed answer of a question when it holds, and otherwise the wrong one. A
// question that comes up again before it is settled gets the assumed answer: two variables can
// get each other, or be compared with each other. So the answers to all questions that were met
// since then are taken back with it.
func (values *typedValues) answered(
	question kindsQuestion, assumed, otherwise valueKinds, holds func() bool,
) valueKinds {
	if known, found := values.answers[question]; found {
		return known
	}

	before := len(values.order)
	values.answers[question], values.order = assumed, append(values.order, question)

	if holds() {
		return assumed
	}

	for _, later := range values.order[before:] {
		delete(values.answers, later)
	}

	values.answers[question], values.order = otherwise, values.order[:before]

	return otherwise
}

// keepsKinds reports whether a variable gets only values of some kinds.
func (values *typedValues) keepsKinds(symbol *shimast.Symbol, name *shimast.Node, allowed valueKinds) bool {
	declaration := symbol.Declarations()[settings.FirstElement]

	return values.firstKinds(declaration).within(allowed) &&
		(isConstant(symbol) || !isAssignedElsewhere(declaration)) &&
		all(values.analyzer.mentionsOf(symbol, name), func(mention *shimast.Node) bool {
			return !isWritten(mention) || values.writtenKinds(mention, allowed).within(allowed)
		})
}

// firstKinds are the kinds of the first value of a variable. The function checks its parameters
// when it starts. A var is undefined for a function that runs before its line.
func (values *typedValues) firstKinds(declaration *shimast.Node) valueKinds {
	switch {
	case isAmbient(declaration):
		// The file that runs is another one.
		return anyValues
	case declaration.Kind == shimast.KindParameter:
		return values.parameterKinds(declaration)
	case declaration.Kind == shimast.KindEnumMember && declaration.Initializer() == nil:
		// It counts on from the member before it, and TypeScript refuses one behind a text.
		return numberValues
	case declaration.Kind == shimast.KindEnumMember:
		return values.kindsOf(declaration.Initializer())
	case declaration.Kind == shimast.KindVariableDeclaration && declaration.Initializer() != nil &&
		declaration.Parent.Flags&shimast.NodeFlagsBlockScoped != noFlags:
		return values.kindsOf(declaration.Initializer())
	default:
		return anyValues
	}
}

func (values *typedValues) parameterKinds(declaration *shimast.Node) valueKinds {
	if isRestParameter(declaration) || declaration.Type() == nil || declaration.Parent.Body() == nil {
		return anyValues
	}

	kinds := checkedKinds(values.analyzer.shapeOf(declaration.Type())) | optionalKinds(declaration)
	if declaration.Initializer() != nil {
		kinds |= values.kindsOf(declaration.Initializer())
	}

	return kinds
}

// writtenKinds are the kinds of the value that a place writes into a variable of some kinds.
func (values *typedValues) writtenKinds(mention *shimast.Node, before valueKinds) valueKinds {
	parent := outerParent(mention).parent

	switch written, isAssigned := writtenValue(mention); {
	case written != nil && parent.Kind == shimast.KindBinaryExpression:
		return combinedKinds(parent.AsBinaryExpression().OperatorToken.Kind, before, values.kindsOf(written))
	case !isAssigned && (parent.Kind == shimast.KindPrefixUnaryExpression ||
		parent.Kind == shimast.KindPostfixUnaryExpression):
		return numberKinds(before, before)
	default:
		return anyValues
	}
}

// excludedKinds are the kinds that a test in front of a name rules out: TypeScript leaves them
// out of the type there. It believes in the test also when a function changes the variable in
// between, when a type predicate lies, when the variable is compared with a value that has
// another type than TypeScript says, and when only a type says that the code before the name
// ends, so none is ruled out then.
func (values *typedValues) excludedKinds(symbol *shimast.Symbol, name *shimast.Node) valueKinds {
	excluded := values.analyzer.certainKindsOfType(values.analyzer.checker.GetTypeOfSymbol(symbol)) &^
		values.analyzer.kindsOfType(values.analyzer.checker.GetTypeAtLocation(name))

	if excluded == noValues {
		return noValues
	}

	return excluded & values.answered(kindsQuestion{symbol: symbol, tested: sourceFileOf(name)}, anyValues, noValues,
		func() bool {
			return !values.analyzer.endsByType(symbol.Declarations()[settings.FirstElement], name) &&
				all(values.analyzer.mentionsOf(symbol, name), values.isTestedExactly)
		})
}

// isTestedExactly reports whether no wrong exclusion can come from a mention of a variable.
func (values *typedValues) isTestedExactly(mention *shimast.Node) bool {
	return !isWritten(mention) && !values.analyzer.decidesByFunction(mention) && values.standsInExactTests(mention)
}

// standsInExactTests reports whether every comparison and every switch around a mention compares
// with values of the types that TypeScript says: it takes text?.length === size for a test of the
// text too. The type of the first value of a variable is such a test as well.
func (values *typedValues) standsInExactTests(mention *shimast.Node) bool {
	child, parent := mention, mention.Parent
	for parent != nil && !endsTest(child, parent) {
		if !values.testsExactly(child, parent) {
			return false
		}

		child, parent = parent, parent.Parent
	}

	return true
}

func (values *typedValues) testsExactly(child, parent *shimast.Node) bool {
	switch parent.Kind {
	case shimast.KindBinaryExpression:
		return values.comparesExactly(placement{child: child, parent: parent})
	case shimast.KindSwitchStatement:
		return child != parent.Expression() || all(switchClauses(parent), func(clause *shimast.Node) bool {
			return clause.Kind == shimast.KindDefaultClause || values.isExactOther(child, clause.Expression())
		})
	case shimast.KindParameter, shimast.KindVariableDeclaration:
		return child != parent.Name() || values.startsExactly(parent)
	default:
		return true
	}
}

// endsTest reports whether the value of a part of the code is no part of a test around it.
func endsTest(child, parent *shimast.Node) bool {
	isArgument := parent.Kind == shimast.KindCallExpression && parent.Expression() != child
	isAround := isStatement(parent) && parent.Kind != shimast.KindSwitchStatement

	return isArgument || isAround || shimast.IsFunctionLike(parent) || parent.Kind == shimast.KindCaseClause
}

// startsExactly reports whether the first value of a variable has its type. A parameter without
// one is checked at run time.
func (values *typedValues) startsExactly(declaration *shimast.Node) bool {
	if declaration.Initializer() == nil {
		return declaration.Kind == shimast.KindParameter
	}

	return values.hasItsType(declaration.Initializer())
}

// hasItsType reports whether an expression has only values of the type that TypeScript says. Of a
// type with a single value, such as true or 5, only the literal is certainly that value.
func (values *typedValues) hasItsType(node *shimast.Node) bool {
	return isUnassertedLiteral(node) || values.kindsOf(node).within(
		values.analyzer.certainKindsOfType(values.analyzer.checker.GetTypeAtLocation(node)))
}

// isUnassertedLiteral reports whether an expression is a number, a text or a boolean itself. Its
// type can be another one behind an assertion.
func isUnassertedLiteral(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindPrefixUnaryExpression:
		return node.AsPrefixUnaryExpression().Operand.Kind == shimast.KindNumericLiteral
	case shimast.KindNumericLiteral, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral,
		shimast.KindTrueKeyword, shimast.KindFalseKeyword:
		return true
	default:
		return false
	}
}

// comparesExactly reports whether TypeScript draws the right conclusion from an operator with a
// value. A class can answer instanceof itself, a text can be == to a number, and TypeScript
// forgets the values such as 0 and "" on the left of ??.
func (values *typedValues) comparesExactly(placed placement) bool {
	expression := placed.parent.AsBinaryExpression()

	other := expression.Left
	if other == placed.child {
		other = expression.Right
	}

	switch operator := expression.OperatorToken.Kind; {
	case operator == shimast.KindInstanceOfKeyword, operator == shimast.KindInKeyword,
		operator == shimast.KindQuestionQuestionToken:
		return false
	case isEquality(operator):
		return values.isExactOther(placed.child, other)
	case isComparison(operator):
		return values.kindsOf(other).within(undefinedValues | nullValues)
	default:
		return true
	}
}

// isExactOther reports whether the value that a part of the code is compared with has the type
// that TypeScript says. Of the text that a typeof is compared with it has to know the letters.
func (values *typedValues) isExactOther(compared, other *shimast.Node) bool {
	if skipOuter(compared).Kind == shimast.KindTypeOfExpression {
		return isTextLiteral(skipOuter(other))
	}

	return values.hasItsType(other)
}

// decidesByFunction reports whether a mention stands in an argument of a function that can have
// a type predicate, such as asserts isKnown, or in a constant that can keep the answer for one.
func (analyzer *Analyzer) decidesByFunction(mention *shimast.Node) bool {
	for child, parent := mention, mention.Parent; parent != nil; child, parent = parent, parent.Parent {
		switch {
		case shimast.IsFunctionLike(parent) || isStatement(parent):
			return false
		case parent.Kind == shimast.KindPropertyDeclaration, analyzer.isGivenToPredicate(child):
			return true
		case parent.Kind == shimast.KindVariableDeclaration:
			kinds := analyzer.kindsOfType(analyzer.checker.GetTypeAtLocation(parent.Name()))

			return parent.Initializer() == child && kinds&booleanValues != noValues
		}
	}

	return false
}
