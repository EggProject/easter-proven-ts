---
name: prover
description: >-
  Changes what the plugin proves, reports or checks at run time, and upgrades its solver: the failing test first, the
  probe and its row in docs/coverage, and the mistakes that made a proof wrong before.
  Loaded when a construct of TypeScript is to be proven, when correct code gets CP100 or wrong code passes, when the
  grammar of the conditions, a contract type or an emitted check changes, when a result depends on a name or on the run,
  when the steps of the solver are to be counted, or when z3 is upgraded ("prove this construct", "false CP100", "upgrade z3").
---
# Prover

## When to use

- A construct is to be proven, or an existing proof changes.
- The plugin is wrong: correct code is `CP100`, or wrong code passes.
- The grammar of the conditions, a contract type or an emitted runtime check changes.
- z3 is upgraded: [references/solver-upgrade.md](references/solver-upgrade.md).

How the prover works stands in the wiki. Start at [Inside the plugin](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Plugin), which leads to the page of each part.

## Procedure

```mermaid
flowchart TD
    S["Search the web, typescript-go and z3 for the problem and a method"] --> A["Smallest correct and smallest wrong program"]
    A --> B["Fixture with the expected diagnostics: it fails"]
    B --> C["Change the prover"]
    C --> D["Run by name: the new fixture, the tests of the changed function, and those that failed before"]
    D --> E{"Green?"}
    E -->|no| F["Find the cause; the input of the test stays"]
    F --> L{"Did a second repair of the same defect fail?"}
    L -->|no| C
    L -->|yes| N{"Does the base branch have the defect too, and does this work not have to repair it?"}
    N -->|yes| O["Take both repairs out, with their tests, and give the defect an issue"]
    O --> D
    N -->|no| M["Stop, and search again with other words"]
    M --> C
    E -->|yes| G["Probe and row in docs/coverage"]
    G --> H["node --test tests/coverage.test.mjs"]
    H --> I{"Green?"}
    I -->|no| G
    I -->|yes| J["Queries changed: count their steps before and after"]
    J --> R["Run the wrong programs on the base branch and on the change"]
    R --> T{"Does the change let one pass that the base branch reports, refuse a correct twin that it accepts, or crash where the base branch does not?"}
    T -->|yes| F
    T -->|no| P["Commit, then the tests that step 5 names, the linters and the check of the format"]
    P --> Q{"Green?"}
    Q -->|no| F
    Q -->|yes| K(["Push, then the review"])
```

