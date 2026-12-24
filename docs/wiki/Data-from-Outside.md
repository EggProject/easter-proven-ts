How a value from a form, a request, JSON, a service or a package gets a condition that is proven, and which imports from a declaration file pass.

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

If the parameter is declared as `() => Promise<PositiveOrZeroNumber>`, the plugin believes the declaration at build time. A callback that breaks it is found only when the program runs, by the check of the return value.

## A package

Of an installed package the plugin reads the declaration files, not the JavaScript ([#47](https://github.com/EggProject/easter-proven-ts/issues/47)). A TypeScript source in `node_modules` that the project imports is analysed like the code of the project. The declared return type of a package function is what the plugin knows about the result: a bare `number` needs a guard like the ones above. If the package declares `PositiveOrZeroNumber`, the plugin believes it, also when the package is wrong. For a package in [`exclude`](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#exclude) the plugin believes no condition: every result is an unknown value of its declared type and needs a guard.

### A declaration file of the project

The import of a value from a declaration file of the project itself is `CP200`, because nothing compares the file with the JavaScript it describes:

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
  A["An import finds a declaration file"] --> B{"Does the file belong to a package in exclude?"}
  B -->|yes| P["The import passes"]
  B -->|no| C{"Is its real path outside every node_modules, or does the project name it by its path?"}
  C -->|no| P
  C -->|yes| D{"Is it an import type, or is every name in it a type or a const enum that TypeScript drops?"}
  D -->|yes| P
  D -->|no| E{"Does it describe a file that is no JavaScript, and is every value it exports plain data?"}
  E -->|yes| P
  E -->|no| X["CP200: write the module in TypeScript; for a file that is no JavaScript, declare only plain data"]
```

`declare module "shop"`, `declare function`, `declare class`, `declare global` and `export as namespace Shop` give a name without such an import. The plugin believes them, also when they stand in a declaration file of the project ([#36](https://github.com/EggProject/easter-proven-ts/issues/36)), see [What is proven](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#wrong-programs-that-pass).

**Which declaration files belong to the project.** Those whose real path is under no folder named `node_modules`, and those that a file of the project names by their path, such as `./node_modules/shop/index`. In `tsconfig.json`, `files`, `include` and [a path in `types`](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/declarations_test.go) name a file; an entry of `paths` and a folder in `typeRoots` do not. A real folder `node_modules/shop` that is imported as `shop`, or by a name that `paths` gives it, looks like an installed package, so its declarations are believed, also when somebody wrote it into the project ([#47](https://github.com/EggProject/easter-proven-ts/issues/47)).

**A package of the same workspace** belongs to the project, because npm [links its folder](https://docs.npmjs.com/cli/v11/using-npm/workspaces) into `node_modules`. The import of a value from its declarations is `CP200`, also when TypeScript generated them ([#36](https://github.com/EggProject/easter-proven-ts/issues/36)). Two ways lead out:

- Import its TypeScript source, for example with `"types": "./src/index.ts"` in the `exports` of its `package.json`. The source is analysed like the code of the project.
- List its `tsconfig.json` under `references`. TypeScript then takes the source in place of the declarations, and the source is analysed and its TypeScript errors are reported, both with the options of the project that is built. With [`disableSourceOfProjectReferenceRedirect`](https://www.typescriptlang.org/tsconfig/disableSourceOfProjectReferenceRedirect.html) TypeScript takes the declarations, and the import is `CP200`.

With both ways, build the JavaScript of the package from that source before the program runs. ttsc does not write it for a project under `references`, and nothing compares the two. Several settings, such as `paths`, or `types` in a `package.json`, can lead TypeScript to another module than the one that runs, see [Another module runs](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#another-module-runs).

**These imports pass,** because no JavaScript is loaded: `import type`, the JSDoc tag `@import`, and an import whose every name is a type, such as `import { type Price } from "./types"`. A class counts as a value, also when it is used only as a type: its import is `CP200` until it is written as `import type`. With [`verbatimModuleSyntax`](https://www.typescriptlang.org/tsconfig/verbatimModuleSyntax.html) TypeScript keeps `import { type Price } from "./types"` as `import {} from "./types"`, so it is `CP200`; write `import type`.

A `const enum` that is imported by its name passes too, because TypeScript [writes its value in place of the name](https://www.typescriptlang.org/docs/handbook/enums.html#const-enums). With `isolatedModules`, `verbatimModuleSyntax` or `preserveConstEnums`, and in a source file written in JavaScript, TypeScript can keep that import. In each of these cases it is `CP200`.

**These imports run the JavaScript,** so they are `CP200` whatever the declaration file exports, also when it exports only types:

- An import without a name, such as `import "./lowest"`. It has no `import type` form: write the module in TypeScript.
- `import * as types from "./types"` and `export * from "./types"`. When only the types are needed, write `import type * as types` or `export type *`.
- The two imports that TypeScript adds itself: the runtime of JSX from the package in [`jsxImportSource`](https://www.typescriptlang.org/tsconfig/jsxImportSource.html), to each file with JSX, and `tslib` with [`importHelpers`](https://www.typescriptlang.org/tsconfig/importHelpers.html). They pass when the package is installed, as React and `tslib` are.

**JavaScript without a declaration file** belongs to the project by the same rule. An import that runs it, such as `import "./setup.js"`, is `CP900` when TypeScript does not read the file or does not check its types, see [CP900](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#cp900).

**A declaration file for another kind of file** is `styles.d.css.ts` for `styles.css`, with [`allowArbitraryExtensions`](https://www.typescriptlang.org/tsconfig/allowArbitraryExtensions.html), or `styles.module.css.d.ts` when `styles.module.css` exists, beside it or at the same place in another folder of [`rootDirs`](https://www.typescriptlang.org/tsconfig/rootDirs.html). An import of it passes when each value it exports is plain data: strings, numbers, booleans, `null`, `undefined`, literals, and objects and arrays of these. Nothing compares such a value with the file: when `price` is declared as `number` and the file holds a text, the build is green ([#36](https://github.com/EggProject/easter-proven-ts/issues/36)). A function in it is `CP200`, because `require` of Node.js [runs a file with an unknown extension as JavaScript](https://nodejs.org/api/modules.html#file-modules). A value with a condition type is `CP200` too, because the plugin would believe a condition that nothing checks, and so is a value whose type TypeScript does not find. Declare only plain data in such a file, each value with its type: `number` in place of a condition type, and test the value where it is used. An import of `shop.data.js` names JavaScript, also when `shop.data.d.ts` stands beside a file `shop.data`: it is `CP200`, and the repair is to write that module in TypeScript.

The files that [typed-css-modules](https://github.com/Quramy/typed-css-modules), [typed-scss-modules](https://github.com/skovy/typed-scss-modules), [happy-css-modules](https://github.com/mizdra/happy-css-modules), [css-typed](https://github.com/connorjs/css-typed) and [css-modules-kit](https://github.com/mizdra/css-modules-kit) write for a stylesheet pass. Some of them have errors that TypeScript hides under `// @ts-nocheck` or `skipLibCheck`; in the values of such a file they stay hidden, in its types they are reported. One form is not supported and is `CP200`: a class that the file takes from the declaration of another stylesheet, with `typeof import("./other.css")` or `await import("./other.css")`, as happy-css-modules and css-modules-kit write it for `@import` and for `@value ... from`. css-modules-kit writes a form that passes when it is set to [named exports](https://github.com/mizdra/css-modules-kit/tree/main/examples/2-named-exports).

Tests: [JavaScript with a declaration file](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-declared-javascript/expect.json), [another kind of file](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-declared-data/expect.json), [JavaScript that TypeScript does not read](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-unread-javascript/expect.json), [folders, links, enums and stylesheets](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/declarations_test.go), [imports without a value, JSX and helpers](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/imports_test.go), [`references`](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/references_test.go).

## Bad input at run time

The emitted JavaScript checks every parameter on entry, so a caller in plain JavaScript is stopped as well. The error is a `RangeError` whose `name` is `ContractViolation`:

```text
contract PositiveOrZeroNumber (Number.isFinite(value) && value >= 0) violated at itemCount parameter cart.items[1].price (src/main.ts:38): got -1
```

A `catch` that answers every `RangeError` with "bad input" also hides these violations. Compare `error.name`, or throw another kind of `Error` from your own functions.

Not every type is checked at run time. Types of the DOM, of the standard library and of packages, such as `Request` or `URLSearchParams`, are not; read plain strings from them and test those, as [the route handler of the Next.js example](https://github.com/EggProject/easter-proven-ts/blob/main/examples/nextjs/app/api/total/route.ts) does.

Sources: [parsePrice](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/parse-price/src/main.ts), [parseInt](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/parse-int.ts), [Infinity through a filter](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/array-operations-wrong/src/main.ts), [JSON with a test after the cast](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-objects/src/json-parse.ts), [promises](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/async-proven/src/main.ts) with [their runtime calls](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/async-proven/expect.json), [the runtime message](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/runtime-structural/expect.json), [the emitted error](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/checks.go), [the types that are checked](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/shapes.go).
