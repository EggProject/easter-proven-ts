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
				"export function call0(depth: PositiveOrZeroInteger): number {\n" +
				"  return depth > 0 ? last(depth - 1) : depth;\n}\n",
			step: "const cell#: Cell = { value: 0 };\nexport function call#(depth: PositiveOrZeroInteger): number {\n" +
				"  cell#.value = depth;\n  if (depth > 0) { return call#-(depth - 1); }\n  return depth;\n}\n",
			end: "function last(depth: PositiveOrZeroInteger): number { return call#(depth); }\n",
		},
		{
			name: "functions in a circle that store their argument", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "interface Box { value: number }\nconst store: Box[] = [];\n" +
				"export function call0(box: Box, depth: PositiveOrZeroInteger): void {\n" +
				"  if (depth > 0) { last(box, depth - 1); }\n}\n",
			step: "export function call#(box: Box, depth: PositiveOrZeroInteger): void {\n" +
				"  if (depth > 0) { call#-(box, depth - 1); return; }\n  store.push(box);\n}\n",
			end: "function last(box: Box, depth: PositiveOrZeroInteger): void { call#(box, depth); }\n",
		},
		{
			name: "walks through a tree that hand on a list", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "interface Tree { readonly children: readonly Tree[] }\n",
			step: "function call#(tree: Tree, seen: Tree[]): void {\n  seen.push({ children: [] });\n" +
				"  for (const child of tree.children) { call#(child, seen); }\n}\n" +
				"export function run#(tree: Tree): void { const seen: Tree[] = []; call#(tree, seen); }\n",
			end: "",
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

// pagePrograms have many functions that change a page and many listeners.
func pagePrograms() []growingProgram {
	return []growingProgram{
		{
			name: "listeners that raise the next event", steps: settings.GrowthStepsOfUsualPrograms,
			start: "const target = new EventTarget();\nexport function call0(): void { console.log(0); }\n",
			step: "target.addEventListener(\"event#\", (): void => { call#-(); });\nexport function call#(): void {\n" +
				"  const item = document.createElement(\"li\");\n  item.textContent = \"text\";\n" +
				"  document.body.append(item);\n" +
				"  target.dispatchEvent(new Event(\"event#\"));\n}\n",
			end: "",
		},
		{
			name: "clicks on elements with listeners", steps: settings.GrowthStepsOfUsualPrograms,
			start: "export function call0(): void { console.log(0); }\n",
			step: "const link# = document.createElement(\"a\");\nlink#.onclick = (): void => { call#-(); };\n" +
				"export function call#(): void { document.body.append(link#); link#.click(); }\n",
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
		{
			name: "objects that get a hidden function under a key", steps: settings.GrowthStepsOfUsualPrograms,
			start: "interface Named { readonly name: string }\nconst hidden: Named = (): void => {};\n",
			step: "const kinds# = { lower: (): void => {} };\n" +
				"export function put#(key: string): void { (kinds# as any)[key] = hidden; }\n" +
				"export function use#(): void { kinds#.lower(); }\n",
			end: "",
		},
		{
			name: "dictionaries of a project that hides a function", steps: settings.GrowthStepsOfUsualPrograms,
			start: "export function log(value: unknown): string { return typeof value; }\nlog((): void => {});\n",
			step: "interface Goods# { readonly id: string; readonly weight#: number }\n" +
				"const all#: Record<string, Goods#> = {};\n" +
				"class Shop# { public add(goods: Goods#): void { all#[goods.id] = goods; } }\n" +
				"export function copy#(goods: Goods#): object { return Object.assign({}, { [goods.id]: goods }); }\n" +
				"export function sum#(goods: readonly Goods#[]): string { const shop: Shop# = new Shop#(); " +
				"for (const one of goods) { shop.add(one); } return String(Object.values(all#).length); }\n",
			end: "",
		},
	}
}

// lendingPrograms give an object to a function that nobody can name, whose type is compared
// with the types of the project.
func lendingPrograms() []growingProgram {
	return []growingProgram{
		{
			name: "interfaces that hold the one before", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "interface Part0 { price: PositiveOrZeroNumber }\n",
			step: "interface Part# { name#: string; next: Part#- }\n" +
				"export function call#(look: (part: Part#) => void, part: Part#): void { look(part); }\n",
			end: "",
		},
		{
			name: "interfaces that promise the one before", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "interface Part0 { price: number }\n",
			step: "interface Part# { name#: string; next: Promise<Part#-> }\n" +
				"export function call#(look: (part: Promise<Part#>) => void, part: Promise<Part#>): void {\n" +
				"  look(part);\n}\n",
			end: "",
		},
		{
			name: "callbacks for a generic type", steps: settings.GrowthStepsOfUsualPrograms,
			start: "interface Box<Value> { value: Value }\n",
			step: "interface Good# { price: PositiveOrZeroNumber; name#: string }\n" +
				"export function call#(look: (box: Box<Good#>) => void, box: Box<Good#>): void { look(box); }\n",
			end: "",
		},
		{
			name: "classes that store what they get", steps: settings.GrowthStepsOfUsualPrograms,
			start: "interface Good { price: PositiveOrZeroNumber }\n",
			step: "class Shelf# { kept#: Good[] = []; take(good: Good): void { this.kept#.push(good); } }\n" +
				"export function use#(shelf: Shelf#, own: Good): void { shelf.take(own); }\n",
			end: "",
		},
		{
			name: "members of a union that a conditional type writes out", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "interface Good { price: PositiveOrZeroNumber; size: string }\n" +
				"export function change(other: { price: number; weight: number }): void { other.price = 2; }\n" +
				"export function call(look: (good: Good) => void, good: Good): void { look(good); }\n" +
				"type Pair<First, Last> = First extends string ? Last extends string ? " +
				"{ readonly first: First; readonly last: Last } : never : never;\n" +
				"export interface Held<First extends Name, Last extends Name> { readonly pair: Pair<First, Last> }\n" +
				"type Name = \"name0\"\n",
			step: "  | \"name#\"\n", end: ";\n",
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

// endingPrograms have many loops and recursions, whose end is proven.
func endingPrograms() []growingProgram {
	return []growingProgram{
		{
			name:  "walks of an object of a class behind the namespace of its module",
			steps: settings.GrowthStepsOfCheapestPrograms,
			start: "import * as shop from \"./main\";\n" +
				"export class Item { readonly next: Item | undefined; " +
				"constructor(next: Item | undefined) { this.next = next; } }\n" +
				"export function depth(item: Item): number { " +
				"return item.next === undefined ? 1 : depth(item.next); }\n",
			step: "export function run#(): number { return shop.depth(new shop.Item(undefined)); }\n",
			end:  "",
		},
		{
			name: "functions with a loop with a counter", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "",
			step: "export function run#(limit: PositiveInteger, act: (value: number) => void): void {\n" +
				"  for (let index# = 0; index# < limit; index# += 1) { act(index#); }\n}\n",
			end: "",
		},
		{
			name: "functions with a loop over a list", steps: settings.GrowthStepsOfUsualPrograms,
			start: "",
			step: "export function sum#(values: readonly number[]): number {\n" +
				"  let sum: number = 0;\n  for (const value of values) { sum += value; }\n  return sum;\n}\n",
			end: "",
		},
		{
			name: "functions that grow a list and walk along it", steps: settings.GrowthStepsOfUsualPrograms,
			start: "",
			step: "export function copy#(values: readonly number[]): number[] {\n" +
				"  const copied: number[] = [];\n  for (const value of values) { copied.push(value); }\n" +
				"  for (const value of copied) { values.indexOf(value); }\n  return copied;\n}\n",
			end: "",
		},
		{
			name: "recursions along a tree", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "",
			step: "interface Tree# { readonly parts: readonly Tree#[] }\n" +
				"export function count#(tree: Tree#): number {\n  let sum: number = 1;\n" +
				"  for (const part of tree.parts) { sum += count#(part); }\n  return sum;\n}\n",
			end: "",
		},
		{
			name: "recursions that count down", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "",
			step: "export function fall#(depth: PositiveOrZeroInteger): number {\n" +
				"  return depth > 0 ? fall#(depth - 1) : 0;\n}\n",
			end: "",
		},
		{
			name: "callbacks that run each other", steps: settings.GrowthStepsOfUsualPrograms,
			start: "const run0 = (): number => 1;\n",
			step:  "const run# = (): number => run#-();\nexport const held# = { run: run# };\n", end: "",
		},
	}
}

// loopPrograms have many loops whose end the call graph or the loops around them prove.
func loopPrograms() []growingProgram {
	return []growingProgram{
		{
			name: "functions with a loop in a loop", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "",
			step: "export function read#(text: string): number {\n  let position = 0;\n  let count = 0;\n" +
				"  while (position < text.length) {\n" +
				"    while (position < text.length && text.charAt(position) === \" \") { position += 1; }\n" +
				"    position += 1;\n    count += 1;\n  }\n  return count;\n}\n",
			end: "",
		},
		{
			name: "loops that call a method of a class", steps: settings.GrowthStepsOfUsualPrograms,
			start: "",
			step: "class Store# {\n  private readonly kept: number[] = [];\n" +
				"  add(value: number): void { this.kept.push(value); }\n}\n" +
				"export function fill#(values: readonly number[]): Store# {\n  const store = new Store#();\n" +
				"  for (const value of values) { store.add(value); }\n  return store;\n}\n",
			end: "",
		},
		{
			name: "loops that take from a list", steps: settings.GrowthStepsOfUsualPrograms,
			start: "",
			step: "export function drain#(count: number): number {\n  const waiting: number[] = [count, 2, 3];\n" +
				"  let sum = 0;\n  while (waiting.length > 0) { sum += waiting.pop() ?? 0; }\n  return sum;\n}\n",
			end: "",
		},
		{
			name: "functions that put an element of a list into a set", steps: settings.GrowthStepsOfCostlyPrograms,
			start: "interface Tree { readonly children: readonly Tree[] }\n",
			step: "export function put#(root: Tree): number {\n  const open: Tree[] = [root];\n" +
				"  const seen = new Set<Tree>();\n  const tree = open.pop();\n" +
				"  if (tree !== undefined) { seen.add(tree); }\n  return seen.size;\n}\n",
			end: "",
		},
	}
}

// writingPrograms have a step that writes an object or a variable, and one that reads it later.
func writingPrograms() []growingProgram {
	const (
		start = "interface Cell { value: number }\nfunction act(cell: Cell): void { cell.value = 1; }\n" +
			"let kept: Cell = { value: 0 };\nexport function run(given: Cell, items: Cell[]): number {\n" +
			"  const own0: Cell = { value: 0 };\n"
		end = "  return own0.value;\n}\n"
	)

	return []growingProgram{
		{
			name: "objects of one function beside calls", steps: settings.GrowthStepsOfUsualPrograms,
			start: start, step: "  const own#: Cell = { value: # };\n  act(given);\n  act(own#-);\n", end: end,
		},
		{
			name: "writes of one field", steps: settings.GrowthStepsOfUsualPrograms,
			start: start, step: "  own0.value = #;\n  given.value = #;\n", end: end,
		},
		{
			name: "loops that write", steps: settings.GrowthStepsOfCostlyPrograms,
			start: start, step: "  for (const item of items) { item.value = own0.value; }\n", end: end,
		},
		{
			name: "writes of a variable of the module", steps: settings.GrowthStepsOfUsualPrograms,
			start: start, step: "  kept = { value: # };\n  own0.value = kept.value;\n", end: end,
		},
		{
			name: "variables of the module that a function each writes", steps: settings.GrowthStepsOfUsualPrograms,
			start: "", step: "let kept# = 0;\nexport function put#(): number { kept# = #; return kept#; }\n", end: "",
		},
		{
			name: "copies of a changed object", steps: settings.GrowthStepsOfUsualPrograms,
			start: start, step: "  own0.value = #;\n  const own#: Cell = { ...own0 };\n", end: end,
		},
	}
}

// steppingPrograms have a step that runs code without a call: any of the generators or of the
// functions behind Symbol.hasInstance can run there.
func steppingPrograms() []growingProgram {
	return []growingProgram{
		{
			name: "loops beside generators", steps: settings.GrowthStepsOfUsualPrograms,
			start: "interface Cell { value: number }\n",
			step: "function* steps#(cell: Cell): Generator<number, void, void> { yield cell.value; }\n" +
				"export function run#(cell: Cell, values: Iterable<number>): number {\n" +
				"  for (const one of steps#(cell)) { if (one > #) { break; } }\n" +
				"  const [first] = values;\n  return first ?? cell.value;\n}\n",
			end: "",
		},
		{
			name: "tests of instances", steps: settings.GrowthStepsOfUsualPrograms,
			start: "interface Cell { value: number }\n",
			step: "class Kind# { static [Symbol.hasInstance](cell: Cell): boolean { return cell.value > #; } }\n" +
				"export function run#(cell: Cell): number { return cell instanceof Kind# ? cell.value : #; }\n",
			end: "",
		},
		{
			name: "tests of instances that ask for a condition", steps: settings.GrowthStepsOfUsualPrograms,
			start: "interface Good { value: PositiveOrZeroNumber }\n",
			step: "class Kind# { static [Symbol.hasInstance](cell: Good): boolean { return cell.value > #; } }\n" +
				"export function run#(cell: Good): number { return cell instanceof Kind# ? cell.value : #; }\n",
			end: "",
		},
		{
			name: "blocks with using", steps: settings.GrowthStepsOfUsualPrograms,
			start: "",
			step: "class Held# { count#: number = 0; [Symbol.dispose](): void { this.count# = #; } }\n" +
				"export function run#(): number { using held = new Held#(); return held.count#; }\n",
			end: "",
		},
		{
			name: "methods of the library on iterators of classes", steps: settings.GrowthStepsOfUsualPrograms,
			start: "",
			step: "class Steps# extends Iterator<number, undefined, undefined> {\n" +
				"  count#: number = 0;\n" +
				"  next(): IteratorResult<number, undefined> {\n" +
				"    this.count# = #;\n    return { done: true, value: undefined };\n  }\n" +
				"}\n" +
				"export function run#(steps: Steps#): number { return steps.take(1).toArray().length; }\n",
			end: "",
		},
	}
}

// TestAProgramTwiceAsLargeTakesTwiceAsMuch verifies that the analysis does not
// copy or walk everything it knows again for every step of a program.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestAProgramTwiceAsLargeTakesTwiceAsMuch(test *testing.T) {
	programs := slices.Concat(
		repeatingPrograms(), writingPrograms(), chainedPrograms(), pagePrograms(), namesakePrograms(),
		lendingPrograms(), endingPrograms(), loopPrograms(), graphPrograms(), coupledPrograms(), steppingPrograms(),
	)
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
