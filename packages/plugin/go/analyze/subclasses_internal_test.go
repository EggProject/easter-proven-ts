package analyze

import (
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// TestEveryExtendedClassHasItsSubclass verifies that no number of types beside a
// class hides that another one extends it: the search for the classes behind a
// class ends by itself, so a limit would only leave some of them out.
func TestEveryExtendedClassHasItsSubclass(test *testing.T) {
	test.Parallel()

	var parts, names strings.Builder

	for index := range settings.MaximumSearchedTypes {
		number := strconv.Itoa(index)
		parts.WriteString("interface Part" + number + " { readonly part" + number + ": number }\n")
		names.WriteString("Part" + number + " & ")
	}

	analyzer := loaded(test, parts.String()+"export class Last { lower(): void {} }\n"+
		"declare const Mixed: new () => "+names.String()+"Last;\n"+
		"export class Shelf extends Mixed { override lower(): void {} }\n")

	if subclasses := analyzer.memberIndex().subclasses; len(subclasses) != singleArgument {
		test.Errorf("want Last with its subclass Shelf, got %d classes", len(subclasses))
	}
}
