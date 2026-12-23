Which facts the prover has at a line of code, how it decides, and when it drops a fact. Read this when a proof fails although you see the fact in the code.

## From the source to the answer

```mermaid
flowchart TD
  A["ttsc loads the program with TypeScript 7"] --> B["Every parameter and return type is written, or CP001, CP002"]
  B --> C["The body of each function runs once with symbols in place of values"]
  C --> D["Each return, argument and write to a type with a condition is a question"]
  D --> E{"z3: can the condition be false?"}
  E -->|no| F["Proven"]
  E -->|"yes, and every value is known"| G["CP100 with the values"]
  E -->|"yes, but an unknown value is involved"| H["CP200 with the reason"]
  E -->|"no answer within the limit"| H
  F --> I{"Any error in the program?"}
  G --> I
  H --> I
  I -->|yes| J["Messages, exit code 2, no JavaScript"]
  I -->|"no, and the command is build"| K["JavaScript with a check of every parameter and return value"]
```

## What is known at the start of a function

- Each parameter has the condition of its declared type, each field and element of it too. A bare `number` can be any number, also `NaN`.
- The result of a call has the declared return type of the called function. The body of that function is not used. Two exceptions: a callback written in place for an array method, and a generic function whose return type is its own type parameter, which returns [one of its arguments](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/propagation-proven/src/main.ts).
- A variable declared outside the function is unknown, also a `const` with a number.

## What is understood

| Area      | Known to the prover                                                                                                                                                                                                           |
| --------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Numbers   | IEEE 754 binary64 with rounding, `NaN`, `Infinity` and `-0`; `+ - * /`, comparisons, `Number.isFinite`, `Number.isInteger`, `Number.isNaN`, `Math.abs`, `floor`, `ceil`, `trunc`, `round`, and `min` and `max` of two numbers |
| Strings   | literals, `+`, `===`, and `length` compared with a whole number                                                                                                                                                               |
| Decisions | `if`, `? :` between two numbers, two strings or two booleans, `&&`, `\|\|`, `!`, `switch` with a `return` in its cases, `throw`, `try`                                                                                        |
| Objects   | fields, spread, destructuring in the body, optional fields compared with `undefined`                                                                                                                                          |
| Arrays    | elements read below `length`, literals, spread, `map`, `filter`, `flatMap`, `every`, `some`, `find`, `includes`, `reduce`, `reduceRight`, `sort`, `toSorted`, `push`, `unshift`, `splice`, `fill`                             |
| Loops     | `for`, `while`, `do...while`, `for...of`, `forEach` with a callback without `return`                                                                                                                                          |
| Promises  | `await` of a function that declares `Promise<Type>`, `Promise.resolve`, `Promise.all` over an array written in place, `then` with one callback written in place that declares its return type                                 |

The callback of an array method is followed when it is written in the call as one expression or one `return`. For `map`, `filter` and `flatMap` a longer callback gives only its declared return type; for `every`, `some` and `find` it gives nothing.

`sort` and `toSorted` keep the length and the conditions of the elements. The order is not known.

Everything else is an unknown value of its TypeScript type, and a proof that needs it is `CP200`.

## When a fact is dropped

| Event                                                                                       | What is dropped                                                                                                                           |
| ------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| a call or a write                                                                           | the value of every mutable field and the length and elements of every mutable array; they are read again with the condition of their type |
| an `await`                                                                                  | the same, because other code runs while the function waits                                                                                |
| a write or a call after `const plain: { price: number } = item`                             | everything about `item`: the second name has a type without the condition                                                                 |
| an inner function that assigns a `let`                                                      | the value of that `let`, at every read                                                                                                    |
| a loop with `break`, `continue` or a label, a `for...in` loop, a `switch` that only assigns | the value of every variable assigned in it                                                                                                |

A fact about a `const` number or string is never dropped, so copy a mutable field into a `const` before a call when you need its old value. A `readonly` field and a `readonly` array keep their values across a call.

## Loops

The plugin looks for an invariant, a fact that is true before the loop and stays true in every iteration. It tries every condition of the library for each number and string the loop assigns, each boolean, and the condition of the loop. When these are not enough, it runs up to 3 iterations from the start to find a real counterexample; that search is not used for a loop inside a loop, a mutable array or a read at an index that is not a literal.

## The same answer on every machine

The limit of a query is a fixed number of solver steps, 70,000,000, and never a time. Names of variables do not reach the solver. So renaming, reordering for luck and running again are no repairs, and no option raises the limit. A new version of the plugin can bring a new z3 and with it other answers.

## The checks at run time

`npx ttsc build --emit` writes a check of every parameter at the start of a function and of every returned value. They follow the declared type into its fields and elements, use only operators and `Array.isArray`, and throw a `ContractViolation` that names the path. A function that returns `Promise<Type>` checks the value the promise resolves to and rejects it.

Sources: [the prover](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/prove.go), [calls](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/calls.go), [array methods](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/arrayoperations.go), [loops](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loops.go) and [their candidates](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/invariants.go), [promises](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/promises.go), [the limit](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/solver.go), [the renaming test](https://github.com/EggProject/easter-proven-ts/blob/main/tests/renaming.test.mjs), [the emitted checks](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/checks.go), [facts of fields and arrays](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/structures_test.go). The reasons for the design are in [AGENTS.md](https://github.com/EggProject/easter-proven-ts/blob/main/AGENTS.md).
