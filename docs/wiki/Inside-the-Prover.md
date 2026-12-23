How the prover in `packages/plugin/go/analyze` executes a function, what it keeps about objects and arrays, and how it decides loops and promises. Read this before you change what is proven. [How the proof works](https://github.com/EggProject/easter-proven-ts/wiki/How-the-Proof-Works) shows the same from the side of the checked code.

| File                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | Content                                              |
| ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------- |
| [shapes.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/shapes.go), [contracts.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/contracts.go)                                                                                                                                                                                                                                                                                                                                                                                 | declared types                                       |
| [prove.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/prove.go)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | statements and expressions, unknown values           |
| [calls.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/calls.go), [lending.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/lending.go)                                                                                                                                                                                                                                                                                                                                                                                       | calls, what is known after them                      |
| [obligations.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/obligations.go), [report.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/report.go)                                                                                                                                                                                                                                                                                                                                                                             | what has to be proven, the decision and its message  |
| [values.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/values.go), [objects.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/objects.go), [members.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/members.go), [aliases.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/aliases.go)                                                                                                                                                         | objects, writes to fields and elements, second names |
| [arrays.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/arrays.go), [arrayoperations.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/arrayoperations.go), [folds.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/folds.go)                                                                                                                                                                                                                                                           | elements, array methods, `reduce`, `sort`            |
| [loops.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loops.go), [loopstatements.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loopstatements.go), [invariants.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/invariants.go), [loopdecisions.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loopdecisions.go), [loopunrolling.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loopunrolling.go) | loops                                                |
| [promises.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/promises.go)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | `await`, `then`, `Promise.all`                       |

## A declared type is a shape

`shapeOf` turns an annotation into a `shape`: a scalar (a condition type, `number`, `string` or `boolean`), a literal, `bigint` or `symbol`, an object with its fields, an array, a tuple, a union, an intersection, a `Map`, a `Set`, a function or `object`. The fields of a class include its parameter properties and methods, those of an interface what it extends.

- The proof (`obligateShape`) and the runtime check ([checks.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/checks.go)) both follow the shape.
- `shapeUnsupported` is a type the plugin cannot check that has a condition written in it: `Promise<NonNegative>` in a field, a generic type of the project, an index signature. It is `CP200`.
- `shapeAnything` asks for nothing: `any`, a type parameter, a type declared outside the project without a condition in it. An object type in a place the plugin cannot check, such as `Box<Item>`, ends here too and is [a known hole](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#wrong-programs-that-pass).

Tests: `TestRecursiveTypeEnds` and `TestFieldReadCarriesTheFieldCondition` in [structures_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/structures_test.go).

## Execution

The body of each function, each field initializer and the top level of each module run once, with SMT constants for the values. The callback of an inlined `forEach` (its body is executed in place of the call) runs as the body of a loop of its caller and not a second time on its own.

- **Obligations** (conditions that have to be proven at one place) are recorded where a value enters a place with a declared type: a return, an argument (each argument of a rest parameter is an element), a variable, a default value, a field initializer, a write to a field or an element, and the elements that `push`, `unshift`, `splice` and `fill` add. An object is proven field by field and an array element by element. `obligating` ends a recursive type: a checked object of a type that is already being proven adds nothing.
- **Facts are hypotheses for z3.** The prover itself draws no conclusion from them. It keeps terms: a `let` holds its current term, and the result of a generic function is one of its arguments of that type.
- **An object** (`objectValue` in [values.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/values.go)) is a literal with its fields, a checked object whose fields are read when the code reads them, or two objects chosen by a condition.
- **`undefined`** is a condition beside the value (`absent`). A place that is not optional gets the obligation that this condition is false.

Tests: `TestCallArgumentsAreProven` and `TestGenericCallPropagatesTheArgument` in [propagation_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/propagation_test.go), `TestRestArgumentsAreElements`, `TestFieldAndElementWritesAreObligations` and `TestUndefinedIsAValueOfTheTypesThatAcceptIt` in [structures_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/structures_test.go).

## Unknown values

`opaqueOf` gives a construct without a model a new constant of its TypeScript type and records what it stands for. When z3 disproves an obligation, `opaqueConnected` looks for such a constant in the goal, the value and the path, and in every hypothesis that shares a constant with them, repeated until nothing is added. One hit makes the result `CP200` and not `CP100`, because the counterexample may rest on a value that never occurs ([cp200-unanalysed-hypothesis](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/cp200-unanalysed-hypothesis/src/main.ts)).

`havoc` makes the variables that a statement assigns unknown. [The table in How the proof works](https://github.com/EggProject/easter-proven-ts/wiki/How-the-Proof-Works#when-a-fact-is-dropped) lists the statements. A `catch` starts with everything unknown that the `try` block assigns, a `finally` with everything the whole statement assigns, and what the `finally` assigns is unknown after it. A `let` that an inner function assigns is unknown at every read, except in an inlined `forEach`.

Tests: [loops-unproven](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loops-unproven/src/main.ts) and [wiki-errors](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/expect.json) fail when `havoc` keeps a value.

## Epochs

`epoch` counts the moments at which other code can have changed an object: a call, a write to a field or an element, `delete`, an `await`, a loop, an unknown construct. A mutable field or array read in an older epoch is read again as a new value of its type. A `readonly` field or array keeps its value.

- A call of a `Math` or `Number` method starts no epoch.
- A call of an array method that the prover has a model for starts none of its own: `call` in [calls.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/calls.go) returns before it counts. The array has to be one the prover knows; the result of `text.split(",")` is none. These are the calls; every other call of an array method starts an epoch:
  - `includes` with one argument. `includes` of a string is an ordinary call.
  - `map`, `filter`, `flatMap`, `every`, `some` and `find` with one argument, a callback written in the call with at most one parameter (`arrayOperation` in [arrayoperations.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/arrayoperations.go)).
  - `reduce` and `reduceRight` with a callback written in the call that is neither `async` nor a generator and has exactly two parameters, both plain names, when the accumulator starts as no number, string or boolean (`foldCallback` and `fold` in [folds.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/folds.go)). A start value that is a call or not understood, such as `new Map()`, `null` or `0n`, starts an epoch itself. With a number, string or boolean the call is a loop, which starts one.
- A write or a changing call in the callback of such a call starts an epoch only when the prover runs the callback in place of the call, and it runs only an [inlined](#arrays) one. In a callback with more than one statement, a destructured parameter or `async`, and in a generator, the change is missed. In an inlined callback:
  - `every`, `some` and `find` see the change at the call.
  - `map` and `filter` see it from the moment an element of the result is read: by its index, by `includes`, or by an inlined callback of `every`, `some` or `find` of the result. `length`, destructuring and spread read no element.
  - `flatMap`, and `reduce` and `reduceRight` of the kind above, never see it.
- A change that is missed is [a known hole](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#wrong-programs-that-pass).
- An object or array literal in a `let`, or in a variable that `scanScope` finds used for more than reading, keeps only its declared type after the next epoch. `bound` in [prove.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/prove.go) does this.

Tests: `TestReadonlyFieldIsTheSameValue` in [structures_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/structures_test.go), `TestArrayFactsAreLostWhenTheArrayCanChange` and `TestScanScope` in [propagation_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/propagation_test.go).

## A second name without the condition

Every object and array has an `identity`, shared by its copies and linked to the container it was read from. Stored in a place whose type does not keep its conditions (`preserves`), it is exposed. From the next epoch on nothing is known about it, about what it contains and about the containers around it (`stale`).

- Such places are a typed variable, a parameter, a field, an element, a cast other than `as const` and a destructuring with a type. `delete` of a field exposes the object too, and so does an inner function that does more than read it.
- `aliasedSince` marks an exposure by code the prover analyses. An exposure to other code (an unresolved call, the standard library, a spread argument, an inner function) goes through `exposeUnanalysed` and is no alias. Only an alias makes the function prove a borrowed parameter again [when it returns](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Ownership-Rules#what-the-caller-knows-after-a-call).
- A write through an array is proven against the declared type of the expression it is written through (`writtenElement`), so a write through a name without the condition is allowed and makes the facts unknown.

[The ownership rules](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Ownership-Rules) exclude a second name for a parameter outside the function, except in [the cases they do not check](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time#what-is-not-checked).

Tests: the fixture [aliasing](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/aliasing/src/main.ts), and `TestBorrowedParameterChangedThroughAnAliasIsUnprovenWhenItReturns` in [ownership_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/ownership_test.go).

## Arrays

A snapshot of an array holds its length, its listed parts or a function that makes an arbitrary element, and the facts that hold for every element. An element is a constant with the facts of its type, valid under the condition that the index is inside the array.

- `map` and `filter` make an array whose arbitrary element comes from an arbitrary element of the source. `flatMap` never reads the source: its element is a new value of the element type its callback declares as the return type.
- `every`, `some`, `find` and `includes` add a fact for every element. It is written out for each element the function reads, before or after the call, and for each listed element of a literal. The opposite case gets a witness: one element that shows it. A witness is an element only under its own condition (`elementWhen`).
- A callback is inlined when it is one expression or one `return`, it has at most one parameter, which is a plain name, and it is neither `async` nor a generator (`callbackResult`, `inline`). `flatMap` never inlines. What is known otherwise is in [How the proof works](https://github.com/EggProject/easter-proven-ts/wiki/How-the-Proof-Works#what-is-understood).
- `sort` and `toSorted` keep the length and the elements with their facts (`permutation`). A value read from the result is a new unknown constant equal to an element (`unordered`): its facts hold, and a disproof that needs its position is `CP200`.

Tests: `TestMapAppliesTheCallbackToEveryElement`, `TestEveryAppliesToEveryElementRead`, `TestWitnessExistsOnlyInItsCase`, `TestFilterAndFlatMapElements` and `TestReduceIsALoopAndSortIsAPermutation` in [structures_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/structures_test.go).

## Loops

```mermaid
flowchart TD
  A["runLoop: each number, string or boolean assigned in the loop becomes a constant; the body runs once"] --> B["Houdini: drop the candidates that fail at the start or after one iteration"]
  B --> C["The candidates left are one hypothesis: the invariant"]
  C --> D{"Does z3 prove the obligation with it?"}
  D -->|yes| E["Proven"]
  D -->|"no, and it depends on the loop"| F{"Spacer: is there an invariant over the dropped candidates, the goal and the booleans?"}
  F -->|yes| E
  F -->|"no answer or none"| G{"Unrolling: does a real run of up to 3 iterations break it?"}
  G -->|"yes, without an unknown value"| H["CP100 with the iterations"]
  G -->|no| I["CP200 with what was tried"]
```

- **Candidates** (`loopCandidates` in [invariants.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/invariants.go)) are the facts tried as an invariant: every condition of the library for each number and string the loop assigns, each boolean, that a variable is defined, and the condition of the loop.
- **State.** An assigned variable that existed before the loop gets two constants, its value and whether it is `undefined` (`loopSlot`). An object or an array assigned in the loop is unknown. `for`, `while`, `do...while`, `for...of`, `forEach`, `reduce` and `reduceRight` all run through `runLoop`.
- **Houdini** ([invariants.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/invariants.go)) asks z3 for all candidates at once and drops each one the counterexample makes false. When z3 gives no answer, it asks for each candidate alone. A candidate may mention only the state and constants from before the loop (`mentionsOnly`).
- **Spacer** ([loopdecisions.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loopdecisions.go)) is z3's engine for Horn clauses. The relation `Invariant` has only boolean arguments: over a number the pinned z3 gives no answer, over the truth of the candidates it finds implications between them (`TestSpacerAnswersUnknownOverFloatingPointState` and `TestSpacerFindsAnImplicationOverPredicates` in [horn_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/horn_test.go)). `sat` is an invariant ([what the answers mean](https://ece.uwaterloo.ca/~agurfink/ece750t29f18/assets/pdf/07_CHC_LIA.pdf)). `unsat` says that these booleans allow none, and is no counterexample. The [guide of z3](https://microsoft.github.io/z3guide/docs/fixedpoints/engineforpdr) names no floating point among the domains of the engine.
- **Unrolling** ([loopunrolling.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loopunrolling.go)) runs the body again from the start of the loop. The obligations of these runs are dropped, their hypotheses stay. An iteration over an array reads the element at its own position (`iterationElement`), so the iterations are a real run. [How the proof works](https://github.com/EggProject/easter-proven-ts/wiki/How-the-Proof-Works#loops) lists the loops for which this does not hold and that are not unrolled.

Tests: [loops-proven](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loops-proven/src/main.ts) needs the candidates, [loops-wrong](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loops-wrong/src/main.ts) needs Houdini to drop the wrong ones and the unrolling to find the counterexamples, and [loops-unproven](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/loops-unproven/src/main.ts) needs `iterationElement`. The tests of Spacer are named above.

## Promises

- `Promise<Type>` is understood as the declared return type of a function (`promisedType`): its returns are proven by the value they resolve to.
- `settled` gives the value of an `await` for [the forms with a model](https://github.com/EggProject/easter-proven-ts/wiki/How-the-Proof-Works#what-is-understood) and for a value whose type has no `then` (`mayBeThenable`). Any other promise settles to an unknown value.
- An `await` starts an epoch, and the borrowed parameters are proven there as at a return, because the caller runs again (`obligateBorrowedAt`).
- An `async` callback and a generator are never inlined: their expression is not their result.

Tests: `TestModelledPromiseFormsAreProven`, `TestUnmodelledPromiseFormsAreUnproven` and `TestBorrowedParameterChangedThroughAnAliasIsUnprovenWhenItAwaits` in [promises_test.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/promises_test.go).
