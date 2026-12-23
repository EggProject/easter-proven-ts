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
  __easterProvenTs_b208efa8__check(
    total,
    __easterProvenTs_b208efa8_NonNegative,
    "applyDiscount parameter total",
    "src/discount.ts:3",
  );
  __easterProvenTs_b208efa8__check(
    discount,
    __easterProvenTs_b208efa8_NonNegative,
    "applyDiscount parameter discount",
    "src/discount.ts:3",
  );
  return __easterProvenTs_b208efa8__check(
    discount >= total ? 0 : total - discount,
    __easterProvenTs_b208efa8_NonNegative,
    "applyDiscount return value",
    "src/discount.ts:4",
  );
}
```

`applyDiscount(-1, 0)` throws `ContractViolation: [easter-proven-ts] contract NonNegative (Number.isFinite(value) && value >= 0) violated at applyDiscount parameter total (src/discount.ts:3): got -1`.

Objects and arrays are built from the library types, proven field by field and element by element, and checked the same way at runtime:

```ts
type Item = {
  readonly sku: NonEmptyString;
  readonly price: NonNegative;
  readonly quantity: PositiveInt;
};

interface Cart {
  readonly items: readonly Item[];
}

export function addItem(cart: Cart, item: Item): Cart {
  return { items: [...cart.items, { ...item, quantity: item.quantity - 1 }] };
}
```

```text
src/cart.ts:10:10 - error TS100: [CP100] Contract violated: return value.items[].quantity of addItem can break PositiveInt (Number.isInteger(value) && value > 0).
  counterexample:  cart.items.length = 4261, item.sku = "A", item.price = 0, item.quantity = 1, cart.items[].sku = "B", cart.items[].price = 3.785781437288686e-270, cart.items[].quantity = 1.3926924899860397e+27 => returns.items[].quantity 0
```

With `{ items: [...cart.items, item] }` it builds, and `addItem({ items: [{ sku: "tea", price: -1, quantity: 1 }] }, item)` throws `... violated at addItem parameter cart.items[0].price (src/cart.ts:9): got -1`.

Status: numbers, strings and booleans, objects, classes and arrays built from them, function contracts, call sites, annotated variables and field and element writes, with facts propagated through locals, fields, elements, calls, generics and the array methods `map`, `filter`, `flatMap`, `every`, `some`, `find` and `includes`, loops, `reduce` and sorting, and ownership (`Owned`): one mutable holder at a time, so a fact proven about an object cannot be broken by another holder. See [What the prover covers](#what-the-prover-covers) and [Ownership](#ownership).

## Rules

1. Every function (declarations, methods, accessors, constructors, and function or arrow expressions, including inline callbacks, exported or not) has explicit parameter types and an explicit return type.
2. Contracts are declared only in `@easter-proven-ts/types`. Application code uses the type names; it never writes conditions.
3. Numbers are IEEE 754 binary64, exactly like JavaScript (NaN, Infinity, -0 and rounding included).
4. Everything that can be proven at build time is proven with z3: every `return` of a function whose return type has a contract anywhere in it, every argument passed to such a parameter, every value stored in a variable, field or array element declared with such a type, in every function, callback and at the top level of every module. An object is proven field by field and an array element by element, nested ones too. A disproof fails the build with `CP100` and a counterexample. If the proof is undecided (resource limit, nonlinear arithmetic, or a value the prover does not analyse, such as `Number(input.value)` without a guard) the build also fails, with `CP200`.
5. Every declared type is also checked at runtime: on entry for each parameter and on exit for each return value, in every function. A library contract checks its base type and its condition; a bare `number`, `string` or `boolean` checks its `typeof`. Objects, classes, arrays, tuples, unions, literal types, `Map` and `Set` are checked structurally: every field, element, member, key and value gets the check of its own type, and a violation names the path of the part that breaks it (`cart.items[1].price`).
6. Calls into packages listed in `exclude` are not analysed.
7. Ownership: a parameter borrows its argument for the call, and so does the implicit `this` of a method; a parameter declared `Owned<T>` takes ownership, and the caller cannot use the variable it passed afterwards. A borrowed object or array must not outlive the call in another holder: it is not stored where it outlives the call, returned or captured by a function that runs later. A function that runs later holds what it captures. See [Ownership](#ownership).

Bare `number` and `string` are allowed in signatures: a value read from an input or a request is a plain string or number. A bare type carries no condition beyond its `typeof`.

## Install

The packages are not published to npm yet. Each version is a [release on GitHub](https://github.com/EggProject/easter-proven-ts/releases) with its changelog; `AGENTS.md` ("Version and release") describes how it is made. Use the packages from this repository (the examples do this with `file:` dependencies):

```jsonc
// package.json
"devDependencies": {
  "@easter-proven-ts/plugin": "file:../path/to/packages/plugin",
  "@easter-proven-ts/types": "file:../path/to/packages/types",
  "ttsc": "0.41.2",
  "typescript": "7.1.2"
}
```

The plugin ships its own z3 (5.5.0) in one package per platform, the way ttsc ships its compiler: `@easter-proven-ts/z3-linux-x64`, `-linux-arm64`, `-darwin-x64`, `-darwin-arm64` and `-win32-x64` are optional dependencies of the plugin, and npm installs the one whose `os` and `cpu` match the machine. Each holds the `z3` binary of the `z3-solver` 5.5.0.0 wheel on PyPI and z3's MIT licence; the Windows package also holds the Microsoft Visual C++ runtime libraries `z3.exe` loads, from the same wheel. The Linux binaries need glibc 2.27 (x64) or 2.38 (arm64), the macOS ones macOS 13.

At every run the plugin finds its platform package the way Node resolves a dependency of `@easter-proven-ts/plugin`, and checks the SHA-256 of every file in it against the digests compiled into the plugin (`packages/plugin/go/solvers/binaries.json`). A missing package, a missing file or a file with another digest stops the build with `CP900`. The plugin runs a private copy of the package, written into a new directory only the user who runs the build can open while its bytes are hashed, so a file swapped after the check is never run; the copy is removed after the analysis. z3 runs with an empty environment. Nothing else chooses the solver: there is no option for it, and the plugin reads no environment variable and never looks for `z3` on `PATH`, so no setting in a project can make the plugin run a solver that, for example, answers `unsat` to everything.

From a checkout of this repository, `npm ci` and `npm run solvers:build` install the platform packages; the plugin, used through a `file:` dependency, finds them in the `node_modules` of the checkout.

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
      },
    ],
  },
}
```

