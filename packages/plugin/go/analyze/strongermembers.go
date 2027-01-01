package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"
)

// TypeScript lets an object have a weaker type with another mutable name: a function written through
// it stands in the object that the stronger type promises more of
// (https://www.typescriptlang.org/docs/handbook/type-compatibility.html). So a written function also
// fulfils every stronger type of the project that the written object can have.

// functionPlace is a part with a function that has conditions: a member of a type, or the elements of
// an array, which have no name.
type functionPlace struct {
	owner *shimchecker.Type
	asked *shape
}

// elementName is the name of the elements of an array among the function places.
const elementName = "[]"

// collectFunctionPlaces finds the parts of the types of the project that hold such a function.
func (analyzer *Analyzer) collectFunctionPlaces() map[string][]functionPlace {
	places := map[string][]functionPlace{}

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) {
			visitAll(file.AsNode(), func(node *shimast.Node) { analyzer.addFunctionPlace(places, node) })
		}
	}

	return places
}

// addFunctionPlace adds the part that a node declares.
func (analyzer *Analyzer) addFunctionPlace(places map[string][]functionPlace, node *shimast.Node) {
	var written *shimast.Node

	name, owner := elementName, node

	switch node.Kind {
	case shimast.KindPropertySignature, shimast.KindPropertyDeclaration:
		name, _ = literalPropertyName(node.Name())
		owner, written = node.Parent, node.Type()
	case shimast.KindArrayType:
		written = node.AsArrayTypeNode().ElementType
	default:
		return
	}

	if name == "" || written == nil || !analyzer.containsContract(written) {
		return
	}

	asked := analyzer.shapeOf(written)
	if analyzer.hasNoFunctionWithin(asked) {
		return
	}

	held := analyzer.checker.GetTypeAtLocation(owner)
	if owner.Kind != shimast.KindTypeLiteral && owner.Kind != shimast.KindArrayType {
		held = shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, owner.Symbol())
	}

	places[name] = append(places[name], functionPlace{owner: held, asked: asked})
}

// obligateStronger records the obligations of the stronger types for a function that is written into a
// member or an element. What breaks the type of the member itself has its own message.
func (prover *prover) obligateStronger(access *shimast.Node, declared []*shape, where place) {
	analyzer, stored := prover.analyzer, storedExpression(where.node)
	if stored == nil || !analyzer.isCallable(stored) || slices.ContainsFunc(declared, func(asked *shape) bool {
		return analyzer.newFunctionComparison().storedGap(skipOuter(stored), asked) != ""
	}) {
		return
	}

	name, known := analyzer.accessedName(access)
	object := analyzer.checker.GetTypeAtLocation(access.Expression())

	if !known || analyzer.isArrayReceiver(object) {
		name = elementName
	}

	for _, stronger := range analyzer.memberIndex().functionPlaces()[name] {
		if gap := analyzer.strongerGap(stronger, object, stored); gap != "" {
			prover.obligateUnknown(stronger.asked, where, gap+" of "+textOfStored(prover.file, stored)+
				" (an object with the stronger type "+analyzer.checker.TypeToString(stronger.owner)+
				" can have this name)")

			return
		}
	}
}

// strongerGap says what a function lacks for a stronger type that an object can have, or nothing.
func (analyzer *Analyzer) strongerGap(
	stronger functionPlace, object *shimchecker.Type, stored *shimast.Node,
) string {
	if stronger.owner == object || !analyzer.checker.IsTypeAssignableTo(stronger.owner, object) {
		return ""
	}

	return analyzer.newFunctionComparison().storedGap(skipOuter(stored), stronger.asked)
}

// obligateHidden records that the arguments of a call that does not show its function (hiddenCall)
// fulfil the parameters of every function that it can be.
func (prover *prover) obligateHidden(call, callee *shimast.Node) {
	if !prover.analyzer.hidesCallee(callee) {
		return
	}

	asked := prover.analyzer.hiddenCondition()
	if asked == nil {
		return
	}

	text := nodeText(prover.file, callee)
	prover.obligateUnknown(asked, place{
		node:   call,
		target: target(passedArguments, ofCallee+text, passesPrefix+passedArguments, equalsText),
		path:   "", condition: nil, optional: false, written: false,
	}, "the function that "+text+" is")
}

// hiddenCondition is the first type with a condition that a parameter of a hidden function has, or nil.
func (analyzer *Analyzer) hiddenCondition() *shape {
	for _, function := range analyzer.memberIndex().hiddenRuns().functions {
		for _, parameter := range function.Parameters() {
			if parameter.Type() != nil && analyzer.hasConditions(analyzer.shapeOf(parameter.Type())) {
				return analyzer.shapeOf(parameter.Type())
			}
		}
	}

	return nil
}
