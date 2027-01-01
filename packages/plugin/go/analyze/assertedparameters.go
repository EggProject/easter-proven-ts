package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// An assertion to a type parameter alone (value as Value) can give an object every type. When the
// function returns that type parameter, and the project does nothing with the function but call it,
// the types that its calls give are all the types that it stands for.

// resolveAssertedParameters puts the types that the calls give in the place of the type parameters
// that assertions name.
func (analyzer *Analyzer) resolveAssertedParameters() {
	index := analyzer.memberIndex()
	asserted := index.retyped
	index.retyped = nil

	for _, assertion := range asserted {
		given, known := analyzer.givenByCalls(assertion.to)
		if !known {
			analyzer.collectRetyped(assertion)

			continue
		}

		for _, assertion.to = range given {
			analyzer.collectRetyped(assertion)
		}
	}
}

// givenByCalls are the types that a type parameter stands for, or false when the calls do not show
// them all.
func (analyzer *Analyzer) givenByCalls(parameter *shimchecker.Type) ([]*shimchecker.Type, bool) {
	calls, known := analyzer.everyCallOf(analyzer.returningParameter(parameter))
	if !known {
		return nil, false
	}

	given := make([]*shimchecker.Type, settings.EmptyLength, len(calls))

	for _, call := range calls {
		result := analyzer.checker.GetTypeAtLocation(call)
		if result == nil || result.Flags()&shimchecker.TypeFlagsInstantiable != noFlags {
			return nil, false
		}

		given = append(given, result)
	}

	return given, true
}

// everyCallOf are the calls of a function, or false when something else than a call names it. The
// signatures of overloads give other types than the function behind them, so there it is false, too.
func (analyzer *Analyzer) everyCallOf(function *shimast.Node) ([]*shimast.Node, bool) {
	name := nameOfFunction(function)
	if name == nil || name.Kind != shimast.KindIdentifier {
		return nil, false
	}

	symbol := analyzer.valueSymbol(name)
	if symbol == nil || len(symbol.Declarations()) != singleMember {
		return nil, false
	}

	names := analyzer.placesOf(symbol)

	calls := make([]*shimast.Node, settings.EmptyLength, len(names))
	for _, called := range names {
		calls = append(calls, outerParent(called).parent)
	}

	return calls, all(names, isCallee)
}

// placesOf is where the code of the project names a binding.
func (analyzer *Analyzer) placesOf(symbol *shimast.Symbol) []*shimast.Node {
	var places []*shimast.Node

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) {
			places = append(places, analyzer.usesIn(file).places[symbol]...)
		}
	}

	return places
}

// returningParameter is the function whose type parameter a type is, when it returns exactly that
// type, or nil.
func (analyzer *Analyzer) returningParameter(parameter *shimchecker.Type) *shimast.Node {
	if parameter.Flags()&shimchecker.TypeFlagsTypeParameter == noFlags || parameter.Symbol() == nil ||
		len(parameter.Symbol().Declarations()) != singleMember {
		return nil
	}

	function := parameter.Symbol().Declarations()[settings.FirstElement].Parent
	if function == nil || !shimast.IsFunctionLike(function) || function.Type() == nil ||
		analyzer.checker.GetTypeFromTypeNode(function.Type()) != parameter {
		return nil
	}

	return function
}

// nameOfFunction is the name of a function declaration, or of the constant that a function
// expression is written into, or nil.
func nameOfFunction(function *shimast.Node) *shimast.Node {
	switch {
	case function == nil:
		return nil
	case function.Kind == shimast.KindFunctionDeclaration:
		return function.Name()
	case !isFunctionExpression(function):
		return nil
	}

	variable := outerParent(function).parent
	if variable.Kind != shimast.KindVariableDeclaration || variable.Type() != nil || !isConstantDeclaration(variable) {
		return nil
	}

	return variable.Name()
}