| Option    | Type       | Default | Meaning                                                                                                                                                                                                                                                              |
| --------- | ---------- | ------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `exclude` | `string[]` | `[]`    | Package names whose functions are not analysed. A call into them yields an unknown value of the declared result type; the proof can still succeed when the code guards that value (`y >= 0 ? y : 0`). A scope such as `"@acme"` excludes every package of the scope. |

`exclude` is the only option. An unknown option (for example the typo `exlude`) is a `CP900` error, and so are the removed `z3Path` and `rlimit`: nothing in a project chooses the solver or lowers how much work it may do, because both could make a proof pass that should fail. The resource limit is a constant of the plugin source (`smt.ResourceLimit`, 70,000,000 per query, see [docs/performance.md](docs/performance.md)).

`exclude` stays as an escape hatch: if the plugin is wrong about a package, or a project in production needs a way out, the package can be excluded. An excluded package is not analysed (its calls give unknown values and need no ownership markers), so an exclusion changes what the build checks, and the project that uses the plugin is responsible for guarding its configuration: its own CI should fail when the plugin entry in `tsconfig.json` changes, so that an exclusion is a reviewed decision and never a quiet way around a failing proof. For example, a CI step that compares the entry with the reviewed one:

```sh
node -e 'const fs = require("node:fs"); const entry = JSON.stringify(JSON.parse(fs.readFileSync("tsconfig.json", "utf8")).compilerOptions.plugins); if (entry !== fs.readFileSync("ci/plugin-entry.json", "utf8").trim()) { console.error("the @easter-proven-ts/plugin entry changed: " + entry); process.exit(1); }'
```

Run it:

```sh
npx ttsc check              # type check + contracts, no output
npx ttsc build --emit       # also writes JavaScript with the runtime checks
```

## The contract library

`@easter-proven-ts/types` exports:

| Type             | Base     | Condition                                                                                                                                    |
| ---------------- | -------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `NonNegative`    | `number` | `Number.isFinite(value) && value >= 0`: a real number greater than or equal to zero (NaN and Infinity excluded, -0 allowed because -0 === 0) |
| `PositiveInt`    | `number` | `Number.isInteger(value) && value > 0`                                                                                                       |
| `NonEmptyString` | `string` | `value.length > 0`                                                                                                                           |
| `Percent`        | `number` | `value >= 0 && value <= 100`                                                                                                                 |

