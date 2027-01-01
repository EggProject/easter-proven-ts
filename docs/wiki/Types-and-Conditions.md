Which type to write on a parameter, a field, a variable or a return value, so that its condition is proven.

## The condition types

`@easter-proven-ts/types` exports ten types with a condition:

| Type                    | Base     | Condition                                                             | Does not promise                           |
| ----------------------- | -------- | --------------------------------------------------------------------- | ------------------------------------------ |
| `PositiveInteger`       | `number` | `Number.isInteger(value) && value > 0 && value <= 9007199254740991`   | that the next integer has the type too     |
| `PositiveOrZeroInteger` | `number` | `Number.isInteger(value) && value >= 0 && value <= 9007199254740991`  | that the next integer has the type too     |
| `NegativeInteger`       | `number` | `Number.isInteger(value) && value < 0 && value >= -9007199254740991`  | that the previous integer has the type too |
| `NegativeOrZeroInteger` | `number` | `Number.isInteger(value) && value <= 0 && value >= -9007199254740991` | that the previous integer has the type too |
| `PositiveNumber`        | `number` | `Number.isFinite(value) && value > 0`                                 | an integer                                 |
| `PositiveOrZeroNumber`  | `number` | `Number.isFinite(value) && value >= 0`                                | an integer                                 |
| `NegativeNumber`        | `number` | `Number.isFinite(value) && value < 0`                                 | an integer                                 |
| `NegativeOrZeroNumber`  | `number` | `Number.isFinite(value) && value <= 0`                                | an integer                                 |
| `NonEmptyString`        | `string` | `value.length > 0`                                                    | a visible character: `" "` is allowed      |
| `Percent`               | `number` | `value >= 0 && value <= 100`                                          | an integer                                 |

`0` and `-0` belong to `Percent` and to the four types with `OrZero` in their name, and to none of the other number types: `-0 === 0` in JavaScript. `NaN`, `Infinity` and `-Infinity` belong to none of the number types.

A value of a narrower type can be used where a wider one is declared: a `PositiveInteger` is a `PositiveOrZeroInteger`, a `PositiveNumber` and a `PositiveOrZeroNumber`. The other direction is `CP100` without a test of the value ([assignments.ts](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/number-types-wrong/src/assignments.ts)).

The messages of the plugin call a type with a condition a contract. A bare `number`, `string` or `boolean` has no condition beyond its `typeof`.

## Write them

```ts
import type {
  NonEmptyString,
  Percent,
  PositiveInteger,
  PositiveOrZeroNumber,
} from "@easter-proven-ts/types";

type Price = PositiveOrZeroNumber;

interface Product {
  readonly name: NonEmptyString;
  readonly price: Price;
  readonly stock: PositiveInteger;
  readonly discount?: Percent;
}

export function priceOf(product: Product): Price {
  const discount = product.discount;
  if (discount === undefined) {
    return product.price;
  }
  return product.price * (1 - discount / 100);
}
```

