package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// The code of a package is proven for arguments of the declared types, and TypeScript gives a
// type also to a value that has another one: prices["a"] of a Record<string, number> and
// the name in const [first] = prices can be undefined, and an assertion gives every type. So
// a condition that only the code of the package shows counts for the forms listed here.

// typedValues follows an argument to the places that give it its value.
type typedValues struct {
	analyzer *Analyzer
	// open are the variables that were followed: one that gets its own value gets no new one.
	open map[*shimast.Symbol]bool
	// refuted are the variables that can have another type, whatever is open.
	refuted map[*shimast.Symbol]bool
	// order are the open variables in the order in which they were met.
	order []*shimast.Symbol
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

	if inner, _ := optionalInner(analyzer.shapeOf(parameter.Type())); inner.kind != shapeScalar {
		return true
	}

	values := typedValues{
		analyzer: analyzer, open: map[*shimast.Symbol]bool{}, refuted: map[*shimast.Symbol]bool{}, order: nil,
	}

	return values.isTyped(argument)
}

// isTyped reports whether an expression always has a value of the type that TypeScript
// gives it.
func (values *typedValues) isTyped(node *shimast.Node) bool {
	if values.analyzer.getsAssertedType(node) {
		return false
	}

	node = skipOuter(node)

	switch node.Kind {
	case shimast.KindNumericLiteral, shimast.KindStringLiteral, shimast.KindNoSubstitutionTemplateLiteral,
		shimast.KindTemplateExpression, shimast.KindTrueKeyword, shimast.KindFalseKeyword,
		shimast.KindTypeOfExpression:
		return true
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression:
		return values.isTypedByOperand(node)
	case shimast.KindConditionalExpression:
		conditional := node.AsConditionalExpression()

		return values.isTyped(conditional.WhenTrue) && values.isTyped(conditional.WhenFalse)
	case shimast.KindBinaryExpression:
		return values.isTypedResult(node.AsBinaryExpression())
	case shimast.KindCallExpression:
		return values.givesDeclaredType(node)
	case shimast.KindIdentifier:
		return values.isTypedVariable(node)
	default:
		return false
	}
}

// getsAssertedType reports whether an assertion, value as Type or value!, gives an expression a
// type that its value may not have.
func (analyzer *Analyzer) getsAssertedType(node *shimast.Node) bool {
	return outerAssertion(node) != nil || mayBeUndefined(analyzer.checker.GetTypeAtLocation(skipOuter(node))) &&
		!mayBeUndefined(analyzer.checker.GetTypeAtLocation(node))
}

// isJoinedText reports whether + has a text on one side: it gives a text or throws.
func (values *typedValues) isJoinedText(expression *shimast.BinaryExpression) bool {
	return expression.OperatorToken.Kind == shimast.KindPlusToken &&
		slices.ContainsFunc([]*shimast.Node{expression.Left, expression.Right}, func(side *shimast.Node) bool {
			return values.analyzer.checker.GetTypeAtLocation(side).Flags()&shimchecker.TypeFlagsStringLike != noFlags &&
				values.isTyped(side)
		})
}

// isTypedByOperand reports it for an operator with one operand, which gives a bigint for a
// bigint, except for !.
func (values *typedValues) isTypedByOperand(node *shimast.Node) bool {
	if node.Kind == shimast.KindPostfixUnaryExpression {
		return values.isTyped(node.AsPostfixUnaryExpression().Operand)
	}

	expression := node.AsPrefixUnaryExpression()

	return expression.Operator == shimast.KindExclamationToken || values.isTyped(expression.Operand)
}

// isTypedResult reports it for an operator. TypeScript also gives the type number to a
// calculation with values of the type any, which gives a bigint for two of them. One with a
// bigint and another value throws, so one side with its type is enough.
func (values *typedValues) isTypedResult(expression *shimast.BinaryExpression) bool {
	switch expression.OperatorToken.Kind {
	case shimast.KindPlusToken, shimast.KindBarBarToken, shimast.KindAmpersandAmpersandToken,
		shimast.KindQuestionQuestionToken:
		return values.isTyped(expression.Left) && values.isTyped(expression.Right) || values.isJoinedText(expression)
	case shimast.KindCommaToken:
		return values.isTyped(expression.Right)
	case shimast.KindMinusToken, shimast.KindAsteriskToken, shimast.KindSlashToken, shimast.KindPercentToken,
		shimast.KindAsteriskAsteriskToken, shimast.KindAmpersandToken, shimast.KindBarToken, shimast.KindCaretToken,
		shimast.KindLessThanLessThanToken, shimast.KindGreaterThanGreaterThanToken:
		return values.isTyped(expression.Left) || values.isTyped(expression.Right)
	case shimast.KindLessThanToken, shimast.KindGreaterThanToken, shimast.KindLessThanEqualsToken,
		shimast.KindGreaterThanEqualsToken:
		return true
	default:
		return isComparison(expression.OperatorToken.Kind)
	}
}

