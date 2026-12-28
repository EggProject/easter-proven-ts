package analyze

import (
	"cmp"
	"slices"
	"strings"

	shimast "github.com/microsoft/typescript-go/shim/ast"
	shimchecker "github.com/microsoft/typescript-go/shim/checker"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/diagnostic"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// holderKind is who holds a value a function uses: the function itself (a
// variable it declares, or a parameter, also this in a method, which its
// caller hands over: whether the caller loses the value is decided from what
// the body does with it), the constructor that makes it (this in a
// constructor), the code around the function (a variable declared outside
// it), the function as a holder of what it captured from the function it is
// written in when that function can return before it runs, or nobody the
// analysis knows (this outside a method, a parameter of a nested function in
// a summary).
type holderKind int

const (
	holderLocal holderKind = iota
	holderParameter
	holderConstructed
	holderOuter
	holderCaptured
	holderUnknown
)

// receiverPosition is the position of this among the parameters.
const receiverPosition = -1

// holder is a binding a value can belong to. A local binding's value can
// belong to several holders: const alias = item belongs to alias and to item.
type holder struct {
	// retyped is the type of every value when an assertion or a check gives this one
	// another type than the declared one, so that the declared type does not show where it
	// fits; nil otherwise.
	retyped *shape
	symbol  *shimast.Symbol
	// declared is the type through which the binding is written (bindingType), or
	// nil when it is not known.
	declared *shape
	// origin is the holder of the binding when this one stands for some of the
	// values the binding had, and nil when it is that holder. apart stands for the
	// values that other names kept on a path on which the binding did not give its
	// value away, while it did on another path.
	origin *holder
	apart  *holder
	name   string
	// iterated are the holders of what a for...of loop goes through when the
	// binding is its variable.
	iterated []*holder
	kind     holderKind
	// position is which argument of the call a parameter holds, or
	// receiverPosition.
	position int
	// shared marks the holder that the names of a pattern have in common.
	shared bool
	// mutable marks a value whose declared type can be an object or an array
	// that code can change: its type is a condition the prover relies on, so a
	// second holder of it could break it.
	mutable bool
	// declaration marks what a class or a namespace holds (declarationHolders).
	// The prover knows only the types of these values, so a second holder with
	// the same conditions breaks nothing.
	declaration bool
}

// ofBinding is the holder of the binding that the value came through.
func (current *holder) ofBinding() *holder {
	if current == nil || current.origin == nil {
		return current
	}

	return current.origin
}

// another is a holder for some of the values of the same binding.
func (current *holder) another() *holder {
	created := new(holder)
	*created = *current
	created.origin, created.apart = current.ofBinding(), nil

	return created
}

// standsApart is the holder of the values that were kept on another path.
func (current *holder) standsApart() *holder {
	if current.apart == nil {
		current.apart = current.another()
	}

	return current.apart
}

// holdsThrough reports whether a value came through the binding of a holder.
func holdsThrough(holders []*holder, element *holder) bool {
	return element != nil && slices.ContainsFunc(holders, func(current *holder) bool {
		return current.ofBinding() == element.ofBinding()
	})
}

// owned reports whether the function may move, store or return the value of
// the holder.
func (current *holder) owned() bool {
	return current.kind == holderLocal || current.kind == holderParameter
}

// reason says why the function does not own the value of a holder.
func (current *holder) reason() string {
	switch current.kind {
	case holderConstructed:
		return current.name + " is the object the constructor makes, and the caller of the constructor gets it"
	case holderOuter:
		return current.name + " is declared outside this function"
	case holderCaptured:
		return current.name + " is captured from the function this function is written in, " +
			"and this function can run more than once"
	default:
		return current.name + " is not owned by this function"
	}
}

// moveRecord is where a holder's value was moved, for messages. stores says
// where the function it was moved into stores it, or is "" for a value stored
// where it was moved. later marks a move into a function that can run after
// the function walked returns: that function still holds the value, so a
// later use is a second holder.
type moveRecord struct {
	at *shimast.Node
	// declared is the type of the place the value went to, or nil when it is not
	// known.
	declared *shape
	// element is the variable of a loop when the value was moved through it to a
	// place that keeps its conditions: an iteration gives away its own element,
	// and the next one gets another. An array can hold one object twice, so a
	// place that can break a condition takes the whole array.
	element *holder
	// by is the function a value was moved into because it captured it, or nil.
	by       *shimast.Node
	into     string
	location string
	stores   string
	later    bool
}

// takesMore reports whether a record takes more than known, the record of the
// same holder on another path that took only an element of a loop.
func (record *moveRecord) takesMore(known *moveRecord) bool {
	return known.element != nil && record.element == nil
}

// ownershipState is what the walk knows at one point of a function: the
// holders of each local binding, the holders whose value was moved, the
// holders a nested function that can run later captured, and the first
// await on a path to this point. The lists of holders are shared between
// states: a change makes a new list.
type ownershipState struct {
	holders  *sharedMap[*shimast.Symbol, sharedList[*holder]]
	moved    *sharedMap[*holder, moveRecord]
	captured *sharedMap[*holder, *shimast.Node]
	// reached are the holders whose value a name can be, or be a part of, when
	// they are not all of its holders: the others are only stored in it.
	reached *sharedMap[*shimast.Symbol, sharedList[*holder]]
	// released are the variables that a function which can run later captured. It
	// captured the variable and not its value: what the variable gets afterwards
	// is held by the function, too.
	released *sharedMap[*shimast.Symbol, releasedVariable]
	// started are the holders of what a call still uses that Promise.all runs
	// together with the elements after it.
	started *sharedMap[startedKey, startedUse]
	// placed are the places outside the function that hold a value.
	placed *sharedMap[*holder, sharedList[placedValue]]
	// parts are the values that a variable got as parts of its value.
	parts *sharedMap[*shimast.Symbol, sharedList[heldPart]]
	// loosened are the changes of the value that the names of a pattern share,
	// one for each type it was changed through.
	loosened *sharedMap[*holder, sharedList[looseChange]]
	// awaited is the first await on a path to this point, or nil: the code
	// from here on can run after the function returned its promise.
	awaited *shimast.Node
}

func newOwnershipState() *ownershipState {
	return &ownershipState{
		holders:  newSharedMap[*shimast.Symbol, sharedList[*holder]](),
		moved:    newSharedMap[*holder, moveRecord](),
		captured: newSharedMap[*holder, *shimast.Node](),
		reached:  newSharedMap[*shimast.Symbol, sharedList[*holder]](),
		released: newSharedMap[*shimast.Symbol, releasedVariable](),
		started:  newSharedMap[startedKey, startedUse](),
		placed:   newSharedMap[*holder, sharedList[placedValue]](),
		parts:    newSharedMap[*shimast.Symbol, sharedList[heldPart]](),
		loosened: newSharedMap[*holder, sharedList[looseChange]](),
		awaited:  nil,
	}
}

func (state *ownershipState) copied() *ownershipState {
	return &ownershipState{
		holders:  state.holders.copied(),
		moved:    state.moved.copied(),
		captured: state.captured.copied(),
		reached:  state.reached.copied(),
		released: state.released.copied(),
		started:  state.started.copied(),
		placed:   state.placed.copied(),
		parts:    state.parts.copied(),
		loosened: state.loosened.copied(),
		awaited:  state.awaited,
	}
}

// emptied is a state that knows nothing, and that can be joined with this one.
func (state *ownershipState) emptied() *ownershipState {
	return &ownershipState{
		holders:  state.holders.emptied(),
		moved:    state.moved.emptied(),
		captured: state.captured.emptied(),
		reached:  state.reached.emptied(),
		released: state.released.emptied(),
		started:  state.started.emptied(),
		placed:   state.placed.emptied(),
		parts:    state.parts.emptied(),
		loosened: state.loosened.emptied(),
		awaited:  nil,
	}
}

// mergedWith joins the states of two paths: a binding belongs to the holders
// of both, a holder moved or captured on one path is moved or captured, and
// an await on one path has happened.
func (state *ownershipState) mergedWith(other *ownershipState) *ownershipState {
	merged := state.copied()
	merged.add(other)

	return merged
}

// add joins the state of another path into this one, and reports whether this
// one has more now.
func (state *ownershipState) add(other *ownershipState) bool {
	other = state.keptApart(other)
	grown := state.awaited == nil && other.awaited != nil
	state.awaited = cmp.Or(state.awaited, other.awaited)
	grown = state.addReached(other) || grown
	grown = state.addNames(other) || grown
	grown = state.addMoves(other) || grown

	return state.addCaptured(other) || grown
}

func (state *ownershipState) addNames(other *ownershipState) bool {
	grown := false

	for symbol, holders := range state.holders.differences(other.holders) {
		if holders.right != nil {
			grown = state.addHolders(symbol, holders.right.elements) || grown
		}
	}

	return grown
}

func (state *ownershipState) addMoves(other *ownershipState) bool {
	grown := false
	for current, record := range state.moved.differences(other.moved) {
		grown = record.right != nil && state.addMoved(current, record.right) || grown
	}

	return grown
}

func (state *ownershipState) addCaptured(other *ownershipState) bool {
	grown := addMissing(state.captured, other.captured)
	grown = addMissing(state.released, other.released) || grown
	grown = addElements(state.placed, other.placed) || grown
	grown = addElements(state.parts, other.parts) || grown
	grown = addElements(state.loosened, other.loosened) || grown

	return addMissing(state.started, other.started) || grown
}

// keptApart gives the values that a binding gave away on one of two paths, and
// that other names kept on the other one, a holder of their own on that other
// path: joined, the names would look as if they kept what was given away.
func (state *ownershipState) keptApart(other *ownershipState) *ownershipState {
	state.keeps(state.keptOf(other.moved))

	if kept := other.keptOf(state.moved); len(kept) > settings.EmptyLength {
		other = other.copied()
		other.keeps(kept)
	}

	return other
}

// keptOf are the bindings whose value was given away on another path, and that
// another name keeps on this one.
func (state *ownershipState) keptOf(moved *sharedMap[*holder, moveRecord]) []*holder {
	var kept []*holder

	for current, record := range state.moved.differences(moved) {
		if record.left == nil && current.origin == nil && record.right.element == nil {
			kept = append(kept, current)
		}
	}

	if len(kept) == settings.EmptyLength {
		return nil
	}

	shared := state.sharedHolders()

	return slices.DeleteFunc(kept, func(current *holder) bool { return !shared[current] })
}

// sharedHolders are the bindings whose value another name holds, too.
func (state *ownershipState) sharedHolders() map[*holder]bool {
	shared := map[*holder]bool{}

	for symbol, holders := range state.holders.entries() {
		for _, current := range holders.elements {
			shared[current] = shared[current] || current.symbol != symbol
		}
	}

	return shared
}

// keeps puts the holder that stands apart in the place of each of some holders.
func (state *ownershipState) keeps(kept []*holder) {
	for _, current := range kept {
		state.replace(current, current.standsApart())

		if captured, found := state.captured.get(current); found {
			state.captured.set(current.standsApart(), captured)
		}
	}
}

// replace puts another holder in the place of one in every name.
func (state *ownershipState) replace(old, replacement *holder) {
	replaceIn(state.holders, old, replacement)
	replaceIn(state.reached, old, replacement)
	state.replacePlaced(old, replacement)
	state.replaceParts(old, replacement)

	if record, moved := state.moved.get(old); moved {
		state.addMoved(replacement, &record)
		state.moved.remove(old)
	}

	for key, use := range state.started.entries() {
		if key.holder == old {
			state.started.set(startedKey{holder: replacement, call: key.call}, use)
			state.started.remove(key)
		}
	}
}

func replaceIn(names *sharedMap[*shimast.Symbol, sharedList[*holder]], old, replacement *holder) {
	for symbol, holders := range names.entries() {
		if slices.Contains(holders.elements, old) {
			names.set(symbol, listOf(renamed(holders.elements, old, replacement)))
		}
	}
}

// addReached joins what the names of another path can be. It runs before the
// holders are joined: a name without an entry can be all of its holders.
func (state *ownershipState) addReached(other *ownershipState) bool {
	grown := false

	for symbol := range state.reached.differences(other.reached) {
		known, more := state.reached.get(symbol)
		if !more {
			known = state.holders.at(symbol)
		}

		joined, added := known.with(other.reachedBy(symbol)...)
		if added || !more {
			state.reached.set(symbol, joined)

			grown = true
		}
	}

	return grown
}

// heldBy are the holders of the value of a name. The list belongs to the state.
func (state *ownershipState) heldBy(symbol *shimast.Symbol) []*holder {
	return state.holders.at(symbol).elements
}

// reachedBy are the holders whose value a name can be, or be a part of.
func (state *ownershipState) reachedBy(symbol *shimast.Symbol) []*holder {
	if known, found := state.reached.get(symbol); found {
		return known.elements
	}

	return state.heldBy(symbol)
}

// stores records that every name of a container holds a value from now on.
// containers are the holders of the container, and added those of the value.
func (state *ownershipState) stores(containers, added []*holder) {
	for symbol, holders := range state.holders.entries() {
		if !sharesHolder(holders.elements, containers) {
			continue
		}

		joined, grown := holders.with(added...)
		if !grown {
			continue
		}

		if !state.reached.has(symbol) {
			state.reached.set(symbol, holders)
		}

		state.holders.set(symbol, joined)
	}
}

func (state *ownershipState) addHolders(symbol *shimast.Symbol, holders []*holder) bool {
	known, found := state.holders.get(symbol)

	joined, grown := known.with(holders...)
	if found && !grown {
		return false
	}

	state.holders.set(symbol, joined)

	return true
}

// addMissing adds the entries of another map whose keys a map lacks, and
// reports whether there were any.
func addMissing[Key comparable, Value any](known, other *sharedMap[Key, Value]) bool {
	before := known.length

	for key, value := range known.differences(other) {
		if value.left == nil {
			known.set(key, *value.right)
		}
	}

	return known.length > before
}

// addElements adds the elements of the lists of another map, and reports whether
// a list lacked one.
func addElements[Key, Element comparable](known, other *sharedMap[Key, sharedList[Element]]) bool {
	grown := false

	for key, value := range known.differences(other) {
		if value.right != nil {
			grown = addTo(known, key, value.right.elements...) || grown
		}
	}

	return grown
}

// addTo adds elements to the list of a key, and reports whether it lacked one.
func addTo[Key, Element comparable](known *sharedMap[Key, sharedList[Element]], key Key, added ...Element) bool {
	joined, grown := known.at(key).with(added...)
	if grown {
		known.set(key, joined)
	}

	return grown
}

// addMoved adds what was moved on another path.
func (state *ownershipState) addMoved(current *holder, record *moveRecord) bool {
	known, found := state.moved.get(current)
	if found && !record.takesMore(&known) {
		return false
	}

	state.moved.set(current, *record)

	return true
}

// unionOfHolders appends the holders of added that holders lacks, in order.
func unionOfHolders(holders, added []*holder) []*holder {
	result := slices.Clone(holders)
	for _, current := range added {
		if !slices.Contains(result, current) {
			result = append(result, current)
		}
	}

	return result
}

// sharesHolder reports whether two lists of holders have one in common.
func sharesHolder(first, second []*holder) bool {
	return slices.ContainsFunc(first, func(current *holder) bool { return slices.Contains(second, current) })
}

// ownershipWalker walks one function (or the top level of a module) in
// execution order and applies the ownership rules: a value given to a function
// that stores it cannot be used afterwards (CP401); only a value the function
// owns can be given away (CP402); a mutable value must not get a second
// holder: a variable declared outside the function stored in another place or
// returned, or a value lent together with a part of it to one call (CP403); a
// function that can run after the call returns holds the mutable values it
// captures, so a value used after such a capture has two holders (CP403). In
// summary mode it reports nothing and records what the function does with
// its parameters.
type ownershipWalker struct {
	analyzer *Analyzer
	file     *shimast.SourceFile
	// function is the function walked, or nil for the top level of a module.
	function *shimast.Node
	state    *ownershipState
	// summary gets the effects of the function, or is nil when the rules are
	// applied and reported.
	summary  *functionEffects
	holders  map[*shimast.Symbol]*holder
	receiver *holder
	reported map[*shimast.Node]bool
	// found gets the places the rules report, in place of a report, or is nil.
	found          map[*shimast.Node]bool
	statementKinds map[shimast.Kind]func(statement *shimast.Node) bool
	// visited are the expressions that were walked. The value is set where nothing
	// in the node is left to walk: a nested function has a walk of its own, and a
	// statement behind the end of every path never runs.
	visited         map[*shimast.Node]bool
	expressionKinds map[shimast.Kind]func(expression *shimast.Node)
	holderKinds     map[shimast.Kind]func(expression *shimast.Node) []*holder
	// former are the holders of the values that a binding had before it got
	// another one, by the name that gives it.
	former map[formerValue]*holder
	// pending are the names of the values that a return or a throw gives while
	// finally blocks still run, and thrown is the name of what the code walked can
	// throw. unnamed has all of them: they are no names of the code.
	pending map[*shimast.Node]*shimast.Symbol
	thrown  *shimast.Symbol
	unnamed map[*shimast.Symbol]bool
	// enclosed are the holders of values that a function in the result of a call
	// captured, and rejected are those a promise can be rejected with.
	enclosed map[*holder]bool
	rejected map[*holder]bool
	// abandoned are the holders of what calls can still use after the code that
	// is walked ended with an error (abandons).
	abandoned map[startedKey]startedUse
	// sharedParts are the holders that the names of a pattern have in common.
	sharedParts map[*shimast.Node]*holder
	// capturedNames remembers what a nested function captures.
	capturedNames map[*shimast.Node][]capturedName
	// namedOutside has the answer of moduleVariables.
	namedOutside []*shimast.Symbol
	// functionNames remembers the names in the code of a nested function, and
	// laterFunctions the functions made in it that can run later.
	functionNames  map[*shimast.Node]*functionNames
	laterFunctions map[*shimast.Node]*laterCode
	// namingObjects remembers namesObjects.
	namingObjects map[*shimast.Node]bool
	// holdingNames are the names that hold an object although their type has none.
	holdingNames map[*shimast.Symbol]bool
	// stores are the places a summary has recorded as storing an argument.
	stores map[*shimast.Node]bool
	// initialized are the classes whose field values are being walked.
	initialized []*shimast.Node
	name        string
	// leaving are the paths that left the code walked early, and collecting is
	// how many statements and functions around it need to know them.
	leaving    leavingPaths
	collecting int
	// finishing is how many finally blocks are around the code walked.
	finishing int
	// moves counts the moves, so that code without one is not searched for them.
	moves int
	// nesting is how many nested functions around the code walked belong to
	// the function summarized.
	nesting int
	// receiverTyped is set once whether the value of this can change is known.
	receiverTyped bool
	// lends is set when a function that nobody can name got a value that it can still hold.
	lends bool
}

// formerValue is a holder of a binding, and the name that gives the binding
// another value.
type formerValue struct {
	name *shimast.Node
	held *holder
}

func (analyzer *Analyzer) newOwnershipWalker(file *shimast.SourceFile, function *shimast.Node) *ownershipWalker {
	name := moduleTopLevel
	if function != nil {
		name = functionName(function)
	}

	walker := &ownershipWalker{
		analyzer: analyzer, file: file, function: function, state: newOwnershipState(), summary: nil,
		holders:  map[*shimast.Symbol]*holder{},
		reported: map[*shimast.Node]bool{}, name: name, receiverTyped: false, stores: map[*shimast.Node]bool{},
		found: nil, nesting: settings.EmptyLength, receiver: nil,
		leaving: leavingPaths{exits: nil, jumps: nil}, collecting: settings.EmptyLength,
		visited: map[*shimast.Node]bool{}, statementKinds: nil, expressionKinds: nil, holderKinds: nil,
		former: map[formerValue]*holder{}, pending: map[*shimast.Node]*shimast.Symbol{},
		thrown: nil, unnamed: map[*shimast.Symbol]bool{}, finishing: settings.EmptyLength, moves: settings.EmptyLength,
		namedOutside: nil, lends: false,
		enclosed: map[*holder]bool{}, rejected: map[*holder]bool{}, abandoned: map[startedKey]startedUse{},
		capturedNames: map[*shimast.Node][]capturedName{}, laterFunctions: map[*shimast.Node]*laterCode{},
		namingObjects: map[*shimast.Node]bool{}, holdingNames: map[*shimast.Symbol]bool{},
		initialized: nil, functionNames: map[*shimast.Node]*functionNames{}, sharedParts: map[*shimast.Node]*holder{},
	}
	walker.thrown = walker.unnamedValue()
	walker.receiver = walker.receiverHolder()
	walker.statementKinds = walker.statementWalkers()
	walker.expressionKinds = walker.expressionWalkers()
	walker.holderKinds = walker.holderReaders()

	return walker
}

// checkOwnership applies the ownership rules to a function.
func (analyzer *Analyzer) checkOwnership(file *shimast.SourceFile, function *shimast.Node) {
	if !analyzer.ownership || function.Body() == nil {
		return
	}

	walker := analyzer.newOwnershipWalker(file, function)
	walker.walkFunction(function)
	walker.checkFunctionWalked(function)
}

// checkModuleOwnership applies the ownership rules to the top level of a
// module, whose variables it owns.
func (analyzer *Analyzer) checkModuleOwnership(file *shimast.SourceFile) {
	if !analyzer.ownership {
		return
	}

	walker := analyzer.newOwnershipWalker(file, nil)
	walker.statements(file.Statements.Nodes)
	walker.checkWalked(file.AsNode())
}

// checkFieldOwnership applies the ownership rules to the initial values of the
// fields of a class. They run while the object is made, so this is the new
// object, as in a constructor.
func (analyzer *Analyzer) checkFieldOwnership(file *shimast.SourceFile, class *shimast.Node) {
	if !analyzer.ownership {
		return
	}

	walker := analyzer.newOwnershipWalker(file, nil)
	walker.function = class
	walker.receiver.kind = holderConstructed

	for _, value := range initialValues(class) {
		walker.name = "field " + nodeText(file, value.Parent.Name())
		walker.expression(value)

		declared := analyzer.shapeOf(value.Parent.Type())
		if value.Parent.Type() != nil && walker.namesItself(walker.holdersOf(value), declared) {
			walker.storedOutside(value, nodeText(file, value.Parent.Name()), declared)
		}
	}
}

// initialValues are the initial values of the fields that every object of a
// class has.
func initialValues(class *shimast.Node) []*shimast.Node {
	var values []*shimast.Node

	for _, member := range class.Members() {
		if member.Kind == shimast.KindPropertyDeclaration && member.Initializer() != nil && !isStatic(member) {
			values = append(values, member.Initializer())
		}
	}

	return values
}

// placesReported are the places in a function, or in the top level of a module
// when it is nil, that the ownership rules report.
func (analyzer *Analyzer) placesReported(file *shimast.SourceFile, function *shimast.Node) map[*shimast.Node]bool {
	scope := function
	if scope == nil {
		scope = file.AsNode()
	}

	if known, found := analyzer.reportedPlaces[scope]; found {
		return known
	}

	walker := analyzer.newOwnershipWalker(file, function)
	walker.found = map[*shimast.Node]bool{}
	analyzer.reportedPlaces[scope] = walker.found

	if function == nil {
		walker.statements(file.Statements.Nodes)
	} else {
		walker.walkFunction(function)
	}

	return walker.found
}

// walkFunction binds the parameters and walks the body; an expression body
// is returned.
func (walker *ownershipWalker) walkFunction(function *shimast.Node) {
	walker.walkBody(function)

	if body := function.Body(); body.Kind != shimast.KindBlock {
		walker.returned(body)
	}
}

// walkBody binds the parameters of a function and walks its body.
func (walker *ownershipWalker) walkBody(function *shimast.Node) {
	walker.bindArguments(function, nil)
	walker.keepsProperties(function)
	walker.walkStatements(function.Body())
}

// keepsProperties records in a summary that a constructor stores the arguments
// of its parameter properties in the new object.
func (walker *ownershipWalker) keepsProperties(function *shimast.Node) {
	for _, parameter := range argumentParameters(function) {
		if isParameterProperty(parameter) {
			holders, declared := walker.symbolHolders(walker.symbolOf(parameter.Name())),
				walker.analyzer.shapeOf(parameter.Type())
			walker.keep(holders, parameter.Name(), walker.placeOf(parameter), declared)
			walker.places(holders, placedValue{
				declared: declared, at: parameter.Name(), from: parameter.Name(),
				into: "the field " + declarationName(parameter),
				lent: false, written: "",
			})
		}
	}
}

// isParameterProperty reports whether a parameter of a constructor declares a
// field, too.
func isParameterProperty(parameter *shimast.Node) bool {
	return parameter.Kind == shimast.KindParameter &&
		parameter.ModifierFlags()&shimast.ModifierFlagsParameterPropertyModifier != noFlags
}

// bindArguments binds the parameters of a function to the holders of its
// arguments and of its default values.
func (walker *ownershipWalker) bindArguments(function *shimast.Node, from []*holder) {
	for _, parameter := range argumentParameters(function) {
		walker.bindTo(parameter.Name(), walker.withDefault(from, parameter.Initializer()))
	}
}

// withDefault walks a default value, which runs or not, and adds its holders
// to those of the value it stands in for.
func (walker *ownershipWalker) withDefault(from []*holder, standard *shimast.Node) []*holder {
	if standard == nil {
		return from
	}

	before := walker.state.copied()
	walker.expression(standard)
	walker.state = before.mergedWith(walker.state)

	return unionOfHolders(from, walker.holdersOf(standard))
}

// walkStatements walks the body of a function: a block or an expression.
func (walker *ownershipWalker) walkStatements(body *shimast.Node) {
	if body.Kind == shimast.KindBlock {
		walker.statements(body.AsBlock().Statements.Nodes)
	} else {
		walker.expression(body)
	}
}

// enclosingFunction is the function whose code a node is, or nil at the top
// level of a module.
func enclosingFunction(node *shimast.Node) *shimast.Node {
	for current := node.Parent; current != nil; current = current.Parent {
		if shimast.IsFunctionLike(current) && current.Body() != nil ||
			current.Kind == shimast.KindClassStaticBlockDeclaration || current.Kind == shimast.KindPropertyDeclaration {
			return current
		}
	}

	return nil
}

// inside reports whether node is inside container.
func inside(node, container *shimast.Node) bool {
	for current := node; current != nil; current = current.Parent {
		if current == container {
			return true
		}
	}

	return false
}

// holderOf is the holder a binding stands for, or nil for a symbol that is
// not a variable or a parameter in a source the plugin analyses. A variable
// of the standard library (document, window) or of a declaration file belongs to
// code the plugin does not analyse, like the values such code returns.
func (walker *ownershipWalker) holderOf(symbol *shimast.Symbol) *holder {
	symbol = walker.analyzer.withoutAlias(symbol)
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}

	if known, found := walker.holders[symbol]; found {
		return known
	}

	declaration := symbol.ValueDeclaration()
	if !walker.analyzer.isProjectFile(sourceFileOf(declaration)) {
		return nil
	}

	var created *holder

	switch declaration.Kind {
	case shimast.KindParameter:
		created = walker.parameterHolder(symbol, declaration)
	case shimast.KindVariableDeclaration, shimast.KindBindingElement:
		created = walker.variableHolder(symbol, declaration)
	default:
		return nil
	}

	walker.holders[symbol] = created

	return created
}

