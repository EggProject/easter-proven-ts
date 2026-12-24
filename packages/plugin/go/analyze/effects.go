package analyze

import (
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// keptPlace is where a function stores a value so that it outlives the call.
// Without a node the body is not visible, and the strictest rule applies: it
// can store what it gets.
type keptPlace struct {
	file *shimast.SourceFile
	node *shimast.Node
}

// parameterEffect is what a call of a function does with the argument of one
// parameter. An argument with none of these is only read during the call.
type parameterEffect struct {
	// kept is where the value is stored so that it outlives the call, or nil.
	kept *keptPlace
	// awaited is the first await after which the function still uses the value,
	// or nil: the part after it runs when the call has returned its promise.
	awaited *shimast.Node
	// asserted is set when a type assertion gives the value another type.
	asserted bool
	// changed is set when the value, or a part of it, can be written.
	changed bool
	// returned is set when the result of the call can be the value, hold it or
	// be a part of it.
	returned bool
}

// functionEffects is what a call of a function does: what its caller has to
// know instead of a marker in the signature.
type functionEffects struct {
	// written are the variables declared outside the function that it can
	// change.
	written map[*shimast.Symbol]bool
	// parameters are the effects on the arguments, in the order of
	// argumentParameters.
	parameters []parameterEffect
	receiver   parameterEffect
	// unknown is set when the function runs code the analysis does not see, or
	// changes an object of which it does not know whose it is.
	unknown bool
	// callsBack is set when the function runs a function value or a method
	// without a visible body: code of the project can run there.
	callsBack bool
	// throws is set when the call can end with an exception.
	throws bool
}

func noEffects(declaration *shimast.Node) *functionEffects {
	return &functionEffects{
		written:    map[*shimast.Symbol]bool{},
		parameters: make([]parameterEffect, len(argumentParameters(declaration))),
		receiver:   parameterEffect{kept: nil, awaited: nil, asserted: false, changed: false, returned: false},
		unknown:    false,
		callsBack:  false,
		throws:     false,
	}
}

// changesOnlyParameters reports whether a call can change nothing but its
// arguments.
func (effects *functionEffects) changesOnlyParameters() bool {
	return !effects.unknown && !effects.receiver.changed && len(effects.written) == settings.EmptyLength
}

// changesNothing reports whether a call can change no object at all.
func (effects *functionEffects) changesNothing() bool {
	return effects.changesOnlyParameters() &&
		!slices.ContainsFunc(effects.parameters, func(effect parameterEffect) bool { return effect.changed })
}

// at is the effect on the argument at index: the effect of the rest
// parameter for every argument from its position on.
func (effects *functionEffects) at(index int) parameterEffect {
	if len(effects.parameters) == settings.EmptyLength {
		return parameterEffect{kept: nil, awaited: nil, asserted: false, changed: false, returned: false}
	}

	return effects.parameters[min(index, len(effects.parameters)-singleArgument)]
}

// joined is the effect of a call that can have either effect. The place and
// the await of the first are kept, so that the message does not depend on how
// often two effects are joined.
func (effect parameterEffect) joined(other parameterEffect) parameterEffect {
	if effect.kept == nil {
		effect.kept = other.kept
	}

	if effect.awaited == nil {
		effect.awaited = other.awaited
	}

	effect.asserted = effect.asserted || other.asserted
	effect.changed = effect.changed || other.changed
	effect.returned = effect.returned || other.returned

	return effect
}

// joined is what a call does that can run either function. The parameters are
// those of the first: a method has at most the parameters of the method it
// stands in for, and a parameter only the second has gets no argument.
func (effects *functionEffects) joined(other *functionEffects) *functionEffects {
	result := *effects
	result.written = maps.Clone(effects.written)
	maps.Copy(result.written, other.written)

	result.parameters = slices.Clone(effects.parameters)
	for index := range result.parameters {
		if index < len(other.parameters) {
			result.parameters[index] = result.parameters[index].joined(other.parameters[index])
		}
	}

	result.receiver = effects.receiver.joined(other.receiver)
	result.unknown = effects.unknown || other.unknown
	result.callsBack = effects.callsBack || other.callsBack
	result.throws = effects.throws || other.throws

	return &result
}

func (effects *functionEffects) equal(other *functionEffects) bool {
	return effects.receiver == other.receiver && slices.Equal(effects.parameters, other.parameters) &&
		effects.unknown == other.unknown && effects.callsBack == other.callsBack && effects.throws == other.throws &&
		maps.Equal(effects.written, other.written)
}

// effectsInference finds the effects of every function a call can run. The
// functions that call one another are a strongly connected component of the
// call graph (Tarjan). Components are finished from the callee to the caller,
// and inside one every function starts without an effect and is walked again
// with the effects the round before found, until a round finds nothing new.
// The effects of a round come only from the round before, so the result does
// not depend on the order of the files or of the declarations.
type effectsInference struct {
	finished map[*shimast.Node]*functionEffects
	// round are the effects the round before found, of the functions of the
	// component being finished.
	round  map[*shimast.Node]*functionEffects
	visits map[*shimast.Node]*effectsVisit
	// members are the functions of the project by the name of the member they
	// implement; nil until the first call of a method.
	members map[string][]memberFunction
	// open are the visited functions whose component is not finished.
	open []*effectsVisit
	// walked are the functions whose bodies are being walked, each called by
	// the one before it.
	walked []*effectsVisit
}

// effectsVisit is a function the search has reached and whose component is
// not finished.
type effectsVisit struct {
	declaration *shimast.Node
	position    int
	// lowest is the lowest position of an open function it reaches.
	lowest int
	// recursive is set when the function calls itself.
	recursive bool
}

func newEffectsInference() *effectsInference {
	return &effectsInference{
		finished: map[*shimast.Node]*functionEffects{}, round: map[*shimast.Node]*functionEffects{},
		visits: map[*shimast.Node]*effectsVisit{}, members: nil, open: nil, walked: nil,
	}
}

// effectsOf is what a call of a function does: read from its body where the
// body is visible, everything its types allow otherwise.
func (analyzer *Analyzer) effectsOf(declaration *shimast.Node) *functionEffects {
	inference := analyzer.effects
	if known, found := inference.finished[declaration]; found {
		return known
	}

	if known, found := inference.round[declaration]; found {
		return known
	}

	if !analyzer.visibleBody(declaration) {
		inference.finished[declaration] = analyzer.invisibleEffects(declaration)

		return inference.finished[declaration]
	}

	visit, open := inference.visits[declaration]
	if !open {
		visit = analyzer.visitEffects(declaration)
	}

	if known, found := inference.finished[declaration]; found {
		return known
	}

	caller := inference.walked[len(inference.walked)-singleArgument]
	caller.lowest = min(caller.lowest, visit.lowest)
	caller.recursive = caller.recursive || caller == visit

	return noEffects(declaration)
}

// visitEffects walks a function the search reaches for the first time, and
// finishes its component when the function is the first of it.
func (analyzer *Analyzer) visitEffects(declaration *shimast.Node) *effectsVisit {
	inference := analyzer.effects
	position := len(inference.open)
	visit := &effectsVisit{declaration: declaration, position: position, lowest: position, recursive: false}

	inference.visits[declaration] = visit
	inference.open = append(inference.open, visit)
	inference.walked = append(inference.walked, visit)
	found := analyzer.walkedEffects(declaration)
	inference.walked = inference.walked[:len(inference.walked)-singleArgument]

	if visit.lowest != position {
		return visit
	}

	component := slices.Clone(inference.open[position:])
	inference.open = inference.open[:position]

	for _, member := range component {
		delete(inference.visits, member.declaration)
	}

	if len(component) == singleArgument && !visit.recursive {
		inference.finished[declaration] = found
	} else {
		analyzer.finishComponent(component)
	}

	return visit
}

// finishComponent walks the functions of a component until a round finds no
// new effect. Every effect only grows and there are finitely many, so the
// rounds end.
func (analyzer *Analyzer) finishComponent(component []*effectsVisit) {
	inference := analyzer.effects

	// The component of a function called by a component being finished is
	// finished itself, so there is only one round at a time.
	for _, member := range component {
		inference.round[member.declaration] = noEffects(member.declaration)
	}

	for changed := true; changed; {
		changed = false
		next := make(map[*shimast.Node]*functionEffects, len(component))

		for _, member := range component {
			before := inference.round[member.declaration]
			next[member.declaration] = before.joined(analyzer.walkedEffects(member.declaration))
			changed = changed || !before.equal(next[member.declaration])
		}

		inference.round = next
	}

	maps.Copy(inference.finished, inference.round)
	inference.round = map[*shimast.Node]*functionEffects{}
}

// visibleBody reports whether the body of a function of the project is
// known.
func (analyzer *Analyzer) visibleBody(declaration *shimast.Node) bool {
	return shimast.IsFunctionLike(declaration) && declaration.Body() != nil &&
		analyzer.isProjectFile(sourceFileOf(declaration))
}

// walkedEffects reads the effects of a function from its body, with the
// effects known so far of the functions it calls.
func (analyzer *Analyzer) walkedEffects(declaration *shimast.Node) *functionEffects {
	walker := analyzer.newOwnershipWalker(sourceFileOf(declaration), declaration)
	walker.summary = noEffects(declaration)

	if isGenerator(declaration) {
		// The iterator a generator returns uses the arguments while the caller
		// runs through it.
		walker.summary.receiver.returned = true
		for index := range walker.summary.parameters {
			walker.summary.parameters[index].returned = true
		}
	}

	if declaration.Kind == shimast.KindConstructor {
		walker.initializers(declaration.Parent)
	}

	walker.walkFunction(declaration)

	return walker.summary
}

// isGenerator reports whether a function is declared with function*.
func isGenerator(function *shimast.Node) bool {
	return function.BodyData() != nil && function.BodyData().AsteriskToken != nil
}

// invisibleEffects are the effects of a function whose body is not visible:
// an interface method, an abstract method, a function type, a declaration of
// a package. It may change, store and return what it gets, and runs unknown
// code. Through a deeply readonly parameter it cannot change the argument.
func (analyzer *Analyzer) invisibleEffects(declaration *shimast.Node) *functionEffects {
	effects := noEffects(declaration)
	effects.unknown, effects.callsBack, effects.throws = true, true, true
	effects.receiver.changed = true

	for index, parameter := range argumentParameters(declaration) {
		effects.parameters[index] = parameterEffect{
			kept: &keptPlace{file: nil, node: nil}, awaited: nil, asserted: true,
			changed: !analyzer.readonlyParameter(parameter), returned: true,
		}
	}

	return effects
}
