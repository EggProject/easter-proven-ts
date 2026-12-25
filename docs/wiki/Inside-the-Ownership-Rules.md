How the plugin finds out what a function does with its parameters, how it finds a second holder of an object, and what the prover may keep after a call because of it. Read this before you change `CP401`, `CP402` or `CP403`. [One owner at a time](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time) has the rules for the checked code.

## The two layers

```mermaid
flowchart TD
  A["ownershipWalker walks the body of a function without reporting"] --> B["functionEffects: what a call does with each argument"]
  B --> C["ownershipWalker walks a function or the top level of a module and reports"]
  K["groupReader reads every form of the body"] --> M["disturbance: what a call is not proven to leave alone"]
  M --> D["The prover decides what is known after a call"]
  C --> E{"What happens to a value?"}
  E -->|"passed to a function that stores it"| F["Moved: a later use is CP401. A value the function does not own is CP402"]
  E -->|"passed to an async function that uses it after an await"| G["Moved until the promise settles"]
  E -->|"returned, or stored outside"| H["A value the function does not own is CP403. An owned one is moved when it is stored"]
  E -->|"captured by a function that runs later"| I["Moved into the inner function: a later use is CP403"]
  E -->|"passed twice to one call that can change it"| J["CP403"]
```

The same walker does both walks. In the first one it records into `functionEffects` in place of reporting.

**Two questions, two defaults.** `functionEffects` says what a body was seen to do, and it names the line of an error. A form the walker does not know leaves no trace in it. So the prover never takes "nothing was seen" for "nothing happens": it keeps a fact only when `disturbance` proves that the call leaves the value alone, and there a form without a rule counts as code that changes and stores everything it gets.

| File                                                                                                                                                                                                                                                                                                                                                                             | What it holds                                                                                       |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| [effects.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/effects.go)                                                                                                                                                                                                                                                                     | `functionEffects` and the inference over the call graph                                             |
| [implementations.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/implementations.go)                                                                                                                                                                                                                                                     | which functions a call of a method, a getter or a setter can run                                    |
| [implicitcode.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/implicitcode.go)                                                                                                                                                                                                                                                           | code that runs without a call: getters, setters, conversions, iterators, tagged templates           |
| [disturbance.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/disturbance.go)                                                                                                                                                                                                                                                             | `disturbance`: what a call is not proven to leave as it is                                          |
| [valuegroups.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/valuegroups.go), [valuegroupforms.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/valuegroupforms.go), [valuegroupcalls.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/valuegroupcalls.go) | `groupReader`: which values of a function can share an object, and what the function can do to them |
| [memberwriters.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/memberwriters.go)                                                                                                                                                                                                                                                         | functions that get into a member without a declaration, such as `Object.defineProperty`             |
| [moduleexports.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/moduleexports.go)                                                                                                                                                                                                                                                         | what other files can change through an export                                                       |
| [trustedconstants.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/trustedconstants.go)                                                                                                                                                                                                                                                   | which constants of a module are trusted to have their declared type                                 |
| [ownership.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership.go)                                                                                                                                                                                                                                                                 | holders, moves and messages                                                                         |
| [ownershipwalk.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownershipwalk.go)                                                                                                                                                                                                                                                         | statements, expressions, captures and JSX                                                           |
| [leavingpaths.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/leavingpaths.go)                                                                                                                                                                                                                                                           | the paths that leave a loop, a `switch`, a `try` or a label early                                   |
| [ownershipcalls.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownershipcalls.go), [lentarguments.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/lentarguments.go)                                                                                                                             | calls: who holds the result, and what the effects do to the arguments                               |
| [standardcalls.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/standardcalls.go)                                                                                                                                                                                                                                                         | the functions of the standard library that write or store an argument                               |

## Effects of a function

`parameterEffect` says of one parameter, and of `this`, whether the function stores it (`kept`, with the place), uses it after an `await` (`awaited`), changes it, returns it, or gives it another type with a type assertion. `functionEffects` adds the outer variables the function writes, whether it runs code the analysis does not see (`unknown`), whether it calls a function value (`callsBack`), and whether it can throw.

