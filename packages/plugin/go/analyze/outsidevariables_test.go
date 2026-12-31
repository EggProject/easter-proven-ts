package analyze_test

import (
	"maps"
	"testing"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
)

const (
	otherModule       = "other.ts"
	importOfContracts = "import type { PositiveOrZeroNumber } from \"@easter-proven-ts/types\";\n"
	importOfRead      = "import { read } from \"./main\";\n"
)

// firstValueProgram is a program that reads a variable, and whether it has a value by then.
type firstValueProgram struct {
	files     map[string]string
	isCorrect bool
}

// A variable outside the function has the condition of its declared type, but not where it can
// be read before its first value, and not where nothing proves that value.
func TestVariableWithoutItsFirstValue(test *testing.T) {
	test.Parallel()

	const read = "export function read(): PositiveOrZeroNumber { return lowest; }\n"

	expectFirstValues(test, map[string]firstValueProgram{
		"a var of the module": {files: map[string]string{
			mainModule: read + "read();\nvar lowest: PositiveOrZeroNumber = 1;",
		}, isCorrect: false},
		"a let of the module": {files: map[string]string{
			mainModule: read + "let lowest: PositiveOrZeroNumber = 1;\nexport function set(): void { lowest = 2; }",
		}, isCorrect: true},
		"a var of the function around": {files: map[string]string{mainModule: `
export function outer(): number {
  const read = (): PositiveOrZeroNumber => lowest;
  const early = read();
  var lowest: PositiveOrZeroNumber = 1;
  return early;
}`}, isCorrect: false},
		"a const of the function around that is declared behind the read": {files: map[string]string{mainModule: `
export function outer(): number {
  const read = (): PositiveOrZeroNumber => lowest;
  const early = read();
  const lowest: PositiveOrZeroNumber = 1;
  return early;
}`}, isCorrect: false},
		"a const of the function around that is declared before the read": {files: map[string]string{mainModule: `
export function outer(): number {
  const lowest: PositiveOrZeroNumber = 1;
  const read = (): PositiveOrZeroNumber => lowest;
  return read();
}`}, isCorrect: true},
		"a parameter of the function around": {files: map[string]string{mainModule: `
export function outer(lowest: PositiveOrZeroNumber): () => PositiveOrZeroNumber {
  return (): PositiveOrZeroNumber => lowest;
}`}, isCorrect: true},
		"a declared constant": {files: map[string]string{
			mainModule: read + "declare const lowest: PositiveOrZeroNumber;",
		}, isCorrect: false},
	})
}

// A file that imports the one of the function can run it before its own variables have a value.
func TestVariableOfAFileInACircle(test *testing.T) {
	test.Parallel()

	const read = "export function read(): PositiveOrZeroNumber { return lowest; }\n"

	expectFirstValues(test, map[string]firstValueProgram{
		"a constant of a file that imports this one": {files: map[string]string{
			mainModule: "import { lowest } from \"./other\";\n" + read,
			otherModule: importOfContracts + importOfRead +
				"export const early: number = read();\nexport const lowest: PositiveOrZeroNumber = 1;",
		}, isCorrect: false},
		"a variable of a file that imports this one": {files: map[string]string{
			mainModule: "import { lowest } from \"./other\";\n" + read,
			otherModule: importOfContracts + importOfRead +
				"export const early: number = read();\nexport let lowest: PositiveOrZeroNumber = 1;",
		}, isCorrect: false},
		"a member of all that a file exports that imports this one": {files: map[string]string{
			mainModule: "import * as other from \"./other\";\n" +
				"export function read(): PositiveOrZeroNumber { return other.lowest; }\n",
			otherModule: importOfContracts + importOfRead +
				"export const early: number = read();\nexport const lowest: PositiveOrZeroNumber = 1;",
		}, isCorrect: false},
		"a constant that the file imports from itself": {files: map[string]string{
			mainModule: "import { lowest as own } from \"./main\";\n" +
				"export function read(): PositiveOrZeroNumber { return own; }\nread();\n" +
				"export const lowest: PositiveOrZeroNumber = 1;",
		}, isCorrect: false},
		"a constant of a file that imports only a type": {files: map[string]string{
			mainModule: "import { lowest } from \"./other\";\nexport type Price = number;\n" + read,
			otherModule: importOfContracts + "import type { Price } from \"./main\";\n" +
				"export const lowest: PositiveOrZeroNumber = 1;\nexport const price: Price = 1;",
		}, isCorrect: true},
	})
}

func expectFirstValues(test *testing.T, programs map[string]firstValueProgram) {
	test.Helper()

	for name, program := range programs {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			files := maps.Clone(program.files)
			files[mainModule] = importOfContracts + files[mainModule]

			messages := analyzeProject(test, temporaryProject{
				files: files, links: nil, options: nil, roots: nil, exclude: nil,
			})
			if (len(messages) == settings.EmptyLength) != program.isCorrect {
				test.Fatalf("correct: %t, messages: %q", program.isCorrect, messages)
			}
		})
	}
}
