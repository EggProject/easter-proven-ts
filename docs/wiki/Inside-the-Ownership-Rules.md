How the plugin finds a second holder of an object, and what the prover may keep after a call because of it. Read this before you change `CP401`, `CP402`, `CP403` or `CP404`. [One owner at a time](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time) has the rules for the checked code.

## The walk

```mermaid
flowchart TD
  A["ownershipWalker walks a function or the top level of a module in the order of execution"] --> B["Each variable has holders: who can change its value"]
  B --> C{"What happens to the value?"}
  C -->|"passed to an Owned parameter"| D["Moved: a later use is CP401. A value the function does not own is CP402"]
  C -->|"returned, or stored outside"| E["A value the function does not own is CP403. A value the function owns is moved when it is stored outside"]
  C -->|"captured by a function that runs later"| F["Moved into the inner function: a later use is CP403. A value the function does not own is CP402"]
  C -->|"used after an await"| G["A mutable borrowed value is CP402"]
  C -->|"passed twice to one call that can change it"| H["CP403"]
```

The code is in [ownership.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership.go) (holders and messages), [ownershipwalk.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownershipwalk.go) (statements, expressions, captures) and [ownershipcalls.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownershipcalls.go) (calls, and who holds the result of an expression).

## Holders

| Kind                      | Who holds the value                                                                    |
| ------------------------- | -------------------------------------------------------------------------------------- |
| `holderLocal`             | the function: a variable it declares                                                   |
| `holderOwnedParameter`    | the function: a parameter with `Owned`                                                 |
| `holderBorrowedParameter` | the caller: any other parameter, and `this` in a method, a constructor and an accessor |
| `holderOuter`             | the code around the function: a variable declared outside it                           |
| `holderCaptured`          | this function, which runs later and took the value from the function it is written in  |
| `holderUnknown`           | nobody the analysis knows, such as `this` outside a method                             |

Only the first two kinds may be moved, stored and returned. A variable has no holder when the plugin does not analyse the file that declares it, such as the standard library or a declaration file. A variable that is imported from another module has none either: its name in the importing file is a symbol of its own, without a declaration of a value, and `holderOf` in [ownership.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership.go) does not follow it. For a value without a holder no error is reported when it is moved, stored or returned, see [What is not checked](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time#what-is-not-checked).

- **What an expression holds:** a second variable has the holders of the first. An object or array literal has those of the values in it, and those of a spread only when its parts are objects. A call of a project function returns a new value. An array method returns the array or its elements. Any other call may return its receiver or any argument. A call into an excluded package is not tracked, except when its types come from `@types`: the files there are not excluded.
- **Which values count:** `mutableShape` decides by the declared type and `mutableType` by the TypeScript type when none is declared. Numbers, strings, booleans, literals, functions, classes as values and declared types that are `readonly` all the way down do not count. `mutableType` does not look at `readonly`, so without a declared type a `readonly` object counts. A type the plugin cannot resolve counts. `Owned` applies to every value that can be an object, also to a `readonly` one.
- **The receiver of a method:** a call of a project method lends the receiver to its `this` parameter (`lentReceiver`), so `box.join(box.item)` passes the same object twice and is `CP403`. A `this` parameter declared `Owned` takes the receiver over. A function of any kind that declares a `this` parameter has it as a parameter.
- **Paths:** after an `if` or a `? :` a value moved on one of the paths that go on is moved. A loop is walked twice, so the second pass sees what the first one moved. The parts of `switch`, `try` and a label may each run or not.
- **`Owned`** is a plain alias that the checker drops. `ownedInner` in [contracts.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/contracts.go) reads it from the annotation, and everything else sees the type inside it. `checkOwnedPlacement` in [rules.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/rules.go) reports `Owned` in any place but the type of a parameter as `CP404`.

Tests: `TestSecondHolderIsReported`, `TestThisIsABorrowedParameter`, `TestEveryMutableValueHasOneHolder` and `TestOwnedOutsideAParameterIsReported` in [ownership_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership_test.go).

## A function inside the function

| The inner function                                                                                   | Code                      | What it does with a captured mutable value                                                                                                                            |
| ---------------------------------------------------------------------------------------------------- | ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| called where it is written, or the callback of an array method, and does not `await`                 | `runsOnlyHere`            | uses it during the call                                                                                                                                               |
| a `function` declaration or a `const` that is only called, and does not `await`                      | not `escapes`             | uses it during the call; the value cannot be moved afterwards                                                                                                         |
| written as an argument of a function of the project                                                  | `passedToProjectFunction` | a borrowed value is `CP403`; an own value gives no error, but cannot be moved afterwards. A mutable argument of the same call may not be a value it captured: `CP403` |
| anything else: returned, stored, given to `setTimeout` or `then`, or an `async` function that awaits | `holdsLater`              | takes it. A later use outside is `CP403` and not `CP401`, because the inner function still holds it                                                                   |

A function that took a value may change it and store it in another value it took. It may not move it on, return it or store it elsewhere, because it can run more than once.

`awaited` in the state is the first `await` on the path. A mutable borrowed value used after it is `CP402`, reported once for each value. A variable declared outside the function gets no such error.

Tests: `TestLaterFunctionHoldsWhatItCaptures` and `TestCallbackOfAProjectFunctionKeepsItsBehaviour` in [ownership_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership_test.go), `TestAsyncFunctionThatAwaitsHoldsWhatItCaptures` and `TestBorrowedParameterUsedAfterAnAwaitIsReported` in [promises_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/promises_test.go).

## What the caller knows after a call

```mermaid
flowchart TD
  A["Call of a project function"] --> B{"changesOnlyItsParameters?"}
  B -->|no| C["Every mutable field and array is read again"]
  B -->|yes| D{"Does a mutable parameter get a value the prover does not know?"}
  D -->|yes| C
  D -->|no| E{"Type of the parameter"}
  E -->|"readonly all the way down"| F["The argument keeps every fact"]
  E -->|"mutable, keeps the conditions of the argument"| G["The argument has the type of the parameter"]
  E -->|"mutable, without a condition of the argument"| H["The same, and nothing is known about the argument from the next change on"]
```

- **`changesOnlyItsParameters`** walks the body of the called function once and remembers the answer. It is true when every write, also in inner functions, goes to a mutable parameter or to a value the function created, and every call is a `Math` or `Number` method, an array method, `new` of a class of the standard library, or a project function for which the same holds and whose mutable parameters get only such values. A recursive call, a write to `this`, JSX and any other call make it false.
- **`lendingOf`** in [lending.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/lending.go) applies the answer. `renew` carries the facts of a `readonly` argument into the new [epoch](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Prover#epochs). For a mutable parameter `identity.contract` gives the declared type for that epoch. A type that does not keep the conditions is applied only to a value that was not read from a field or an element, because the object or array around it would give it its own type again.
- **What the called function has to keep:** `obligateBorrowedAt` proves a borrowed parameter against its declared type at every return, at the end of the body and at every `await`, when it was changed through a name without the condition or given to a parameter with a weaker one.

Tests: `TestReadonlyBorrowOfAnUnknownCalleeKeepsNoFacts` and `TestMutableBorrowRecomputesFactsFromTheCalleeContract` in [ownership_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership_test.go).

`Analyzer.WithoutOwnership` switches the rules and these facts off. Only tests call it, to show which proof needs them (`TestReadonlyBorrowKeepsFactsOnlyWithOwnership` in [ownership_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership_test.go)). What the rules do not see is in [One owner at a time](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time#what-is-not-checked).
