# Examples

Complete projects that build through `@easter-proven-ts/plugin`. All of them use the same small cart module with contracts from `@easter-proven-ts/types`: the line functions (`lineTotal`, `applyDiscount`, `percentOff`, `roundCents`, `addQuantity`, `lineLabel`) and the cart itself, an `Item` object type and a `Cart` with `readonly items: readonly Item[]` (`emptyCart`, `addItem(cart: Owned<Cart>, item: Owned<Item>): Cart`, `parseItem`, `lineTotals` with `map`, `firstLineTotal`, `quantityOf` with `find`). `npm test` at the repository root builds every example, runs it, and builds a broken variant (a bug injected into a temporary copy) that must fail with `CP100`. Each `example.json` lists the exact commands.

| Example        | Toolchain                                                 | How the plugin runs                                                          | Runtime checks in the output                                           |
| -------------- | --------------------------------------------------------- | ---------------------------------------------------------------------------- | ---------------------------------------------------------------------- |
| `node-cli`     | plain TypeScript, Node                                    | `ttsc build --emit`                                                          | yes (`dist/*.js`)                                                      |
| `vanilla-vite` | framework-free web page, Vite 8                           | `@ttsc/unplugin/vite` inside `vite build`, plus `ttsc check`                 | yes (bundle, verified by running it against a DOM stub)                |
| `react-vite`   | React 19, Vite 8                                          | `@ttsc/unplugin/vite` inside `vite build`, plus `ttsc check`                 | yes (bundle)                                                           |
| `nextjs`       | Next.js 16 (Turbopack), app router, backend route handler | `withTtsc` from `@ttsc/unplugin/next` inside `next build`, plus `ttsc check` | yes (server and client chunks, verified by calling the running server) |

Run one example by hand (z3 must be available, see the root README):

```sh
cd examples/node-cli
npm ci
npx ttsc check
npx ttsc build --emit
node dist/cli.js 4.5 3 2 10     # item (multiple): 10.35
node dist/cli.js 4.5 1.5        # invalid quantity: 1.5
npx ttsc check -p tsconfig.broken.json   # CP100 with a counterexample
```

## What the plugin found while writing these examples

The first version of `addQuantity` was `return quantity + more;`. The build failed:

```text
src/cart.ts:79:10 - error TS100: [CP100] Contract violated: return value of addQuantity can break PositiveInteger (Number.isInteger(value) && value > 0 && value <= 9007199254740991).
  counterexample:  quantity = 4503679840550656, more = 6946486234621031 => returns 11450166075171688
```

Two quantities of at most 2^53 - 1 (`Number.MAX_SAFE_INTEGER`, 9007199254740991) can add up to more than that, and above it a number cannot represent every integer. The fixed version throws for such a sum. `parseQuantity` has the same limit: a larger number from outside is an error, not a quantity.

## What the examples show

Untrusted values (command line arguments, form inputs, query parameters, component properties) are plain numbers and strings. The cart's parse functions (`parsePrice`, `parseQuantity`, `parsePercent`, `parseName`, and `parseItem` for a whole line) guard them and return contract types, so every call into the cart is proven at build time; a bad value throws a `RangeError` with a message such as `invalid quantity: 1.5`. Each example puts the parsed line into a cart with `addItem` and reads its total back with `firstLineTotal`: the fields of `Item` and the elements of `items` carry their contracts through every call, and `totals.length > firstLine ? totals[firstLine] : noTotal` is proven. The entry and exit checks of every cart function still run in the output and check carts structurally (a bad line fails at `addItem parameter cart.items[0].price`).

`addItem` takes ownership of the cart and the line (`Owned`): the new cart holds the lines of the old one and the new line, so no other holder may keep them (`CP403` without the marker, see [One owner at a time](../docs/wiki/One-Owner-at-a-Time.md)). Its callers pass new values (`addItem(emptyCart(), parseItem(...))`); `node-cli` reads the label of the line before the call, because using `item` after it was moved is `CP401`.

`lookupPrice(answer: Readonly<Promise<number>>): Promise<PositiveOrZeroNumber>` waits for a price a service answers with: the number is not analysed, `parsePrice` guards it, so the promise is proven to resolve to a `PositiveOrZeroNumber`, and the emitted code checks the value it resolves to. The `node-cli` example (an ES module, for the top-level `await`) and the Next.js route handler await it before they build the line; the route handler reads the query before its first `await`, because the query is borrowed and the rest of the function runs after it returned its promise (`CP402` otherwise).

Parts that later steps extend: a cart total over all lines (the prover now proves `reduce` and loops, but the example carts do not use them yet).
