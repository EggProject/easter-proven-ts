# AGENTS.md

Conventions that are not readable from the code.

## Rules

* No abbreviation and no shortening. Identifiers are written out in full (`configuration`, `context`, `diagnostic`, not `cfg`, `ctx`, `diag`), except names fixed by external APIs or the language. Documentation, diagnostics, error messages, reports and commit messages are complete: never summarized, truncated or replaced by a shorter version of themselves.
* Code, comments and docs are in English. No em dashes anywhere.

## Pinned versions

* `typescript` 7.1.2 and `ttsc` 0.41.1, pinned exactly in `package.json`. ttsc 0.41 requires TypeScript 7.1 or newer. The plugin imports only ttsc driver and shim APIs (`github.com/samchon/ttsc/packages/ttsc/driver`, `github.com/microsoft/typescript-go/shim/...`), never TypeScript internals; shim symbols move between TypeScript minors (for example `property.Name` became a method in 7.1).
* z3 4.13.4, taken from the `z3-solver` 4.13.4.0 manylinux x86_64 wheel on PyPI. `scripts/install-z3.mjs` pins the wheel URL, the wheel SHA-256 (also published by PyPI) and the SHA-256 of the extracted `z3` binary. Upgrading z3 means updating all three and re-running `npm test`: proofs and counterexamples can change between solver versions.
* Go: the plugin is built by ttsc's bundled Go toolchain (`node_modules/@ttsc/<platform>/bin/go`). Tests use the same toolchain through `scripts/go-environment.mjs`, which writes a `go.work` mirroring the workspace ttsc generates. `go.work` is generated and ignored.

## Why z3 is a binary over stdin, never cgo

The z3 Go binding needs cgo. ttsc builds plugins with `CGO_ENABLED=0`, and the binding is then silently dropped. The plugin therefore runs the pinned `z3` binary as a child process and talks SMT-LIB2 over stdin (`smt/solver.go`). Each obligation is one process with a deterministic resource limit (`rlimit`), never a wall-clock timeout, so the same input gives the same answer on every machine.

## Why numbers are Float64 in SMT

JavaScript numbers are IEEE 754 binary64. Over the reals z3 proves facts that are false in JavaScript, for example `(a + b) - b === a` (see `TestRealsWouldWronglyProveAddSub`). Numbers are encoded as `(_ FloatingPoint 11 53)` with round-to-nearest-even; literals are encoded by their exact bit pattern; `Math` builtins are encoded with their ECMAScript semantics and tested against node (`TestMathBuiltinsMatchNode`). Never introduce a Real or Int encoding of JavaScript numbers. The only Int use is `str.len` compared with an integer literal, which is exact.

## Why predicates are never emitted verbatim

A predicate string copied into JavaScript is code injection: `"x > 0 || (globalThis.pwned = 1, true)"` ran arbitrary code in an early prototype. Conditions are parsed with a whitelisted grammar (`predicate/predicate.go`) into an AST; the SMT formula, the runtime check and the message text are all generated from that AST. Messages embed the canonical rendering of the AST as a JSON-escaped string literal. Generated runtime checks use operators only (no `Number`, `Math`, `Array.isArray` or other globals), so patched globals cannot weaken them: an array is accepted by a whole-number `length` and the checks of its elements. Field names reach the output only as JSON-escaped string literals (`checked["price"]`). The only methods a check calls are `entries()` of a `Map` and `values()` of a `Set`, which it cannot iterate otherwise. Any extension of the grammar needs a rejection test in `TestParseRejectsInjection`.

## Contracts are plain aliases

The library types are plain aliases of `number` and `string` (`Contract<Base, Condition> = Base`). Branded or intersection types are not used: that was a TypeScript-level workaround the project owner rejected. TypeScript 7 drops the alias of a primitive type everywhere (`getDeclaredTypeOfTypeAlias` returns the shared `number` type), so the checker cannot tell a `NonNegative` from a `number`. The plugin tracks conditions itself: it resolves annotations to library declarations and propagates facts through the prover (`analyze/prove.go`, `analyze/calls.go`).

## The prover