- **Functions that call each other:** `visitEffects` finds the strongly connected components of the call graph (Tarjan) and finishes them from the callee to the caller. Inside a component every round starts from the effects of the round before, until nothing changes. So the result does not depend on the order of the files or of the declarations.
- **A body that is not visible** (`invisibleEffects`): the method of an interface, a value of a function type, a function of a package. It may change, store and return every argument and run unknown code. A parameter that is `readonly` all the way down cannot be changed or stored through a mutable name, so its argument keeps its facts. A package in `exclude` is no exception (fixture `exclude-on`).
- **A method** is chosen when the program runs. The member TypeScript resolves and its overrides in subclasses give the effects that are reported. For the proof every function of the project counts that can be reached under the name of the member (`disturbanceByName`), whatever its type is: TypeScript compares types [by their structure](https://www.typescriptlang.org/docs/handbook/type-compatibility.html), and an assertion gives any type, so a type does not prove that a function is not reached. A key that is not known, or that is a number, stands for every function.
- **A method with a weaker parameter** may take the place of the one TypeScript resolves. When it can change the argument, the caller keeps nothing about it (`changesUnderWeakerType`), and the same holds for a `this` parameter (`exposeReceiver`).
- **A generator** counts as returning its arguments, because the iterator holds them.

Tests: `TestEffectOfABodyDecidesWhatTheCallerMayDo`, `TestInvisibleBodyMayDoEverything` and `TestReturnedParameterBelongsToItsCaller` in [effects_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/effects_test.go), `TestGetterIsReadLikeAFunction` and `TestCodeThatRunsWithoutACallEndsTheFacts` in [implicitcode_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/implicitcode_test.go), `TestEffectsDoNotDependOnTheOrderOfFiles` in [ownershipprojects_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownershipprojects_test.go).

## What a call is proven to leave alone

`groupReader` puts the values of a function into groups. Two values are in one group when one can be the other, hold it or be a part of it: an assignment, a literal, a pattern, a captured variable and the result of a call join groups. A group is marked when a place can change it, hold it, return it or give it to code that is not seen. The order of the statements does not count, so a value stored in one branch and changed in another one is found. The method is the points-to analysis by unification of [Steensgaard](https://www.cs.utexas.edu/~pingali/CS380C/2007fa/papers/steensgard.pdf), described also in [these lecture notes](https://www.cs.utexas.edu/~lin/cs380c/handout14.pdf); joining groups only adds what may happen, so it [never loses a case](https://arxiv.org/pdf/1906.01706).

```mermaid
flowchart TD
  A["A node of the body"] --> B{"Is there a rule for its form?"}
  B -->|yes| C["Join the groups it connects, and mark what it does"]
  B -->|"no, but it only evaluates its parts"| D["Read the parts"]
  B -->|no| E["Everything in it is changed and held by code that is not seen"]
  C --> F["disturbance of each parameter"]
  D --> F
  E --> F
```

- **What other files can name** can be changed by them: an exported variable, what an exported function or class captures, and in a file that is no module every name of its top level ([moduleexports.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/moduleexports.go), fixture [changed-by-other-modules](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/changed-by-other-modules/src)). A function in an exported `let` can be replaced by its module, so a call of it through `import * as` counts as code that is not seen (`namesVariable`).
- **`any` and `unknown`** hide that a value is an object: it can go on as a number and come back. Values of these types belong to the group of what comes from outside the function (`hidesType`).
- **A new form of TypeScript** needs no change to stay safe. Without a rule it costs a proof, never a missed error. A form that does nothing but evaluate its parts goes into `evaluatedForms`.
- **Not followed:** a function of a package that is passed on as a value and not called where it is named can replace a method of an object of the project.

Tests: every program of the fixture [argument-changes](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/argument-changes/src) changes an argument in another way, and `TestEachProgramIsJudgedOnItsOwn` in [argumentchanges_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/argumentchanges_test.go) checks each one alone. The fixture [ownership-common-code](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-common-code/src) has correct programs beside the closest wrong ones.

## Holders

| Kind                | Who holds the value                                                                                                                                      |
| ------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `holderLocal`       | the function: a variable it declares                                                                                                                     |
| `holderParameter`   | the function, for as long as it runs: a parameter, and `this` in a method and an accessor. What it does with the value is an effect that its caller sees |
| `holderConstructed` | the object a constructor builds: `this` there                                                                                                            |
| `holderOuter`       | the code around the function: a variable declared outside it                                                                                             |
| `holderCaptured`    | this function, which runs later and took the value from the function it is written in                                                                    |
| `holderUnknown`     | nobody the analysis knows, such as `this` outside a method                                                                                               |

Only the first two kinds may be moved, stored and returned (`owned`).

- **What an expression holds:** a second variable has the holders of the first. An object or array literal has those of the values in it. A call of a project function has the holders of the arguments it returns, and otherwise a new value.
- **Which values count:** `mutableShape` decides by the declared type and `mutableType` by the TypeScript type when none is declared. `mutableType` does not look at `readonly`, so without a declared type a `readonly` object counts. A type the plugin cannot resolve counts.
- **The receiver of a method** is an argument too (`lentReceiver`), so `this.merge(this.names)` passes the same object twice and is `CP403`.
- **An awaited promise gives the argument back:** `settlesHere` accepts an `await` around the call, a `return` of the promise, and `Promise.all` or `Promise.allSettled` that is awaited itself. A `return` inside a `try` with a `finally` block does not count, because that block runs before the promise settles.
- **Paths:** after an `if` or a `? :` a value moved on one of the paths that go on is moved. A loop is walked until a pass moves nothing new, so each pass sees what the one before moved. A path that leaves its block with `break`, `continue`, `return` or `throw` takes what it moved to the place where it goes on: the code after the loop, the next pass, the `catch` clause or the `finally` block ([leavingpaths.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/leavingpaths.go)). A `catch` clause can start from every place of its `try` block, because any of them can throw.

Tests: the fixture [ownership-left-early](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-left-early/src) with programs that leave a loop, a `switch`, a `try` or a label early, `TestSecondHolderIsReported`, `TestThisIsAParameter` and `TestEveryMutableValueHasOneHolder` in [ownership_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership_test.go), `TestArgumentsOfOneCall` in [effects_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/effects_test.go).

## A function inside the function

| The inner function                                                                                                                                                            | Code                      | What it does with a captured mutable value                                                                                             |
| ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| called where it is written, or the callback of an array method or of a function in `immediateCallers`, such as `Map.prototype.forEach` and `Array.from`, and does not `await` | `runsOnlyHere`            | uses it during the call                                                                                                                |
| a `function` declaration or a `const` that is only called, and does not `await`                                                                                               | not `escapes`             | uses it during the call; the value cannot be moved afterwards                                                                          |
| written as an argument of a function of the project that neither stores nor returns it                                                                                        | `passedToProjectFunction` | uses it during the call. A second argument of the same call may not be a value it captured when one of the two can be changed: `CP403` |
| anything else: returned, stored, given to `setTimeout` or `then`, or an `async` function that awaits                                                                          | `holdsLater`              | takes it. A later use outside is `CP403` and not `CP401`, because the inner function still holds it                                    |

A function that took a value may change it and store it in another value it took. It may not move it on, return it or store it elsewhere, because it can run more than once.

A function that runs later and is written inside one that runs at once takes what it captures from the outer function all the same. `items.forEach((): void => { saved.push((): number => total.price); })` takes `total` ([foreach-later.ts](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-library-callbacks/src/foreach-later.ts)).

Tests: the fixture [ownership-library-callbacks](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/ownership-library-callbacks/src), `TestLaterFunctionHoldsWhatItCaptures` and `TestCallbackOfAProjectFunction` in [ownership_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership_test.go), `TestAsyncFunctionThatAwaitsHoldsWhatItCaptures` and `TestParameterUsedAfterAnAwaitIsHeldUntilThePromiseSettles` in [promises_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/promises_test.go).

## What the caller knows after a call

```mermaid
flowchart TD
  A["Call of a function of the project"] --> B{"Is it proven to leave the argument as it is?"}
  B -->|yes| C{"Is the argument a variable of the module, and can the call change more than its arguments?"}
  C -->|no| D["The argument keeps every fact"]
  C -->|yes| E["The argument is read again with its type"]
  B -->|no| F{"Does the type of the parameter keep the conditions of the argument?"}
  F -->|yes| G["The argument has the type of the parameter"]
  F -->|no| H["The same, and nothing is known about the argument from the next change on"]
```

- **`lendingOf`** in [lending.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/lending.go) applies this. `renew` carries the facts of an unchanged argument into the new [epoch](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Prover#epochs). For a changed one `identity.contract` gives the declared type for that epoch. A type that does not keep the conditions is applied only to a value that was not read from a field or an element, because the object or array around it would give it its own type again. When a changed parameter gets a value the prover does not know, every mutable field and array is read again.
- **What the called function has to keep:** `obligateBorrowedAt` proves each parameter against its declared type at every return, `throw`, `await` and `yield`, when it was changed through a name without the condition or given to a parameter with a weaker one. `obligateBorrowedBefore` does the same before a call that can throw or run code the analysis does not see.
- **A variable of the module** is trusted to have its declared type (`trustedConstant`) when it is a `const` with a declared object or array type, starts with a new value, and every place of the project that names it is proven to keep that type. `useKeeps` lists the forms of such a place; any other form ends the trust, and so does a change at a place the prover does not prove, such as the initial value of a field (`isProvenPlace`). Every function that uses the constant has to leave it with its type.
- **The result of a call** can be the argument or a part of it. Where the type of one of the two allows a write that breaks a condition of the other (`canBreak` in [resultaliases.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/resultaliases.go)), the facts end with the next write.
- **A variable that changes during the call** (`changedMeanwhile` in [lentarguments.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/lentarguments.go)) is `CP403` when the callee has a `readonly` field there or a condition that the type of the variable does not keep. The program [captured-indirectly-written](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/argument-changes/src/captured-indirectly-written.ts) passes `raw` to a function that also calls one that writes `raw.price`.

Tests: `TestFactsSurviveACallThatChangesNothing`, `TestModuleVariableIsLent`, `TestWeakerReferenceEndsTheFacts` and `TestWriteThroughAnotherReferenceIsSeen` in [effects_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/effects_test.go), `TestMutableBorrowRecomputesFactsFromTheCalleeContract` in [ownership_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership_test.go). The tests of constants are in [trustedconstants_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/trustedconstants_test.go).

`Analyzer.WithoutOwnership` switches the rules and these facts off. Only tests call it, to show which proof needs them (`TestReadonlyBorrowKeepsFactsOnlyWithOwnership` in [ownership_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership_test.go)). What the rules do not see is in [One owner at a time](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time#what-is-not-checked).
