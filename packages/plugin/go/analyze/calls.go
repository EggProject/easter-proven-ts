package analyze

import (
	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/ts-contracts/plugin/smt"
)

// call evaluates a call or a new expression. Every argument passed to a
// parameter with a contract is an obligation. The result is a value with the
// callee's return contract as a hypothesis, the result of a generic callee
// mapped from its arguments, or an unanalysed value of its type.
func (prover *prover) call(node *shimast.Node) value {
	callee := skipOuter(node.Expression())
	if node.Kind == shimast.KindCallExpression && node.AsCallExpression().QuestionDotToken != nil {
		prover.walk(node)

		return prover.opaqueOf(node, nodeText(prover.file, node))
	}

	if result, found := prover.builtin(node, callee); found {
		return result
	}

	if result, found := prover.arrayMap(node, callee); found {
		return result
	}

	if callee.Kind == shimast.KindPropertyAccessExpression || callee.Kind == shimast.KindElementAccessExpression {
		prover.value(callee.Expression())
	}

	var argumentNodes []*shimast.Node
	if arguments := node.Arguments(); arguments != nil {
		argumentNodes = arguments
	}

	arguments := make([]value, len(argumentNodes))
	for index, argument := range argumentNodes {
		arguments[index] = prover.value(argument)
	}

	calleeName := nodeText(prover.file, callee)

	signature := prover.analyzer.checker.GetResolvedSignature(node)
	if signature == nil || signature.Declaration() == nil {
		return prover.opaqueOf(node, nodeText(prover.file, node)+" (unresolved call)")
	}

	declaration := signature.Declaration()
	if file := sourceFileOf(declaration); file != nil {
		if packageName := prover.analyzer.packageResolver.dependencyPackage(
			string(file.FileName()),
		); packageName != "" &&
			prover.analyzer.options.Excluded(packageName) {
			return prover.opaqueOf(node, calleeName+"(...) from excluded package "+packageName)
		}
	}

	for index, parameter := range declaration.Parameters() {
		parameterDeclaration := parameter.AsParameterDeclaration()
		if index >= len(arguments) || parameterDeclaration.Type == nil || parameterDeclaration.DotDotDotToken != nil ||
			argumentNodes[index].Kind == shimast.KindSpreadElement || !arguments[index].scalar {
			continue
		}

		condition := prover.analyzer.conditionOf(parameterDeclaration.Type)
		prover.obligate(argumentNodes[index], condition, arguments[index].term,
			"argument "+declarationName(parameter)+" of "+calleeName, "passes "+declarationName(parameter)+" =")
	}

	if returnType := declaration.Type(); returnType != nil && node.Kind == shimast.KindCallExpression {
		if contract := prover.analyzer.contractOf(returnType); contract != nil && contract.Predicate != nil {
			result := prover.freshVariable("call:"+calleeName, sortOfPrimitive(contract.Primitive))
			prover.hypotheses = append(prover.hypotheses, smt.ApplyPredicate(contract.Predicate, result))
			prover.hypothesisText = append(prover.hypothesisText, calleeName+"(...): "+contract.Label())

			return scalarValue(result)
		}

		if result, found := prover.genericResult(node, declaration, calleeName, arguments); found {
			return result
		}
	}

	return prover.opaqueOf(node, nodeText(prover.file, node)+" (its declared type has no contract)")
}

// builtin encodes the Math functions and Number.isFinite, Number.isInteger
// and Number.isNaN with their exact ECMAScript semantics.
func (prover *prover) builtin(node, callee *shimast.Node) (value, bool) {
	if node.Kind != shimast.KindCallExpression || callee.Kind != shimast.KindPropertyAccessExpression {
		return value{}, false
	}

	access := callee.AsPropertyAccessExpression()

	object := skipOuter(access.Expression)
	if object.Kind != shimast.KindIdentifier || (object.Text() != "Math" && object.Text() != "Number") ||
		!prover.analyzer.isGlobalLibrary(object) {
		return value{}, false
	}

	method := access.Name().Text()
	arguments := make([]smt.Term, 0, len(node.Arguments()))
	numbers := true

	for _, argument := range node.Arguments() {
		current := prover.value(argument)
		if !current.scalar || current.term.Sort != smt.Float || argument.Kind == shimast.KindSpreadElement {
			numbers = false

			continue
		}

		arguments = append(arguments, current.term)
	}

	if numbers && object.Text() == "Math" {
		if result, found := smt.MathCall(method, arguments); found {
			return scalarValue(result), true
		}
	}

	if numbers && object.Text() == "Number" && len(arguments) == 1 {
		switch method {
		case "isFinite":
			return scalarValue(smt.IsFinite(arguments[0])), true
		case "isInteger":
			return scalarValue(smt.IsInteger(arguments[0])), true
		case "isNaN":
			return scalarValue(smt.IsNaN(arguments[0])), true
		}
	}

	return prover.opaqueOf(node, nodeText(prover.file, node)+" (its declared type has no contract)"), true
}

