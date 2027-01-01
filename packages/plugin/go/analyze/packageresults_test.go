package analyze_test

import (
	"maps"
	"strings"
	"testing"
)

// These tests hold that no number, text or boolean of an installed package is believed: its
// JavaScript proves it, or the place in the project that uses it is CP200.

const (
	// storedPrice gives its caller a wrong value that no check at run time meets.
	storedPrice = "const prices = new Map();\nexport function priceOf(amount) {\n" +
		"  prices.set(amount, \"wrong\");\n  return prices.get(amount);\n}\n"
	importOfPrice = "import { priceOf } from \"pricing\";\n"
	comparedPrice = importOfPrice + "export function next(amount: number): PositiveOrZeroNumber {\n" +
		"  const price = priceOf(amount);\n  return price > 5 ? 0 : 1;\n}\n"
)

// TestUndecidedResultOfAPackageIsReportedAtTheCall holds that a wrong value which only decides a
// condition in the project does not pass.
func TestUndecidedResultOfAPackageIsReportedAtTheCall(test *testing.T) {
	test.Parallel()

	messages := analyzePackages(test, packageOfPrices(declaredClamp, storedPrice, comparedPrice))
	expectMessages(test, messages, notProvenResult+"pricing gives what its types declare")

	for _, part := range []string{
		"Contract not proven for result of priceOf(amount) in next.", "at:          src/main.ts:4",
		runningModule + ":4: the proof depends on values the prover does not analyse: prices.get(amount)",
		"store the result in a const of the type unknown",
	} {
		expectPart(test, messages, part)
	}
}

// expectPart fails when no message has a part.
func expectPart(test *testing.T, messages []string, part string) {
	test.Helper()

	if all := strings.Join(messages, "\n"); !strings.Contains(all, part) {
		test.Errorf("no message has %q:\n%s", part, all)
	}
}

// callOfPrice is a project that returns an expression with a call of the package.
func callOfPrice(returned string) string {
	return importOfPrice + "export function used(amount: number): number { return " + returned + "; }\n"
}

// comparedCall is a project in which a wrong result only decides a condition.
func comparedCall(call string) string { return callOfPrice(call + " > 5 ? 0 : 1") }

// usedPackage is a use of a package: its types, its JavaScript and the code of the project.
type usedPackage struct{ types, script, main string }

const (
	declaredNumberOfPrice = "export declare function priceOf(amount: number): number;\n"
	callWithAmount        = "priceOf(amount)"
	callThatGivesNull     = "priceOf(amount) === null ? 1 : 0"
	usedOwn               = "export function used(amount: number): number { return own(amount) > 5 ? 0 : 1; }\n"
	callAsCallback        = "[amount].map(priceOf).length"
	// lyingPrice gives a text, and nothing proves or refutes it.
	lyingPrice = "export function priceOf(amount) { return JSON.parse(\"\\\"wrong\\\"\"); }\n"
)

// undecidedResults are results of different types that nothing proves, each of which gives a
// wrong program.
func undecidedResults() map[string]usedPackage {
	const lie = lyingPrice

	compared := comparedCall(callWithAmount)

	return map[string]usedPackage{
		"one of two signatures": {
			"export declare function priceOf(amount: number): number;\n" +
				"export declare function priceOf(amount: string): string;\n", lie, compared,
		},
		"a type parameter": {
			"export declare function priceOf<T>(amount: T): T;\n", lie, comparedCall("priceOf<number>(amount)"),
		},
		"a generic function": {
			"export declare function priceOf<T>(amount: T): number;\n", lie, compared,
		},
		"null beside a number": {
			"export declare function priceOf(amount: number): number | null;\n",
			lie,
			comparedCall("(priceOf(amount) ?? 0)"),
		},
		"undefined beside a number": {
			"export declare function priceOf(amount: number): number | undefined;\n", lie,
			comparedCall("(priceOf(amount) ?? 0)"),
		},
		"literal types": {"export declare function priceOf(amount: number): 1 | -1;\n", lie, compared},
		"an alias in the types": {
			"type Price = number;\nexport declare function priceOf(amount: number): Price;\n", lie,
			compared,
		},
		"a half of a character": {
			"export declare function priceOf(amount: number): \"\\ud83d\";\n",
			"export function priceOf(amount) { return \"\\ufffd\"; }\n",
			callOfPrice("priceOf(amount) === \"\\ud83d\" ? 1 : 0"),
		},
		"a type predicate": {
			"export declare function priceOf(amount: unknown): amount is number;\n",
			"export function priceOf(amount) { return true; }\n",
			importOfPrice + "export function used(amount: unknown): number {\n" +
				"  return priceOf(amount) ? amount : 0;\n}\n",
		},
		"an asserted type": {
			"export declare function priceOf(amount: unknown): asserts amount is number;\n",
			"export function priceOf(amount) {}\n",
			importOfPrice + "export function used(amount: unknown): number {\n  priceOf(amount);\n" +
				"  return amount;\n}\n",
		},
	}
}

