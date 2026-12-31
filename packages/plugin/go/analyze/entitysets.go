package analyze

import (
	"slices"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// entitySet is a set of numbers in words of 64 bits, and only the words that have one are kept. This is
// the sparse bitmap with which the analyses of pointers in C keep what a variable can point to
// (https://www.cs.utexas.edu/~lin/papers/sas07.pdf, https://opus.lib.uts.edu.au/bitstream/10453/155983/2/3485547.pdf):
// whether one set has all of another one is asked for a whole word at once. A map for each cell
// took most of the memory of the call graph, and each entity was looked up by itself.
type entitySet struct {
	words []entityWord
}

// entityNumbers says which numbers the entities have already. Each kind has a range of its own. When the
// groups and the functions stood between the objects, most words of a set of objects had one or two bits.
type entityNumbers struct {
	last map[entityKind]int
}

// next is a new number for an entity of a kind.
func (numbers *entityNumbers) next(kind entityKind) int {
	numbers.last[kind]++

	return int(kind)<<bitsOfKindRange + numbers.last[kind]
}

// entityWord has the numbers from its place on, each as one bit.
type entityWord struct {
	place int
	bits  uint64
}

// The bits of a word, the bytes of a number, and the size of a range.
const (
	bitsOfWord    = 64
	bytesOfNumber = 8
	// bitsOfKindRange are the bits for the numbers of one kind.
	bitsOfKindRange = 40
)

// wordOf is the word that has only one number.
func wordOf(number int) entityWord {
	return entityWord{place: number / bitsOfWord, bits: uint64(singleMember) << (number % bitsOfWord)}
}

// find is where the word with a place stands or would stand, and whether it is there.
func (set *entitySet) find(place int) (int, bool) {
	byPlace := func(word entityWord, wanted int) int { return word.place - wanted }

	return slices.BinarySearchFunc(set.words, place, byPlace)
}

func (set *entitySet) has(number int) bool {
	word := wordOf(number)
	index, found := set.find(word.place)

	return found && set.words[index].bits&word.bits != noFlags
}

// add adds a number, and reports whether it is new.
func (set *entitySet) add(number int) bool {
	word := wordOf(number)

	index, found := set.find(word.place)
	if !found {
		set.words = slices.Insert(set.words, index, word)

		return true
	}

	isNew := set.words[index].bits&word.bits == noFlags
	set.words[index].bits |= word.bits

	return isNew
}

// hasAll reports whether a set has every number of another one.
func (set *entitySet) hasAll(other *entitySet) bool {
	index := settings.FirstElement

	for _, word := range other.words {
		for index < len(set.words) && set.words[index].place < word.place {
			index++
		}

		if index == len(set.words) || set.words[index].place > word.place ||
			word.bits&^set.words[index].bits != noFlags {
			return false
		}
	}

	return true
}
