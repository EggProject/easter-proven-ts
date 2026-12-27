package analyze_test

import (
	"slices"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A program that is twice as large needs about twice as much. These tests
// analyse a program in two sizes, one twice as large as the other, and compare
// the memory the analysis allocates, which does not depend on the load of the
// machine. What a program without a step allocates is left out.

const endOfFunction = "}\n"

// chainedPrograms have many functions that call one another.
func chainedPrograms() []growingProgram {
	return []growingProgram{
		{
			name: "functions in a circle that write a variable each", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "interface Cell { value: number }\nconst cell0: Cell = { value: 0 };\n" +
				"export function call0(depth: number): number { return depth > 0 ? last(depth - 1) : depth; }\n",
			step: "const cell#: Cell = { value: 0 };\nexport function call#(depth: number): number {\n" +
				"  cell#.value = depth;\n  if (depth > 0) { return call#-(depth - 1); }\n  return depth;\n}\n",
			end: "function last(depth: number): number { return call#(depth); }\n",
		},
		{
			name: "functions in a circle that store their argument", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "interface Box { value: number }\nconst store: Box[] = [];\n" +
				"export function call0(box: Box, depth: number): void { if (depth > 0) { last(box, depth - 1); } }\n",
			step: "export function call#(box: Box, depth: number): void {\n" +
				"  if (depth > 0) { call#-(box, depth - 1); return; }\n  store.push(box);\n}\n",
			end: "function last(box: Box, depth: number): void { call#(box, depth); }\n",
		},
		{
			name: "functions that lend an object to the one before", steps: settings.GrowthStepsOfUsualPrograms,
			start: "interface Cell { value: number }\ninterface Seen { readonly value: number }\n" +
				"export function call0(cell: Seen, depth: number): number { return cell.value + depth; }\n",
			step: "const cell#: Cell = { value: 0 };\nexport function call#(cell: Seen, depth: number): number {\n" +
				"  cell#.value = depth;\n  let own: Cell = { value: 1 };\n  if (depth > 1) { own = { value: 2 }; }\n" +
				"  return call#-(own, depth);\n}\n",
			end: "",
		},
		{
			name: "functions that call the one before", steps: settings.GrowthStepsOfUsualPrograms,
			start: "export function call0(depth: number): number { return depth; }\n",
			step: "let count# = 0;\nexport function call#(depth: number): number {\n" +
				"  count# = depth;\n  return call#-(count#);\n}\n",
			end: "",
		},
		{
			name: "functions that call the one before and change an object", steps: settings.GrowthStepsOfUsualPrograms,
			start: "interface Cell { value: number }\nexport function call0(depth: number): number { return depth; }\n",
			step: "const cell#: Cell = { value: 0 };\nexport function call#(depth: number): number {\n" +
				"  cell#.value = depth;\n  return call#-(depth);\n}\n",
			end: "",
		},
	}
}

// namesakePrograms have many methods of one name.
func namesakePrograms() []growingProgram {
	return []growingProgram{
		{
			name: "classes and interfaces with a method of the same name", steps: settings.GrowthStepsOfUsualPrograms,
			start: "",
			step: "interface Like# { price: number; lower(): void }\n" +
				"class Shelf# { price: number = 1; lower(): void { this.price = 2; } }\n" +
				"export function use#(shelf: Shelf#, like: Like#): void { shelf.lower(); like.lower(); }\n",
			end: "",
		},
	}
}

// repeatingPrograms have a step that is written many times.
func repeatingPrograms() []growingProgram {
	return []growingProgram{
		{
			name: "values stored in one list", steps: settings.GrowthStepsOfUsualPrograms,
			start: "interface Box { value: number; other: number }\nexport function run(): number {\n" +
				"  const list: Box[] = [];\n",
			step: "  const box#: Box = { value: #, other: 2 };\n  list.push(box#);\n",
			end:  "  return list.length;\n}\n",
		},
		{
			name: "the elements of an array literal", steps: settings.GrowthStepsOfCheapPrograms,
			start: "export const table: readonly string[] = [\n", step: "  \"word#\",\n", end: "];\n",
		},
		{
			name: "awaits in one function", steps: settings.GrowthStepsOfUsualPrograms,
			start: "export function start(load: (index: number) => Promise<number>, " +
				"run: (task: () => Promise<void>) => void): void {\n  run(async (): Promise<void> => {\n",
			step: "    await load(#);\n", end: "  });\n}\n",
		},
		{
			name: "calls that can go on after an error", steps: settings.GrowthStepsOfUsualPrograms,
			start: "interface Item { price: number }\nasync function change(item: Item): Promise<number> {\n" +
				"  await Promise.resolve(1);\n  item.price = 2;\n  return 1;\n}\n" +
				"export async function run(): Promise<void> {\n",
			step: "  const item#: Item = { price: 1 };\n" +
				"  try { await Promise.all([change(item#), change({ price: 1 })]); }\n" +
				"  catch { throw new Error(\"#\"); }\n",
			end: endOfFunction,
		},
		{
			name: "copies of objects with a getter", steps: settings.GrowthStepsOfCheapPrograms,
			start: "interface Box { readonly value: number }\nexport const box: Box = { value: 1 };\n",
			step: "export const box#: Box = { get value(): number { return #; } };\n" +
				"export const copy#: Box = { ...box };\n",
			end: "",
		},
		{
			name: "variables and conditions", steps: settings.GrowthStepsOfUsualPrograms,
			start: "export function run(first: number, act: (value: number) => void): void {\n",
			step:  "  const name#: number = first;\n  if (name# > 0) { act(first); }\n", end: endOfFunction,
		},
		{
			name: "functions with a return type of their own", steps: settings.GrowthStepsOfCheapestPrograms,
			start: "", step: "export function name#(value: string): string[] { return [value]; }\n", end: "",
		},
		{
			name: "keys from the variable before", steps: settings.GrowthStepsOfCheapPrograms,
			start: "interface Two { a: number; b: number }\nexport function run(two: Two, flag: boolean): void {\n" +
				"  const key0: \"a\" | \"b\" = flag ? \"a\" : \"b\";\n",
			step: "  const key#: \"a\" | \"b\" = key#-;\n  two[key#] = #;\n", end: endOfFunction,
		},
	}
}

// TestAProgramTwiceAsLargeTakesTwiceAsMuch verifies that the analysis does not
// copy or walk everything it knows again for every step of a program.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestAProgramTwiceAsLargeTakesTwiceAsMuch(test *testing.T) {
	programs := slices.Concat(repeatingPrograms(), chainedPrograms(), namesakePrograms())
	allocated(test, programs[settings.FirstElement].text(firstStep))

	empty := allocated(test, "")

	for index := range programs {
		program := &programs[index]

		test.Run(program.name, func(test *testing.T) {
			small := allocated(test, program.text(program.steps)) - empty
			large := allocated(test, program.text(program.steps*twice)) - empty

			test.Logf("%d steps allocate %d bytes, and twice as many %d", program.steps, small, large)

			if large > small*settings.LargestTestGrowthPerDoubling {
				test.Errorf("%d steps allocate %d bytes, and twice as many %d", program.steps, small, large)
			}
		})
	}
}
