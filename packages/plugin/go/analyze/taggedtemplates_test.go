package analyze_test

import (
	"fmt"
	"strings"
	"testing"
)

// TestTaggedTemplates analyses a module that calls every kind of function with a tagged
// template. Such a call has no list of arguments, and code that asks for one stops the
// plugin without a message. The control has to be found, and so have the loops that a
// tag fills again.
func TestTaggedTemplates(test *testing.T) {
	test.Parallel()

	tags := []string{
		"list.push", "list.concat", "list.map", "list.forEach", "list.sort", "list.splice", "list.reduce",
		"list.flatMap",
		"Array.from", "Object.assign", "Object.keys", "Object.freeze", "Object.defineProperty", "Reflect.set",
		"Reflect.apply", "String.raw", "JSON.stringify", "JSON.parse", "Promise.all", "Promise.resolve",
		"new Set<unknown>().add", "new Map<unknown, unknown>().set", "Math.max", "queueMicrotask", "own", "own.call",
		"own.bind", "given", "steps", "holder.run",
	}

	var module strings.Builder

	module.WriteString(`
type Tag = (...texts: readonly unknown[]) => unknown;
const own: Tag = (...texts: readonly unknown[]): unknown => texts.length;
function* steps(...texts: readonly unknown[]): Generator<number, void> { yield texts.length; }
class Holder { public run(...texts: readonly unknown[]): unknown { return texts.length; } }
export function control(): PositiveInteger { return 0; }
`)

	for index, tag := range tags {
		fmt.Fprintf(&module, "export function tagged%d(given: Tag): void { const holder = new Holder(); "+
			"const list: unknown[] = [1]; while (list.length > 0) { list.pop(); list.push(1); "+
			"(%s as unknown as Tag)`a${1}b${(): number => 1}`; } void holder; void given; void steps; }\n", index, tag)
	}

	reported := strings.Join(analyzeSource(test, module.String()), "\n")
	if !strings.Contains(reported, "Contract violated: return value of control") {
		test.Errorf("the control is missing:\n%s", reported)
	}

	for index := range tags {
		if !strings.Contains(reported, fmt.Sprintf("while loop in tagged%d.", index)) {
			test.Errorf("no message about the loop with the tag %s", tags[index])
		}
	}
}
