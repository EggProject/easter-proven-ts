package analyze

import (
	"slices"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const rootOfWays = "root"

// stepsOf are ways without a step, with one and with two, of names that repeat and of one that is
// not known.
func stepsOf() [][]string {
	names := []string{"left", "right", elementsName, anyMember}
	one := make([][]string, settings.EmptyLength, len(names))
	two := make([][]string, settings.EmptyLength, len(names)*len(names))

	for _, first := range names {
		one = append(one, []string{first})

		for _, second := range names {
			two = append(two, []string{first, second})
		}
	}

	return slices.Concat([][]string{{}}, one, two)
}

// waysOf are ways of every kind, with and without everything behind them.
func waysOf(root any) []*givenOrigin {
	steps := stepsOf()
	ways := make([]*givenOrigin, settings.EmptyLength, len(steps)+len(steps))

	for _, taken := range steps {
		end := &givenOrigin{root: root, steps: taken, isDeep: false, isAnswer: false, isReturned: false}
		behind := *end
		behind.isDeep = true
		ways = append(ways, end, &behind)
	}

	return ways
}

// timesFound is how often the index gives one way for another one.
func timesFound(asked, other *givenOrigin) int {
	keys := asked.keysLedTo()

	return len(slices.DeleteFunc(other.keysOf(), func(key wayKey) bool { return !slices.Contains(keys, key) }))
}

// TestTheIndexOfWaysFindsWhatAWayLeadsTo verifies that the index gives every way to which another
// one leads, once.
func TestTheIndexOfWaysFindsWhatAWayLeadsTo(test *testing.T) {
	test.Parallel()

	for _, asked := range waysOf(rootOfWays) {
		for _, other := range waysOf(rootOfWays) {
			if found := timesFound(asked, other); asked.leadsTo(other) && found != singleMember {
				test.Errorf("the index gives %+v for %+v %d times", other, asked, found)
			}
		}
	}
}

// TestTheIndexOfWaysGivesNoOtherWay verifies that the index gives a way with known names no way to
// which it does not lead: otherwise a view asks all values of a root again, and each of a hundred
// views passes over a hundred values that are not its own.
func TestTheIndexOfWaysGivesNoOtherWay(test *testing.T) {
	test.Parallel()

	named := slices.DeleteFunc(waysOf(rootOfWays), (*givenOrigin).hasUnnamedStep)

	for _, asked := range named {
		for _, other := range named {
			if timesFound(asked, other) != settings.EmptyLength && !asked.leadsTo(other) {
				test.Errorf("the index gives %+v for %+v", other, asked)
			}
		}
	}
}

// TestWaysOfTwoRootsStandApart verifies that the index never gives a way of another root.
func TestWaysOfTwoRootsStandApart(test *testing.T) {
	test.Parallel()

	for _, asked := range waysOf("one") {
		if slices.ContainsFunc(waysOf("other"), func(other *givenOrigin) bool {
			return timesFound(asked, other) != settings.EmptyLength
		}) {
			test.Errorf("the index gives a way of another root for %+v", asked)
		}
	}
}
