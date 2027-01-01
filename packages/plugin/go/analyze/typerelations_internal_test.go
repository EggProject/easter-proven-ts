package analyze

import (
	"fmt"
	"strings"
	"testing"

	shimast "github.com/microsoft/typescript-go/shim/ast"

	"github.com/EggProject/easter-proven-ts/packages/plugin/go/configuration"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/settings"
	"github.com/EggProject/easter-proven-ts/packages/plugin/go/smt"
)

// primitiveTypes are the types whose relation is never left undecided.
func primitiveTypes() []string {
	return []string{
		"number", "string", "boolean", "bigint", "symbol", "never", "void", "undefined", "null",
		"5", "\"red\"", "true", "5n", "number | undefined", "true | false", "\"red\" | 5", "string | null",
	}
}

// otherTypes are compared too, but can stay undecided.
func otherTypes() []string {
	return []string{
		"object", "{}", "unknown",
		"Color", "Color.Red", "Text", "Text.Red", "Level",
		"`a${string}`", "\"ab\"", "Date", "() => void", "(value: number) => string", "Function",
		"number[]", "readonly number[]", "[number, number]", "[]", "readonly [number]", "5[]", "(number | string)[]",
		"{ size: number }", "{ size?: number }", "{ size: number | undefined }", "{ size: 5 }",
		"{ readonly size: number }",
		"{ name?: string }", "{ size: number; name: string }", "{ size: number } & { name: string }",
		"{ size: number } | { name: string }", "{ kind: \"a\" } | { kind: \"b\" }", "{ kind: \"a\" | \"b\" }",
		"{ kind: \"a\" | \"b\" } & { size: number }", "{ length: number }", "{ inner: { size: number } }",
		"{ inner: { name?: string } }", "{ [key: string]: number }", "Map<string, number>", "Set<number>",
		"Item", "Hidden", "Accessor", "Private", "Protected", "Empty", "Tree", "Forest", "Json", "First",
		"{ sizeOf(): number }", "{ sizeOf: () => number }", "number & { brand: true }",
		"{ toString(): string }", "{ valueOf?: () => Object }", "{ constructor: Function; size: number }",
	}
}

// alwaysDecided begins the names of the comparisons of two primitive types.
const alwaysDecided = "Decided"

const relatedDeclarations = `
enum Color { Red, Green }
enum Text { Red = "red" }
enum Level { Low = 1, High = "abc".length }
class Item { size: number = 1; sizeOf(): number { return 1; } }
class Hidden { private size: number = 1; sizeOf(): number { return this.size; } }
class Protected { protected size: number = 1; sizeOf(): number { return this.size; } }
class Accessor { get size(): number { return 1; } }
class Private { #size: number = 1; sizeOf(): number { return this.#size; } }
interface Empty {}
interface Tree { value: number; children: Tree[] }
interface Forest { value: number; children: Forest[]; name: string }
type Json = string | number | Json[];
type First = string | First[];
export {};
`

// comparisons are the conditional types that compare every type with every other
// one.
func comparisons() string {
	primitives := primitiveTypes()
	others := otherTypes()

	return comparisonsOf(alwaysDecided, primitives, primitives) +
		comparisonsOf("PrimitiveWithOther", primitives, others) +
		comparisonsOf("OtherWithPrimitive", others, primitives) + comparisonsOf("Other", others, others)
}

func comparisonsOf(name string, sources, targets []string) string {
	var written strings.Builder

	for left, source := range sources {
		for right, target := range targets {
			fmt.Fprintf(&written, "type %s%d_%d = [%s] extends [%s] ? 1 : 2;\n", name, left, right, source, target)
		}
	}

	return written.String()
}

// TestRelationsAgreeWithTheChecker compares every type with every other one, as a
// conditional type does. The plugin can leave a pair undecided, but where it
// decides, it has to take the same branch as the checker: a wrong branch loses a
// condition without a word.
func TestRelationsAgreeWithTheChecker(test *testing.T) {
	test.Parallel()

	directory := test.TempDir()
	program := programOf(test, directory, relatedDeclarations+comparisons())
	solver := &smt.Solver{Path: "", Rlimit: settings.ResourceLimit}
	analyzer := New(program, directory, configuration.Options{Exclude: nil}, solver)

	for _, statement := range singleSource(program, directory).Statements.Nodes {
		if statement.Kind == shimast.KindTypeAliasDeclaration && statement.Type().Kind == shimast.KindConditionalType {
			expectTheBranchOfTheChecker(test, analyzer, statement)
		}
	}
}

func expectTheBranchOfTheChecker(test *testing.T, analyzer *Analyzer, comparison *shimast.Node) {
	test.Helper()

	text := nodeText(sourceFileOf(comparison), comparison)

	resolved := analyzer.resolveShape(comparison.Type())
	if resolved.kind != shapeLiteral {
		if strings.HasPrefix(comparison.Name().Text(), alwaysDecided) {
			test.Errorf("%s: undecided", text)
		}

		return
	}

	declared := analyzer.checker.GetTypeAtLocation(comparison.Type())
	if !analyzer.agrees(comparedType{resolved: resolved, declared: declared, optional: false}) {
		test.Errorf("%s: the plugin takes the branch %s", text, resolved.name)
	}
}