- **Every function has explicit types** for its parameters and its return value, inline callbacks too. A missing one is `CP001` or `CP002`.
- **An alias keeps the condition:** `Price` is proven like `PositiveOrZeroNumber`.
- **Prefer `readonly` fields and `readonly` arrays.** Such a type also accepts an object that somebody else holds under a name that can write it, so the value of a readonly field ends where other code can have written it: at an `await`, and at a call when the called code is not visible or a place of the project writes a field with that name. The condition of its type stays known. It keeps the exact value of an object that the function made itself and gave to nobody. Before any other such call read the field into a `const`, or pass only the field. A mutable field is read again after the next call or write and then has at most the condition of its type, and not even that when the call gets the object under a type without the condition, as `console.log(product)` does.
- **Write an optional field and an optional parameter with `?`,** or the parameter as `Type | undefined`: [both forms of the parameter](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/optional-parameter.ts) are proven. An `if` or a `switch` that asks with `=== undefined`, `== null` or `typeof price === "number"` [shows that the value is there](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/testdata/tested-optional-values.txt); in front of `? :`, only `=== undefined` does. A union with `null` is not analysed. A wrong value added to an array of such a type gets no error ([#35](https://github.com/EggProject/easter-proven-ts/issues/35)).
- **Give a helper the condition as its return type.** A caller knows the declared return type of a function, not its body. The one exception is a helper whose result can leave an integer type, see [Calculate with an integer](#calculate-with-an-integer).

TypeScript itself sees `number` or `string`. An editor and `tsc` show no error for a broken condition; only the plugin reports it.

## Calculate with an integer

The positive integer types end at 9007199254740991, which is `Number.MAX_SAFE_INTEGER` (2^53 - 1), the negative ones at -9007199254740991. Beyond these limits a `number` cannot hold every integer: `9007199254740992 + 1` is `9007199254740992`. So a sum, a difference or a product of integers can leave the integer type of its operands:

```ts
export function addOne(quantity: PositiveInteger): PositiveInteger {
  return quantity + 1;
}
```

```text
[CP100] Contract violated: return value of addOne can break PositiveInteger (Number.isInteger(value) && value > 0 && value <= 9007199254740991).
  at:              src/cart.ts:4
  hypotheses:      quantity: PositiveInteger (Number.isInteger(value) && value > 0 && value <= 9007199254740991)
  counterexample:  quantity = 9007199254740991 => returns 9007199254740992
```

The helper cannot promise the type without a test. A helper that does not know the limit keeps the conditions of its parameters and returns `number`. Every caller that needs the condition tests the result where the limit is known, and throws an `Error` when the test fails. The limit comes from the task of the program, here 100 items:

```ts
export function addOne(quantity: PositiveInteger): number {
  return quantity + 1;
}

export function addToCart(quantity: PositiveInteger): PositiveInteger {
  const next = addOne(quantity);
  if (!Number.isInteger(next) || next <= 0 || next > 100) {
    throw new RangeError("at most 100 items can be ordered");
  }
  return next;
}
```

`addToCart` tests everything `PositiveInteger` promises, because the return type of `addOne` is `number` and a caller knows no more than that. When the program has no limit of its own, test [`!Number.isSafeInteger(next)`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/number-is-safe-integer.ts), or compare with the literal `9007199254740991`, for a negative type with `-9007199254740991`. The prover has no value for [`Number.MAX_SAFE_INTEGER`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/number-max-safe-integer.ts), so a comparison with it ends as `CP200`.

A helper that knows the limit, or that tests with `Number.isSafeInteger` because the program has none, can make the same tests itself and declare the integer type.

The length of a `string` is a `PositiveOrZeroInteger`. `text.length + 1` is no `PositiveInteger`: ECMAScript allows a text of the length 9007199254740991 ([The String Type](https://tc39.es/ecma262/multipage/ecmascript-data-types-and-values.html#sec-ecmascript-language-types-string-type)), and the counterexample is that length. [`Math.min(text.length, 1000) + 1`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/string-length.ts) passes, and so does `text.length + 1` as `PositiveNumber`.

A result that cannot leave the type needs a test only when the solver does not decide it, or where [the plugin is wrong](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#correct-programs-that-fail). The larger `PositiveOrZeroInteger` minus the smaller one, `left > right ? left - right : right - left`, [is proven to be a `PositiveOrZeroInteger`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/integer-difference.ts). Where the solver does not decide a result, store it in a `const` and test it, as `distanceTested` in that file does.

```mermaid
flowchart TD
  A["A helper calculates with integers"] --> B{"Can the result leave the integer type?"}
  B -- no --> C["The helper declares the integer type"]
  B -- yes --> D{"Does the helper know the limit, or is it the literal 9007199254740991?"}
  D -- yes --> E["The helper tests Number.isInteger, the sign and the limit, throws when a test fails, and declares the integer type"]
  D -- no --> F["The helper returns number"]
  F --> G["A caller that needs the type tests Number.isInteger, the sign and the limit, and throws when a test fails"]
```

## Where a condition is not supported

These places are `CP200` when a condition type, or an object type of the project with one, is written in them: `Promise<Type>` anywhere but the declared return type of a function, [`Iterable<Type>`, `Generator<Type>` and `WeakRef<Type>`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/generic-standard-type.ts), [an index signature](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/index-signature-of-objects.ts), a call signature and a function type that a conditional type gives (`Type extends string ? () => PositiveOrZeroNumber : never`). A type predicate (`value is PositiveOrZeroNumber`) and an assertion signature (`asserts value is PositiveOrZeroNumber`) are [proven from the body of the function](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/assertion-function.ts) when they name a number, a text or a boolean with a condition and the function does not assign the parameter. With an object type of the project they are `CP200`.

The condition is found through a type that has to be computed: [a generic type of the project](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/generic-type.ts) (`Box<Item>`), [a mapped type](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/mapping-modifiers.ts), [a conditional type](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/conditional-type.ts), [`Readonly<Item>`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/utility-type.ts), [`Item["price"]`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/indexed-access-type.ts), [`typeof lowestPrice`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/typeof-type.ts) and [the type `this`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/this-type.ts).

Two things of a generic type are not followed:

- **The result of a method that returns its type parameter.** For `box: Box<PositiveNumber>`, `box.value` has the condition and `box.get()` does not. Store the result in a `const` and test it: `const value = box.get(); if (!Number.isFinite(value) || value <= 0) { throw new RangeError("value"); } return value;`.
- **A generic class with a `#` field of its type parameter, or with a field without an annotation that gets such a value.** With a condition as its type argument it is `CP200`. Write `private value: Value` in place of `#value: Value`, and `list: Value[] = make<Value>()` in place of `list = make<Value>()`.

`typeof sample` has [the conditions of what `sample` is made of](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/typeof-inferred.ts), also when `sample` has no annotation, as in `const sample = makeItem();`.

A field of a class without an annotation has [the conditions of its initial value](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/inferred-class-field.ts): with `item = makeItem()`, where `makeItem(): Item`, a write to `shop.item.price` is proven against `Item`. Write the annotation when a list or a condition in the initial value joins two types that differ only in a condition: TypeScript keeps one of them, so what is read from the field is `CP200`. A `get` of a class counts as [a field of its type](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/class-getter-in-a-type.ts): `{ price: -1 }` is no `Shop` when `Shop` has `get price(): PositiveNumber`.

For an object of a generic type, the plugin has to know what its type parameters stand for. It follows an annotation, a `const`, a loop, a pattern, a call and `await` ([followed](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/followed-object.ts)). A `let` without an annotation that gets another value has the type of the latest one, and so has what comes out of it (`box.inner`, `boxes[0]`): in `let box = first; box = second; box.set(-1);` the argument has to meet [the condition of the second box](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/reassigned-object.ts). Where a loop or a branch decides which box it is, the argument has to meet the conditions of both.

`value as PositiveOrZeroNumber` and `satisfies` prove nothing and change nothing. The value under them is proven only [where it is returned or passed as a type with a condition, or stored in a variable, a field or an element with such a declared type](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-types/src/type-assertion.ts): `const price = amount as PositiveOrZeroNumber` gives no error for a plain `number`, `const price: PositiveOrZeroNumber = amount` does. An assertion that the types show to be false, such as `item as unknown as number` or `text as unknown as Item`, is `CP200` itself: see [Reading an error](https://github.com/EggProject/easter-proven-ts/wiki/Reading-an-Error#the-reason-names-a-value).

## A condition the library does not have

Application code cannot declare a condition of its own: the internal helper `Contract` of the library, or a copy of it, is `CP020` where its name is used, also in a declaration file of the project. Take the nearest type of the library and test the rest where the value is used:

```ts
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function isAdult(age: PositiveOrZeroNumber): boolean {
  if (age > 150) {
    throw new RangeError("age above 150");
  }
  return age >= 18;
}
```

Sources: [the types](https://github.com/EggProject/easter-proven-ts/blob/main/packages/types/index.d.ts), the values at the limits of the eight positive and negative number types, [allowed](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/number-types-proven/src/edges.ts) and [refused](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/number-types-wrong/src/edges.ts), [the wrong calculation](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/number-types-wrong/src/cart.ts) and [the correct one](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/number-types-proven/src/cart.ts), [the example](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/product.ts) and [its runtime calls](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/expect.json), [the types that cannot be checked](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/analyze.go), [readonly and mutable fields](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/structures_test.go).
