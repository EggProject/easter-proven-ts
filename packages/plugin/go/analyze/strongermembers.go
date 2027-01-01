package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TypeScript lets an object have a weaker type with another mutable name: a function written through
// it stands in the object that the stronger type promises more of
// (https://www.typescriptlang.org/docs/handbook/type-compatibility.html). So a written function also
// fulfils every stronger type of the project that the written object can have.

// functionPlace is a part with a function that has conditions: a member of a type, or what an array or a
// collection holds, which has no name.
type functionPlace struct {
	owner *shimchecker.Type
	asked *shape
}

// heldNamePrefix begins the name of what an array or a collection holds among the function places. No
// member that the project writes has such a name.
const heldNamePrefix = "[] of "

// collectFunctionPlaces finds the parts of the types of the project that hold such a function.
func (analyzer *Analyzer) collectFunctionPlaces() map[string][]functionPlace {
	places := map[string][]functionPlace{}

	for _, file := range analyzer.program.SourceFiles() {
		if analyzer.isProjectFile(file) {
			visitAll(file.AsNode(), func(node *shimast.Node) {
				analyzer.addMemberPlace(places, node)
				analyzer.addHeldPlace(places, node)
			})
		}
	}

	return places
}

// addMemberPlace adds the member that a node declares.
func (analyzer *Analyzer) addMemberPlace(places map[string][]functionPlace, node *shimast.Node) {
	owner := ownerOfMember(node)
	if owner == nil || owner.Kind == shimast.KindObjectLiteralExpression {
		return
	}

	name, known := literalPropertyName(node.Name())
	asked := analyzer.memberFunction(node)

	if !known || asked == nil {
		return
	}

	held := analyzer.checker.GetTypeAtLocation(owner)
	if owner.Kind != shimast.KindTypeLiteral {
		held = shimchecker.Checker_getDeclaredTypeOfSymbol(analyzer.checker, owner.Symbol())
	}

	analyzer.addFunctionPlace(places, name, functionPlace{owner: held, asked: asked})
}

// ownerOfMember is the type, the class or the object literal whose member a node declares, or nil.
func ownerOfMember(node *shimast.Node) *shimast.Node {
	switch node.Kind {
	case shimast.KindPropertySignature, shimast.KindPropertyDeclaration, shimast.KindMethodSignature,
		shimast.KindMethodDeclaration:
		return node.Parent
	case shimast.KindParameter:
		if isParameterProperty(node) {
			return node.Parent.Parent
		}
	default:
	}

	return nil
}

// memberFunction is the type of a member as it is written, or nil when it is not.
func (analyzer *Analyzer) memberFunction(node *shimast.Node) *shape {
	switch {
	case node.Kind == shimast.KindMethodSignature || node.Kind == shimast.KindMethodDeclaration:
		return analyzer.shownFunction(node)
	case node.Type() == nil:
		return nil
	default:
		return analyzer.shapeOf(node.Type())
	}
}

// addHeldPlace adds what an array, a tuple, a Map or a Set holds whose type a node writes.
func (analyzer *Analyzer) addHeldPlace(places map[string][]functionPlace, node *shimast.Node) {
	if !writesContainer(node) {
		return
	}

	written, name := analyzer.shapeOf(node), heldNamePrefix+arrayTypeName
	held := written.members

	switch written.kind {
	case shapeArray, shapeTuple:
	case shapeMap, shapeSet:
		// A Map holds its values last, and its keys are no place that a function is called from.
		name, held = heldNamePrefix+mapTypeName, held[max(len(held)-singleMember, settings.FirstElement):]
	default:
		return
	}

	for _, asked := range held {
		analyzer.addFunctionPlace(
			places, name, functionPlace{owner: analyzer.checker.GetTypeAtLocation(node), asked: asked})
	}
}

// writesContainer reports whether a node writes the type of an array, a tuple, a Map or a Set.
func writesContainer(node *shimast.Node) bool {
	switch node.Kind {
	case shimast.KindArrayType, shimast.KindTupleType:
		return true
	case shimast.KindTypeReference:
		name := node.AsTypeReferenceNode().TypeName

		return name.Kind == shimast.KindIdentifier &&
			slices.Contains(append(collections(), arrayTypeName), name.Text())
	default:
		return false
	}
}

// addFunctionPlace adds a part when it is a function with a condition.
func (analyzer *Analyzer) addFunctionPlace(
	places map[string][]functionPlace, name string, place functionPlace,
) {
	if slices.ContainsFunc(analyzer.calledFunctions(place.asked), analyzer.promisesCondition) {
		places[name] = append(places[name], place)
	}
}

// promisesCondition reports whether a function asks for a condition of what it gets, or promises one of
// what it gives.
func (analyzer *Analyzer) promisesCondition(function *shape) bool {
	result, known := analyzer.functionResult(function)

	return known && analyzer.hasConditions(result) ||
		known && result.promised != nil && analyzer.hasConditions(result.promised) ||
		analyzer.needsCondition(function)
}

// obligateStronger records the obligations of the stronger types for a function that is written into a
// member or an element.
func (prover *prover) obligateStronger(access *shimast.Node, declared []*shape, where place) {
	name, known := prover.analyzer.accessedName(access)
	if !known || prover.analyzer.isArrayReceiver(prover.analyzer.checker.GetTypeAtLocation(access.Expression())) {
		name = heldNamePrefix + arrayTypeName
	}

	prover.obligateStrongerPlaces(name, access.Expression(), declared, where)
}

// obligateStrongerPlaces is obligateStronger for the places of one name in an object. What breaks the type of
// the place itself has its own message.
func (prover *prover) obligateStrongerPlaces(name string, object *shimast.Node, declared []*shape, where place) {
	analyzer, stored := prover.analyzer, storedExpression(where.node)
	if stored == nil || isSpread(stored) || !analyzer.isCallable(stored) || analyzer.startsUnderItsType(object) ||
		slices.ContainsFunc(declared, func(asked *shape) bool {
			return analyzer.newFunctionComparison().storedGap(skipOuter(stored), asked) != ""
		}) {
		return
	}

	shown := analyzer.checker.GetTypeAtLocation(object)

	for _, stronger := range analyzer.memberIndex().functionPlaces()[name] {
		if gap := analyzer.strongerGap(stronger, shown, stored); gap != "" {
			prover.obligateUnknown(stronger.asked, where, gap+" of "+textOfStored(prover.file, stored)+
				" (an object with the stronger type "+analyzer.checker.TypeToString(stronger.owner)+
				" can have this name)")

			return
		}
	}
}

// startsUnderItsType reports whether an expression names a constant that starts with a new object: this object has
// had the type of the constant from the start, so it has no stronger one.
func (analyzer *Analyzer) startsUnderItsType(object *shimast.Node) bool {
	symbol := analyzer.valueSymbol(skipOuter(object))
	if symbol == nil || !isConstant(symbol) || symbol.ValueDeclaration().Initializer() == nil {
		return false
	}

	switch initial := symbol.ValueDeclaration().Initializer(); initial.Kind {
	case shimast.KindArrayLiteralExpression, shimast.KindObjectLiteralExpression:
		return true
	case shimast.KindNewExpression:
		return analyzer.declaredInStandardLibrary(initial)
	default:
		return false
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
