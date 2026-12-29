package analyze

import (
	"slices"
	"testing"
)

// waysOf are ways of every kind: with names that repeat, with one that is not known, and with
// and without everything behind them.
func waysOf(root any) []*givenOrigin {
	ways := []*givenOrigin{}
	steps := [][]string{{}}

	for range 3 {
		longer := [][]string{}

		for _, start := range steps {
			for _, name := range []string{"left", "right", elementsName, anyMember} {
				longer = append(longer, append(slices.Clone(start), name))
			}
		}

		for _, start := range steps {
			for _, isDeep := range []bool{false, true} {
				ways = append(ways, &givenOrigin{
					root: root, steps: start, isDeep: isDeep, isAnswer: false, isReturned: false,
				})
			}
		}

		steps = longer
	}

	return ways
}

// TestTheIndexOfWaysFindsWhatAWayLeadsTo verifies that the index names every way to which another
// one leads, and for a way with known names no other way: otherwise a view asks all values of a
// root again, and each of a hundred views passes over a hundred values that are not its own.
func TestTheIndexOfWaysFindsWhatAWayLeadsTo(test *testing.T) {
	test.Parallel()

	ways := waysOf("root")

	for _, asked := range ways {
		keys := asked.keysLedTo()

		for _, other := range ways {
			found := 0

			for _, key := range other.keysOf() {
				if slices.Contains(keys, key) {
					found++
				}
			}

			switch leads := asked.leadsTo(other); {
			case leads && found != 1:
				test.Errorf("%v (deep %t) leads to %v (deep %t), which stands %d times in the index",
					asked.steps, asked.isDeep, other.steps, other.isDeep, found)
			case !leads && found > 0 && !asked.hasUnnamedStep() && !other.hasUnnamedStep():
				test.Errorf("%v (deep %t) does not lead to %v (deep %t), which the index gives",
					asked.steps, asked.isDeep, other.steps, other.isDeep)
			}
		}
	}
}

// TestWaysOfTwoRootsStandApart verifies that the index never gives a way of another root.
func TestWaysOfTwoRootsStandApart(test *testing.T) {
	test.Parallel()

	for _, asked := range waysOf("one") {
		for _, other := range waysOf("other") {
			if slices.ContainsFunc(other.keysOf(), func(key wayKey) bool {
				return slices.Contains(asked.keysLedTo(), key)
			}) {
				test.Errorf("%v of one root gives %v of another one", asked.steps, other.steps)
			}
		}
	}
}
