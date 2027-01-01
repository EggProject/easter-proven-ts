package analyze

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	// withoutAnswer stands for the answer of a question that is not known.
	withoutAnswer = "not known"
	// withoutNode stands for no node.
	withoutNode = "none"
	// answerSign stands in front of an answer, and answerSeparator between its parts.
	answerSign      = " >> "
	answerSeparator = "/"
	mainFile        = "main.ts"
	listFile        = "list.ts"
	// pairOfStatements are the last statements of a file, two calls.
	pairOfStatements = 2
)

// nodesOf are the nodes of a file that a test asks for, in their order.
func nodesOf(file *shimast.SourceFile, asked func(node *shimast.Node) bool) []*shimast.Node {
	var (
		found []*shimast.Node
		read  func(node *shimast.Node) bool
	)

	read = func(node *shimast.Node) bool {
		if asked(node) {
			found = append(found, node)
		}

		node.ForEachChild(read)

		return false
	}
	file.AsNode().ForEachChild(read)

	return found
}

// textOf is the text of a node, or withoutNode.
func textOf(node *shimast.Node) string {
	if node == nil {
		return withoutNode
	}

	return nodeText(sourceFileOf(node), node)
}

// expectTexts compares the answers to a question with those that a test wants.
func expectTexts(test *testing.T, about string, found, want []string) {
	test.Helper()

	if !slices.Equal(found, want) {
		test.Errorf("%s\n  gives %q\n  want  %q", about, found, want)
	}
}

// passings are functions, each with a call of it, the value of each parameter except this, and the
// parameter that gets each of the names one, two and three in the call. They have a declared this, a
// spread at each position, call, apply, bind and Reflect.apply, a rest parameter, an assigned one,
// and defaults.
const passings = `
run(first: number, second?: number) {} >> run(one, two) >> one/two >> first/second
run(first: number, second?: number) {} >> run(one) >> one/none >> first
run(first: number) {} >> run(one, two) >> one >> first/none
run(this: unknown, first: number, second: number) {} >> run(one, two) >> one/two >> first/second
run(this: unknown, first: number, second: number) {} >> run.call(three, one, two) >> one/two >> first/second/none
run(first: number, second?: number) {} >> run.call(three) >> none/none >> none
run(first: number, second?: number) {} >> run.call(...list, one) >> not known/not known >> none
run(this: unknown, first: number, second: number) {} >> run.apply(three, [one, two]) >> one/two >> first/second/none
run(first: number, second?: number) {} >> run.apply(three, list) >> not known/not known >> none
run(first: number, second?: number) {} >> run.apply(three, [one, ...list]) >> not known/not known >> none/none
run(first: number, second?: number) {} >> run.bind(three, one)(two) >> one/two >> first/second/none
run(first: number, second?: number) {} >> run["bind"](three, one)(two) >> not known/not known >> none/none/none
run(first: number, second?: number) {} >> Reflect.apply(run, three, [one, two]) >> one/two >> first/second/none
run(first: number, second?: number) {} >> run["call"](three, one) >> not known/not known >> none/none
run(first: number, second?: number) {} >> (run as any).call(three, one) >> not known/not known >> none/none
run(first: number, second?: number) {} >> run(...list, one) >> not known/not known >> none
run(first: number, second?: number) {} >> run(one, ...list) >> one/not known >> first
run(first: number, ...second: number[]) {} >> run(one, two, three) >> one/not known >> first/none/none
run(first: number, second: number) { first = second; } >> run(one, two) >> not known/two >> first/second
run(first: number, second: number) { ({ first } = second); } >> run(one, two) >> not known/two >> first/second
run(first: number, second: number) { ({ first = 1 } = second); } >> run(one, two) >> not known/two >> first/second
run(first: number, second: number) { () => { [first] = second; }; } >> run(one, two) >> not known/two >> first/second
run(first: number, second: number) { var first = second; } >> run(one, two) >> not known/two >> first/second
run({ first }: Holder, second: number) { first = second; } >> run(one, two) >> one/two >> { first }/second
run(first: number, second?: number) { return arguments[0]; } >> run(one, two) >> one/two >> none/none
run(first: number = list, second: number = 2) {} >> run(maybe) >> not known/2 >>
run(first: number = list, second: number = 2) {} >> run([one], count + 1) >> [one]/count + 1 >> none
run(first: number = list, second: number = 2) {} >> run(list[5], undefined) >> not known/not known >>
run(first: number = list, second: number = 2) {} >> run(one, maybe!) >> one/not known >> first
run(first: number, second?: number) {} >> run` + "`${one}`" + ` >> not known/one >> second
`

