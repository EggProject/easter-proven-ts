package analyze

import (
	"maps"
	"slices"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// The numbers of the changes that the tests of the shared map make, chosen by a
// generator that gives the same ones on every run (Lehmer, with the numbers of
// minstd_rand).
const (
	generatorFactor  = 48_271
	generatorModulus = 1<<31 - 1

	// One change in kindsOfChange removes a key, and one makes a copy.
	kindsOfChange = 8
	removes       = 0
	copies        = 1
)

type generator struct{ last int }

func (current *generator) below(limit int) int {
	current.last = current.last * generatorFactor % generatorModulus

	return current.last % limit
}

// comparedMap is a shared map beside a map of Go with the same changes.
type comparedMap struct {
	shared *sharedMap[int, int]
	plain  map[int]int
}

// comparedMaps are copies of one map, each changed in another way.
func comparedMaps() []comparedMap {
	chosen := generator{last: singleArgument}
	copiesOfIt := []comparedMap{{shared: newSharedMap[int, int](), plain: map[int]int{}}}

	for range settings.ChangesOfASharedMap {
		current, key := copiesOfIt[chosen.below(len(copiesOfIt))], chosen.below(settings.KeysOfASharedMap)

		switch chosen.below(kindsOfChange) {
		case removes:
			current.shared.remove(key)
			delete(current.plain, key)
		case copies:
			copiesOfIt = append(
				copiesOfIt, comparedMap{shared: current.shared.copied(), plain: maps.Clone(current.plain)},
			)
		default:
			value := chosen.below(settings.KeysOfASharedMap)
			current.shared.set(key, value)
			current.plain[key] = value
		}
	}

	return copiesOfIt
}

// TestASharedMapIsAMap verifies that a shared map holds what a map of Go holds
// after the same changes, and that a change of one copy is not seen in another.
func TestASharedMapIsAMap(test *testing.T) {
	test.Parallel()

	for index, current := range comparedMaps() {
		visited, answers := maps.Collect(current.shared.entries()), asked(current.shared)
		if !maps.Equal(visited, current.plain) || !maps.Equal(answers, current.plain) {
			test.Errorf("copy %d has %v, and says %v, want %v", index, visited, answers, current.plain)
		}
	}
}

// asked is what a map answers for every key.
func asked(shared *sharedMap[int, int]) map[int]int {
	answers := map[int]int{}

	for key := range settings.KeysOfASharedMap {
		if found, has := shared.get(key); has {
			answers[key] = found
		}
	}

	return answers
}

// TestTheDifferencesOfTwoCopiesAreFound verifies that no key is missed at which
// two copies of a map differ, and that both values are given: a join that
// misses one keeps the value of one branch.
func TestTheDifferencesOfTwoCopiesAreFound(test *testing.T) {
	test.Parallel()

	compared := comparedMaps()
	for index, left := range compared {
		right := compared[len(compared)-singleArgument-index]
		// Without the keys that differ both are the same map, and with what the
		// differences say about these keys, each is its own again.
		shared, other := maps.Clone(left.plain), maps.Clone(right.plain)
		ofLeft, ofRight := map[int]int{}, map[int]int{}

		for key, values := range left.shared.differences(right.shared) {
			delete(shared, key)
			delete(other, key)
			setKnown(ofLeft, key, values.left)
			setKnown(ofRight, key, values.right)
		}

		if !maps.Equal(shared, other) {
			test.Errorf("copy %d differs in more than was found: %v and %v", index, shared, other)
		}

		maps.Copy(ofLeft, shared)
		maps.Copy(ofRight, shared)

		expectMap(test, ofLeft, left.plain)
		expectMap(test, ofRight, right.plain)
	}
}

func expectMap(test *testing.T, found, want map[int]int) {
	test.Helper()

	if !maps.Equal(found, want) {
		test.Errorf("the map with its differences is %v, want %v", found, want)
	}
}

func setKnown(values map[int]int, key int, value *int) {
	if value != nil {
		values[key] = *value
	}
}

// TestEqualCopiesHaveNoDifference verifies that a join skips what two branches
// share, and that an emptied map can be compared.
func TestEqualCopiesHaveNoDifference(test *testing.T) {
	test.Parallel()

	for index, current := range comparedMaps() {
		for key := range current.shared.differences(current.shared.copied()) {
			test.Errorf("copy %d differs from itself at %d", index, key)
		}

		found := len(maps.Collect(current.shared.emptied().differences(current.shared)))
		if found != len(current.plain) || current.shared.length != found {
			test.Errorf("copy %d has %d differences from no key and the length %d, want %d",
				index, found, current.shared.length, len(current.plain))
		}
	}
}

// TestKeysAreVisitedInTheOrderInWhichTheyWereSet verifies that the order does
// not come from a map of Go, whose order is another one on every run.
func TestKeysAreVisitedInTheOrderInWhichTheyWereSet(test *testing.T) {
	test.Parallel()

	chosen := generator{last: singleArgument}
	current := newSharedMap[int, int]()

	var want []int

	for range settings.KeysOfASharedMap {
		key := chosen.below(settings.KeysOfASharedMap)
		if !current.has(key) {
			want = append(want, key)
		}

		current.set(key, key)
	}

	var found []int
	for key := range current.entries() {
		found = append(found, key)
	}

	if !slices.Equal(found, want) {
		test.Errorf("the keys are %v, want %v", found, want)
	}
}

// TestCopiesOfASharedListDoNotChangeEachOther verifies that two lists which go
// on from the same one, and use the array behind it, keep their own elements.
func TestCopiesOfASharedListDoNotChangeEachOther(test *testing.T) {
	test.Parallel()

	const first, second, third = "first", "second", "third"

	start := listOf([]string{first, first})
	// The first copy that goes on takes the next place of the array.
	left, _ := start.with(second)
	right, grown := start.with(third)
	same, grownAgain := right.with(first, third)

	if !grown || grownAgain {
		test.Errorf("the list with another element has grown: %t, the one with known elements: %t", grown, grownAgain)
	}

	for want, list := range map[string]sharedList[string]{
		"first": start, "first second": left, "first third": right, "first third ": same,
	} {
		if found := slices.Clone(list.elements); !slices.Equal(found, strings.Fields(want)) {
			test.Errorf("the list is %q, want %q", found, want)
		}
	}
}

// TestAValueJoinedWithItselfStaysTheSame verifies what makes it right that a
// join skips the values which both branches share: joined, they would give the
// same value again.
func TestAValueJoinedWithItselfStaysTheSame(test *testing.T) {
	test.Parallel()

	var symbol shimast.Symbol

	condition := smt.Variable("variable0", smt.Boolean)
	absent := smt.Variable("variable1", smt.Boolean)
	number := value{
		object: nil, array: nil, source: nil, absent: &absent, term: smt.Variable("variable2", smt.Float),
	}

	state := newSharedMap[*shimast.Symbol, value]()
	state.set(&symbol, number)

	skipped := mergeState(condition, state, state.copied()).at(&symbol)
	joined := mergeValue(condition, number, number)

	for name, found := range map[string]value{"skipped": skipped, "joined": joined} {
		if found.term.Text != number.term.Text || found.absent.Text != absent.Text {
			test.Errorf("the %s value is %s, absent when %s", name, found.term.Text, found.absent.Text)
		}
	}
}