* Every declared type resolves to a `shape` (`analyze/shapes.go`): a scalar (library contract or bare primitive), a literal, an object with its fields (type literals, type aliases, interfaces with what they extend, classes with fields, parameter properties and methods), an array, a tuple, a union, an intersection, a `Map` or a `Set`. A type the plugin cannot check (`Promise`, a generic type of the project, an index signature) with a contract inside is `shapeUnsupported`, reported as `CP200`. Types declared outside the project and type parameters ask for no check. The same shape drives the runtime check (`analyze/checks.go`) and the obligations (`analyze/obligations.go`).
* Every function body, field initializer, class static block and module top level is executed symbolically. Obligations follow the declared shape: returns, call-site arguments (each argument of a rest parameter is an element), variables, default values, field initializers, field and element writes, and the elements `push`, `unshift`, `splice` and `fill` add; an object is proven field by field and an array element by element (`obligateShape`).
* Facts are hypotheses for z3, never a separate entailment engine: z3 decides every implication. Propagation only keeps terms (a `let` holds its current term, a generic result is one of its `Type` arguments, a literal element is one of the listed values, a field of a checked object is a constant with the field's condition). The one shortcut is the end of a recursive type: a checked object of a shape whose obligations are already being recorded adds none (`obligating`).
* A value (`analyze/values.go`) is a term, an object (`objectValue`: a literal with its fields, a checked object whose fields are read lazily with their conditions, or two objects chosen by a condition) or an array (`arrayHandle` with an `arraySnapshot`: its length, its listed parts or how to make an arbitrary element, and its quantified facts). `absent` is the condition under which a value is `undefined`; an obligation must prove it false unless the place is optional.
* Mutation is tracked with `epoch`, which every call, write, loop and unknown construct advances. A readonly field and a readonly array keep their values; a mutable field and a mutable array are read again in a new epoch. An object or array literal stored in a binding that `scanScope` sees mentioned other than by reads keeps only its declared type after the next epoch (`bound`).
* Array methods (`analyze/arrayoperations.go`): `map`, `filter` and `flatMap` make arrays whose elements are derived from an arbitrary element of the source; `every`, `some`, `find` and `includes` are quantifiers, instantiated for every element read (before or after the call), for every listed element of a literal, and Skolemized with a witness element for the opposite case. A witness or derived element is an element only under its own condition (`elementWhen`), so facts never constrain an element that does not exist. A callback is inlined only when it is one expression or one `return`; otherwise its declared return type gives the facts, and `every`, `some` and `find` are unknown.
* Anything not modelled becomes an opaque value of its TypeScript type (`opaqueOf`). A disproof that mentions an opaque value is `CP200`, not `CP100`. Never return a known value for something not modelled.
* `havoc` makes a binding unknown when code may run any number of times (loops) or stop at any point (`try`). A `let` assigned in a nested function is unknown at every read.

## Why arrays are not SMT sequences or arrays

The decided mapping of `map` was `seq.map`. With the pinned z3 4.13.4, `seq.map` over a Float64 lambda answers unknown (rlimit exhausted) even for `x / 2` of non-negative elements, while the same query over Int is proven at once. Any sequence, array, integer or datatype term in a query also raises the cost of a trivial Float64 proof from about 0.25 million to about 9 million rlimit. The prover therefore keeps arrays and objects in Go: an element is a constant with the facts of the element type, `map` relates each element of the result to the element of the source at the same position, and the quantifiers are instantiated at the elements the function reads. Every query stays quantifier-free Float64, string and boolean logic.

## Determinism

A build result is a function of the program's meaning, never of its identifier names or of the run. z3 answers differently for the same formula under other symbol names: in `cp200-unsupported`, renaming `quantity` to `units` turned a disproof into an exhausted rlimit.

* No source text other than literals reaches a query. `freshVariable` (`analyze/prove.go`) names every constant `variable0`, `variable1` and so on in creation order. Source names live beside the terms, for messages only: `Observed.Label`, `opaqueValue.what`, `hypothesisText`. A mention of a constant is a whole symbol (`mentions` in `analyze/report.go`): `variable1` is not mentioned by `variable12`.
* Nothing that creates constants iterates a Go map: `havoc` visits bindings in declaration order (`inDeclarationOrder`), obligations visit fields in declaration order (`shape.fields`) and literal fields in source order (`objectValue.literal`). A new loop over a map that declares constants or adds hypotheses must sort first.
* `Solver.Script` sets `smt.random_seed` and `sat.random_seed` to 0 (their defaults, see `z3 -pm:smt` and `z3 -pm:sat`); with `rlimit` and the pinned binary the same query gives the same answer.
* `TestQueriesAreIndependentOfSourceNames` (also with field and type names renamed), `TestQueriesAreTheSameOnEveryRun` and `TestOpaqueValueIsMatchedAsAWholeSymbol` (`analyze/determinism_test.go`) and `tests/renaming.test.mjs` (a parameter in `cp200-unsupported`, a field in `objects-wrong`) fail when one of these breaks. Never fix a rename-dependent result by choosing another name in a test input.

## Fail closed

Every construct the prover does not understand is an unknown value, so the obligations that depend on it are `CP200`. Do not add a case that skips an obligation or assumes a fact without a proof or a runtime check. A missing z3 is `CP900` when a proof is needed.

## Lint

Both linters are part of `npm run ci` and of the workflow, and report zero findings. A rule is turned off only where it contradicts an owner rule or another enabled rule, with the reason next to it in the configuration. A suppression comment names one rule and gives its reason; `git grep -n -E "nolint|oxlint-disable|eslint-disable"` lists all of them.

* Go: golangci-lint 2.16.0 (`npm run lint:go`, configuration `.golangci.yml`), pinned with its SHA-256 in `scripts/install-golangci-lint.mjs`. Every linter, every check of staticcheck, gocritic and govet, and every rule of revive (`enable-all-rules`) is enabled (`linters.default: all`). lll and revive `line-length-limit` both allow 120 columns with a tab counted as four, as golines counts. revive `add-constant` allows no literal outside a constant declaration, not even 0 and 1: every number and every string used three times is a constant with a full-word name that says what it is (`emptyLength`, `firstArgument`, `doubleBits`). `forbidigo` carries the abbreviation deny list (the default replacements of eslint-plugin-unicorn plus Go ones). Error values are types named `<What>Error` (`ConditionError`, `OptionError`); package-level sentinel error variables are not used, because errname would require the `Err` prefix, an abbreviation. A `//nolint` needs a specific linter and a reason (nolintlint).
* TypeScript and JavaScript: Oxlint 1.98.0 with oxlint-tsgolint 7.1.2000 (type-aware rules and TypeScript diagnostics on TypeScript 7) and eslint-plugin-unicorn 81.0.2 as a JavaScript plugin (`npm run lint:ts`, configuration `.oxlintrc.json`, versions pinned in `package.json`). Every category and every built-in plugin that applies is an error, and every rule of eslint-plugin-unicorn that Oxlint lacks runs as `unicorn-js/...`; `tests/scripts.test.mjs` fails when a rule of a newer eslint-plugin-unicorn is not configured. `unicorn-js/name-replacements` checks variables, properties and file names for abbreviations. TypeScript files carry no JSDoc types (the `jsdoc/require-*-type` rules are off for `.ts` and `.tsx`): their explicit annotations are the types, and a JSDoc copy could drift. `jsdoc-js/no-types` (eslint-plugin-jsdoc 65.7.2 as a JavaScript plugin, because Oxlint has no native `jsdoc/no-types`) makes a JSDoc type in a `.ts` or `.tsx` file an error; `tests/scripts.test.mjs` shows it catches one. JavaScript files keep JSDoc types, which `checkJs` checks. `no-magic-numbers` runs with its defaults: a number is a constant whose full-word name says what it is (`lowestPrice`, `EMPTY_LENGTH`), never a placeholder. The root `tsconfig.json` gives the scripts, tests and example build files their types (JSDoc, `checkJs`); the examples use their own. `scripts/lint-ts.mjs` installs an example's dependencies first when they are missing, because the type-aware rules need them.
* typescript-eslint is not used: 8.76.0 declares the peer dependency `typescript >=4.8.4 <6.1.0`, which conflicts with the pinned TypeScript 7.1.2.
* Lint rules and the prover: the prover models `+` on strings but not template literals, `Number.isInteger` but not `Number.isSafeInteger`, and treats constants declared outside a function as unknown values. In code with contracts a named constant is therefore declared inside the function (`const centsPerUnit = 100;`), and the few places where a rule asks for an unmodelled form carry a suppression that says so.

## Tests

* Before every `git push`, run `npm run ci` and push only when it passes. It runs locally exactly what `.github/workflows/ci.yml` runs (`npm ci`, `npm run z3:install`, `npm run lint:go`, `npm test`, `npm run lint:ts`; the list is `scripts/ci-steps.mjs`, and `tests/scripts.test.mjs` fails when it differs from the workflow) with `CI=true`, so a missing tool fails instead of skipping. The repository has no GitHub Actions minutes, so the local run is the CI.
* `npm test` runs every test (`scripts/test.mjs`): Go unit tests, the tests of the scripts, the fixtures, the renaming test and the examples. In CI (`CI` or `GITHUB_ACTIONS` set) a missing tool fails; locally it skips with a notice.
* The scripts and tests are asynchronous Node.js modules; `scripts/child-process.mjs` runs every child process. Tests import scripts through the package import `#scripts/...`.
* Go unit tests live next to the code; external tools come from `internal/testenvironment`. `TestEmittedHelperUsesOnlyFullWords` (`analyze/emitted_names_test.go`) fails when an identifier of the emitted runtime helper is not an allowed full word.
* Fixtures: `tests/fixtures/<name>/` with `expect.json`. The diagnostic list is exact (code, file, line).
* Every bug fix gets a regression test that fails without the fix.
