package analyze

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	// fewFields and manyFields are the sizes of the program with a branch for each field.
	fewFields  = 3
	manyFields = 6
	// setsBesideTheFields are the sets that the walk itself asks for.
	setsBesideTheFields = 2
)

// walkOverFields is a program whose variable gets a part from one more field in each branch.
func walkOverFields(count int) string {
	var fields, branches strings.Builder

	for index := range count {
		fmt.Fprintf(&fields, "readonly part%d: Part; ", index)
		fmt.Fprintf(&branches, "  if (choice === %d) { at = at.part%d; }\n", index, index)
	}

	return "interface Part { " + fields.String() + "readonly parts: readonly Part[] }\n" +
		"function walk(part: Part): number { let count = 1; " +
		"for (const child of part.parts) { count = walk(child); } return count; }\n" +
		"export function start(root: Part, choice: number): number {\n  let at = root;\n" + branches.String() +
		"  return walk(at);\n}\n"
}

// TestTheFieldsOfAWalkAreNotAskedInEverySet verifies that one more field asks for one more set of
// fields at most, and not for each set of the fields before it.
func TestTheFieldsOfAWalkAreNotAskedInEverySet(test *testing.T) {
	test.Parallel()

	for _, count := range []int{fewFields, manyFields} {
		analyzer := loaded(test, walkOverFields(count))
		analyzer.Run()

		asked := len(analyzer.structures.unchanged)
		if asked == settings.EmptyLength || asked > count+setsBesideTheFields {
			test.Errorf("%d fields ask for %d sets of fields", count, asked)
		}
	}
}

// listOfPlainValues are the last expressions of functions, each with the answer whether it has no parts.
const listOfPlainValues = `
const value = 1; >> value >> true
const value = null; >> value >> true
const value = undefined; >> value >> true
let value = null; value = null; >> value >> true
let value = 0; value++; >> value >> true
let value = 0; value += 2; >> value >> true
const value = owner as unknown as null; >> value >> false
let value = null; value = owner as unknown as null; >> value >> false
const value = owner as unknown as null; const other = value; >> other >> false
const [value] = [owner as unknown as null]; >> value >> false
const { value } = { value: owner as unknown as null }; >> value >> false
const box = { value: owner as unknown as null }; >> box.value >> false
const value = owner as unknown as null; >> count > 0 ? value : null >> false
const value = owner as unknown as null; >> value ?? null >> false
const value = owner as unknown as number; >> value + 1 >> true
const value = owner; >> value >> false
>> count >> true
>> owner as unknown as null >> false
>> [...list] >> false
`

// TestAFalseTypeDoesNotHideAnObject verifies which values count as values without parts.
func TestAFalseTypeDoesNotHideAnObject(test *testing.T) {
	test.Parallel()

	for line := range strings.Lines(strings.TrimSpace(listOfPlainValues)) {
		statements, rest, _ := strings.Cut(strings.TrimSpace(line), strings.TrimSpace(answerSign))
		written, answer, _ := strings.Cut(rest, answerSign)

		analyzer := loaded(test, "export {};\ninterface Owner { next: Owner | null }\n"+
			"export function run(owner: Owner, count: number, list: number[]): unknown {\n"+
			statements+"\nreturn "+written+";\n}\n")
		analyzer.Run()

		returned := nodesOf(onlyFile(analyzer), func(node *shimast.Node) bool {
			return node.Kind == shimast.KindReturnStatement
		})[settings.FirstElement]

		expectTexts(test, statements+written, []string{
			strconv.FormatBool(analyzer.structures.arePlain(returned.AsReturnStatement().Expression)),
		}, []string{answer})
	}
}
