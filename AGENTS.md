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

A predicate string copied into JavaScript is code injection: `"x > 0 || (globalThis.pwned = 1, true)"` ran arbitrary code in an early prototype. Conditions are parsed with a whitelisted grammar (`predicate/predicate.go`) into an AST; the SMT formula, the runtime check and the message text are all generated from that AST. Messages embed the canonical rendering of the AST as a JSON-escaped string literal. Generated runtime checks use operators only (no `Number`, `Math` or other globals), so patched globals or prototypes cannot weaken them. Any extension of the grammar needs a rejection test in `TestParseRejectsInjection`.

## Contracts are plain aliases

The library types are plain aliases of `number` and `string` (`Contract<Base, Condition> = Base`). Branded or intersection types are not used: that was a TypeScript-level workaround the project owner rejected. TypeScript 7 drops the alias of a primitive type everywhere (`getDeclaredTypeOfTypeAlias` returns the shared `number` type), so the checker cannot tell a `NonNegative` from a `number`. The plugin tracks conditions itself: it resolves annotations to library declarations and propagates facts through the prover (`analyze/prove.go`, `analyze/calls.go`).

## The prover

* Every function body, field initializer, class static block and module top level is executed symbolically. Obligations are returns, call-site arguments of parameters with a contract, and values stored in variables declared with a contract.
* Facts are hypotheses for z3, never a separate entailment engine: z3 decides every implication. Propagation only keeps terms (a `let` holds its current term, a generic result is one of its `T` arguments, an array element is one of the literal's values).
* Anything not modelled becomes an opaque value of its TypeScript type (`opaqueOf`). A disproof that mentions an opaque value is `CP200`, not `CP100`. Never return a known value for something not modelled.
* Array facts are kept only for `const` arrays that are only read (`scanScope`). Any other mention drops them, because the array could change or be aliased.
* `havoc` makes a binding unknown when code may run any number of times (loops) or stop at any point (`try`). A `let` assigned in a nested function is unknown at every read.

## Fail closed

Every construct the prover does not understand is an unknown value, so the obligations that depend on it are `CP200`. Do not add a case that skips an obligation or assumes a fact without a proof or a runtime check. A missing z3 is `CP900` when a proof is needed.

## Lint

* Go: golangci-lint 2.16.0 (`npm run lint:go`, configuration `.golangci.yml`), pinned with its SHA-256 in `scripts/install-golangci-lint.mjs`. Every linter is enabled (`linters.default: all`); a linter or rule is disabled only where it contradicts an owner rule or another enabled linter, with the reason next to it. `forbidigo` carries the abbreviation deny list (the default replacements of eslint-plugin-unicorn plus Go ones). A `//nolint` needs a specific linter and a reason.
* Not enforced yet: `npm test` does not run the linter while findings remain (308 at the last count: exhaustruct, noinlineerr, err113, cyclop, godoclint, exhaustive and others). It becomes part of `npm test` and CI once the count is zero.
* TypeScript and JavaScript: not linted yet. typescript-eslint 8.76.0 declares the peer dependency `typescript >=4.8.4 <6.1.0`, which conflicts with the pinned TypeScript 7.1.2 (npm ERESOLVE without `--legacy-peer-deps`).

## Tests

* Before every `git push`, run `npm run ci` and push only when it passes. It runs locally exactly what `.github/workflows/ci.yml` runs (`npm ci`, `npm run z3:install`, `npm test`) with `CI=true`, so a missing tool fails instead of skipping. The repository has no GitHub Actions minutes, so the local run is the CI.
* `npm test` runs everything (`scripts/test.mjs`). In CI (`CI` or `GITHUB_ACTIONS` set) a missing tool fails; locally it skips with a notice.
* Go unit tests live next to the code; external tools come from `internal/testenvironment`.
* Fixtures: `tests/fixtures/<name>/` with `expect.json`. The diagnostic list is exact (code, file, line).
* Every bug fix gets a regression test that fails without the fix.