func (walker *ownershipWalker) parameterHolder(symbol *shimast.Symbol, declaration *shimast.Node) *holder {
	created := walker.newHolder(symbol, declaration)
	walker.placeParameter(created, declaration)

	return created
}

func (walker *ownershipWalker) newHolder(symbol *shimast.Symbol, declaration *shimast.Node) *holder {
	// All that a module exports has no name of its own, and what is in it can change.
	mutable := holdsMembers(declaration) || walker.analyzer.mutableDeclaration(declaration)
	created := &holder{
		symbol: symbol, declared: nil, name: symbol.Name(), kind: holderOuter, position: receiverPosition,
		iterated: nil, mutable: mutable, origin: nil, apart: nil,
		shared: false, declaration: false, retyped: nil,
	}

	created.declared = walker.analyzer.bindingType(symbol)

	return created
}

// placeParameter records who holds the value of a parameter, and which
// argument it is: the function walked when it is a parameter of it or was captured by a
// move, nobody the analysis knows for a parameter of a nested function, the
// code around the function otherwise.
func (walker *ownershipWalker) placeParameter(created *holder, declaration *shimast.Node) {
	owner := enclosingFunction(declaration)

	switch {
	case walker.function != nil && owner == walker.function:
		created.kind = holderParameter
		created.position = slices.Index(argumentParameters(owner), declaration)
	case walker.function == nil || inside(declaration, walker.function):
		created.kind = holderUnknown
	case walker.capturedByMove(owner):
		created.kind = holderCaptured
	default:
		created.kind = holderOuter
	}
}

