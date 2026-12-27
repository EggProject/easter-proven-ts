package analyze_test

import (
	"runtime/debug"
	"runtime/metrics"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// A walk that forgets what it has seen does the same work once for every way to
// it, and the ways double with every step of some programs. These tests analyse
// such a program in two sizes and compare the memory the analysis allocates,
// which does not depend on the load of the machine.

// growingProgram is a kind of program of which one is analysed with a number of
// steps, and one with furtherSteps more.
type growingProgram struct {
	name, start, step, end string
	steps                  int
}

const (
	firstStep = 1
	// furtherSteps make a walk that doubles at every step four times as long.
	furtherSteps = 2
	// largestGrowth is how many times more memory they can need.
	largestGrowth = 1.5
	// The number of steps after which a doubling walk needs more memory than the
	// rest of the analysis.
	fewSteps  = 14
	manySteps = 18
	// endlessSteps is for a walk that takes time and no memory: when each step
	// doubles it, the test does not end before the time limit of the tests.
	endlessSteps = 40
	// distance makes the second bound of a step larger than the first one.
	distance = 100
)

// text is the program with a number of steps. In the texts, # stands for the
// number of a step, #- for that of the step before, and #+ for a larger
// number.
func (program *growingProgram) text(steps int) string {
	numbered := func(text string, step int) string {
		return strings.NewReplacer(
			"#-", strconv.Itoa(step-firstStep),
			"#+", strconv.Itoa(step+distance), "#", strconv.Itoa(step),
		).Replace(text)
	}

	var text strings.Builder

	text.WriteString(program.start)

	for step := firstStep; step <= steps; step++ {
		text.WriteString(numbered(program.step, step))
	}

	text.WriteString(numbered(program.end, steps))

	return text.String()
}

// hiddenFunction makes the analysis look for functions in every type.
const hiddenFunction = `
export class Title { readonly valueOf: string; constructor(text: string) { this.valueOf = text; } }
export function show(title: Title): string { return ` + "`${title}`" + `; }
`

// growingPrograms have two ways from each step to the one before.
func growingPrograms() []growingProgram {
	return []growingProgram{
		{
			name: "an object that a call gives back from two arguments", steps: fewSteps,
			start: "interface Box { readonly value: number }\n" +
				"function pick(a: Box, b: Box): Box { return a.value > b.value ? a : b; }\n" +
				"export function run(left0: Box, right0: Box): Box {\n",
			step: "  const left# = pick(left#-, right#-);\n  const right# = pick(left#, left#-);\n",
			end:  "  return right#;\n}\n",
		},
		{
			name: "an object chosen by conditions", steps: manySteps,
			start: "interface Item { price: PositiveOrZeroNumber }\n" +
				"export function run(first: Item, other: Item, d: number): Item {\n  let best: Item = first;\n",
			step: "  if (d > #) { if (d < #+) { best = other; } }\n",
			end:  "  return best;\n}\n",
		},
		{
			name: "a function type with the one before in it", steps: manySteps,
			start: "type Step0 = (name: string) => void;\n",
			step:  "type Step# = (next: Step#-) => Step#-;\n",
			end:   "export function same(step: Step#): Step# { return step; }\n" + hiddenFunction,
		},
		{
			name: "a field made from that of the class before", steps: manySteps,
			start: "interface Point { x: number }\nclass Shape0 { point = { x: 1 } as Point; }\n",
			step:  "class Shape# { point = Math.random() > 0.5 ? new Shape#-().point : new Shape#-().point; }\n",
			end:   "export function move(shape: Shape#): void { const point = shape.point; point.x = 5; }\n",
		},
		{
			name: "a value on both sides of a condition", steps: fewSteps,
			start: "interface Holder { next: unknown }\nexport function run(flag: boolean, held0: Holder): unknown {\n",
			step:  "  const held# = { next: flag ? held#-.next : held#-.next };\n",
			end:   "  return held#;\n}\n",
		},
		{
			name: "an array literal that spreads the ones before", steps: fewSteps,
			start: "export function run(left0: readonly number[], right0: readonly number[]): " +
				"number {\n  let last: number = 0;\n",
			step: "  const left# = [...left#-, ...right#-];\n  const right# = [...left#, ...left#-];\n",
			end:  "  for (const one of right#) { last = one; }\n  return last;\n}\n",
		},
	}
}

// sharingPrograms name one object in two ways at each step, and then do what
// makes the analysis search the last value for something.
func sharingPrograms() []growingProgram {
	const (
		begin = "interface Item { price: PositiveOrZeroNumber }\ninterface Plain { price: number }\n" +
			"function lower(item: Plain): void { item.price = -1; }\n"
		loop  = "  const own: Item = { price: 3 };\n  for (let turn = 0; turn < 3; turn++) { lower(own); }\n"
		twice = "  const held# = { left: held#-, right: held#- };\n"
	)

	return []growingProgram{
		{
			name: "two variables that conditions exchange, before a loop", steps: manySteps,
			start: begin + "export function run(d: number): number {\n" +
				"  let left: Item = { price: 1 };\n  let right: Item = { price: 2 };\n",
			step: "  if (d > #) { left = right; }\n  if (d < #+) { right = left; }\n",
			end:  loop + "  return left.price + right.price;\n}\n",
		},
		{
			name: "two variables that conditions exchange, written through one of them", steps: endlessSteps,
			start: begin + "export function run(d: number): number {\n" +
				"  let left: Item = { price: 1 };\n  let right: Item = { price: 2 };\n",
			step: "  if (d > #) { left = right; }\n  if (d < #+) { right = left; }\n",
			end:  "  left.price = 3;\n  return right.price;\n}\n",
		},
		{
			name: "a literal that names one object twice, before a loop", steps: manySteps,
			start: begin + "export function run(): boolean {\n  const held0 = { price: 1 };\n", step: twice,
			end: loop + "  return held#.left === held#.right;\n}\n",
		},
		{
			name: "a literal that names one object twice, taken by a pattern", steps: manySteps,
			start: "export function run(box: { kept: unknown }): void {\n  const held0 = { price: 1 };\n", step: twice,
			end: "  [box.kept] = [held#];\n}\n",
		},
		{
			name: "a literal that names one object twice, stored under a weaker type", steps: manySteps,
			start: "export function run(): void {\n  const held0 = { price: 1 };\n",
			step:  twice,
			end:   "  const last: Record<string, unknown> = held#;\n}\n",
		},
	}
}

// TestTheWaysToOneThingAreWalkedOnce verifies that the analysis does not repeat
// its work for every way that leads to an object, a type or a part.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestTheWaysToOneThingAreWalkedOnce(test *testing.T) {
	programs := slices.Concat(growingPrograms(), sharingPrograms())

	// The first analysis also loads what every later one uses.
	allocated(test, programs[settings.FirstElement].text(firstStep))

	for index := range programs {
		program := &programs[index]

		test.Run(program.name, func(test *testing.T) {
			expectGrowth(test, program.text(program.steps), program.text(program.steps+furtherSteps))
		})
	}
}

