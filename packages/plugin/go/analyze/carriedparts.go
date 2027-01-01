package analyze

import (
	"slices"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// A loop carries the fields of an object from one iteration to the next as it carries variables:
// each field that its code writes, of an object that the same variable names in every iteration,
// is a part of the state of the loop. What else the code can change has the values that its type
// allows, and these are a part of the state too: an obligation that depends on one of them is
// looked at with the loop written out, before it counts as broken.

// carriedField is a field that a loop writes.
type carriedField struct {
	object *objectValue
	node   *shimast.Node
	name   string
}

// carriedPart is a field in the epoch after the code of a loop.
type carriedPart struct {
	identity *identity
	name     string
	value    value
}

// carriedParts is what is known after the code of a loop.
type carriedParts struct {
	stateNames map[string]bool
	lists      map[*identity]*arraySnapshot
	fields     []carriedPart
}

// list is what the loop carries of an array.
func (carried *carriedParts) list(array *identity) (*arraySnapshot, bool) {
	if carried == nil {
		return nil, false
	}

	snapshot, found := carried.lists[array]

	return snapshot, found
}

// noted makes what is read of an array after the code of a loop a part of the state of the loop.
func (carried *carriedParts) noted(snapshot *arraySnapshot) *arraySnapshot {
	carried.note(scalarValue(snapshot.length))

	elementOf := snapshot.element
	snapshot.element = func(node *shimast.Node, label string, exists smt.Term) (value, []smt.Term) {
		element, facts := elementOf(node, label, exists)
		carried.note(element)

		return element, facts
	}

	return snapshot
}

// field is the value of a field that the loop carries.
func (carried *carriedParts) field(object *identity, name string) (value, bool) {
	for _, part := range carried.fields {
		if part.identity == object && part.name == name {
			return part.value, true
		}
	}

	return unknownValue(), false
}

// note makes what is read after the code of a loop a part of the state of the loop.
func (carried *carriedParts) note(read value) {
	for _, part := range []*smt.Term{&read.term, read.absent} {
		if part == nil {
			continue
		}

		if _, isConstant := constantIndex(part.Text); isConstant {
			carried.stateNames[part.Text] = true
		}
	}
}

// afterIterations is the field after the code of a loop.
func (reading *fieldReading) afterIterations(epoch int, change *epochChange) value {
	if carried, found := change.carried.field(reading.object.identity, reading.name); found {
		return carried
	}

	if change.run.isDoubtful {
		return reading.doubtful(epoch)
	}

	read := reading.standard(epoch)
	change.carried.note(read)

	return read
}

// loopParts is what is known after the code of a loop in the current epoch, or nil when the loop
// changes no object.
func (prover *prover) loopParts(current *loop, specification *loopSpecification) *carriedParts {
	change := prover.changes[prover.epoch]
	if !specification.changes || change == nil || change.run == nil {
		return nil
	}

	change.carried = &carriedParts{
		stateNames: current.stateNames, lists: map[*identity]*arraySnapshot{}, fields: nil,
	}

	return change.carried
}

// startedParts are the fields and the arrays that a loop changes, as they are before it.
type startedParts struct {
	fields []startedField
	lists  []startedList
}

// startedField is a field before a loop that writes it.
type startedField struct {
	carriedField

	initial value
}

// startParts reads what a loop changes before it starts.
func (prover *prover) startParts(specification *loopSpecification) startedParts {
	started := startedParts{fields: nil, lists: nil}
	if !specification.changes || !prover.analyzer.ownership {
		return started
	}

	for _, written := range prover.fieldsWritten(specification) {
		started.fields = append(started.fields, startedField{
			carriedField: written, initial: prover.readField(written.object, written.name, written.node),
		})
	}

	for _, changed := range prover.listsChanged(specification) {
		started.lists = append(started.lists, prover.startList(changed))
	}

	return started
}

// carryParts makes what a loop changes a part of its state.
func (prover *prover) carryParts(current *loop, specification *loopSpecification, started *startedParts) {
	parts := prover.loopParts(current, specification)
	if parts == nil {
		return
	}

	for index := range started.fields {
		written := &started.fields[index]
		if state, found := prover.fieldState(&written.carriedField, written.initial); found {
			prover.carryField(current, written.carriedField, written.initial, state)
			parts.fields = append(parts.fields, carriedPart{
				identity: written.object.identity, name: written.name, value: state,
			})
		}
	}

	for index := range started.lists {
		prover.carryList(current, parts, &started.lists[index])
	}
}

// fieldState is a field at the start of an arbitrary iteration: what the type of the object says
// about it, or any value of its sort. It reports false for a field that no constant stands for.
// What the type says holds only when it held before the loop: a value that broke it there is the
// state of the first iteration, and would contradict the type, so that everything were proven.
func (prover *prover) fieldState(written *carriedField, initial value) (value, bool) {
	object := written.object
	if !initial.isScalar() || object.identity.stale(prover.epoch) || object.identity.contractAt(prover.epoch) != nil {
		return unknownValue(), false
	}

	if object.shape == nil {
		state := scalarValue(prover.freshVariable(initial.term.Sort))

		return state.withAbsent(prover.freshVariable(smt.Boolean)), true
	}

	first := len(prover.hypotheses)
	state := prover.readField(object, written.name, written.node)
	_, isConstant := constantIndex(state.term.Text)
	isConstant = isConstant && state.term.Sort == initial.term.Sort

	if isConstant {
		said := prover.hypotheses[first:]
		for index := range said {
			said[index] = heldBefore(said[index], state, initial)
		}
	}

	return state, isConstant
}

// heldBefore is a fact about a value at the start of an arbitrary iteration under the condition
// that it held for the value before the loop.
func heldBefore(fact smt.Term, state, initial value) smt.Term {
	before := map[string]smt.Term{state.term.Text: initial.term}
	if state.mayBeAbsent() {
		before[state.absent.Text] = absentTerm(initial)
	}

	return implies(smt.Substitute(fact, before), fact)
}

// carryField adds a field to the state of a loop.
func (prover *prover) carryField(current *loop, written carriedField, initial, state value) {
	label := written.object.label + "." + written.name

	// The type of the object can say that the field is never undefined.
	absent := prover.freshVariable(smt.Boolean)
	if state.mayBeAbsent() {
		absent = *state.absent
	}

	current.stateNames[state.term.Text], current.stateNames[absent.Text] = true, true
	current.bindings = append(current.bindings, loopBinding{
		symbol: nil, field: &written, name: label,
		value: len(current.slots), absent: len(current.slots) + singleArgument,
	})
	current.slots = append(
		current.slots,
		loopSlot{state: state.term, initial: initial.term, next: state.term, label: label, isElement: false},
		loopSlot{
			state:     absent,
			initial:   absentTerm(initial),
			next:      absent,
			label:     label + absentSuffix,
			isElement: false,
		},
	)
}

// leaveParts gives the fields that a loop carried the values with which its condition left it.
func (prover *prover) leaveParts(current *loop, specification *loopSpecification, exit *loopExit) {
	parts := prover.loopParts(current, specification)
	if parts == nil {
		return
	}

	for index := range current.lists {
		parts.lists[current.lists[index].handle.identity] = exit.lists[index]
	}

	for index, binding := range current.bindings {
		if binding.field != nil {
			parts.fields = append(parts.fields, carriedPart{
				identity: binding.field.object.identity, name: binding.field.name, value: exit.values[index],
			})
		}
	}
}

// carriedValue is a part of the state of a loop at the current place.
func (prover *prover) carriedValue(binding loopBinding) value {
	if binding.field == nil {
		return prover.state.at(binding.symbol)
	}

	return prover.readField(binding.field.object, binding.field.name, binding.field.node)
}

// fieldsWritten are the fields that the code of a loop writes, of the objects that it reaches
// from the same variables in every iteration.
func (prover *prover) fieldsWritten(specification *loopSpecification) []carriedField {
	var written []carriedField

	visitAll(specification.node, func(node *shimast.Node) {
		if !isMemberAccess(node) || !isWrittenPlace(node) {
			return
		}

		name, found := prover.nameWritten(node)
		object := prover.steadyObject(node.Expression(), specification)
		field := carriedField{object: object, node: node, name: name}

		if found && object != nil && prover.isFollowedWrite(node, object, name) && !prover.canRunGetter(name) &&
			!slices.ContainsFunc(written, field.isSameAs) {
			written = append(written, field)
		}
	})

	return written
}

// isSameAs reports whether two writes change one field.
func (written carriedField) isSameAs(other carriedField) bool {
	return other.object.identity == written.object.identity && other.name == written.name
}

// steadyObject is the object that an expression names in every iteration of a loop, or nil when
// it can be another one.
func (prover *prover) steadyObject(expression *shimast.Node, specification *loopSpecification) *objectValue {
	held := prover.steadyValue(expression, specification)
	if held.object == nil || held.object.merged != nil {
		return nil
	}

	return held.object
}

// steadyValue is the value of a name that the loop does not assign.
func (prover *prover) steadyValue(expression *shimast.Node, specification *loopSpecification) value {
	expression = skipOuter(expression)

	symbol := prover.symbolOf(expression)
	isName := expression.Kind == shimast.KindIdentifier && symbol != nil && prover.state.has(symbol)

	if !isName && expression.Kind != shimast.KindThisKeyword || slices.Contains(specification.carried, symbol) {
		return unknownValue()
	}

	held := prover.value(expression)
	if held.mayBeAbsent() {
		return unknownValue()
	}

	return held
}
