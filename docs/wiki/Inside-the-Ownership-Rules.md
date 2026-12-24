How the plugin finds out what a function does with its parameters, how it finds a second holder of an object, and what the prover may keep after a call because of it. Read this before you change `CP401`, `CP402` or `CP403`. [One owner at a time](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time) has the rules for the checked code.

## The two layers

```mermaid
flowchart TD
  A["ownershipWalker walks the body of a function without reporting"] --> B["functionEffects: what a call does with each argument"]
  B --> C["ownershipWalker walks a function or the top level of a module and reports"]
  B --> D["The prover decides what is known after a call"]
  C --> E{"What happens to a value?"}
  E -->|"passed to a function that stores it"| F["Moved: a later use is CP401. A value the function does not own is CP402"]
  E -->|"passed to an async function that uses it after an await"| G["Moved until the promise settles"]
  E -->|"returned, or stored outside"| H["A value the function does not own is CP403. An owned one is moved when it is stored"]
  E -->|"captured by a function that runs later"| I["Moved into the inner function: a later use is CP403"]
  E -->|"passed twice to one call that can change it"| J["CP403"]
```

The same walker does both walks. In the first one it records into `functionEffects` in place of reporting.

| File                                                                                                                                                                                                                                                 | What it holds                                                                             |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------- |
| [effects.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/effects.go)                                                                                                                                         | `functionEffects` and the inference over the call graph                                   |
| [implementations.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/implementations.go)                                                                                                                         | which functions a call of a method, a getter or a setter can run                          |
| [implicitcode.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/implicitcode.go)                                                                                                                               | code that runs without a call: getters, setters, conversions, iterators, tagged templates |
| [ownership.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership.go)                                                                                                                                     | holders, moves and messages                                                               |
| [ownershipwalk.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownershipwalk.go)                                                                                                                             | statements, expressions, captures and JSX                                                 |
| [ownershipcalls.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownershipcalls.go), [lentarguments.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/lentarguments.go) | calls: who holds the result, and what the effects do to the arguments                     |
| [standardcalls.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/standardcalls.go)                                                                                                                             | the functions of the standard library that write or store an argument                     |

## Effects of a function

`parameterEffect` says of one parameter, and of `this`, whether the function stores it (`kept`, with the place), uses it after an `await` (`awaited`), changes it, returns it, or gives it another type with a type assertion. `functionEffects` adds the outer variables the function writes, whether it runs code the analysis does not see (`unknown`), whether it calls a function value (`callsBack`), and whether it can throw.

- **Functions that call each other:** `visitEffects` finds the strongly connected components of the call graph (Tarjan) and finishes them from the callee to the caller. Inside a component every round starts from the effects of the round before, until nothing changes. So the result does not depend on the order of the files or of the declarations.
- **A body that is not visible** (`invisibleEffects`): the method of an interface, a value of a function type, a function of a package. It may change, store and return every argument and run unknown code. A parameter that is `readonly` all the way down cannot be changed or stored through a mutable name, so its argument keeps its facts. A package in `exclude` is no exception (fixture `exclude-on`).
- **A method** stands for every member of the project that can be in its place (`standingFor`): the one TypeScript resolves, the ones that override it, and members of the same name in a class or an object literal whose type fits. Their effects are joined. Before the plugin asks TypeScript whether a type fits, it looks for a required property the type lacks (`lacksProperty`): TypeScript keeps the answer for every pair of types it compared, and with 1,600 classes that share the name of a method those answers were half of the peak memory. Private names are left out of that question, because a class lacks the static ones of the class it extends (`TestCalleeThatIsChosenAtRunTime`).
- **A generator** counts as returning its arguments, because the iterator holds them.

Tests: `TestEffectOfABodyDecidesWhatTheCallerMayDo`, `TestInvisibleBodyMayDoEverything` and `TestReturnedParameterBelongsToItsCaller` in [effects_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/effects_test.go), `TestGetterIsReadLikeAFunction` and `TestCodeThatRunsWithoutACallEndsTheFacts` in [implicitcode_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/implicitcode_test.go), `TestEffectsDoNotDependOnTheOrderOfFiles` in [ownershipprojects_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownershipprojects_test.go).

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
- **An awaited promise gives the argument back:** `settlesHere` accepts an `await` around the call, a `return` of the promise, and `Promise.all` or `Promise.allSettled` that is awaited itself.
- **Paths:** after an `if` or a `? :` a value moved on one of the paths that go on is moved. A loop is walked twice, so the second pass sees what the first one moved. The parts of `switch`, `try` and a label may each run or not.