// TestTheValueThatACallGivesToAParameter verifies the way from an argument to its parameter in
// both directions.
func TestTheValueThatACallGivesToAParameter(test *testing.T) {
	test.Parallel()

	for line := range strings.Lines(strings.TrimSpace(passings)) {
		function, rest, _ := strings.Cut(strings.TrimSpace(line), answerSign)
		written, answers, _ := strings.Cut(rest, answerSign)

		analyzer := loaded(test, "export {};\ninterface Holder { first: number }\nfunction "+function+`
export const around = (one: number, two: number, three: string, list: number[], count: number, maybe?: number) =>
  `+written+";\n")
		// The answer about call, apply and bind needs what the run finds about replaced members.
		analyzer.Run()

		run := nodesOf(onlyFile(analyzer), func(node *shimast.Node) bool {
			return node.Kind == shimast.KindFunctionDeclaration
		})[settings.FirstElement]
		call := nodesOf(onlyFile(analyzer), func(node *shimast.Node) bool {
			return node.Kind == shimast.KindArrowFunction && node.Parent.Kind == shimast.KindVariableDeclaration
		})[settings.FirstElement].Body()

		found := givenTexts(analyzer, call, run) + answerSign + namesGetting(analyzer, call, run)
		expectTexts(test, function+" "+written, []string{strings.TrimSpace(found)}, []string{answers})
	}
}

// givenTexts are the values that a call gives to the parameters of a code.
func givenTexts(analyzer *Analyzer, call, code *shimast.Node) string {
	parameters := parametersOf(code)
	texts := make([]string, settings.EmptyLength, len(parameters))

	for _, parameter := range parameters {
		if value, isKnown := analyzer.valueGiven(call, parameter); isKnown {
			texts = append(texts, textOf(value))
		} else {
			texts = append(texts, withoutAnswer)
		}
	}

	return strings.Join(texts, answerSeparator)
}

// namesGetting are the parameters that get the arguments one, two and three.
func namesGetting(analyzer *Analyzer, call, code *shimast.Node) string {
	names := []string{}

	for _, name := range []string{"one", "two", "three"} {
		for _, argument := range nodesOf(onlyFile(analyzer), func(node *shimast.Node) bool {
			return node.Kind == shimast.KindIdentifier && node.Text() == name && inside(node, call)
		}) {
			if parameter := analyzer.parameterGiven(call, code, withOuter(argument)); parameter != nil {
				names = append(names, textOf(parameter.Name()))
			} else {
				names = append(names, withoutNode)
			}
		}
	}

	return strings.Join(names, answerSeparator)
}

// TestTheParameterThisGetsNoArgument verifies that a declared this and the constructor of a class
// are read.
func TestTheParameterThisGetsNoArgument(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, `
export function run(this: unknown, first: number): void {}
export class Row { public constructor(first: number) {} }
run.call(1, 2);
new Row(3);
`)
	analyzer.Run()

	statements := onlyFile(analyzer).Statements.Nodes
	run, row := statements[settings.FirstElement], constructorOf(statements[singleArgument]).Parent
	call := statements[len(statements)-pairOfStatements].Expression()
	made := statements[len(statements)-singleArgument].Expression()

	if _, isKnown := analyzer.valueGiven(call, run.Parameters()[settings.FirstElement]); isKnown {
		test.Error("the value of this is no argument")
	}

	value, isKnown := analyzer.valueGiven(made, parametersOf(row)[settings.FirstElement])
	if !isKnown || textOf(value) != "3" {
		test.Errorf("the constructor gets %s", textOf(value))
	}

	if analyzer.parameterGiven(made, row, value) != parametersOf(row)[settings.FirstElement] {
		test.Error("the argument goes to the parameter of the constructor")
	}
}

