package analyze

import (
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
`

// pairsOf are the arguments of the calls of ask, by the function that has the call.
func pairsOf(node *shimast.Node, pairs map[string][]*shimast.Node) {
	if node.Kind == shimast.KindCallExpression && node.Expression().Text() == "ask" {
		pairs[nearestFunction(node).Name().Text()] = node.Arguments()
	}

	node.ForEachChild(func(child *shimast.Node) bool {
		pairsOf(child, pairs)

		return false
	})
}

// Two ways from one parameter lead to one list only by the same names, by a name that is
// not known, or after a write that joins them.
func TestCanMeet(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, twoLists)
	pairs := map[string][]*shimast.Node{}
	pairsOf(onlyFile(analyzer).AsNode(), pairs)

	// The write of written belongs to page of this function alone.
	for name, want := range map[string]bool{"fields": false, "same": true, "calculated": true, "written": true} {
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
