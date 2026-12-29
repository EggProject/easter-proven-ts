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
			"export function run(): void {\n  const queue: number[] = new (mixed(Array))();\n  queue.push(1);\n" + drained,
		"a list behind the type of a record": "const queue: number[] = [1];\n" +
			"function put(target: Record<string, unknown>, key: string, value: unknown): void { target[key] = value; }\n" +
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
