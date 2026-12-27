package analyze

import (
	"strconv"
	"strings"
	"testing"
)

const (
	// smallProgram is how many times the small program has the code of the test, and
	// largeProgram how many times the other one has it.
	smallProgram = 10
	largeProgram = 40
	// growthOfWork is how many times the work may grow from the one to the other. The program
	// grows four times, and work that grows with its square takes sixteen times as much.
	growthOfWork = 12
	// measuredRuns is how often the work is measured.
	measuredRuns = 1
)

// repeated is a program with the same code a number of times. The code has a "@" where the
// number of the part stands.
func repeated(code string, times int) string {
	source := strings.Builder{}
	for index := range times {
		source.WriteString(strings.ReplaceAll(code, "@", strconv.Itoa(index)))
	}

	return source.String()
}

// What a program gives to other code can come back at every place that reads a value from
// outside. The graph of the calls joins all of it once, so its work grows about as the
// program does. Before, it grew with the third power.
//
//nolint:paralleltest // The allocations of a test that runs at the same time would count too.
func TestWorkOfTheCallGraphGrowsWithTheProgram(test *testing.T) {
	for name, code := range map[string]string{
		"lists in a Map that is given back": `
interface Order@ { readonly id: string; readonly price: number }
export function group@(orders: readonly Order@[]): Map<string, Order@[]> {
  const groups = new Map<string, Order@[]>();
  for (const order of orders) {
    const group = groups.get(order.id) ?? [];
    group.push(order);
    groups.set(order.id, group);
  }
  return groups;
}
export function names@(orders: readonly Order@[]): string[] { return orders.map((order: Order@): string => order.id); }
`,
		"copies of an object from outside": `
type State@ = Record<string, unknown>;
interface Store@ { state: State@; subscribers: ((state: State@) => void)[] }
export function subscribe@(store: Store@, subscriber: (state: State@) => void): void {
  store.subscribers.push(subscriber);
}
export function set@(store: Store@, change: State@): void {
  store.state = { ...store.state, ...change };
  for (const subscriber of store.subscribers) { subscriber(store.state); }
}
`,
	} {
		work := func(times int) float64 {
			analyzer := loaded(test, repeated(code, times))

			return testing.AllocsPerRun(measuredRuns, func() { analyzer.newCallGraph() })
		}

		small, large := work(smallProgram), work(largeProgram)
		if large > growthOfWork*small {
			test.Errorf("%s: the graph of %d parts takes %.0f allocations, and the one of %d takes %.0f",
				name, largeProgram, large, smallProgram, small)
		}
	}
}