// parameterAround is the parameter whose pattern declares a name, or nil:
// the item of ({ item }: Order) is a part of the argument.
func parameterAround(declaration *shimast.Node) *shimast.Node {
	for current := declaration; current != nil; current = current.Parent {
		switch current.Kind {
		case shimast.KindParameter:
			return current
		case shimast.KindBindingElement, shimast.KindObjectBindingPattern, shimast.KindArrayBindingPattern:
		default:
			return nil
		}
	}

	return nil
}

func (walker *ownershipWalker) variableHolder(symbol *shimast.Symbol, declaration *shimast.Node) *holder {
	created := walker.newHolder(symbol, declaration)

	if parameter := parameterAround(declaration); parameter != nil {
		walker.placeParameter(created, parameter)

		return created
	}

	switch owner := enclosingFunction(declaration); {
	case walker.function == nil && owner == nil && sourceFileOf(declaration) == walker.file,
		walker.function != nil && inside(declaration, walker.function):
		created.kind = holderLocal
	case walker.capturedByMove(owner):
		created.kind = holderCaptured
	default:
	}

	return created
}

// capturedByMove reports whether the function walked holds a value it
// captured from owner, the function it is written in, which owns the value:
// the function walked can run after owner returns, so the capture moved the
// value into it.
func (walker *ownershipWalker) capturedByMove(owner *shimast.Node) bool {
	return owner != nil && walker.function != nil && !isClass(walker.function) &&
		enclosingFunction(walker.function) == owner &&
		walker.analyzer.newOwnershipWalker(walker.file, owner).holdsLater(walker.function)
}