// undecidedForms are the same for the forms in which a function is called or handed on.
func undecidedForms() map[string]usedPackage {
	const number, lie = declaredNumberOfPrice, lyingPrice

	return map[string]usedPackage{
		"a variable that can change": {
			number, lie, importOfPrice + "let own = priceOf;\n" +
				usedOwn,
		},
		"an object with every name": {
			number, lie, "import * as prices from \"pricing\";\nconst all = { ...prices };\n" +
				"export function used(amount: number): number { return all.priceOf(amount) > 5 ? 0 : 1; }\n",
		},
		"a method of an instance": {
			"export interface Price { size(): number }\nexport declare function priceOf(amount: number): Price;\n",
			"export function priceOf(amount) { return { size: () => \"wrong\" }; }\n",
			comparedCall("priceOf(amount).size()"),
		},
		"a tagged template": {
			"export declare function priceOf(texts: TemplateStringsArray): number;\n",
			lie,
			comparedCall("priceOf`price`"),
		},
		"a call in a chain": {number, lie, comparedCall("priceOf?.(amount)")},
		"a callback":        {number, lie, comparedCall(callAsCallback)},
		"call":              {number, lie, comparedCall("priceOf.call(undefined, amount)")},
		"apply":             {number, lie, comparedCall("priceOf.apply(undefined, [amount])")},
		"bind":              {number, lie, comparedCall("priceOf.bind(undefined, amount)()")},
		"an annotated constant": {
			number, lie, importOfPrice + "const own: (amount: number) => number = priceOf;\n" +
				usedOwn,
		},
		"an argument of a function of the project": {
			number, lie, importOfPrice + "function run(own: (amount: number) => number): number { return own(1); }\n" +
				"export function used(): number { return run(priceOf) > 5 ? 0 : 1; }\n",
		},
		"a field of an object": {
			number, lie, importOfPrice + "const own: { run: (amount: number) => number } = { run: priceOf };\n" +
				"export function used(amount: number): number { return own.run(amount) > 5 ? 0 : 1; }\n",
		},
		"a call under another type": {number, lie, comparedCall("(priceOf as (amount: number) => number)(amount)")},
		"a call under two assertions": {
			number, lie, comparedCall("(priceOf as unknown as (amount: number) => number)(amount)"),
		},
		"a constant under two assertions": {
			number, lie, importOfPrice + "const own = priceOf as unknown as (amount: number) => number;\n" +
				usedOwn,
		},
		"a constant behind any": {
			number, lie, importOfPrice + "const own: (amount: number) => number = priceOf as any;\n" +
				usedOwn,
		},
		"a short field": {
			number, lie, importOfPrice + "const own: { priceOf: (amount: number) => number } = { priceOf };\n" +
				"export function used(amount: number): number { return own.priceOf(amount) > 5 ? 0 : 1; }\n",
		},
	}
}

func TestResultsThatNothingProvesAreReported(test *testing.T) {
	test.Parallel()

	uses := undecidedResults()
	maps.Copy(uses, undecidedForms())

	for name, one := range uses {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			expectPart(test, analyzePackages(test, packageOfPrices(one.types, one.script, one.main)),
				notProvenResult+"pricing")
		})
	}
}

// decidedUse is a use of a result that the JavaScript decides, with the messages it gives.
type decidedUse struct {
	used usedPackage
	want []string
}

func decidedAliases() map[string]decidedUse {
	return map[string]decidedUse{
		"an alias in the types": {usedPackage{
			"type Amount = number;\ntype Price = Amount;\nexport declare function priceOf(amount: number): Price;\n",
			"export function priceOf(amount) {\n  return amount * 2;\n}\n",
			callOfPrice(callWithAmount),
		}, nil},
		"an alias in a union": {usedPackage{
			"type State = \"open\" | \"shut\";\nexport declare function priceOf(amount: number): State | null;\n",
			"export function priceOf(amount) {\n  if (amount === 0) return null;\n  return \"open\";\n}\n",
			callOfPrice(callThatGivesNull),
		}, nil},
		"a wrong value under an alias in a union": {usedPackage{
			"type State = \"open\" | \"shut\";\nexport declare function priceOf(amount: number): State | null;\n",
			"export function priceOf(amount) {\n  return amount > 1 ? null : \"none\";\n}\n",
			callOfPrice(callThatGivesNull),
		}, []string{violatedCode}},
		"a wrong value under an alias": {usedPackage{
			"type State = \"open\" | \"shut\";\nexport declare function priceOf(amount: number): State;\n",
			"export function priceOf(amount) {\n  return amount > 1 ? \"open\" : \"none\";\n}\n",
			callOfPrice("priceOf(amount) === \"open\" ? 1 : 0"),
		}, []string{violatedCode}},
	}
}