// TestAValueUnderTwoKeysIsAskedOnce verifies that a value that a Record has under
// two keys is not searched twice at every level. The values under the keys of a
// Record are not proven, so each of these programs has the same message.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestAValueUnderTwoKeysIsAskedOnce(test *testing.T) {
	types := growingProgram{
		name: "", steps: manySteps, start: "type Keyed0 = Record<string, PositiveOrZeroNumber>;\n",
		step: "type Keyed# = Record<string, Keyed#->;\n", end: "",
	}
	values := growingProgram{
		name: "", steps: manySteps, start: "export function run(): void {\n  const held0: Keyed0 = { price: 1 };\n",
		step: "  const held#: Keyed# = { left: held#-, right: held#- };\n", end: endOfFunction,
	}
	allocatedBy := func(steps int) uint64 {
		return allocated(test, types.text(steps)+values.text(steps),
			"[CP200] Contract not proven for initial value of variable held0 in run")
	}

	allocatedBy(firstStep)
	expectSmallGrowth(test, allocatedBy(manySteps), allocatedBy(manySteps+furtherSteps))
}

// The number of levels of nestedQuantifiers.
const (
	fewLevels = 3
	oneMore   = 4
)

// nestedQuantifiers asks for an element of a list inside of a list.
func nestedQuantifiers(levels int) string {
	types := growingProgram{
		name: "", steps: levels, start: "",
		step: "interface Level#- { readonly items: readonly Level#[] }\n",
		end:  "interface Level# { readonly name: string }\n",
	}
	calls := growingProgram{
		name: "", steps: levels,
		start: "export function has(level0: Level0, wanted: readonly string[]): boolean {\n  return ",
		step:  "level#-.items.some((level#: Level#): boolean => ",
		end:   "wanted.includes(level#.name)" + strings.Repeat(")", levels) + ";\n}\n",
	}

	return types.text(levels) + calls.text(levels)
}

