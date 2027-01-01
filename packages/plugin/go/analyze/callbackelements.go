package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// What TypeScript infers for a new list has lost the conditions that its elements keep, so a callback
// that asks for them is not proven with types alone: the elements themselves have to fulfil them.

// givenArguments are the arguments of a call, and the array whose method is called, or nil.
type givenArguments struct {
	call      *shimast.Node
	array     *arrayHandle
	arguments []value
}

func argumentsGiven(call *shimast.Node, receiver value, arguments []value) *givenArguments {
	given := &givenArguments{call: call, array: receiver.array, arguments: arguments}
	if receiver.mayBeAbsent() {
		given.array = nil
	}

	return given
}

// isGiving reports whether the callee of a call gets its arguments now.
func (prover *prover) isGiving(call *shimast.Node) bool {
	return prover.given != nil && prover.given.call == call
}

// obligateCallbackElements records that the elements of the array whose method is called have the
// types of the callback parameters that get them, and adds these types to what the type parameter of
// the array stands for.
func (prover *prover) obligateCallbackElements(
	stands map[*shimast.Symbol]*shape, parameter, argument *shimast.Node,
) {
	callback, asked := prover.analyzer.functionValue(argument), parameter.Type()
	if !prover.isGiving(callOfArgument(argument)) || prover.given.array == nil || callback == nil ||
		asked.Kind != shimast.KindFunctionType {
		return
	}

	taken, passed := argumentParameters(callback), argumentParameters(asked)
	method := declarationName(parameter.Parent)

	for index, given := range passed[:min(len(taken), len(passed))] {
		if !hasOneType(taken[index]) {
			return
		}

		element, wanted := prover.typeNameOf(given), prover.analyzer.shapeOf(taken[index].Type())
		if prover.leavesOpen(stands[element], wanted) {
			prover.obligateGivenElement(
				taken[index], argument, prover.given.array, prover.callbackEpoch(argument), method)
			prover.obligateGivenFunctions(stands[element], wanted, taken[index], argument, method)

			stands[element] = prover.analyzer.intersectionOf([]*shape{stands[element], wanted})
		}
	}
}

// obligateGivenFunctions records that the functions in the elements of an array fulfil the type of the
// parameter that gets them: their values alone do not show it.
func (prover *prover) obligateGivenFunctions(element, wanted *shape, parameter, argument *shimast.Node, method string) {
	if gap := prover.analyzer.newFunctionComparison().functionGap(element, wanted); gap != "" {
		prover.obligateUnknown(wanted, startPlace(parameter, argument, method), gap+" of the elements")
	}
}

// leavesOpen reports whether the type of the elements of an array is known, but does not show that
// they fulfil the type of a parameter.
func (prover *prover) leavesOpen(element, wanted *shape) bool {
	return element != nil && prover.analyzer.newFunctionComparison().valueGap(element, wanted) != ""
}

// typeNameOf is the name that is the whole type of a parameter, or nil.
func (prover *prover) typeNameOf(parameter *shimast.Node) *shimast.Symbol {
	if parameter.Type() == nil || parameter.Type().Kind != shimast.KindTypeReference {
		return nil
	}

	return prover.analyzer.checker.GetSymbolAtLocation(parameter.Type().AsTypeReferenceNode().TypeName)
}

// foldCall is a call of reduce or reduceRight with the type that its callback declares for what it
// has gathered.
type foldCall struct {
	// parameter takes the callback in the declaration that has a type parameter of its own for what
	// is gathered, which is symbol. TypeScript can choose the one that gives it the type of the elements.
	parameter *shimast.Node
	symbol    *shimast.Symbol
	callback  *shimast.Node
}

// foldOf is the call of reduce or reduceRight that an argument is the callback of, or nil.
func (prover *prover) foldOf(call, callee, argument *shimast.Node) *foldCall {
	if !isFold(call, callee) || !prover.isGiving(call) ||
		prover.given.array == nil && len(call.Arguments()) <= initialValueArgument {
		return nil
	}

	callback := prover.analyzer.functionValue(argument)
	if gathered := firstParameter(callback); gathered == nil || !hasOneType(gathered) {
		return nil
	}

	general := slices.IndexFunc(callee.Parent.Members(), func(member *shimast.Node) bool {
		return member.Kind == shimast.KindMethodSignature && len(member.TypeParameters()) > settings.EmptyLength &&
			declarationName(member) == declarationName(callee)
	})
	if general < settings.EmptyLength {
		return nil
	}

	declaration := callee.Parent.Members()[general]

	return &foldCall{
		parameter: declaration.Parameters()[settings.FirstElement], callback: callback,
		symbol: declaration.TypeParameters()[settings.FirstElement].Symbol(),
	}
}

// isFold reports whether a call is one of reduce or reduceRight of the standard library which writes
// no type for what is gathered.
func isFold(call, callee *shimast.Node) bool {
	return callee.Kind == shimast.KindMethodSignature && isStandardLibraryFile(sourceFileOf(callee)) &&
		slices.Contains([]string{reduceMethod, reduceRightMethod}, declarationName(callee)) &&
		call.Kind == shimast.KindCallExpression && len(call.TypeArguments()) == settings.EmptyLength &&
		!slices.ContainsFunc(call.Arguments(), isSpread)
}

// hasOneType reports whether a parameter takes one argument, whose type it states.
func hasOneType(parameter *shimast.Node) bool {
	return parameter.Type() != nil && !isRestParameter(parameter)
}

// obligateStart records that what a fold starts with has the type of the parameter that gets it, and
// gives that type. What the callback gives back has to have it too, which the comparison of the
// callback shows.
func (prover *prover) obligateStart(fold *foldCall, argument *shimast.Node) *shape {
	gathered, given := firstParameter(fold.callback), prover.given
	method, declared := declarationName(fold.parameter.Parent), prover.analyzer.shapeOf(gathered.Type())

	if len(given.arguments) <= initialValueArgument {
		prover.obligateGivenElement(gathered, argument, given.array, prover.callbackEpoch(argument), method)
		prover.exposeStart(fold, unknownValue())

		return declared
	}

	start := given.arguments[initialValueArgument]
	prover.exposeStart(fold, start)
	prover.obligateShape(
		declared, start, startPlace(gathered, given.call.Arguments()[initialValueArgument], method))

	return declared
}

// exposeStart exposes what a fold starts with and the elements to the callback, which is code that the
// prover analyses, although the library calls it.
func (prover *prover) exposeStart(fold *foldCall, start value) {
	if prover.analyzer.leavesArgumentsAlone(fold.callback) {
		return
	}

	previous := prover.exposingUnanalysed
	prover.exposingUnanalysed = false

	prover.exposeGathered(fold.callback, start, prover.given.array)

	prover.exposingUnanalysed = previous
}
