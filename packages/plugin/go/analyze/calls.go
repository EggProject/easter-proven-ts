package analyze

import (
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// call evaluates a call or a new expression. Every argument passed to a
// parameter with a declared type has the obligations of that type. The
// result is a value of the callee's declared return type, the result of a
// generic callee mapped from its arguments, or an unanalysed value of its
// type. A call can change any mutable field or array, so it starts a new epoch.
func (prover *prover) call(node *shimast.Node) value {
	callee := skipOuter(node.Expression())
	if result, found := prover.specialCall(node, callee); found {
		return result
	}

	receiver := unknownValue()
	if callee.Kind == shimast.KindPropertyAccessExpression || callee.Kind == shimast.KindElementAccessExpression {
		receiver = prover.value(callee.Expression())
	}

	if result, found := prover.modelledArrayCall(node, callee, receiver); found {
		return result
	}

	argumentNodes := node.Arguments()
	arguments := prover.values(argumentNodes)
	calleeName := nodeText(prover.file, callee)

	resolved := prover.analysedCallee(node, calleeName)
	if resolved.declaration == nil {
		prover.exposeUnanalysed(func() { prover.exposeArguments(arguments) })
		prover.epoch++

		return prover.opaqueOf(node, resolved.reason)
	}

	declaration := resolved.declaration

	lent := prover.lendingOf(node, declaration, arguments)
	prover.obligateLent(lent, declaration, calleeName, argumentNodes, arguments)
	prover.obligateArrayChange(node, callee, receiver, arguments)
	prover.epoch++
	prover.lend(lent)

	if result, found := prover.callResult(node, declaration, calleeName, arguments); found {
		return result
	}

	return prover.opaqueOf(node, nodeText(prover.file, node)+" (its declared type has no contract)")
}

// obligateLent records the obligations of the arguments of an analysed
// callee; the arguments whose facts its parameter types give after the call
// are not exposed. A callee of the standard library or another declaration
// file is code the prover does not analyse: it can change what it gets.
func (prover *prover) obligateLent(
	lent lending,
	declaration *shimast.Node,
	calleeName string,
	argumentNodes []*shimast.Node,
	arguments []value,
) {
	prover.lending = lent.identities

	if prover.analyzer.isProjectFile(sourceFileOf(declaration)) {
		prover.obligateArguments(declaration, calleeName, argumentNodes, arguments)
	} else {
		prover.exposeUnanalysed(func() { prover.obligateArguments(declaration, calleeName, argumentNodes, arguments) })
	}

	prover.lending = nil
}

// modelledArrayCall evaluates a call of an array method the prover models:
// forEach, reduce and reduceRight as loops, sort and toSorted as
// permutations, and the methods of arrayOperations.
func (prover *prover) modelledArrayCall(node, callee *shimast.Node, receiver value) (value, bool) {
	if prover.analyzer.isInlinedForEach(node) {
		return prover.forEachLoop(node, callee, receiver), true
	}

	for _, model := range []func(node, callee *shimast.Node, receiver value) (value, bool){
		prover.fold, prover.permutation, prover.arrayOperation,
	} {
		if result, found := model(node, callee, receiver); found {
			return result, true
		}
	}

	return unknownValue(), false
}

// resolvedCallee is the declaration a call resolves to, or nil and why the
// call is not analysed.
type resolvedCallee struct {
	declaration *shimast.Node
	reason      string
}

// analysedCallee resolves the declaration of a call: nil when the call is
// unresolved or calls into an excluded package.
func (prover *prover) analysedCallee(node *shimast.Node, calleeName string) resolvedCallee {
	signature := prover.analyzer.checker.GetResolvedSignature(node)
	if signature == nil || signature.Declaration() == nil {
		return resolvedCallee{declaration: nil, reason: nodeText(prover.file, node) + " (unresolved call)"}
	}

	declaration := signature.Declaration()
	if packageName := prover.excludedPackage(declaration); packageName != "" {
		return resolvedCallee{declaration: nil, reason: calleeName + "(...) from excluded package " + packageName}
	}

	return resolvedCallee{declaration: declaration, reason: ""}
}

// values evaluates expressions in order.
// The elements of a spread argument are passed where the callee can change
// them, so the spread array is exposed.
func (prover *prover) values(nodes []*shimast.Node) []value {
	evaluated := make([]value, len(nodes))

	for index, node := range nodes {
		if node.Kind == shimast.KindSpreadElement {
			spread := prover.value(node.Expression())
			prover.exposeUnanalysed(func() { prover.exposeTo(anythingShape(), spread) })
			prover.epoch++
			evaluated[index] = prover.opaqueOf(node, nodeText(prover.file, node))

			continue
		}

		evaluated[index] = prover.value(node)
	}

	return evaluated
}

// specialCall evaluates an optional call (not analysed) and a Math or Number
// builtin.
func (prover *prover) specialCall(node, callee *shimast.Node) (value, bool) {
	if node.Kind == shimast.KindCallExpression && node.AsCallExpression().QuestionDotToken != nil {
		prover.walk(node)
		prover.epoch++

		return prover.opaqueOf(node, nodeText(prover.file, node)), true
	}

	return prover.builtin(node, callee)
}

// excludedPackage returns the excluded package that declares a callee, or "".
func (prover *prover) excludedPackage(declaration *shimast.Node) string {
	return prover.analyzer.excludedPackage(declaration)
}

// excludedPackage returns the excluded package that declares a callee, or "".
func (analyzer *Analyzer) excludedPackage(declaration *shimast.Node) string {
	file := sourceFileOf(declaration)
	if file == nil {
		return ""
	}

	packageName := analyzer.packageResolver.dependencyPackage(string(file.FileName()))
	if packageName == "" || !analyzer.options.Excluded(packageName) {
		return ""
	}

	return packageName
}

// obligateArguments records the obligations of every argument passed to a
// parameter with a declared type. The arguments of a rest parameter are its
// elements.
func (prover *prover) obligateArguments(
	declaration *shimast.Node,
	calleeName string,
	argumentNodes []*shimast.Node,
	arguments []value,
) {
	covered := emptyLength

	for index, parameter := range argumentParameters(declaration) {
		if index >= len(arguments) || parameter.Type() == nil {
			break
		}

		if !prover.obligateArgument(parameter, calleeName, argumentNodes[index:], arguments[index:]) {
			covered = len(arguments)

			break
		}

		covered = index + singleArgument
	}

	prover.exposeArguments(arguments[covered:])
}

// exposeArguments exposes arguments passed to a callee the prover does not
// analyse, to a parameter without a declared type or to no parameter: the
// callee can change them through any type.
func (prover *prover) exposeArguments(arguments []value) {
	for _, argument := range arguments {
		prover.exposeTo(anythingShape(), argument)
	}
}

// obligateArgument records the obligations of the first of the remaining
// arguments, or of all of them for a rest parameter. It reports false when
// no later parameter gets an argument: after a rest parameter, and after a
// spread argument, whose elements have positions that are not known.
func (prover *prover) obligateArgument(
	parameter *shimast.Node,
	calleeName string,
	argumentNodes []*shimast.Node,
	arguments []value,
) bool {
	declared := prover.analyzer.shapeOf(parameter.Type())
	if parameter.AsParameterDeclaration().DotDotDotToken != nil {
		prover.obligateRest(declared, declarationName(parameter), calleeName, argumentNodes, arguments)

		return false
	}

	argumentNode, argument := argumentNodes[firstElement], arguments[firstElement]
	name := declarationName(parameter)
	where := place{
		node:      argumentNode,
		target:    target("argument "+name, " of "+calleeName, "passes "+name, equalsText),
		path:      "",
		condition: nil,
		optional:  parameter.QuestionToken() != nil || parameter.Initializer() != nil,
	}

	if argumentNode.Kind != shimast.KindSpreadElement {
		prover.obligateShape(declared, argument, where)

		return true
	}

	if prover.analyzer.hasConditions(declared) {
		prover.obligateUnknown(declared, where, "the elements of "+nodeText(prover.file, argumentNode))
	}

	return false
}

// obligateRest records the obligations of the arguments of a rest
// parameter: each argument is an element, a spread argument is an array.
func (prover *prover) obligateRest(
	declared *shape,
	name, calleeName string,
	argumentNodes []*shimast.Node,
	arguments []value,
) {
	if declared.kind != shapeArray {
		return
	}

	for index, argument := range arguments {
		position := name + "[" + strconv.Itoa(index) + "]"
		where := place{
			node:      argumentNodes[index],
			target:    target("argument "+position, " of "+calleeName, "passes "+position, equalsText),
			path:      "",
			condition: nil,
			optional:  false,
		}

		if argumentNodes[index].Kind == shimast.KindSpreadElement {
			prover.obligateShape(declared, argument, where)
		} else {
			prover.obligateShape(declared.element(), argument, where)
		}
	}
}

// callResult is the result of a call whose callee declares a return type
// with conditions, or whose generic result is one of its arguments.
func (prover *prover) callResult(
	node, declaration *shimast.Node,
	calleeName string,
	arguments []value,
) (value, bool) {
	returnType := declaration.Type()
	if returnType == nil || node.Kind != shimast.KindCallExpression {
		return unknownValue(), false
	}

	declared := prover.analyzer.shapeOf(returnType)
	if inner, _ := optionalInner(declared); inner.kind == shapeObject || inner.kind == shapeArray ||
		inner.kind == shapeScalar && inner.contract.Predicate != nil {
		return prover.assumeFresh(declared, calleeName+"(...)", node), true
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

	if numbers {
		if result, encoded := builtinCall(object, method, arguments); encoded {
			return scalarValue(result), true
		}
	}

	return prover.opaqueOf(node, nodeText(prover.file, node)+" (its declared type has no contract)"), true
}

// builtinCall encodes a call of a method of Math or Number on numbers.
func builtinCall(object, method string, arguments []smt.Term) (smt.Term, bool) {
	if object == mathObject {
		return smt.MathCall(method, arguments)
	}

	encode, encoded := numberMethods()[method]
	if !encoded || len(arguments) != singleArgument {
		var none smt.Term

		return none, false
	}

	return encode(arguments[firstElement]), true
}

// builtinObject returns the global object (Math or Number) whose method a
// call names, or "".
func (prover *prover) builtinObject(node, callee *shimast.Node) string {
	if node.Kind != shimast.KindCallExpression || callee.Kind != shimast.KindPropertyAccessExpression {
		return ""
	}

	object := skipOuter(callee.AsPropertyAccessExpression().Expression)
	if object.Kind != shimast.KindIdentifier || (object.Text() != mathObject && object.Text() != numberObject) ||
		!prover.analyzer.isGlobalLibrary(object) {
		return ""
	}

	return object.Text()
}

// numberArguments evaluates the arguments of a call and reports whether all
// of them are numbers.
func (prover *prover) numberArguments(node *shimast.Node) ([]smt.Term, bool) {
	arguments := make([]smt.Term, emptyLength, len(node.Arguments()))
	numbers := true

	for _, argument := range node.Arguments() {
		current := prover.value(argument)
		if !current.isScalar() || current.term.Sort != smt.Float || argument.Kind == shimast.KindSpreadElement {
			numbers = false

			continue
		}

		arguments = append(arguments, current.term)
	}

	return arguments, numbers
}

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
	if !known || len(sources) == emptyLength {
		return unknownValue(), false
	}

	result := prover.freshVariable(sort)

	options := make([]smt.Term, emptyLength, len(sources))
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
	terms := make([]smt.Term, emptyLength, len(values))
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
