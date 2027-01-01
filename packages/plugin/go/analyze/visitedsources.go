package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// sourceSearch follows an expression back to the places that make its values. The objects of the call
// graph are not enough here: for what the library makes they also have everything that it holds.
type sourceSearch struct {
	found *structures
	seen  map[*shimast.Node]bool
	// holds is asked for each place that makes a value, and for each parameter and each field that code
	// outside of the program can fill.
	holds func(source *shimast.Node) bool
}

// everySource reports whether something holds for each place that can make the value of an expression.
func (found *structures) everySource(expression *shimast.Node, holds func(source *shimast.Node) bool) bool {
	return (&sourceSearch{found: found, seen: map[*shimast.Node]bool{}, holds: holds}).of(expression)
}

func (search *sourceSearch) of(expression *shimast.Node) bool {
	expression = skipOuter(expression)
	if search.seen[expression] {
		return true
	}

	search.seen[expression] = true

	switch expression.Kind {
	case shimast.KindIdentifier:
		return search.ofVariable(search.found.analyzer.valueSymbol(expression))
	case shimast.KindPropertyAccessExpression:
		return search.ofField(expression)
	case shimast.KindConditionalExpression:
		choice := expression.AsConditionalExpression()

		return search.of(choice.WhenTrue) && search.of(choice.WhenFalse)
	case shimast.KindBinaryExpression:
		return search.ofOperation(expression.AsBinaryExpression())
	case shimast.KindCallExpression:
		return search.ofCall(expression)
	case shimast.KindNullKeyword:
		return true
	default:
		return search.holds(expression)
	}
}

func (search *sourceSearch) ofOperation(operation *shimast.BinaryExpression) bool {
	operator := operation.OperatorToken.Kind

	return givesRight(operator) && search.of(operation.Right) ||
		givesEither(operator) && search.of(operation.Left) && search.of(operation.Right)
}

func (search *sourceSearch) ofCall(call *shimast.Node) bool {
	runs := search.found.edges.runsAt(call)

	return areKnown(runs) && !search.found.openCalls()[call] && !search.found.analyzer.isUndecidedCall(call) &&
		!slices.ContainsFunc(runs, func(run graphRun) bool {
			return !search.found.givesResultsAtOnce(run.code) || !allHold(resultsIn(run.code), search.of)
		})
}

func (search *sourceSearch) ofVariable(symbol *shimast.Symbol) bool {
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return symbol != nil && symbol.Name() == undefinedName
	}

	declaration := singleDeclarationOf(symbol)

	return declaration != nil && search.found.analyzer.isProjectFile(sourceFileOf(declaration)) &&
		search.ofDeclaration(declaration) &&
		search.found.analyzer.everyMention(symbol, func(mention *shimast.Node) bool {
			return !isWriteTarget(mention) || isDeclaredName(mention) || search.ofWrite(mention)
		})
}

func (search *sourceSearch) ofWrite(target *shimast.Node) bool {
	value := assignedPlainly(target)

	return value != nil && search.of(value)
}

func (search *sourceSearch) ofDeclaration(declaration *shimast.Node) bool {
	switch {
	case declaration.Kind == shimast.KindParameter:
		return search.ofParameter(declaration)
	case declaration.Kind != shimast.KindVariableDeclaration:
		return false
	case declaration.Initializer() != nil:
		return search.of(declaration.Initializer())
	default:
		return !isInHead(declaration) && declaration.Parent.Parent.Kind != shimast.KindForInStatement
	}
}

func (search *sourceSearch) ofParameter(parameter *shimast.Node) bool {
	function := parameter.Parent
	if parameter.Name().Kind != shimast.KindIdentifier || isRestParameter(parameter) || !isCode(function) ||
		mentionsArguments(function) || parameter.Initializer() != nil && !search.of(parameter.Initializer()) {
		return false
	}

	code := codeOf(function)
	callers := search.found.edges.callersOf(code)
	isGiven := search.found.isVisible(code) || len(callers) == settings.EmptyLength

	return (!isGiven || search.holds(parameter)) && !slices.ContainsFunc(callers, func(run graphRun) bool {
		return !search.ofArgument(run, parameter)
	})
}

func (search *sourceSearch) ofArgument(run graphRun, parameter *shimast.Node) bool {
	argument := search.found.argumentOf(run, parameter)
	if argument.value == nil {
		return argument.isKnown || argument.isOutside
	}

	return run.direct && search.of(argument.value)
}

// ofField follows every value that the program stores under the name of a field. An object that code
// outside of the program made has a value of this code.
func (search *sourceSearch) ofField(access *shimast.Node) bool {
	found := search.found
	name := access.Name().Text()

	if found.runsCodeToRead(access, name) || len(found.storesIndex().general) > settings.EmptyLength {
		return false
	}

	objects := expandedOf(found.analyzer.objectsOf(access.Expression()))
	if len(objects) == settings.EmptyLength {
		return false
	}

	if slices.ContainsFunc(objects, (*entity).isGiven) && !search.holds(access) {
		return false
	}

	return !slices.ContainsFunc(found.storesIndex().storedAt(valuePlace(name)), func(stored storedPlace) bool {
		return found.canStoreInto(stored.object, objects) && (stored.value == nil || !search.of(stored.value))
	})
}
