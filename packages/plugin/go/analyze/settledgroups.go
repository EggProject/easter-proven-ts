package analyze

import (
	"encoding/binary"
	"math/bits"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// In a program whose parts reach each other, thousands of cells hold the same few sets of
// entities, and each of them looked into all entities of its set. Here a cell with many entities
// waits until nothing else is left to spread, and then its set becomes a group. Cells with the same
// set get the same group, so the work for a set is done once. This is the hash consing of
// https://opus.lib.uts.edu.au/bitstream/10453/157578/2/sas21.pdf. A set that has grown
// holds the group of what it was before, so only the new entities are looked at.

// eachSettled is eachOrGroup for a watch that does the same for a group as for all entities in it:
// behind the first entities it gets groups with the others, and with entities that it knows.
func (flow *programFlow) eachSettled(cell *valueCell, watch func(held *entity)) {
	flow.watch(cell, cellWatcher{
		watch: watch, into: nil, told: settings.EmptyLength, takesGroups: true, hasLeft: false,
		settles: flow.given == nil,
	})
}

// waitsToSettle reports whether a watcher gets the next entities in a group, and notes its cell for it.
func (flow *programFlow) waitsToSettle(cell *valueCell, watcher *cellWatcher) bool {
	if !watcher.settles || cell.isSettled || len(cell.inOrder) <= settings.EntitiesWithoutGroup {
		return false
	}

	if watcher.told < len(cell.inOrder) && !cell.isSettling {
		cell.isSettling = true
		flow.groups.settling = append(flow.groups.settling, cell)
	}

	return true
}

// settleGroups gives the watchers of the cells that wait the groups of what these hold now.
func (flow *programFlow) settleGroups() {
	settling := flow.groups.settling
	flow.groups.settling = nil

	for _, cell := range settling {
		cell.isSettling = false
		cell.settled, cell.known = flow.settledGroup(cell), len(cell.inOrder)
	}

	for _, cell := range settling {
		cell.tellSettled()
	}
}

// tellSettled gives the watchers that wait the group of the cell. What they do can add watchers to it.
func (cell *valueCell) tellSettled() {
	for index := settings.FirstElement; index < len(cell.watchers); index++ {
		if watcher := &cell.watchers[index]; watcher.settles && watcher.told < cell.known {
			watcher.told = cell.known
			watcher.watch(cell.settled)
		}
	}
}

// settledGroup is the group of the set that a cell holds now. The set of the group does not grow. It
// has a group for each word of the set, and groups of these, so that two sets which differ in a few
// entities have nearly all of their groups in common.
func (flow *programFlow) settledGroup(cell *valueCell) *entity {
	for _, held := range cell.inOrder[cell.known:] {
		flow.groups.numbered[held.number] = held
	}

	parts := make([]settledPart, len(cell.holds.words))
	for index, word := range cell.holds.words {
		parts[index] = settledPart{place: word.place, held: flow.settledTogether(flow.entitiesOf(word))}
	}

	for len(parts) > bitsOfWord {
		parts = flow.joinParts(parts)
	}

	return flow.settledTogether(heldBy(parts))
}

// settledPart is the group of the entities whose numbers begin in the same way.
type settledPart struct {
	held  *entity
	place int
}

func heldBy(parts []settledPart) []*entity {
	held := make([]*entity, len(parts))
	for index, part := range parts {
		held[index] = part.held
	}

	return held
}

// joinParts makes one group of the parts whose places stand together.
func (flow *programFlow) joinParts(parts []settledPart) []settledPart {
	var joined []settledPart

	for start := settings.FirstElement; start < len(parts); {
		end := start
		for end < len(parts) && parts[end].place/bitsOfWord == parts[start].place/bitsOfWord {
			end++
		}

		joined = append(joined, settledPart{
			place: parts[start].place / bitsOfWord, held: flow.settledTogether(heldBy(parts[start:end])),
		})
		start = end
	}

	return joined
}

// entitiesOf are the entities of a word of a set.
func (flow *programFlow) entitiesOf(word entityWord) []*entity {
	held := make([]*entity, settings.EmptyLength, bits.OnesCount64(word.bits))
	for left := word.bits; left != noFlags; left &= left - singleMember {
		held = append(held, flow.groups.numbered[word.place*bitsOfWord+bits.TrailingZeros64(left)])
	}

	return held
}

// settledTogether is the one group of some entities, which stand in the order of their places.
func (flow *programFlow) settledTogether(all []*entity) *entity {
	if len(all) == singleMember {
		return all[settings.FirstElement]
	}

	key := string(flow.keyOf(all))
	if group, found := flow.groups.settled[key]; found {
		return group
	}

	cell := newCell()
	cell.isSettled = true

	for _, held := range all {
		flow.put(cell, held)
	}

	group := flow.groupOf(cell)
	group.isSettled = true
	flow.groups.settled[key] = group

	return group
}

// keyOf are the numbers of some entities.
func (flow *programFlow) keyOf(all []*entity) []byte {
	key := make([]byte, settings.EmptyLength, len(all)*bytesOfNumber)

	for _, held := range all {
		flow.number(held)
		key = binary.LittleEndian.AppendUint64(key, uint64(held.number)) //nolint:gosec // A number is never negative.
	}

	return key
}