// receiverHolder is the holder of this in the function walked. In a method,
// an accessor and a function that declares a this parameter, this is an
// implicit parameter; in a constructor it is the new object. Anywhere else (an
// arrow function, which uses the this of the function it is written in, the
// module top level) nobody the analysis knows holds it. Without a declared
// this parameter, whether the value can change is decided from the type of the
// first this (receiverHolders).
func (walker *ownershipWalker) receiverHolder() *holder {
	receiver := &holder{
		symbol: nil, declared: nil, name: thisKeyword, kind: holderUnknown, position: receiverPosition, mutable: false,
		iterated: nil, origin: nil, apart: nil, shared: false, declaration: false, retyped: nil,
	}
	if walker.function == nil {
		return receiver
	}

	if parameter := thisParameterOf(walker.function); parameter != nil {
		receiver.kind = holderParameter
		receiver.declared = walker.analyzer.shapeOf(parameter.Type())
		receiver.mutable = walker.analyzer.mutableShape(receiver.declared)
		walker.receiverTyped = true

		return receiver
	}

	switch walker.function.Kind {
	case shimast.KindMethodDeclaration, shimast.KindGetAccessor, shimast.KindSetAccessor:
		receiver.kind = holderParameter
	case shimast.KindConstructor:
		receiver.kind = holderConstructed
	default:
	}

	return receiver
}

