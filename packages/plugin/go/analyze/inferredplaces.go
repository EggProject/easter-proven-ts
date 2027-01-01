package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// Where several functions meet in a place without an annotation, TypeScript takes the type of one
// of them for all, because it sees no difference between two that differ only in a condition. So
// each of them has to keep the conditions of the one whose type the place has.

// checkInferredPlaces reports the functions in an expression that do not keep the conditions of
// the type that TypeScript infers for their place.
func (analyzer *Analyzer) checkInferredPlaces(file *shimast.SourceFile, node *shimast.Node) {
	switch node.Kind {
	case shimast.KindArrayLiteralExpression, shimast.KindConditionalExpression:
		if analyzer.checker.GetContextualType(node, noFlags) == nil {
			analyzer.checkInferred(file, analyzer.checker.GetTypeAtLocation(node), node)
		}
	case shimast.KindBinaryExpression:
		assignment := node.AsBinaryExpression()
		if storesRight(assignment.OperatorToken.Kind) {
			analyzer.checkAssigned(file, assignment.Left, assignment.Right)
		}
	case shimast.KindCallExpression, shimast.KindNewExpression:
		analyzer.checkInferredArguments(file, node)
		analyzer.checkWrittenFunctions(file, node)
	case shimast.KindYieldExpression:
		analyzer.checkYielded(file, node)
	default:
	}
}

// storesRight reports whether an operator writes the value of its right side as it is.
func storesRight(operator shimast.Kind) bool {
	return operator == shimast.KindEqualsToken || operator == shimast.KindBarBarEqualsToken ||
		operator == shimast.KindQuestionQuestionEqualsToken || operator == shimast.KindAmpersandAmpersandEqualsToken
}

// checkAssigned checks a function that is written into a place without an annotation of its own. What
// the initial value of a variable shows is the type of the variable, too.
func (analyzer *Analyzer) checkAssigned(file *shimast.SourceFile, place, stored *shimast.Node) {
	written := analyzer.writtenType(place)

	switch {
	case written == nil || written.unresolved:
		analyzer.checkInferred(file, analyzer.checker.GetTypeAtLocation(place), stored)
	case analyzer.isWithoutAnnotation(skipOuter(place)) && analyzer.holdsKnownFunctions(written):
		analyzer.checkStored(file, written, stored)
	default:
	}
}

// holdsKnownFunctions reports whether the values of a type are functions whose types name no type parameter:
// what one stands for is not known here. The members of an object are followed through its variable.
func (analyzer *Analyzer) holdsKnownFunctions(written *shape) bool {
	functions := analyzer.calledFunctions(written)

	return len(functions) > settings.EmptyLength && !slices.ContainsFunc(functions, func(function *shape) bool {
		return analyzer.isOpen(function.signature)
	})
}

// isWithoutAnnotation reports whether an expression names a variable that has an initial value and no
// type.
func (analyzer *Analyzer) isWithoutAnnotation(expression *shimast.Node) bool {
	if expression.Kind != shimast.KindIdentifier {
		return false
	}

	symbol := analyzer.valueSymbol(expression)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return false
	}

	declaration := symbol.ValueDeclaration()

	return declaration.Kind == shimast.KindVariableDeclaration && declaration.Type() == nil &&
		declaration.Initializer() != nil
}

// checkInferredArguments checks the arguments for the parameters whose function type comes from a
// type argument: all.push(read).
func (analyzer *Analyzer) checkInferredArguments(file *shimast.SourceFile, call *shimast.Node) {
	signature := analyzer.checker.GetResolvedSignature(call)
	if signature == nil || !slices.ContainsFunc(call.Arguments(), analyzer.showsFunction) ||
		len(signature.Parameters()) == settings.EmptyLength {
		return
	}

	for index, argument := range call.Arguments() {
		if asked := analyzer.inferredPlace(signature, index); asked != nil && !isSpread(argument) {
			analyzer.checkInferred(file, asked, argument)
		}
	}
}

