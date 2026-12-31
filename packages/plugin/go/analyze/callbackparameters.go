package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// takenApart describes a name that the pattern of a callback parameter takes from a part that the
// prover does not follow.
const takenApart = " (destructured)"

// bindCallbackParameter binds the parameter of a callback to its argument. The default value is
// evaluated only when it can run: it is proven where the callback is analysed as a function of its
// own.
func (prover *prover) bindCallbackParameter(parameter *shimast.Node, argument value) {
	standard := unknownValue()

	if fallback := parameter.Initializer(); fallback != nil && (argument.mayBeAbsent() || !argument.isKnown()) {
		standard = prover.value(fallback)
		prover.havoc(fallback, defaultLeftOut)
	}

	prover.bindArgument(parameter, argument, standard)
}

// bindArgument binds the name or the pattern of a parameter to its argument, or to the default
// value standard where the argument is undefined.
func (prover *prover) bindArgument(parameter *shimast.Node, argument, standard value) {
	name := parameter.Name()
	given := argument

	if parameter.Initializer() != nil {
		given = prover.givenOr(name, argument, standard)
	}

	if isPattern(name) {
		prover.patternRun(name)
		prover.bindPattern(name, given)
		prover.believeNames(parameter, given)
		prover.patternRun(name)
	} else if symbol := prover.symbolOf(name); symbol != nil {
		prover.state.set(symbol, given)
	}
}

// givenOr is an argument, or the default value of its parameter where the argument is undefined,
// never where it is null.
func (prover *prover) givenOr(name *shimast.Node, argument, standard value) value {
	if argument.isKnown() && !argument.mayBeAbsent() {
		return argument
	}

	if argument.isKnown() {
		present := argument
		present.absent = nil

		if given := mergeValue(*argument.absent, standard, present); given.isKnown() {
			return given
		}
	}

	given := prover.opaqueOf(name, nodeText(prover.file, name)+" (the argument or the default value)")
	given.source = argument.source

	return given
}

// believeNames gives the names of a pattern that takes the argument of a callback apart what their
// declared types say, where bindPattern does not follow them: the argument is proven to have the
// type of the parameter.
func (prover *prover) believeNames(parameter *shimast.Node, argument value) {
	if parameter.Type() == nil || holdsGroups(argument) {
		return
	}

	names, _ := prover.analyzer.patternNames(parameter.Name(), prover.analyzer.receivedShape(parameter))
	for _, bound := range names {
		if !isPattern(bound.name) && !prover.followsName(bound.name, parameter.Name(), argument) {
			prover.believeName(bound)
		}
	}
}

// believeName gives a name of a pattern an undecided value with the facts of its declared type.
func (prover *prover) believeName(bound patternName) {
	symbol, part := prover.symbolOf(bound.name), prover.analyzer.checkedPart(bound)
	if symbol != nil && part != nil {
		text := bound.name.Text()
		prover.state.set(symbol, prover.undecided(prover.assumeFresh(part, text, bound.name), text, takenApart))
	}
}

// followsName reports whether bindPattern binds a name of a pattern to the field of the value.
func (prover *prover) followsName(name, pattern *shimast.Node, taken value) bool {
	element := name.Parent
	if element.Parent != pattern || pattern.Kind != shimast.KindObjectBindingPattern ||
		taken.object == nil || taken.mayBeAbsent() {
		return false
	}

	_, named := prover.analyzer.takenField(element)

	return named
}

// withoutDefault is an element that a callback gets, as an argument whose parameter type it has to
// have, and the condition for this: a default value takes the place of undefined.
func withoutDefault(parameter *shimast.Node, element value) (value, []smt.Term) {
	if parameter.Initializer() == nil || !element.mayBeAbsent() {
		return element, nil
	}

	given := smt.Not(*element.absent)
	element.absent = nil

	return element, []smt.Term{given}
}

// takesPlainFields reports whether every name of a pattern that is the parameter of the callback of a
// forEach stands for a field of an element, which has an object type. Any other pattern stays with the
// function of its own: there each name has the condition of its declared type.
func (analyzer *Analyzer) takesPlainFields(call, callback *shimast.Node) bool {
	for _, parameter := range callback.Parameters() {
		if !isPattern(parameter.Name()) {
			continue
		}

		if parameter.Name().Kind != shimast.KindObjectBindingPattern || !analyzer.givesObjects(call) ||
			slices.ContainsFunc(parameter.Name().Elements(), func(element *shimast.Node) bool {
				_, named := analyzer.takenField(element)

				return !named
			}) {
			return false
		}
	}

	return true
}

// givesObjects reports whether the elements of the array that a method is called on have one object
// type, or are undefined.
func (analyzer *Analyzer) givesObjects(call *shimast.Node) bool {
	receiver := analyzer.checker.GetTypeAtLocation(skipOuter(call.Expression()).Expression())

	element := analyzer.checker.GetNumberIndexType(receiver)
	if element == nil {
		return false
	}

	element = analyzer.checker.GetNonNullableType(element)

	return element.Flags()&shimchecker.TypeFlagsObject != noFlags && !shimchecker.IsTupleType(element) &&
		!shimchecker.Checker_isArrayType(analyzer.checker, element)
}

// exposePatternElements exposes the elements that forEach gives a callback with a pattern: a name
// of it can be a part of an element under a weaker type.
func (prover *prover) exposePatternElements(callback *shimast.Node, receiver value) {
	parameters := callback.Parameters()
	if receiver.array != nil && slices.ContainsFunc(parameters, func(parameter *shimast.Node) bool {
		return isPattern(parameter.Name()) && parameter.Type() != nil
	}) {
		prover.exposeElements(prover.annotatedShape(parameters[settings.FirstElement]), receiver.array)
	}
}

// bindElementParameter binds a callback parameter to an arbitrary element of
// the receiver. A parameter with a declared type gets the obligations of the
// type for the element; when the receiver is not a known array, the
// parameter is a value of its type, which the entry check of the callback
// checks.
func (prover *prover) bindElementParameter(parameter *shimast.Node, receiver value, label, method string) {
	element, facts := prover.iterationElement(receiver, parameter.Name(), label)
	prover.path = append(appendTerm(prover.path), facts...)
	prover.observeValue(label, element)

	if parameter.Type() == nil {
		prover.bindArgument(parameter, element, prover.standsIn(parameter.Initializer()))

		return
	}

	declared, received := prover.analyzer.shapeOf(parameter.Type()), prover.analyzer.receivedShape(parameter)
	text := declarationName(parameter)
	standard := prover.obligateDefault(parameter.Initializer(), received, parameterStep+text)
	argument, given := withoutDefault(parameter, element)
	prover.obligateShape(declared, argument, place{
		node:      parameter,
		target:    target(argumentPrefix+text, " of the "+method+" callback", passesPrefix+text, equalsText),
		path:      "",
		condition: given,
		optional:  false,
		written:   false,
	})

	if receiver.array == nil {
		element = prover.assumeFresh(received, text, parameter.Name())
		if receiver.source != nil {
			prover.exposeSourceTo(declared, receiver.source)
			element.source = receiver.source
		}
	}

	if isPattern(parameter.Name()) {
		prover.exposeTo(declared, standard)
	}

	prover.bindArgument(parameter, element, standard)
}
