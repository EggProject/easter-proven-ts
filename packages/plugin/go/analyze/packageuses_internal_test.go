package analyze

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

// variablesOfGraph are a variable of each number, the ones that its answer rests on, and
// whether its own code already says no.
type variablesOfGraph struct {
	symbols []*shimast.Symbol
	values  [][]int
	refuted []bool
}

func randomVariables(generator *rand.Rand) *variablesOfGraph {
	count := generator.IntN(settings.VariablesOfGraph) + singleArgument
	graph := &variablesOfGraph{
		symbols: make([]*shimast.Symbol, count), values: make([][]int, count), refuted: make([]bool, count),
	}

	for variable := range count {
		graph.symbols[variable] = &shimast.Symbol{}
		graph.refuted[variable] = generator.IntN(settings.VariablesOfGraph) == settings.FirstElement

		for range generator.IntN(settings.ValuesOfVariable) {
			graph.values[variable] = append(graph.values[variable], generator.IntN(count))
		}
	}

	return graph
}

// holds is the answer that a walk through everything reachable gives.
func (graph *variablesOfGraph) holds(variable int, reached map[int]bool) bool {
	if reached[variable] {
		return true
	}

	reached[variable] = true

	return !graph.refuted[variable] && !slices.ContainsFunc(graph.values[variable], func(value int) bool {
		return !graph.holds(value, reached)
	})
}

func (graph *variablesOfGraph) ask(answers *variableAnswers, variable int) bool {
	return answers.answer(graph.symbols[variable], func() bool {
		return !graph.refuted[variable] && !slices.ContainsFunc(graph.values[variable], func(value int) bool {
			return !graph.ask(answers, value)
		})
	})
}

// askAll compares the kept answers about every variable with a whole walk for each.
func (graph *variablesOfGraph) askAll(test *testing.T) {
	test.Helper()

	answers := newVariableAnswers()

	for variable := range graph.symbols {
		if answer := graph.ask(answers, variable); answer != graph.holds(variable, map[int]bool{}) {
			test.Fatalf("the answer for variable %d of %v is %t", variable, graph, answer)
		}
	}

	if len(answers.open)+len(answers.assumed) != settings.EmptyLength {
		test.Fatalf("a question about %v is still open", graph)
	}
}

// TestKeptAnswersAboutVariablesAreRight asks about variables that have each other as values
// in every way, and in circles too.
func TestKeptAnswersAboutVariablesAreRight(test *testing.T) {
	test.Parallel()

	//nolint:gosec // The graphs need the same numbers in every run, and no secret ones.
	generator := rand.New(rand.NewPCG(settings.SeedOfGraphs, settings.SeedOfGraphs))

	for range settings.GraphsOfVariables {
		randomVariables(generator).askAll(test)
	}
}

// TestAnswersAboutPackageCodeAreKept verifies that a question about a variable or a file has
// one kept answer, however many places ask it. The memory of the analysis does not show a
// second walk.
func TestAnswersAboutPackageCodeAreKept(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, `
function Price(this: { amount: number }): void { this.amount = 1; }
let index = 0;
const list: number[] = [1];
`+strings.Repeat(`list[index] = 1; Price.prototype.amount = index;
`, settings.ReadsOfOneObject))
	common, written := analyzer.common, analyzer.usesIn(onlyFile(analyzer)).written

	if slices.ContainsFunc(written["index"], func(name *shimast.Node) bool { return !analyzer.endsWithNumber(name) }) {
		test.Error("the counter is no number")
	}

	if slices.ContainsFunc(written[prototypeMember], func(name *shimast.Node) bool {
		return !analyzer.isOwnPrototype(name.Parent)
	}) {
		test.Error("the prototype is not the one of the file")
	}

	if file := onlyFile(analyzer); analyzer.whyFileIsNotRead(file)+analyzer.whyFileIsNotRead(file) != "" {
		test.Error("the file is not read")
	}

	kept := []int{len(common.numbers.known), len(common.uses), len(common.foreign), len(common.unread)}
	if !slices.Equal(kept, []int{singleArgument, singleArgument, singleArgument, singleArgument}) {
		test.Errorf("%v answers are kept, want one of each kind", kept)
	}
}

// TestALongChainOfConstantsIsFollowedOnce verifies that every name of a chain leads to the
// origin after one step, once the last one was asked.
func TestALongChainOfConstantsIsFollowedOnce(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, `
const first = { amount: 1 };
const second = first;
const third = (second);
const last = third;
const other = last;
`)
	written := analyzer.usesIn(onlyFile(analyzer)).written
	made := analyzer.originOf(written["last"][singleArgument])

	if made.Kind != shimast.KindObjectLiteralExpression {
		test.Fatal("the origin of the last constant is not the object")
	}

	for _, name := range []string{"first", "second", "third", "last"} {
		if analyzer.common.origins[written[name][singleArgument]] != made {
			test.Errorf("the origin of %s is not kept", name)
		}
	}
}

// TestNamesExportedAgainAreReadOnce verifies that the names which a file takes from others are
// read once, however many of them the project calls.
func TestNamesExportedAgainAreReadOnce(test *testing.T) {
	test.Parallel()

	analyzer := loadedFiles(test, map[string]string{
		singleFile: "import { first, second } from \"./all\";\nexport const sum = first() + second() + first();\n",
		"all.ts":   "export * from \"prices\";\n",
		"node_modules/prices/index.d.ts": "export declare function first(): number;\n" +
			"export declare function second(): number;\nexport default first;\n",
	})

	code := analyzer.calledPackageCode()
	if len(code.again) != singleArgument {
		test.Fatalf("the names of %d files are kept, want one", len(code.again))
	}

	for _, names := range code.again {
		if len(names["first"]) != singleArgument || len(names["second"]) != singleArgument ||
			names[defaultExport] != nil {
			test.Errorf("the names are %v", names)
		}
	}
}
