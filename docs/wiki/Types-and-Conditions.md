Which type to write on a parameter, a field, a variable or a return value, so that its condition is proven.

## The condition types

`@easter-proven-ts/types` exports ten types with a condition:

| Type                    | Base     | Condition                                                             | Does not promise                           |
| ----------------------- | -------- | --------------------------------------------------------------------- | ------------------------------------------ |
| `PositiveInteger`       | `number` | `Number.isInteger(value) && value > 0 && value <= 9007199254740991`   | that the next integer has the type too     |
| `PositiveOrZeroInteger` | `number` | `Number.isInteger(value) && value >= 0 && value <= 9007199254740991`  | that the next integer has the type too     |
| `NegativeInteger`       | `number` | `Number.isInteger(value) && value < 0 && value >= -9007199254740991`  | that the previous integer has the type too |
| `NegativeOrZeroInteger` | `number` | `Number.isInteger(value) && value <= 0 && value >= -9007199254740991` | that the previous integer has the type too |
| `PositiveNumber`        | `number` | `Number.isFinite(value) && value > 0`                                 | a whole number                             |
| `PositiveOrZeroNumber`  | `number` | `Number.isFinite(value) && value >= 0`                                | a whole number                             |
| `NegativeNumber`        | `number` | `Number.isFinite(value) && value < 0`                                 | a whole number                             |
| `NegativeOrZeroNumber`  | `number` | `Number.isFinite(value) && value <= 0`                                | a whole number                             |
| `NonEmptyString`        | `string` | `value.length > 0`                                                    | a visible character: `" "` is allowed      |
| `Percent`               | `number` | `value >= 0 && value <= 100`                                          | a whole number                             |

`0` and `-0` have the four types with `OrZero` in their name and `Percent`, because `-0 === 0` in JavaScript, and none of the other number types. `NaN`, `Infinity` and `-Infinity` have none of the number types.

A value of a narrower type can be used where a wider one is declared: a `PositiveInteger` is a `PositiveOrZeroInteger`, a `PositiveNumber` and a `PositiveOrZeroNumber`. The other direction is `CP100` without a test of the value ([assignments.ts](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/number-types-wrong/src/assignments.ts)).

The messages of the plugin call such a type a contract. A bare `number`, `string` or `boolean` has no condition beyond its `typeof`.

The library also exports `Owned<Value>`. It is not a condition: it marks a parameter that takes ownership, see [One owner at a time](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time).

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
- **Prefer `readonly` fields and `readonly` arrays.** A readonly field keeps its proven value across calls; a mutable one is read again after the next call or write and then has only the condition of its type.
- **Write an optional field with `?` and an optional parameter as `Type | undefined`.** A parameter with `?` is [`CP200`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/optional-parameter.ts). The union with `null` is not analysed and gives `CP200`.
- **Give a helper the condition as its return type.** A caller knows the declared return type of a function, not its body.

TypeScript itself sees `number` or `string`. An editor and `tsc` show no error for a broken condition; only the plugin reports it.

## Calculate with an integer

An integer type ends at 9007199254740991, which is `Number.MAX_SAFE_INTEGER` (2^53 - 1), and a negative one at its opposite. Above it a `number` cannot hold every integer: `9007199254740992 + 1` is `9007199254740992`. So a sum, a difference or a product of integers does not have an integer type by itself:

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

Return a plain `number` from the calculation, and prove the condition where the limit of the value is known, with a test that throws. The limit comes from the task of the program, here 100 items:

```ts
export function addOne(quantity: number): number {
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

`addToCart` tests everything `PositiveInteger` promises, because the return type of `addOne` is `number` and a caller knows no more than that. When the program has no limit of its own, compare with the literal `9007199254740991`: the prover has no value for `Number.MAX_SAFE_INTEGER` and does not know `Number.isSafeInteger`, so both end as `CP200`.

```mermaid
flowchart TD
  A["A calculation with integers"] --> B["The helper returns number"]
  B --> C{"Does the caller need an integer type?"}
  C -- no --> D["Use the number"]
  C -- yes --> E["Test Number.isInteger, the sign and the largest value, throw when a test fails"]
  E --> F["The value has the integer type"]
```

## Where a condition is not supported

These places are `CP200` when a condition type is written in them, such as `Box<PositiveOrZeroNumber>`: `Promise<Type>` anywhere but the declared return type of a function, an index signature, a call signature, a generic type of the project, a type predicate (`value is PositiveOrZeroNumber`) and an assertion signature (`asserts value is PositiveOrZeroNumber`).

These give no error and no check: an object type with a condition in a generic type (`Box<Item>`), in an index signature or in a `Promise` field, `Readonly<Item>`, and the other forms listed in [What is proven](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#wrong-programs-that-pass).

## A condition the library does not have

Application code cannot declare a condition of its own; that is `CP020`. Take the nearest type of the library and test the rest where the value is used:

```ts
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function isAdult(age: PositiveOrZeroNumber): boolean {
  if (age > 150) {
    throw new RangeError("age above 150");
  }
  return age >= 18;
}
```

Sources: [the types](https://github.com/EggProject/easter-proven-ts/blob/main/packages/types/index.d.ts), [every type with the values at its limits](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/number-types-proven/src/edges.ts), [the wrong](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/number-types-wrong/src/cart.ts) and [the correct calculation](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/number-types-proven/src/cart.ts), [the example](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/product.ts) and [its runtime calls](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/expect.json), [the types that cannot be checked](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/analyze.go), [readonly and mutable fields](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/structures_test.go).
