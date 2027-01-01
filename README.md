# easter-proven-ts

A [ttsc](https://github.com/samchon/ttsc) plugin for TypeScript 7 that **proves function contracts at compile time** with the z3 SMT solver and **emits the same checks at runtime**.

```ts
import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function applyDiscount(
  total: PositiveOrZeroNumber,
  discount: PositiveOrZeroNumber,
): PositiveOrZeroNumber {
  return total - discount;
}
```

```text
src/discount.ts:7:10 - error TS100: [CP100] Contract violated: return value of applyDiscount can break PositiveOrZeroNumber (Number.isFinite(value) && value >= 0).
  at:              src/discount.ts:7
  hypotheses:      total: PositiveOrZeroNumber (Number.isFinite(value) && value >= 0); discount: PositiveOrZeroNumber (Number.isFinite(value) && value >= 0)
  counterexample:  total = 0, discount = 22647.95542553156 => returns -22647.95542553156
```

The fixed version (`return discount >= total ? 0 : total - discount;`) builds, and the emitted JavaScript still checks every parameter on entry and every return value on exit:

```js
function applyDiscount(total, discount) {
  __easterProvenTs_6f1381be__check(
    total,
    __easterProvenTs_6f1381be_PositiveOrZeroNumber,
    "applyDiscount parameter total",
    "src/discount.ts:4",
  );
  __easterProvenTs_6f1381be__check(
    discount,
    __easterProvenTs_6f1381be_PositiveOrZeroNumber,
    "applyDiscount parameter discount",
    "src/discount.ts:5",
  );
  return __easterProvenTs_6f1381be__check(
    discount >= total ? 0 : total - discount,
    __easterProvenTs_6f1381be_PositiveOrZeroNumber,
    "applyDiscount return value",
    "src/discount.ts:7",
  );
}
```

`applyDiscount(-1, 0)` throws `ContractViolation: [easter-proven-ts] contract PositiveOrZeroNumber (Number.isFinite(value) && value >= 0) violated at applyDiscount parameter total (src/discount.ts:4): got -1`.

Objects and arrays are built from the library types, proven field by field and element by element, and checked the same way at runtime:

```ts
import type {
  NonEmptyString,
  PositiveInteger,
  PositiveOrZeroNumber,
} from "@easter-proven-ts/types";

type Item = {
  readonly sku: NonEmptyString;
  readonly price: PositiveOrZeroNumber;
  readonly quantity: PositiveInteger;
};

interface Cart {
  readonly items: readonly Item[];
}

export function addItem(cart: Cart, item: Item): Cart {
  return { items: [...cart.items, { ...item, quantity: item.quantity - 1 }] };
}
```

```text
src/cart.ts:18:10 - error TS100: [CP100] Contract violated: return value.items[].quantity of addItem can break PositiveInteger (Number.isInteger(value) && value > 0 && value <= 9007199254740991).
  counterexample:  cart.items.length = 0, item.sku = "\uffff", item.price = 0, item.quantity = 1, cart.items[].sku = "\ufffe", cart.items[].price = 5.304989477e-315, cart.items[].quantity = 335544320 => returns.items[].quantity 0
```

With `{ items: [...cart.items, item] }` it builds, and `addItem({ items: [{ sku: "tea", price: -1, quantity: 1 }] }, item)` throws `... violated at addItem parameter cart.items[0].price (src/cart.ts:17): got -1`.

Status: numbers, strings and booleans, objects, classes and arrays built from them, function contracts, call sites, annotated variables and field and element writes, with facts propagated through locals, fields, elements, calls, generics and the array methods `map`, `filter`, `flatMap`, `every`, `some`, `find` and `includes`, loops, `reduce` and sorting, and ownership, inferred from the bodies of the functions: one mutable holder at a time, so a fact proven about an object cannot be broken by another holder. See [How the proof works](docs/wiki/How-the-Proof-Works.md) and [What is proven](docs/wiki/What-Is-Proven.md).

## Rules

1. Every function (declarations, methods, accessors, constructors, and function or arrow expressions, including inline callbacks, exported or not) has explicit parameter types and an explicit return type.
2. Contracts are declared only in `@easter-proven-ts/types`. Application code uses the type names; it never writes conditions.
3. Numbers are IEEE 754 binary64, exactly like JavaScript (NaN, Infinity, -0 and rounding included).
4. Everything that can be proven at build time is proven with z3: every `return` of a function whose return type has a contract anywhere in it, every argument passed to such a parameter, every value stored in a variable, field or array element declared with such a type, also by a pattern, in the condition of a loop, in the initial value of a field or through a second name, in every function, callback and at the top level of every module. An object is proven field by field and an array element by element, nested ones too. A disproof fails the build with `CP100` and a counterexample. If the proof is undecided (resource limit, nonlinear arithmetic, or a value the prover does not analyse, such as `Number(input.value)` without a guard) the build also fails, with `CP200`. One proof may stay open: whether an awaited `Promise` settles. Each `await`, and each `yield` and `return` at which an async generator waits for a `Promise`, is the warning `CP201`, and the build does not fail for it.
5. Every declared type is also checked at runtime: on entry for each parameter and on exit for each return value, in every function. A library contract checks its base type and its condition; a bare `number`, `string` or `boolean` checks its `typeof`. Objects, classes, arrays, tuples, unions, literal types, `Map` and `Set` are checked structurally: every field, element, member, key and value gets the check of its own type, and a violation names the path of the part that breaks it (`cart.items[1].price`). [What is proven](docs/wiki/What-Is-Proven.md#wrong-programs-that-pass) says where the known forms that rules 4 and 5 do not reach today are listed.
6. Calls into packages listed in `exclude` are not analysed.
7. Ownership: no type marks who holds an object. The plugin reads from the body of every function what it does with its parameters and with `this`: a value that is only read or changed is borrowed for the call, and one that is stored where it outlives the call is given away, so the caller cannot use the variable afterwards. A function that runs later holds what it captures. A function whose body is not visible borrows its arguments, unless a function that can stand there changes or keeps such an object under a type that lacks one of its conditions. See [One owner at a time](docs/wiki/One-Owner-at-a-Time.md).

Work that is endless on purpose, such as the main loop of a server, is written with the function `runForever` of `@easter-proven-ts/types`; [Work without an end](https://github.com/EggProject/easter-proven-ts/wiki/Work-Without-an-End) describes it.

Bare `number` and `string` are allowed in signatures: a value read from an input or a request is a plain string or number. A bare type carries no condition beyond its `typeof`.

## Install

The packages are not published to npm yet. Each version is a [release on GitHub](https://github.com/EggProject/easter-proven-ts/releases) with its notes; the skill [release](.agents/skills/release/SKILL.md) describes how it is made. Use the packages from this repository (the examples do this with `file:` dependencies):

```jsonc
// package.json
"devDependencies": {
  "@easter-proven-ts/plugin": "file:../path/to/packages/plugin",
  "@easter-proven-ts/types": "file:../path/to/packages/types",
  "ttsc": "0.41.2",
  "typescript": "7.1.2"
}
```

A program that calls `runForever` loads `@easter-proven-ts/types` when it runs, so without a bundler that package belongs into `dependencies`.

The plugin ships its own z3 (5.5.0) in one package per platform, the way ttsc ships its compiler: `@easter-proven-ts/z3-linux-x64`, `-linux-arm64`, `-darwin-x64`, `-darwin-arm64` and `-win32-x64` are optional dependencies of the plugin, and npm installs the one whose `os` and `cpu` match the machine. Each holds the `z3` binary of the `z3-solver` 5.5.0.0 wheel on PyPI and z3's MIT licence; the Windows package also holds the Microsoft Visual C++ runtime libraries `z3.exe` loads, from the same wheel. The Linux binaries need glibc 2.27 (x64) or 2.38 (arm64), the macOS ones macOS 13.

At every run the plugin finds its platform package the way Node resolves a dependency of `@easter-proven-ts/plugin`, and checks the SHA-256 of every file in it against the digests compiled into the plugin (`packages/plugin/go/solvers/binaries.json`). A missing package, a missing file or a file with another digest stops the build with `CP900`. The plugin runs a private copy of the package, written into a new directory only the user who runs the build can open while its bytes are hashed, so a file swapped after the check is never run; the copy is removed after the analysis. z3 runs with an empty environment. Nothing else chooses the solver: there is no option for it, and the plugin reads no environment variable and never looks for `z3` on `PATH`, so no setting in a project can make the plugin run a solver that, for example, answers `unsat` to everything.

From a checkout of this repository, `npm ci` and `npm run solvers:build` install the platform packages; the plugin, used through a `file:` dependency, finds them in the `node_modules` of the checkout.

[Getting started](docs/wiki/Getting-Started.md) has the entry in `tsconfig.json`, the commands and a check that the plugin runs.

## Documentation

The wiki is where the knowledge about the code is stored. It is written for AI agents: those that write or repair code checked by the plugin, and those that work on the plugin itself. Its pages are in [docs/wiki](docs/wiki/Home.md), and a merge that changes them publishes them to the [wiki of the repository](https://github.com/EggProject/easter-proven-ts/wiki).

| Page                                                                  | Question                                                                                                                                      |
| --------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------- |
| [Getting started](docs/wiki/Getting-Started.md)                       | How is the plugin configured, and how do I see that it runs?                                                                                  |
| [Types and conditions](docs/wiki/Types-and-Conditions.md)             | Which types does `@easter-proven-ts/types` export, and what do they promise?                                                                  |
| [Reading an error](docs/wiki/Reading-an-Error.md)                     | What does a code mean, and what repairs it? `CP001`, `CP002`, `CP020`, `CP100`, `CP200`, `CP201`, `CP300`, `CP401`, `CP402`, `CP403`, `CP900` |
| [Data from outside](docs/wiki/Data-from-Outside.md)                   | How does a value from a form, JSON or a service get a condition?                                                                              |
| [Use it in your project](docs/wiki/Use-It-in-Your-Project.md)         | How does it run with Node.js, Vite, React and Next.js?                                                                                        |
| [What is proven](docs/wiki/What-Is-Proven.md)                         | What does a green build show, and where are the known defects listed?                                                                         |
| [How the proof works](docs/wiki/How-the-Proof-Works.md)               | Which facts does the prover keep, and which does it drop?                                                                                     |
| [One owner at a time](docs/wiki/One-Owner-at-a-Time.md)               | Who may change, keep or return an object?                                                                                                     |
| [Safeguards](docs/wiki/Safeguards.md)                                 | What does the option `exclude` do, and which moves only hide an error?                                                                        |
| [Speed](docs/wiki/Speed.md)                                           | Why does a check take long?                                                                                                                   |
| [Contributing](docs/wiki/Contributing.md)                             | What does a report about the plugin need?                                                                                                     |
| [Inside the plugin](docs/wiki/Inside-the-Plugin.md)                   | Which part of the plugin does what, and in which order?                                                                                       |
| [Inside the solver](docs/wiki/Inside-the-Solver.md)                   | How is z3 found, checked, run and asked?                                                                                                      |
| [Inside the prover](docs/wiki/Inside-the-Prover.md)                   | How does the prover execute a function, and what does it keep?                                                                                |
| [Inside the ownership rules](docs/wiki/Inside-the-Ownership-Rules.md) | How does the plugin find a second holder of an object?                                                                                        |

## Development

```sh
npm ci
npm run solvers:build  # the z3 5.5.0 platform packages, built from the pinned wheels, SHA-256 verified
npm test             # the tests that the change affects, of these: Go unit tests, script tests, fixture tests, renaming test, bundled solver test, example projects; npm test -- fixtures runs one kind
npm test -- --all    # every test
npm run lint:go      # golangci-lint 2.16.0, every linter enabled; it has to be on PATH, see below
npm run lint:ts      # Oxlint 1.99.0, type-aware, every category and eslint-plugin-unicorn
npm run format       # Oxfmt 0.84.0 formats the repository; npm run format:check only checks it
```

`npm run container` runs `npm test` in a Linux container. The computer needs Docker, and Node.js with npm; it does not need Go, z3, the linters or the installed packages (`npm ci`). `npm run container -- <command>` runs another command, for example `npm run container -- npm run lint:go`. The container works on a copy of the checkout: it writes nothing into it. The copy has no history of Git, so `npm test` runs every test there. `npm run container:clean` removes the container, the images, the volume with the packages and caches, and the builder of this checkout, also after a failed or interrupted run. Run it before you remove a worktree: the names come from the path of the checkout. The image `moby/buildkit`, which buildx pulls for the builder, stays, because other builders of the computer can use it. Without Docker, `scripts/setup.sh` installs the same tools into the folder `.tools` of the checkout on Linux (x64 and arm64).

```mermaid
flowchart LR
  A["npm run container"] --> B["Build the image, with a builder of this checkout"]
  B --> C["Copy the checkout into the volume"]
  C --> D["scripts/setup.sh: mise, and with it Node.js and golangci-lint; npm packages; z3 package of this platform"]
  D --> E["Run the command"]
  E --> F["npm run container:clean removes what was made for this checkout"]
```

[mise.toml](mise.toml) names the versions of Node.js and golangci-lint, and [mise.lock](mise.lock) their digests. The CI, the container and `scripts/setup.sh` install them with [mise](https://mise.jdx.dev). On a computer that has mise, `mise install` does the same; without it, another way to install the same versions is as good, and a wrong version of golangci-lint is refused.

`npm ci` also installs the hook of [`lefthook.yml`](lefthook.yml) into the Git folder, which all worktrees of the clone share. It stops a `git commit` that changes the code of the plugin when its message names no source of a web search (the message of the hook says what to add), and one whose staged changes or message contain the path of a home folder ([the wiki](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Plugin#paths-of-home-folders) says what it does not check, where else the path is looked for, and what to do when the hook does not find lefthook).

`npm test` and the CI run the tests and the checks with [Turborepo](https://turborepo.dev/docs), which selects them by the files that a change touches and takes a stored result where there is one; [docs/ci.md](docs/ci.md) describes how, and how each run proves the selection. The results are stored in the folder `.turbo` of the checkout. Nothing else is needed.

Whoever has access to the cache server of the project can also use the results that are stored there. The variables `TURBO_API`, `TURBO_TOKEN`, `TURBO_TEAM` and `TURBO_REMOTE_CACHE_SIGNATURE_KEY` stand in no file of the repository. Load them for the one command, from a file outside of the checkout or from a password manager, and with a token that only reads:

```sh
( set -a; . "<file with the variables>"; TURBO_CACHE=local:rw,remote:r npm test )
```

`turbo login` and `turbo link` are not used: they are for the server of Vercel.

Both linters report zero findings, the format check reports no file to format, and the CI on GitHub Actions fails otherwise. Their configurations (`.golangci.yml`, `.oxlintrc.json`) enable everything; a rule is turned off only where it contradicts a project rule or another enabled rule, with the reason next to it.

[docs/coverage.md](docs/coverage.md) leads to the lists, one per topic, of every construct of TypeScript probed so far with its status (proven, CP200, checked at runtime only, or a known hole), a link to its probe and the planned approach; `npm test` fails when they disagree with the probes. Fixtures live in `tests/fixtures/<name>` with an `expect.json` (diagnostic codes and lines, exit codes, runtime calls against the emitted JavaScript). Example projects (plain TypeScript CLI, vanilla Vite, React, Next.js with a backend route) live in [`examples/`](examples/README.md); bundlers run the plugin through `@ttsc/unplugin`. [AGENTS.md](AGENTS.md) has the rules for work on this repository.