1. **The search, before the first edit.** Search the web for the problem: a method, a paper, or a tool that has solved it. Search the source of [typescript-go](https://github.com/microsoft/typescript-go), whose checker often handles the same case, and the [documentation](https://microsoft.github.io/z3guide/), the source and the issues of [z3](https://github.com/Z3Prover/z3). Write down the words, the links and what they say: the commit and the pull request have to name them, and the skill `pull-requests` says in which form. When nothing is found, write down the words.
2. **Two programs.** Write the smallest correct program and the smallest wrong one, and run the plugin on both. The output shows which of the two it gets wrong today. When the plugin refuses correct code, the wrong program is one that this refusal alone stops today: "Pitfalls", "A refusal loosened with the correct program alone".
3. **A failing test first.** Put both into a fixture, `tests/fixtures/<name>/`, whose `expect.json` lists every expected diagnostic with code, file and line. A new folder is a package with a task of its own: [docs/ci.md](../../../docs/ci.md), "Adding a fixture". It fails before the change.
4. **The change.** What the prover does not model stays an unknown value of its TypeScript type, so that what depends on it is `CP200`. A contract type stays a plain alias, never a brand (`number & { __brand: ... }`): two brands with the same key and different values combine to `never`. TypeScript drops the alias of a primitive type, so the plugin reads the contract from the type annotation in the source.
5. **The tests, by name.** After each change run only the new fixture, the tests of the function that changed, and those that failed in the last run. `npm test`, which selects every test that the change affects, runs once in the work, when steps 6 to 8 are done and committed, before the review. It is not repeated after it, because a change in `analyze` selects every fixture, and the CI runs the same selection on the final head. The linters and the check of the format run before every push. "Checks" of the skill `pull-requests` has the rule for both. When the second repair of the same defect has failed, stop: search again as in step 1, with other words, before you write a third one. "Evidence in the texts" of the skill `pull-requests` says when both repairs leave the work instead, and the defect gets an issue.
6. **The coverage.** The probe of the construct stands in the fixture of its result and topic: `coverage-<topic>`, `coverage-runtime-only-<topic>`, or `known-hole-*` for a wrong result that is not repaired yet. `docs/coverage.md` lists the topics and says what a row that starts with `Evidence:` has to name. A probe in `known-hole-*` needs an open issue with the proof, and its row links it: when there is none, write it in the same work, one for all defects with the same cause, with the reason why the defect is not repaired now, and never put the defect into the wiki instead. When the status changes, the probe, every `expect.json` it touches and the row in `docs/coverage/<topic>.md` change in the same commit; `node --test tests/coverage.test.mjs` names what does not agree, and the row of a defect without an issue.
7. **The cost.** Load the skill `plugin-performance` before you change code under `packages/plugin/go`: it has the kinds of slow code and the test that finds each one. When the change alters the number, the content or the order of the queries, count their steps before and after it with [scripts/count-solver-steps.mjs](scripts/count-solver-steps.mjs): [references/solver-steps.md](references/solver-steps.md).
8. **The wrong programs, before the review and again after its repairs.** Make them from the complete list of the syntax kinds of the compiler, never from a list of your own, and check them with the plugin of the base branch and with the changed one: [references/wrong-programs.md](references/wrong-programs.md). What the base branch reports and the change lets pass is repaired before the review starts, or after its repairs before the merge, and so is a correct twin that the base branch accepts and the change refuses, and a crash of the changed plugin alone.

## Ownership

No type marks ownership, because whoever writes the checked code could add the mark or leave it out. It is inferred from the bodies of the functions. Where a body is not visible, the strictest rule applies, and what cannot be inferred fails the build with full information.

Today's rules stand in the wiki: [One owner at a time](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time) and [Inside the ownership rules](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Ownership-Rules).

## Pitfalls

- **A false `CP100` through a hypothesis:** the goal mentioned no unknown value, but a hypothesis did (`prices.every((price) => price >= lowestPrice)` with `lowestPrice` declared outside the function), and z3 chose an impossible value for it. A disproof counts only when no unknown value is connected to it, also through the hypotheses. Whoever adds a hypothesis adds a case like the fixture `cp200-unanalysed-hypothesis`.
- **Two facts that contradict each other:** from a contradiction z3 proves every goal, so a wrong program passes without a message. After `let x = first; if (flag) { x = second; } x.price = -5;` a read of `first.price` got the written -5 and, beside it, `price >= 0` from the declared type, and everything after it was proven. To leave the declared fact out altogether refused correct code instead. So before a fact goes into a query, ask which run makes it false, for example a write that broke the type or a loop that the path does not reach, and bind the fact to the condition under which it holds. There the declared type counts only where nobody knows whether two names stand for one object: then a wrong value shows that they stand for two. Where a condition of the program decides it, as `flag` does here, the read is a choice between the written value and the one before, without the declared fact. Beside it write the wrong program in which the value breaks the fact, and see it reported.
- **A refusal loosened with the correct program alone:** a refusal of correct code often stops wrong programs too, and the first version of the loosened rule lets them pass without a message. A repair that trusted the declared type of a field read from an unknown value looked only at the first member of a union, so `box.item = pick().item`, with `pick(): Delivery | Order` and the condition only in `Delivery`, put an object with a plain `number` where the condition stands; it was `CP200` before. With the condition only in `Order` the same line stayed `CP200`, so that program shows nothing. So write down first what the new rule relies on, for example that every member of the union has the condition. For each of these points, write the wrong program in which only this point is false, for a union one program for each member, in which only that member lacks the condition, see it reported before the change, and keep it beside the correct one. The comparison with the base branch in step 8 finds the loss only when its programs contain the form, and when the refusal is as new as the change, the wrong program passes on both and looks like an old defect.
- **A rule that lists the dangerous forms:** every form that nobody thought of then passes as harmless, and each repair adds only the one that was just found. A rule that looked for code of a package that changes an object of JavaScript such as `Math` met `wrap(Math, "abs", made)`, then `tools.map(Math, "abs")` with a `map` of its own, then `Prices.map(globalThis.String)`, and every review had another one. So turn the list around before the first review: the rule names the forms that are shown to be harmless, and every other form is undecided, as `wayToEveryFile` of `packageways.go` does for each use of a name such as `module` or `process`. A form goes into the list only together with the wrong programs that it could let pass. A type that TypeScript infers for JavaScript is no such proof: `size` in `function inner(size = 5) { return size; }` is a `number` for it, and a caller can hand over a text.
- **An exception for what the checker resolves:** the checker says which function certainly belongs to a class, not that no other one can run. The first rule for `instanceof` asked only the `Symbol.hasInstance` that the class shows, and let wrong programs pass with `class Sub extends (Kind as unknown as Plain) {}`, with a method under `static [key]`, and with `Object.setPrototypeOf(Map, Kind)`, where even a class of the library runs code of the project. So count every function of the project under the name, and leave one out only by a question that already knows these ways, such as `reachesLibrary` for an object of the library. Write a wrong program for each way in which the project can hide or place the function: an assertion, a key that is not a literal, `Object.defineProperty`, a new prototype.
- **A probe whose construct decides nothing:** `prices.reverse(); return prices.length;` passes and `return prices.length - 1` is `CP100`, with and without the `reverse()`. The row said `PROVEN`, while a correct program that compares the length before and after got a false `CP100`. Take the construct out of the probe: a result has to change. Where the construct has no effect on a value, the row says so. Run the wrong function too, and find a call that returns a wrong value: without one its `CP100` shows nothing. `tests/coverage.test.mjs` sees neither fault, because it compares only the recorded result with the status.
- **A result that changes with a name:** z3 answers differently for the same formula under other symbol names, and a renamed parameter turned a disproof into an exhausted resource limit. Another name in the test hides the fault. Keep source names out of the query, and create constants in a fixed order, never in the order of a Go map (`TestQueriesAreIndependentOfSourceNames`, `TestQueriesAreTheSameOnEveryRun`).
- **The text of a condition is code when it is copied:** `"x > 0 || (globalThis.pwned = 1, true)"`, compiled as written, returned true for -5 and set the global. The formula, the runtime check and the message are made from the parsed condition only, and every extension of the grammar gets a rejected case in `TestParseRejectsInjection`.
- **A solver or a limit that a project can choose:** a program that always answers `unsat`, put on `PATH` in place of z3, proved every contract. No option, environment variable or `PATH` entry selects the solver or its limit; `tests/solver.test.mjs` and the fixture `config-removed-options` hold this.
- **A wrong emitted check tested with correct values only:** the defect was reported as "a correct program throws", but in one form of the same construct two checks had swapped their conditions, and a wrong value passed without an error. The forms of one defect fail in different ways, and a call with a correct value never shows a check that lets a wrong one through. The fixture of a wrong emitted check calls every form with a correct value and with a wrong one, as `returned-arrow-functions` does.
- **An emitted check that changes what the program shows without it:** 1,834 made-up programs compared only the values that calls return, and all were right. The review then found that a check in front of an expression took the name from a class without one and broke the declaration file, and two of its repairs were wrong too. So when the emitted code changes, compare the build with the one that TypeScript makes without the plugin: the `.d.ts` file, as `tests/declaration-errors.test.mjs` does for a computed key, the `name` of each class and function that gets it from its place, and the `length` of each function. Compare them for a target before ES2022 and for a later one, with both values of `useDefineForClassFields`, because TypeScript writes the fields of a class in another place for each. Programs rely on these: [esbuild](https://esbuild.github.io/api/#keep-names) has an option that keeps the names, and [Babel](https://babeljs.io/docs/assumptions#ignorefunctionlength) keeps `length` unless it is told not to.
- **A message whose cause stands in another file:** some facts are collected from the whole project, such as that somebody writes under a name that is not known. A program that passes alone is then refused beside another file, and made-up programs do not show it when none of them has the other half: `Object.values(shelf)` in one file made the plugin refuse correct code of other files, and a write under an unknown key refused the reader of a getter in another file. Only the fixtures with many files found both. When a fixture reports a line that is correct, name its files in a list `files` in a copy of its `tsconfig.json`, in place of `include`, and halve this list until two files are left. Keep the two as the test. When a change collects such a fact, check its correct programs also beside a file that sets it off.
- **A probe that was never checked:** when its file is empty or not part of the project, a wrong program ends with exit code 0 like a hole, and a correct one like a finished repair. Put a function that has to be `CP100` into the same file, for example one that returns -1 as `PositiveOrZeroNumber`, and use the result only when its diagnostic is printed.
- **A test project outside the repository with a `node_modules` folder of its own:** ttsc keeps the built plugin in `node_modules/.cache/ttsc` of the workspace around the project, or, where there is none, of the nearest folder with a `node_modules`. A project in the temporary folder therefore does not find the one of the repository and builds the plugin again, which takes minutes instead of about a second. Give ttsc `PLUGIN_CACHE_PATH` from `scripts/settings.mjs`, with `--cache-dir` as `tests/output-folder.test.mjs` does or in `TTSC_CACHE_DIR` as `tests/solver.test.mjs` does. A machine that already sets `TTSC_CACHE_DIR` hides the mistake: there, run `npm test -- --all build` and then the new test with `node scripts/run-task.mjs node --test <file>`, both without that variable. The program sets what `npm test` sets, and with other settings ttsc builds the plugin again. Without the build first, a correct test takes minutes too.

## Checks

- The new fixture fails without the change and passes with it.
- The wrong programs ran on both plugins, the control program was `CP100` in both in every project on which no plugin crashed, and the change lets none pass that the base branch reports, refuses no correct twin that it accepts, and crashes on none on which the base branch does not.
- The tests that step 5 names are green, and no input of an existing test was changed to get there.
- After a change of a script of this skill its tests pass, from the folder of the skill: `node --test scripts/test/` ([scripts/test/count-solver-steps.test.mjs](scripts/test/count-solver-steps.test.mjs)).
