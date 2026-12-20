# Examples

Complete projects that build through `@ts-contracts/plugin`. All of them use the same small cart module (`lineTotal`, `applyDiscount`, `percentOff`, `roundCents`, `addQty`, `lineLabel`) with contracts from `@ts-contracts/types`. `npm test` at the repository root builds every example, runs it, and builds a broken variant (a bug injected into a temporary copy) that must fail with `CP100`. Each `example.json` lists the exact commands.

| Example | Toolchain | How the plugin runs | Runtime checks in the output |
| --- | --- | --- | --- |
| `node-cli` | plain TypeScript, Node | `ttsc build --emit` | yes (`dist/*.js`) |
| `vanilla-vite` | framework-free web page, Vite 8 | `@ttsc/unplugin/vite` inside `vite build`, plus `ttsc check` | yes (bundle, verified by running it against a DOM stub) |
| `react-vite` | React 19, Vite 8 | `@ttsc/unplugin/vite` inside `vite build`, plus `ttsc check` | yes (bundle) |
| `nextjs` | Next.js 16 (Turbopack), app router, backend route handler | `withTtsc` from `@ttsc/unplugin/next` inside `next build`, plus `ttsc check` | yes (server and client chunks, verified by calling the running server) |
| `angular` | Angular 22 | see below | only in the cart library |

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

## Angular: TypeScript 7 is not usable by the Angular compiler

Angular 22 (`@angular/build` 22.3.2, `@angular/compiler-cli` 22.3.4) declares the peer dependency `typescript >=6.0 <6.1`, and ttsc 0.41.1 declares `typescript >=7.1.0`. One npm project cannot satisfy both:

```text
$ npm install          # with typescript 7.1.2 and Angular 22
npm error ERESOLVE unable to resolve dependency tree
npm error Found: typescript@7.1.2
npm error Could not resolve dependency:
npm error peer typescript@">=6.0 <6.1" from @angular/build@22.3.2
```

Forcing it (`--legacy-peer-deps`) does not help: TypeScript 7 ships no JavaScript compiler API, and the Angular compiler needs it:

```text
$ npx ng build         # with typescript 7.1.2
Application bundle generation failed.
✘ [ERROR] Angular compilation initialization failed. [plugin angular-compiler]
  TypeError: Cannot read properties of undefined (reading 'Error')
      at readConfiguration (.../@angular/compiler-cli/bundles/chunk-7MI4JCQS.js:507:42)
```

What works, and what this example does:

* The Angular app uses TypeScript 6.0.3 and builds with `ng build`.
* `contracts/` is a separate npm package with TypeScript 7.1.2, ttsc and the plugin.
* `contracts/tsconfig.cart.json` builds the cart library (`cart/src`) with `ttsc build --emit`: proofs plus runtime checks in `cart/dist/cart.js`. The Angular app imports that JavaScript, so the cart checks are in the Angular bundle.
* `contracts/tsconfig.app.json` runs `ttsc check` over the Angular sources: rules 1 to 3 and the proofs apply to the component code too (the broken variant makes `AppComponent.total` fail with `CP100`).
* Not covered: runtime checks inside Angular component code (Angular compiles those files with its own compiler), and template type checking with TypeScript 7.

## Phase 1 scope in these examples

The examples use only what phase 1 supports: primitive contract types on function parameters and return values, proofs of return values, entry and exit checks. Parts that later phases extend:

* objects and arrays (cart lines as objects, a cart as an array of lines, structural checks of props and API payloads),
* ownership (`Owned`),
* `async` functions and `Promise` results (the Next.js route handler is synchronous on purpose),
* compile-time checks of call arguments: in phase 1 untrusted values (form inputs, query parameters) reach the cart functions as plain numbers and are rejected by the entry checks at runtime.
