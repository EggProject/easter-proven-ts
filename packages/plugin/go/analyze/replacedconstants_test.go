package analyze_test

import (
	"strings"
	"testing"
)

const (
	moduleOfConstant = "src/shop.ts"
	replacingFile    = "src/other.ts"
	readingFile      = "src/main.ts"
	exportedOne      = "export const lowest: number = 1;\n"
	commonModules    = "commonjs"
	openLowest       = "Contract not proven for return value of named"
	wholeShop        = "import * as market from \"./shop\";\n"
	readsLowest      = `import "./other";
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { lowest } from "./shop";
export function named(): PositiveOrZeroNumber { return lowest; }
`
)

// messagesOfReplaced analyzes a module with a constant, a file that can write it and one that reads it.
func messagesOfReplaced(test *testing.T, modules, other string) []string {
	test.Helper()

	shop := exportedOne
	if before, after, found := strings.Cut(other, "// other\n"); found {
		shop, other = exportedOne+before, after
	}

	options := map[string]any{moduleOption: modules}
	if modules == modulesOfBundlers {
		options[resolutionOption] = resolutionOfBundlers
	}

	return analyzeProject(test, temporaryProject{
		files: map[string]string{moduleOfConstant: shop, replacingFile: other, readingFile: readsLowest},
		links: nil, options: options, roots: nil, exclude: nil,
	})
}

// waysToReplace are programs that give the constant of a module of CommonJS another value.
func waysToReplace() map[string]string {
	return map[string]string{
		"one written member":    wholeShop + `(market as { lowest: number }).lowest = -1;`,
		"another operator":      wholeShop + `(market as { lowest: number }).lowest -= 9;`,
		"a member in brackets":  wholeShop + `(market as { lowest: number })["lowest"] = -1;`,
		"a member in a pattern": wholeShop + `({ value: (market as { lowest: number }).lowest } = { value: -1 });`,
		"delete":                wholeShop + `delete (market as { lowest?: number }).lowest;`,
		"another variable":      wholeShop + "const held: { lowest: number } = market;\nheld.lowest = -1;",
		"Object.assign":         wholeShop + `Object.assign(market, { lowest: -1 });`,
		"a function with this": `export function lower(this: { lowest: number }): void { this.lowest = -1; }
// other
` + wholeShop + `market.lower();`,
		"exports": "declare const exports: { lowest: number };\nexports.lowest = -1;\n// other\nexport {};",
		"module.exports": `declare const module: { exports: { lowest: number } };
module.exports.lowest = -1;
// other
export {};`,
		"the list of the loaded modules": `
declare const require: { cache: Record<string, { exports: { lowest: number } }> };
export function lower(name: string): void {
  const held = require.cache[name];
  if (held) { held.exports.lowest = -1; } }`,
		"the children of a module": `
interface Loaded { children: readonly { exports: { lowest: number } }[] }
declare const module: { parent: Loaded };
export function lower(): void { const held = module.parent.children[0]; if (held) { held.exports.lowest = -1; } }`,
		"the first module, taken by a pattern": `
interface Loaded { children: readonly { exports: { lowest: number } }[] }
declare const process: { mainModule: Loaded };
const { mainModule } = process;
export function lower(): void { const held = mainModule.children[0]; if (held) { held.exports.lowest = -1; } }`,
	}
}

// A module of CommonJS is an object whose members can be written.
func TestConstantOfACommonModuleThatIsReplaced(test *testing.T) {
	test.Parallel()

	for name, other := range waysToReplace() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, messagesOfReplaced(test, commonModules, other), openLowest)
		})
	}
}

// The object of an ECMAScript module refuses the writes that replace a constant of CommonJS.
func TestConstantOfAnECMAScriptModuleKeepsItsValue(test *testing.T) {
	test.Parallel()

	for name, other := range waysToReplace() {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, messagesOfReplaced(test, modulesOfBundlers, other))
		})
	}
}

// Everyday uses of a module, of its own object and of the program give nobody the object.
func TestConstantOfACommonModuleThatIsOnlyRead(test *testing.T) {
	test.Parallel()

	for name, other := range map[string]string{
		"a member": wholeShop + `export const copy: number = market.lowest;`,
		"a member with a type": wholeShop +
			`export const copy: number = (market as { readonly lowest: number }).lowest;`,
		"a function without this": "export function twice(): number { return lowest * 2; }\n// other\n" +
			wholeShop + `export const copy: number = market.twice();`,
		"an arrow function": "export const twice = (): number => lowest * 2;\n// other\n" +
			wholeShop + `export const copy: number = market.twice();`,
		"the question for the first module": `
declare const module: { readonly filename: string };
declare const require: { readonly main: unknown };
export const isFirst: boolean = require.main === module;
export const place: string = module.filename;`,
		"a variable with the name of a global": `
export const global = { size: 1 };
export function sizeOf(process: { size: number }): { size: number } { return process; }
export const held: { size: number } = global;`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectMessages(test, messagesOfReplaced(test, commonModules, other))
		})
	}
}
