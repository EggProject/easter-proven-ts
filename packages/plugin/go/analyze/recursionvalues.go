package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// of are the values that an expression can have at the call. An assertion changes none of them.
func (search *stateSearch) of(expression *shimast.Node) testedValues {
	search.steps--
	if search.steps < settings.FirstElement {
		return everyValue()
	}

	expression = skipOuter(expression)

	switch expression.Kind {
	case shimast.KindPrefixUnaryExpression:
		return search.ofUnary(expression.AsPrefixUnaryExpression())
	case shimast.KindBinaryExpression:
		return search.ofOperation(expression.AsBinaryExpression())
	case shimast.KindConditionalExpression:
		choice := expression.AsConditionalExpression()

		return search.of(choice.WhenTrue).or(search.of(choice.WhenFalse))
	case shimast.KindIdentifier:
		return search.ofName(expression)
	case shimast.KindNewExpression:
		return search.ofConstruction(expression)
	case shimast.KindCallExpression:
		return search.ofCall(expression)
	default:
		return valuesOfLiteral(expression)
	}
}

// valuesOfLiteral are the values of an expression that shows them itself.
func valuesOfLiteral(expression *shimast.Node) testedValues {
	if isWrittenText(expression) {
		return onlyText(expression.Text())
	}

	kinds, isKnown := map[shimast.Kind]valueKind{
		shimast.KindNumericLiteral: numberKind,
		shimast.KindBigIntLiteral:  bigintKind,
		shimast.KindTrueKeyword:    trueKind,
		shimast.KindFalseKeyword:   falseKind,
		shimast.KindNullKeyword:    nullValueKind,
		shimast.KindVoidExpression: undefinedKind,
		// A literal of an object can name a prototype.
		shimast.KindArrayLiteralExpression:  listKind,
		shimast.KindObjectLiteralExpression: ownObjectKinds &^ listKind,
		shimast.KindArrowFunction:           functionKind,
		shimast.KindFunctionExpression:      functionKind,
	}[expression.Kind]

	switch {
	case isKnown:
		return onlyKinds(kinds)
	case expression.Kind == shimast.KindTemplateExpression || expression.Kind == shimast.KindTypeOfExpression:
		return everyText(noKind)
	default:
		return everyValue()
	}
}

func (search *stateSearch) ofUnary(operation *shimast.PrefixUnaryExpression) testedValues {
	if operation.Operator != shimast.KindExclamationToken {
		return onlyKinds(numericKinds)
	}

	values := search.of(operation.Operand)
	answers := onlyKinds(noKind)

	if !values.and(truthyValues()).isNothing() {
		answers.kinds |= falseKind
	}

	if !values.and(falsyValues()).isNothing() {
		answers.kinds |= trueKind
	}

	return answers
}

func (search *stateSearch) ofOperation(operation *shimast.BinaryExpression) testedValues {
	operator := operation.OperatorToken.Kind

	switch {
	case givesRight(operator):
		return search.of(operation.Right)
	case givesEither(operator):
		return search.ofChoice(operation)
	case givesBoolean(operator):
		return onlyKinds(booleanKinds)
	case operator != shimast.KindPlusToken && operator != shimast.KindPlusEqualsToken:
		return onlyKinds(numericKinds)
	case search.isText(operation.Left) || search.isText(operation.Right):
		return everyText(noKind)
	default:
		return everyText(numericKinds)
	}
}

// ofChoice are the values of an operator that gives one of its sides.
func (search *stateSearch) ofChoice(operation *shimast.BinaryExpression) testedValues {
	switch operation.OperatorToken.Kind {
	case shimast.KindQuestionQuestionToken:
		return search.of(operation.Left).and(onlyKinds(absentKinds).others()).or(search.of(operation.Right))
	case shimast.KindBarBarToken:
		return search.of(operation.Left).and(truthyValues()).or(search.of(operation.Right))
	case shimast.KindAmpersandAmpersandToken:
		return search.of(operation.Left).and(falsyValues()).or(search.of(operation.Right))
	default:
		return everyValue()
	}
}

func (search *stateSearch) isText(expression *shimast.Node) bool {
	return search.of(expression).kinds == noKind
}

func (search *stateSearch) ofName(name *shimast.Node) testedValues {
	symbol := search.found.analyzer.valueSymbol(name)

	known, isOwn := search.own[symbol]
	value := constantInitializer(symbol)

	switch {
	case isOwn:
		return known
	case value != nil:
		return search.of(value)
	case symbol != nil && symbol.ValueDeclaration() == nil && symbol.Name() == undefinedName:
		return onlyKinds(undefinedKind)
	case search.found.isChecked(symbol):
		return search.found.valuesOfSymbol(symbol)
	default:
		return everyValue()
	}
}

// isChecked reports whether a name is a parameter that nothing writes: each call checks its type.
func (found *structures) isChecked(symbol *shimast.Symbol) bool {
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}

	declaration := symbol.ValueDeclaration()

	return declaration.Kind == shimast.KindParameter && declaration.Name().Kind == shimast.KindIdentifier &&
		!isRestParameter(declaration) && !found.getsOtherValues(symbol)
}

// valuesOfSymbol are the values of the type of a name.
func (found *structures) valuesOfSymbol(symbol *shimast.Symbol) testedValues {
	return found.analyzer.valuesOfType(shimchecker.Checker_getTypeOfSymbol(found.analyzer.checker, symbol))
}