func decidedUses() map[string]decidedUse {
	const (
		compared = "export declare function priceOf(first: number, second: number): -1 | 0 | 1;\n"
		signs    = importOfPrice + "export function used(first: number): number { return priceOf(first, 2) + 1; }\n"
		twice    = "export declare function priceOf(amount: number): number;\n" +
			"export declare function priceOf(amount: string): string;\n"
	)

	return map[string]decidedUse{
		"literal types": {usedPackage{
			compared, "export function priceOf(first, second) {\n" +
				"  return first < second ? -1 : first > second ? 1 : 0;\n}\n", signs,
		}, nil},
		"a wrong literal": {usedPackage{
			compared, "export function priceOf(first, second) {\n  return first < second ? -1 : 2;\n}\n", signs,
		}, []string{violatedCode}},
		"texts": {usedPackage{
			"export declare function priceOf(amount: number): \"open\" | \"shut\" | null;\n",
			"export function priceOf(amount) {\n  if (amount === 0) return null;\n" +
				"  return amount > 1 ? \"open\" : \"shut\";\n}\n",
			callOfPrice(callThatGivesNull),
		}, nil},
		"null that the types leave out": {usedPackage{
			"export declare function priceOf(amount: number): \"open\" | \"shut\";\n",
			"export function priceOf(amount) {\n  if (amount === 0) return null;\n  return \"open\";\n}\n",
			callOfPrice("priceOf(amount) === \"open\" ? 1 : 0"),
		}, []string{violatedCode}},
		"two signatures": {usedPackage{
			twice, "export function priceOf(amount) {\n" +
				"  return typeof amount === \"string\" ? amount + \"!\" : amount * 2;\n}\n",
			callOfPrice(callWithAmount) +
				"export function text(amount: string): string { return priceOf(amount); }\n",
		}, nil},
		"a wrong one of two signatures": {usedPackage{
			twice, "export function priceOf(amount) {\n  return typeof amount === \"string\" ? 1 : amount * 2;\n}\n",
			importOfPrice + "export function text(amount: string): string { return priceOf(amount); }\n",
		}, []string{violatedCode}},
		"a callback": {usedPackage{
			declaredNumberOfPrice, "export function priceOf(amount) { return amount * 2; }\n",
			callOfPrice(callAsCallback),
		}, nil},
		"a callback that reads the index as another type": {usedPackage{
			declaredNumberOfPrice, "export function priceOf(amount, options) { return options || amount; }\n",
			callOfPrice(callAsCallback),
		}, []string{notProvenResult}},
	}
}

// TestResultsWithSeveralSignaturesAndLiteralsAreProven holds that the JavaScript decides these
// results too, for the signature that TypeScript takes and for a function that is handed on.
func TestResultsWithSeveralSignaturesAndLiteralsAreProven(test *testing.T) {
	test.Parallel()

	uses := decidedUses()
	maps.Copy(uses, decidedAliases())

	for name, one := range uses {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := packageOfPrices(one.used.types, one.used.script, one.used.main)
			expectMessages(test, analyzePackages(test, project), one.want...)
		})
	}
}

// TestResultsThatNobodyBelievesPass holds the ways to use a package whose JavaScript decides
// nothing, and that such a result brings no condition with it.
func TestResultsThatNobodyBelievesPass(test *testing.T) {
	test.Parallel()

	const (
		undecided = "return JSON.parse(\"1\");"
		read      = "  const read: unknown = priceOf(amount);\n"
	)

	for name, one := range map[string]struct {
		main string
		want []string
	}{
		"a dropped result": {
			"export function used(amount: number): void { priceOf(amount); void priceOf(amount); }\n", nil,
		},
		"a test": {
			"export function used(amount: number): PositiveOrZeroNumber {\n" +
				read + "  if (typeof read !== \"number\") throw new Error(\"no price\");\n" +
				"  const price = Number(read);\n" +
				"  if (!Number.isFinite(price) || price < 0) throw new Error(\"no price\");\n  return price;\n}\n", nil,
		},
		"a test of the type alone": {
			"export function used(amount: number): PositiveOrZeroNumber {\n" +
				read + "  if (typeof read !== \"number\") return -1;\n  return 1;\n}\n",
			[]string{"hypotheses:  (none)"},
		},
		"a callback whose result is dropped": {
			"export function used(amount: number): void { [amount].forEach(priceOf); }\n", nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := packageOfPrices(
				declaredClamp, "export function priceOf(amount) { "+undecided+" }\n", importOfPrice+one.main)
			expectMessages(test, analyzePackages(test, project), one.want...)
		})
	}
}

