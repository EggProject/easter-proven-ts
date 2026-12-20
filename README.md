# easter-proven-ts

A [ttsc](https://github.com/samchon/ttsc) plugin for TypeScript 7 that **proves function contracts at compile time** with the z3 SMT solver and **emits the same checks at runtime**.

```ts
import type { NonNegative } from "@easter-proven-ts/types";

export function applyDiscount(total: NonNegative, discount: NonNegative): NonNegative {
  return total - discount;
}
```

```text
src/discount.ts:4:10 - error TS100: [CP100] Contract violated: return value of applyDiscount can break NonNegative (Number.isFinite(value) && value >= 0).
  at:              src/discount.ts:4
  hypotheses:      total: NonNegative (Number.isFinite(value) && value >= 0); discount: NonNegative (Number.isFinite(value) && value >= 0)
  counterexample:  total = 0, discount = 22647.95542553156 => returns -22647.95542553156
```

The fixed version (`return discount >= total ? 0 : total - discount;`) builds, and the emitted JavaScript still checks every parameter on entry and every return value on exit:

```js
function applyDiscount(total, discount) {
    __easterProvenTs_b208efa8_NonNegative(total, "applyDiscount parameter total (src/discount.ts:3)");
    __easterProvenTs_b208efa8_NonNegative(discount, "applyDiscount parameter discount (src/discount.ts:3)");
    return __easterProvenTs_b208efa8_NonNegative((discount >= total ? 0 : total - discount), "applyDiscount return value (src/discount.ts:4)");
}
```

`applyDiscount(-1, 0)` throws `ContractViolation: [easter-proven-ts] contract NonNegative (Number.isFinite(value) && value >= 0) violated at applyDiscount parameter total (src/discount.ts:3): got -1`.

Status: numbers, strings and booleans, function contracts, call sites and annotated variables, with facts propagated through locals, calls, generics and arrays. See [What the prover covers](#what-the-prover-covers).

## Rules

1. Every function (declarations, methods, accessors, constructors, and function or arrow expressions, including inline callbacks, exported or not) has explicit parameter types and an explicit return type.
2. Contracts are declared only in `@easter-proven-ts/types`. Application code uses the type names; it never writes conditions.
3. Numbers are IEEE 754 binary64, exactly like JavaScript (NaN, Infinity, -0 and rounding included).
4. Everything that can be proven at build time is proven with z3: every `return` of a function with a contract return type, every argument passed to a parameter with a contract type, every value stored in a variable or field declared with a contract type, in every function, callback and at the top level of every module. A disproof fails the build with `CP100` and a counterexample. If the proof is undecided (resource limit, nonlinear arithmetic, or a value the prover does not analyse, such as `Number(input.value)` without a guard) the build also fails, with `CP200`.
5. Every declared type with a condition is also checked at runtime: on entry for each parameter and on exit for each return value, in every function. A library contract checks its base type and its condition; a bare `number`, `string` or `boolean` checks its `typeof`.
6. Calls into packages listed in `exclude` are not analysed.

Bare `number` and `string` are allowed in signatures: a value read from an input or a request is a plain string or number. A bare type carries no condition beyond its `typeof`.

## Install

The packages are not published to npm yet. Use them from this repository (the examples do this with `file:` dependencies):

```jsonc
// package.json
"devDependencies": {
  "@easter-proven-ts/plugin": "file:../path/to/packages/plugin",
  "@easter-proven-ts/types": "file:../path/to/packages/types",
  "ttsc": "0.41.1",
  "typescript": "7.1.2"
}
```

The plugin needs a z3 binary (pinned: z3 4.13.4). This repository installs a hash-verified copy with `npm run z3:install` (to `.tools/z3/z3`). The plugin looks for z3 in this order: the `z3Path` option, the `EASTER_PROVEN_TS_Z3` environment variable, `z3` on `PATH`.

## Configure

`tsconfig.json`:

```jsonc
{
  "compilerOptions": {
    "strict": true,
    "plugins": [
      {
        "transform": "@easter-proven-ts/plugin",
        "exclude": ["some-lib", "@some-scope"],
        "z3Path": "./.tools/z3/z3",
        "rlimit": 50000000
      }
    ]
  }
}
```

| Option | Type | Default | Meaning |
| --- | --- | --- | --- |
| `exclude` | `string[]` | `[]` | Package names whose functions are not analysed. A call into them yields an unknown value of the declared result type; the proof can still succeed when the code guards that value (`y >= 0 ? y : 0`). A scope such as `"@acme"` excludes every package of the scope. |
| `z3Path` | `string` | (unset) | Path to the z3 binary, relative to the tsconfig directory. Overrides `EASTER_PROVEN_TS_Z3` and `PATH`. |
| `rlimit` | `number` | `50000000` | z3 resource limit per proof obligation. It is deterministic, unlike a timeout: the same input always gives the same answer. |

An unknown option (for example the typo `exlude`) is a `CP900` error.

Run it:

```sh
npx ttsc check              # type check + contracts, no output
npx ttsc build --emit       # also writes JavaScript with the runtime checks
```

## The contract library

`@easter-proven-ts/types` exports:

| Type | Base | Condition |
| --- | --- | --- |
| `NonNegative` | `number` | `Number.isFinite(value) && value >= 0`: a real number greater than or equal to zero (NaN and Infinity excluded, -0 allowed because -0 === 0) |
| `PositiveInt` | `number` | `Number.isInteger(value) && value > 0` |
| `NonEmptyString` | `string` | `value.length > 0` |
| `Percent` | `number` | `value >= 0 && value <= 100` |

A contract is a plain alias of its base type: TypeScript sees `number` or `string`, and the plugin tracks the condition (by following each annotation to its declaration in the library). Inside the library a contract is declared with an internal helper, `Contract<number, "value >= 0">`, which is not exported; using it anywhere else is a `CP020` error.

Conditions use a small whitelisted grammar: number literals, the binder `value` (the checked number or string), `value.length`, `+ - * /`, unary `-`, comparisons (`< <= > >= === !==`), `&& || !`, parentheses, `Number.isInteger(...)` and `Number.isFinite(...)`. Anything else is rejected (`CP300`). The condition text is never copied into the output: the plugin parses it into an AST and generates both the SMT formula and the runtime check from that AST. The runtime check uses only operators (for example `Number.isInteger(value)` becomes `value - value === 0 && value % 1 === 0`), so code that patches globals or prototypes cannot weaken it.

## Diagnostics

The TypeScript renderer prints the number after `TS` (for example `TS100`); every message starts with the `CPnnn` code.

| Code | Meaning |
| --- | --- |
| `CP001` | A parameter has no explicit type annotation (rule 1). |
| `CP002` | A function has no explicit return type annotation (rule 1). |
| `CP020` | A contract type is declared outside `@easter-proven-ts/types` (rule 2). |
| `CP100` | z3 disproved a contract: a return value, an argument at a call site, or a value stored in a variable declared with a contract type. The message shows the hypotheses and a counterexample: parameter values and the value that breaks the contract. |
| `CP200` | A contract is not proven. The message names the location (file:line), the function, the obligation (return value, argument, variable or parameter), the unproven condition, the known hypotheses, the reason (solver unknown, resource limit, unsupported construct, the values the prover does not analyse) with the candidate values z3 found, and a suggestion when one exists. The build fails. |
| `CP300` | A contract in the library has a condition outside the whitelisted grammar. |
| `CP900` | Invalid plugin configuration, or z3 is needed but not found. |

## How it works

```mermaid
flowchart TD
  A[ttsc check / ttsc build] --> B[plugin sidecar: load Program with TypeScript 7]
  B --> C[rules 1-2: explicit signatures, contracts only from the library]
  B --> D[resolve contract types to library declarations]
  D --> E[parse conditions with the whitelisted grammar into an AST]
  E --> F[symbolic execution of every function, callback, field initializer and module top level]
  F --> P[propagate facts: locals and branches, contract return types of callees, generic calls, array literals, element reads, for...of, map]
  P --> Q[obligations: returns, call-site arguments, annotated variables]
  Q --> R[SMT-LIB2 query: constants named variable0, variable1 and so on in creation order, never source names, random seeds pinned]
  R --> G[z3 over SMT-LIB2 via stdin, Float64 semantics, rlimit]
  G -->|unsat| H[proved]
  G -->|sat| I[CP100 with counterexample]
  G -->|unknown / unsupported| J[CP200]
  E --> K[generate runtime checks from the AST]
  K --> L[insert entry and exit checks into the source text, same lines]
  C --> M{any error?}
  I --> M
  J --> M
  H --> M
  M -->|yes| N[print diagnostics, exit 2, no output]
  M -->|no, build| O[emit JavaScript from the instrumented source]
```

The plugin is one transform-stage ttsc plugin (Go source, built by ttsc on first use). `check` runs the analysis; `build` additionally emits JavaScript from a second Program whose source files carry the inserted checks (all insertions stay on their original line, so line numbers and stack traces match); `transform` returns the instrumented TypeScript for bundler adapters.

## Determinism

The same program gives the same diagnostics on every run and on every machine, and renaming an identifier never changes a result. z3 can answer differently for the same formula under other symbol names (in the `cp200-unsupported` fixture, renaming `quantity` to `units` turned a disproof into an exhausted resource limit), so nothing from the source names reaches a query:

* Every constant of a query is named `variable0`, `variable1` and so on, in the order the symbolic execution creates it. Messages name values through the source names kept beside the terms: the counterexample labels, the descriptions of the values the prover does not analyse and the hypothesis texts.
* Bindings forgotten together (by a loop or a `try` block) get their new constants in the order of their declarations, never in the random order of Go map iteration.
* Every query sets `smt.random_seed` and `sat.random_seed` to 0, their documented defaults ([z3 parameters](https://microsoft.github.io/z3guide/programming/Parameters)), so a changed default cannot change an answer.
* The limit is z3's deterministic `rlimit`, never a wall-clock timeout, and the z3 binary is pinned by its SHA-256.

`TestQueriesAreIndependentOfSourceNames` and `TestQueriesAreTheSameOnEveryRun` (`analyze/determinism_test.go`) check that the queries are byte-identical; `tests/renaming.test.mjs` checks that the fixture gives the same diagnostics for five names of the same identifier.

## What the prover covers

The prover executes every function body symbolically. A value is a number, string or boolean term with its hypotheses, a tracked array, or nothing.

Proofs understand: parameters with a contract type or a bare `number`, `string` or `boolean` type (a bare type is an unconstrained value), number, string and boolean literals, `+ - * /`, comparisons, `=== !==`, `&& || !`, `?:`, `if`/`else`, `try`/`catch`/`finally`, `throw`, `text.length`, string concatenation, `Math.abs/floor/ceil/trunc/round/min/max` and `Number.isFinite/isInteger/isNaN` (exact ECMAScript semantics), and calls to functions with a contract return type (their return contract is a hypothesis, guaranteed by their exit check). `as` casts do not change the value: `-5 as NonNegative` passed to a `NonNegative` parameter is `CP100`.

Facts propagate on top of the TypeScript types (TypeScript 7 sees a contract as its plain base type, so the plugin tracks the conditions itself):

* `const` and `let` initialised from a tracked value keep it; an assignment replaces it; after an `if` both branches are joined. A `let` assigned in a loop, in a `try` block (seen from `catch`) or in a nested function is unknown there.
* Calls to a function whose declared return type is a contract: the result has that contract.
* Generic calls: when the callee's return type is its own type parameter `Type` and `Type` comes in only through parameters of type `Type` (or a rest parameter `Type[]`), the result is one of those arguments (`identity(amount)` is `amount`, `pick(first, second, takeFirst)` is `first` or `second`). This relies on the callee being generic in `Type`; a cast to `Type` inside it is caught by the caller's exit check at runtime.
* Arrays: every element of an array literal is one of its listed values. A `const` array that is only read (`xs[i]`, `xs.length`, `for...of`, `xs.map` with a one-parameter callback) keeps this fact; mentioning it anywhere else (a method call such as `push`, an assignment, an alias, an argument) drops it. `xs[i]` uses the fact when `i` is a literal below the known length. `for (const v of xs)` gives `v` the fact. `xs.map(callback)` proves the callback's parameter contract for every element, and every element of the result has the callback's return contract.
* Everything else (property reads, calls to functions without a contract, `await`, loops) becomes a value the prover does not analyse, of its TypeScript type. A proof that depends on one is `CP200` with the values listed; a guard (`if (!Number.isFinite(value) || value < 0) throw ...`) makes it provable.

Not covered yet: template literals (string concatenation with `+` is covered), `Number.isSafeInteger`, objects and their properties (component properties, request payloads), contracts nested in arrays, unions, objects or `Promise` in signatures (`CP200`), `reduce`, `filter`, `sort` and other array methods, loop invariants, ownership, `async` results, JSX attributes typed with contracts, and functions with contract parameters passed to code that calls them with unproven arguments (their entry check still runs).

Known limits:

* z3 strings count Unicode code points while JavaScript counts UTF-16 code units; emptiness and comparisons of lengths with integer literals are exact, other length arithmetic can differ for astral-plane characters.

## Development

```sh
npm ci
npm run z3:install   # pinned z3 4.13.4, SHA-256 verified
npm test             # Go unit tests, script tests, fixture tests, renaming test, example projects
npm run lint:go      # golangci-lint 2.16.0, every linter enabled
npm run lint:ts      # Oxlint 1.98.0, type-aware, every category and eslint-plugin-unicorn
npm run ci           # mandatory before every push: what CI runs, locally, with CI=true
```

Both linters report zero findings and `npm run ci` fails on any finding. Their configurations (`.golangci.yml`, `.oxlintrc.json`) enable everything; a rule is turned off only where it contradicts a project rule or another enabled rule, with the reason next to it.

Fixtures live in `tests/fixtures/<name>` with an `expect.json` (diagnostic codes and lines, exit codes, runtime calls against the emitted JavaScript). Example projects (plain TypeScript CLI, vanilla Vite, React, Next.js with a backend route) live in [`examples/`](examples/README.md); bundlers run the plugin through `@ttsc/unplugin`. See `AGENTS.md` for the conventions.