// showsFunction reports whether a function stands in the type of an expression.
func (analyzer *Analyzer) showsFunction(expression *shimast.Node) bool {
	return !analyzer.hasNoFunctionWithin(analyzer.shownFunctions(analyzer.checker.GetTypeAtLocation(expression)))
}

// inferredPlace is the type of the parameter at a position, when its function type comes from a
// type argument, or nil.
func (analyzer *Analyzer) inferredPlace(signature *shimchecker.Signature, index int) *shimchecker.Type {
	position := min(index, len(signature.Parameters())-singleMember)
	parameter := signature.Parameters()[position]

	declaration := parameter.ValueDeclaration()
	if declaration == nil || declaration.Type() == nil {
		return nil
	}

	written := analyzer.checker.GetTypeFromTypeNode(declaration.Type())
	if !analyzer.hasNoFunctionWithin(analyzer.shownFunctions(written)) {
		return nil
	}

	asked := shimchecker.Checker_getTypeOfSymbol(analyzer.checker, parameter)
	if !isRestParameter(declaration) {
		return asked
	}

	arguments := analyzer.typeArguments(asked)
	if len(arguments) == settings.EmptyLength {
		return nil
	}

	return arguments[min(index-position, len(arguments)-singleMember)]
}

func (analyzer *Analyzer) checkInferred(file *shimast.SourceFile, place *shimchecker.Type, stored *shimast.Node) {
	analyzer.checkStored(file, analyzer.shownFunctions(place), stored)
}

func (analyzer *Analyzer) checkStored(file *shimast.SourceFile, place *shape, stored *shimast.Node) {
	analyzer.newFunctionComparison().stored(place, stored, func(gap string, asked *shape) {
		analyzer.reportFunction(file, stored, gap, asked)
	})
}

func (analyzer *Analyzer) reportFunction(file *shimast.SourceFile, stored *shimast.Node, gap string, asked *shape) {
	around := moduleTopLevel
	if function := enclosingFunction(stored); function != nil {
		around = functionName(function)
	}

	text := nodeText(file, stored)

	analyzer.reportUnproven(file, stored, &diagnostic.UnprovenReport{
		Location:   analyzer.location(file, stored),
		Function:   around,
		Obligation: "function in " + text,
		Condition:  asked.name,
		Reason:     gap + " of " + text + " does not keep the conditions of the function type of its place",
		Suggestion: "give the function the types of the place, or declare another type for the place",
		Candidate:  "",
		Hypotheses: nil,
	})
}

// checkYielded checks a function that a generator gives against its declared type.
func (analyzer *Analyzer) checkYielded(file *shimast.SourceFile, node *shimast.Node) {
	function, given := enclosingFunction(node), node.Expression()
	if function == nil || function.Type() == nil || given == nil {
		return
	}

	arguments := analyzer.typeArguments(analyzer.checker.GetTypeFromTypeNode(function.Type()))
	if len(arguments) == settings.EmptyLength {
		return
	}

	if node.AsYieldExpression().AsteriskToken == nil {
		analyzer.checkInferred(file, arguments[settings.FirstElement], given)

		return
	}

	asked := analyzer.shownFunctions(arguments[settings.FirstElement])

	analyzer.newFunctionComparison().stored(arrayShape(asked), given, func(gap string, _ *shape) {
		if gap = analyzer.steppedGap(given, asked, gap); gap != "" {
			analyzer.reportFunction(file, given, gap, asked)
		}
	})
}

// steppedGap is the gap of the elements that an object gives. Those of an object with an iterator
// of its own are only shown by that one.
func (analyzer *Analyzer) steppedGap(given *shimast.Node, asked *shape, gap string) string {
	elements := analyzer.iterated(analyzer.checker.GetTypeAtLocation(given))
	if len(elements) == settings.EmptyLength || skipOuter(given).Kind == shimast.KindArrayLiteralExpression {
		return gap
	}

	return firstGap(elements, func(element *shimchecker.Type) string {
		return analyzer.newFunctionComparison().functionGap(analyzer.shownFunctions(element), asked)
	})
}

