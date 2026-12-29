package analyze

import (
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// TestADoubtedBoundIsFoundInALongCondition checks that a condition which says that an element
// exists counts as doubted, also where a long formula has a name in place of its text.
func TestADoubtedBoundIsFoundInALongCondition(test *testing.T) {
	test.Parallel()

	number := func(name string) smt.Term { return smt.Variable(name, smt.Float) }
	exists := smt.Compare(settings.LessThan, number("index"), number("length"))

	limit, long := number("limit"), number("sum")
	for !strings.HasPrefix(long.Text, settings.SharedNamePrefix) {
		long = smt.Arithmetic("+", long, number("sum"))
	}

	condition := smt.And(smt.Compare(settings.LessThan, long, limit), exists)
	named := smt.Or(condition, smt.Compare(settings.LessThan, limit, long))

	doubted := &doubt{constants: map[string]bool{}, bounds: nil, once: nil}
	doubted.addBound(smt.Not(exists))

	for _, current := range []smt.Term{exists, condition, named, smt.Not(named)} {
		if !doubted.isAbout(current) {
			test.Errorf("%s does not count as doubted", current.Text)
		}
	}

	if doubted.isAbout(smt.Compare(settings.LessThan, long, limit)) {
		test.Error("a condition counts as doubted that says nothing about the element")
	}
}
