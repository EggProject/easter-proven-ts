package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A spread argument, call(...values, last), moves the arguments behind it: last
// goes to the parameter after as many as values has. That is known of an array
// literal alone. The type of a tuple does not prove it: an assertion gives an
// array of any length that type, and a function that gets the tuple as an array
// can add to it. Behind any other value, an argument can go to every parameter
// from the spread one on.

// argumentPosition is where the parameters of a function get an argument.
type argumentPosition struct {
	// index is the position of the parameter, or of the first one it can be.
	index int
	// open is set when the argument can go to every parameter from index on.
	open bool
}

// positionOf is the position of the argument at index of a call. The arguments
// of a tagged template start with the array of its fixed parts, which is nil.
func (analyzer *Analyzer) positionOf(arguments []*shimast.Node, index int) argumentPosition {
	position := settings.EmptyLength

	for _, argument := range arguments[:index] {
		if argument == nil || !isSpread(argument) {
			position++

			continue
		}

		length, known := analyzer.lengthOfSpread(argument.Expression())
		if !known {
			return argumentPosition{index: position, open: true}
		}

		position += length
	}

	return argumentPosition{index: position, open: arguments[index] != nil && isSpread(arguments[index])}
}

// parametersReached are the parameters that the argument at index can go to: for
// a spread one those of all its elements.
func (analyzer *Analyzer) parametersReached(parameters, arguments []*shimast.Node, index int) []*shimast.Node {
	position := analyzer.positionOf(arguments, index)
	if !position.open || position.index >= len(parameters) {
		if parameter := parameterAt(parameters, position.index); parameter != nil {
			return []*shimast.Node{parameter}
		}

		return nil
	}

	reached := parameters[min(position.index, len(parameters)):]
	if !isSpread(arguments[index]) {
		return reached
	}

	if length, known := analyzer.lengthOfSpread(arguments[index].Expression()); known && length < len(reached) {
		return reached[:length]
	}

	return reached
}

// positionInRest is the position in a rest parameter of the argument at index, as
// messages show it: a spread argument of a length nobody knows counts as one.
func (analyzer *Analyzer) positionInRest(parameter *shimast.Node, arguments []*shimast.Node, index int) int {
	position := analyzer.positionOf(arguments, index)
	if position.open {
		position.index = index
	}

	return max(position.index-slices.Index(argumentParameters(parameter.Parent), parameter), settings.FirstElement)
}

// lengthOfSpread is the number of the elements of a spread value: of an array
// literal, or of a constant that holds one and that nothing can change.
func (analyzer *Analyzer) lengthOfSpread(node *shimast.Node) (int, bool) {
	node = skipOuter(node)

	if node.Kind == shimast.KindIdentifier {
		symbol := analyzer.checker.GetSymbolAtLocation(node)

		// declare const values: [number, number] has no value.
		value := constantInitializer(symbol)
		if value == nil || !isOnlySpread(symbol) {
			return settings.EmptyLength, false
		}

		node = skipOuter(value)
	}

	if node.Kind != shimast.KindArrayLiteralExpression || slices.ContainsFunc(node.Elements(), isSpread) {
		return settings.EmptyLength, false
	}

	return len(node.Elements()), true
}

// isOnlySpread reports whether every place that names a constant of its file
// spreads its value or reads how long it is, so that nothing gets the array
// itself.
func isOnlySpread(symbol *shimast.Symbol) bool {
	declaration := symbol.ValueDeclaration()

	statement := declaration.Parent.Parent
	if statement.Kind != shimast.KindVariableStatement ||
		isNamedElsewhere(statement, sourceFileOf(statement).AsNode()) {
		return false
	}

	only := true

	var visit func(current *shimast.Node) bool

	visit = func(current *shimast.Node) bool {
		if current.Kind == shimast.KindIdentifier && current != declaration.Name() &&
			current.Text() == symbol.Name() && !isSpread(outerParent(current).parent) && !isMeasured(current) {
			only = false
		}

		current.ForEachChild(visit)

		return !only
	}
	statement.Parent.ForEachChild(visit)

	return only
}

// isMeasured reports whether a name stands in a read of the length of its value.
func isMeasured(name *shimast.Node) bool {
	access := outerParent(name).parent
	if access == nil || access.Kind != shimast.KindPropertyAccessExpression || access.Name().Text() != lengthProperty {
		return false
	}

	return !isWritten(access)
}

// lengthOfTuple is the number of the elements of a tuple without an optional or
// a rest element, or false.
func (analyzer *Analyzer) lengthOfTuple(node *shimast.Node) (int, bool) {
	current := analyzer.checker.GetTypeAtLocation(node)
	if current == nil || !shimchecker.IsTupleType(current) {
		return settings.EmptyLength, false
	}

	flags := current.Target().AsTupleType().ElementFlags()

	return len(flags), !slices.ContainsFunc(flags, func(flag shimchecker.ElementFlags) bool {
		return flag&shimchecker.ElementFlagsRequired == noFlags
	})
}

// atArgument is the effect of a call on the argument at index.
func (analyzer *Analyzer) atArgument(effects *functionEffects, arguments []*shimast.Node, index int) parameterEffect {
	position := analyzer.positionOf(arguments, index)
	if !position.open {
		return effects.at(position.index)
	}

	result := effects.further
	for _, effect := range effects.parameters[min(position.index, len(effects.parameters)):] {
		result = result.joined(effect)
	}

	return result
}

// disturbedArgument is what a call can do to the argument at index.
func (analyzer *Analyzer) disturbedArgument(
	disturbed *disturbance, arguments []*shimast.Node, index int,
) valueDisturbance {
	position := analyzer.positionOf(arguments, index)
	if position.open {
		return disturbed.from(position.index)
	}

	return disturbed.at(position.index)
}