// TestWhatIsADefaultAndWhatIsWritten verifies both questions for every form of a pattern.
func TestWhatIsADefaultAndWhatIsWritten(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, `
export function run(list: any, box: any, value: any, other: any = 10): void {
  const [first = 11, { second = 12, third: [third = 13] = [14] }] = list;
  [box.first = 15, [box.second = 16] = [17], ...box.rest] = list;
  ({ first: box.first = 18, second: { value = 19 } = { value: 20 }, [2]: value } = box);
  for ([value = 21] of list) { value; }
  for ({ value = 22 } of list) { value; }
  for ({ length: value = 23 } in box) { value; }
  value = 1; (value) = 2; box.first = (3 as any); box[4] = value = 5;
  value += 6; value ??= 7; value++; delete box.first;
  const made = { first: value = 8, list: [value = 9] };
  (box.first as any) = 0;
}
`)

	var defaults, written []string

	for _, node := range nodesOf(onlyFile(analyzer), func(*shimast.Node) bool { return true }) {
		if isDefaultValue(node) {
			defaults = append(defaults, textOf(node))
		}

		if value := assignedValue(node); value != nil && (node.Kind == shimast.KindIdentifier || isMemberAccess(node)) {
			written = append(written, textOf(node)+" = "+textOf(value))
		}
	}

	expectTexts(test, "the defaults", defaults, []string{
		"10", "11", "12", "13", "[14]", "15", "16", "[17]", "18", "19", "{ value: 20 }", "21", "22", "23",
	})
	expectTexts(test, "the plain assignments", written, []string{
		"value = 1", "value = 2", "box.first = (3 as any)", "box[4] = value = 5", "value = 5",
		"value = 8", "value = 9", "box.first = 0",
	})
}

// TestTheFiniteNumberOfAConstantExpression verifies the arithmetic, the constants under each of
// their names, and what has no finite value. Each constant of a long chain names the one before it
// twice, so a search that reads it for each name never ends.
func TestTheFiniteNumberOfAConstantExpression(test *testing.T) {
	test.Parallel()

	const links = 60

	var chain strings.Builder

	for link := range links {
		fmt.Fprintf(&chain, "const link%d = link%d - link%d;\n", link+singleArgument, link, link)
	}

	analyzer := loadedFiles(test, map[string]string{
		"limits.ts": "export const limit = 5;\nexport let open = 5;\n",
		mainFile: `
import { limit, limit as other, open } from "./limits";
export const known = [5, (5 as number)!, -0, +7, 0x10, 1_000, five, limit, other, five * limit - 1, 7 % 4, -7 % 4,
  1 / 4, link60, 1 / huge];
export const unknown = [1e999, -1e999, huge, 1 / 0, 0 / 0, 1e308 * 10, five ** 2, ~five, own, loose, open, part, given,
  "5", 5n, five + "1", NaN, Infinity, Math.PI];
const five = 2 + 3, huge = 1e999, own: number = own + 1, link0 = 1;
let loose = 5;
const [part] = [5];
declare const given: number;
` + chain.String(),
	})

	expectTexts(test, "known", finiteNumbers(analyzer, "known"),
		strings.Fields("5 5 -0 7 16 1000 5 5 5 24 3 -3 0.25 0 0"))

	unknown := finiteNumbers(analyzer, "unknown")
	expectTexts(test, "unknown", unknown, slices.Repeat([]string{withoutAnswer}, len(unknown)))
}

// finiteNumbers are the answers for the elements of the list that a constant names.
func finiteNumbers(analyzer *Analyzer, name string) []string {
	var numbers []string

	for _, list := range nodesOf(onlyFile(analyzer), func(node *shimast.Node) bool {
		return node.Kind == shimast.KindArrayLiteralExpression && textOf(node.Parent.Name()) == name
	}) {
		for _, expression := range list.Elements() {
			if number, isKnown := analyzer.finiteNumber(expression); isKnown {
				numbers = append(numbers, fmt.Sprint(number))
			} else {
				numbers = append(numbers, withoutAnswer)
			}
		}
	}

	return numbers
}

// constituents are types, each with those of which its value has one.
const constituents = `
number[] >> number[]
Map<string, number> >> Map<string, number>
number[] | undefined >> number[]
Set<number> | null | number[] >> Set<number>/number[]
Listed >> number[]
Inner >> number[]
Keyed >> Map<string, number>/Set<number>
Keyed | null | undefined >> Map<string, number>/Set<number>
Whole["rows"] >> number[]
Listed & Named >> number[] & Named
NonNullable<Inner> >> number[]
string >> string
Loop >> Loop
object >> object
any >> not known
unknown >> not known
never >> not known
undefined | null >> not known
Free >> not known
Free | number[] >> not known
Unsure >> not known
Free[keyof Free] >> not known
this >> Rows
`