// checkWrittenFunctions checks the functions that a function of Object or Reflect writes into an
// object: TypeScript does not compare them with the type of the object.
func (analyzer *Analyzer) checkWrittenFunctions(file *shimast.SourceFile, call *shimast.Node) {
	writer, arguments := analyzer.objectWriter(call), call.Arguments()
	if len(arguments) < minimumWriterArguments {
		return
	}

	asked := analyzer.shownFunctions(analyzer.checker.GetTypeAtLocation(arguments[settings.FirstElement]))
	if analyzer.hasNoFunctionWithin(asked) {
		return
	}

	comparison := analyzer.newFunctionComparison()
	report := func(gap string, asked *shape) { analyzer.reportFunction(file, call, gap, asked) }

	switch writer {
	case assignMethod:
		for _, copied := range arguments[singleArgument:] {
			comparison.copied(asked, copied, report)
		}
	case setMethod:
		comparison.writtenUnder(asked, arguments[singleArgument], argumentAfter(arguments, singleArgument), report)
	case definePropertyMethod:
		descriptor := argumentAfter(arguments, singleArgument)
		if analyzer.describesNoValue(descriptor) {
			return
		}

		comparison.writtenUnder(asked, arguments[singleArgument], analyzer.describedValue(descriptor), report)
	case definePropertiesMethod:
		comparison.writtenUnder(asked, nil, nil, report)
	default:
	}
}

// argumentAfter is the argument after a position, or nil.
func argumentAfter(arguments []*shimast.Node, position int) *shimast.Node {
	if position+singleArgument < len(arguments) {
		return arguments[position+singleArgument]
	}

	return nil
}

// describedMember is the member of a descriptor that holds the value.
const describedMember = "value"

// minimumWriterArguments are the object that is written into, and what is written or its name.
const minimumWriterArguments = 2

// describedValue is the value in a descriptor that is written out, or nil when it can be another one.
func (analyzer *Analyzer) describedValue(descriptor *shimast.Node) *shimast.Node {
	if descriptor == nil || descriptor.Kind != shimast.KindObjectLiteralExpression {
		return nil
	}

	var described *shimast.Node

	for _, property := range descriptor.Properties() {
		switch name, named := analyzer.fieldName(property); {
		case !named:
			return nil
		case name == describedMember:
			described = valueOfProperty(property)
		default:
		}
	}

	return described
}

// describesNoValue reports whether a descriptor is written out and has neither a value nor a get or a set, so
// that a member which is there keeps its value.
func (analyzer *Analyzer) describesNoValue(descriptor *shimast.Node) bool {
	if descriptor == nil || descriptor.Kind != shimast.KindObjectLiteralExpression {
		return false
	}

	return all(descriptor.Properties(), func(property *shimast.Node) bool {
		name, named := analyzer.fieldName(property)

		return named && name != describedMember && name != getMethod && name != setMethod
	})
}

// valueOfProperty is the value of a property that is written as name: value, or nil.
func valueOfProperty(property *shimast.Node) *shimast.Node {
	if property.Kind != shimast.KindPropertyAssignment {
		return nil
	}

	return property.Initializer()
}

// writtenUnder compares a value with the fields that the name of the member stands for. A name or
// a value that the code does not write out can be any.
func (comparison *functionComparison) writtenUnder(
	asked *shape, name, stored *shimast.Node, report func(gap string, asked *shape),
) {
	if name == nil || stored == nil || name.Kind != shimast.KindStringLiteral {
		if gap := comparison.unknownGap(asked); gap != "" {
			report(gap, asked)
		}

		return
	}

	for _, field := range fieldsUnder(asked, name.Text()) {
		comparison.stored(field, stored, report)
	}
}

// copied compares the members of an object that are written into another one.
func (comparison *functionComparison) copied(
	asked *shape, copied *shimast.Node, report func(gap string, asked *shape),
) {
	isReplaced := func(string) bool { return false }

	comparison.stored(comparison.analyzer.givenPart(asked, copied, isReplaced), copied, report)
}