// givesDeclaredType reports whether a call runs a function that checks its own result at run
// time, or one of the library whose declared result is always the real one. The library does
// not say so of every function: JSON.stringify(undefined) gives undefined, and toJSON of a
// date that is none gives null, and both are declared as string.
func (values *typedValues) givesDeclaredType(call *shimast.Node) bool {
	if values.analyzer.checksName(call) {
		return true
	}

	signature := values.analyzer.checker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil || signature.Declaration().Type() == nil ||
		!isStandardLibraryFile(sourceFileOf(signature.Declaration())) {
		return false
	}

	switch signature.Declaration().Type().Kind {
	case shimast.KindNumberKeyword, shimast.KindStringKeyword, shimast.KindBooleanKeyword:
		return values.isExactFunction(skipOuter(call.Expression()))
	default:
		return false
	}
}

// isExactFunction reports whether a function of the library is one that converts or
// calculates, or a method of a number, text or boolean.
func (values *typedValues) isExactFunction(callee *shimast.Node) bool {
	if callee.Kind == shimast.KindPropertyAccessExpression {
		return values.isLibraryNameOf(callee.Expression(), mathObject, numberObject, stringObject, dateObject) ||
			values.isTyped(callee.Expression())
	}

	return values.isLibraryNameOf(callee, numberObject, stringObject, booleanTypeName,
		"parseInt", "parseFloat", "isNaN", "isFinite")
}

func (values *typedValues) isLibraryNameOf(node *shimast.Node, names ...string) bool {
	return node.Kind == shimast.KindIdentifier && slices.Contains(names, node.Text()) &&
		values.analyzer.isLibraryName(node)
}

// isTypedVariable reports whether every value of a variable has its type.
func (values *typedValues) isTypedVariable(name *shimast.Node) bool {
	symbol := values.analyzer.valueSymbol(name)
	if symbol == nil || len(symbol.Declarations()) != singleDeclaration {
		return name.Text() == undefinedText && (symbol == nil || len(symbol.Declarations()) == settings.EmptyLength)
	}

	if values.open[symbol] || values.refuted[symbol] {
		return !values.refuted[symbol]
	}

	before := len(values.order)
	values.open[symbol], values.order = true, append(values.order, symbol)

	if values.getsTypedValues(symbol, name) {
		return true
	}

	values.refuted[symbol] = true
	values.forget(before)

	return false
}

// forget takes back the answers about the variables that were met since the first ones,
// because they can rest on one that is refuted now.
func (values *typedValues) forget(first int) {
	for _, later := range values.order[first:] {
		delete(values.open, later)
	}

	values.order = values.order[:first]
}

// getsTypedValues is isTypedVariable for a variable that was not followed yet.
func (values *typedValues) getsTypedValues(symbol *shimast.Symbol, name *shimast.Node) bool {
	declaration := symbol.Declarations()[settings.FirstElement]

	return values.startsTyped(declaration) && !isAssignedElsewhere(declaration) &&
		all(values.analyzer.mentionsOf(symbol, name), func(mention *shimast.Node) bool {
			return !values.analyzer.isGivenToPredicate(mention) &&
				(!isWritten(mention) || values.keepsType(symbol, mention))
		})
}

// startsTyped reports whether the first value of a variable has its type. The function checks
// its parameters when it starts. A var is undefined for a function that runs before its line.
func (values *typedValues) startsTyped(declaration *shimast.Node) bool {
	switch declaration.Kind {
	case shimast.KindParameter:
		return values.isTypedParameter(declaration)
	case shimast.KindVariableDeclaration:
		return declaration.Parent.Flags&shimast.NodeFlagsBlockScoped != noFlags &&
			declaration.Initializer() != nil && values.isTyped(declaration.Initializer())
	default:
		return false
	}
}

func (values *typedValues) isTypedParameter(declaration *shimast.Node) bool {
	if isRestParameter(declaration) || declaration.Type() == nil || declaration.Parent.Body() == nil ||
		declaration.Initializer() != nil && !values.isTyped(declaration.Initializer()) {
		return false
	}

	inner, _ := optionalInner(values.analyzer.shapeOf(declaration.Type()))

	return inner.kind == shapeScalar
}

// keepsType reports whether a place that writes a variable gives it a value of its type. After
// a test for undefined TypeScript believes in the value also when a function that runs in
// between writes undefined, so the variable may not have that type.
func (values *typedValues) keepsType(symbol *shimast.Symbol, mention *shimast.Node) bool {
	if mayBeUndefined(values.analyzer.checker.GetTypeOfSymbol(symbol)) {
		return false
	}

	if written, isAssigned := writtenValue(mention); isAssigned {
		return written != nil && values.isTyped(written)
	}

	switch outerParent(mention).parent.Kind {
	case shimast.KindPrefixUnaryExpression, shimast.KindPostfixUnaryExpression:
		return true
	default:
		return false
	}
}
