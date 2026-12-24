How the plugin finds, verifies and runs z3, how JavaScript values are written in a query, and why the same program gets the same answer. Read this before you change `packages/plugin/go/smt` or `packages/plugin/go/solvers`, or the version of z3.

## From the package to the process

```mermaid
flowchart TD
  A["solvers.Locate: the package z3-&lt;platform&gt;, found as Node resolves a dependency of the plugin"] --> B{"Is the SHA-256 of every file the pinned one?"}
  B -->|"no, or a file is missing"| C["CP900, no solver runs"]
  B -->|yes| D["Binary.Isolate: copy the files into a new directory of this user, hash the bytes while writing"]
  D --> E{"Same digests?"}
  E -->|no| C
  E -->|yes| F["One z3 process per query, script on stdin, empty environment"]
  F --> G["Binary.Remove deletes the copy after the analysis"]
```

- **The pins are one file,** [binaries.json](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/solvers/binaries.json): for each platform the wheel of `z3-solver` on PyPI, its SHA-256, and the files with theirs. The plugin has it compiled in. [build-solver-packages.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/scripts/build-solver-packages.mjs) (`npm run solvers:build`) reads the same file, downloads the wheels and extracts the files. They are not in git.
- **Nothing in a project chooses another z3:** no option, no environment variable, no `PATH`. A program that answers `unsat` to everything would prove every condition ([solver.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/solver.test.mjs)).
- **The plugin runs the copy and never the file in the package.** A file replaced after the check of `Locate` is found by the digest of the copied bytes, or it is not read any more (`TestIsolateRejectsASwapAfterLocate` and `TestIsolatedCopyIsNotAffectedByASwap` in [solvers_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/solvers/solvers_test.go)).
- **The environment of z3 is empty** (`runScript` in [solver.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/solver.go)). On Windows, Go adds `SYSTEMROOT`.
- **A bundler that keeps results** runs the plugin again when a solver file changes: `transform` in [main.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/main.go) lists the files as host inputs with digest and real path. ttsc takes an input as unchanged only when both are given and match.
- **The Windows package has three more files,** `msvcp140.dll`, `vcruntime140.dll` and `vcruntime140_1.dll`. `z3.exe` imports them, and Windows looks [in the folder of the program](https://learn.microsoft.com/en-us/windows/win32/dlls/dynamic-link-library-search-order) before the system folders.
- **The CI runs z3 on Linux x64 only.** The files of the other platforms are checked by digest and by the header of the executable ([solver-packages.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/solver-packages.test.mjs)).

z3 is a program on stdin and no Go library, because its [Go binding](https://github.com/Z3Prover/z3/tree/master/src/api/go) needs cgo. Where the plugin is compiled without a C compiler, or with `CGO_ENABLED=0`, Go excludes the files of a cgo package and the build fails.

## A query

`Solver.Check` starts one process for one question: do the hypotheses imply the goal? The script asserts the hypotheses and the negated goal.

| Answer of z3 | Status      | Result                                                                                                                                                                          |
| ------------ | ----------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `unsat`      | `Proved`    | proven                                                                                                                                                                          |
| `sat`        | `Disproved` | `CP100` with the values, or `CP200` when an unknown value is involved; for a loop, [the next step](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Prover#loops) |
| `unknown`    | `Unknown`   | `CP200` with the reason; for a loop, [the next step](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Prover#loops)                                               |

The limit is `ResourceLimit` in [settings.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/settings/settings.go), a count of solver steps (`rlimit`) and no time, so the load of the machine does not change the answer. It is a constant, because a project must not choose it. A changed limit or solver version can change proofs and counterexamples; [docs/performance.md](https://github.com/EggProject/easter-proven-ts/blob/main/docs/performance.md) has the measurements of each change.

A query that declares a string constant is decided by `StringTactic` in `settings.go`, `(then simplify fpa2bv smt)`, in place of the default: beside floating-point terms the string solver of the pinned z3 otherwise answers `unknown` (`TestStringAndFloatingPointQueryIsDecided` in [smt_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/smt_test.go)).

## How a value is written

- **A number is `(_ FloatingPoint 11 53)`,** rounded to the nearest even, and a literal is its exact bits. Over the reals z3 proves `(a + b) - b === a`, which is false in JavaScript (`TestRealsWouldWronglyProveAddSub` in [solver_internal_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/solver_internal_test.go)).
- **`Math.abs`, `floor`, `ceil`, `trunc`, `round`, `min` and `max`** follow ECMAScript for `NaN`, infinities and `-0`. `TestMathBuiltinsMatchNode` in [smt_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/smt_test.go) compares them with Node.js.
- **The length of a string** that is not known at build time is a double of its own (`lengthOfText` in [approximations.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/approximations.go)) and not `str.len`, because z3 needs many steps to convert that integer to a double. The length has three kinds of facts. It is an integer from 0 to 2^53 - 1. For each number written in the code that it is compared with, `LengthThreshold` in [texts.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/texts.go) says on which side of the number `str.len` is. The definition says that it is `str.len`. `decide` in [questions.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/questions.go) asks z3 without the definitions first, for a goal and for the invariant of a loop. When the answer is a counterexample that depends on such a length, it asks again with them, so a counterexample never rests on a length without its text. Spacer gets no definitions. `TestLengthThresholdsHold` in [operations_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/operations_test.go) shows that the facts are true.
- **A bitwise operator or a shift** is computed in 32 bits: `toInt32` in [integers.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/integers.go) is ToInt32 of ECMAScript, and the result goes back to a double. `TestBitwiseOperatorsMatchNode` compares it with Node.js.
- **An operation without a term** has facts and a witness (`Approximation` in [approximations.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/approximations.go)): `%`, `**`, the logarithms and `Number(value)` of a `bigint`. z3 has `fp.rem`, which rounds the quotient to the nearest integer where JavaScript cuts it off. ECMAScript leaves most values of `**` and of the logarithms to the implementation, so no term can be the value. The facts are true for every result, and the witness is a condition under which the result is exactly the one of JavaScript. `TestDescribedOperationsMatchNode` in [operations_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/operations_test.go) compares both with Node.js.
- **A string literal** is written as its UTF-16 code units, one character of z3 for each (`StringLiteral` in [term.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/term.go)). A character above U+FFFF is therefore the two halves of its surrogate pair, `\u{d83d}\u{de00}` for U+1F600, and its [length](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/utf-16-length.ts) is 2. The pair is the same text when [`+` joins its halves](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/joined-surrogates.ts) or when [a line continuation (a backslash and a line break) stands between them](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/split-surrogates.ts), and [a lone surrogate](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/lone-surrogate.ts), half of a pair without the other half, is a character of its own. `TestStringsMatchNode` in [smt_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/smt_test.go) compares length, equality and concatenation with Node.js.
- **A character of z3 has 16 bits,** exactly one UTF-16 code unit. `StringEncodingOption` in [settings.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/settings/settings.go), `(set-option :encoding bmp)`, sets it at the start of every script ([z3 guide, Characters](https://microsoft.github.io/z3guide/docs/theories/Characters)). Without the option a string constant can also hold a character from U+10000 to U+2FFFF, which z3 counts as one and JavaScript as two: a counterexample for [a text of the length 1](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/utf-16-length.ts) can then have the length 2 in JavaScript. z3 reads the option for each literal, so it stands before all of them, and z3 ignores a wrong value without an error: `TestCharactersOfTheSolverAreCodeUnits` in [smt_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/smt_test.go) holds the effect. With the option z3 reads an escape above U+FFFF, such as `\u{1f600}`, as its nine characters. A literal needs no such escape, because [a character above U+FFFF](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/character-above-2ffff.ts) is written as its two code units.
- **The text of a counterexample** is read by `decodeSMTString` in [solver.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/solver.go), which joins the two halves of a surrogate pair to one character. `quoteText` there writes it as a string literal of JavaScript. It keeps a printable character, and the quotation mark and the backslash get a backslash before them. Everything else is an escape: `\n` for a line feed, `\u0007` for U+0007, `\ud800` for a lone surrogate, and the two code units `\udb40\udc01` for U+E0001, a character above U+FFFF that is not printable (`TestRenderValueParsesModels` in [solver_internal_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/solver_internal_test.go)). In a field name in a message `escapeLoneSurrogates` in [analyze.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/analyze.go) writes only a lone surrogate as an escape; every other character, also U+E0001, stands there as it is.
- **A field name** is in no query. The prover compares names in Go, and `nameText` in [fieldnames.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/fieldnames.go) joins the halves of a surrogate pair that [a line continuation splits](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/split-field-name.ts). When the program also writes this name in another spelling, the build fails, except where [`checkFieldNames`](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Plugin#what-is-not-understood-fails) does not compare a name.
- **Arrays and objects are never in a query.** The prover keeps them in Go and writes a constant for each element or field it reads. A query has numbers, strings and booleans and no quantifier. The one exception is [the clauses for Spacer](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Prover#loops).

The reason is the cost. This query asks whether half of a finite number that is not negative can be infinite or negative; the array `other` has no part in the answer:

```smt2
(declare-const x (_ FloatingPoint 11 53))
(declare-const other (Array Int (_ FloatingPoint 11 53)))
(define-fun valid ((value (_ FloatingPoint 11 53))) Bool
  (and (not (fp.isNaN value)) (not (fp.isInfinite value)) (fp.leq ((_ to_fp 11 53) RNE 0.0) value)))
(assert (valid x))
(assert (= (select other 0) x))
(assert (not (valid (fp.div RNE x ((_ to_fp 11 53) RNE 2.0)))))
(check-sat)
(get-info :rlimit)
```

The z3 5.5.0 of [packages/z3-linux-x64](https://github.com/EggProject/easter-proven-ts/tree/main/packages/z3-linux-x64) answers `unsat` after 6,417,900 steps. Without the two lines that name `other` it needs 80,978.

## The same program gives the same query

z3 can answer differently when a symbol has another name, and new constants in another order are other names. So a query depends on what the program means and on nothing else:

- `freshVariable` in [prove.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/prove.go) names constants `variable0`, `variable1`, `variable2` in the order of their creation. Of the source, only literals reach a query. The names for messages are kept beside the terms: `Observed.Label`, `opaqueValue.what`, `hypothesisText`.
- A constant is found in a term as a whole symbol (`smt.Symbols`), so `variable1` is not found in `variable12`.
- Go visits a map in random order. Code that creates constants therefore visits bindings and fields in the order of their declaration (`inDeclarationOrder`), the fields of a literal in the order of the source, and the condition types by name.
- The script sets the seeds `smt.random_seed` and `sat.random_seed`, for Spacer also `fp.spacer.random_seed`, to 0.

`TestQueriesAreIndependentOfSourceNames`, `TestQueriesAreTheSameOnEveryRun` and `TestOpaqueValueIsMatchedAsAWholeSymbol` in [determinism_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/determinism_test.go) compare the queries, and [renaming.test.mjs](https://github.com/EggProject/easter-proven-ts/blob/main/tests/renaming.test.mjs) the diagnostics. When one of them fails, a query depends on a name or on the order of a Go map. Another name in the test hides that.
