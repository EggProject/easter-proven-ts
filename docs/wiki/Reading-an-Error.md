What a `CP` code means, which code produces it, and which code passes. Go to the heading of the code in your build output.

| Code            | Meaning                                                               |
| --------------- | --------------------------------------------------------------------- |
| [CP001](#cp001) | a parameter has no type                                               |
| [CP002](#cp002) | a function has no return type                                         |
| [CP020](#cp020) | a condition is declared outside the library                           |
| [CP100](#cp100) | a value breaks its condition, and the message shows the input         |
| [CP200](#cp200) | not proven: the code can be right or wrong                            |
| [CP201](#cp201) | a warning: not proven that an awaited `Promise` settles               |
| [CP300](#cp300) | a condition inside the library is invalid                             |
| [CP401](#cp401) | a value is used after it was given away                               |
| [CP402](#cp402) | a value the function does not hold alone is given away                |
| [CP403](#cp403) | an object or array gets a second holder                               |
| [CP900](#cp900) | the configuration, a file of the project or the installation is wrong |

## Read the output

```mermaid
flowchart TD
  A["[CPnnn] at file:line"] --> B{"Which code?"}
  B -->|"CP001, CP002, CP020"| C["Change the declaration"]
  B -->|CP100| D["Put the values of the counterexample into the function and find the first wrong result"]
  B -->|CP200| E["Read the line reason and find it in the table or the headings of CP200"]
  B -->|CP201| N["A warning, which leaves the exit code at 0: change nothing for it"]
  B -->|"CP401, CP402, CP403"| F["Find who else holds the object"]
  B -->|CP300| L["Correct the condition in the library"]
  B -->|CP900| G["Repair what the message names: the configuration, the source or the installation"]
  D --> H["Change the code"]
  E --> H
  F --> H
  C --> I["Run npx ttsc check"]
  H --> I
  L --> I
  G --> I
  I --> J{"Exit code 0?"}
  J -->|yes| K["Done"]
  J -->|"no, an idea is left"| A
  J -->|"no, no idea is left"| M["Leave the build red and report"]
```

- An error starts with `file:line:column - error TS100: [CP100]`. The number after `TS` is the number of the `CP` code. A warning has the word `warning` in place of `error`; [CP201](#cp201) is the only one of the plugin. `CP900` has a file and a line only when one import or one file is the reason.
- The part that breaks is named by its path: `return value.items[].quantity of addItem` is the field `quantity` of any element, `argument prices[1] of count in countNegative` is the second listed element.
- `hypotheses` lists what the plugin knows about the inputs. A fact you expect and do not find there is the fact to add, as a type or as a guard.
- After `CP001` or `CP002` is repaired, new `CP100` and `CP200` errors can appear: a function is proven only when its types are complete.
- The same code gives the same answer on every run, unless z3 stopped without an answer. When a message has the reason [`the solver failed`](#the-reason-is-the-solver-failed), run the check again before you repair any other message. A `CP200` about a loop can have this cause without such a message ([#223](https://github.com/EggProject/easter-proven-ts/issues/223)). Renaming a variable changes nothing either, except when its name is the other spelling in [the program also writes this name as ...](#the-reason-is-the-program-also-writes-this-name-as-).
- No idea left: leave the build red. Report the code, the `file:line` and what you tried.

Each example leaves out its `import type` line.

## CP001

A parameter has no type. Inline callbacks count too.

```ts
export const doubled: number[] = [1, 2].map((element): number => element * 2);
```

```text
[CP001] Parameter element of (anonymous function) needs an explicit type annotation.
```

Correct:

```ts
export const doubled: number[] = [1, 2].map((element: number): number => element * 2);
```

**Never** write `any`: a value of type `any` is not analysed, and the next proof that needs it is `CP200`.

Source: [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/parameter-type.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/parameter-type.ts), [the effect of any](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/any-type.ts), [rule](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/rules.go).

## CP002

A function, method, getter or arrow function has no return type.

```ts
export function half(amount: PositiveOrZeroNumber) {
  return amount / 2;
}
```

```text
[CP002] half needs an explicit return type annotation.
```

Correct:

```ts
export function half(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return amount / 2;
}
```

**Never** write `number` where the value has a condition: the callers of the function then know nothing about its result beyond `typeof`. A result that can leave an integer type is no such value, see [Calculate with an integer](https://github.com/EggProject/easter-proven-ts/wiki/Types-and-Conditions#calculate-with-an-integer).

Source: [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/return-type.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/return-type.ts), [rule](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/rules.go).

## CP020

The project declares a condition of its own with the internal helper `Contract` of the library or with a copy of it. This holds for its declaration files too, such as a changed copy of the library.

```ts
type Age = Contract<number, "value >= 0 && value <= 150">;
```

```text
[CP020] Contract types can only be declared in @easter-proven-ts/types. Use one of its contracts (PositiveInteger, PositiveOrZeroInteger, NegativeInteger, NegativeOrZeroInteger, PositiveNumber, PositiveOrZeroNumber, NegativeNumber, NegativeOrZeroNumber, NonEmptyString, Percent) or add a new contract to the library.
```

Correct: take the nearest type of the library and test the rest.

```ts
export function isAdult(age: PositiveOrZeroNumber): boolean {
  if (age > 150) {
    throw new RangeError("age above 150");
  }
  return age >= 18;
}
```

**Never** declare a type named `Contract` in the project: the plugin reads no condition from it, and each use of `type Contract<Base, Condition> = Base` by a name, also an imported or a renamed one, and through the type `import("...")`, is `CP020`.

Source: [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/own-condition.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/own-condition.ts), [in declaration files](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/foundations_test.go), [how a condition type is found](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/contracts.go).

## CP100

z3 found inputs that make a value break its condition. The values in `counterexample` satisfy every type in the signature, so a caller may pass them. Repair the function for exactly these values, and keep the result right for all others.

When the message names a function `of the package`, and `at` a file in `node_modules`, the JavaScript of an installed package breaks the type that the package declares. Do not edit that file: [The JavaScript of a package](https://github.com/EggProject/easter-proven-ts/wiki/Data-from-Outside#the-javascript-of-a-package) has the steps.

Numbers are IEEE 754 binary64, as in JavaScript. Rounding, `NaN` and `Infinity` in the result of an arithmetic expression are real, also when the formula is right on paper.

If the values cannot occur, or the same field has two values in `counterexample`, look for [the known false errors](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#correct-programs-that-fail) before you change the code.

**Never** remove the condition from the type, never cast the value (`as PositiveOrZeroNumber` changes nothing, see below), and never return a default such as `0` for input that is an error: throw an `Error` there. Only the first of these has an exception: a helper whose result can leave an integer type may return `number`, and its callers test the result, see [Calculate with an integer](https://github.com/EggProject/easter-proven-ts/wiki/Types-and-Conditions#calculate-with-an-integer).

### A result can be negative

```ts
export function refund(
  paid: PositiveOrZeroNumber,
  fee: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  return (paid - fee) as PositiveOrZeroNumber;
}
```

```text
[CP100] Contract violated: return value of refund can break PositiveOrZeroNumber (Number.isFinite(value) && value >= 0).
  at:              src/cast.ts:7
  hypotheses:      paid: PositiveOrZeroNumber (Number.isFinite(value) && value >= 0); fee: PositiveOrZeroNumber (Number.isFinite(value) && value >= 0)
  counterexample:  paid = 0, fee = 22647.95542553156 => returns -22647.95542553156
```

Correct:

```ts
export function refund(
  paid: PositiveOrZeroNumber,
  fee: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  return paid > fee ? paid - fee : 0;
}
```

Source: [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/cast.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/cast.ts).

### A sum or a product can be Infinity

```ts
export function add(left: PositiveOrZeroNumber, right: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return left + right;
}
```

```text
counterexample:  left = 9.423618562442592e+292, right = 1.797693134862315e+308 => returns Infinity
```

Correct:

```ts
export function add(left: PositiveOrZeroNumber, right: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const sum = left + right;
  if (sum === Infinity) {
    throw new RangeError("sum too large");
  }
  return sum;
}
```

A product of two `PositiveOrZeroNumber` values needs the same guard.

Source: [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/overflow.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/overflow.ts), [the product](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/parse-price/src/main.ts).

### A result can leave an integer type

A sum, a difference or a product of integers can pass 9007199254740991 or -9007199254740991, for example `quantity = 9007199254740991 => returns 9007199254740992`. [Calculate with an integer](https://github.com/EggProject/easter-proven-ts/wiki/Types-and-Conditions#calculate-with-an-integer) has the repair.

### A guard lets NaN through

Every comparison with `NaN` is false, so `amount < 0` does not catch it.

```ts
export function checkedAmount(amount: number): PositiveOrZeroNumber {
  if (amount < 0) {
    throw new RangeError("invalid amount");
  }
  return amount;
}
```

```text
counterexample:  amount = NaN => returns NaN
```

Correct:

```ts
export function checkedAmount(amount: number): PositiveOrZeroNumber {
  if (!Number.isFinite(amount) || amount < 0) {
    throw new RangeError("invalid amount");
  }
  return amount;
}
```

Source: [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/missing-nan.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/missing-nan.ts).

### An element can be missing

```ts
export function firstPrice(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  return prices[0];
}
```

```text
counterexample:  prices.length = 0 => returns undefined
```

Correct:

```ts
export function firstPrice(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  if (prices.length === 0) {
    throw new RangeError("no prices");
  }
  return prices[0];
}
```

An index in a variable must be proven to be an integer from 0 to below the length. The index of `for (let index = 0; index < values.length; index++)` is.

Source: [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/first-element.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/first-element.ts), [the loop](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loops-proven/src/main.ts).

### A total in a loop can be Infinity

```ts
export function totalOf(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let total = 0;
  for (const price of prices) {
    total = total + price;
  }
  return total;
}
```

```text
counterexample:  after 2 iterations of the for...of loop at src/running-total.ts:5: prices.length = 2, element of prices in iteration 1 = 7.767178431799788e+307, total after iteration 1 = 7.767178431799788e+307, element of prices in iteration 2 = 1.1662164523425632e+308, total after iteration 2 = Infinity => returns Infinity
```

Correct: test the next value before it becomes the total.

```ts
export function totalOf(prices: readonly PositiveOrZeroNumber[]): PositiveOrZeroNumber {
  let total = 0;
  for (const price of prices) {
    const next = total + price;
    if (next === Infinity) {
      throw new RangeError("total too large");
    }
    total = next;
  }
  return total;
}
```

Source: [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/running-total.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/running-total.ts).

### A called function can break an object

`lower` takes `{ price: number }`, so it may store any number. After the call the caller knows only that type:

```ts
type Item = { price: PositiveOrZeroNumber };

function lower(target: { price: number }): void {
  target.price = target.price - 1;
}

export function loweredPrice(item: Item): PositiveOrZeroNumber {
  lower(item);
  return item.price;
}
```

```text
[CP100] Contract violated: return value of loweredPrice can break PositiveOrZeroNumber (Number.isFinite(value) && value >= 0).
  at:              src/called-function.ts:11
  hypotheses:      (none)
  counterexample:  item.price after lower(...) = -4.029876833639909e-276 => returns -4.029876833639909e-276
```

A second `CP100` on the same line names `parameter item.price of loweredPrice when it returns`: the caller of `loweredPrice` gets the broken object too.

Correct: give the parameter of the called function the type with the condition. Its own writes are proven then, so `lower` needs a test.

```ts
type Item = { price: PositiveOrZeroNumber };

function lower(target: Item): void {
  target.price = target.price > 1 ? target.price - 1 : 0;
}

export function loweredPrice(item: Item): PositiveOrZeroNumber {
  lower(item);
  return item.price;
}
```

Source: [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/called-function.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/called-function.ts).

### A loop or a recursion never ends

With the values in `counterexample` the code comes back to a state that it had before, so it goes on for ever. For a loop the line ends with `=> the loop never ends`, and `every value` stands there when no input ends it.

```ts
export function countDown(count: number): number {
  return count === 0 ? 0 : countDown(count - 1);
}
```

```text
[CP100] Endless recursion: countDown -> countDown calls itself again with the same arguments.
  at:              src/endless-recursion.ts:2
  function:        countDown
  counterexample:  count = NaN
  suggestion:      let an argument fall in every call and stop below a limit; work that is endless on purpose is written with runForever of @easter-proven-ts/types
```

`NaN - 1` is `NaN`, so the test for `0` never holds. It does not hold for `-1` or `0.5` either. Correct, with a type that has none of these values:

```ts
export function countDown(count: PositiveOrZeroInteger): number {
  return count === 0 ? 0 : countDown(count - 1);
}
```

A test with `count <= 0` alone leaves the error: `NaN <= 0` is `false`.

A loop gets this error when its step can be `0`, as in [this loop over pages](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/page-count.ts). With the type [`PositiveInteger`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/page-count.ts) for the step it passes.

Source: [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/endless-recursion.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/endless-recursion.ts), [the proof that every function ends](https://github.com/EggProject/easter-proven-ts/blob/main/docs/termination.md).

## CP200

The plugin could not decide. The code can be right or wrong, and the build fails in both cases. The line `reason` names what is missing. A full message:

```text
[CP200] Contract not proven for return value of parcelPrice.
  at:          src/helper.ts:8
  function:    parcelPrice
  obligation:  return value
  condition:   PositiveOrZeroNumber (Number.isFinite(value) && value >= 0)
  hypotheses:  weight: PositiveOrZeroNumber (Number.isFinite(value) && value >= 0)
  reason:      the proof depends on values the prover does not analyse: shippingCost(weight) (its declared type has no contract)
  candidate:   weight = 0 => returns NaN
  suggestion:  guard the value before using it, for example with a comparison that throws or falls back
```

`candidate` is no counterexample: it can rest on a value the plugin does not know. Do not repair for the values of `candidate`; make the named value known.

**Never** cast the value, and never change the type to `number`, except in [a helper whose result can leave an integer type](https://github.com/EggProject/easter-proven-ts/wiki/Types-and-Conditions#calculate-with-an-integer). No option gives the solver more work or time.

### The reason names a value

`the proof depends on values the prover does not analyse:` is followed by a list. Find the entry of your message:

| The list contains                                                           | Fails                                                                                                       | Passes                                                                                                                                                                                                                                                            | Source                                                                                                                                                                                                                                                                                     |
| --------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| a call of your own function, `its declared type has no contract`            | the helper returns `number`, or its own type parameter                                                      | the helper returns `PositiveOrZeroNumber`, [see below](#a-helper-returns-a-bare-number); for a type parameter, store the result in a `const` and test it                                                                                                          | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/helper.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/helper.ts)                                                                |
| the same for a built-in or a package function                               | `return Math.cbrt(value);`                                                                                  | store it in a `const`, test it, return the `const`                                                                                                                                                                                                                | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/math-roots-and-powers.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/built-in.ts)                              |
| `Number.MAX_SAFE_INTEGER`                                                   | `count > Number.MAX_SAFE_INTEGER`                                                                           | [`!Number.isSafeInteger(count)`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/number-is-safe-integer.ts), or the literal: `count > 9007199254740991`, for a negative type `count < -9007199254740991` | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/number-max-safe-integer.ts), [correct for each integer type](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/number-types-proven/src/guards.ts) |
| `Number(...)`, `Number.parseInt(...)`                                       | `return Number.parseInt(text, 10);`                                                                         | store it in a `const`, test it, return the `const`                                                                                                                                                                                                                | [both](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/parse-int.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/parse-price/src/main.ts)                                                  |
| `JSON.parse(...)`, a value of type `any`                                    | `JSON.parse(text) as Item`                                                                                  | read each field, [see below](#a-value-comes-from-json)                                                                                                                                                                                                            | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/json.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/json.ts)                                                                    |
| `from excluded package`                                                     | `return scale(value);`                                                                                      | store the result in a `const`, test it, return the `const`                                                                                                                                                                                                        | [both](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/exclusions_test.go)                                                                                                                                                                             |
| `declared outside this function`                                            | a `let` of the module whose type has no condition, or a `const` that is read before its declaration has run | [a type with the condition](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-writes/src/module-variable-write.ts), or the same `const` of the module with the number or the text itself, above the function                       | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/outer-variable.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/outer-variable.ts)                                                |
| the same for a parameter of type `unknown`                                  | `typeof raw !== "number"` and then `return raw;`                                                            | `const price = Number(raw);`, or `String(raw)`; test `typeof raw` and the `const`                                                                                                                                                                                 | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/unknown-parameter.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/unknown-parameter.ts)                                          |
| `index not proven in bounds`                                                | `return prices[sku];` on a `Record<string, number>`                                                         | store it in a `const`, test it, return the `const`                                                                                                                                                                                                                | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/record-key.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/record-key.ts)                                                        |
| `a value the prover does not analyse`, for a value from `prices.get(sku)`   | a test of `prices.get(sku)`                                                                                 | `const price = Number(prices.get(sku));`, then test `price`                                                                                                                                                                                                       | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/map-get.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/map-get.ts)                                                              |
| `return value[]`, for an array method whose callback has a second parameter | `(price: PositiveOrZeroNumber, index: number)`                                                              | a `for` loop that pushes the elements                                                                                                                                                                                                                             | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/index-callback.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/index-callback.ts)                                                |
| `truthiness of`                                                             | `if (text)`                                                                                                 | `if (text.length > 0)`                                                                                                                                                                                                                                            | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/truthiness.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/truthiness.ts)                                                        |
| `??`                                                                        | `discount ?? 0`                                                                                             | `discount === undefined ? 0 : discount`                                                                                                                                                                                                                           | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/nullish.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/nullish.ts)                                                              |
| `\| null value the prover does not analyse`                                 | `PositiveOrZeroNumber \| null`                                                                              | `PositiveOrZeroNumber \| undefined`                                                                                                                                                                                                                               | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/null-union.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/null-union.ts)                                                        |
| `? :` between an array and a new one                                        | `return takeFirst ? first : [1];`                                                                           | `if (takeFirst) { return first; }` and then `return [1];`                                                                                                                                                                                                         | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/chosen-list.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/chosen-list.ts)                                                      |
| a call of a built-in, such as `Math.sin(angle)`, listed more than once      | the call written again after its test                                                                       | store it in a `const`, test the `const`, return the `const`                                                                                                                                                                                                       | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/repeated-call.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/repeated-call.ts)                                                  |
| `assigned in a loop with break, continue or a label`                        | a variable set before `break`                                                                               | `return` from the loop, [see below](#a-loop-has-a-break)                                                                                                                                                                                                          | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/loop.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/loop.ts)                                                                    |
| `assigned in a loop or another statement`                                   | a variable set in the cases of a `switch`                                                                   | `return` in each case                                                                                                                                                                                                                                             | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/switch-assignment.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/switch-assignment.ts)                                          |
| `assigned in a nested function`                                             | a `let` that an inner function writes                                                                       | a loop or `reduce` in the function itself                                                                                                                                                                                                                         | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/propagation-lost/src/main.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loops-proven/src/main.ts)                                                               |
| `values.every(isValid)`, a callback given by its name                       | `values.every(isValid)`                                                                                     | the arrow function written in the call, as one expression                                                                                                                                                                                                         | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/array-operations-unproven/src/main.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/array-operations-proven/src/main.ts)                                           |
| `its position after the array changed is not modelled`                      | a proof that needs the order of a sorted array                                                              | none; the length and the conditions of the elements are known                                                                                                                                                                                                     | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/folds-unproven/src/main.ts)                                                                                                                                                                              |
| `a reference whose type has no contract`                                    | `const plain: { price: number } = item;` and then a write                                                   | `const same: MutableItem = item;`, a type that keeps the condition                                                                                                                                                                                                | [both](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/aliasing/src/main.ts)                                                                                                                                                                                       |

For a construct that is not in this table, look it up in the list of its topic; [docs/coverage.md](https://github.com/EggProject/easter-proven-ts/blob/main/docs/coverage.md) leads to the lists, which hold every construct probed so far. Storing the result in a `const` and testing that `const` proves a value of the type `number` or `string`. It does not work for `any`, for `unknown` and for the result of `Map.get`; the table has their repairs. For an array element, a test that `undefined` fails is needed: [`price === undefined`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/array-element.ts) or [`Number.isFinite(price)`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/element-tested-as-number.ts).

### A function does not fit its type

The list contains `a function type that does not keep the conditions of ...`, or the reason is `... does not keep the conditions of the function type of its place`. A function is given to a type that promises more about its result, or that passes less than its parameter asks for:

```ts
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export const callback: () => PositiveOrZeroNumber = (): number => -1;

export function returned(): () => PositiveOrZeroNumber {
  const lowest = (): number => -1;
  return lowest;
}
```

The text in front of it names the part: `the result of` or `the parameter price of`. TypeScript reports nothing here, because [the library types are aliases](https://github.com/EggProject/easter-proven-ts/wiki/Types-and-Conditions#the-condition-types) of `number` and `string`.

Write the types of the place into the function: `(): PositiveOrZeroNumber => 1`. When the function needs the stronger parameter, write it into the type of the place, and the callers are proven against it. The same holds for a method that overrides another one, for a class that implements an interface, for a method with overloads and its body, and for an object from `JSON.parse` that gets a type with a method: build that object in the code instead.

A callback of an array method is compared with the elements of that array, not with their declared type alone: `[1, 2].forEach((price: PositiveOrZeroNumber): void => { ... })` passes.

Source: [results](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-calls/src/function-type-of-result.ts), [parameters](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-calls/src/function-type-of-parameter.ts), [overriding](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-classes-and-async/src/overriding-method-result.ts), [`any`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-calls/src/function-type-from-any.ts).

### The function that makes an element does not give a JSX.Element

The list contains `what ... gives (the function that makes the element, whose type does not say that it gives ...)`. TypeScript takes [the type of an element from `JSX.Element`](https://www.typescriptlang.org/docs/handbook/jsx.html#the-jsx-result-type), and the value from the function that `jsxFactory`, a comment `@jsx` or the module in `jsxImportSource` names. Here the two differ, or the function gives `any`.

Write the same type into both: the return type of the function and `JSX.Element` of its namespace. Source: [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-jsx-and-packages/src/jsx-element-maker.tsx), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/jsx-element-maker/src/element.tsx).

### A helper returns a bare number

```ts
function shippingCost(weight: PositiveOrZeroNumber): number {
  return weight > 10 ? 20 : 5;
}

export function parcelPrice(weight: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return shippingCost(weight);
}
```

Correct: the helper declares the condition, and the plugin proves it there.

```ts
function shippingCost(weight: PositiveOrZeroNumber): PositiveOrZeroNumber {
  return weight > 10 ? 20 : 5;
}
```

A helper that returns `number` because its result can leave an integer type stays as it is: store its result in a `const`, test it and return the `const`, see [Calculate with an integer](https://github.com/EggProject/easter-proven-ts/wiki/Types-and-Conditions#calculate-with-an-integer).

### A value comes from JSON

A cast after `JSON.parse` checks nothing, and a test of the cast value itself does not help. A field that you read from it into a `const` can be tested when the cast gives the field the type `number` or `string`; with `unknown` the test proves nothing.

```ts
type Item = { readonly name: NonEmptyString; readonly price: PositiveOrZeroNumber };

export function readItem(text: string): Item {
  const data = JSON.parse(text) as { readonly name: string; readonly price: number };
  const name = data.name;
  const price = data.price;
  if (typeof name !== "string" || name.length === 0) {
    throw new RangeError("invalid name");
  }
  if (!Number.isFinite(price) || price < 0) {
    throw new RangeError("invalid price");
  }
  return { name, price };
}
```

`Number.isFinite` rejects the text `"2"` as well. The test with `typeof` is for the user of the program, not for the proof: without it a name that is no text ends in a `ContractViolation` at run time.

Source: [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/json.ts), [failing for the cast value](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-objects/src/json-parse.ts), [failing for `unknown`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/json-unknown-field.ts).

### A loop has a break

```ts
export function firstAbove(
  prices: readonly PositiveOrZeroNumber[],
  limit: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  let found = 0;
  for (const price of prices) {
    if (price > limit) {
      found = price;
      break;
    }
  }
  return found;
}
```

Correct:

```ts
export function firstAbove(
  prices: readonly PositiveOrZeroNumber[],
  limit: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  for (const price of prices) {
    if (price > limit) {
      return price;
    }
  }
  return 0;
}
```

### The reason is `no loop invariant proves it`

The plugin looks for a fact that holds before the loop and after every iteration. It tries only the conditions of the library, each part of such a condition (`(part of PositiveInteger)` in the message), that a variable is defined, the condition of the loop and booleans; you cannot write one yourself. A relation between two numbers of the loop, such as `up` equals `down`, is not found.

Keep each number the loop changes inside a condition of the library after every iteration, as in [the total above](#a-total-in-a-loop-can-be-infinity), or store the result after the loop in a `const` and test it.

Source: [loops that are not proven](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loops-unproven/src/main.ts), [a result tested after the loop](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/paired-counts.ts), [loops that are proven](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loops-proven/src/main.ts), [the search](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/invariants.go).

### The end of a loop or a recursion is not proven

The plugin proves that every loop, every recursion and every reading of a list, a `Set`, a `Map`, a generator or another iterable ends. The first line of the message names the place, such as `end of the for loop in takeOrders` or `End not proven for the recursion levelOf -> levelOf`. Find its `reason`:

| `reason`                                                                                                                                         | A form that passes                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| ------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `every round waits for something outside the loop, and nothing shows that it comes: the input can be endless`                                    | a limit for the rounds and an `Error` behind the loop, or `runForever` for work that is meant to go on: [Work without an end](https://github.com/EggProject/easter-proven-ts/wiki/Work-Without-an-End)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `no number and no text of the loop is proven to rise or to fall in every round`                                                                  | a number that each round moves to a fixed limit. [This loop](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/price-steps.ts) adds `0.1` until the price equals the limit, and the sum can miss it: `0.1 + 0.1 + 0.1` is `0.30000000000000004`. [A counter of whole steps](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/price-steps.ts) passes                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `no variable of the loop changes in a way that brings its end closer: it only waits until something else changes`                                | a limit for the rounds. In a loop without an `await` no other code runs, so nothing else changes                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `... can add an element to ... during the traversal, and every added element is read too`                                                        | [a loop over an index with a limit](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/growing-set.ts) in place of [the loop over the `Set` that it fills](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/growing-set.ts), or a copy such as `[...names]` when the added elements do not have to be read. A function that you get as a parameter brings no message: the emitted code [stops the loop after 1,000,000 added elements](https://github.com/EggProject/easter-proven-ts/wiki/How-the-Proof-Works#the-checks-at-run-time). The plugin reads the code of a function, a method or a constructor of the project that the call can only stand for, and it knows which functions of the library add nothing ([these calls pass](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/termination-loop-calls-correct/src/library-calls.ts), [these do not](https://github.com/EggProject/easter-proven-ts/tree/main/tests/fixtures/termination-loop-calls-wrong/src)). A loop that reads one list and adds to another needs none, unless the program can make both one list |
| `other code runs at each await of the traversal, and it can add an element to ...`                                                               | a copy, made in front of the loop: `for (const name of [...names])`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                |
| `... can get elements while the loop runs, from its body or from other code that holds the list`                                                 | a copy made in front of the loop. When the body itself adds, [a limit for the index](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/growing-set.ts)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| `... can get longer while the loop runs`                                                                                                         | the length in a `const` in front of the loop: `const end = text.length;`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `... can put something into the list that the loop walks`, `... can put an element that the loop has visited back into the list that it walks`   | only parts of the element that the round took go into the list, or the walk asks a `Set` in front of every step whether it has been there                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `the generator ... starts itself again, so its elements may never come to an end`, `... starts itself again here before it has given an element` | a parameter that falls and stops the recursion, or a `yield` in front of the call and a reader that leaves                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `the function of flatMap can give elements without an end`                                                                                       | a callback that returns a list, such as `[price, price]`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| `an object of another program can stand behind the type of ...` with `the emitted code cannot count`                                             | a copy in a statement of its own, `const own = [...values];`, and the loop or the call reads `own`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `the program can replace an operation of the built-in lists at ...`                                                                              | the write that the message names goes away: no assignment to a member of `Array.prototype`, `Set.prototype` or `Map.prototype`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `the prover does not run the code around the loop, so nothing is known about its rounds`                                                         | the loop in a function of its own                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| `... is not in the list of the fields whose write ends`                                                                                          | none: leave the build red and report the field                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `no parameter that is a number or a list is proven to fall, or to rise to a limit, over every chain of these calls`                              | a value whose parts nothing changes, when the message has a line `structure`, or a parameter with the number of calls that are left: both below                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| `the loop walks along the parts of a value, but ...`                                                                                             | the same as for the line `structure`, below                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| `the code that gives its elements is not known, so it may never say that it is done`                                                             | a list: `readonly string[]` in place of `Iterable<string>`, or a counter in the loop that rises in every round up to a limit                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| `the generator ... may never end: nothing proves that its loop at ... ends`                                                                      | a counter in the loop that rises in every round up to a limit, compared with `>=`, or with `===` when the limit is a constant and the counter moves in a statement of its own, or `.take(10)`. A limit in a parameter needs a type without `Infinity`, such as `PositiveInteger`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |

```ts
interface Category {
  readonly name: string;
  parent: Category | undefined;
}

export function moveUp(category: Category): void {
  category.parent = category.parent?.parent;
}

export function levelOf(category: Category): number {
  return category.parent === undefined ? 0 : levelOf(category.parent) + 1;
}
```

```text
[CP200] End not proven for the recursion levelOf -> levelOf.
  at:          src/category-level.ts:11
  function:    levelOf
  reason:      no parameter that is a number or a list is proven to fall, or to rise to a limit, over every chain of these calls
  structure:   the calls walk along the parts of a value, but category.parent at src/category-level.ts:7 writes a part of an object that was already made
  suggestion:  let a parameter fall in every call and stop below a limit, for example count - 1 with count: PositiveOrZeroInteger; work that is endless on purpose is written with runForever of @easter-proven-ts/types
```

The row of parents ends only when no category stands below itself. The plugin proves this from the places that make the objects, and one place that writes `parent` of a finished category can close a circle. The line `structure` names it. A walk over the parts of a value is proven to end when nothing in the program changes these parts, so make a new object in place of the write. This passes:

```ts
interface Category {
  readonly name: string;
  readonly parent: Category | undefined;
}

export function levelOf(category: Category): number {
  return category.parent === undefined ? 0 : levelOf(category.parent) + 1;
}

export function levelOfBread(): number {
  const food: Category = { name: "food", parent: undefined };
  return levelOf({ name: "bread", parent: food });
}
```

`readonly` alone proves nothing: what counts is that no place of the program writes the field, also through another type.

When the line `structure` ends with `can put something into a list that a caller can also give as a part of the walked value`, the recursion fills a list on its way, as in `found.push(tree)`, and a caller can write `walk(tree, tree.children)`. Let the function make its own list and give it back:

```ts
interface Tree {
  readonly children: readonly Tree[];
}

export function partsOf(tree: Tree): readonly Tree[] {
  const found: Tree[] = [];
  for (const child of tree.children) {
    found.push(child);
    found.push(...partsOf(child));
  }
  return found;
}
```

When the line ends with `can be reached by another program, which can put a value into it that closes a cycle`, an exported variable leads to a list or a field that can be written. Give the variable and the fields of the type `readonly`, such as `readonly children: readonly Tree[]`. When it ends with `can write any field of an object`, the place that it names changes an object by a name that is not known, such as `Object.defineProperty(box, name, ...)`: write the fields by their names. `can put something into a list that is a part of an object` names a place that adds to a list of the value after the object was made; make the list first.

Where the parts have to change, hand down the number of calls that are left:

```ts
export function levelOf(category: Category, limit: PositiveOrZeroInteger): number {
  if (category.parent === undefined) {
    return 0;
  }
  if (limit === 0) {
    throw new RangeError("The categories go on above the limit.");
  }
  return levelOf(category.parent, limit - 1) + 1;
}
```

The message can also stand at the caller of such a function: `Contract not proven for argument tree of countNodes`, with the condition `the value has no cycle over children`. The function is right then, and the reason names what can close a circle in the value of this caller: a list that gets an element after an object has it, a `JSON.parse` with a second argument, `this` that is given away in a constructor, or a value that comes from a place the plugin does not follow. Make every object with all of its parts at once, from parts that are complete. [Which values are proven](https://github.com/EggProject/easter-proven-ts/blob/main/docs/termination.md#a-walk-along-the-parts-of-a-value).

When the reason is `... is not in the list of the functions that end` or `no analysis of the package shows that ... ends`, the call leads to a function of the platform or of a package whose code the plugin does not read ([#47](https://github.com/EggProject/easter-proven-ts/issues/47)). No other form of the same call passes: leave the build red and report the function.

Source: failing [service](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/endless-service.ts), [recursion](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/category-level.ts) and [`Set`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/growing-set.ts), correct [service](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/endless-service.ts), [recursion](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/category-level.ts), [recursion over the parts](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/category-parents.ts), [recursion with a list of its own](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/tree-parts.ts), [callers that close a circle](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/termination-cycles-wrong/src/callers.ts), [recursions that fill a list of a caller](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/termination-cycles-wrong/src/lists-of-a-caller.ts) and [list](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/growing-set.ts), [the loops](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/termination.go), [the recursion](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/recursion.go), [the iterables](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/traversal.go), [the method](https://github.com/EggProject/easter-proven-ts/blob/main/docs/termination.md).

### A round of `runForever` waits for nothing

```ts
export async function closeWhenAsked(
  isAsked: () => boolean,
  close: () => Promise<void>,
): Promise<never> {
  return await runForever(async (): Promise<void> => {
    if (isAsked()) {
      await close();
    }
  });
}
```

```text
[CP200] Wait not proven: a round of runForever in closeWhenAsked may let no other code run.
  at:          src/silent-round.ts:7
  function:    closeWhenAsked
  reason:      a path through the round ends without an await that can wait for something from outside, so between two rounds no timer and no request gets its turn
  suggestion:  await something from outside on every path of the round, such as the next request or a timer
```

`runForever` adds no pause. While `isAsked` answers `false`, one round follows the other, no timer and no request gets its turn, and nothing can ever change the answer. Correct, with a timer in each round:

```ts
export async function closeWhenAsked(
  isAsked: () => boolean,
  close: () => Promise<void>,
): Promise<never> {
  return await runForever(async (): Promise<void> => {
    if (isAsked()) {
      await close();
    }
    await new Promise<void>((resolve: () => void): void => {
      setTimeout(resolve, 1000);
    });
  });
}
```

The other reasons:

| `reason`                                                                                                                                    | A form that passes                                                                                                                                                                                                |
| ------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `... waits only for the microtasks that are left`                                                                                           | an `await` of something from outside. `Promise.resolve()`, `undefined` and a `Promise` that was made in front of the rounds, also one in a parameter, let nothing else run. Ask for a new `Promise` in each round |
| `the round has no await`                                                                                                                    | the same                                                                                                                                                                                                          |
| `the round is not written in the call, so it is not known what it waits for`                                                                | `runForever(async (): Promise<void> => { ... })`, with the round between the parentheses                                                                                                                          |
| `runForever is used as a value here, so the rounds that it gets are not known`                                                              | a call of `runForever` at this place, and not its name as an argument or in a variable                                                                                                                            |
| `the called value has the type of runForever, but no import of @easter-proven-ts/types gives it its name here, so another function can run` | the function from the import of the library                                                                                                                                                                       |
| `the round waits here for another runForever, which never ends, so there is no second round`                                                | one `runForever` for each piece of work, beside each other: `Promise.all([runForever(...), runForever(...)])`                                                                                                     |

Source: [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/silent-round.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/silent-round.ts), [every form of a round](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/termination-run-forever-rules/src/silent-rounds.ts), [the rule](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/foreverrules.go), [Work without an end](https://github.com/EggProject/easter-proven-ts/wiki/Work-Without-an-End).

### The reason is `the prover does not know the type of ...`

A value is stored in an object, and nothing written says which type this object has. TypeScript infers `Box<number>` for the field `box`, and drops from it whether `number` was a condition type. The plugin looks for the condition in the code that makes the value, and does not find it behind a `WeakRef`:

```ts
export class Shelf {
  box = new WeakRef(pricedBox()).deref()!;
}

export function raise(shelf: Shelf): void {
  shelf.box.value = 2;
}
```

```text
[CP200] Contract not proven for value assigned to shelf.box.value in raise.
  at:          src/unknown-object.ts:16
  function:    raise
  obligation:  value assigned to shelf.box.value
  condition:   the type of shelf.box.value
  hypotheses:  (none)
  reason:      the proof depends on values the prover does not analyse: value assigned to shelf.box.value (the prover does not know the type of shelf.box.value; write the type of the variable that holds the object)
  suggestion:  guard the value before using it, for example with a comparison that throws or falls back
```

Correct: write the type at the field or the variable that holds the object, with the condition when the object has one, and store a value that the plugin can follow there. What `deref()` returns stays `CP200` as a `Box<PositiveOrZeroNumber>`:

```ts
export class Shelf {
  box: Box<PositiveOrZeroNumber> = pricedBox();
}
```

Source: [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/unknown-object.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/unknown-object.ts).

### The reason is `z3 answered unknown`

The solver did not decide the query within its fixed limit. Give a partial result a name and a guard, or move it into a function with a condition as its return type. See [Speed](https://github.com/EggProject/easter-proven-ts/wiki/Speed).

Source: [the suggestion in the message](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/report.go).

### The reason is `unsupported construct`

The reason goes on with the construct. `a declaration file of the project describes JavaScript the prover does not read` means that an import in this file runs JavaScript, or can run it because a compiler may keep the import, and that only a declaration file says what this JavaScript does. Write the module in TypeScript, or use `import type` or `export type` when only its types are needed. When the declaration file belongs to a file that is no JavaScript, such as a stylesheet, declare only values of plain data in it, each with its type, and let the import name [this file itself](https://github.com/EggProject/easter-proven-ts/wiki/Data-from-Outside#a-declaration-file-of-the-project). When the suggestion says `remove`, the file it names is one that the import can load in place of the data: remove it, or the setting that leads to it. When it says `import this file by its own name`, write the name that the suggestion shows. When the message stands at JSX or at the first statement of the file and names a module the file does not import, TypeScript adds that import itself: for the runtime of JSX, install the package that `jsxImportSource` names or write its runtime in TypeScript; for `tslib`, install `tslib` or remove `importHelpers`, because a TypeScript source in its place is [`CP900`](#cp900). `for a key after a spread TypeScript calls createElement of this module, whose code the prover does not read` means a JSX element such as `<p {...more} key="a">`: write the `key` before the spread. [Data from outside](https://github.com/EggProject/easter-proven-ts/wiki/Data-from-Outside#a-declaration-file-of-the-project) says which declaration files belong to the project and which imports pass.

`the plugin does not know this form` and `the ownership rules pass by this name` mean that the plugin met an expression no rule of it covers, so it cannot say that the code around it is right. Write the same with other forms, and report the message: no program is known that gets it, and [a test goes through every form the compiler has](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/forms_internal_test.go).

In every other case a condition type is written inside a type the plugin cannot check, for example a `Promise` that is not the return type of a function, another generic type of the standard library such as `Iterable<PositiveOrZeroNumber>`, an index signature, a call signature, or a type predicate such as `value is Item` that speaks of `this` or of an object, or whose function assigns the parameter. Write an object type, an array or a union with `undefined`. Replace such a type guard by the comparison itself or by a function that returns the tested value. `value is PositiveOrZeroNumber` and `asserts value is PositiveOrZeroNumber` are [proven from the body](https://github.com/EggProject/easter-proven-ts/wiki/Types-and-Conditions#where-a-condition-is-not-supported). When the message names an object type of an installed package, such as `Item` from `import type { Item } from "shop"`, write this type out in your own code, see [Data from outside](https://github.com/EggProject/easter-proven-ts/wiki/Data-from-Outside#a-package). When it names a generic class or a `#` field of one, see [its repair](https://github.com/EggProject/easter-proven-ts/wiki/Types-and-Conditions#where-a-condition-is-not-supported). In place of a condition in a template literal type or in `Uppercase<NonEmptyString>`, take `string` and test the value where it is used.

Source: [JavaScript with a declaration file](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-declared-javascript/expect.json), [a key after a spread](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-key-after-spread/expect.json), [a type guard about `this`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/this-type-predicate.ts), [an index signature](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/index-signature.ts), [a tested value that is returned](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/parse-price/src/main.ts).

### The condition is `the JavaScript of the package ... gives what its types declare`

A function of an installed package gives a number, a text or a boolean, and its JavaScript neither proves nor refutes the declared type. `reason` says what the proof does not follow. Store the result in a `const` of the type `unknown` and test it: [An undecided result](https://github.com/EggProject/easter-proven-ts/wiki/Data-from-Outside#an-undecided-result) has the message, the steps and the code that passes.

### The reason is `the byte ... is not valid UTF-8`

The file is saved in another encoding than UTF-8, for example Latin-1, or a UTF-8 file holds bytes of another encoding or a lone surrogate (half of a surrogate pair without the other half) as raw bytes (`ED A0 80` to `ED BF BF`). The plugin would prove another text than the one that runs, because Node.js reads U+FFFD in place of the byte. Each file has one error, at the first such byte that counts: in a file of the project every such byte counts, also one in a comment; in a declaration file, and in JavaScript of an installed package, only one in a string literal. A TypeScript source under `node_modules` is a file of the project, unless [`exclude`](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#exclude) names its package. JavaScript under `node_modules` is a file of the project when a file of the project names it by its path, such as `./node_modules/shop/index.js`, or when its real path is outside every folder of that name, unless [`exclude`](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#exclude) names its package. In the file of this message the first such byte is the last letter of the word `café` in a comment, which Latin-1 saves as the byte `E9`. The message always names `module top level`, also for a byte in a function:

```text
[CP200] Contract not proven for source text in module top level.
  at:          src/comment.ts:5
  function:    module top level
  obligation:  source text
  condition:   valid UTF-8
  hypotheses:  (none)
  reason:      the byte 0xe9 is not valid UTF-8: the prover would read another text than the program that runs, where it becomes U+FFFD
  suggestion:  save the file as UTF-8, and write a lone surrogate (half of a surrogate pair) as its escape, such as \ud800
```

A repair is right when the program has the text that is meant and every character of the file is the right one where it stands. The bytes alone do not show this text: `E8` is `è` in Latin-1 and `č` in Windows-1250, and `ED B3 BF` is a lone surrogate or, in Windows-1251, `нії`. When the code does not show which text is meant, or none of the repairs below fits, leave the build red and report the file and the byte. The repairs:

- **Bytes of another encoding in a UTF-8 file,** whose other characters above U+007F are the right ones. Replace only these bytes by the UTF-8 form of the character they stand for, such as `C3 A9` for `E9` when it is an `é`, or `F0 9F 98 80` (😀) for `ED A0 BD ED B8 80`, its two halves as raw bytes.
- **A whole file in another encoding.** Convert the file from that encoding to UTF-8. Some of its bytes can be valid UTF-8 by accident: in Windows-1251 `Рі` is `D0 B3`, which is `г` in UTF-8.
- **A lone surrogate,** only when the code shows that one is meant, for example in a test of broken text. Replace only its three bytes, here `ED A0 80`:
  - In a comment, a string literal or a template without a tag, write `\ud800`. In a string literal or a template, delete a backslash directly before the bytes, unless it is the second one of a `\\`.
  - In JSX text and in a quoted JSX attribute, write `&#xD800;`.
  - In `String.raw`, write `${"\ud800"}` and move the backslashes directly before the bytes into this string, each as `\\`: `C:\` and the bytes become `C:${"\\\ud800"}`.
  - Elsewhere, such as in a regular expression or a template with another tag, leave the build red.

**Never** open the file as UTF-8 and save it, also not to change another place in it: U+FFFD then stands in place of every such byte, the error is gone and the text is lost. An edit tool that reads and writes text as UTF-8 does this without a message. Make the repair with a tool that works on bytes.

The TypeScript source of a workspace package outside `node_modules` is a file of the project, also when `exclude` names the package. When a package you cannot change has such a byte in a string literal, leave the build red and report it to the author of the package. Do not add the package to [`exclude`](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#exclude): that hides the error.

Source: [the files](https://github.com/EggProject/easter-proven-ts/tree/main/tests/fixtures/invalid-utf-8), in which a marker such as `{{E9}}` names the bytes the test writes, [the check](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/sourcefiles.go).

### The reason is `the program also writes this name as ...`

A line continuation (a backslash and a line break) stands in a field name between the two halves of a surrogate pair, the two code units of a character above U+FFFF such as an emoji, and the program also writes this name in another spelling. TypeScript takes the two spellings for two names, and JavaScript has one:

```ts
interface Named {
  readonly "\uD83D\
\uDE00": PositiveOrZeroNumber;
  readonly "\u{1F600}": number;
}
```

The error stands at every place with the split name that the plugin compares (see below), and the message prints that name as its two halves, here `\ud83d\ude00`:

```text
[CP200] Contract not proven for field name \ud83d\ude00 in module top level.
  at:          src/field-name-in-two-spellings.ts:4
  function:    module top level
  obligation:  field name \ud83d\ude00
  condition:   one spelling for each name
  hypotheses:  (none)
  reason:      the program also writes this name as 😀: TypeScript takes the two spellings for two names, and JavaScript has one, 😀
  suggestion:  write the name without a line break between the two halves of a character
```

Write the character itself or its escape, here `\u{1F600}`, at each of these places, and also at every other place where the split name stands: the plugin does not report it there. Examples of such places are a constant key, a type argument, the key of a mapped type (`{ [Key in "<split name>"]: number }`), a type alias (`type Name = "<split name>"`) and the literal type of a parameter (`key: "<split name>"`). When an object type or an object literal then has the name twice, as here, TypeScript reports it: decide which of the two types the field has, and keep one. When the code does not show which type is right, leave the build red and report both types. Correct, when that is `PositiveOrZeroNumber`:

```ts
interface Named {
  readonly "\u{1F600}": PositiveOrZeroNumber;
}
```

**Never** rename one of the two fields only to end the error: the program then reads another field than before.

The other spelling can also be the name of a variable, a parameter, a function or another declaration. [A correct program](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/field-name-spellings/src/variable.ts) with the variable `𝒴` and a split field name `𝒴` gets this error too. The repair is the same.

The plugin compares every name and every string literal, because the type of a key can take the name of a field from each of them, as in `Record<"\u{1F600}", PositiveOrZeroNumber>`. When the split text is no name of a field but the initial value of a variable, declare the variable as `string`: such a text is [not compared](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/split-surrogates.ts).

When the split name stands in a package you cannot change, leave the build red and report it to the author of the package. Do not add the package to [`exclude`](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#exclude): that hides the error. The TypeScript source of a workspace package outside `node_modules` is a file of the project and keeps the error.

Source: [the forms of a name](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/field-name-in-two-spellings.ts), [a package](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/packagetexts_test.go), [one spelling](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/field-name.ts), [the check](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/fieldnames.go).

### The reason is `the checks at run time read the built-in objects from globalThis, and the file gives this name another value`

A module declares or imports something with the name `globalThis` outside of its functions and blocks. The checks the plugin writes into the module read `Array`, `Map` and the other built-in objects from `globalThis`, so this value would take their place. Give it another name, here `settings`:

```ts
export const settings = { currency: "EUR" };
```

Source: [the check](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/globalobject.go), [a program with the error](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-modules/src/own-global-object.ts), [the repair](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/global-object.ts).

### The reason is `the solver failed`

The z3 binary did not run, or it stopped without an answer. Run the check again; when the message stays, reinstall the plugin with its optional dependencies.

Source: [the message](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/report.go).

## CP201

A warning at every `await`, `for await` and `await using`, except the call of `runForever` of the library, which goes on for ever on purpose. A round of `runForever` that is not `async` has no `await`, so the warning stands at the `Promise` that the round gives. An async generator awaits by itself too: at a `yield` and a `return` of a value that can be a `Promise`, and at every `yield*`. The program goes on behind such a place only when a `Promise` settles, and the plugin does not prove that one settles. The build does not fail: with this warning alone the exit code is 0 and the JavaScript is written. The value that arrives is proven as everywhere else.

```ts
const current = await lookupPrice(price);
```

```text
[CP201] Not proven that discounted goes on after this await.
  at:        src/main.ts:14
  function:  discounted
  reason:    the proof that the program goes on stops at this await, because it is not proven that the awaited Promise settles; the build does not fail for this
  awaited:   lookupPrice(price)
```

The first line names the place: `await`, `yield`, `yield*`, `return` or `round`. A `yield` or a `return` of an object has the warning also when its type is no `Promise`, because a type can leave out the method `then` of an object. It has none for a number, a text and every other value that is no object, for an array or an object without `then` that is written there, and for what an `await` gives.

When a program waits for ever, look at the `Promise` that `awaited` names.

**Never** remove an `await` to silence it: the code behind it then runs before the work is done.

Source: [every form with its message](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/termination-await-warnings/expect.json), [the program](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/termination-await-warnings/src/main.ts), [the rule](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/settling.go).

## CP300

`Contract <name> in @easter-proven-ts/types has an invalid condition: <error>`. A condition of the library uses something that its grammar does not have. The grammar has number literals, `true`, `false`, `value`, `value.length`, `+ - * /`, comparisons, `&& || !`, parentheses, `Number.isInteger(...)` and `Number.isFinite(...)`.

Only somebody who changes the library together with its digests in the plugin sees this code. An application with a changed library gets [CP900](#cp900) at the import, or at line 1 of `node_modules/@easter-proven-ts/types/index.d.ts` when only another file of the library is changed: install the library again; **never** edit it in `node_modules`.

Source: [the message](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/analyze.go), [the grammar](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/predicate/predicate.go), [what it rejects](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/predicate/predicate_test.go).

## CP401

A variable is used after its value was given away: the function stored it, or passed it to a function that stores it or uses it after an `await`. The message names the line where it was given away, and for a called function whose body is visible also the line that stores or uses it.

```ts
type Item = { price: PositiveOrZeroNumber };
type Cart = { items: Item[] };

function addItem(cart: Cart, item: Item): Cart {
  cart.items.push(item);
  return cart;
}

export function priceAfterAdding(cart: Cart, price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const item: Item = { price };
  addItem(cart, item);
  return item.price;
}
```

```text
[CP401] item is used after it was moved into parameter item of addItem at src/used-after-move.ts:13, which stores it at src/used-after-move.ts:7.
  at:          src/used-after-move.ts:14
  function:    priceAfterAdding
  suggestion:  read what you need before the move, or pass a new object with the same fields
```

Correct: read what you need before the call. The types and `addItem` stay as they are.

```ts
export function priceAfterAdding(cart: Cart, price: PositiveOrZeroNumber): PositiveOrZeroNumber {
  const item: Item = { price };
  const added = item.price;
  addItem(cart, item);
  return added;
}
```

| The end of the first line                                                                                                            | Repair                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | Source                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| ------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `which stores it at`                                                                                                                 | read before the call; if the called function only reads the object, make the type of its parameter `readonly` all the way down                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/used-after-move.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/used-after-move.ts); with `setTimeout` [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/runs-later.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/runs-later.ts) |
| `which uses it after its await at`                                                                                                   | write the `await` around the call, `const count = await report(names, pause);`, before you use the object again; an `await` of a variable that holds the promise does not count                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/after-await.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/after-await.ts)                                                                                                                                                                                                                                                                |
| `which can store it, because its body is not visible`                                                                                | find the function, or the type of a function, whose parameter lets such an object be changed or kept without its condition: first the type of the called function itself, then the functions, the function types and the methods of interfaces of the project. Give that parameter, and the place that keeps the object, the same conditions. When the call returns a promise, write the `await` around the call. When a `Set`, a `Map` or an array has every member of the interface, such as `add`, give the interface a further required member that they lack. A callback whose parameter is an intersection type can get this message without such a cause ([#207](https://github.com/EggProject/easter-proven-ts/issues/207)): write an interface that extends both types, `interface Product extends Named, Priced {}`, and use it for the parameter and for the value. Another function of the project that passes its own parameter to the method of an interface, whatever the name of that method is, can be the cause too ([#207](https://github.com/EggProject/easter-proven-ts/issues/207)): when it does not wait for the call, `void desk.put(tag)`, write the `await` there or return the call, `return desk.put(tag);`, and when the interface it uses fits a `Set`, a `Map` or an array, give that interface the further member. When the cause stands in a package, or you do not find it, read before the call | [the test](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/effects_test.go)                                                                                                                                                                                                                                                                                                                                                                                      |
| `which is not proven to let it go: the analysis cannot follow it at`                                                                 | give the value a type at that line in place of `any`, for example with a type parameter                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/lost-sight.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/lost-sight.ts)                                                                                                                                                                                                                                                                  |
| no `which`: `was moved into ... at`, where `...` is the place that stores the value, also with `in an earlier iteration of the loop` | read before the value is stored, or store a new object with the same fields; replace a loop by index that stores each element with a `for...of` loop                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/index-loop.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/index-loop.ts)                                                                                                                                                                                                                                                                  |

If the value is needed after the call, follow [the order of repairs](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time#the-order-of-repairs).

## CP402

A value the function does not hold alone is given away: a variable of the module, or a variable that another function has captured, goes to a function that stores it.

```ts
const sharedNames: string[] = ["Ada"];

function printLater(names: string[]): void {
  setTimeout((): void => {
    console.log(names.length);
  }, 1000);
}

export function printSharedNames(): void {
  printLater(sharedNames);
}
```

```text
[CP402] sharedNames cannot be moved into parameter names of printLater, which stores it at src/shared-given-away.ts:4: sharedNames is declared outside this function.
  at:          src/shared-given-away.ts:10
  function:    printSharedNames
  suggestion:  pass a new object with the same fields
```

Correct: pass a copy. Where the called function only reads the object, a parameter type that is `readonly` all the way down removes the error too, and here both are done:

```ts
function printLater(names: readonly string[]): void {
  setTimeout((): void => {
    console.log(names.length);
  }, 1000);
}

export function printSharedNames(): void {
  printLater([...sharedNames]);
}
```

Source: [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/shared-given-away.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/shared-given-away.ts), [each form](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-errors/src/main.ts), [a JSX attribute](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-inferred/src/attributes.tsx).

## CP403

A mutable object or array gets a second holder. Types without a condition count too, for example `string[]`. The first line of the message says how:

| The message says                                   | Repair                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | Source                                                                                                                                                                                                                                                                                     |
| -------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `is returned`                                      | return a copy, see below                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/returned-borrow.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/returned-borrow.ts)                                              |
| `is stored in`                                     | store a new object with the same fields: `cart.items.push({ price: sample.price });`                                                                                                                                                                                                                                                                                                                                                                                                                                                                            | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/stored-borrow.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/stored-borrow.ts)                                                  |
| `is used after it was captured`                    | read what you need into a `const` before the function that captures it                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/used-after-capture.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/used-after-capture.ts)                                        |
| `are passed to ... together`                       | pass the whole object once and make the change there; if the called function is a method that only reads, make its parameters `readonly`; when the message ends with `readonly does not bind the function that is called`, that does not help: when `Promise.all` starts the two calls, `await` the first one before you make the second; when one call gets the value twice, pass a copy the second time, for an array of objects a copy with new objects, but never `{ ...value }` of an object with methods, because the copy loses the methods of its class | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/passed-together.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/passed-together.ts)                                              |
| `is changed or given away while ... still uses it` | `await` the call that was started first, then make the second one; in a loop, write the `await` around the first call; when that call returns no promise, or a function with a visible body calls one that is not visible, make the change before the call, or pass a new object with the same fields, `look({ price: item.price })`                                                                                                                                                                                                                            | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-holders-wrong/src/started-then-given.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-holders-correct/src/started-together.ts)                 |
| `holds one object twice`                           | put a new object into one of the two parts, `{ draft: { price: item.price }, product: item }`, or give both parts the same type                                                                                                                                                                                                                                                                                                                                                                                                                                 | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-holders-wrong/src/one-object-in-two-parts.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-holders-correct/src/two-objects-in-two-parts.ts)    |
| `changes the object that went into`                | a function whose body is not visible, `shelf.put(item)`, can still hold the object: change it through a type with the same conditions, or change a new object, `const draft: { stock: number } = { stock: item.stock };`                                                                                                                                                                                                                                                                                                                                        | [failing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-holders-wrong/src/change-after-the-call.ts), [correct](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-function-values-correct/src/change-after-the-call.ts) |

```ts
const sharedNames: string[] = ["Ada"];

export function allNames(): string[] {
  return sharedNames;
}
```

```text
[CP403] sharedNames is returned: sharedNames is declared outside this function.
  at:          src/returned-borrow.ts:4
  function:    allNames
  suggestion:  return a new object with the same fields
```

Correct: return a new array.

```ts
const sharedNames: string[] = ["Ada"];

export function allNames(): string[] {
  return [...sharedNames];
}
```

A new object around a mutable object is no copy: `{ items: [sample] }` still holds `sample`. With types that are `readonly` all the way down the same function builds:

```ts
type Item = { readonly name: NonEmptyString; readonly price: PositiveOrZeroNumber };
type Cart = { readonly items: readonly Item[] };

export function addItem(cart: Cart, item: Item): Cart {
  return { items: [...cart.items, item] };
}
```

[One owner at a time](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time) has the rules and the order in which to try the repairs.

Source: [each form](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-errors/src/main.ts), [correct with readonly](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/shared-cart.ts).

## CP900

The plugin entry in `tsconfig.json` is wrong, the configuration names no source to prove, the configuration or a file of the project takes away something the proofs rely on, or the installation is wrong. The message has a file and a line only when one import or one file is the reason.

| Message                                                                                                                           | Repair                                                                                                                                                                                                                                                                                                                                                                                                       |
| --------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `unknown option(s) ...; known options: exclude`                                                                                   | correct the name or remove the option; `rlimit` and `z3Path` do not exist                                                                                                                                                                                                                                                                                                                                    |
| `option "exclude" must be an array of package names`                                                                              | write `"exclude": ["package-name"]`                                                                                                                                                                                                                                                                                                                                                                          |
| `option "exclude" must not contain empty names`                                                                                   | remove the empty name                                                                                                                                                                                                                                                                                                                                                                                        |
| `the TypeScript configuration names no source to prove; ...`                                                                      | with `references`, run each command the message names in the folder of that `tsconfig.json`, and write these commands in your scripts and in the CI in place of the one that failed; without `references`, name the sources in `files` or `include`                                                                                                                                                          |
| `the TypeScript configuration switches off ...`                                                                                   | set `"strict": true` and remove every option the message names                                                                                                                                                                                                                                                                                                                                               |
| `the TypeScript configuration sets "noEmitHelpers": true ...`                                                                     | remove `noEmitHelpers`                                                                                                                                                                                                                                                                                                                                                                                       |
| `"@easter-proven-ts/types" is declared in ..., which is not the library of this plugin ...`, or the same with `"./internal.d.ts"` | install the library from the same release as the plugin; remove the `paths` entry, the `declare module` or the copy the message names; when the import stands in an installed package, name that package in `exclude`, and name the new entry in your report                                                                                                                                                 |
| `the import of ... can load ..., which does not belong to the library of this plugin ...`                                         | the message names the first file, or the name of a module, that the import can load in place of the JavaScript of the library: install the library from the same release as the plugin, and remove the copy, or the entry of `paths` or of the `package.json` that leads there; import the library as `@easter-proven-ts/types`                                                                              |
| `declare module ... adds to the library ...`                                                                                      | remove the `declare module`                                                                                                                                                                                                                                                                                                                                                                                  |
| `... exports ... of the library again, and nobody reads the JavaScript that decides what this name is ...`                        | import the name from `@easter-proven-ts/types`, or use `import type` when only types are needed                                                                                                                                                                                                                                                                                                              |
| `TypeScript does not check the types of this JavaScript file ...`                                                                 | set `"checkJs": true`, or write the file in TypeScript                                                                                                                                                                                                                                                                                                                                                       |
| `... is JavaScript that this import runs, and TypeScript does not read it ...`                                                    | write the file in TypeScript, or set `"allowJs": true` and `"checkJs": true`; in a folder named `node_modules` TypeScript also needs [`maxNodeModuleJsDepth`](https://www.typescriptlang.org/tsconfig/maxNodeModuleJsDepth.html)                                                                                                                                                                             |
| `... is JavaScript that this import runs, and TypeScript reads ... in its place, a file of another package ...`                   | write the package or the file that the message names first in TypeScript, and remove other types of it in a nearer folder, such as `src/node_modules/@types`; `allowJs` does not help, because TypeScript prefers the other types; for a nearer package that should run see [which package can run](https://github.com/EggProject/easter-proven-ts/wiki/Data-from-Outside#a-declaration-file-of-the-project) |
| `... is a file that a program can run as JavaScript, ...`                                                                         | write it in TypeScript, or let every condition of the entry in `imports` lead to a file with the same extension whose declaration has only plain data                                                                                                                                                                                                                                                        |
| `... is TypeScript outside of the program that this import runs, ...`                                                             | add the file to `include` or `files`                                                                                                                                                                                                                                                                                                                                                                         |
| `... is a place to which this import can lead, and it is not shown what runs there, ...`                                          | let the entry in the `package.json` or in `paths` name one file that exists, with its extension                                                                                                                                                                                                                                                                                                              |
| `... leads this import to a place that programs read in different ways, ...`                                                      | in this `package.json`, write strict JSON and one entry with the whole name of the import; take out a `false` or a `"global"` in the place of a package that the program imports                                                                                                                                                                                                                             |
| `... is JSON to which this import can lead, ...`                                                                                  | write the module in TypeScript, or let every condition lead to JSON with the same keys and values of the same kinds; when TypeScript reads JSON of the project too, let every condition lead to that file, or import it by its path                                                                                                                                                                          |
| `a runner has a module of its own with the name ...`                                                                              | give the package or the file of the project another name, because Node.js, Bun or Electron runs its own module under this one                                                                                                                                                                                                                                                                                |
| `"..." is a path that programs read in different ways, ...`                                                                       | rename the file or the folder, or repair the name in the import or in the `package.json`: [these characters](https://github.com/EggProject/easter-proven-ts/wiki/Data-from-Outside#a-declaration-file-of-the-project) are read alike by every program                                                                                                                                                        |
| `... is a source of the project in place of the package tslib ...`                                                                | install `tslib`, or remove `importHelpers`                                                                                                                                                                                                                                                                                                                                                                   |
| `... is the source of a second copy of a package, and TypeScript reads only ...`                                                  | remove one of the two copies, or set `"deduplicatePackages": false`, with which TypeScript reads both; without either, nobody proves the copy the message names first                                                                                                                                                                                                                                        |
| `... belongs to a copy of @easter-proven-ts/types that is not the library of this plugin, and TypeScript reads only ...`          | remove the copy the message names first, or install the library from the same release as the plugin in its place; when an installed package brings the copy, name that package in `exclude`, and name the new entry in your report                                                                                                                                                                           |
| `z3 solver unavailable: the package ... is not installed`                                                                         | install again with the optional dependencies                                                                                                                                                                                                                                                                                                                                                                 |
| `z3 solver unavailable: no ... binary is pinned for ...`                                                                          | the platform is not supported; run the check on a supported one                                                                                                                                                                                                                                                                                                                                              |
| `z3 solver unavailable: ... cannot be read`                                                                                       | reinstall the package the message names                                                                                                                                                                                                                                                                                                                                                                      |
| `z3 solver unavailable: ... is not the file the plugin was built with`                                                            | reinstall the package the message names                                                                                                                                                                                                                                                                                                                                                                      |

**Never** put another z3 on `PATH` or into the package: the plugin compares the SHA-256 of its own files and runs nothing else. It compares the text of the library in the same way. An unchanged copy with the same file names works, and so does a symbolic link to the library. A changed copy is `CP900` at an import of `@easter-proven-ts/types` that finds it, or in the `index.d.ts` of the copy when only another file of it is changed, and [`CP020`](#cp020) at its conditions when it is a file of the project. The `index.js`, the `index.mjs` and the `package.json` of the library are compared too, at each import that stays in the JavaScript; of the `package.json` only the version can differ.

Source: [the options](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/configuration/configuration.go), [the TypeScript settings and the library](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/foundations.go), [the JavaScript of the library](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/runtimelibrary_test.go), [an entry of `imports` and a `declare module`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-library-javascript/expect.json), [the package with a library of its own](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/declarations_test.go), [JavaScript that TypeScript does not read](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-unread-javascript/expect.json), [only `references`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-only-references/expect.json), [the solver messages](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/solvers/solvers.go), [the test with another z3](https://github.com/EggProject/easter-proven-ts/blob/main/tests/solver.test.mjs).
