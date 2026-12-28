package analyze

import (
	"iter"
	"math/bits"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// sharedMap is a map whose copy costs nothing: two copies share every part that
// neither has changed. What is known at a condition is copied for each branch,
// and a branch changes little of it. A join visits only the parts that differ
// (Bagwell, Ideal Hash Trees, 2001; the numbers of the keys take the place of
// their hashes). The keys are visited in the order in which they were first set.
type sharedMap[Key comparable, Value any] struct {
	keys *sharedKeys[Key]
	root *sharedNode[Value]
	// height is the number of levels above the leaves.
	height int
	length int
}

// sharedKeys numbers the keys in the order in which they are first set, for
// all copies of a map.
type sharedKeys[Key comparable] struct {
	numbers map[Key]int
	ordered []Key
}

// sharedNode is never changed once it is part of a map. A leaf has values, and
// every other node has children.
type sharedNode[Value any] struct {
	children []*sharedNode[Value]
	values   []*Value
}

const (
	leafLevel = 0
	oneLevel  = 1
)

func newSharedMap[Key comparable, Value any]() *sharedMap[Key, Value] {
	return &sharedMap[Key, Value]{
		keys: &sharedKeys[Key]{numbers: map[Key]int{}, ordered: nil}, root: nil, height: leafLevel,
		length: settings.EmptyLength,
	}
}

func (current *sharedMap[Key, Value]) copied() *sharedMap[Key, Value] {
	result := *current

	return &result
}

// emptied is an empty map that can be compared with this one: it has the same
// numbers for the keys.
func (current *sharedMap[Key, Value]) emptied() *sharedMap[Key, Value] {
	return &sharedMap[Key, Value]{keys: current.keys, root: nil, height: leafLevel, length: settings.EmptyLength}
}

// get is the value of a key, and whether there is one.
//
//nolint:ireturn // the value is of the type the map has, no interface
func (current *sharedMap[Key, Value]) get(key Key) (Value, bool) {
	if number, known := current.keys.numbers[key]; known {
		if found := current.root.at(number, current.height); found != nil {
			return *found, true
		}
	}

	var none Value

	return none, false
}

// at is the value of a key, or the zero value.
//
//nolint:ireturn // the value is of the type the map has, no interface
func (current *sharedMap[Key, Value]) at(key Key) Value {
	found, _ := current.get(key)

	return found
}

func (current *sharedMap[Key, Value]) has(key Key) bool {
	_, found := current.get(key)

	return found
}

func (current *sharedMap[Key, Value]) set(key Key, value Value) {
	number, known := current.keys.numbers[key]
	if !known {
		number = len(current.keys.ordered)
		current.keys.numbers[key] = number
		current.keys.ordered = append(current.keys.ordered, key)
	}

	current.put(number, &value)
}

func (current *sharedMap[Key, Value]) remove(key Key) {
	if current.has(key) {
		current.put(current.keys.numbers[key], nil)
	}
}

// put gives a number another value, or none.
func (current *sharedMap[Key, Value]) put(number int, value *Value) {
	current.raise(max(levelsAbove(number), current.height))

	if current.root.at(number, current.height) != nil {
		current.length--
	}

	if value != nil {
		current.length++
	}

	current.root = current.root.with(number, current.height, value)
}

// raise puts levels above the root until the map has a height.
func (current *sharedMap[Key, Value]) raise(height int) {
	for ; current.height < height; current.height++ {
		if current.root != nil {
			parent := &sharedNode[Value]{children: make([]*sharedNode[Value], settings.SharedMapBranches), values: nil}
			parent.children[settings.FirstElement] = current.root
			current.root = parent
		}
	}
}

// at is the value of a number, or nil.
func (node *sharedNode[Value]) at(number, height int) *Value {
	if levelsAbove(number) > height {
		return nil
	}

	for level := height; level > leafLevel && node != nil; level-- {
		node = node.children[branchOf(number, level)]
	}

	if node == nil {
		return nil
	}

	return node.values[branchOf(number, leafLevel)]
}

// with is a copy of the node in which the number has the value.
func (node *sharedNode[Value]) with(number, level int, value *Value) *sharedNode[Value] {
	changed := &sharedNode[Value]{children: nil, values: nil}
	branch := branchOf(number, level)

	if level == leafLevel {
		changed.values = make([]*Value, settings.SharedMapBranches)
		if node != nil {
			copy(changed.values, node.values)
		}

		changed.values[branch] = value

		return changed
	}

	changed.children = make([]*sharedNode[Value], settings.SharedMapBranches)
	if node != nil {
		copy(changed.children, node.children)
	}

	changed.children[branch] = changed.children[branch].with(number, level-oneLevel, value)

	return changed
}

// levelsAbove is the number of levels above the leaves that a number needs.
func levelsAbove(number int) int {
	return max(bits.Len(uint(number))-oneLevel, leafLevel) / settings.SharedMapBits
}

func branchOf(number, level int) int {
	return number >> (settings.SharedMapBits * level) % settings.SharedMapBranches
}

// entries visits every key with its value.
func (current *sharedMap[Key, Value]) entries() iter.Seq2[Key, Value] {
	return func(yield func(Key, Value) bool) {
		visitDifferences(current.root, nil, settings.FirstElement, current.height,
			func(number int, value, _ *Value) bool {
				return value == nil || yield(current.keys.ordered[number], *value)
			})
	}
}

// changedValue is what two copies of a map have for a key: a value, or nil.
type changedValue[Value any] struct {
	left  *Value
	right *Value
}

// differences visits the keys whose values two copies of a map do not share.
// Both have to come from one map, by copied or emptied.
func (current *sharedMap[Key, Value]) differences(other *sharedMap[Key, Value]) iter.Seq2[Key, changedValue[Value]] {
	left, right := current.copied(), other.copied()
	left.raise(right.height)
	right.raise(left.height)

	return func(yield func(Key, changedValue[Value]) bool) {
		visitDifferences(left.root, right.root, settings.FirstElement, left.height,
			func(number int, first, second *Value) bool {
				return yield(current.keys.ordered[number], changedValue[Value]{left: first, right: second})
			})
	}
}

// visitDifferences visits the numbers whose values two nodes do not share. first
// is the number at which the nodes start.
func visitDifferences[Value any](
	left, right *sharedNode[Value], first, level int, yield func(number int, left, right *Value) bool,
) bool {
	if left == right {
		return true
	}

	for branch := range settings.SharedMapBranches {
		if !visitBranch(left, right, first+branch<<(settings.SharedMapBits*level), branch, level, yield) {
			return false
		}
	}

	return true
}

func visitBranch[Value any](
	left, right *sharedNode[Value], number, branch, level int, yield func(number int, left, right *Value) bool,
) bool {
	if level > leafLevel {
		return visitDifferences(left.child(branch), right.child(branch), number, level-oneLevel, yield)
	}

	first, second := left.value(branch), right.value(branch)

	return first == second || yield(number, first, second)
}

func (node *sharedNode[Value]) child(branch int) *sharedNode[Value] {
	if node == nil {
		return nil
	}

	return node.children[branch]
}

func (node *sharedNode[Value]) value(branch int) *Value {
	if node == nil {
		return nil
	}

	return node.values[branch]
}