Tests: `TestSecondHolderIsReported`, `TestThisIsAParameter` and `TestEveryMutableValueHasOneHolder` in [ownership_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership_test.go), `TestArgumentsOfOneCall` in [effects_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/effects_test.go).

## A function inside the function

| The inner function                                                                                   | Code                      | What it does with a captured mutable value                                                                                             |
| ---------------------------------------------------------------------------------------------------- | ------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| called where it is written, or the callback of an array method, and does not `await`                 | `runsOnlyHere`            | uses it during the call                                                                                                                |
| a `function` declaration or a `const` that is only called, and does not `await`                      | not `escapes`             | uses it during the call; the value cannot be moved afterwards                                                                          |
| written as an argument of a function of the project that neither stores nor returns it               | `passedToProjectFunction` | uses it during the call. A second argument of the same call may not be a value it captured when one of the two can be changed: `CP403` |
| anything else: returned, stored, given to `setTimeout` or `then`, or an `async` function that awaits | `holdsLater`              | takes it. A later use outside is `CP403` and not `CP401`, because the inner function still holds it                                    |

A function that took a value may change it and store it in another value it took. It may not move it on, return it or store it elsewhere, because it can run more than once.

Tests: `TestLaterFunctionHoldsWhatItCaptures` and `TestCallbackOfAProjectFunction` in [ownership_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership_test.go), `TestAsyncFunctionThatAwaitsHoldsWhatItCaptures` and `TestParameterUsedAfterAnAwaitIsHeldUntilThePromiseSettles` in [promises_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/promises_test.go).

## What the caller knows after a call

```mermaid
flowchart TD
  A["Call of a function of the project"] --> B{"Does it change the parameter?"}
  B -->|no| C{"Is the argument a variable of the module, and can the call change more than its arguments?"}
  C -->|no| D["The argument keeps every fact"]
  C -->|yes| E["The argument is read again with its type"]
  B -->|yes| F{"Does the type of the parameter keep the conditions of the argument?"}
  F -->|yes| G["The argument has the type of the parameter"]
  F -->|no| H["The same, and nothing is known about the argument from the next change on"]
```

- **`lendingOf`** in [lending.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/lending.go) applies this. `renew` carries the facts of an unchanged argument into the new [epoch](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Prover#epochs). For a changed one `identity.contract` gives the declared type for that epoch. A type that does not keep the conditions is applied only to a value that was not read from a field or an element, because the object or array around it would give it its own type again. When a changed parameter gets a value the prover does not know, every mutable field and array is read again.
- **What the called function has to keep:** `obligateBorrowedAt` proves each parameter against its declared type at every return, `throw`, `await` and `yield`, when it was changed through a name without the condition or given to a parameter with a weaker one. `obligateBorrowedBefore` does the same before a call that can throw or run code the analysis does not see.
- **A variable of the module** is trusted to have its declared type (`trustedConstant`) when it is a `const` with a declared object or array type and the module neither gives it away nor holds it under a second name. Every function that uses it has to leave it with that type.
- **The result of a call** can be the argument or a part of it. Where the type of one of the two allows a write that breaks a condition of the other (`canBreak` in [resultaliases.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/resultaliases.go)), the facts end with the next write.

Tests: `TestFactsSurviveACallThatChangesNothing`, `TestModuleVariableIsLent`, `TestWeakerReferenceEndsTheFacts` and `TestWriteThroughAnotherReferenceIsSeen` in [effects_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/effects_test.go), `TestMutableBorrowRecomputesFactsFromTheCalleeContract` in [ownership_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership_test.go).

`Analyzer.WithoutOwnership` switches the rules and these facts off. Only tests call it, to show which proof needs them (`TestReadonlyBorrowKeepsFactsOnlyWithOwnership` in [ownership_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership_test.go)). What the rules do not see is in [One owner at a time](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time#what-is-not-checked).
