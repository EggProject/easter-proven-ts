How a value from a form, a request, JSON, a service or a package gets a condition that is proven, which imports from a declaration file pass, and what to do about an error of TypeScript in a generated declaration file.

Write one function per source. It takes the raw value, tests it, throws an `Error` for bad input and returns the type with the condition. After that call no other test is needed, because every function that takes the result has the condition in its parameter type.

## Text or a number

```ts
export function parsePrice(raw: string): PositiveOrZeroNumber {
  const parsed = Number(raw);
  if (!Number.isFinite(parsed) || parsed < 0) throw new Error("bad price");
  return parsed;
}
```

- Store the converted value in a `const` and test the `const`. `Number(raw)` written a second time is a new unknown value.
- `parsed < 0` alone lets `NaN` through, and `parsed >= 0` alone lets `Infinity` through. `PositiveOrZeroNumber` needs `Number.isFinite`.
- `Number("")` is `0` in JavaScript, so an empty field passes this function as the price 0. If an empty field is an error, test `raw.length` first.
- The same guard works after `Number.parseInt(text, 10)`. An integer type needs `Number.isInteger` in place of `Number.isFinite`, and a test of its limit, see [Calculate with an integer](https://github.com/EggProject/easter-proven-ts/wiki/Types-and-Conditions#calculate-with-an-integer).
- A default such as `0` in place of `throw` is proven too, and it hides bad input. Use a default only where the requirement names one.

## JSON

`JSON.parse` returns `any`. A cast after it checks nothing: `return JSON.parse(text) as Item;` is `CP200`, and so is a test of the cast value itself. A field of it can be tested. [Reading an error](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#a-value-comes-from-json) has a function that reads an object field by field and is proven.

## Throw only an Error

A value that is thrown has to be an `Error` or an object of a class that extends it, and so has the reason of `Promise.reject`, of the `reject` of `new Promise` and of `abort`. `throw "bad price"` is `CP100`, also as `throw "bad price" as unknown as Error`.

A caught value can be anything, so the plugin does not let you throw it again as it is:

```ts
export function rethrown(run: () => PositiveOrZeroNumber): PositiveOrZeroNumber {
  let found = -1;
  try {
    found = run();
  } catch (error: unknown) {
    throw error instanceof Error ? error : new Error("unexpected value", { cause: error });
  }
  return found;
}
```

- `throw error;` in the `catch` [is `CP200`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-control-flow/src/rethrown-unknown.ts). Test it with `instanceof` first. Never leave the `throw` out: the error would be lost.
- A parameter or a field of the type `Error` [needs the same test](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-control-flow/src/thrown-parameter.ts), because an object that only has a `name` and a `message` has this type too.
- A helper that makes the error is fine, when [each of its `return` statements has a new error](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-control-flow/src/thrown-error.ts).
- An error of a class that only a declaration file describes, such as one of a package, is `CP200`. Put it into `new Error("...", { cause: error })`.

## A promise

`await` of a function that returns `Promise<number>` gives an unknown number. Test it after the `await`:

```ts
export async function parsedPrice(read: () => Promise<number>): Promise<PositiveOrZeroNumber> {
  const value = await read();
  const lowestPrice = 0;
  if (!Number.isFinite(value) || value < lowestPrice) {
    throw new RangeError("invalid price");
  }
  return value;
}
```

If the parameter is declared as `() => Promise<PositiveOrZeroNumber>`, every function that the project gives to it is proven [against this type](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#a-function-does-not-fit-its-type). One that plain JavaScript gives is believed. When it breaks the declaration, only the check of the return value finds it when the program runs, and only when your function promises the condition: a function that returns the value as `number` passes it on ([#35](https://github.com/EggProject/easter-proven-ts/issues/35)).

## A package

Of an installed package the plugin reads the types, and the JavaScript of [the functions](#the-javascript-of-a-package) that give the project a number, a text or a boolean. In the files that TypeScript reads there it reports [a byte that is not valid UTF-8](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#the-reason-is-the-byte--is-not-valid-utf-8) and [a field name in two spellings](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#the-reason-is-the-program-also-writes-this-name-as-). A TypeScript source in `node_modules` that the project imports is analysed like the code of the project, unless `exclude` names its package. Of the result the plugin knows the declared return type, and what the JavaScript proves beyond it: a bare `number` for which it proves nothing needs a guard like the ones above. If the JavaScript neither proves nor refutes such a result, the call is `CP200`. A function of yours that takes or returns an object type with a condition from the declaration file of an installed package is `CP200`, and so is one with an array, a `Map` or a union that the declaration file gives a name, such as `type Prices = PositiveOrZeroNumber[]`. Write such a type out in your own code. The name `Price` of a declaration `type Price = PositiveOrZeroNumber` counts as the condition type itself, also in `Price[]`. For a package in [`exclude`](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#exclude) the plugin believes no condition, also when its types come from `@types`: every result is an unknown value of its declared type and needs a guard.

### The JavaScript of a package

For some calls of a function of a package the plugin reads the JavaScript that runs for the import: for forms such as `export function priceOf`, `export const priceOf = () => {}`, a default export, `exports.priceOf = function () {}` and `module.exports = { priceOf }`, when its result is declared as `number`, `string`, `boolean`, `PositiveOrZeroNumber`, a literal type such as `"open"`, `null`, `undefined`, or a union of these, also under a type alias of the package. Of a function with several signatures it proves the one that TypeScript takes for the call. It runs nothing of it, and it does not believe a type that a comment there states.

This part is about the result of such a call. That the call ends is a second proof, and for that the plugin does not read the JavaScript of packages yet ([#47](https://github.com/EggProject/easter-proven-ts/issues/47)). So each call of a function of a package that `exclude` does not name is `CP200` at the moment, with the reason `no analysis of the package shows that ... ends`, also where the text below says that its result is proven.

When the JavaScript neither proves nor refutes a result that is a number, a text, a boolean, a `bigint`, a symbol, `null`, `undefined` or a union of these, the build fails with `CP200`, see [An undecided result](#an-undecided-result). The plugin finds these calls by the declaration that TypeScript resolves, not by the form of the code, so a form that it does not follow is `CP200` too.

An object, an array, a function, a `Promise`, or a union with one of them, such as `number | Date`, that a function of a package gives is believed as its types declare it, without a message, and so are its fields ([#47](https://github.com/EggProject/easter-proven-ts/issues/47)). Read the field into a `const` and test it. A method of such an object that gives a number, a text or a boolean is `CP200`. An exported constant of a package, a function that is declared as `never`, and a function that is called through an object with a type of the project, as in `const all: { priceOf(amount: number): number } = prices`, are believed too. The types of the runners Node.js (`@types/node` with `undici-types`) and Bun describe the runner, as the standard library of TypeScript does, and are believed ([test](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packageresults_test.go)).

The plugin follows the called name back to the package: through `priceOf!`, `prices["priceOf"]`, a `const` that holds the function, `await import("pricing")`, `import prices = require("pricing")`, and files of the project that export it again with `export { priceOf } from` or `export * from` ([test](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packageimports_test.go)). A function that is handed on or called through another one, as in `amounts.map(priceOf)`, `priceOf.call(undefined, amount)`, `const own: (amount: number) => number = priceOf`, `(priceOf as (amount: number) => number)(amount)` and `{ run: priceOf }` for a field of a function type, is proven or `CP200` at the place where it is handed on ([test](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packageresults_test.go)). These forms are `CP200` also when the JavaScript is right: a call through a `let`, or through an object such as `{ ...prices }`; a tagged template; a type predicate such as `value is number`, and `asserts value is number`; and a result whose type is a type parameter. Of a function that the project writes into a `const` with a type of a package, such as `const compare: Comparator = (first: number, second: number): number => first - second`, no JavaScript of the package is asked: the call gives its declared type, and a condition in it needs a guard.

```ts
import { lengthOf, named, priceOf } from "price-tools";
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function price(amount: number): PositiveOrZeroNumber {
  return priceOf(amount);
}

export function size(text: string): PositiveOrZeroNumber {
  return lengthOf(text);
}
```

`lengthOf` returns `text.trim().length` and is declared as `number`. Its JavaScript is an ES module and proves the condition, so the result in `size` needs no guard ([test](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/package-code-correct/expect.json)). The proof is about an argument of the declared type, and TypeScript gives a type also to values that have another one: `prices["a"]` of a `Record<string, number>` can be `undefined`. So for a parameter of the type `number`, `string` or `boolean`, also with `?` or `| undefined`, the result has the condition only when the plugin can follow the argument to a place that proves its type. For a parameter of the type `number[]`, `number | string`, `number | null`, `unknown` or `{ size: number }`, the JavaScript is proven for every value, so the result has the condition also for `JSON.parse(raw)` (`hasDeclaredType` in [packagetypedarguments.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagetypedarguments.go)). These arguments were run for a parameter of the type `number` or `string`; `magnitude` is the function of the package:

- With the condition: `price` and `price * 2` with a parameter `price: number`, `prices[0]! * 2`, `price > 1 ? price : -price`, `Math.round(price)`, `raw.length` of a text, `+prices["a"]!`, `doubled(price)` with `function doubled(price: number): number` in the project, `const doubled = price * 2;`, and `price` of the type `number | string` in `typeof price === "string" ? 1 : magnitude(price)` ([test](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagetypedarguments_test.go)).
- Without it: `prices["a"]!`, `prices[0]!`, a name from `const [first] = prices`, the variable of `for (const price of prices)`, `prices.pop()!`, `prices.length` of an array, `read as number`, `read.price` of an object, a `number | string` that a function writes after the test, `JSON.stringify(value)`, and a value of the type `any` such as `JSON.parse(raw)` ([test](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagetypedarguments_test.go), [test](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagearguments_test.go)).

Another argument can lack the condition too, also one that always has its type. When the result is `CP200`, store it in a `const`, test it and `throw`.

Other code can replace a function in `module.exports` of a CommonJS file while the program runs, because [every `require` of a file gives the same object](https://nodejs.org/api/modules.html#caching). So a proven result of such a file counts only when the plugin finds no other code that can do it: these are `CP200`, a package that the project loads and that loads this one, also where only the store of pnpm links the two; a loaded file that computes the name of a module, such as `require(name)`, that takes the loader of another file, such as `require.main.require`, that loads `node:module`, or that calls `eval`; and a project that hands the object of the package on or writes into it, such as `Object.assign(prices, { priceOf })` and `import("pricing").then(change)` ([test](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagepatches_test.go)). The caller learns no condition beyond the declared type: the result of a function that is declared as `number` always needs a guard ([test](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagechanges_test.go)).

The same holds for every function of a package in which one file imports another package, except a module of Node.js that runs no text and loads no file and is imported with `node:`, such as `node:path` (for `path` a bundler for browsers can take the npm package of that name), and for every function of a package in which one file returns, stores or gives away a member whose name is only known at run time, such as `return dates[index]` ([test](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagemembers_test.go)).

A function whose JavaScript breaks its declared type is `CP100`, with the file and the line in the package and an input that shows it. Here the package declares the result of `parsePrice` as `PositiveOrZeroNumber` and returns `Number(text)` ([test](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/package-code-wrong/expect.json)):

```text
return value of parsePrice of the package price-tools can break PositiveOrZeroNumber
```

Do not edit the file in `node_modules`, because the next installation overwrites it. Install a version of the package that is right, or call another function. When there is none, name the package in [`exclude`](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#exclude), guard each result, and name the new entry in your report. When the JavaScript is right and the plugin is wrong, leave the build red and report it.

```mermaid
flowchart TD
  A["The project calls a function of an installed package, or hands it on"] --> X{"Is the package in exclude?"}
  X -->|yes| U["The result is an unknown value of its declared type"]
  X -->|no| B{"Is the result a number, a text, a boolean, a bigint, a symbol or a union of these, null and undefined?"}
  B -->|no| T["The declared type is believed, without a message"]
  B -->|yes| V{"Is the result dropped, or stored in a const of the type unknown?"}
  V -->|yes| W["Passes. The value is unknown"]
  V -->|no| Y{"Does the plugin know which function runs, and can it compare its declared result?"}
  Y -->|no| G["CP200 at the place in the project"]
  Y -->|yes| C["Find every file that the import can run, one for each condition in exports that a runner can take"]
  C --> D{"What does the JavaScript of these files show?"}
  D -->|"every result has the declared type"| E["Passes. The call has the proven conditions too when the plugin can prove the type of each argument for a number, a text or a boolean, and the package is none of those that the text above excludes"]
  D -->|"a result breaks the type in every one of them"| F["CP100 in each file that can run"]
  D -->|"neither"| G
```

#### An undecided result

It is `CP200` at the place in the project, and `reason` names the place in the JavaScript that the proof does not follow. Here `total` gives a value out of a `Map` ([test](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-jsx-and-packages/src/package-undecided-result.ts)):

```ts
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { total } from "price-tools";

export function next(name: string): PositiveOrZeroNumber {
  const count = total(name);
  return count > 5 ? 0 : 1;
}
```

```text
[CP200] Contract not proven for result of total(name) in next.
  at:          src/package-undecided-result.ts:5
  function:    next
  obligation:  result of total(name)
  condition:   the JavaScript of the package price-tools gives what its types declare
  hypotheses:  (none)
  reason:      ../node_modules/price-tools/index.js:9: the proof depends on values the prover does not analyse: counts.get(name)
  suggestion:  store the result in a const of the type unknown, as in const result: unknown = ..., and test it with typeof before it is used
```

Store the result in a `const` of the type `unknown`, test it with `typeof`, convert it, and test the condition ([test](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/package-code-correct/src/undecided.ts)):

```ts
export function countOf(name: string): PositiveOrZeroNumber {
  const read: unknown = total(name);
  if (typeof read !== "number") throw new Error("no count");
  const count = Number(read);
  if (!Number.isFinite(count) || count < 0) throw new Error("wrong count");
  return count;
}
```

- A text is tested and converted in the same way, with `typeof read !== "string"` and `String(read)`.
- A result that the project does not use needs nothing: `priceOf(amount);` and `amounts.forEach(priceOf)` pass.
- In place of `amounts.map(priceOf)` and `priceOf.call(undefined, amount)`, call the function in a callback or a function of your own with the steps above.
- In place of a type predicate of a package, write the comparison itself, such as `typeof value === "number"`.

Never write `as` to make the message go away, and do not put the package in [`exclude`](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#exclude) for it: the steps above keep the check for each call.

A wrong result is `CP100` only when every file that can run gives one. When the package has `"browser": "./browser.js"` beside `"default": "./index.js"` and only `browser.js` is wrong, the result is undecided, because a project that runs on Node.js never takes that file ([test](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagecode_test.go)).

These forms were run:

| Form in the package                                                                                                                                                         | Result                                                                                                                       |
| --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| a guard with `return`, a constant that holds an arrow function, a function that another file of the package exports                                                         | [proven](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagecode_test.go)            |
| exports of a CommonJS file as TypeScript, Babel and esbuild write them, `module.exports` with an object, and one file for `production` and one for the rest                 | [proven](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packageexports_test.go)         |
| a result that a loop, a `switch` or a `try` statement assigned, one out of an object, an array or a class, a variable of the module, `arguments`, an `async` function       | [undecided](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagecode_test.go)         |
| an export that gets a right function and a wrong one, `eval`, `exports` given to another function                                                                           | [undecided](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packageexports_test.go)      |
| a field `browser` or `react-native` of the `package.json` that replaces a file of the package, or a file that another one of the package changes                            | [undecided](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagereplacements_test.go) |
| a wrong file that only some tools take beside the right one: `price.mts` or `price.cjs` beside `price.js` for `./price`, and the file in `main` beside the one in `exports` | [undecided](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagerunners_test.go)      |
| a package for which the project names another file: an entry of `paths` in `tsconfig.json`, and its name in the field `browser` or `alias` of the project's `package.json`  | [undecided](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagerunners_test.go)      |

The proof is about the files that are installed at the build. A file of the package that can change a built-in function, such as `Math.abs = ...`, leaves its results undecided ([test](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagewrites_test.go)). When the project or another package changes one while the program runs, the proof can be false ([#113](https://github.com/EggProject/easter-proven-ts/issues/113)).

### A declaration file of the project

The import of a value from a declaration file of the project that describes JavaScript is `CP200`, because nothing compares the file with that JavaScript:

```ts
import { lowest } from "./lowest";
```

```text
[CP200] Contract not proven for import of "./lowest" in module top level.
  at:          src/price.ts:2
  function:    module top level
  obligation:  import of "./lowest"
  condition:   the JavaScript does what src/lowest.d.ts declares
  hypotheses:  (none)
  reason:      unsupported construct: a declaration file of the project describes JavaScript the prover does not read
  suggestion:  write the module in TypeScript, or use import type when only its types are needed
```

```mermaid
flowchart TD
  A["An import finds a declaration file"] --> D{"Is it an import that no compiler keeps, such as import type or export type?"}
  D -->|yes| P["The import passes"]
  D -->|no| F{"Can it run a package or a file of the project in a way that is refused below, under JavaScript with the types of another package?"}
  F -->|yes| Y["CP900: write the package or the file that the message names in TypeScript, unless the message suggests another repair"]
  F -->|no| B{"Does the file belong to a package in exclude?"}
  B -->|yes| P
  B -->|no| C{"Is its real path outside every node_modules, or does the project name it by its path?"}
  C -->|no| P
  C -->|yes| E{"Does every place that the plugin finds for the import lead to the file that the declaration file describes, one that is no JavaScript, and is every value plain data?"}
  E -->|yes| P
  E -->|no| X["CP200: write the module in TypeScript; for a file that is no JavaScript, name the file itself and declare only plain data"]
```

A declaration such as `declare module "shop"`, `declare function` or `declare global` gives a function without such an import. The plugin believes it, also when it stands in a declaration file of the project ([#36](https://github.com/EggProject/easter-proven-ts/issues/36)).

**A type in a declaration file of the project** has its conditions proven and checked at run time as if it stood in a source.

**Which declaration files belong to the project.** Those whose real path is under no folder named `node_modules`, and those that a file of the project names by their path, such as `./node_modules/shop/index`. In `tsconfig.json`, `files`, `include` and [a path in `types`](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/declarations_test.go) name a file; an entry of `paths` and a folder in `typeRoots` do not. A real folder `node_modules/shop` that is imported as `shop`, or by a name that `paths` gives it, looks like an installed package, so its declarations are [treated as those of a package](#the-javascript-of-a-package), also when somebody wrote it into the project. The declaration files and the JavaScript of a package in [`exclude`](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#exclude) never belong to the project.

**A package of the same workspace** belongs to the project, because npm [links its folder](https://docs.npmjs.com/cli/v11/using-npm/workspaces) into `node_modules`. The import of a value from its declarations is `CP200`, also when TypeScript generated them ([#36](https://github.com/EggProject/easter-proven-ts/issues/36)). Two ways lead out:

- Import its TypeScript source, for example with `"types": "./src/index.ts"` in the `exports` of its `package.json`. The source is analysed like the code of the project.
- List its `tsconfig.json` under `references`. TypeScript then takes the source in place of the declarations, and the source is analysed and its TypeScript errors are reported, both with the options of the project that is built. Two kinds of error are the exceptions, also where no comment hides them: an unused `// @ts-expect-error`, and [the errors that make no proof false](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#moves-that-change-nothing), such as an unused name. TypeScript reports these two kinds only when the project under `references` is itself checked, with `ttsc check -p`. With [`disableSourceOfProjectReferenceRedirect`](https://www.typescriptlang.org/tsconfig/disableSourceOfProjectReferenceRedirect.html) TypeScript takes the declarations, and the import is `CP200`.

With both ways, build the JavaScript of the package from that source before the program runs. ttsc does not write it for a project under `references`, and nothing compares the two. Another module than the one TypeScript reads can also run for other reasons, such as the setting `paths`: see [Another module runs](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#another-module-runs).

**These imports pass,** because no compiler keeps them in the JavaScript: `import type`, `export type`, the type `import("./types").Price` and the JSDoc tag `@import`.

**These imports of a declaration file that describes JavaScript are `CP200`,** also when they name only types, because it depends on the compiler whether the import stays in the JavaScript:

| Import                                                                | Who keeps it                                                                                                                                                                                                                                                                                                      | Write instead                          |
| --------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------- |
| `import { type Price } from "./types"`                                | Node.js, when it runs [a TypeScript file itself](https://nodejs.org/api/typescript.html), and TypeScript with [`verbatimModuleSyntax`](https://www.typescriptlang.org/tsconfig/verbatimModuleSyntax.html)                                                                                                         | `import type { Price } from "./types"` |
| `import { Price } from "./types"`, where `Price` is a type or a class | Node.js in every file, TypeScript with `verbatimModuleSyntax` for a class, and a compiler that reads one file at a time, such as that of Vite, in some files, for example when they export `Price` again: it [cannot know what the name stands for](https://www.typescriptlang.org/tsconfig/isolatedModules.html) | `import type { Price } from "./types"` |
| `import { Size } from "./size"`, where `Size` is a `const enum`       | Node.js in every file, and the compiler of Vite whenever the program uses a value of the enum                                                                                                                                                                                                                     | the enum in TypeScript                 |
| `import {} from "./types"`                                            | Node.js, Vite, and TypeScript with `verbatimModuleSyntax`                                                                                                                                                                                                                                                         | nothing: remove the import             |

**These imports run the JavaScript,** so they are `CP200` whatever the declaration file exports, also when it exports only types:

- An import without a clause, such as `import "./lowest"`. It has no `import type` form: write the module in TypeScript.
- `export * from "./types"`. When only the types are needed, write `export type *`.
- The runtime of JSX, which TypeScript imports from the package in [`jsxImportSource`](https://www.typescriptlang.org/tsconfig/jsxImportSource.html) into a file with JSX, and `tslib`, which it imports with [`importHelpers`](https://www.typescriptlang.org/tsconfig/importHelpers.html). They pass when the package is installed, as React and `tslib` are. A TypeScript source of the project in place of `tslib` is [`CP900`](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/imports_test.go), because the proofs believe that its functions, such as `__importStar`, do what TypeScript defines: install `tslib` or remove `importHelpers`. A TypeScript source as the runtime of JSX passes: it is proven like every other source.
- `createElement` from the package in `jsxImportSource`. TypeScript [adds this import](https://github.com/microsoft/typescript-go/blob/main/internal/transformers/jsxtransforms/jsx.go) for a `key` after a spread, as in `<p {...more} key="a">`, and does not say when it finds no such module. The import passes when it finds JavaScript, JSON or a declaration file of an installed package, a package in `exclude`, or a source that the plugin analyses. The types of an installed package do not count when JavaScript of the project runs in its place, as described below. In every other case it is `CP200` at the element: write the `key` before the spread. When the object that is spread has a `key` too, take it out first, as in `const { key, ...rest } = item`.

**JavaScript without a declaration file** belongs to the project by the same rule. An import that runs it, such as `import "./setup.js"`, is `CP900` when TypeScript does not read the file; when TypeScript reads the file and does not check its types, the `CP900` stands in the JavaScript file itself. Only the import of `createElement` is `CP200`. See [CP900](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#cp900).

**JavaScript of the project can also run without an error,** for example by `import(("./setup.js"))`, with its name in parentheses, or by `import "./setup.js?run"` with `declare module "*?run"`. These forms are part of [#115](https://github.com/EggProject/easter-proven-ts/issues/115) and [#36](https://github.com/EggProject/easter-proven-ts/issues/36).

**JavaScript with the types of another package.** For a package without types of its own TypeScript [looks in `@types`](https://www.typescriptlang.org/docs/handbook/modules/reference.html#node_modules-package-lookups), and in the folders `node_modules` further up. When the import runs a package of the project that `exclude` does not name, such as a package of the workspace, nothing compares those types with its JavaScript, so [the import is `CP900`](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loadedpackages_test.go), with every setting of `allowJs`. Runners look for a module in different ways, so the plugin lists every place to which the import can lead, and the import passes only when each of them is shown to hold nothing that nobody has read. What it does not know is refused. These places count:

- `import` stops at the nearest folder `node_modules/shop` above the file ([PACKAGE_RESOLVE](https://nodejs.org/api/esm.html#resolution-algorithm-specification)). `require` goes on to the next one when that folder does not hold the file ([LOAD_NODE_MODULES](https://nodejs.org/api/modules.html#all-together)). So a nearer folder [ends the search](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loadedpackages_test.go) only when it is shown to hold the file: the one that `require` would load, or, when its `package.json` has `exports`, one that `exports` gives under a condition that [a runner can reach](#the-conditions-that-a-runner-can-reach). These do not hide a package of the project further up: a folder with only a README or only declaration files, a version whose `package.json` names its JavaScript only in the field `module`, and, for an import of `shop/lib/price`, a version with only `lib/price.mjs`. `require` reads neither of the last two.
- The search starts from the source, from its real path, and from the folder that `outDir` gives its JavaScript, also when `outDir` leads into another package. That folder [counts only when TypeScript writes JavaScript](https://github.com/EggProject/easter-proven-ts/blob/main/tests/output-folder.test.mjs): not with `noEmit` or `emitDeclarationOnly`, but with `ttsc build --emit`, which writes in spite of them, and `--outDir` on the command line replaces the one of `tsconfig.json`. A file of a project under `references` follows the options of that project.
- For a name such as `#shop` the entry in `imports` of the `package.json` decides, under each condition that [a runner can reach](#the-conditions-that-a-runner-can-reach). When the entry names a script of the project in place of a package, or a path leads out of its package to one, such as `shop/../../src/price.js`, and TypeScript takes the types of an installed package, [the import is `CP900` too](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loadedpackages_test.go). A file without an extension counts as a script. A source that the plugin analyses passes, and so does the file that TypeScript writes for it, such as `dist/price.js` for `src/price.ts`, also before the build. Another `price.js` beside the source is `CP900`. A TypeScript file outside of the program is `CP900` too: add it to `include`. A JSON file passes when TypeScript reads JSON in its place too and both have the same types: [the same keys, and values of the same kind](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loadedpackages_test.go). Every other one is `CP900`, also in the place of a module of another kind. Another file that is no script, such as a stylesheet, passes when TypeScript reads the declaration of a file with the same extension and this declares only plain data, as for `"#theme.css": { "development": "./src/theme.css", "default": "some-ui/theme.css" }`. Every other one is `CP900`, such as `./own/patch.data` in place of the package `shop`, because `require` [runs a file with an unknown extension as JavaScript](https://nodejs.org/api/modules.html#file-modules). A name that the last row of the table below refuses is `CP900`. An address passes when its scheme is `node:`, `npm:`, `jsr:`, `bun:` or `cloudflare:`; every other one in a `package.json`, such as `file:///shop/own/lowest.js` or `data:text/javascript,...`, is [`CP900`](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/importedplaces_test.go). A package with `exports` that imports its own name runs itself.
- A file counts for a name [with every extension](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/importedplaces_test.go), because each tool adds other ones: for `./own/react` in an entry, `own/react.mjs` counts as well as `own/react.js` and `own/react/index.js`, also `own/react.ios.js` and a name in other letters, such as `own/React.js`. A stylesheet, a picture or a map beside it, such as `react.css`, does not count, and neither does `react.test.ts`. An entry that names a file that does not exist, or a folder without an index file, is `CP900`, before and after a build alike, because nothing shows what will stand there.
- [The field `browser`](https://github.com/defunctzombie/package-browser-field-spec) of a `package.json`, and every other field of this form, such as `react-native` or `alias`, puts another module [in the place of the import](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/importedplaces_test.go), in each `package.json` above the file. The plugin follows it, through several steps too. The value `false` stands for an empty module, so that every name of it is `undefined`: such an import is `CP900` as well, and so is one for which `alias` names [a global variable](https://parceljs.org/features/dependency-resolution/#global-aliases). In `alias` the key of a package counts [for each path in it](https://parceljs.org/features/dependency-resolution/#package-aliases), and [a key can be a pattern](https://parceljs.org/features/dependency-resolution/#glob-aliases): one with a single `*` is followed, and an import that another pattern can mean is `CP900`.
- `paths` and `baseUrl` count [in each `tsconfig.json` and `jsconfig.json` above the file](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/importedplaces_test.go), with their `extends` and `references`, because a bundler such as Rolldown [takes the nearest one](https://rolldown.rs/reference/InputOptions.tsconfig). One under `references` counts only for the files that it can include and for those in its folder. A name such as `#data.json` for which `imports` has no entry is followed through `paths` alone. The JavaScript of an installed package proves a result as long as nothing stands where a configuration that TypeScript does not check leads its name.
- An import that only a declaration such as `declare module "*.css"` or `declare module "*?raw"` explains passes [when it leads to a file of data](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/importedplaces_test.go) with the extension that the import names, such as `@/app.css`. The text behind a `?` is no part of the path. JavaScript of the project behind such a name is `CP900`.
- A file of the project in a folder `node_modules`, such as a link `node_modules/shop.js`, [counts before the package `shop`](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/importedplaces_test.go).
- A package of the project with the name of a module of Node.js, Bun or Deno, such as `util`, is `CP900` when TypeScript reads its source: Node.js [runs its own module](https://nodejs.org/api/modules.html#built-in-modules).
- For JSX every name counts under which a tool can import the runtime: `jsx-runtime` and `jsx-dev-runtime` of the package in [`jsxImportSource`](https://www.typescriptlang.org/tsconfig/jsxImportSource.html), of the one in a nearer `tsconfig.json`, and of `react`, which tools take by default. In a package of the project the file for `jsx-dev-runtime` has to be [a source that the plugin analyses](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/importedplaces_test.go) when there is one, because a build for the development runs it.

Write the package or the file that the message names first in TypeScript: TypeScript then takes its source and not the other types. When a nearer folder has other types, such as one in `src/node_modules/@types` or a folder `src/node_modules/shop` with only declaration files, remove them too, because TypeScript reads them first. When an installed version nearer to the file should run, import a file that this version holds, with its extension, such as `shop/lib/price.mjs`, or install a version whose `package.json` has `main` or `exports`. The search from the folder that `outDir` gives the JavaScript has to find that version too: with `"outDir": "dist"`, a version in `src/node_modules/shop` is not found from `dist`, and the import stays `CP900`. When TypeScript reads the source of a nearer package whose JavaScript is not built yet, build that package first.

**A declaration file for another kind of file** is `styles.d.css.ts` for `styles.css`, with [`allowArbitraryExtensions`](https://www.typescriptlang.org/tsconfig/allowArbitraryExtensions.html), or `styles.module.css.d.ts` for `styles.module.css`. Prefer the first form, here `styles.module.d.css.ts`: TypeScript does not find the second one for every import. The import can then be `TS2307`, for example when an entry of `imports` or `exports` leads to the stylesheet. The described file has to exist, beside the declaration file or at the same place in another folder of [`rootDirs`](https://www.typescriptlang.org/tsconfig/rootDirs.html). An import that finds the declaration file passes when every place that the plugin finds for the import is the described file or its copy in the folder of `outDir`, as the table below shows, and when each value it exports is plain data: strings, numbers, booleans, `null`, `undefined`, literals, and objects and arrays of these. Nothing compares such a value with the file: when `price` is declared as `number` and the file holds a text, the build is green ([#36](https://github.com/EggProject/easter-proven-ts/issues/36)). A function in it is `CP200`, because `require` of Node.js [runs a file with an unknown extension as JavaScript](https://nodejs.org/api/modules.html#file-modules). A value with a condition type is `CP200` too, because the plugin would believe a condition that nothing checks, and so is a value whose type TypeScript does not find or that has its type in one of these forms: `typeof other`, `Theme["color"]`, `keyof Theme`, `Partial<Theme>` or a template literal type. Declare only plain data in such a file, each value with its type: `number` in place of a condition type. Store the value in a `const` inside the function that uses it and test the `const`, a number with `Number.isFinite`: `value >= 0` also accepts the text `"5"`. The plugin does not look into the file: JavaScript in a file `shop.data` whose declared values are plain data runs with `require`, and the build is green ([#115](https://github.com/EggProject/easter-proven-ts/issues/115)).

The import has to load the described file itself, because the same declaration file can stand for JavaScript. When a place that the plugin finds for the import holds another file, or can hold one, the import is `CP200`. The configuration and the plugins of a bundler do not count, except for an alias of Vite that the adapter of ttsc gives to the plugin inside Vite: when another file runs through any other form, such as a regular expression in `resolve.alias`, [the import passes](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#another-module-runs). [These imports were run](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loadedfiles_test.go):

| Import                                                                                                                                                                                                                                                              | Result  |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------- |
| `./shop.data`, with `shop.data` in the folder, or only in another folder of `rootDirs`                                                                                                                                                                              | passes  |
| a name that `paths` or an entry of `imports` leads to `shop.data`, such as `@/shop.data`                                                                                                                                                                            | passes  |
| `shop/shop.data` of a linked package, by its path or by `"exports": { "./shop.data": "./dist/shop.data" }`                                                                                                                                                          | passes  |
| `app/shop.data` in the package `app` itself, when its `exports` leads to `shop.data`                                                                                                                                                                                | passes  |
| `./shop.data` without a file `shop.data`: Node.js then loads `shop.data.js` or `shop.data/index.js`                                                                                                                                                                 | `CP200` |
| `./shop.data` when `shop.data` is a link to JavaScript, or a script with this name before its extension, such as `shop.data.js` or `shop.data.ts`, stands beside it, in the folder of `outDir` or in another folder of `rootDirs`                                   | `CP200` |
| `./shop.data` when two folders of `rootDirs` have a file `shop.data`                                                                                                                                                                                                | `CP200` |
| `./shop.data.js`, also when `shop.data.d.ts` stands beside a file `shop.data`; and `./shop.data.JS`, which a file system can take for `shop.data.js`                                                                                                                | `CP200` |
| a name that `imports` or `exports` leads to anything else, under a condition that [a runner can reach](#the-conditions-that-a-runner-can-reach): to JavaScript, to another file, to a file or a package that does not exist                                         | `CP200` |
| a name that `paths` leads to `shop.data`, when a package in `node_modules` has the same name and a file for it                                                                                                                                                      | `CP200` |
| the bare name of a package, such as `shop`, also when `main` or `exports` names the data file: import the file by its own name                                                                                                                                      | `CP200` |
| a path with another character than letters, combining marks, digits, spaces and `-_.~@+$&=,'()[]`, such as `%`, `?`, `#`, `!`, `\`, `:` or a tab, except a `#` at the start; or with a space at an end of a name or a dot at its end: rename the file or the folder | `CP200` |

The rows that pass hold for the form `shop.d.data.ts`. With `shop.data.d.ts` those through `imports` or `exports` are `TS2307`, and in an ES module with `"module": "nodenext"` all of them; an entry that names this file under `types` passes.

A build with ttsc does not change which of these imports pass. A name that the last row refuses can lead to another file than the one of this name: Node.js reads the names of ES modules [as URLs](https://nodejs.org/api/esm.html#urls), in which `?` and `#` [end the path](https://url.spec.whatwg.org/#path-state) and `\` [is a `/`](https://url.spec.whatwg.org/#path-state). A URL [drops](https://url.spec.whatwg.org/#concept-basic-url-parser) each tab and line break, and a space or a control character at its end, and Node.js [decodes `%2e`](https://nodejs.org/api/url.html#urlfileurltopathurl-options). webpack [runs the loaders](https://webpack.js.org/concepts/loaders/#inline) that stand before a `!`. Windows [drops a space or a dot](https://learn.microsoft.com/en-us/dotnet/standard/io/file-path-formats#trim-characters) at the end of a name and [reserves](https://learn.microsoft.com/en-us/windows/win32/fileio/naming-a-file#naming-conventions) `<`, `>`, `:`, `"`, `|` and `*`. Every character outside of the list is refused, also when no program is known that reads it in another way.

The files that [typed-css-modules](https://github.com/Quramy/typed-css-modules), [typed-scss-modules](https://github.com/skovy/typed-scss-modules), [happy-css-modules](https://github.com/mizdra/happy-css-modules), [css-typed](https://github.com/connorjs/css-typed) and [css-modules-kit](https://github.com/mizdra/css-modules-kit) write for a stylesheet pass where TypeScript finds them. Those of css-typed need `"skipLibCheck": true` when an exported class name is no valid name in TypeScript, as `my-class` with `--localsConvention none`: css-typed then writes `export = { ... }`, which TypeScript refuses with `TS1046` and `TS2714`. css-modules-kit hides the errors in its files under `// @ts-nocheck`. In the values of such a file these errors stay hidden, in its types they are reported. One form is not supported and is `CP200`: a class that the file takes from the declaration of another stylesheet, with `typeof import("./other.css")` or `await import("./other.css")`, as happy-css-modules and css-modules-kit write it for `@import` and for `@value ... from`. css-modules-kit writes a form that passes when it is set to [named exports](https://github.com/mizdra/css-modules-kit/tree/main/examples/2-named-exports). happy-css-modules [writes the class as a plain `string`](https://github.com/mizdra/happy-css-modules/blob/main/src/emitter/dts.ts), which passes, when its pattern does not match the other stylesheet: with `hcm 'src/**/*.module.css'`, keep the shared classes in `shared.css`. When the setting of your tool does not fit the project, leave the build red and say so in your report.

Tests: [JavaScript with a declaration file](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-declared-javascript/expect.json), [another kind of file](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-declared-data/expect.json), [JavaScript that TypeScript does not read](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-unread-javascript/expect.json), [folders, links, types, enums and stylesheets](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/declarations_test.go), [the file that an import of data loads](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loadedfiles_test.go), [the package that runs](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loadedpackages_test.go), [imports without a value, JSX and helpers](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/imports_test.go), [`references`](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/references_test.go).

#### The conditions that a runner can reach

In `imports` and `exports` of a `package.json` a runner takes the first condition that it sets ([Conditional exports](https://nodejs.org/api/packages.html#conditional-exports)), so the order decides which files the plugin reads (`readConditions` in [entryconditions.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/entryconditions.go)). The condition `types` counts for TypeScript only. These entries of `exports` were run, each with two files; [the test](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/entryconditions_test.go) has more entries of this kind:

| Entry                                                                                     | Is `other.js` read?                         |
| ----------------------------------------------------------------------------------------- | ------------------------------------------- |
| `"browser": "./other.js", "default": "./index.js"`                                        | yes                                         |
| `"default": "./index.js", "browser": "./other.js"`                                        | no, every runner sets `default`             |
| `"import": "./index.js", "default": "./other.js"`                                         | yes                                         |
| `"import": "./index.js", "require": "./index.js", "default": "./other.js"`                | no, every runner sets `import` or `require` |
| `"import": { "node": "./index.js" }, "require": "./index.js", "default": "./other.js"`    | yes, not every runner sets `node`           |
| `"default": { "import": "./index.js", "require": "./index.js" }, "browser": "./other.js"` | no                                          |
| `"import": null, "require": "./index.js", "default": "./other.js"`                        | no, `null` refuses the import               |
| `"default": ["./index.js", "./other.js"]`                                                 | no                                          |
| `"default": ["./missing.js", "./other.js"]`, without a file `missing.js`                  | yes                                         |

### A declaration file that a tool generates

It belongs to the project too. An error of TypeScript in it is reported, also when the tool hides it under a comment or `skipLibCheck` hides it. Beside [the errors that stay hidden in every file](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#moves-that-change-nothing), those in the table stay hidden: tools write them in correct projects too, and the declaration gives nothing that correct code does not give.

| Hidden error                                                                                             | What the declaration gives                                                     | Who writes it                                                                                                                                       |
| -------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| `TS2503` or `TS2833`: nothing declares the namespace of a type                                           | the type `any`, and nothing in `extends`                                       | Next.js with [`typedRoutes`](https://nextjs.org/docs/app/api-reference/config/next-config-js/typedRoutes), `JSX.Element` with the types of React 19 |
| `TS2666`: an `export type` in `declare global` or in an addition to a module                             | a new name for a type; a name that exists outside of this block keeps its type | [unimport](https://github.com/unjs/unimport/blob/main/src/utils.ts), the generator behind unplugin-auto-import                                      |
| `TS1036`: a statement among declarations                                                                 | nothing, because a declaration file does not run                               | unimport, `import('vue')`                                                                                                                           |
| `TS2536`: a key that TypeScript cannot know the type to have, because one of the two is a type parameter | the type of the value at that key, or `unknown`                                | [Vue Router](https://github.com/vuejs/router/blob/main/packages/router/src/unplugin/codegen/generateDTS.ts), `Info['routes']`                       |

For every other error look for the cause first. `TS2307` for a module such as `~icons/shop`: add the types of the tool that provides it to `types` of `tsconfig.json`. `TS2882` for a file below `.next/types` that `next-env.d.ts` imports: Next.js has not written it yet, so run [`next typegen`](https://nextjs.org/docs/app/api-reference/cli/next#next-typegen-options) before the check. `TS2305` or `TS2694` for a name that a package does not have: install the version of the package for which the tool writes the file.

When you cannot repair the cause, take the generated file out of `include` in the `tsconfig.json` that ttsc checks, as the Next.js example does: only [tsconfig.next.json](https://github.com/EggProject/easter-proven-ts/blob/main/examples/nextjs/tsconfig.next.json) includes `.next/types`. TypeScript then reports each use of a global name that only this file declares. When such a use remains and you cannot remove it, put the file back, leave the build red and say so in your report.

Tests: [the forms of these tools, and the errors that are reported](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/hiddenerrors_test.go).

## Bad input at run time

The emitted JavaScript checks the parameters on entry, so a caller in plain JavaScript is stopped as well. The error is a `RangeError` whose `name` is `ContractViolation`:

```text
contract PositiveOrZeroNumber (Number.isFinite(value) && value >= 0) violated at itemCount parameter cart.items[1].price (src/main.ts:38): got -1
```

A `catch` that answers every `RangeError` with "bad input" also hides these violations. Compare `error.name`, or throw another kind of `Error` from your own functions.

Not every type is checked at run time: [What is proven](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#wrong-programs-that-pass) says where they are listed. A value of a type such as `Request` or `URLSearchParams` is not checked: read plain strings from it and test those, as [the route handler of the Next.js example](https://github.com/EggProject/easter-proven-ts/blob/main/examples/nextjs/app/api/total/route.ts) does.

Sources: [parsePrice](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/parse-price/src/main.ts), [parseInt](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/parse-int.ts), [Infinity through a filter](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/array-operations-wrong/src/main.ts), [JSON with a test after the cast](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-objects/src/json-parse.ts), [promises](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/async-proven/src/main.ts) with [their runtime calls](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/async-proven/expect.json), [the runtime message](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/runtime-structural/expect.json), [the emitted error](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/checks.go), [the types that are checked](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/shapes.go).
