package analyze

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// twoLists has two reads for each question of the tests: the arguments of its calls of ask.
const twoLists = `
interface Page { names: string[]; readonly items: string[]; [other: string]: string[] }
function ask(one: string[], other: string[]): void {}
export function fields(page: Page): void { ask(page.items, page.names); }
export function same(page: Page): void { const again = page; ask(page.items, again.items); }
export function calculated(page: Page, name: string): void { ask(page.items, page[name] ?? []); }
export function written(page: Page): void { page.names = page.items; ask(page.items, page.names); }
export function stored(page: Page): void {
  const open = Object as unknown as { stash: string[] };
  open.stash = page.items;
  ask(page.items, Object.values(open)[0] ?? []);
}
export async function promised(page: Page): Promise<void> {
  ask(page.items, await new Promise<string[]>((resolve): void => { resolve(page.items); }));
}
`

// pairsOf are the arguments of the calls of ask, by the function that has the call.
func pairsOf(node *shimast.Node, pairs map[string][]*shimast.Node) {
	if node.Kind == shimast.KindCallExpression && node.Expression().Kind == shimast.KindIdentifier &&
		node.Expression().Text() == "ask" {
		pairs[nearestFunction(node).Name().Text()] = node.Arguments()
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		pairsOf(child, pairs)

		return false
	})
}

// Two ways from one parameter lead to one list only by the same names, by a name that is
// not known, or after a write that joins them, also on a function of the library or in a Promise.
func TestCanMeet(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, twoLists)
	pairs := map[string][]*shimast.Node{}
	pairsOf(onlyFile(analyzer).AsNode(), pairs)

	// The write of written belongs to page of this function alone.
	for name, want := range map[string]bool{
		"fields": false, "same": true, "calculated": true, "written": true, "stored": true, "promised": true,
	} {
		pair := pairs[name]
		if got := analyzer.canMeet(pair[settings.FirstArgument], pair[settings.SecondArgument]); got != want {
			test.Errorf("%s: canMeet gives %t, want %t", name, got, want)
		}
	}
}

// Behind the limit of its work the search tells no two values apart.
func TestCanMeetBehindTheLimit(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, twoLists)
	pairs := map[string][]*shimast.Node{}
	pairsOf(onlyFile(analyzer).AsNode(), pairs)

	analyzer.givenFlow().given.steps = settings.GivenWorkLimit
	analyzer.givenFlow().each(newCell(), func(*entity) {})

	pair := pairs["fields"]
	if !analyzer.canMeet(pair[settings.FirstArgument], pair[settings.SecondArgument]) {
		test.Error("two fields are told apart behind the limit")
	}
}

const (
	// loopsOfAProgram is how many functions the program of the test for the work has.
	loopsOfAProgram = 20
	// allowedGrowth is how many times the work may grow by one more function.
	allowedGrowth = 4
)

// manyLoops is a program of many functions that each add to a list in a field.
func manyLoops() string {
	source := strings.Builder{}
	for index := range loopsOfAProgram {
		fmt.Fprintf(&source, `
interface Page%[1]d { readonly items%[1]d: string[] }
export function add%[1]d(pages: readonly Page%[1]d[], given: Map<string, string[]>): void {
  for (const page of pages) { page.items%[1]d.push("a"); given.get("a")?.push("b"); }
}
`, index)
	}

	return source.String()
}

// One line somewhere must not bring the search to its limit, because then every loop that
// adds to a list in a field is refused.
func TestOneLineDoesNotMultiplyTheWork(test *testing.T) {
	test.Parallel()

	loops := manyLoops()
	alone := loaded(test, loops).givenFlow().given.steps

	for name, line := range map[string]string{
		"an error that gets members": `
const nodes: HTMLElement[] = [];
export function show(): void {
  const node = document.createElement("div");
  nodes.push(node);
  node.textContent = "a";
  document.body.append(node);
}
export function fail(list: string[]): void {
  try { throw Object.assign(new Error("a"), { list }); } catch (caught) {
    (caught as { list: string[] }).list.push("a");
  }
}`,
		"a bound method": `
export function put(names: string[]): void {
  const groups = new Map<string, string[]>();
  const bound = groups.set.bind(groups);
  bound("a", names);
}`,
		"a bound method and an error that is caught": `
class Held extends Error { public constructor(public readonly list: string[]) { super("a"); } }
export function put(names: string[]): void {
  const bound = new Map<string, string[]>().set.bind(new Map<string, string[]>(), "a", names);
  bound();
  try { throw new Held(names); } catch (problem) { if (problem instanceof Held) { problem.list.push("a"); } }
}`,
	} {
		if got := loaded(test, loops+line).givenFlow().given.steps; got > allowedGrowth*alone {
			test.Errorf("%s: the search takes %d steps, and %d without it", name, got, alone)
		}
	}
}

// The proof of a recursion with visited objects asks at every place that stores whether two sets of
// objects have one in common. Before, each question compared all pairs of objects again, and the work grew
// with the fourth power of the number of the functions.
func TestSetsOfObjectsAreComparedOnce(test *testing.T) {
	test.Parallel()

	walk := func(number, next int) string {
		return "export function walk" + strconv.Itoa(number) + "(part: Part, seen: Set<Part>): void {\n" +
			"  if (seen.has(part)) { return; }\n  seen.add(part);\n" +
			"  for (const inner of part.next) { walk" + strconv.Itoa(next) + "(inner, seen); }\n}\n"
	}
	compared := func(functions int) int {
		text := strings.Builder{}
		text.WriteString("interface Part { readonly next: Part[] }\n")

		for number := range functions {
			text.WriteString(walk(number, (number+singleMember)%functions))
		}

		analyzer := loaded(test, text.String())
		analyzer.Run()

		return len(analyzer.givenFlow().given.meetings)
	}

	small, large := compared(smallProgram), compared(largeProgram)
	if small == settings.EmptyLength || large > growthOfWork*small {
		test.Errorf("%d functions compare %d pairs of sets, and %d compare %d",
			smallProgram, small, largeProgram, large)
	}
}