// thisKeyword names this in messages.
const thisKeyword = "this"

// thisParameterOf is the this parameter a function declares, or nil.
func thisParameterOf(function *shimast.Node) *shimast.Node {
	parameters := function.Parameters()
	if len(parameters) > settings.EmptyLength && isThisParameter(parameters[settings.FirstElement]) {
		return parameters[settings.FirstElement]
	}

	return nil
}

// argumentParameters are the parameters of a function that get its
// arguments: all of them but a this parameter.
func argumentParameters(function *shimast.Node) []*shimast.Node {
	parameters := function.Parameters()
	if thisParameterOf(function) != nil {
		return parameters[singleArgument:]
	}

	return parameters
}

// mutableDeclaration reports whether the value of a variable or a parameter
// can be an object or an array that code can change: by its declared type,
// or by its TypeScript type when it declares none. The value of a type
// declared outside the project belongs to code outside it (foreignType).
func (analyzer *Analyzer) mutableDeclaration(declaration *shimast.Node) bool {
	if analyzer.foreignType(analyzer.checker.GetTypeAtLocation(declaration.Name())) {
		return false
	}

	if typeNode := declaration.Type(); typeNode != nil {
		return analyzer.mutableShape(analyzer.shapeOf(typeNode))
	}

	return analyzer.mutableType(analyzer.checker.GetTypeAtLocation(declaration.Name()))
}