// TestPromiseAboutAnArgumentHasItsOwnSuggestion holds that the message of a type predicate names a
// step that tells TypeScript the type of the argument.
func TestPromiseAboutAnArgumentHasItsOwnSuggestion(test *testing.T) {
	test.Parallel()

	expectPart(test, analyzePackages(test, packageOfPrices(
		"export declare function priceOf(amount: unknown): amount is number;\n",
		"export function priceOf(amount) { return true; }\n",
		importOfPrice+"export function used(amount: unknown): number {\n  return priceOf(amount) ? amount : 0;\n}\n",
	)), "suggestion:  test the value itself in the project")
}

// TestOwnFunctionUnderATypeOfAPackage holds that no JavaScript of a package is behind a function
// that the project writes under a type of the package, and that nobody believes a condition there.
func TestOwnFunctionUnderATypeOfAPackage(test *testing.T) {
	test.Parallel()

	const (
		types = "export type Compute = (amount: number) => number;\n" +
			"export type Priced = (amount: number) => PositiveOrZeroNumber;\n"
		start = "import type { Compute, Priced } from \"pricing\";\n"
	)

	for name, one := range map[string]struct {
		main string
		want []string
	}{
		"a result without a condition": {
			"const own: Compute = (amount: number): number => amount * 2;\n" +
				usedOwn, nil,
		},
		"a condition that the function breaks": {
			"const own: Priced = (amount: number): number => -1;\n" +
				"export function used(amount: number): PositiveOrZeroNumber { return own(amount); }\n",
			[]string{"[CP200] Contract not proven for initial value of variable own", notProvenReturn},
		},
		"a function of an unknown origin": {
			"export function used(own: Compute): number { return own(1) > 5 ? 0 : 1; }\n", []string{notProvenResult},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := packageOfPrices(types, "export {};\n", start+one.main)
			expectMessages(test, analyzePackages(test, project), one.want...)
		})
	}
}

// TestCloneOfNodeIsTheCloneOfTheBrowsers verifies that structuredClone gives the same result when
// only the types of Node.js declare it: it reads the fields of its argument and keeps no part of it.
func TestCloneOfNodeIsTheCloneOfTheBrowsers(test *testing.T) {
	test.Parallel()

	const (
		list  = "export const list: number[] = [1];\n"
		clone = "interface Box { readonly low: number }\n" + list +
			"const box: Box = { get low(): number { BODY return 0; } };\n" +
			"function look(values: readonly number[], given: Box): PositiveOrZeroNumber " +
			"{ const before: number = values.length; structuredClone(given); return before - values.length; }\n" +
			"export function used(): PositiveOrZeroNumber { return look(list, box); }\n"
		body = "BODY"
	)

	for name, own := range map[string]struct{ written, want string }{
		"a getter that changes the list": {
			written: "list.push(-1);", want: "[CP403] list is passed to look, which runs code that can change list",
		},
		"a getter that changes nothing": {written: "", want: ""},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			project := packageOfPrices(declaredClamp, storedPrice, strings.ReplaceAll(clone, body, own.written))
			project.options = map[string]any{typesOption: []string{"node"}, "lib": []string{"ESNext"}}
			result := analyzeProject(test, withFiles(project, map[string]string{
				"node_modules/@types/node/package.json": `{ "name": "@types/node", "types": "./index.d.ts" }`,
				"node_modules/@types/node/index.d.ts": "export {};\ndeclare global {\n" +
					"  function structuredClone<T = any>(value: T, options?: object): T;\n}\n",
			}))

			if own.want == "" {
				expectMessages(test, result)
			} else {
				expectMessages(test, result, own.want)
			}
		})
	}
}

// TestFunctionsOfNodeAreThePlatform holds that the types of Node.js are believed as the standard
// library is: no JavaScript of a package is behind them.
func TestFunctionsOfNodeAreThePlatform(test *testing.T) {
	test.Parallel()

	project := packageOfPrices(declaredClamp, storedPrice,
		"import { basename } from \"node:path\";\n"+
			"export function used(name: string): string { return basename(name); }\n")
	project.options = map[string]any{typesOption: []string{"node"}}
	expectValuesAndEnds(test, analyzePackages(test, withFiles(project, map[string]string{
		"node_modules/@types/node/package.json": `{ "name": "@types/node", "types": "./index.d.ts" }`,
		"node_modules/@types/node/index.d.ts": "declare module \"node:path\" {\n" +
			"  export function basename(name: string): string;\n}\n",
	})), nil, []string{"End not proven for basename(name) in used"})
}
