Which type to write on a parameter, a field, a variable or a return value, so that its condition is proven.

## The condition types

`@easter-proven-ts/types` exports four types with a condition:

| Type                   | Base     | Condition                              | Does not promise                                                   |
| ---------------------- | -------- | -------------------------------------- | ------------------------------------------------------------------ |
| `PositiveOrZeroNumber` | `number` | `Number.isFinite(value) && value >= 0` | a whole number                                                     |
| `PositiveInteger`      | `number` | `Number.isInteger(value) && value > 0` | an upper limit: values above `Number.MAX_SAFE_INTEGER` are allowed |
| `NonEmptyString`       | `string` | `value.length > 0`                     | a visible character: `" "` is allowed                              |
| `Percent`              | `number` | `value >= 0 && value <= 100`           | a whole number                                                     |

`-0` is a `PositiveOrZeroNumber`, because `-0 >= 0` is true in JavaScript. `NaN` and `Infinity` are none of the number types.

The messages of the plugin call such a type a contract. A bare `number`, `string` or `boolean` has no condition beyond its `typeof`.

The library also exports `Owned<Value>`. It is not a condition: it marks a parameter that takes ownership, see [One owner at a time](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time).

## Write them

```ts
import type {
  NonEmptyString,
  PositiveOrZeroNumber,
  Percent,
  PositiveInteger,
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

Sources: [the types](https://github.com/EggProject/easter-proven-ts/blob/main/packages/types/index.d.ts), [the example](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/product.ts) and [its runtime calls](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/expect.json), [the types that cannot be checked](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/analyze.go), [readonly and mutable fields](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/structures_test.go).
