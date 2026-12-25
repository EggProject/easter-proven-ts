package analyze

import (
	"maps"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// genericResult maps the arguments of a generic call to its result. For a
// callee whose return type is one of its own type parameters Type, the result is
// one of the arguments passed to parameters of type Type (or to a rest parameter
// of type Type[]): a function generic in Type cannot make a new Type value. A cast to
// Type inside the callee breaks this; the exit check of the caller still runs.
func (prover *prover) genericResult(
	node, declaration *shimast.Node,
	calleeName string,
	arguments []value,
) (value, bool) {
	typeParameter := ownTypeParameter(prover.analyzer, declaration, declaration.Type())
	if typeParameter == nil {
		return unknownValue(), false
	}

	sort, found := prover.analyzer.sortOfType(node)
	if !found {
		return unknownValue(), false
	}

	sources, known := prover.genericSources(declaration, typeParameter, sort, arguments)
	if !known || len(sources) == settings.EmptyLength {
		return unknownValue(), false
	}

	result := prover.freshVariable(sort)

	options := make([]smt.Term, settings.EmptyLength, len(sources))
	for _, source := range sources {
		options = append(options, smt.Equal(result, source))
	}

	prover.hypotheses = append(prover.hypotheses, smt.Or(options...))
	prover.hypothesisText = append(
		prover.hypothesisText,
		calleeName+"(...): one of its arguments of type "+typeParameter.Name(),
	)

	return scalarValue(result), true
}

// genericSources returns the arguments a generic call can return, or false
// when the type parameter also flows in another way.
func (prover *prover) genericSources(
	declaration *shimast.Node,
	typeParameter *shimast.Symbol,
	sort smt.Sort,
	arguments []value,
) ([]smt.Term, bool) {
	var sources []smt.Term

	for index, parameter := range argumentParameters(declaration) {
		parameterType := parameter.AsParameterDeclaration().Type
		if parameterType == nil || !mentionsTypeParameter(prover.analyzer, parameterType, typeParameter) {
			continue
		}

		passed, known := genericArguments(prover.analyzer, declaration, parameter, typeParameter, arguments, index)
		terms, scalar := scalarTerms(passed, sort)

		if !known || !scalar {
			return nil, false
		}

		sources = append(sources, terms...)
	}

	return sources, true
}

// scalarTerms returns the terms of values, or false when one of them is not
// a known value of the sort.
func scalarTerms(values []value, sort smt.Sort) ([]smt.Term, bool) {
	terms := make([]smt.Term, settings.EmptyLength, len(values))
	for _, argument := range values {
		if !argument.isScalar() || argument.term.Sort != sort {
			return nil, false
		}

		terms = append(terms, argument.term)
	}

	return terms, true
}

// genericArguments returns the arguments passed to a parameter of type Type or
// to a rest parameter of type Type[], or false when Type flows in through a
// callback, an object or an array: the possible results are not known then.
func genericArguments(
	analyzer *Analyzer,
	declaration, parameter *shimast.Node,
	typeParameter *shimast.Symbol,
	arguments []value,
	index int,
) ([]value, bool) {
	parameterType := parameter.AsParameterDeclaration().Type

	if parameter.AsParameterDeclaration().DotDotDotToken == nil {
		if ownTypeParameter(analyzer, declaration, parameterType) != typeParameter {
			return nil, false
		}

		if index >= len(arguments) {
			return nil, false
		}

		return arguments[index : index+singleArgument], true
	}

	if parameterType.Kind == shimast.KindArrayType &&
		ownTypeParameter(analyzer, declaration, parameterType.AsArrayTypeNode().ElementType) == typeParameter {
		return arguments[min(index, len(arguments)):], true
	}

	return nil, false
}

// ownTypeParameter returns the type parameter of declaration that typeNode
// names directly, or nil.
func ownTypeParameter(analyzer *Analyzer, declaration, typeNode *shimast.Node) *shimast.Symbol {
	typeNode = analyzer.withoutOwned(typeNode)
	if typeNode == nil || typeNode.Kind != shimast.KindTypeReference {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(typeNode.AsTypeReferenceNode().TypeName)
	if symbol == nil || symbol.Flags()&shimast.SymbolFlagsTypeParameter == noFlags {
		return nil
	}

	for _, parameter := range declaration.TypeParameters() {
		if analyzer.checker.GetSymbolAtLocation(parameter.Name()) == symbol {
			return symbol
		}
	}

	return nil
}

func mentionsTypeParameter(analyzer *Analyzer, typeNode *shimast.Node, typeParameter *shimast.Symbol) bool {
	found := false

	var visit func(node *shimast.Node)

	visit = func(node *shimast.Node) {
		if found {
			return
		}

		if node.Kind == shimast.KindTypeReference &&
			analyzer.checker.GetSymbolAtLocation(node.AsTypeReferenceNode().TypeName) == typeParameter {
			found = true

			return
		}

		node.ForEachChild(func(child *shimast.Node) bool {
			visit(child)

			return false
		})
	}
	visit(typeNode)

	return found
}

// argumentShape is the declared type of a parameter at a call: the type of the
// object says what the type parameters around a method stand for, and the type
// arguments written in the call stand for those of the callee.
func (prover *prover) argumentShape(parameter, call *shimast.Node) *shape {
	callee := parameter.Parent
	scope := prover.methodScope(call, callee)

	if call.Kind == shimast.KindCallExpression && len(call.TypeArguments()) > settings.EmptyLength &&
		len(callee.TypeParameters()) >= len(call.TypeArguments()) {
		written := prover.analyzer.scopeOfUse(call, callee)
		for symbol, stands := range written.parameters {
			scope = scope.inner(symbol, stands)
		}

		maps.Copy(scope.open, written.open)
	}

	return prover.analyzer.shapeWithin(scope, parameter.Type())
}