// mutableShape reports whether a value of a declared type can be an object
// or an array that code can change: anything but a number, a string, a
// boolean, a literal, a function and a deeply readonly object or array. A
// type the plugin does not resolve (a type parameter, a type declared
// outside the project, unknown) can be such an object.
func (analyzer *Analyzer) mutableShape(declared *shape) bool {
	switch declared.kind {
	case shapeScalar, shapeLiteral, shapeTypeof, shapeFunction:
		return false
	default:
		return !analyzer.deeplyReadonly(declared, map[*shape]bool{})
	}
}

// mutableType reports whether a value of a TypeScript type can be an object
// or an array that code can change, other than a function or a class.
func (analyzer *Analyzer) mutableType(current *shimchecker.Type) bool {
	switch {
	case current == nil:
		return true
	case !analyzer.isReferenceType(current):
		return false
	case current.Flags()&shimchecker.TypeFlagsUnionOrIntersection != noFlags:
		return slices.ContainsFunc(current.Types(), analyzer.mutableType)
	default:
		return len(shimchecker.Checker_getSignaturesOfType(analyzer.checker, current, shimchecker.SignatureKindCall)) ==
			settings.EmptyLength && len(shimchecker.Checker_getSignaturesOfType(
			analyzer.checker, current, shimchecker.SignatureKindConstruct)) == settings.EmptyLength &&
			!analyzer.readonlyThroughout(current)
	}
}

// isLocal reports whether a symbol is a binding of the function walked. The state
// has a captured variable, too, once the function stored a value in it.
func (walker *ownershipWalker) isLocal(symbol *shimast.Symbol) bool {
	return walker.state.holders.has(symbol) && !walker.holderOf(symbol).isCaptured()
}

// bindTo binds every name of a declaration name or pattern to its own holder
// and the holders of the value it is read from.
func (walker *ownershipWalker) bindTo(name *shimast.Node, from []*holder) {
	if name == nil {
		return
	}

	if name.Kind == shimast.KindIdentifier {
		walker.bindName(name, from)

		return
	}

	walker.destructured(name, from)

	name.ForEachChild(func(child *shimast.Node) bool {
		if child.Kind == shimast.KindBindingElement {
			walker.bindElement(child, from)
		} else if !isTypeNode(child) {
			walker.bindTo(child, from)
		}

		return false
	})

	walker.sharesParts(name, boundNames(name), from)
}

// bindElement binds one part of a pattern, whose key and default value are
// expressions.
func (walker *ownershipWalker) bindElement(element *shimast.Node, from []*holder) {
	if key := element.PropertyName(); key != nil && key.Kind == shimast.KindComputedPropertyName {
		walker.expression(key)
	}

	walker.bindTo(element.Name(), walker.withDefault(from, element.Initializer()))
}

// bindName binds one identifier: its value is new, apart from what it is
// read from.
func (walker *ownershipWalker) bindName(name *shimast.Node, from []*holder) {
	symbol := walker.symbolOf(name)

	own := walker.holderOf(symbol)
	if own == nil {
		return
	}

	if !walker.analyzer.carries(name) {
		from = walker.enclosedAmong(from)
	}

	if held, rebound := walker.state.holders.get(symbol); rebound {
		from = walker.rebinds(name, symbol, held.elements, from)
	}

	if len(from) > settings.EmptyLength {
		walker.holdsObject(symbol)
	}

	walker.state.holders.set(symbol, listOf(append([]*holder{own}, from...)))
	walker.state.reached.remove(symbol)
	walker.capturedAgain(name, symbol)
}

// rebinds handles a binding that gets another value: every other name of the
// old one keeps it, and what happened to it, under a holder of its own.
func (walker *ownershipWalker) rebinds(
	name *shimast.Node, symbol *shimast.Symbol, held, from []*holder,
) []*holder {
	own := walker.holderOf(symbol)

	for _, current := range []*holder{own, own.apart} {
		if current == nil {
			continue
		}

		former := walker.formerHolder(name, current)
		held, from = renamed(held, current, former), renamed(from, current, former)
		walker.state.replace(current, former)
	}

	// What ran before can have thrown, and the catch clause sees the old value.
	walker.leavesWith(symbol, held)

	return from
}

// formerHolder is the holder of the values a binding has before the code at
// name gives it another one. It is the same in every pass of a loop, so that
// the passes end.
func (walker *ownershipWalker) formerHolder(name *shimast.Node, held *holder) *holder {
	value := formerValue{name: name, held: held}

	former, found := walker.former[value]
	if !found {
		former = held.another()
		walker.former[value] = former
	}

	return former
}

// renamed is a list of holders with another holder in the place of one.
func renamed(holders []*holder, old, replacement *holder) []*holder {
	index := slices.Index(holders, old)
	if index < settings.FirstElement {
		return holders
	}

	result := slices.Clone(holders)
	if slices.Contains(result, replacement) {
		return slices.Delete(result, index, index+singleArgument)
	}

	result[index] = replacement

	return result
}

