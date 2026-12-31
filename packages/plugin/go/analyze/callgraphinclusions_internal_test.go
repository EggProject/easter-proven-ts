package analyze

import (
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// handedLists are functions that hand on a list, each of them with an object of its own in it.
const handedLists = `
function joined@(orders: readonly Order[]): string {
  const result: Record<string, number> = {};
  for (const order of orders) { result[order.name] = order.price; }
  const sorted = [...orders].sort((left: Order, right: Order): number => right.price - left.price);
  return JSON.stringify({ result, sorted }) + next(sorted);
}
all.push(joined@);
`

// keptLists put a list each into one variable, and read it under two more names.
const keptLists = `
export function keep@(): void { kept = [{ name: "@", price: 1 }]; }
export function names@(): string {
  const same = kept;
  const other = same;
  return other[0]?.name ?? "";
}
`

// flowOfLists is the flow of the values in a program with some code a number of times.
func flowOfLists(test *testing.T, code string, times int) *programFlow {
	test.Helper()

	analyzer := loaded(test, "interface Order { readonly name: string; readonly price: number }\n"+
		"let kept: readonly Order[] = [];\n"+
		"const all: ((orders: readonly Order[]) => string)[] = [];\n"+
		"function next(orders: readonly Order[]): string {\n  let text = \"\";\n"+
		"  for (const one of all) { text = one(orders); }\n  return text;\n}\n"+
		repeated(code, times))
	graph := newEmptyGraph(analyzer)
	files := analyzer.followedFiles()

	for index, file := range files {
		graph.files[file] = index
	}

	flow := analyzer.newValueFlow(graph, files)
	flow.follow(files)

	return flow
}

// Most cells of a program never hold anything. When each inclusion out of such a cell was noted like the
// others, they were four of five, and took most of the memory of 1,000 files.
func TestAnEmptyCellHasNoInclusion(test *testing.T) {
	test.Parallel()

	for node, cell := range flowOfLists(test, handedLists, smallProgram).expressions {
		for _, watcher := range cell.watchers {
			if watcher.into != nil && len(cell.inOrder) == settings.EmptyLength {
				test.Errorf("the empty cell of %s has an inclusion", nodeText(sourceFileOf(node), node))
			}
		}
	}
}

// Every name for a variable holds all that the program puts into it, so what the cells hold grows with the
// square of the program. Cells that get all of it from one other cell share the memory with it.
func TestCellsWithTheSameEntitiesShareThem(test *testing.T) {
	test.Parallel()

	small := storedEntities(flowOfLists(test, keptLists, smallProgram))
	large := storedEntities(flowOfLists(test, keptLists, largeProgram))

	if large > largeProgram/smallProgram*small {
		test.Errorf("%d functions store %d entities, and %d store %d", smallProgram, small, largeProgram, large)
	}
}

// storedEntities is how many entities the lists of the expressions have, each list counted once.
func storedEntities(flow *programFlow) int {
	lists := map[**entity]int{}

	for _, cell := range flow.expressions {
		if len(cell.inOrder) > settings.EmptyLength {
			first := &cell.inOrder[settings.FirstElement]
			lists[first] = max(lists[first], len(cell.inOrder))
		}
	}

	sum := settings.Zero
	for _, length := range lists {
		sum += length
	}

	return sum
}

// mostEdgesOfAFunction is more than the places in a function of the test program that run what outside code
// gives: the write under a name that is not known, the spread, the sort and the text.
const mostEdgesOfAFunction = 5

// A place that converts a value from outside runs what outside code gives once, for all objects that can be
// there. When it ran it for each kind of object again, a function had 138 shared edges instead of 4.
func TestAPlaceRunsWhatOutsideCodeGivesOnce(test *testing.T) {
	test.Parallel()

	edges := settings.Zero
	for _, shared := range flowOfLists(test, handedLists, smallProgram).graph.shared {
		edges += len(shared)
	}

	if most := mostEdgesOfAFunction * smallProgram; edges > most {
		test.Errorf("%d functions have %d shared edges, want at most %d", smallProgram, edges, most)
	}
}

// walksOfParts are functions that call each other in a circle and visit each part once.
const walksOfParts = `
interface Part { readonly parts: readonly Part[] }
export class Walk {
  public first(part: Part, seen: Set<Part>): void { this.next(part, seen); }
  public next(part: Part, seen: Set<Part>): void {
    if (seen.has(part)) { return; }
    seen.add(part);
    for (const inner of part.parts) { this.first(inner, seen); }
  }
}
`

// A recursion with calls that are reported is proven again after each of them. The proof asks the same
// questions then, and an answer that is kept allocates nothing but the list for several calls.
//
//nolint:paralleltest // The allocations of a test that runs at the same time would count too.
func TestAnswersAboutARecursionAreKept(test *testing.T) {
	analyzer := loaded(test, walksOfParts)
	analyzer.Run()

	graph, found := analyzer.recursion.graph, analyzer.structures
	part := graph.inOrder[settings.FirstElement]
	run := part.runs[settings.FirstElement]

	for name, ask := range map[string]func(){
		"the states of the calls":  func() { found.statesOf(part.runs) },
		"the codes that run":       func() { found.reachedBy(part.codes) },
		"what is visited":          func() { found.recursionVisited(part) },
		"what the function gives":  func() { found.givingRunBy(run.from) },
		"what runs at the place":   func() { analyzer.runsAtPlace(run.site) },
		"the places with the name": func() { analyzer.placesNamed("first") },
		"the callers":              func() { found.edges.callersOf(run.code) },
	} {
		ask()

		if allocations := testing.AllocsPerRun(measuredRuns, ask); allocations > singleMember {
			test.Errorf("%s: the second question takes %.0f allocations", name, allocations)
		}
	}
}
