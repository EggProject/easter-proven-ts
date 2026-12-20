# Examples

Complete projects that build through `@ts-contracts/plugin`. All of them use the same small cart module (`lineTotal`, `applyDiscount`, `percentOff`, `roundCents`, `addQty`, `lineLabel`) with contracts from `@ts-contracts/types`. `npm test` at the repository root builds every example, runs it, and builds a broken variant (a bug injected into a temporary copy) that must fail with `CP100`. Each `example.json` lists the exact commands.

| Example | Toolchain | How the plugin runs | Runtime checks in the output |
| --- | --- | --- | --- |
| `node-cli` | plain TypeScript, Node | `ttsc build --emit` | yes (`dist/*.js`) |
| `vanilla-vite` | framework-free web page, Vite 8 | `@ttsc/unplugin/vite` inside `vite build`, plus `ttsc check` | yes (bundle, verified by running it against a DOM stub) |
| `react-vite` | React 19, Vite 8 | `@ttsc/unplugin/vite` inside `vite build`, plus `ttsc check` | yes (bundle) |
| `nextjs` | Next.js 16 (Turbopack), app router, backend route handler | `withTtsc` from `@ttsc/unplugin/next` inside `next build`, plus `ttsc check` | yes (server and client chunks, verified by calling the running server) |

Run one example by hand (z3 must be available, see the root README):

```sh
cd examples/node-cli
npm ci
npx ttsc check
npx ttsc build --emit
node dist/cli.js 4.5 3 2 10     # item (multiple): 10.35
node dist/cli.js 4.5 1.5        # ContractViolation: ... lineTotal parameter qty ... got 1.5
npx ttsc check -p tsconfig.broken.json   # CP100 with a counterexample
```

## What the plugin found while writing these examples

The first version of `addQty` was `return qty + more;`. The build failed:

```text
src/cart.ts:29:10 - error TS100: [CP100] Contract violated: return value of addQty can break PositiveInt (Number.isInteger(n) && n > 0).
  counterexample:  qty = 1.7915225375824925e+308, more = 6.170597279823379e+305 => returns Infinity
```

Two finite quantities can overflow to `Infinity`, which is not an integer. The fixed version rejects sums above `Number.MAX_SAFE_INTEGER`.

## Phase 1 scope in these examples

The examples use only what phase 1 supports: primitive contract types on function parameters and return values, proofs of return values, entry and exit checks. Parts that later phases extend:

* objects and arrays (cart lines as objects, a cart as an array of lines, structural checks of props and API payloads),
* ownership (`Owned`),
* `async` functions and `Promise` results (the Next.js route handler is synchronous on purpose),
* compile-time checks of call arguments: in phase 1 untrusted values (form inputs, query parameters) reach the cart functions as plain numbers and are rejected by the entry checks at runtime.
