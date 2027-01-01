package analyze

import (
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	shimast "github.com/microsoft/typescript-go/shim/ast"
)

// The sizes of the test: the value and the negated value of two parameters.
const (
	leftFalls = iota
	leftRises
	rightFalls
	rightRises
)

func changeOf(from, into *shimast.Node, strict, equal []changeArc) *sizeChange {
	arcs := map[changeArc]bool{}
	for _, arc := range equal {
		arcs[arc] = false
	}

	for _, arc := range strict {
		arcs[arc] = true
	}

	return &sizeChange{from: from, into: into, arcs: arcs}
}

// The changes that the calls of a program make, and whether every endless chain
// of them has a size that falls without an end.
func TestAlwaysFalls(test *testing.T) {
	test.Parallel()

	first, second := new(shimast.Node), new(shimast.Node)
	same := func(size int) changeArc { return changeArc{from: size, into: size} }

	for name, one := range map[string]struct {
		changes []*sizeChange
		want    bool
	}{
		"one value falls": {
			changes: []*sizeChange{changeOf(first, first, []changeArc{same(leftFalls)}, nil)}, want: true,
		},
		"nothing is known": {changes: []*sizeChange{changeOf(first, first, nil, nil)}, want: false},
		"a value stays": {
			changes: []*sizeChange{changeOf(first, first, nil, []changeArc{same(leftFalls), same(leftRises)})},
			want:    false,
		},
		// swing: one call lowers the left value, the other one the right value.
		"each call lowers another value": {
			changes: []*sizeChange{
				changeOf(first, first, []changeArc{same(leftFalls), same(rightRises)}, nil),
				changeOf(first, first, []changeArc{same(leftRises), same(rightFalls)}, nil),
			}, want: false,
		},
		// The left value falls, or it stays and the right value falls.
		"a fixed order": {
			changes: []*sizeChange{
				changeOf(first, first, []changeArc{same(leftFalls)}, nil),
				changeOf(first, first, []changeArc{same(rightFalls)}, []changeArc{same(leftFalls), same(leftRises)}),
			}, want: true,
		},
		"two functions, one of them lowers": {
			changes: []*sizeChange{
				changeOf(first, second, []changeArc{same(leftFalls)}, nil),
				changeOf(second, first, nil, []changeArc{same(leftFalls)}),
			}, want: true,
		},
		"two functions, one of them has a call to itself": {
			changes: []*sizeChange{
				changeOf(first, second, []changeArc{same(leftFalls)}, nil),
				changeOf(second, first, nil, []changeArc{same(leftFalls)}),
				changeOf(second, second, nil, []changeArc{same(leftFalls)}),
			}, want: false,
		},
		// The values change places, and one of them falls on the way.
		"exchanged values": {
			changes: []*sizeChange{changeOf(first, first,
				[]changeArc{{from: leftFalls, into: rightFalls}}, []changeArc{{from: rightFalls, into: leftFalls}})},
			want: true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			if found := alwaysFalls(one.changes); found != one.want {
				test.Errorf("alwaysFalls = %t, want %t", found, one.want)
			}
		})
	}
}

func fallOfLeft() []changeArc { return []changeArc{{from: leftFalls, into: leftFalls}} }

// circleOf are the calls of a circle of functions, each of which lowers the left value,
// except the one from the last function to the first, whose falling values are given.
func circleOf(functions int, falling []changeArc) []*sizeChange {
	left := fallOfLeft()
	codes := make([]*shimast.Node, functions)

	for index := range codes {
		codes[index] = new(shimast.Node)
	}

	changes := make([]*sizeChange, settings.EmptyLength, functions)
	changes = append(changes, changeOf(codes[functions-singleMember], codes[settings.FirstElement], falling, nil))

	for index, code := range codes[singleMember:] {
		changes = append(changes, changeOf(codes[index], code, nil, left))
	}

	return changes
}

// TestAlwaysFallsInALongCircle verifies that a circle of many functions is decided. The
// compositions of its calls are more than settings.SizeChangeLimit.
func TestAlwaysFallsInALongCircle(test *testing.T) {
	test.Parallel()

	const functions = 1000

	for falls, falling := range map[bool][]changeArc{true: fallOfLeft(), false: nil} {
		if found := alwaysFalls(circleOf(functions, falling)); found != falls {
			test.Errorf("alwaysFalls = %t, want %t", found, falls)
		}
	}
}
