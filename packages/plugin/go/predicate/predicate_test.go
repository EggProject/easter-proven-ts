package predicate

import (
	"encoding/json"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/ts-contracts/plugin/internal/testenv"
)

var library = []struct {
	name, src string
	base      Base
}{
	{"NonNegative", "n >= 0", BaseNumber},
	{"PositiveInt", "Number.isInteger(n) && n > 0", BaseNumber},
	{"NonEmptyString", "s.length > 0", BaseString},
	{"Percent", "n >= 0 && n <= 100", BaseNumber},
}

// TestParseAcceptsLibraryConditions verifies every condition shipped in
// @ts-contracts/types is inside the whitelisted grammar.
func TestParseAcceptsLibraryConditions(t *testing.T) {
	for _, c := range library {
		p, err := Parse(c.src, c.base)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if p.Root.Sort != SortBool {
			t.Fatalf("%s: not boolean", c.name)
		}
	}
	extra := []string{"-n < 0.5", "!(n === 1) || n !== 2", "(n + 1) * 2 / 4 - 3 >= 0", "Number.isFinite(n) && true"}
	for _, src := range extra {
		if _, err := Parse(src, BaseNumber); err != nil {
			t.Fatalf("%q: %v", src, err)
		}
	}
}

// TestParseRejectsInjection verifies that anything outside the grammar is a
// parse error, so no predicate text can become executable code.
func TestParseRejectsInjection(t *testing.T) {
	attacks := []string{
		"n > 0 || (globalThis.pwned = 1, true)",
		"n > 0; process.exit(1)",
		"n > 0 && eval(\"1\")",
		"n.constructor",
		"n[\"constructor\"]",
		"Number.parseFloat(n) > 0",
		"Number.constructor",
		"`${n}`",
		"\\u006e > 0",
		"n > 0 /* */",
		"n => n",
		"x > 0",
		"n = 1",
		"n == 1",
		"n % 2 === 0",
		"",
		"n >",
		"(n > 0",
		"n > 0)",
		"1.2.3 > n",
		"n.length > 0",
	}
	for _, src := range attacks {
		if _, err := Parse(src, BaseNumber); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
	for _, src := range []string{"s > 0", "s.constructor", "s.length.constructor", "s === 1"} {
		if _, err := Parse(src, BaseString); err == nil {
			t.Errorf("accepted %q for a string contract", src)
		}
	}
}

var allowedJSTokens = map[string]bool{"typeof": true, "v": true, "length": true, "true": true, "false": true, "number": true, "string": true}

// TestJSUsesNoGlobals verifies the generated runtime check references only
// the checked value, so patched globals or prototypes cannot change it.
func TestJSUsesNoGlobals(t *testing.T) {
	ident := regexp.MustCompile(`[A-Za-z_$][A-Za-z0-9_$]*`)
	for _, c := range library {
		p, _ := Parse(c.src, c.base)
		js := p.JS("v")
		for _, id := range ident.FindAllString(js, -1) {
			if !allowedJSTokens[id] {
				t.Errorf("%s: generated check %q references %q", c.name, js, id)
			}
		}
	}
}

// TestJSMatchesPredicateSemantics evaluates the generated check and the
// original condition in node for edge values and requires equal answers.
func TestJSMatchesPredicateSemantics(t *testing.T) {
	node := testenv.Node(t)
	values := `[0, -0, 1, -1, 0.5, 1.5, 100, 100.5, 101, 2**53, NaN, Infinity, -Infinity, "", "a", "\u{1F600}", null, undefined, true, {}]`
	for _, c := range library {
		p, _ := Parse(c.src, c.base)
		guard := "typeof " + c.base.Binder() + ` === "` + c.base.String() + `"`
		script := `const values = ` + values + `;
const generated = (v) => ` + p.JS("v") + `;
const reference = (` + c.base.Binder() + `) => ` + guard + ` && (` + c.src + `);
const out = values.map((x) => [String(x), generated(x), reference(x)]);
console.log(JSON.stringify(out));`
		out, err := exec.Command(node, "-e", script).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: node failed: %v\n%s", c.name, err, out)
		}
		var rows [][3]any
		if err := json.Unmarshal(out, &rows); err != nil {
			t.Fatalf("%s: %v\n%s", c.name, err, out)
		}
		for _, r := range rows {
			if r[1] != r[2] {
				t.Errorf("%s(%v): generated %v, reference %v", c.name, r[0], r[1], r[2])
			}
		}
	}
}

// TestFormatIsCanonical verifies messages render the AST, not the source.
func TestFormatIsCanonical(t *testing.T) {
	p, _ := Parse("  Number.isInteger( n )&&n>0 ", BaseNumber)
	if got := p.Format(); got != "Number.isInteger(n) && n > 0" {
		t.Fatalf("got %q", got)
	}
	if got := FormatNumber(1e21); got != "1e+21" {
		t.Fatalf("got %q", got)
	}
	if got := FormatNumber(1234567); got != "1234567" {
		t.Fatalf("got %q", got)
	}
	if !strings.Contains(FormatNumber(5e-324), "e-324") {
		t.Fatalf("got %q", FormatNumber(5e-324))
	}
}