// enclosedAmong are the holders of values that a function captured which a call
// gave back: reading that function takes them along, and any other function is
// no part of the object it is read from.
func (walker *ownershipWalker) enclosedAmong(holders []*holder) []*holder {
	return slices.DeleteFunc(slices.Clone(holders), func(current *holder) bool {
		return !walker.enclosed[current.ofBinding()]
	})
}

func (walker *ownershipWalker) symbolOf(identifier *shimast.Node) *shimast.Symbol {
	return walker.analyzer.valueSymbol(identifier)
}

// report reports an ownership diagnostic, except in a summary.
func (walker *ownershipWalker) report(node *shimast.Node, code diagnostic.Code, headline, suggestion string) {
	if walker.summary != nil {
		return
	}

	if walker.found != nil {
		walker.found[node] = true

		return
	}

	report := diagnostic.OwnershipReport{
		Code:       code,
		Headline:   headline,
		Location:   walker.analyzer.location(walker.file, node),
		Function:   walker.name,
		Suggestion: suggestion,
	}
	walker.analyzer.report(walker.file, node, code, report.Format())
}

// used checks a read of a binding: its value must not have been moved.
func (walker *ownershipWalker) used(identifier *shimast.Node, symbol *shimast.Symbol) {
	walker.usedHolders(identifier, walker.state.heldBy(symbol))
}

// usedHolders checks a read of a value that belongs to holders: none of them
// may have been moved.
func (walker *ownershipWalker) usedHolders(identifier *shimast.Node, holders []*holder) {
	if walker.summary != nil {
		walker.usedAfterAwait(holders)

		return
	}

	if walker.reported[identifier] {
		return
	}

	for _, current := range holders {
		if record, moved := walker.state.moved.get(current); moved && !holdsThrough(holders, record.element) {
			walker.reportUseAfterMove(identifier, nodeText(walker.file, identifier), &record)

			return
		}
	}

	walker.usedLoosened(identifier, holders)
}

// usedAfterAwait records in a summary that the function still uses an
// argument after an await: that part runs after the function returned its
// promise, when the caller runs again.
func (walker *ownershipWalker) usedAfterAwait(holders []*holder) {
	if walker.state.awaited == nil {
		return
	}

	for _, current := range holders {
		if effect := walker.effectOn(current); effect != nil && effect.awaited == nil {
			effect.awaited = walker.state.awaited
		}
	}
}

// effectOn is what the summary records about the parameter a holder stands
// for, or nil for another holder.
func (walker *ownershipWalker) effectOn(current *holder) *parameterEffect {
	switch {
	case walker.summary == nil || current.kind != holderParameter:
		return nil
	case current.position == receiverPosition:
		return &walker.summary.receiver
	default:
		return walker.summary.on(current.position)
	}
}

// usesArguments records in a summary that the function uses the object
// arguments, through which it can change and store every argument.
func (walker *ownershipWalker) usesArguments(identifier *shimast.Node) {
	if walker.summary == nil || identifier.Text() != argumentsName || walker.symbolOf(identifier) != nil &&
		walker.symbolOf(identifier).ValueDeclaration() != nil {
		return
	}

	effect := anyEffect()
	effect.written = true
	effect.kept = walker.placeOf(identifier)
	walker.summary.onEveryArgument(effect)
}

// keep records in a summary that the arguments among holders are stored at a
// place of a declared type that outlives the call. value is the expression stored.
func (walker *ownershipWalker) keep(
	holders []*holder, value *shimast.Node, place *keptPlace, declared *shape,
) {
	for _, current := range holders {
		effect := walker.effectOn(current)
		if effect == nil {
			continue
		}

		effect.loosened = effect.loosened || walker.isLoosened(current, value, declared)

		walker.stores[place.node] = true

		if effect.kept == nil {
			effect.kept = place
		}
	}
}

// isLoosened reports whether a place of a declared type allows a write that
// the type of the holder of a value does not.
func (walker *ownershipWalker) isLoosened(current *holder, value *shimast.Node, declared *shape) bool {
	if !walker.analyzer.keepsConditionsOf(current.declared, declared, current.declared) {
		return true
	}

	if given := walker.partRead(current, value); given != nil {
		return writesReadonly(declared, given, map[shapePair]bool{})
	}

	return walker.analyzer.writesReadonlyPart(declared, current.declared)
}

// partRead is the type of a part of a holder that an expression such as
// parameters.targets reads, or of all of it, and nil for any other expression.
func (walker *ownershipWalker) partRead(current *holder, value *shimast.Node) *shape {
	if value == nil {
		return nil
	}

	read := skipOuter(value)

	object := read
	for object.Kind == shimast.KindPropertyAccessExpression {
		object = skipOuter(object.Expression())
	}

	if object.Kind != shimast.KindIdentifier || current.symbol == nil || walker.symbolOf(object) != current.symbol {
		return nil
	}

	return walker.analyzer.writtenType(read)
}

func (walker *ownershipWalker) placeOf(node *shimast.Node) *keptPlace {
	return &keptPlace{file: walker.file, node: node, unproven: false, elsewhere: false}
}

// reasonSeparator separates what happened from why it is not allowed.
const reasonSeparator = ": "

// reportUseAfterMove reports CP401, or CP403 after a move into a function
// that can run later: that function still holds the value. name is the value
// that is used at identifier.
func (walker *ownershipWalker) reportUseAfterMove(identifier *shimast.Node, name string, record *moveRecord) {
	code := diagnostic.UsedAfterMove
	headline := name + " is used after it was moved into " + record.into + " at " + record.location
	suggestion := "read what you need before the move, or pass a new object with the same fields"

	if record.later {
		code = diagnostic.SecondHolder
		headline = name + " is used after it was captured by the function at " + record.location +
			", which can run after " + walker.ending()
		suggestion = "read what you need before the function captures " + name +
			", or capture a new object with the same fields"
	}

	if name == thisKeyword {
		suggestion = receiverAdvice(suggestion)
	}

	if moved := record.at; moved.Pos() >= identifier.Pos() && shareALoop(moved, identifier) {
		if record.later {
			headline += ","
		}

		headline += " in an earlier iteration of the loop"
	}

	headline += record.stores

	walker.reported[identifier] = true
	walker.report(identifier, code, headline, suggestion)
}

