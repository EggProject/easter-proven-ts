package analyze

import (
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// valueDisturbance is what a call can do to one value it gets, as far as the
// body does not prove that it cannot.
type valueDisturbance struct {
	// changed is set when the value, or a part of it, can be written.
	changed bool
	// held is set when something the caller does not see can reach the value
	// after the call.
	held bool
	// later is set when the function can still use the value after its first
	// await, so until its promise settles.
	later bool
	// abandoned is set when the promise of the function can be rejected while
	// code that it started can still change the value.
	abandoned bool
	// returned is set when the result can be the value, hold it or be a part
	// of it.
	returned bool
	// asserted is set when a type assertion gives the value another type.
	asserted bool
	// linked is set when the value can share an object with another linked
	// value of the same call afterwards.
	linked bool
}

func undisturbed() valueDisturbance {
	return valueDisturbance{
		changed: false, held: false, later: false, returned: false, asserted: false, linked: false,
		abandoned: false,
	}
}

func (value valueDisturbance) joined(other valueDisturbance) valueDisturbance {
	return valueDisturbance{
		changed:  value.changed || other.changed,
		held:     value.held || other.held,
		later:    value.later || other.later,
		returned: value.returned || other.returned,
		asserted: value.asserted || other.asserted,
		linked:   value.linked || other.linked,

		abandoned: value.abandoned || other.abandoned,
	}
}

// disturbance is what a call can do as far as the body of the function does
// not prove that it cannot.
type disturbance struct {
	// parameters are the values of the parameters that get one argument, and
	// further is every argument after them.
	parameters []valueDisturbance
	receiver   valueDisturbance
	further    valueDisturbance
	// others is set when values can be written that the function did not get
	// from the call.
	others bool
	// gives is set when the result can be a value the function did not get from
	// the call and did not make.
	gives bool
	// throws is set when the call can end with an exception.
	throws bool
	// closes is set when a variable of a function around it can get a value.
	closes bool
	// hands is set when the function runs one it gets as an argument and what
	// that does is not in the other parts.
	hands bool
}

func noDisturbance() disturbance {
	return disturbance{
		receiver: undisturbed(), parameters: nil, further: undisturbed(), others: false, gives: false, throws: false,
		closes: false, hands: false,
	}
}

// anyDisturbance is what code that is not visible can do: everything.
func anyDisturbance() disturbance {
	value := valueDisturbance{
		changed: true, held: true, later: true, returned: true, asserted: false, linked: true, abandoned: false,
	}

	return disturbance{
		receiver: value, parameters: nil, further: value, others: true, gives: true, throws: true, closes: true,
		hands: true,
	}
}

// at is what a call can do to the argument at index.
func (current *disturbance) at(index int) valueDisturbance {
	if index < len(current.parameters) {
		return current.parameters[index]
	}

	return current.further
}

// from is what a call can do to any argument at index or after it.
func (current *disturbance) from(index int) valueDisturbance {
	result := current.further
	for _, value := range current.parameters[min(index, len(current.parameters)):] {
		result = result.joined(value)
	}

	return result
}

func (current *disturbance) joined(other *disturbance) disturbance {
	parameters := make([]valueDisturbance, max(len(current.parameters), len(other.parameters)))
	for index := range parameters {
		parameters[index] = current.at(index).joined(other.at(index))
	}

	return disturbance{
		receiver: current.receiver.joined(other.receiver), parameters: parameters,
		further: current.further.joined(other.further), others: current.others || other.others,
		gives: current.gives || other.gives, throws: current.throws || other.throws,
		closes: current.closes || other.closes, hands: current.hands || other.hands,
	}
}

func (current *disturbance) equal(other *disturbance) bool {
	return current.receiver == other.receiver && current.further == other.further &&
		current.others == other.others && current.gives == other.gives && current.throws == other.throws &&
		current.closes == other.closes && current.hands == other.hands &&
		slices.Equal(current.parameters, other.parameters)
}

// withoutValues is the disturbance without what happens to the values the call gets.
func (current *disturbance) withoutValues() disturbance {
	result := *current
	result.receiver, result.parameters, result.further = undisturbed(), nil, undisturbed()

	return result
}

// changesNothing reports whether a call is proven to change no object that
// exists before it.
func (current *disturbance) changesNothing() bool {
	return !current.others && !current.receiver.changed && !current.from(settings.FirstElement).changed
}