`Owned<Value>` is not a contract: it is the ownership marker of a parameter (`item: Owned<Item>`, see [Ownership](#ownership)), a plain identity alias (`type Owned<Value> = Value`) that TypeScript sees as `Value`, so `Owned<Item>` is checked and proven exactly like `Item`. The plugin reads it from the parameter's type annotation, because TypeScript drops an identity alias when it infers types.

A contract is a plain alias of its base type: TypeScript sees `number` or `string`, and the plugin tracks the condition (by following each annotation to its declaration in the library). Inside the library a contract is declared with an internal helper, `Contract<number, "value >= 0">`, which is not exported; using it anywhere else is a `CP020` error.

Conditions use a small whitelisted grammar: number literals, the binder `value` (the checked number or string), `value.length`, `+ - * /`, unary `-`, comparisons (`< <= > >= === !==`), `&& || !`, parentheses, `Number.isInteger(...)` and `Number.isFinite(...)`. Anything else is rejected (`CP300`). The condition text is never copied into the output: the plugin parses it into an AST and generates both the SMT formula and the runtime check from that AST. The runtime check uses only operators (for example `Number.isInteger(value)` becomes `value - value === 0 && value % 1 === 0`), so code that patches globals or prototypes cannot weaken it.

## Diagnostics

The TypeScript renderer prints the number after `TS` (for example `TS100`); every message starts with the `CPnnn` code.

| Code    | Meaning                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `CP001` | A parameter has no explicit type annotation (rule 1).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `CP002` | A function has no explicit return type annotation (rule 1).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| `CP020` | A contract type is declared outside `@easter-proven-ts/types` (rule 2).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `CP100` | z3 disproved a contract: a return value, an argument at a call site, or a value stored in a variable, field or element declared with a type that has a contract. The obligation names the path of the part that breaks it (`return value.items[].quantity`, `argument prices[1] of count`). The message shows the hypotheses and a counterexample: the values of the parameters and of the fields and lengths the function reads, and the value that breaks the contract (`undefined` for an element read past the end).                                            |
| `CP200` | A contract is not proven. The message names the location (file:line), the function, the obligation (return value, argument, variable, field, element or parameter), the unproven condition, the known hypotheses, the reason (solver unknown, resource limit, unsupported construct such as a contract inside `Promise` anywhere but the declared return type of a function, a generic type or an index signature, the values the prover does not analyse) with the candidate values z3 found, and a suggestion when one exists. The build fails.                   |
| `CP300` | A contract in the library has a condition outside the whitelisted grammar.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| `CP401` | A variable is used after its value was moved into an `Owned` parameter: later in the function, after a branch that moved it, or in the next iteration of a loop that moves it. The message names the variable, the parameter and the call that took it, and where. See [Ownership](#ownership).                                                                                                                                                                                                                                                                     |
| `CP402` | A value the function does not own is moved into an `Owned` parameter or into a function that can run after the call returns (`setTimeout`, `.then`, an event handler): a parameter without `Owned` (or a part of one), `this` in a method without an `Owned` this parameter, a variable declared outside the function, or a value a nested function that runs during the call has captured. The message names the value, the parameter or the function, and why the function does not own it.                                                                       |
| `CP403` | A mutable object or array gets a second live holder: a value the function borrows is stored in a variable declared outside the function or in another object or array it does not own, returned (also inside a new object or array), or passed to one call together with a part of it while a parameter of that call can change it; or a value is used, returned or stored after a function that can run after the call returns captured it. Every mutable object and array counts, also `string[]` and `{ name: string }`: its TypeScript type is a condition too. |
| `CP404` | `Owned` is written somewhere other than the type annotation of a parameter (a variable, a return type, a field, a type alias, inside the type of a parameter). The marker belongs only in the signature of the function that takes ownership.                                                                                                                                                                                                                                                                                                                       |
| `CP900` | Invalid plugin configuration (an unknown option, also the removed `z3Path` and `rlimit`), or the z3 of the plugin's platform package is missing or is not the pinned binary (a SHA-256 differs). Either stops the build.                                                                                                                                                                                                                                                                                                                                            |

## How it works

```mermaid
flowchart TD
  A[ttsc check / ttsc build] --> B[plugin sidecar: load Program with TypeScript 7]
  B --> C[rules 1-2: explicit signatures, contracts only from the library]
  B --> W[rule 7, ownership: Owned parameters move their argument, other parameters borrow it; CP401 use after move, CP402 moving what is not owned, CP403 a second holder, CP404 Owned outside a parameter]
  W --> M
  W --> P
  B --> D[resolve declared types to shapes: library contracts, bare primitives, objects, classes, arrays, tuples, unions, literals, Map, Set]
  D --> E[parse conditions with the whitelisted grammar into an AST]
  E --> F[symbolic execution of every function, callback, field initializer and module top level]
  F --> P[propagate facts: locals and branches, fields of checked objects, object and array literals, spread, element reads, return types of callees, generic calls, loops, map, filter, flatMap, every, some, find, includes, reduce, sort; across a call: a readonly borrow keeps every fact, a mutable borrow has the type of the callee's parameter]
  P --> Q[obligations by shape: returns, call-site and rest arguments, annotated variables, field and element writes, push, every field and element, a borrowed parameter changed through a weaker reference when the function returns]
  Q --> R[SMT-LIB2 query: constants named variable0, variable1 and so on in creation order, never source names, random seeds pinned]
  R --> G[z3 over SMT-LIB2 via stdin, Float64 semantics, rlimit]
  G -->|unsat| H[proved]
  G -->|sat| I[CP100 with counterexample]
  G -->|unknown / unsupported| J[CP200]
  E --> K[generate one runtime check per shape from the AST, with the path of the broken part]
  D --> K
  K --> L[insert entry and exit checks into the source text, same lines]
  C --> M{any error?}
  I --> M
  J --> M
  H --> M
  M -->|yes| N[print diagnostics, exit 2, no output]
  M -->|no, build| O[emit JavaScript from the instrumented source]
```

The ownership rules run on every function and module top level next to the prover (`analyze/ownership.go`); with them the prover knows which calls can change an object (`analyze/lending.go`), see [Ownership](#ownership).

The plugin is one transform-stage ttsc plugin (Go source, built by ttsc on first use). `check` runs the analysis; `build` additionally emits JavaScript from a second Program whose source files carry the inserted checks (all insertions stay on their original line, so line numbers and stack traces match); `transform` returns the instrumented TypeScript for bundler adapters.

## Determinism

The same program gives the same diagnostics on every run and on every machine, and renaming an identifier never changes a result. z3 can answer differently for the same formula under other symbol names (in the `cp200-unsupported` fixture, renaming `quantity` to `units` turned a disproof into an exhausted resource limit), so nothing from the source names reaches a query:

- Every constant of a query is named `variable0`, `variable1` and so on, in the order the symbolic execution creates it, also the constants of fields, elements, lengths and quantifier witnesses. Messages name values through the source names kept beside the terms: the counterexample labels (`item.price`, `cart.items[].sku`), the descriptions of the values the prover does not analyse and the hypothesis texts. Fields are visited in the order of their declaration, never of a Go map.
- Bindings forgotten together (by a loop or a `try` block) get their new constants in the order of their declarations, never in the random order of Go map iteration.
- Every query sets `smt.random_seed` and `sat.random_seed` to 0, their documented defaults ([z3 parameters](https://microsoft.github.io/z3guide/programming/Parameters)), so a changed default cannot change an answer.
- The limit is z3's deterministic `rlimit`, a constant of the plugin source (`smt.ResourceLimit`), never a wall-clock timeout, and the plugin runs only the z3 of its own platform package, whose files are checked against their SHA-256 at every run. A Spacer query gets the same `rlimit` as every other query, and also pins `fp.spacer.random_seed` to 0, its default (`z3 -pm:fp` of the pinned binary).
- Loop candidates are listed in a fixed order (bindings in declaration order, library contracts by name, parts of a condition in order), and the constants of Horn clauses and unrolled iterations are named after the constants of the query (`variable7_next`, `predicate0`).

`TestQueriesAreIndependentOfSourceNames` and `TestQueriesAreTheSameOnEveryRun` (`analyze/determinism_test.go`) check that the queries are byte-identical, also when field and type names change, for loops, `forEach` and `reduce` too (the Horn clauses Spacer gets are recorded like every other query), and for the facts a readonly or mutable borrow leaves; `tests/renaming.test.mjs` checks that a fixture gives the same diagnostics for several names of the same identifier: a parameter in `cp200-unsupported`, a field of an object type in `objects-wrong`, the state of loops in `loops-wrong` and `loops-unproven`, the variable of every ownership diagnostic in `ownership-errors`, and the variable a function that runs later captures in `ownership-captures-wrong`.

## What the prover covers

The prover executes every function body symbolically. A value is a number, string or boolean term, an object with its fields, an array with its elements, or nothing; any of them can be undefined under a condition (an element read past the end, a missing optional field, `find` without a match).

Proofs understand: parameters of any declared type (a bare `number`, `string` or `boolean` is an unconstrained value), number, string and boolean literals, `+ - * /`, comparisons, `=== !==`, `&& || !`, `?:`, `if`/`else`, `try`/`catch`/`finally`, `throw`, `text.length`, string concatenation, `Math.abs/floor/ceil/trunc/round/min/max` and `Number.isFinite/isInteger/isNaN` (exact ECMAScript semantics), `value === undefined` and `!== undefined`, and calls to functions with a declared return type that has a contract (the result has that type, guaranteed by the callee's exit check). `as` casts do not change the value: `-5 as NonNegative` passed to a `NonNegative` parameter is `CP100`.

Facts propagate on top of the TypeScript types (TypeScript 7 sees a contract as its plain base type, so the plugin tracks the conditions itself):

- `const` and `let` initialised from a tracked value keep it; an assignment replaces it; after an `if` both branches are joined. A `let` assigned in a `try` block (seen from `catch`), in a nested function, or in a loop with `break`, `continue` or a label is unknown there.
- Objects: a field of a checked object (a parameter, the result of a call, a field or element of one) carries the condition of its declared type. A `readonly` field read again is the same value; a mutable field is the same value until the next call or write, then it is read again. An object literal knows the values written in it, a spread copies the fields of the spread object, and destructuring (`const { price } = item`) reads the fields. A literal stored in a binding that is only read keeps its values; one that can change or be aliased keeps only its declared type after the next call or write. An optional field is its value or `undefined`.
- Arrays: an element of a checked array carries the condition of the element type. `xs[0]` (a literal index, or a constant that holds one) is that element when the index is below `xs.length`, and `undefined` otherwise, so `xs.length > 0 ? xs[0] : 0` is proven and `xs[0]` alone is not. `xs[index]` for any number is an element when `index` is a whole number from 0 to below `xs.length`, and `undefined` otherwise. An array literal knows its listed values and the elements of its spread arrays. A `readonly` array keeps its length and elements; a mutable one gets a new length and new elements after the next call or write.
- Loops: `for`, `while`, `do...while`, `for...of` and `xs.forEach(callback)` (a callback of at most one parameter and without `return`, whose body is the body of the loop) are proven with an inferred loop invariant; there is no annotation for it. The bindings the loop assigns are its state: new constants at the start of an iteration. The body runs once for an arbitrary iteration (`for...of` and `forEach` bind an arbitrary element), then Houdini keeps, among candidates over the state, those that hold when the loop starts and that the others keep true across one iteration: every library condition (and each of its parts joined by `&&`) for every number or string the loop assigns, each boolean and its negation, that every binding is defined, and each part of the loop condition, also with `<` and `>` relaxed to `<=` and `>=`. The candidates kept are assumed for the state, and after the loop the condition is false. When an obligation that depends on the state is not proven, Spacer (the constrained Horn clause engine of z3) searches an invariant over the truth of the candidates Houdini dropped and the booleans of the state, which finds implications such as `seen` implies `last` is `NonNegative`; then bounded unrolling executes up to 3 iterations from the start of the loop, an iteration over an array taking the element at its position, and reports a real counterexample as `CP100` (`after 2 iterations of the for...of loop at src/main.ts:10: ... => returns Infinity`). Otherwise the obligation is `CP200` with the loop, the candidates Houdini kept and dropped, what Spacer answered and what unrolling tried. Unrolling is not used for a loop over a mutable array, a loop that reads elements by an index that is not a literal, a loop that contains another loop, `reduceRight`, or `reduce` without an initial value.
- Folds and sorting: `xs.reduce(callback, initial)` and `reduceRight` run as loops whose state is the accumulator: each iteration binds an arbitrary element, and the accumulator becomes the callback's expression (one expression or one `return`) or a value of its declared return type. The element and the accumulator passed are proven against the callback's parameter types. Without an initial value the accumulator starts as an element. `xs.toSorted(comparator)` and `xs.sort(comparator)` give an array of the same length whose every element is an element of `xs`, with its facts; `sort` returns `xs` itself. The comparator must declare the types of its two parameters and its result (rule 1 asks for them anyway), and every element is proven against its parameter types. What is proven about the result is exactly: its length is the length of `xs`, and each of its elements is an element of `xs`. That every element of `xs` appears in it, and the order, are not proven: a disproof that depends on the value at a position of a sorted array is `CP200`.
- Array methods: `xs.map(callback)` applies the callback to each element when the callback is one expression (or one `return`), and otherwise gives each element the callback's return type. `filter` keeps elements of the source that satisfy the callback, and is not longer. `flatMap` gives its elements the element type of the callback's return type. `every`, `some`, `find` and `includes` are quantifiers over the elements: `every` true means every element satisfies the callback, `some` false means none does, `find` is an element that satisfies it or `undefined`, and `includes` compares with SameValueZero (`[NaN].includes(NaN)` is true). The quantifier facts are instantiated for every element the function reads, before or after the call, and for every listed element of an array literal; the opposite case has a witness element. The callback's parameter type is proven for every element.
- Promises and `async` functions: a function whose declared return type is `Promise<Type>`, `async` or not, is proven by the value it resolves to: every returned expression is proven against `Type`, by the value it settles to. `await` gives that value: for a call of a function that declares `Promise<Type>` (a project function, or a callback parameter typed `() => Promise<Type>`) a value of `Type`, like the result of a function that declares `Type`; for `Promise.resolve(value)` what `value` settles to; for `Promise.all([...])` over an array literal an array literal of what each element settles to; for `promise.then(callback)` with one callback written in place that declares its return type (of a `Promise` of the standard library) a value of that type, or of `Type` for `Promise<Type>`; and for a number, string, boolean, `undefined` or `null`, which is never thenable, the value itself. Anything else (a function of an excluded package, `fetch`, a callee whose resolved type has no contract, `catch`, `finally`, `then` with two callbacks or a callback that is not written in place, `new Promise(...)`, `Promise.all` over an array that is not written in place, `Promise.race`, `Promise.any`, `Promise.allSettled`, `for await...of`) settles to a value the prover does not analyse: a proof that depends on it needs a guard or is `CP200`. Other code runs while a function waits, so an `await` starts a new epoch, like a call: a mutable field or array is read again afterwards with its declared conditions. A borrowed parameter changed through a reference without its contract must have its declared type at an `await` too (`parameter item.price of f when it awaits`): the caller runs again there.
- Generic calls: when the callee's return type is its own type parameter `Type` and `Type` comes in only through parameters of type `Type` (or a rest parameter `Type[]`), the result is one of those arguments (`identity(amount)` is `amount`, `pick(first, second, takeFirst)` is `first` or `second`). This relies on the callee being generic in `Type`; a cast to `Type` inside it is caught by the caller's exit check at runtime.
- Everything else (calls to functions without a contract, `this`, `for...in`, `switch`, loops with `break` or `continue`, tuples, `Map` and `Set` contents) becomes a value the prover does not analyse, of its TypeScript type. A proof that depends on one is `CP200` with the values listed, also when only a hypothesis connects the value to the obligation (`prices.every(...)` comparing with a constant declared outside the function): a counterexample can rely on any value the hypotheses relate to it, so it is never `CP100`; a guard (`if (!Number.isFinite(value) || value < 0) throw ...`) makes it provable. An object or array the prover does not analyse (`JSON.parse(text) as Item`) passed where its fields have conditions is one `CP200`.

Obligations follow the declared type: every field of an object and every element of an array with a contract somewhere in it is proven, at returns, call-site arguments (each argument of a rest parameter is an element), annotated variables, default parameter values, field initializers, field writes (`counter.count = ...`), element writes (`prices[0] = ...`) and the elements `push`, `unshift`, `splice` and `fill` add. Assigning a longer `length` to such an array leaves holes, which are `undefined`, and is `CP200`. A value that can be `undefined` must be proven defined unless the place is optional.

Runtime checks follow the declared type too. Types of the project (type aliases, interfaces with what they extend, classes with their fields, parameter properties and methods), object type literals, `T[]`, `readonly T[]`, `Array<T>`, `ReadonlyArray<T>`, tuples of fixed length, unions, intersections, literal types, `null`, `undefined`, `Map`, `ReadonlyMap`, `Set`, `ReadonlySet`, function types and `object` are checked structurally; a recursive type gets a recursive check. The checks use operators only, with one exception: an array is accepted by `Array.isArray`, which the module captures once when it loads, so an object with only a `length` (`{ length: 0 }`) is rejected and a global patched later cannot weaken the check; then each element gets its check. A `Map` or `Set` is iterated with `entries()` or `values()`.

A function whose declared return type is `Promise<Type>` checks the value its promise resolves to: every `return value` becomes `return checkResolved(value, ...)`, a helper the module gets only when it needs it, which awaits the value and checks it with the check of `Type`. A value that breaks it rejects the promise with a `ContractViolation` that names the path (`contract NonNegative (Number.isFinite(value) && value >= 0) violated at itemFrom return value.price (src/main.ts:68): got -1`); a rejected promise stays rejected with its own reason. What changes: the function returns a new promise (an `async` function returns a new promise anyway, see [MDN, async function](https://developer.mozilla.org/en-US/docs/Web/JavaScript/Reference/Statements/async_function)), so a function that is not `async` no longer returns the very promise it built (`promise === resolvedLater(promise)` is false), a promise of a subclass or another thenable comes back as a plain `Promise`, and the value arrives later: the helper awaits it, which takes at least one more promise job. The helper calls no `then` method of a promise of this realm: `await` uses PromiseResolve(%Promise%, value), which returns such a promise itself, and PerformPromiseThen ([ECMAScript, Await and PromiseResolve](https://tc39.es/ecma262/multipage/control-abstraction-objects.html)). The entry checks of an `async` function run inside it, so a violation rejects its promise instead of throwing; those of a function that is not `async` throw.

Not covered yet: loops with `break`, `continue` or a label, `for...in` and `switch` (`CP200`), invariants that relate two numbers of a loop to each other or to the number of iterations when no library condition or loop condition expresses them (`CP200`), the order of a sorted array, `this` in methods (for the proofs an unanalysed value; ownership treats it as a parameter), tuples, `Map` and `Set` contents in proofs (their runtime checks run), generic types of the project and types declared outside the project (not checked structurally; `CP200` when a contract is inside one), index signatures and call signatures (`CP200` when they carry a contract; not checked at runtime), enums, accessors and private `#` fields (not checked), destructured parameters (no entry check), template literals (string concatenation with `+` is covered), `Number.isSafeInteger`, the cases of [Ownership](#ownership) listed under "Not covered and open questions", the promise forms listed above as not analysed (`CP200` when a proof depends on them), a contract inside `Promise` anywhere but the declared return type of a function (`const pending: Promise<NonNegative> = lookupPrice(price)`, a parameter or a field of type `Promise<NonNegative>`, `PromiseLike`, async generators: `CP200`), JSX attributes typed with contracts, and functions with contract parameters passed to code that calls them with unproven arguments (their entry check still runs).

Known limits:

- z3 strings count Unicode code points while JavaScript counts UTF-16 code units; emptiness and comparisons of lengths with integer literals are exact, other length arithmetic can differ for astral-plane characters.
- Field and element facts assume that every write to a field or array of a contract type is proven. Inside a function, a reference whose type does not keep the contract makes the facts unknown: TypeScript lets `const plain: { price: number } = item` alias an `Item` and `const numbers: number[] = prices` alias a `NonNegative[]`, so after such an alias (also a cast, a callee the plugin does not analyse, `delete`, or a nested function that uses the object other than by reading it) and the next write or call, the facts of the object, of what it contains and of the containers it was read from are unknown, and a proof that needs them is `CP200`; a borrowed parameter changed that way is also `CP200` where the function returns. Aliases made outside the function are ownership errors: a callback passed to a call together with an object it can change (also through an alias of a weaker type) is a second holder of the object (`CP403`), a borrowed object cannot move into a function that runs later (`CP402`), an object the function owns cannot be used after such a function captured it (`CP403`), and a callee cannot return what it borrows (`CP403`). A write the plugin does not see still breaks the facts until the next entry or exit check: by code of an excluded package, of the standard library or plain JavaScript that keeps a reference it was given, and through a module variable that holds an object a function also got as a parameter.

## Ownership

An object or array the prover has facts about must not change behind its back. Rule 7 makes sure there is one mutable holder at a time, like ownership in Rust:

- A parameter borrows its argument for the call. The function may read it, and change it when its type is not readonly, but the value must not outlive the call in another holder: it is not stored in a variable declared outside the function or in another object or array the function does not own and not returned (also not inside a new object or array, such as `{ items: [...cart.items, item] }`). Each of these is `CP403`. It also cannot move into a function that can run after the call returns (`CP402`, see below).
- `this` in a method, a constructor or an accessor is an implicit parameter with the same rules: it borrows the receiver, so `return this`, storing `this` where it outlives the call, passing it to an `Owned` parameter or capturing it in a function that runs later are errors, and `this.merge(this.items)` is `CP403` when the method can change its receiver. A this parameter declared `Owned` (`close(this: Owned<Counter>): Counter`) takes ownership: the method may return or store `this`, and the caller cannot use the receiver afterwards (`counter.close(); counter.count` is `CP401`).
- A parameter declared `Owned<T>` takes ownership. The function may store or return the value. The caller cannot use the variable it passed afterwards (`CP401`), also not after a branch that moved it or in the next iteration of a loop that moves it; assigning a new value to a `let` makes it usable again. Passing a part (`take(cart.items[0])`) moves the variable it is a part of. Only a value the function owns can be moved: a variable it declares or an `Owned` parameter. Moving a borrowed parameter or a part of one, a variable declared outside the function, or a variable a nested function that can run later has captured is `CP402`.
- The marker is written once, in the function's own signature, on the type annotation of a parameter (also the this parameter). `Owned` anywhere else is `CP404`: in the type of a variable, a return type, a field, a type alias, or inside the type of a parameter (`items: Owned<Item>[]`). A value the function creates (a literal, the result of a call) is owned by it. Storing a value the function owns where it outlives the call (a variable declared outside the function, a field or an element of an object it does not own) moves it, like passing it to an `Owned` parameter. A local alias (`const alias = item`) and an object or array literal holding a value do not move it: they are the function's own references.
- Two arguments of one call that share a holder are `CP403` when a parameter of the callee can change them (`emptyBoth(cart, cart.items)`, or `change(item, (): void => { alias.price = -1; })` where `alias` holds `item`): the callee would hold the same value twice, once mutably. A function passed as an argument holds what it captures. Two deeply readonly parameters may get the same value.
- Values passed into or returned from a package listed in `exclude`, and into the standard library, need no marker: those calls are not analysed, and what an excluded package returns is not tracked. The arguments of such a call are exposed as before: the facts that depend on them are unknown after it. `push`, `unshift`, `splice` and `fill` store their arguments in the array they are called on, so a borrowed value pushed into another object is `CP403`.
- The part of an `async` function after an `await` runs after the function returned its promise, when the caller can use what it lent again: it is a function that runs later. A mutable value the function borrows (a parameter without `Owned`, `this` of a method) used after an `await`, also through an alias or in a later iteration of a loop, cannot move into it (`CP402`, `cart cannot be moved into the part of addLater after the await at src/main.ts:15, which runs after addLater returns: cart is a parameter without Owned`). An `Owned` parameter, a value the function creates and a deeply readonly parameter may be used after an `await`, and a borrowed parameter before the first one. A nested `async` function that awaits can run later wherever it is written, also when it is called right there or passed to an array method (`prices.forEach(async (price: NonNegative): Promise<void> => { ... })`), so it holds what it captures, as below; the whole function counts, also what it uses before its first `await`.
- A function that can run after the call returns (passed to `setTimeout`, `.then`, `addEventListener`, a React effect or any other callee that is not an array method of the standard library, returned, or stored) is a holder of the mutable objects and arrays it captures. A value the function owns moves into it: using, returning or storing the value afterwards is a second holder (`CP403`), also a second such function capturing it and the next iteration of a loop. Example: `const cart: Cart = { items: [] }; setTimeout((): void => { cart.items.push(line); }, 0); return cart;` is `CP403`; without `return cart` the cart moves into the function and the build passes. A value the function does not own (a borrowed parameter, `this` of a method) cannot move into it (`CP402`). Inside the function that runs later, what it captured by a move is its own: it may change it and store one captured value in another, but not move it out, store it elsewhere or return it, because it may run more than once. A callback of an array method (`items.filter((item: Item): boolean => ...)`), a function called where it is written, and a local function that is only ever called run during the call and hold nothing afterwards.

Ownership applies to every value that can be a mutable object or array, whether or not its type has a library contract: `string[]`, `{ name: string }`, a class, a type the plugin does not resolve (a type parameter, a type declared outside the project, `unknown`). Its TypeScript type is a condition the prover relies on, like a contract. So `function first<Type>(value: Type): Type { return value; }` is `CP403` for a borrowed `value`, and is written with `value: Owned<Type>`. Numbers, strings, booleans and functions have no holder, and neither has a deeply readonly object or array (every field readonly, every array `readonly`, all the way down): nobody can change it. Variables of the standard library and of packages (`document`, `window`) belong to code the plugin does not analyse, like the values such code returns.

### What the prover gains

Ownership proves that a callee is the only code that can change what it borrows during the call. When the callee changes nothing but its own parameters whose types are not readonly (every write in it goes through such a parameter or a value it created, and it calls only `Math` and `Number` builtins, array methods, standard library constructors and functions for which the same holds; a recursive call does not count):

- An argument passed to a deeply readonly parameter (every field readonly, every array `readonly`, all the way down) keeps every fact the caller had: `record(log, item)` with `view: { readonly price: NonNegative }` leaves `item.price` as it was. Without ownership this proof is `CP200`, because another holder could have changed the object (`TestReadonlyBorrowKeepsFactsOnlyWithOwnership`).
- An argument passed to another parameter has, right after the call, exactly the declared type of that parameter: what the callee guarantees when it returns. A stronger type gives the caller new facts (`discount(target: Item)` makes `item.price` `NonNegative` for a caller that declared it a `number`); a weaker type takes them away, and a disproof is then `CP100` with the value `item.price after breakPrice(...)`. Facts from before the call are gone either way.
- A borrowed parameter changed through a reference whose type does not keep its conditions (a weaker variable, a cast, a weaker parameter of a callee) must have its declared type again where the function returns: its caller relies on it. That is an obligation named `parameter item.price of f when it returns`; it is `CP200` when the change went through a weaker variable and `CP100` when the type of a callee's parameter allows a counterexample.

Calls the prover cannot see into keep the behaviour without ownership: a mutable field or array is read again after the call with its declared conditions.

### A step-by-step example

1. A cart function returns a new cart with the lines of the old one and a new line:

   ```ts
   export function addItem(cart: Cart, item: Item): Cart {
     return { items: [...cart.items, item] };
   }
   ```

2. `npx ttsc check` reports that the borrowed values outlive the call in the new cart:

   ```text
   src/cart.ts:10:10 - error TS403: [CP403] { items: [...cart.items, item] } is returned: cart is a parameter without Owned; item is a parameter without Owned.
     at:          src/cart.ts:10
     function:    addItem
     suggestion:  declare the parameter as Owned to take ownership, or return a new object with the same fields
   ```

   Whoever still held `cart` or `item` could change the lines of the new cart, and the facts proven about it would no longer hold.

3. `addItem` takes ownership of both: `export function addItem(cart: Owned<Cart>, item: Owned<Item>): Cart`. Now the caller that keeps reading `item` is reported:

   ```text
   src/cart.ts:16:34 - error TS401: [CP401] item is used after it was moved into parameter item of addItem at src/cart.ts:15.
     at:          src/cart.ts:16
     function:    checkout
     suggestion:  use the value the callee returns, or pass a new value instead of item
   ```

4. The caller reads the line through the cart it got back (`cart.items[0].price`), or reads what it needs before the call, as the `node-cli` example does with the label of the line. The build passes, and nobody else holds the lines of the new cart.

### Not covered and open questions

- A function written as an argument of a function of the project (`run(item, (): void => use(item))`) keeps the rule it had before functions that run later became holders: it counts as escaping when it captures a borrowed value (`CP403`), even when the callee only calls it during the call, and a value the function owns that it captures does not move: callback parameters have no borrow marker yet.
- A function that runs later and captures a variable declared outside the function it is written in (a module variable) is not reported: every function of the module reaches that variable anyway, as in the open question below.
- A callback whose parameter is `Owned` and which an array method of the standard library calls with the elements of a borrowed array is not checked against what it gets.
- Lending a value held by a variable declared outside the function (a module variable) to a mutable parameter is allowed. The prover then keeps no facts across that call: a callee could reach the same object through the variable.
- Two disjoint parts of one value passed together (`swap(cart.first, cart.second)`) count as sharing a holder.
- A getter or setter that runs code on a field read is not seen by the summary of a callee.
- JSX attributes are not ownership positions: a borrowed value passed as a property of an element is not reported.

## Development

```sh
npm ci
npm run solvers:build  # the z3 5.5.0 platform packages, built from the pinned wheels, SHA-256 verified
npm test             # Go unit tests, script tests, fixture tests, renaming test, bundled solver test, example projects; npm test -- fixtures runs one kind
npm run lint:go      # golangci-lint 2.16.0, every linter enabled
npm run lint:ts      # Oxlint 1.98.0, type-aware, every category and eslint-plugin-unicorn
npm run format       # Oxfmt 0.83.0 formats the repository; npm run format:check only checks it
```

Both linters report zero findings, the format check reports no file to format, and the CI on GitHub Actions fails otherwise. Their configurations (`.golangci.yml`, `.oxlintrc.json`) enable everything; a rule is turned off only where it contradicts a project rule or another enabled rule, with the reason next to it.

[docs/coverage.md](docs/coverage.md) lists every construct of TypeScript probed so far with its status (proven, CP200, checked at runtime only, or a known hole), a link to its probe and the planned approach; `npm test` fails when it disagrees with the probes. Fixtures live in `tests/fixtures/<name>` with an `expect.json` (diagnostic codes and lines, exit codes, runtime calls against the emitted JavaScript). Example projects (plain TypeScript CLI, vanilla Vite, React, Next.js with a backend route) live in [`examples/`](examples/README.md); bundlers run the plugin through `@ttsc/unplugin`. See `AGENTS.md` for the conventions.