// TestAQuantifierRunsItsCallbackOnceForItsWitness verifies that a callback with
// another quantifier in it is not evaluated twice at every level.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestAQuantifierRunsItsCallbackOnceForItsWitness(test *testing.T) {
	allocated(test, nestedQuantifiers(firstStep))
	expectGrowth(test, nestedQuantifiers(fewLevels), nestedQuantifiers(oneMore))
}

// expectGrowth fails the test when the analysis of a larger program allocates
// much more memory than that of a smaller one.
func expectGrowth(test *testing.T, smaller, larger string) {
	test.Helper()

	expectSmallGrowth(test, allocated(test, smaller), allocated(test, larger))
}

// expectSmallGrowth is expectGrowth for the memory in bytes of the two programs.
func expectSmallGrowth(test *testing.T, small, large uint64) {
	test.Helper()

	if float64(large) > float64(small)*largestGrowth {
		test.Errorf("the smaller program allocates %d bytes, and the larger one %d", small, large)
	}
}

// allocated is the memory in bytes that the analysis of a program allocates. The
// program gets the wanted messages, a correct one none.
func allocated(test *testing.T, source string, want ...string) uint64 {
	test.Helper()

	before := allocatedSoFar()
	messages := analyzeSource(test, source)
	bytes := allocatedSoFar() - before

	expectMessages(test, messages, want...)

	return bytes
}

// allocatedSoFar is the memory in bytes that the process allocated since it
// started, also what is free again. The allocator counts small objects only when
// the garbage collector runs: without it the same program gives numbers that
// differ by half.
func allocatedSoFar() uint64 {
	debug.FreeOSMemory()

	samples := []metrics.Sample{{Name: "/gc/heap/allocs:bytes", Value: metrics.Value{}}}
	metrics.Read(samples)

	return samples[settings.FirstElement].Value.Uint64()
}

// endlessType has a type of its own declaration in it, which has the next one
// in it, and so on.
const endlessType = `
export interface Pipe<Value> {
  (): Value;
  <Next>(step: (value: Value) => Next): Pipe<Next>;
  <Next>(step: (value: Value) => Promise<Next>, retries: number): Pipe<Next>;
}
export function same(pipe: Pipe<string>): Pipe<string> { return pipe; }
` + hiddenFunction

// TestATypeWithoutAnEndIsLeft verifies that the search in a type ends that makes
// a new type of its own declaration at every step. It allocated 4 GB.
//
//nolint:paralleltest // other tests would allocate memory in the same process while this one measures it
func TestATypeWithoutAnEndIsLeft(test *testing.T) {
	const mostMemory = 40_000_000

	if used := allocated(test, endlessType); used > mostMemory {
		test.Errorf(allocatesTooMuch, used)
	}
}
