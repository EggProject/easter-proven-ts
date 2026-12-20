# ts-contracts

A [ttsc](https://github.com/samchon/ttsc) plugin for TypeScript 7 that **proves function contracts at compile time** with the z3 SMT solver and **emits the same checks at runtime**.

```ts
import type { NonNegative } from "@ts-contracts/types";

export function applyDiscount(total: NonNegative, discount: NonNegative): NonNegative {
  return total - discount;
}
```

```text
src/discount.ts:4:10 - error TS100: [CP100] Contract violated: return value of applyDiscount can break NonNegative (Number.isFinite(n) && n >= 0).
  at:              src/discount.ts:4
  hypotheses:      total: NonNegative (Number.isFinite(n) && n >= 0); discount: NonNegative (Number.isFinite(n) && n >= 0)
  counterexample:  total = 0, discount = 22647.95542553156 => returns -22647.95542553156
```

The fixed version (`return discount >= total ? 0 : total - discount;`) builds, and the emitted JavaScript still checks every parameter on entry and every return value on exit:

```js
function applyDiscount(total, discount) {
    __tsContracts_b208efa8_NonNegative(total, "applyDiscount parameter total (src/discount.ts:3)");
    __tsContracts_b208efa8_NonNegative(discount, "applyDiscount parameter discount (src/discount.ts:3)");
    return __tsContracts_b208efa8_NonNegative((discount >= total ? 0 : total - discount), "applyDiscount return value (src/discount.ts:4)");
}
```

`applyDiscount(-1, 0)` throws `ContractViolation: [ts-contracts] contract NonNegative (Number.isFinite(n) && n >= 0) violated at applyDiscount parameter total (src/discount.ts:3): got -1`.

Status: **phase 1** (numbers and strings, function contracts). See [What phase 1 covers](#what-phase-1-covers).

## Rules

1. Every function (declarations, methods, accessors, constructors, and function or arrow expressions, including inline callbacks, exported or not) has explicit parameter types and an explicit return type.
2. Contracts are declared only in `@ts-contracts/types`. Application code uses the type names; it never writes conditions.
3. Numbers are IEEE 754 binary64, exactly like JavaScript (NaN, Infinity, -0 and rounding included).
4. Every `return` of a function with a contract return type is proven with z3, assuming the parameter contracts and the return contracts of called functions. A disproof fails the build with `CP100` and a counterexample. If the solver cannot decide (resource limit, unsupported construct, nonlinear arithmetic) the build also fails, with `CP200`.
5. Every declared type with a condition is also checked at runtime: on entry for each parameter and on exit for each return value, in every function. A library contract checks its base type and its condition; a bare `number`, `string` or `boolean` checks its `typeof`.
6. Calls into packages listed in `exclude` are not analysed.

Bare `number` and `string` are allowed in signatures: a value read from an input or a request is a plain string or number. A bare type carries no condition beyond its `typeof`.

## Install

The packages are not published to npm yet. Use them from this repository (the examples do this with `file:` dependencies):

```jsonc
// package.json
"devDependencies": {
  "@ts-contracts/plugin": "file:../path/to/packages/plugin",
  "@ts-contracts/types": "file:../path/to/packages/types",
  "ttsc": "0.41.1",
  "typescript": "7.1.2"
}
```

The plugin needs a z3 binary (pinned: z3 4.13.4). This repository installs a hash-verified copy with `npm run z3:install` (to `.tools/z3/z3`). The plugin looks for z3 in this order: the `z3Path` option, the `TS_CONTRACTS_Z3` environment variable, `z3` on `PATH`.

## Configure

`tsconfig.json`:

```jsonc
{
  "compilerOptions": {
    "strict": true,
    "plugins": [
      {
        "transform": "@ts-contracts/plugin",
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
| `z3Path` | `string` | (unset) | Path to the z3 binary, relative to the tsconfig directory. Overrides `TS_CONTRACTS_Z3` and `PATH`. |
| `rlimit` | `number` | `50000000` | z3 resource limit per proof obligation. It is deterministic, unlike a timeout: the same input always gives the same answer. |

An unknown option (for example the typo `exlude`) is a `CP900` error.

Run it:

```sh
npx ttsc check              # type check + contracts, no output
npx ttsc build --emit       # also writes JavaScript with the runtime checks
```

## The contract library

`@ts-contracts/types` exports:

| Type | Base | Condition |
| --- | --- | --- |
| `NonNegative` | `number` | `Number.isFinite(n) && n >= 0`: a real number greater than or equal to zero (NaN and Infinity excluded, -0 allowed because -0 === 0) |
| `PositiveInt` | `number` | `Number.isInteger(n) && n > 0` |
| `NonEmptyString` | `string` | `s.length > 0` |
| `Percent` | `number` | `n >= 0 && n <= 100` |

A contract is a plain alias of its base type: TypeScript sees `number` or `string`, and the plugin tracks the condition (by following each annotation to its declaration in the library). Inside the library a contract is declared with an internal helper, `Contract<number, "n >= 0">`, which is not exported; using it anywhere else is a `CP020` error.

Conditions use a small whitelisted grammar: number literals, the binder (`n` for numbers, `s` for strings), `s.length`, `+ - * /`, unary `-`, comparisons (`< <= > >= === !==`), `&& || !`, parentheses, `Number.isInteger(...)` and `Number.isFinite(...)`. Anything else is rejected (`CP300`). The condition text is never copied into the output: the plugin parses it into an AST and generates both the SMT formula and the runtime check from that AST. The runtime check uses only operators (for example `Number.isInteger(n)` becomes `n - n === 0 && n % 1 === 0`), so code that patches globals or prototypes cannot weaken it.

## Diagnostics

The TypeScript renderer prints the number after `TS` (for example `TS100`); every message starts with the `CPnnn` code.

| Code | Meaning |
| --- | --- |
| `CP001` | A parameter has no explicit type annotation (rule 1). |
| `CP002` | A function has no explicit return type annotation (rule 1). |
| `CP020` | A contract type is declared outside `@ts-contracts/types` (rule 2). |
| `CP100` | z3 disproved a return contract. The message shows the hypotheses and a counterexample: parameter values and the returned value. |
| `CP200` | A contract is not proven. The message names the location (file:line), the function, the obligation (return value or parameter), the unproven condition, the known hypotheses, the reason (solver unknown, resource limit, unsupported construct, unanalysed value) and a suggestion when one exists. The build fails. |
| `CP300` | A contract in the library has a condition outside the whitelisted grammar. |
| `CP900` | Invalid plugin configuration, or z3 is needed but not found. |

## How it works

```mermaid
flowchart TD
  A[ttsc check / ttsc build] --> B[plugin sidecar: load Program with TypeScript 7]
  B --> C[rules 1-2: explicit signatures, contracts only from the library]
  B --> D[resolve contract types to library declarations]
  D --> E[parse conditions with the whitelisted grammar into an AST]
  E --> F[symbolic execution of each function with a contract return type]
  F --> G[z3 over SMT-LIB2 via stdin, Float64 semantics, rlimit]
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

## What phase 1 covers

Proofs understand: parameters with a contract type or a bare `number`, `string` or `boolean` type (a bare type is an unconstrained value), `const` locals, number and string literals, `+ - * /`, comparisons, `=== !==`, `&& || !`, `?:`, `if`/`else`, `throw`, `s.length`, string concatenation, `Math.abs/floor/ceil/trunc/round/min/max` (exact ECMAScript semantics), and calls to functions with a contract return type (their return contract is a hypothesis, guaranteed by their exit check). `as` casts get no special handling: the value is still checked at runtime.

Anything else inside a function with a contract return type is reported as `CP200` (unsupported) instead of passing silently: loops, `let`, objects, arrays, property access other than `length`, generic calls, nested functions, `async`/`await`, calls to functions without a contract, and contracts nested in arrays, unions, objects or `Promise`. These are planned for later phases.

Known limits of phase 1:

* Only `return` values are proven. Arguments at call sites and `const x: NonNegative = ...` initializers are checked at runtime (callee entry), not at compile time.
* z3 strings count Unicode code points while JavaScript counts UTF-16 code units; emptiness and comparisons of lengths with integer literals are exact, other length arithmetic can differ for astral-plane characters.

## Development

```sh
npm ci
npm run z3:install   # pinned z3 4.13.4, SHA-256 verified
npm test             # Go unit tests, fixture tests, example projects
```

Fixtures live in `tests/fixtures/<name>` with an `expect.json` (diagnostic codes and lines, exit codes, runtime calls against the emitted JavaScript). Example projects (plain TypeScript CLI, vanilla Vite, React, Next.js with a backend route) live in [`examples/`](examples/README.md); bundlers run the plugin through `@ttsc/unplugin`. See `AGENTS.md` for the conventions.
