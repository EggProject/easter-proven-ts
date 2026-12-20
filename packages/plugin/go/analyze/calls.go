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
	if result, found := prover.specialCall(node, callee); found {
		return result
	}

	if callee.Kind == shimast.KindPropertyAccessExpression || callee.Kind == shimast.KindElementAccessExpression {
		prover.value(callee.Expression())
	}

	argumentNodes := node.Arguments()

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
	if packageName := prover.excludedPackage(declaration); packageName != "" {
		return prover.opaqueOf(node, calleeName+"(...) from excluded package "+packageName)
	}

	prover.obligateArguments(declaration, calleeName, argumentNodes, arguments)

	if result, found := prover.callResult(node, declaration, calleeName, arguments); found {
		return result
	}

	return prover.opaqueOf(node, nodeText(prover.file, node)+" (its declared type has no contract)")
}

// specialCall evaluates an optional call (not analysed), a Math or Number
// builtin, and values.map(callback) on a tracked array.
func (prover *prover) specialCall(node, callee *shimast.Node) (value, bool) {
	if node.Kind == shimast.KindCallExpression && node.AsCallExpression().QuestionDotToken != nil {
		prover.walk(node)

		return prover.opaqueOf(node, nodeText(prover.file, node)), true
	}

	if result, found := prover.builtin(node, callee); found {
		return result, true
	}

	return prover.arrayMap(node, callee)
}

// excludedPackage returns the excluded package that declares a callee, or "".
func (prover *prover) excludedPackage(declaration *shimast.Node) string {
	file := sourceFileOf(declaration)
	if file == nil {
		return ""
	}

	packageName := prover.analyzer.packageResolver.dependencyPackage(string(file.FileName()))
	if packageName == "" || !prover.analyzer.options.Excluded(packageName) {
		return ""
	}

	return packageName
}

// obligateArguments records an obligation for every argument passed to a
// parameter whose declared type has a contract.
func (prover *prover) obligateArguments(
	declaration *shimast.Node,
	calleeName string,
	argumentNodes []*shimast.Node,
	arguments []value,
) {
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
}

// callResult is the result of a call whose callee declares a contract return
// type, or whose generic result is one of its arguments.
func (prover *prover) callResult(
	node, declaration *shimast.Node,
	calleeName string,
	arguments []value,
) (value, bool) {
	returnType := declaration.Type()
	if returnType == nil || node.Kind != shimast.KindCallExpression {
		return unknownValue(), false
	}

	if contract := prover.analyzer.contractOf(returnType); contract != nil && contract.Predicate != nil {
		result := prover.freshVariable("call:"+calleeName, sortOfPrimitive(contract.Primitive))
		prover.hypotheses = append(prover.hypotheses, smt.ApplyPredicate(contract.Predicate, result))
		prover.hypothesisText = append(prover.hypothesisText, calleeName+"(...): "+contract.Label())

		return scalarValue(result), true
	}

	return prover.genericResult(node, declaration, calleeName, arguments)
}

// numberMethods encodes the Number functions with one argument.
func numberMethods() map[string]func(operand smt.Term) smt.Term {
	return map[string]func(operand smt.Term) smt.Term{
		"isFinite":  smt.IsFinite,
		"isInteger": smt.IsInteger,
		"isNaN":     smt.IsNaN,
	}
}

// builtin encodes the Math functions and Number.isFinite, Number.isInteger
// and Number.isNaN with their exact ECMAScript semantics.
func (prover *prover) builtin(node, callee *shimast.Node) (value, bool) {
	object := prover.builtinObject(node, callee)
	if object == "" {
		return unknownValue(), false
	}

	method := callee.AsPropertyAccessExpression().Name().Text()
	arguments, numbers := prover.numberArguments(node)

	if numbers && object == "Math" {
		if result, encoded := smt.MathCall(method, arguments); encoded {
			return scalarValue(result), true
		}
	}

	if numbers && object == "Number" && len(arguments) == 1 {
		if encode, encoded := numberMethods()[method]; encoded {
			return scalarValue(encode(arguments[0])), true
		}
	}

	return prover.opaqueOf(node, nodeText(prover.file, node)+" (its declared type has no contract)"), true
}

// builtinObject returns the global object (Math or Number) whose method a
// call names, or "".
func (prover *prover) builtinObject(node, callee *shimast.Node) string {
	if node.Kind != shimast.KindCallExpression || callee.Kind != shimast.KindPropertyAccessExpression {
		return ""
	}

	object := skipOuter(callee.AsPropertyAccessExpression().Expression)
	if object.Kind != shimast.KindIdentifier || (object.Text() != "Math" && object.Text() != "Number") ||
		!prover.analyzer.isGlobalLibrary(object) {
		return ""
	}

	return object.Text()
}

// numberArguments evaluates the arguments of a call and reports whether all
// of them are numbers.
func (prover *prover) numberArguments(node *shimast.Node) ([]smt.Term, bool) {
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

	return arguments, numbers
}