// TestTheConstituentsOfAType verifies the constraint, the union and the absent values around each
// kind of type.
func TestTheConstituentsOfAType(test *testing.T) {
	test.Parallel()

	for line := range strings.Lines(strings.TrimSpace(constituents)) {
		asked, want, _ := strings.Cut(strings.TrimSpace(line), answerSign)

		analyzer := loaded(test, `
interface Named { name: string }
interface Loop { next: Loop | null }
export class Rows extends Set<number> {
  public run<Free, Listed extends number[], Inner extends Listed | undefined, Unsure extends unknown,
    Keyed extends Map<string, number> | Set<number>, Whole extends { rows: number[] | null }>(): void {
    let value: `+asked+`;
  }
}
`)
		declaration := nodesOf(onlyFile(analyzer), func(node *shimast.Node) bool {
			return node.Kind == shimast.KindVariableDeclaration
		})[settings.FirstElement]

		names := []string{}
		for _, constituent := range analyzer.constituentsOf(analyzer.checker.GetTypeFromTypeNode(declaration.Type())) {
			names = append(names, analyzer.checker.TypeToString(constituent))
		}

		if len(names) == settings.EmptyLength {
			names = append(names, withoutAnswer)
		}

		slices.Sort(names)
		expectTexts(test, asked, names, strings.Split(want, answerSeparator))
	}
}

// TestThePlacesThatNameAVariable verifies the places in every file, under every name, in their
// order, and those of another variable with the same name.
func TestThePlacesThatNameAVariable(test *testing.T) {
	test.Parallel()

	analyzer := loadedFiles(test, map[string]string{
		listFile: `export const list = [1];
export { list as other };
export function local(list: number[]): number[] { return list; }
export type Kept = typeof list;
export const short = { list };
export function writes(value: any): void { let list = 1; ({ list } = value); ({ value = list } = value); }
`,
		mainFile: `import { list as first, other } from "./list";
import * as reached from "./hidden";
first.push(1); other.push(2);
export const whole = reached;
export const list = 3;
`,
		"hidden.ts": "export const hidden = [1];\n",
	})

	shown := func(symbol *shimast.Symbol) []string {
		places, isKnown := analyzer.placesNaming(symbol)
		if !isKnown {
			return []string{withoutAnswer}
		}

		var texts []string

		for _, place := range places {
			texts = append(texts, fmt.Sprintf("%s %s in %s", filepath.Base(string(sourceFileOf(place).FileName())),
				textOf(place), strings.TrimPrefix(place.Parent.Kind.String(), "Kind")))
		}

		return texts
	}

	const short = "list.ts list in ShorthandPropertyAssignment"

	expectTexts(test, "the constant list", shown(variableOf(analyzer, listFile)), []string{
		"list.ts list in VariableDeclaration", "list.ts list in ExportSpecifier", "list.ts other in ExportSpecifier",
		"list.ts list in TypeQuery", short,
		"main.ts list in ImportSpecifier", "main.ts first in ImportSpecifier", "main.ts other in ImportSpecifier",
		"main.ts first in PropertyAccessExpression", "main.ts other in PropertyAccessExpression",
	})
	expectTexts(test, "a constant of a namespace", shown(variableOf(analyzer, "hidden.ts")), []string{withoutAnswer})

	file := analyzer.program.SourceFile(filepath.Join(analyzer.workingDirectory, listFile))
	inner := nodesOf(file, func(node *shimast.Node) bool {
		return node.Kind == shimast.KindVariableDeclaration && outerFunction(node) != nil
	})[settings.FirstElement]

	expectTexts(test, "the variable of the function", shown(inner.Symbol()), []string{
		"list.ts list in VariableDeclaration", short, short,
	})
}

// TestTheProjectIsReadOnceForAllNames verifies that a question about one more name resolves only
// the places with its text.
func TestTheProjectIsReadOnceForAllNames(test *testing.T) {
	test.Parallel()

	analyzer := loaded(test, "export const first = 1, second = 2;\nexport const third = first + second;\n")

	analyzer.placesNaming(variableOf(analyzer, mainFile))

	index := analyzer.namings

	analyzer.placesNaming(variableOf(analyzer, mainFile))

	if analyzer.namings != index || len(index.named) != singleArgument {
		test.Errorf("%d texts are resolved, want one", len(index.named))
	}
}