// receiverAdvice is what to do when the value is this: nobody can pass another
// object in its place, but a function that a field holds needs no capture.
func receiverAdvice(suggestion string) string {
	return "do what needs " + thisKeyword + " before, or keep the function in a field and pass the field " +
		"(readonly finish = (): void => { ... } and setTimeout(this.finish, 0)); where another object will do, " +
		suggestion
}

// shareALoop reports whether a loop has both nodes in it, so that the first can
// run before the second although it stands behind it.
func shareALoop(first, second *shimast.Node) bool {
	for parent := second.Parent; parent != nil; parent = parent.Parent {
		if isLoop(parent) && parent.Pos() <= first.Pos() && first.End() <= parent.End() {
			return true
		}
	}

	return false
}

// ending names when the function walked returns, or when the top level of a
// module ends.
func (walker *ownershipWalker) ending() string {
	if walker.function == nil {
		return "the module top level ends"
	}

	return walker.name + " returns"
}

// storedOutside handles a value stored where it outlives the call: a value
// the function owns moves there, any other value gets a second holder.
func (walker *ownershipWalker) storedOutside(value *shimast.Node, place string, declared *shape) {
	holders := walker.holdersOf(value)
	walker.keep(holders, value, walker.placeOf(value), declared)

	for _, current := range holders {
		if current.owned() && current.mutable {
			walker.markMoved(current, holders, &moveRecord{
				at: value, into: place, location: walker.analyzer.location(walker.file, value),
				stores: "", later: false, declared: declared, element: nil, by: nil,
			})
		}
	}

	if reasons := walker.notOwnedReasons(value, holders, declared); reasons != "" {
		walker.report(value, diagnostic.SecondHolder,
			nodeText(walker.file, value)+" is stored in "+place+reasonSeparator+reasons,
			"store a new object with the same fields")
	}
}

// notOwnedReasons says why the function does not own the mutable values
// among holders, or "" when it owns them all, or a second holder with the
// declared type breaks nothing.
func (walker *ownershipWalker) notOwnedReasons(value *shimast.Node, holders []*holder, declared *shape) string {
	var reasons []string

	for _, current := range holders {
		if !current.owned() && current.mutable && !walker.sharesDeclaration(value, current, declared) {
			reasons = append(reasons, current.reason())
		}
	}

	return strings.Join(reasons, "; ")
}

// sharesDeclaration reports whether a value that a class or a namespace holds may
// get a second holder: the place it goes to allows no write that its own type
// does not.
func (walker *ownershipWalker) sharesDeclaration(value *shimast.Node, current *holder, declared *shape) bool {
	if !current.declaration || declared == nil {
		return false
	}

	return all(eitherOperand(value), func(operand *shimast.Node) bool {
		if !slices.Contains(walker.holdersOf(operand), current) {
			return true
		}

		written := walker.analyzer.writtenType(operand)

		return written != nil && walker.analyzer.keepsConditions(declared, written) &&
			!writesReadonly(declared, written, map[shapePair]bool{})
	})
}

// eitherOperand are the expressions one of which gives the value of another one.
func eitherOperand(value *shimast.Node) []*shimast.Node {
	value = skipOuter(value)

	switch {
	case value.Kind == shimast.KindConditionalExpression:
		conditional := value.AsConditionalExpression()

		return slices.Concat(eitherOperand(conditional.WhenTrue), eitherOperand(conditional.WhenFalse))
	case value.Kind == shimast.KindBinaryExpression && givesEither(value.AsBinaryExpression().OperatorToken.Kind):
		either := value.AsBinaryExpression()

		return slices.Concat(eitherOperand(either.Left), eitherOperand(either.Right))
	default:
		return []*shimast.Node{value}
	}
}

// returned handles a returned value: an argument goes back to the caller, and
// a mutable value of anybody else gets a second holder there.
func (walker *ownershipWalker) returned(value *shimast.Node) {
	holders := walker.holdersOf(value)

	for _, current := range holders {
		if effect := walker.effectOn(current); effect != nil && walker.nesting == settings.EmptyLength {
			effect.returned = true
		}
	}

	walker.returnsValue(value, holders)

	if reasons := walker.notOwnedReasons(value, holders, walker.resultShape()); reasons != "" {
		walker.report(value, diagnostic.SecondHolder,
			nodeText(walker.file, value)+" is returned: "+reasons,
			"return a new object with the same fields")
	}
}

// markMoved records that the value of a holder was moved as one of holders.
func (walker *ownershipWalker) markMoved(current *holder, holders []*holder, record *moveRecord) {
	moved := *record
	moved.element = nil

	index := slices.IndexFunc(holders, func(other *holder) bool {
		return slices.Contains(other.ofBinding().iterated, current)
	})
	if index >= settings.FirstElement && walker.analyzer.keepsConditions(record.declared, holders[index].declared) {
		moved.element = holders[index]
	}

	walker.places([]*holder{current}, placedValue{
		declared: record.declared, at: record.at, from: record.at, into: record.into,
		lent: false, written: "",
	})
	walker.state.moved.set(current, moved)
	walker.moves++
	walker.disturbsStarted(record.at, []*holder{current})
}

// moveInto moves a value into the place a record describes, or reports CP402
// for the holders the function does not own.
func (walker *ownershipWalker) moveInto(node *shimast.Node, holders []*holder, record *moveRecord, suggestion string) {
	var reasons []string

	for _, current := range holders {
		if walker.sharesDeclaration(node, current, record.declared) {
			continue
		}

		if reason := walker.notMovable(current, record.by); reason != "" {
			reasons = append(reasons, reason)

			continue
		}

		walker.markMoved(current, holders, record)
	}

	if len(reasons) > settings.EmptyLength {
		walker.report(node, diagnostic.MovedBorrow,
			nodeText(walker.file, node)+" cannot be moved into "+record.into+record.stores+reasonSeparator+
				strings.Join(reasons, "; "),
			suggestion)
	}
}

// notMovable says why the value of a holder cannot be moved, or "". A function
// that captured it is no reason when it moves along into a function that calls
// it: from then on a call of it here is a second holder (callsLocal).
func (walker *ownershipWalker) notMovable(current *holder, into *shimast.Node) string {
	if !current.owned() {
		return current.reason()
	}

	if capturedBy, captured := walker.state.captured.get(current); captured && !walker.reaches(into, capturedBy) {
		return current.name + " is captured by the function at " + walker.analyzer.location(walker.file, capturedBy)
	}

	return ""
}
