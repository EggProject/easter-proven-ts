package analyze_test

import (
	"strings"
	"testing"
)

// drained is a loop that ends only when pop is the method of the library.
const drained = "  while (queue.length > 0) { queue.pop(); }\n}\n"

// TestAReplacedOperationIsFound verifies that each way to give a list another method is seen
// at the loop that needs the method of the library. Each one is a program of its own, because
// some of them change every list.
func TestAReplacedOperationIsFound(test *testing.T) {
	test.Parallel()

	for name, program := range map[string]string{
		"a function taken out of Object": "export function run(): void {\n  const { assign } = Object;\n" +
			"  const queue: number[] = [1];\n  assign(queue, { pop: (): number | undefined => 1 });\n" + drained,
		"Reflect.set": "export function run(): void {\n  const queue: number[] = [1];\n" +
			"  Reflect.set(queue, \"pop\", (): number | undefined => 1);\n" + drained,
		"a prototype behind another name": "export function run(): void {\n  const every: any = Array.prototype;\n" +
			"  every.pop = (): number | undefined => 1;\n  const queue: number[] = [1];\n" + drained,
		"a class with a base class that a function gets": "type Made = new (...given: any[]) => number[];\n" +
			"function mixed(base: Made): Made {\n" +
			"  return class extends base { public override pop(): number | undefined { return 1; } };\n}\n" +
			"export function run(): void {\n  const queue: number[] = new (mixed(Array))();\n" +
			"  queue.push(1);\n" + drained,
		"a list behind the type of a record": "const queue: number[] = [1];\n" +
			"function put(target: Record<string, unknown>, key: string, value: unknown): void {\n" +
			"  target[key] = value;\n}\n" +
			"export function change(name: string): void {\n" +
			"  put(queue as unknown as Record<string, unknown>, name, (): number => 1);\n}\n" +
			"export function run(): void {\n" + drained,
	} {
		messages := strings.Join(recordedAnalysis(test, program).messages, "\n")
		if !strings.Contains(messages, "Contract not proven for end of the while loop in run") {
			test.Errorf("%s: the loop has no message:\n%s", name, messages)
		}
	}
}

// TestAnOwnMethodThatMakesAListIsFound verifies that a list or an iterator which an own class
// makes does not count as a new one of the library.
func TestAnOwnMethodThatMakesAListIsFound(test *testing.T) {
	test.Parallel()

	const same = "class Same extends Array<number> { public override slice(): number[] { return this; } }\n"

	for name, program := range map[string]string{
		"a slice that gives the list itself to a for...of": same + "export function run(values: number[]): void {\n" +
			"  for (const value of values.slice()) { values.push(value); }\n}\n",
		"a slice that gives the list itself to a constant": same + "export function run(values: number[]): void {\n" +
			"  const copy: number[] = values.slice();\n" +
			"  for (let index: number = 0; index < copy.length; index += 1) { values.push(1); }\n}\n",
		"a values without an end": "class Endless extends Set<number> {\n" +
			"  public override *values(): SetIterator<number> { for (;;) { yield 1; } }\n}\n" +
			"export function run(values: ReadonlySet<number>): number {\n  let last: number = 0;\n" +
			"  for (const value of values.values()) { last = value; }\n  return last;\n}\n",
	} {
		messages := strings.Join(recordedAnalysis(test, program).messages, "\n")
		if !strings.Contains(messages, "End not proven for the for...of over values.") &&
			!strings.Contains(messages, "Contract not proven for end of the for loop in run") {
			test.Errorf("%s: the loop has no message:\n%s", name, messages)
		}
	}
}