// mapCallback returns the callback of values.map(callback) when it is a function
// or arrow expression with one parameter, or nil.
func mapCallback(node, callee *shimast.Node) *shimast.Node {
	if node.Kind != shimast.KindCallExpression || callee.Kind != shimast.KindPropertyAccessExpression ||
		callee.AsPropertyAccessExpression().Name().Text() != "map" || len(node.Arguments()) != 1 {
		return nil
	}

	callback := skipOuter(node.Arguments()[0])
	if (callback.Kind != shimast.KindArrowFunction && callback.Kind != shimast.KindFunctionExpression) ||
		len(callback.Parameters()) != 1 {
		return nil
	}

	return callback
}

// arrayMap handles values.map(callback) on a tracked array, with a callback of one
// parameter. Every element is an argument of the callback (an obligation when
// its parameter has a contract), and every element of the result carries the
// return contract of the callback.
func (prover *prover) arrayMap(node, callee *shimast.Node) (value, bool) {
	callback := mapCallback(node, callee)
	if callback == nil {
		return unknownValue(), false
	}

	signature := prover.analyzer.checker.GetResolvedSignature(node)
	if signature == nil || signature.Declaration() == nil ||
		!isStandardLibraryFile(sourceFileOf(signature.Declaration())) {
		return unknownValue(), false
	}

	source := prover.value(callee.Expression())
	if source.array == nil {
		return untrackedArray(), true
	}

	prover.obligateCallbackParameter(node, callee, callback, source)

	result := &arrayFacts{element: nil, length: source.array.length}

	if returnType := callback.Type(); returnType != nil {
		if contract := prover.analyzer.contractOf(returnType); contract != nil && contract.Predicate != nil {
			result.element = func(element smt.Term) []smt.Term {
				return []smt.Term{smt.ApplyPredicate(contract.Predicate, element)}
			}
		}
	}

	return arrayValue(result), true
}

// obligateCallbackParameter records that every element of source is an
// argument of the map callback.
func (prover *prover) obligateCallbackParameter(node, callee, callback *shimast.Node, source value) {
	parameter := callback.Parameters()[0]

	parameterType := parameter.AsParameterDeclaration().Type
	if parameterType == nil {
		return
	}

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
		return unknownValue(), false
	}

	sort, found := prover.analyzer.sortOfType(node)
	if !found {
		return unknownValue(), false
	}

	sources, known := prover.genericSources(declaration, typeParameter, sort, arguments)
	if !known || len(sources) == 0 {
		return unknownValue(), false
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

// genericSources returns the arguments a generic call can return, or false
// when the type parameter also flows in another way.
func (prover *prover) genericSources(
	declaration *shimast.Node,
	typeParameter *shimast.Symbol,
	sort smt.Sort,
	arguments []value,
) ([]smt.Term, bool) {
	var sources []smt.Term

	for index, parameter := range declaration.Parameters() {
		parameterType := parameter.AsParameterDeclaration().Type
		if parameterType == nil || !mentionsTypeParameter(prover.analyzer, parameterType, typeParameter) {
			continue
		}

		passed, known := genericArguments(prover.analyzer, declaration, parameter, typeParameter, arguments, index)
		if !known {
			return nil, false
		}

		for _, argument := range passed {
			if !argument.scalar || argument.term.Sort != sort {
				return nil, false
			}

			sources = append(sources, argument.term)
		}
	}

	return sources, true
}

// genericArguments returns the arguments passed to a parameter of type T or
// to a rest parameter of type T[], or false when T flows in through a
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

		return arguments[index : index+1], true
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
		if typeNode.Kind == shimast.KindArrayType {
			contract := analyzer.contractOf(typeNode.AsArrayTypeNode().ElementType)
			if contract == nil || contract.Predicate == nil {
				return nil
			}

			return contract
		}

		typeNode = analyzer.unwrapArrayType(typeNode, seen)
	}

	return nil
}

// unwrapArrayType returns the type an annotation stands for on the way to an
// array type: the type inside parentheses or readonly, or the body of a user
// type alias seen for the first time. It returns nil for any other type.
func (analyzer *Analyzer) unwrapArrayType(typeNode *shimast.Node, seen map[*shimast.Node]bool) *shimast.Node {
	switch typeNode.Kind {
	case shimast.KindParenthesizedType:
		return typeNode.AsParenthesizedTypeNode().Type
	case shimast.KindTypeOperator:
		return typeNode.AsTypeOperatorNode().Type
	case shimast.KindTypeReference:
		declaration := typeAliasDeclaration(
			resolveTypeSymbol(analyzer.checker, typeNode.AsTypeReferenceNode().TypeName),
		)
		if declaration == nil || seen[declaration] || analyzer.isLibraryFile(sourceFileOf(declaration)) {
			return nil
		}

		seen[declaration] = true

		return declaration.Type()
	default:
		return nil
	}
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
