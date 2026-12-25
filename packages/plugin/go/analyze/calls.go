package analyze

import (
	"slices"
	"strconv"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// call evaluates a call or a new expression. Every argument passed to a
// parameter with a declared type has the obligations of that type. The
// result is a value of the callee's declared return type, the result of a
// generic callee mapped from its arguments, or an unanalysed value of its
// type. A call can change any mutable field or array, so it starts a new epoch,
// unless the code of the callee shows that it changes nothing.
func (prover *prover) call(node *shimast.Node) value {
	callee := skipOuter(node.Expression())
	if result, found := prover.specialCall(node, callee); found {
		return result
	}

	receiver := unknownValue()
	if callee.Kind == shimast.KindPropertyAccessExpression || callee.Kind == shimast.KindElementAccessExpression {
		receiver = prover.value(callee.Expression())
		prover.recordChainStart(callee, receiver)
	}

	if result, found := prover.modelledCall(node, callee, receiver); found {
		return result
	}

	argumentNodes := node.Arguments()
	arguments := prover.values(argumentNodes)
	calleeName := nodeText(prover.file, callee)

	resolved := prover.analysedCallee(node, calleeName)
	if resolved.declaration == nil {
		prover.exposeUnanalysed(func() { prover.exposeArguments(arguments) })
		prover.nextEpoch()

		return prover.opaqueOf(node, resolved.reason)
	}

	declaration := resolved.declaration

	if prover.analyzer.changesNothing(node) {
		prover.obligateLent(prover.noLending(node), declaration, calleeName, argumentNodes, arguments)

		return prover.resultOfCall(node, callee, declaration, calleeName, receiver, arguments)
	}

	lent := prover.lendingOf(node, declaration, arguments)
	prover.obligateLent(lent, declaration, calleeName, argumentNodes, arguments)
	prover.obligateArrayChange(node, callee, receiver, arguments)
	prover.nextEpoch()
	prover.lend(lent)

	return prover.resultOfCall(node, callee, declaration, calleeName, receiver, arguments)
}

// resultOfCall is the result of a call of an analysed callee.
func (prover *prover) resultOfCall(
	node, callee, declaration *shimast.Node,
	calleeName string,
	receiver value,
	arguments []value,
) value {
	if result, found := prover.callResult(node, declaration, calleeName, arguments); found {
		return prover.withSplit(result, prover.resultSplit(node, callee, receiver))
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

// modelledCall evaluates a call of a method the prover models: forEach, reduce
// and reduceRight as loops, sort and toSorted as permutations, the methods of
// arrayOperations and of textMethods, and format of Intl.NumberFormat. The
// callback of such a method runs in the call: what it changes is unknown from
// then on.
func (prover *prover) modelledCall(node, callee *shimast.Node, receiver value) (value, bool) {
	if prover.analyzer.isInlinedForEach(node) {
		return prover.forEachLoop(node, callee, receiver), true
	}

	for _, model := range []func(node, callee *shimast.Node, receiver value) (value, bool){
		prover.fold, prover.permutation, prover.arrayOperation, prover.textCall, prover.numberFormat,
	} {
		if result, found := model(node, callee, receiver); found {
			if slices.ContainsFunc(node.Arguments(), prover.analyzer.changesInCallback) {
				prover.nextEpoch()
			}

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
			prover.nextEpoch()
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
		prover.recordChainStart(node, unknownValue())
		prover.walk(node)
		prover.nextEpoch()

		return prover.opaqueOf(node, nodeText(prover.file, node)), true
	}

	return prover.builtin(node, callee)
}

// excludedPackage returns the excluded package that declares a callee, or "".
func (prover *prover) excludedPackage(declaration *shimast.Node) string {
	return prover.analyzer.excludedPackage(declaration)
}

// excludedPackage returns the excluded package whose function a declaration
// declares, or "". The declaration can stand in the types of @types for it.
func (analyzer *Analyzer) excludedPackage(declaration *shimast.Node) string {
	file := sourceFileOf(declaration)
	if file == nil || isStandardLibraryFile(file) {
		return ""
	}

	return analyzer.projectFiles.exclusions.describedBy(file.FileName())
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
	covered := settings.EmptyLength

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
	declared := prover.argumentShape(parameter, argumentNodes[settings.FirstElement].Parent)
	if parameter.AsParameterDeclaration().DotDotDotToken != nil {
		prover.obligateRest(declared, declarationName(parameter), calleeName, argumentNodes, arguments)

		return false
	}

	argumentNode, argument := argumentNodes[settings.FirstElement], arguments[settings.FirstElement]
	name := declarationName(parameter)
	where := place{
		node:      argumentNode,
		target:    target(argumentPrefix+name, ofCallee+calleeName, passesPrefix+name, equalsText),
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
		if prover.analyzer.hasConditions(declared) {
			prover.obligateUnknown(declared, place{
				node:      argumentNodes[settings.FirstElement],
				target:    target(argumentPrefix+name, ofCallee+calleeName, passesPrefix+name, equalsText),
				path:      "",
				condition: nil,
				optional:  false,
			}, "the arguments of "+name)
		}

		return
	}

	for index, argument := range arguments {
		position := name + "[" + strconv.Itoa(index) + "]"
		where := place{
			node:      argumentNodes[index],
			target:    target(argumentPrefix+position, ofCallee+calleeName, passesPrefix+position, equalsText),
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

	// One of the arguments tells more than the condition of its type.
	if result, found := prover.genericResult(node, declaration, calleeName, arguments); found {
		return result, true
	}

	declared := prover.returnedShape(node, returnType)
	if inner, _ := optionalInner(declared); inner.kind == shapeObject || inner.kind == shapeArray ||
		inner.kind == shapeScalar && inner.contract.Predicate != nil {
		return prover.assumeFresh(declared, calleeName+"(...)", node), true
	}

	return unknownValue(), false
}

// returnedShape is the declared type of what a call returns. The text of a split by
// an object can have parts that are undefined.
func (prover *prover) returnedShape(call, returnType *shimast.Node) *shape {
	declared := prover.analyzer.shapeOf(returnType)
	if declared.kind == shapeArray && prover.isSplitByObject(call) {
		return arrayShape(optionalShape(declared.element()))
	}

	return declared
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
