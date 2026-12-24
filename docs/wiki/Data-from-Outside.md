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

Of a package the plugin reads the declaration files, not the JavaScript. A TypeScript source in `node_modules` that the project imports is analysed like the code of the project. The declared return type of a package function is what the plugin knows about the result: a bare `number` needs a guard like the ones above. If the package declares `PositiveOrZeroNumber`, the plugin believes it, also when the package is wrong.

JavaScript of the project itself with a declaration file written by hand is `CP200` where a value is imported from it, because nothing compares the two files:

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

Write the module in TypeScript. `import type` passes, because it is gone at run time ([both cases](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-declared-javascript/expect.json)).

## Bad input at run time

The emitted JavaScript checks every parameter on entry, so a caller in plain JavaScript is stopped as well. The error is a `RangeError` whose `name` is `ContractViolation`:

```text
contract PositiveOrZeroNumber (Number.isFinite(value) && value >= 0) violated at itemCount parameter cart.items[1].price (src/main.ts:38): got -1
```

A `catch` that answers every `RangeError` with "bad input" also hides these violations. Compare `error.name`, or throw another kind of `Error` from your own functions.

Not every type is checked at run time. Types of the DOM, of the standard library and of packages, such as `Request` or `URLSearchParams`, are not; read plain strings from them and test those, as [the route handler of the Next.js example](https://github.com/EggProject/easter-proven-ts/blob/main/examples/nextjs/app/api/total/route.ts) does.

Sources: [parsePrice](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/parse-price/src/main.ts), [parseInt](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/parse-int.ts), [Infinity through a filter](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/array-operations-wrong/src/main.ts), [JSON with a test after the cast](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-objects/src/json-parse.ts), [promises](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/async-proven/src/main.ts) with [their runtime calls](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/async-proven/expect.json), [the runtime message](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/runtime-structural/expect.json), [the emitted error](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/checks.go), [the types that are checked](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/shapes.go).
