Which part of the plugin does what, in which order a run passes through them, how a condition becomes a query, a check and a message, and where a setting of the plugin, the scripts, the tests or an example stands. Read this before you change the code of the plugin, or add or change a setting.

The other pages about the code: [Inside the solver](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Solver), [Inside the prover](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Prover) and [Inside the ownership rules](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Ownership-Rules).

## One run

```mermaid
flowchart TD
  A["ttsc compiles packages/plugin/go and runs it with check, build or transform"] --> B["Read the options; a wrong one is CP900"]
  B --> C["Load the program, make the comments that hide errors and skipLibCheck ineffective, and ask TypeScript for its errors, also in the source of projects under references"]
  C --> D["Find, verify and copy z3; a failure is CP900"]
  D --> P["The foundations: CP900 for a project without a source, a weak TypeScript setting or another library"]
  P --> N["The declaration files of the project: CP020; then CP900 for the source of a second copy of a package"]
  N --> E["Each file: CP900 for unchecked JavaScript, CP900 for an import of JavaScript that TypeScript does not read and CP200 for one that only a declaration file of the project describes or that takes createElement from a module nobody reads, CP020, CP404, then the ownership rules and the proof of its top level"]
  E --> F["Each function: CP001, CP002, the ownership rules, the proof, the checks written into its source text"]
  F --> G{"Any CP error?"}
  G -->|yes| H["Exit code 2, no output"]
  G -->|no| I{"Command?"}
  I -->|check| J["No output; exit code 0, or 2 after a TypeScript error"]
  I -->|build| K["Emit the changed source text as JavaScript, but nothing after a TypeScript error with noEmitOnError; the same exit codes"]
  I -->|transform| L["Print the changed source text of every file as JSON for a bundler; the same exit codes"]
```

A function whose signature has a `CP001` or `CP002` is not proven. A TypeScript error does not stop `build` from writing unless the project sets `noEmitOnError`, and it ends the run with exit code 2 too. main.go tests the option itself, because the compiler that writes the output does not see an error that the project hides ([loophole-output-of-hidden-error](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loophole-output-of-hidden-error/expect.json)).

## The parts