// ofConstruction are the values of a new object. A class of the program can give back another object
// than its own (https://tc39.es/ecma262/multipage/ecmascript-language-functions-and-classes.html).
func (search *stateSearch) ofConstruction(made *shimast.Node) testedValues {
	class := skipOuter(made.Expression())
	if class.Kind == shimast.KindIdentifier && search.found.isLibraryObject(class, class.Text()) {
		if kind := kindOfClass(class.Text()); kind != noKind {
			return onlyKinds(kind)
		}
	}

	return onlyKinds(objectKinds)
}

// ofCall are the values of a call of a function whose result is checked, or of a function of the library
// that nothing replaces.
func (search *stateSearch) ofCall(call *shimast.Node) testedValues {
	callee := skipOuter(call.Expression())
	if callee.Kind != shimast.KindIdentifier {
		return search.ofMethod(call, callee)
	}

	for name, kinds := range map[string]testedValues{
		stringTypeName: everyText(noKind), numberObject: onlyKinds(numberKind),
		booleanTypeName: onlyKinds(booleanKinds),
	} {
		if search.found.isLibraryObject(callee, name) {
			return kinds
		}
	}

	return search.ofChecked(callee, search.found.analyzer.declarationOfCall(call))
}

// ofMethod is ofCall for a method: a list of the fields of an object, or what a text or a number gives.
func (search *stateSearch) ofMethod(call, callee *shimast.Node) testedValues {
	found := search.found
	if !isMemberAccess(callee) || !found.analyzer.callsStandardLibrary(call) || !found.keepsMethod(callee) {
		return everyValue()
	}

	object := callee.Expression()

	switch {
	case found.isLibraryObject(object, objectTypeName) && slices.ContainsFunc(
		[]string{keysMethod, valuesMethod, entriesMethod}, func(name string) bool { return isMethodCall(call, name) }):
		return onlyKinds(listKind)
	case search.isPrimitive(object) && allHold(call.Arguments(), search.isPrimitive):
		// A pattern of the program could give each value back (Symbol.replace).
		return found.valuesOfDeclared(call)
	default:
		return everyValue()
	}
}

// keepsMethod reports whether nothing in the program writes a member of the name of a method.
func (found *structures) keepsMethod(method *shimast.Node) bool {
	name, isKnown := found.analyzer.accessedName(method)
	index := found.storesIndex()

	return isKnown && len(index.general) == settings.EmptyLength && len(index.named[name]) == settings.EmptyLength
}

// isPrimitive reports whether an expression can only be a text, a number or true or false.
func (search *stateSearch) isPrimitive(expression *shimast.Node) bool {
	return search.of(expression).kinds&^(numericKinds|booleanKinds) == noKind
}

// ofChecked are the values that a function gives back, whose result is checked for its annotation. The
// check says nothing about a parameter of a type.
func (search *stateSearch) ofChecked(callee, function *shimast.Node) testedValues {
	analyzer := search.found.analyzer

	if function == nil || !isCode(function) || !analyzer.isProjectFile(sourceFileOf(function)) ||
		function.Body() == nil || function.Type() == nil || !isPlainFunction(function) ||
		!standsForFunction(analyzer.valueSymbol(callee), function) {
		return everyValue()
	}

	return analyzer.valuesOfType(analyzer.checker.GetTypeFromTypeNode(function.Type()))
}

// standsForFunction reports whether a name always stands for a function.
func standsForFunction(name *shimast.Symbol, function *shimast.Node) bool {
	value := constantInitializer(name)

	return value != nil && skipOuter(value) == function || name != nil && name.ValueDeclaration() == function
}

// valuesOfType are the values of a type that a check asked for.
func (analyzer *Analyzer) valuesOfType(current *shimchecker.Type) testedValues {
	if current == nil || current.Flags()&shimchecker.TypeFlagsInstantiable != noFlags {
		return everyValue()
	}

	values := onlyKinds(noKind)
	for _, part := range analyzer.unionParts(current) {
		values = values.or(analyzer.valuesOfPart(part))
	}

	return values
}

// valuesOfPart are the values of a type that is no union. A type of an object also accepts a text or a
// number that has its members.
func (analyzer *Analyzer) valuesOfPart(part *shimchecker.Type) testedValues {
	if analyzer.isAlwaysList(part) {
		return onlyKinds(listKind)
	}

	for _, known := range []struct {
		values testedValues
		flags  shimchecker.TypeFlags
	}{
		{flags: shimchecker.TypeFlagsUndefined, values: onlyKinds(undefinedKind)},
		{flags: shimchecker.TypeFlagsNull, values: onlyKinds(nullValueKind)},
		{flags: shimchecker.TypeFlagsBooleanLike, values: onlyKinds(booleanKinds)},
		{flags: shimchecker.TypeFlagsStringLike, values: everyText(noKind)},
		{flags: shimchecker.TypeFlagsNumberLike, values: onlyKinds(numberKind)},
		{flags: shimchecker.TypeFlagsBigIntLike, values: onlyKinds(bigintKind)},
		{flags: shimchecker.TypeFlagsObject, values: everyText(presentKinds)},
	} {
		if part.Flags()&known.flags != noFlags {
			return known.values
		}
	}

	return everyValue()
}