// arrayMap handles xs.map(callback) on a tracked array, with a callback of one
// parameter. Every element is an argument of the callback (an obligation when
// its parameter has a contract), and every element of the result carries the
// return contract of the callback.
func (prover *prover) arrayMap(node, callee *shimast.Node) (value, bool) {
	if node.Kind != shimast.KindCallExpression || callee.Kind != shimast.KindPropertyAccessExpression ||
		callee.AsPropertyAccessExpression().Name().Text() != "map" || len(node.Arguments()) != 1 {
		return value{}, false
	}

	callback := skipOuter(node.Arguments()[0])
	if (callback.Kind != shimast.KindArrowFunction && callback.Kind != shimast.KindFunctionExpression) ||
		len(callback.Parameters()) != 1 {
		return value{}, false
	}

	signature := prover.analyzer.checker.GetResolvedSignature(node)
	if signature == nil || signature.Declaration() == nil ||
		!isStandardLibraryFile(sourceFileOf(signature.Declaration())) {
		return value{}, false
	}

	source := prover.value(callee.Expression())
	if source.array == nil {
		return value{array: &arrayFacts{length: -1}}, true
	}

	parameter := callback.Parameters()[0]
	if parameterType := parameter.AsParameterDeclaration().Type; parameterType != nil {
		condition := prover.analyzer.conditionOf(parameterType)

		element, extra := prover.elementOf(
			source,
			parameter.Name(),
			"element of "+nodeText(prover.file, callee.Expression()),
		)
		if element.scalar {
			prover.obligate(
				node.Arguments()[0],
				condition,
				element.term,
				"argument "+declarationName(parameter)+" of the map callback",
				"passes "+declarationName(parameter)+" =",
				extra...)
		}
	}

	result := &arrayFacts{length: source.array.length}

	if returnType := callback.Type(); returnType != nil {
		if contract := prover.analyzer.contractOf(returnType); contract != nil && contract.Predicate != nil {
			result.element = func(element smt.Term) []smt.Term {
				return []smt.Term{smt.ApplyPredicate(contract.Predicate, element)}
			}
		}
	}

	return value{array: result}, true
}

// genericResult maps the arguments of a generic call to its result. For a
// callee whose return type is one of its own type parameters T, the result is
// one of the arguments passed to parameters of type T (or to a rest parameter
// of type T[]): a function generic in T cannot make a new T value. A cast to
// T inside the callee breaks this; the exit check of the caller still runs.
func (prover *prover) genericResult(
	node, declaration *shimast.Node,
	calleeName string,
	arguments []value,
) (value, bool) {
	typeParameter := ownTypeParameter(prover.analyzer, declaration, declaration.Type())
	if typeParameter == nil {
		return value{}, false
	}

	sort, found := prover.analyzer.sortOfType(node)
	if !found {
		return value{}, false
	}

	var sources []smt.Term

	for index, parameter := range declaration.Parameters() {
		parameterType := parameter.AsParameterDeclaration().Type
		if parameterType == nil || !mentionsTypeParameter(prover.analyzer, parameterType, typeParameter) {
			continue
		}

		rest := parameter.AsParameterDeclaration().DotDotDotToken != nil
		switch {
		case !rest && ownTypeParameter(prover.analyzer, declaration, parameterType) == typeParameter:
			if index >= len(arguments) || !arguments[index].scalar || arguments[index].term.Sort != sort {
				return value{}, false
			}

			sources = append(sources, arguments[index].term)
		case rest && parameterType.Kind == shimast.KindArrayType &&
			ownTypeParameter(prover.analyzer, declaration, parameterType.AsArrayTypeNode().ElementType) == typeParameter:
			for _, argument := range arguments[min(index, len(arguments)):] {
				if !argument.scalar || argument.term.Sort != sort {
					return value{}, false
				}

				sources = append(sources, argument.term)
			}
		default:
			// T flows in through a callback, an object or an array: the
			// possible results are not known.
			return value{}, false
		}
	}

	if len(sources) == 0 {
		return value{}, false
	}

	result := prover.freshVariable("call:"+calleeName, sort)

	options := make([]smt.Term, 0, len(sources))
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

// ownTypeParameter returns the type parameter of declaration that typeNode
// names directly, or nil.
func ownTypeParameter(analyzer *Analyzer, declaration, typeNode *shimast.Node) *shimast.Symbol {
	if typeNode == nil || typeNode.Kind != shimast.KindTypeReference {
		return nil
	}

	symbol := analyzer.checker.GetSymbolAtLocation(typeNode.AsTypeReferenceNode().TypeName)
	if symbol == nil || symbol.Flags()&shimast.SymbolFlagsTypeParameter == 0 {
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

// elementContractOf returns the contract of the elements of an array type
// annotation (C[], readonly C[], also through user type aliases), or nil.
func (analyzer *Analyzer) elementContractOf(typeNode *shimast.Node) *Contract {
	seen := map[*shimast.Node]bool{}

	for typeNode != nil {
		switch typeNode.Kind {
		case shimast.KindParenthesizedType:
			typeNode = typeNode.AsParenthesizedTypeNode().Type
		case shimast.KindTypeOperator:
			typeNode = typeNode.AsTypeOperatorNode().Type
		case shimast.KindArrayType:
			contract := analyzer.contractOf(typeNode.AsArrayTypeNode().ElementType)
			if contract == nil || contract.Predicate == nil {
				return nil
			}

			return contract
		case shimast.KindTypeReference:
			declaration := typeAliasDeclaration(
				resolveTypeSymbol(analyzer.checker, typeNode.AsTypeReferenceNode().TypeName),
			)
			if declaration == nil || seen[declaration] || analyzer.isLibraryFile(sourceFileOf(declaration)) {
				return nil
			}

			seen[declaration] = true
			typeNode = declaration.Type()
		default:
			return nil
		}
	}

	return nil
}

// declarationName is the name of a declaration, read from its own file.
func declarationName(declaration *shimast.Node) string {
	name := declaration.Name()
	if name == nil {
		return "?"
	}

	if name.Kind == shimast.KindIdentifier {
		return name.Text()
	}

	return nodeText(sourceFileOf(declaration), name)
}
