package analyze

import (
	"cmp"
	"maps"
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// keptPlace is where a function stores a value so that it outlives the call.
// Without a node the body is not visible, and the strictest rule applies: it
// can store what it gets.
type keptPlace struct {
	file *shimast.SourceFile
	node *shimast.Node
	// unproven is set when the place does not store the value: it is where the
	// analysis can no longer follow it.
	unproven bool
	// elsewhere is set when another function stores the value than those that the
	// type of the receiver shows: it only has the name of the member.
	elsewhere bool
}

// parameterEffect is what a call of a function does with the argument of one
// parameter. An argument with none of these is only read during the call.
type parameterEffect struct {
	// through are the types through which a method changes its receiver.
	through *receiverTypes
	// kept is where the value is stored so that it outlives the call, or nil.
	kept *keptPlace
	// escaped is where something other than the result of the call holds the
	// value afterwards, or nil: kept is also set for a result that holds it.
	escaped *keptPlace
	// awaited is the first await after which the function still uses the value,
	// or nil: the part after it runs when the call has returned its promise.
	awaited *shimast.Node
	// places are the objects that the write can reach, inside the value.
	places writtenPlaces
	// abandoned is set when the promise of the call can be rejected while code
	// that it started still uses the value.
	abandoned bool
	// asserted is set when a type assertion gives the value another type.
	asserted bool
	// gained is set when the value can rely on a condition after such an assertion.
	gained bool
	// loosened is set when the place that keeps the value has a type that
	// allows a write the declared type of the parameter does not, or a type that
	// is not known.
	loosened bool
	// changed is set when the value, or a part of it, can be written, unseen
	// when a method without a visible body can do it through the type of the
	// parameter, and written when a body of the project was seen to do it.
	changed bool
	unseen  bool
	written bool
	// guessed is set when a function that nobody can name can write the value: the
	// functions that can stand there decide (canStrangerWrite).
	guessed bool
	// returned is set when the result of the call can be the value, hold it or
	// be a part of it.
	returned bool
	// thrown is set when the call can throw the value, or an error that holds
	// it.
	thrown bool
	// enclosed is set when the result can be, or hold, a function that captured
	// the value.
	enclosed bool
}

// invisiblePlace is the place of a value given to a body that is not visible.
func invisiblePlace() *keptPlace {
	return &keptPlace{file: nil, node: nil, unproven: false, elsewhere: false}
}

// noEffect is the effect on an argument that is only read.
func noEffect() parameterEffect {
	return parameterEffect{
		kept: nil, awaited: nil, asserted: false, gained: false, loosened: false, changed: false,
		unseen: false, written: false,
		places: "", guessed: false, returned: false, through: nil,
		escaped: nil, thrown: false, enclosed: false, abandoned: false,
	}
}

// anyEffect is the effect of code that is not visible: it can do everything.
func anyEffect() parameterEffect {
	return parameterEffect{
		kept: invisiblePlace(), escaped: invisiblePlace(), awaited: nil, asserted: false, gained: true, loosened: false,
		changed: true, unseen: true, written: false, places: anywhere, guessed: false, through: unknownOwner(),
		returned: true, thrown: true, enclosed: true, abandoned: false,
	}
}

// functionEffects is what a call of a function does: what its caller has to
// know instead of a marker in the signature. Everything but disturbed names
// what the body was seen to do, and the ownership rules report it.
type functionEffects struct {
	// written are the variables of a function around it, and the values without
	// a name, that it can change. variables are those of the modules.
	written   map[*shimast.Symbol]bool
	variables *writtenVariables
	receiver  parameterEffect
	// surrounding is what the call does with the values that its body names and
	// that the code around the function declares.
	surrounding parameterEffect
	// further is the effect on every argument after parameters: a rest
	// parameter gets it, or the object arguments.
	further parameterEffect
	// parameters are the effects on the arguments, in the order of
	// argumentParameters, without a rest parameter.
	parameters []parameterEffect
	// disturbed is what the body does not prove to stay as it is: the prover
	// keeps a fact over a call only when it is not disturbed.
	disturbed disturbance
	// byLibrary is the same when the standard library runs the function: it is
	// asked for where the functions the library hands to it are read, too, so
	// what those do is left out.
	byLibrary disturbance
	// unknown is set when the function runs code the analysis does not see, or
	// changes an object of which it does not know whose it is.
	unknown bool
	// callsBack is set when the function runs a function value or a method
	// without a visible body: code of the project can run there.
	callsBack bool
}

func noEffects(declaration *shimast.Node) *functionEffects {
	return &functionEffects{
		written:    map[*shimast.Symbol]bool{},
		variables:  newWrittenVariables(),
		parameters: make([]parameterEffect, singleParameters(declaration)),
		further:    noEffect(),
		receiver:   noEffect(),
		unknown:    false,
		callsBack:  false,
		disturbed:  noDisturbance(),
		byLibrary:  noDisturbance(),

		surrounding: noEffect(),
	}
}

// singleParameters is how many parameters of a function get one argument:
// all of them but a rest parameter.
func singleParameters(declaration *shimast.Node) int {
	if declaration == nil || isClass(declaration) {
		// The fields of a class get no arguments.
		return settings.EmptyLength
	}

	parameters := argumentParameters(declaration)
	if last := len(parameters) - singleArgument; last >= settings.FirstElement && isRest(parameters[last]) {
		return last
	}

	return len(parameters)
}

func isRest(parameter *shimast.Node) bool {
	return parameter.AsParameterDeclaration().DotDotDotToken != nil
}

// at is the effect on the argument at index.
func (effects *functionEffects) at(index int) parameterEffect {
	if index < len(effects.parameters) {
		return effects.parameters[index]
	}

	return effects.further
}

// on is where the effect on the argument at index is recorded.
func (effects *functionEffects) on(index int) *parameterEffect {
	if index < len(effects.parameters) {
		return &effects.parameters[index]
	}

	return &effects.further
}

// onEveryValue records an effect on the receiver and on every argument.
func (effects *functionEffects) onEveryValue(effect parameterEffect) {
	effects.receiver = effects.receiver.joined(effect)
	effects.onEveryArgument(effect)
}

func (effects *functionEffects) onEveryArgument(effect parameterEffect) {
	for index := range effects.parameters {
		effects.parameters[index] = effects.parameters[index].joined(effect)
	}

	effects.further = effects.further.joined(effect)
}

// onAnyArgument is what a function does with any of its arguments.
func (effects *functionEffects) onAnyArgument() parameterEffect {
	result := effects.further
	for _, effect := range effects.parameters {
		result = result.joined(effect)
	}

	return result
}

// joined is the effect of a call that can have either effect. Of two places
// and of two awaits it names the first in the project (firstPlace), so that
// the message does not depend on the order in which effects are joined. Functions
// that call one another name the first place of the round that found one
// (settle).
func (effect parameterEffect) joined(other parameterEffect) parameterEffect {
	effect = effect.changing(other)
	effect.kept = firstPlace(effect.kept, other.kept)
	effect.escaped = firstPlace(effect.escaped, other.escaped)

	effect.awaited = firstNamed(effect.awaited, other.awaited)
	effect.asserted = effect.asserted || other.asserted
	effect.gained = effect.gained || other.gained
	effect.loosened = effect.loosened || other.loosened
	effect.returned = effect.returned || other.returned
	effect.thrown = effect.thrown || other.thrown
	effect.enclosed = effect.enclosed || other.enclosed

	return effect
}

// changing joins what the two effects do to the value itself.
func (effect parameterEffect) changing(other parameterEffect) parameterEffect {
	effect.abandoned = effect.abandoned || other.abandoned
	effect.changed = effect.changed || other.changed
	effect.unseen = effect.unseen || other.unseen
	effect.written = effect.written || other.written
	effect.places = effect.places.joined(other.places)
	effect.through = effect.through.joined(other.through)
	effect.guessed = effect.guessed || other.guessed

	return effect
}

// firstPlace is the place that comes first: by its rank, then by the path of its file
// and its position in it.
func firstPlace(first, second *keptPlace) *keptPlace {
	switch {
	case first == nil:
		return second
	case second == nil:
		return first
	case first.rank() != second.rank():
		if first.rank() > second.rank() {
			return second
		}

		return first
	case first.node != nil && comesBefore(second.node, first.node):
		return second
	default:
		return first
	}
}

// naming is an effect that names the place where the function that TypeScript resolves stores the
// value, and not one of a function that can only stand in its place, where the two say the same.
func (effect parameterEffect) naming(resolved parameterEffect) parameterEffect {
	effect.kept = resolved.kept.orEqual(effect.kept)
	effect.escaped = resolved.escaped.orEqual(effect.escaped)

	return effect
}

// orEqual is the place, unless the other one ranks before it.
func (place *keptPlace) orEqual(other *keptPlace) *keptPlace {
	if place == nil || other == nil || place.rank() != other.rank() {
		return other
	}

	return place
}

// The ranks of a place: one that stores the value, one where the analysis loses sight
// of it, one of another function that only has the name of the member, and a body that
// is not visible.
const (
	storingPlace = iota
	unprovenPlace
	otherPlace
	hiddenPlace
)

func (place *keptPlace) rank() int {
	switch {
	case place.node == nil:
		return hiddenPlace
	case place.elsewhere:
		return otherPlace
	case place.unproven:
		return unprovenPlace
	default:
		return storingPlace
	}
}

// firstNamed is the first of two nodes in the project; either can be nil.
func firstNamed(node, other *shimast.Node) *shimast.Node {
	if node == nil || other != nil && comesBefore(other, node) {
		return other
	}

	return node
}

// comesBefore reports whether a node stands before another one, by the path
// of the file and the position in it.
func comesBefore(node, other *shimast.Node) bool {
	return comparePlaces(node, other) < settings.EmptyLength
}

// comparePlaces is the one order of the places in the project: the path of the
// file, the start in it, and then the end, because f() and f()() start at one
// place. Nodes that are sorted out of a Go map need all three: with a tie, a
// message would depend on the run.
func comparePlaces(node, other *shimast.Node) int {
	file, otherFile := sourceFileOf(node), sourceFileOf(other)
	if file != otherFile {
		return cmp.Compare(file.FileName(), otherFile.FileName())
	}

	return cmp.Or(cmp.Compare(node.Pos(), other.Pos()), cmp.Compare(node.End(), other.End()))
}

// include adds what a call can do when it can run another function, too.
func (effects *functionEffects) include(other *functionEffects) {
	maps.Copy(effects.written, other.written)
	effects.variables = effects.variables.joinedWith(other.variables)

	for index := len(effects.parameters); index < len(other.parameters); index++ {
		effects.parameters = append(effects.parameters, effects.further)
	}

	for index := range effects.parameters {
		effects.parameters[index] = effects.parameters[index].joined(other.at(index))
	}

	effects.further = effects.further.joined(other.further)
	effects.receiver = effects.receiver.joined(other.receiver)
	effects.surrounding = effects.surrounding.joined(other.surrounding)
	effects.unknown = effects.unknown || other.unknown
	effects.callsBack = effects.callsBack || other.callsBack
	effects.disturbed = effects.disturbed.joined(&other.disturbed)
	effects.byLibrary = effects.byLibrary.joined(&other.byLibrary)
}

// namesPlacesOf names the places of the function that TypeScript resolves (naming).
func (effects *functionEffects) namesPlacesOf(resolved *functionEffects) {
	effects.receiver = effects.receiver.naming(resolved.receiver)
	effects.further = effects.further.naming(resolved.further)

	for index := range effects.parameters {
		effects.parameters[index] = effects.parameters[index].naming(resolved.at(index))
	}
}

func (effects *functionEffects) copied() *functionEffects {
	result := *effects
	result.written = maps.Clone(effects.written)
	result.parameters = slices.Clone(effects.parameters)
	result.disturbed.parameters = slices.Clone(effects.disturbed.parameters)
	result.byLibrary.parameters = slices.Clone(effects.byLibrary.parameters)

	return &result
}

func (effect parameterEffect) equal(other parameterEffect) bool {
	// The types are compared by what they are: each walk makes them anew.
	other.through = cmp.Or(sameTypes(effect.through, other.through), other.through)

	return effect == other
}

// equal compares what a proof and a rule use of two effects. The variables of
// the modules are found when the rounds are over.
func (effects *functionEffects) equal(other *functionEffects) bool {
	return effects.receiver.equal(other.receiver) && effects.further.equal(other.further) &&
		effects.surrounding.equal(other.surrounding) &&
		slices.EqualFunc(effects.parameters, other.parameters, parameterEffect.equal) &&
		effects.unknown == other.unknown && effects.callsBack == other.callsBack &&
		effects.disturbed.equal(&other.disturbed) && effects.byLibrary.equal(&other.byLibrary) &&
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
	round map[*shimast.Node]*functionEffects
	// reached are the functions a round reaches that the search has not seen
	// in the component.
	reached []*shimast.Node
	visits  map[*shimast.Node]*effectsVisit
	// members are the functions of the project that a member can run; nil until
	// the first call of a method.
	members *memberIndex
	// joined and joinedRound are the joined effects of the functions that a
	// member can run: of finished functions, and with the effects of the round
	// before.
	joined      map[joinedKey]*functionEffects
	joinedRound map[joinedKey]*functionEffects
	// asking are the functions, and the members, whose result is being found in
	// a round, each asked for by the one before it. askers are who asked for the
	// effects of a function, or of a member, in the rounds of a component.
	asking []effectsAsker
	askers map[effectsAsker]map[effectsAsker]bool
	// joining are the members whose functions are being joined, with the
	// function that asked for each.
	joining map[joinedKey]*effectsVisit
	// open are the visited functions whose component is not finished.
	open []*effectsVisit
	// walked are the functions whose bodies are being walked, each called by
	// the one before it.
	walked []*effectsVisit
	// unknown are the last effects of a function nobody knows (unknownEffects),
	// made for what the functions of the project do with their this (detached).
	unknown  *functionEffects
	detached parameterEffect
	// unfinished counts the answers that were not final.
	unfinished int
}

// joinedKey is a member that a call can run: by its name alone, or in a value
// of a type, with the declaration TypeScript resolves.
type joinedKey struct {
	resolved *shimast.Node
	// foreign is the type of the value when an object of another kind can stand
	// behind it (foreignMembers), or nil.
	foreign *shimchecker.Type
	// holder is the object that has the member, where the project writes a function into it
	// under a name that is not known, or nil, and apart is set where no other object counts
	// (behindHolder).
	holder *shimast.Node
	member memberKey
	byName bool
	// elsewhere is set for the functions of a name as those that nobody can name
	// (storedElsewhere).
	elsewhere bool
	ofArray   bool
	apart     bool
}

// effectsAsker is who uses an effect of the round before: a function whose body
// is walked, or a member whose functions are joined.
type effectsAsker struct {
	function *shimast.Node
	member   joinedKey
}

func functionAsker(function *shimast.Node) effectsAsker {
	return effectsAsker{function: function, member: joinedKey{
		resolved: nil, foreign: nil, holder: nil, apart: false, byName: false, elsewhere: false, ofArray: false,
		member: memberKey{name: anyName, kind: calledMember},
	}}
}

// joinedOnce joins the effects of the functions a member can run, once for all
// the calls of it: with many functions and many calls, joining them for each
// call takes the square of the time. While a function is not finished, the
// result is that of the round before and is asked again.
func (inference *effectsInference) joinedOnce(key joinedKey, join func() *functionEffects) *functionEffects {
	if known, found := inference.joined[key]; found {
		return known
	}

	if known := inference.joinedBefore(key); known != nil {
		inference.unfinished++

		return known
	}

	before := inference.unfinished
	result := inference.joinedNow(key, join)

	if inference.unfinished == before {
		inference.joined[key] = result
	} else if inference.inRound() {
		inference.joinedRound[key] = result
	}

	return result
}

// joinedBefore is what is known of a member whose functions are not finished:
// the joined effects of the round before, or none while they are being joined.
// Without either it is nil.
func (inference *effectsInference) joinedBefore(key joinedKey) *functionEffects {
	if inference.inRound() {
		inference.asked(effectsAsker{function: nil, member: key})
	}

	if first, joining := inference.joining[key]; joining {
		inference.belongsTo(first)

		return noEffects(key.resolved)
	}

	return inference.joinedRound[key]
}

func (inference *effectsInference) joinedNow(key joinedKey, join func() *functionEffects) *functionEffects {
	if inference.inRound() {
		inference.asking = append(inference.asking, effectsAsker{function: nil, member: key})
		defer func() { inference.asking = inference.asking[:len(inference.asking)-singleArgument] }()
	}

	if len(inference.walked) > settings.EmptyLength {
		inference.joining[key] = inference.walked[len(inference.walked)-singleArgument]
		defer delete(inference.joining, key)
	}

	return join()
}

// inRound reports whether the functions of a component are being walked again.
func (inference *effectsInference) inRound() bool { return len(inference.round) > settings.EmptyLength }

// belongsTo records that the function walked now asks for a member while its
// functions are being joined for an earlier one: it belongs to the component of
// that one, which is walked again when all of its functions are visited.
func (inference *effectsInference) belongsTo(first *effectsVisit) {
	caller := inference.walked[len(inference.walked)-singleArgument]
	caller.lowest = min(caller.lowest, first.position)
	caller.recursive = true
}

// asked records in a round who uses the effects of a function or of a
// member.
func (inference *effectsInference) asked(source effectsAsker) {
	if len(inference.asking) == settings.EmptyLength {
		return
	}

	if inference.askers[source] == nil {
		inference.askers[source] = map[effectsAsker]bool{}
	}

	inference.askers[source][inference.asking[len(inference.asking)-singleArgument]] = true
}

// askersOf are the functions that use an effect that has changed, directly or
// through a member, whose joined result is dropped.
func (inference *effectsInference) askersOf(changed effectsAsker, found map[*shimast.Node]bool) {
	for asker := range inference.askers[changed] {
		if asker.function != nil {
			found[asker.function] = true
		} else if _, joined := inference.joinedRound[asker.member]; joined {
			delete(inference.joinedRound, asker.member)
			inference.askersOf(asker, found)
		}
	}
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
		visits: map[*shimast.Node]*effectsVisit{}, members: nil, open: nil, walked: nil, reached: nil,
		joined: map[joinedKey]*functionEffects{}, joinedRound: map[joinedKey]*functionEffects{},
		joining: map[joinedKey]*effectsVisit{}, unfinished: settings.EmptyLength, asking: nil,
		askers: map[effectsAsker]map[effectsAsker]bool{}, unknown: nil, detached: noEffect(),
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
		inference.asked(functionAsker(declaration))
		inference.unfinished++

		return known
	}

	if !analyzer.visibleBody(declaration) {
		inference.finished[declaration] = analyzer.invisibleEffects(declaration)

		return inference.finished[declaration]
	}

	if len(inference.round) > settings.EmptyLength {
		// Only an effect found in an earlier round leads here. The function
		// belongs to the component from now on: it can call the functions whose
		// effects are not final yet.
		inference.round[declaration] = noEffects(declaration)
		inference.reached = append(inference.reached, declaration)
		inference.asked(functionAsker(declaration))
		inference.unfinished++

		return inference.round[declaration]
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
	inference.unfinished++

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

	component := make([]*shimast.Node, settings.EmptyLength, len(inference.open)-position)

	for _, member := range inference.open[position:] {
		delete(inference.visits, member.declaration)

		// The rounds of another component can have reached and finished it.
		if inference.finished[member.declaration] == nil {
			component = append(component, member.declaration)
		}
	}

	inference.open = inference.open[:position]

	if len(component) == settings.EmptyLength {
		return visit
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
// rounds end. A round walks only the functions that use an effect the round
// before changed: the walk of another one would find the same again, because
// nothing it reads is new.
func (analyzer *Analyzer) finishComponent(component []*shimast.Node) {
	inference := analyzer.effects

	// No function is visited during a round, so there is only one component in
	// its rounds at a time (effectsOf).
	for _, member := range component {
		inference.round[member] = noEffects(member)
	}

	for open := component; len(open) > settings.EmptyLength; {
		open = analyzer.effectsRound(open)
	}

	maps.Copy(inference.finished, inference.round)
	inference.round = map[*shimast.Node]*functionEffects{}
	clear(inference.joinedRound)
	clear(inference.askers)
}

// effectsRound walks some functions with the effects of the round before, and
// returns the functions the next round has to walk.
func (analyzer *Analyzer) effectsRound(open []*shimast.Node) []*shimast.Node {
	inference := analyzer.effects
	changed := map[*shimast.Node]*functionEffects{}

	for _, member := range open {
		before := inference.round[member]
		next := before.copied()

		inference.asking = append(inference.asking, functionAsker(member))

		next.include(analyzer.walkedEffects(member))

		inference.asking = inference.asking[:len(inference.asking)-singleArgument]

		next.settle(before)

		if !before.equal(next) {
			changed[member] = next
		}
	}

	next := map[*shimast.Node]bool{}

	// The effects take part only now: a round reads those of the round before.
	for member, effects := range changed {
		inference.round[member] = effects
		inference.askersOf(functionAsker(member), next)
	}

	for _, member := range inference.reached {
		next[member] = true
	}

	inference.reached = nil

	return slices.SortedFunc(maps.Keys(next), comparePlaces)
}

// settle keeps the places that the round before found, because only a message
// names them, and the variables, which every round adds to. The first place of all
// goes one call further in each round, so that every function of a component
// would be walked as often as there are functions.
func (effects *functionEffects) settle(before *functionEffects) {
	settlePlaces(&effects.receiver, &before.receiver)
	settlePlaces(&effects.further, &before.further)
	settlePlaces(&effects.surrounding, &before.surrounding)

	for index := range before.parameters {
		settlePlaces(&effects.parameters[index], &before.parameters[index])
	}

	before.variables.joins(effects.variables)
	effects.variables = before.variables
}

func settlePlaces(effect, before *parameterEffect) {
	effect.kept = settledPlace(before.kept, effect.kept)
	effect.escaped = settledPlace(before.escaped, effect.escaped)
	effect.awaited = cmp.Or(before.awaited, effect.awaited)
}

// settledPlace is the place found before, unless the new one says something else
// about the value: that it is stored, where before the analysis lost sight of it.
func settledPlace(before, place *keptPlace) *keptPlace {
	if before != nil && (before.node == nil) == (place.node == nil) && before.unproven == place.unproven &&
		before.elsewhere == place.elsewhere {
		return before
	}

	return place
}

// visibleBody reports whether the body of a function of the project is
// known. A decorator can put another function in its place.
func (analyzer *Analyzer) visibleBody(declaration *shimast.Node) bool {
	if isClass(declaration) {
		// It stands for the values of its fields, which run also when a decorator
		// adds other code to them (fieldEffects).
		return analyzer.isProjectFile(sourceFileOf(declaration))
	}

	if declaration.Kind == shimast.KindConstructor {
		return analyzer.isProjectFile(sourceFileOf(declaration)) && !hasDecorator(declaration.Parent) &&
			declaration.Body() != nil
	}

	return shimast.IsFunctionLike(declaration) && declaration.Body() != nil && !isDecorated(declaration) &&
		analyzer.isProjectFile(sourceFileOf(declaration))
}

// isDecorated reports whether a decorator is written on a member of a class
// or on the class.
func isDecorated(member *shimast.Node) bool {
	return member.ModifierFlags()&shimast.ModifierFlagsDecorator != noFlags || isClass(member.Parent) &&
		member.Parent.ModifierFlags()&shimast.ModifierFlagsDecorator != noFlags
}

// walkedEffects reads the effects of a function from its body, with the
// effects known so far of the functions it calls.
func (analyzer *Analyzer) walkedEffects(declaration *shimast.Node) *functionEffects {
	if isClass(declaration) {
		return analyzer.fieldEffects(declaration)
	}

	walker := analyzer.newOwnershipWalker(sourceFileOf(declaration), declaration)
	walker.summary = noEffects(declaration)

	if isGenerator(declaration) {
		// The iterator a generator returns uses the arguments while the caller
		// runs through it.
		held := noEffect()
		held.returned = true
		walker.summary.onEveryValue(held)
	}

	if declaration.Kind == shimast.KindConstructor {
		walker.initializers(declaration.Parent)
	}

	walker.walkFunction(declaration)
	reader := analyzer.groupsOf(declaration)
	walker.summary.disturbed, walker.summary.byLibrary = reader.disturbance(), reader.byLibrary()
	walker.followed(reader)

	return walker.summary
}

// fieldEffects are the effects of the values a class writes into its fields. A
// decorator can add code nobody sees to them.
func (analyzer *Analyzer) fieldEffects(class *shimast.Node) *functionEffects {
	walker := analyzer.newOwnershipWalker(sourceFileOf(class), nil)
	walker.function, walker.summary = class, noEffects(class)
	walker.initializers(class)

	reader := analyzer.groupsOf(class)
	walker.summary.disturbed, walker.summary.byLibrary = reader.disturbance(), reader.byLibrary()
	walker.followed(reader)

	if hasDecorator(class) {
		walker.summary.include(analyzer.invisibleEffects(class))
	}

	return walker.summary
}

// meets adds the fate of a value to the effect on it.
func (walker *ownershipWalker) meets(effect *parameterEffect, fate valueFate) {
	effect.returned = effect.returned || fate.returned
	effect.thrown = effect.thrown || fate.thrown
	effect.enclosed = effect.enclosed || fate.enclosed
	effect.awaited = cmp.Or(effect.awaited, fate.awaited)

	for _, place := range fate.keepers {
		// The walk knows the type of the places it saw, and a function that only has
		// the name of the member counts with its own parameter (strangers).
		effect.loosened = effect.loosened || !place.isGuessed() && !walker.stores[place.node]
		effect.kept = firstPlace(effect.kept, place)
		effect.escaped = firstPlace(effect.escaped, place)
	}
}

// followed adds what the ways of the receiver and of the arguments through the
// body show (fateOf). The walk names only the places it has a rule for; the
// groups count everything they do not know, so a value none of both sees stored
// is proven to be let go.
func (walker *ownershipWalker) followed(reader *groupReader) {
	walker.meets(&walker.summary.receiver, reader.fateOf(reader.receiver))
	walker.meets(&walker.summary.further, reader.fateOf(reader.further))

	for index, group := range reader.parameters {
		walker.meets(walker.summary.on(index), reader.fateOf(group))
	}

	around := reader.fateOf(reader.outside)
	walker.summary.surrounding.returned = around.returned
	walker.summary.surrounding.thrown = around.thrown
	walker.summary.surrounding.enclosed = around.enclosed
}

// isGenerator reports whether a function is declared with function*.
func isGenerator(function *shimast.Node) bool {
	return function.BodyData() != nil && function.BodyData().AsteriskToken != nil
}

// invisibleEffects are the effects of a function whose body is not visible:
// an interface method, an abstract method, a function type, a declaration of
// a package. It may change, store and return what it gets, and runs unknown
// code. A readonly parameter is no exception: TypeScript accepts a function
// with a mutable parameter in the place of one with a readonly parameter. The
// bodies in the project that a declared method can run are known by its name,
// and the function behind any other declaration is not, nor what a decorator
// makes of a body.
func (analyzer *Analyzer) invisibleEffects(declaration *shimast.Node) *functionEffects {
	effects := anyEffects()
	if !isDeclaredMethod(declaration) || declaration.Body() != nil {
		effects.guesses()
	}

	if declaration.Body() == nil {
		effects.receiver.through = analyzer.changeOwners.of(declaration.Parent)
	}

	return effects.withParameters(singleParameters(declaration))
}

// guesses records that a function which nobody can name can run.
func (effects *functionEffects) guesses() {
	effects.further.guessed, effects.receiver.guessed = true, true

	for index := range effects.parameters {
		effects.parameters[index].guessed = true
	}
}

// anyEffects are the effects of a function nobody knows.
func anyEffects() *functionEffects {
	effects := &functionEffects{
		written: map[*shimast.Symbol]bool{}, variables: nil, receiver: noEffect(),
		further: anyEffect(), parameters: nil, disturbed: anyDisturbance(), byLibrary: anyDisturbance(),
		unknown: true, callsBack: true, surrounding: noEffect(),
	}
	effects.receiver.changed, effects.receiver.unseen = true, true
	effects.receiver.through = unknownOwner()

	return effects
}

// withParameters gives a number of parameters the effect on every argument.
func (effects *functionEffects) withParameters(count int) *functionEffects {
	for range count {
		effects.parameters = append(effects.parameters, effects.further)
	}

	return effects
}