| Part                                                                                                                        | Task                                                                                                                                                                                 |
| --------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| [plugin.cjs](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/plugin.cjs)                           | tells ttsc where the Go source is and that it runs in the transform stage                                                                                                            |
| [automatic.cjs](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/automatic.cjs)                     | the same descriptor under a second file name, which ttsc loads by itself; [Safeguards](https://github.com/EggProject/easter-proven-ts/wiki/Safeguards#when-the-plugin-runs) says why |
| [main.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/main.go)                              | the order above, the exit codes and the output                                                                                                                                       |
| [settings](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/settings/settings.go)                | the settings of the plugin and of its Go tests, each with the reason for its value; [Settings](#settings)                                                                            |
| [configuration](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/configuration/configuration.go) | the options of the plugin entry; `exclude` is the only one                                                                                                                           |
| [diagnostic](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/diagnostic/diagnostic.go)          | every `CP` code and the form of its message                                                                                                                                          |
| [predicate](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/predicate/predicate.go)             | parses a condition and prints it as JavaScript and as text                                                                                                                           |
| [smt](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/solver.go)                            | encodes values and conditions as SMT-LIB2, runs z3 and reads its answer                                                                                                              |
| [solvers](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/solvers/solvers.go)                   | finds the solver files, compares their digests and copies them                                                                                                                       |
| [analyze](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/analyze.go)                   | everything that reads TypeScript: signatures, types, ownership, proofs, runtime checks                                                                                               |
| [packages/types](https://github.com/EggProject/easter-proven-ts/blob/main/packages/types/index.d.ts)                        | the condition types, the only place that may declare one                                                                                                                             |
| [packages/z3-linux-x64](https://github.com/EggProject/easter-proven-ts/tree/main/packages/z3-linux-x64) and four more       | the solver of one platform each                                                                                                                                                      |

The analysis imports ttsc's `driver` packages and ttsc's shims of typescript-go (`shim/ast`, `shim/checker`, `shim/compiler`, `shim/core`, `shim/scanner`, `shim/tspath`), and nothing of TypeScript directly. ttsc brings the Go toolchain that builds the plugin. The tests use the same one: [go-environment.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/scripts/go-environment.mjs) finds it and writes a `go.work` with the modules of the installed ttsc. Git ignores that file.

Every tool has an exact version: the npm packages in [package.json](https://github.com/EggProject/easter-proven-ts/blob/main/package.json); Node.js, golangci-lint and the Go version of `go.work` in [scripts/settings.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/scripts/settings.mjs); z3 in [binaries.json](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/solvers/binaries.json). The installed ttsc needs TypeScript 7.1 or newer.

## Settings

A setting is a value that can change while the code stays correct: a limit, a version, a name, an address, a permission, a path. It stands in the central file of its code:

| Code                              | Its settings                                                                                                                                                      |
| --------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| the plugin and its Go tests       | [settings.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/settings/settings.go)                                                   |
| the scripts and the Node.js tests | [scripts/settings.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/scripts/settings.mjs)                                                             |
| the check of the Next.js example  | [examples/nextjs/settings.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/examples/nextjs/settings.mjs), because an example is a project of its own |

The other examples have no settings. The first setting of one goes into a new `settings.mjs` in its folder. This file gets a row in the table, its name in the rule about settings in [AGENTS.md](https://github.com/EggProject/easter-proven-ts/blob/main/AGENTS.md), and its path in `CENTRAL_FILES` in [settings-checks.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/scripts/settings-checks.mjs).

The versions of the npm packages and of z3 stand elsewhere: [The parts](#the-parts). A value that only configuration files use stays in them, such as `timeout-minutes` in a workflow, the version of an action behind its `uses:`, the base image in the `Dockerfile` and the lowest Go version in `go.mod`. A script in `.agents/skills` keeps its own settings, because a skill has to work as a single copied folder; the checks below skip `.agents`.

In code, read a setting from its central file. When a file that cannot do this, such as a workflow, has to repeat the value, add the entry that the diagram names, so that a test compares it. A setting that the plugin and the scripts both need goes into both central files, and [settings.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/settings.test.mjs) gets a test that compares the two, as it has for the name of the project (`ProjectName`, `PROJECT_NAME`). [coverage.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/coverage.test.mjs) computes the root of the repository and the path of the fixtures itself, so change these two there too.

`scripts/settings.mjs` imports no npm package, because [container.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/scripts/container.mjs) imports it, and `npm run container` works without installed packages. [setup.sh](https://github.com/EggProject/easter-proven-ts/blob/main/scripts/setup.sh) installs Node.js and reads the constants it needs with `sed`, so each of them stands on one line in the form `const NAME = "value";`. [setup.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/setup.test.mjs) fails when either rule is broken.

A constant that is no setting goes into the last section, "Shared constants", of `settings.go` when more than one Go package needs it, such as `EmptyLength`, and of `scripts/settings.mjs` when more than one script or Node.js test needs it. One that only one Go package needs stands in that package. One that belongs to a Go package, such as an error code of [diagnostic](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/diagnostic/diagnostic.go), stands there also when other packages read it.

```mermaid
flowchart TD
  A["A new value in the code, except in a skill"] --> B{"Can it change while the code stays correct?"}
  B -->|yes| C["The central file of this code, with the reason for the value; both files and a test that compares them when the plugin and the scripts need it"]
  B -->|no| D{"Does more than one Go package, or more than one script or Node.js test, need it, and does it belong to no single Go package?"}
  D -->|yes| E["The section Shared constants of the central file"]
  D -->|no| F["A named constant in the file or the Go package that needs it or that it belongs to"]
  C --> G{"Does another file repeat it that cannot read a central one?"}
  G -->|no| H["Nothing more to do"]
  G -->|yes| I{"Is it the version of a tool, in a file that DOCUMENTS selects?"}
  I -->|yes| J["An entry in the list versions of tests/settings.test.mjs"]
  I -->|no| K["An entry in the list copies of tests/repeated-settings.mjs"]
```

An entry of `versions` is a tool, by the name the documents use, and its central version. It is compared only in the files that `DOCUMENTS` in `settings.test.mjs` selects. An entry of `copies` in [repeated-settings.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/repeated-settings.mjs) is a file and the exact text it repeats. [release.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/release.test.mjs) compares the version of our packages.

[settings.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/settings.test.mjs), which `npm test -- scripts` runs, has a check for each of these rules:

- No code file except the central ones declares the name of a setting again. The same holds for the name of a shared constant within the plugin, and within the scripts and the Node.js tests.
- No code file except the central ones and the tests states the text of a setting, a version, a web address or a digest. A comment and an import may state them, and a file may state what `copies` says.
- Each text of `copies` stands in its file.
- The files that `DOCUMENTS` selects state the central versions and name only packages that exist.
- Every `package.json` that has the same dependency takes it in the same version.

The review has to find what can pass these checks: a repeated number under a new name; a new setting under a new name in another file that is no version, web address or digest; a copy without an entry in `copies`; a changed version of an action, or of a dependency that only one `package.json` has. What else a check leaves out stands in the comments of [settings-checks.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/scripts/settings-checks.mjs), [settings-copies.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/scripts/settings-copies.mjs) and the test.

So search the repository for the old value before you change a setting, and for a number in both spellings: `70_000_000` in code, `70,000,000` in comments and documents. The number rules of the linters report a number without a name, and in JavaScript and TypeScript the name of a property is enough for them; [linters.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/linters.test.mjs) shows it for Go and for TypeScript.

## A condition has one syntax tree

```mermaid
flowchart LR
  A["The condition text in packages/types"] --> B["predicate.Parse"]
  B -->|outside the grammar| C["CP300"]
  B --> D["Syntax tree"]
  D --> E["smt.ApplyPredicate: the query"]
  D --> F["Predicate.JavaScript: the runtime check"]
  D --> G["Predicate.Format: the message"]
```

- **The text of a condition never reaches the output.** Copied into JavaScript, `value > 0 || (globalThis.pwned = 1, true)` would run. The grammar at the top of [predicate.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/predicate/predicate.go) knows `value`, `value.length` of a string, numbers, `true`, `false`, arithmetic, comparisons, `&&`, `||`, `!`, `Number.isInteger` and `Number.isFinite`. `TestParseRejectsInjection` in [predicate_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/predicate/predicate_test.go) holds the texts it must reject.
- **A condition type is a plain alias:** `Contract<Base, Condition>` is `Base` ([internal.d.ts](https://github.com/EggProject/easter-proven-ts/blob/main/packages/types/internal.d.ts)). TypeScript resolves the alias of a primitive to the primitive, so its checker says `number` for a `PositiveOrZeroNumber`, also in a field. The plugin therefore reads the annotation in the source: `contractOf` in [contracts.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/contracts.go) follows aliases and imports to the declaration in the library. The prover then keeps the condition of each value itself.

## The checks written into the program

[emit.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/emit.go) inserts text into the TypeScript source, and ttsc emits the result. Each insertion stays on its line, so the lines after it keep their numbers. The helpers stand after the last line of the file.

- Every parameter with a name of its own is checked at the start of the function, in a constructor after a leading `super(...)`. Every returned expression is wrapped. A type that [asks for nothing](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Prover#a-declared-type-is-a-shape) gets no check. A generator, and an `async` function without `Promise<Type>`, has no check of its returns.
- A check uses operators: `Number.isFinite(value)` becomes `value - value === 0`. Field names stand in it as escaped strings, `checked["price"]`.
- `Array.isArray` is the one global whose result a check uses: a test of `length` accepts `{ length: 0 }`, and `instanceof Array` rejects an array of another realm. The module stores it in a constant before its first statement and after directives such as `"use client"`. A later change of `Array.isArray` has no effect ([runtime-structural](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/runtime-structural/expect.json)).
- The entries of a `Map` come from `entries()` and those of a `Set` from `values()`, called on the value. A program that replaces `Map.prototype.entries` or `Set.prototype.values` can hide a wrong entry from the check.
- `JSON.stringify` and `RangeError` appear only in the text and the throwing of a violation.
- For a declared `Promise<Type>`, `checkResolved` in [checks.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/checks.go) awaits the promise and checks the value. `await` attaches to a promise whose `constructor` is `Promise` without calling its `then` method ([ECMAScript, Await](https://tc39.es/ecma262/multipage/control-abstraction-objects.html#await)), so a replaced `Promise.prototype.then` cannot skip the check. The caller gets a new promise, also from a function that is not `async` and returns a stored one. In an `async` function a failed check of a parameter rejects the promise.

Tests: [runtime-structural](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/runtime-structural/expect.json) and [runtime-everywhere](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/runtime-everywhere/expect.json) call the emitted checks, [async-proven](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/async-proven/expect.json) those of a promise. `TestJavaScriptUsesNoGlobals` in [predicate_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/predicate/predicate_test.go) fails when the check of a condition names a global, `TestArrayCheckCapturesIsArrayAfterTheDirectives` in [emitted_names_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/emitted_names_test.go) when `Array.isArray` is stored in another place. No test holds the place after `super(...)` or the escaping of a field name.

## What is not understood fails

A construct without a model becomes an unknown value, and an obligation (a condition that has to be proven at one place) that depends on it is `CP200`. Three places keep that true:

- `opaqueOf` and `opaqueValue` in [prove.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/prove.go) make [the unknown value](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Prover#unknown-values).
- `obligateUnknown` in [obligations.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/obligations.go) records an obligation that is proven only in code that cannot run.
- `analyzeProgram` in [main.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/main.go) reports a missing or changed solver file as `CP900` and gives the analysis a solver without a path, which runs nothing (`runScript` in [solver.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/solver.go); `TestSolverWithoutAPathIsUnavailable` in [smt_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/smt_test.go)). Do not give it the path of a file that is expected to be missing: the plugin would run whatever somebody puts there.

The proofs also rest on four foundations. TypeScript checks two of them: that a `string` is not `null`, and that nothing writes to a `readonly` field. Nothing checks the third, that a declaration file says what its JavaScript does. The fourth is that the condition types come from the library this plugin was built with. [foundations.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/foundations.go) refuses a project that switches off these checks of TypeScript or replaces the library, one that leaves the helper functions of the JavaScript to the program (`noEmitHelpers`), and one that names no source to prove, [declaredmodules.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/declaredmodules.go) refuses an import that runs JavaScript of the project that nobody reads, and [sourcefiles.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/sourcefiles.go) decides whether a file belongs to the library or to the standard library. A name that a project can give a file does not make it a file of the library or of the standard library:

- The library is known by its two file names together with the SHA-256 of their texts (`LibraryIndexDigest`, `LibraryInternalDigest` in settings.go). After a change of the library, `TestLibraryDigests` in [foundations_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/foundations_test.go) prints the new digests.
- The standard library is known by the prefix `bundled:`, which TypeScript gives the files compiled into it.

`TypeScriptDiagnostics` in [hiddenerrors.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/hiddenerrors.go) asks TypeScript for its errors, also for those that the project hides:

```mermaid
flowchart TD
    A["revealErrors: the comments and options that hide errors lose their effect"] --> B["TypeScript checks the program"]
    B --> C["referencedDiagnostics: the errors in the source of projects under references"]
    C --> D["The comments and options get their effect back"]
    D --> E{"Has a file of the project a reported error or a comment @ts-expect-error?"}
    E -->|no| F["Nothing changes for this file"]
    E -->|yes| G["Ask TypeScript again for this file: add each TS2578, and leave out each hidden error that isHarmless accepts"]
```

- In the analysed files and in the declaration files of the project, `revealErrors` empties `CommentDirectives` (`@ts-ignore` and `@ts-expect-error`), clears a `CheckJsDirective` that stands for `@ts-nocheck`, and empties the ranges in which a content mapper (a program that gives TypeScript the text of a file with another extension) hides errors.
- For the whole program it switches `skipLibCheck`, `skipDefaultLibCheck` and `listFilesOnly` off and `noUncheckedSideEffectImports` on. Every other declaration file that TypeScript would have skipped gets the directive of `@ts-nocheck`, so installed declarations are still not checked.
- TypeScript skips the source of a project under `references` [whatever the options are](https://github.com/microsoft/typescript-go/blob/main/internal/compiler/program.go), so [referencederrors.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/referencederrors.go) asks the checker for the errors in it.
- `isHarmless` accepts the errors that make no proof false: an unused name or label, the unused left side of a comma operator, unreachable code, the errors of a declaration file whose codes stand in settings.go (`TS2666` only at an `export type`), and an error in a value of a declaration file for another kind of file. `TestHarmlessErrorsProveNoMoreThanRightCode` in [hiddenerrors_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/hiddenerrors_test.go) compares a declaration with such an error with right code. Before you add a code, add its case there.

`findProjectFiles` in [projectfiles.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/projectfiles.go) decides once which files belong to the project: the sources, which are analysed, and the declaration files. JavaScript and declaration files found under `node_modules` belong to it only when their real path is outside every folder of that name, or when a file of the project names them by a path. Of a package in `exclude` only TypeScript source outside `node_modules` belongs to it. JSON belongs to nobody, because it has no code to prove. [exclusions.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/exclusions.go) knows the folders of the packages in `exclude`; it takes the links of `node_modules` from the imports TypeScript has resolved. [imports.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/imports.go) lists the imports of a file, with those TypeScript adds itself, and [declaredmodules.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/declaredmodules.go) reports each that runs JavaScript nobody reads. [plaindata.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/plaindata.go) lists the types and expressions it accepts in a declaration file for another kind of file.

TypeScript keeps one file for two packages with the same name and version. `checkMergedPackages` in foundations.go asks the program which files it left out (`GetRedirectTargets`) and reports each source among them, because nothing analyses it.

For each way of removing a foundation that the plugin refuses, there is a wrong project in the fixtures `loophole-*`, in [foundations_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/foundations_test.go), in [declarations_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/declarations_test.go), in [imports_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/imports_test.go) or in [references_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/references_test.go).

A model that returns a known value without a proof, an assumption or a runtime check behind it is a hole. The known ones are in [What is proven](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#wrong-programs-that-pass).

## Where a behaviour is tested

| Tests                                                                                                                                                                                                                  | What they hold                                                                                                                                                                                                                                                                                                             |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `*_test.go` next to the code                                                                                                                                                                                           | one function or one rule; z3 and Node.js come from [testenvironment](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/internal/testenvironment/testenvironment.go), which skips a test without them locally and fails it in the CI                                                              |
| [tests/fixtures](https://github.com/EggProject/easter-proven-ts/tree/main/tests/fixtures), run by [fixtures.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures.test.mjs)                | a small project each. `expect.json` lists every diagnostic (code, file, line, parts of the text), the exit codes, the files a failed build must not write and calls of the emitted JavaScript. One `return` can give two diagnostics with the same code, file and line, one for the value and one for a borrowed parameter |
| the fixtures `coverage-*` and `known-hole-*`                                                                                                                                                                           | one construct per file, linked from a row of the list of its topic in [docs/coverage](https://github.com/EggProject/easter-proven-ts/tree/main/docs/coverage). A `known-hole-*` fixture expects the wrong behaviour of today and fails when the hole is closed                                                             |
| [coverage.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/coverage.test.mjs)                                                                                                                  | the status of each row is the result its fixture records                                                                                                                                                                                                                                                                   |
| [renaming.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/renaming.test.mjs)                                                                                                                  | the same diagnostics after an identifier got another name                                                                                                                                                                                                                                                                  |
| [solver.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/solver.test.mjs), [solver-packages.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/solver-packages.test.mjs) | only the pinned solver files run; each is a program for its platform                                                                                                                                                                                                                                                       |
| [settings.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/settings.test.mjs)                                                                                                                  | no repeated setting that its checks can find, and the central value in the files that have to repeat one; [Settings](#settings)                                                                                                                                                                                            |
| [linters.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/linters.test.mjs)                                                                                                                    | the linters reject a number without a name and a JSDoc type in TypeScript                                                                                                                                                                                                                                                  |
| [examples.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/examples.test.mjs)                                                                                                                  | the projects in [examples](https://github.com/EggProject/easter-proven-ts/tree/main/examples) build, run and fail on a broken condition                                                                                                                                                                                    |
| [wiki.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/wiki.test.mjs)                                                                                                                          | the links and the code examples of this wiki                                                                                                                                                                                                                                                                               |

[scripts/test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/scripts/test.mjs) runs them; `npm test -- fixtures` runs the steps of one name, and `node scripts/test.mjs --list` prints the names.
