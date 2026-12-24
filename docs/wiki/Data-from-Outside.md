How a value from a form, a request, JSON, a service or a package gets a condition that is proven.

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

Of an installed package the plugin reads the declaration files, not the JavaScript ([#47](https://github.com/EggProject/easter-proven-ts/issues/47)). A TypeScript source in `node_modules` that the project imports is analysed like the code of the project. The declared return type of a package function is what the plugin knows about the result: a bare `number` needs a guard like the ones above. If the package declares `PositiveOrZeroNumber`, the plugin believes it, also when the package is wrong, unless its package is in [`exclude`](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#exclude).

A declaration file of the project itself is not believed, because nothing compares it with the JavaScript it describes. The import of a value from it is `CP200`:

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
  A["An import finds a declaration file"] --> B{"Is the file in exclude, of the library, or written from a referenced project?"}
  B -->|yes| P["The import passes"]
  B -->|no| C{"Is its real path outside every node_modules, or is it named by its path?"}
  C -->|no| P
  C -->|yes| D{"Is the import gone at run time?"}
  D -->|yes| P
  D -->|no| E{"Does the file declare only types, or plain data of another kind of file?"}
  E -->|yes| P
  E -->|no| X["CP200: write the module in TypeScript"]
```

**Which declaration files belong to the project.** Those whose real path is under no folder named `node_modules`, and those that a file of the project names by their path, such as `./node_modules/shop/index`. A real folder `node_modules/shop` that is imported as `shop` looks like an installed package, so its declarations are believed, also when somebody wrote it into the project.

**A package of the same workspace** belongs to the project, because npm [links its folder](https://docs.npmjs.com/cli/v11/using-npm/workspaces) into `node_modules`. Its declarations are `CP200` too when TypeScript generated them ([#36](https://github.com/EggProject/easter-proven-ts/issues/36)). Three ways lead out:

- Import its TypeScript source, for example with `"types": "./src/index.ts"` in the `exports` of its `package.json`. The source is analysed like the code of the project.
- List its `tsconfig.json` under `references`. Its declarations are believed, so run `ttsc check` in that project as well.
- Name it in `exclude`. What its functions return is an unknown value.

**These imports pass,** because no JavaScript is loaded: `import type`, the JSDoc tag `@import`, and an import whose every name is a type, such as `import { type Price } from "./types"`. With [`verbatimModuleSyntax`](https://www.typescriptlang.org/tsconfig/verbatimModuleSyntax.html) TypeScript keeps the last form as `import {} from "./types"`, so it is `CP200` there; write `import type`. An import without a name, `import "./lowest"`, stays `CP200`.

**A declaration file for another kind of file,** such as `styles.d.css.ts` for `styles.css` with [`allowArbitraryExtensions`](https://www.typescriptlang.org/tsconfig/allowArbitraryExtensions.html), passes when each of its values is plain data: strings, numbers, booleans, `null`, `undefined`, literals, and objects and arrays of these. A function or a condition type in it is `CP200`, because `require` of Node.js [runs a file with an unknown extension as JavaScript](https://nodejs.org/api/modules.html#file-modules).

Tests: [JavaScript with a declaration file](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-declared-javascript/expect.json), [another kind of file](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-declared-data/expect.json), [folders, links and imports](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/declarations_test.go).

## Bad input at run time

The emitted JavaScript checks every parameter on entry, so a caller in plain JavaScript is stopped as well. The error is a `RangeError` whose `name` is `ContractViolation`:

```text
contract PositiveOrZeroNumber (Number.isFinite(value) && value >= 0) violated at itemCount parameter cart.items[1].price (src/main.ts:38): got -1
```

A `catch` that answers every `RangeError` with "bad input" also hides these violations. Compare `error.name`, or throw another kind of `Error` from your own functions.

Not every type is checked at run time. Types of the DOM, of the standard library and of packages, such as `Request` or `URLSearchParams`, are not; read plain strings from them and test those, as [the route handler of the Next.js example](https://github.com/EggProject/easter-proven-ts/blob/main/examples/nextjs/app/api/total/route.ts) does.

Sources: [parsePrice](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/parse-price/src/main.ts), [parseInt](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/parse-int.ts), [Infinity through a filter](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/array-operations-wrong/src/main.ts), [JSON with a test after the cast](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-objects/src/json-parse.ts), [promises](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/async-proven/src/main.ts) with [their runtime calls](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/async-proven/expect.json), [the runtime message](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/runtime-structural/expect.json), [the emitted error](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/checks.go), [the types that are checked](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/shapes.go).
