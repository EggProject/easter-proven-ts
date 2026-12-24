Which facts the prover has at a line of code, how it decides, and when it drops a fact. Read this when a proof fails although you see the fact in the code.

## From the source to the answer

```mermaid
flowchart TD
  A["ttsc loads the program with TypeScript 7"] --> B["Every parameter and return type is written, or CP001, CP002"]
  B --> C["The body of each function runs once with symbols in place of values"]
  C --> D["Each return, argument and write to a type with a condition is a query"]
  D --> E{"z3: can the condition be false?"}
  E -->|no| F["Proven"]
  E -->|"yes, and every value is known"| G["CP100 with the values"]
  E -->|"yes, but an unknown value is involved"| H["CP200 with the reason"]
  E -->|"no answer within the limit"| H
  F --> I{"Any CP error in the program?"}
  G --> I
  H --> I
  I -->|yes| J["Messages, exit code 2, no JavaScript"]
  I -->|"no, and the command is build"| K["JavaScript with a check of every parameter and return value"]
```

A TypeScript error alone also ends with exit code 2, but `build --emit` [writes the JavaScript](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/typescript-error/expect.json) unless the project sets `noEmitOnError`. When the plugin reports an error too, both messages are printed and [no JavaScript is written](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/typescript-error-and-disproof/expect.json).

## What is known at the start of a function

- Each parameter has the condition of its declared type, each field and element of it too. A bare `number` can be any number, also `NaN`. A parameter written with `?` or destructured in the signature is unknown: write `Type | undefined`, and destructure in the body.
- The result of a call has the declared return type of the called function. The body of that function is not used. Two exceptions: a callback written in place for an array method, and a generic function whose return type is its own type parameter, which returns [one of its arguments](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/propagation-proven/src/main.ts).
- A variable declared outside the function is unknown, also a `const` with a number. A callback whose return type has a condition is proven on its own, so the variables of the function around it are unknown there.

## What is understood

| Area      | Known to the prover                                                                                                                                                                                                                                                                                                                                                                           |
| --------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Numbers   | IEEE 754 binary64 with rounding, `NaN`, `Infinity` and `-0`; `+ - * /`, comparisons, `Number.isFinite`, `Number.isInteger`, `Number.isNaN`, `Math.abs`, `floor`, `ceil`, `trunc`, `round`, and `min` and `max` of two numbers                                                                                                                                                                 |
| Strings   | literals, `+`, `===`, and `length` compared with an integer written in the code                                                                                                                                                                                                                                                                                                               |
| Decisions | `if` (a guard in an `else if` or inside a branch is forgotten after the whole statement), `? :` between two numbers, two strings or two booleans, `&&`, `\|\|`, `!`, `switch` with a `return` in its cases (a case does not know the tested value), `throw`, `try` (a guard inside it is forgotten after it)                                                                                  |
| Objects   | fields, spread, destructuring in the body, optional fields compared with `undefined`                                                                                                                                                                                                                                                                                                          |
| Arrays    | elements read below `length`, literals, spread, `map`, `filter`, `flatMap`, `every`, `some`, `find`, `includes`, `reduce`, `reduceRight`, `sort`, `toSorted`; `push`, `unshift`, `splice`, `fill` and a write of an element, on a name or on a field of a parameter ([other forms get no check](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#wrong-programs-that-pass)) |
| Loops     | `for`, `while`, `do...while`, `for...of`, `forEach` with a callback without `return`; [a write in the condition of `while` or `for`](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#wrong-programs-that-pass) is lost, and what a loop tested for every element is not known after it                                                                                     |
| Promises  | `await` of a function that declares `Promise<Type>`, `Promise.resolve`, `Promise.all` over an array written in place, `then` with one callback written in place that declares its return type                                                                                                                                                                                                 |

The callback of an array method is followed when it is written in the call, has at most one parameter, which is a plain name, is neither `async` nor a generator, and is one expression or one `return`. [The callback of `reduce` and `reduceRight`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-repairs/src/guarded-forms.ts) has two, the accumulator and the element. Otherwise:

- One more parameter, [the index](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/index-callback.ts): the result of the method is unknown.
- [More than one statement](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/fold-statements.ts): `map`, `reduce` and `reduceRight` know the declared return type of the callback, `filter` the conditions the elements had before, `every`, `some` and `find` nothing.
- A destructured parameter, an `async` callback or a generator: the same as more than one statement, but the result of `reduce` and `reduceRight` is unknown.
- `flatMap` never follows its callback and knows only the declared return type.

`sort` and `toSorted` keep the length and the conditions of the elements. Their comparator has two parameters and can have more than one statement. The order is not known.

Everything else is an unknown value of its TypeScript type, and a proof that needs it is `CP200`. Two examples are [a template literal with `${...}`](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/coverage-numbers-and-strings/src/template-literal.ts), in whose place `+` is understood, and `Number.isSafeInteger`: of the methods of `Number`, [`isFinite`, `isInteger` and `isNaN`](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/builtins.go) are understood.

## When a fact is dropped

| Event                                                                                                                                                     | What is dropped                                                                                                                                                                                                    |
| --------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| a write, a call (also the `new RangeError(...)` of a guard), a loop, a construct that is not understood                                                   | the value of every mutable field and the length and elements of every mutable array; they are read again with the condition of their type                                                                          |
| an `await`                                                                                                                                                | the same, because other code runs while the function waits                                                                                                                                                         |
| a write or a call after `const plain: { price: number } = item`                                                                                           | everything about `item`: the second name has a type without the condition                                                                                                                                          |
| an inner function that assigns a `let`                                                                                                                    | the value of that `let`, at every read; the condition of its declared type stays, although [the write is not checked](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#wrong-programs-that-pass) |
| a loop with `break`, `continue` or a label, a labelled statement, a `for...in` or `for await` loop, a `switch`, and a `try` for its `catch` and `finally` | the value of every variable assigned in it                                                                                                                                                                         |

A call of a method of `Math` or `Number`, written like `Math.abs(value)`, drops nothing itself. A spread argument, as in `Math.max(...prices)`, drops facts, and a call in an argument drops what it drops elsewhere. Some calls of the array methods `includes`, `map`, `filter`, `flatMap`, `every`, `some`, `find`, `reduce` and `reduceRight` drop nothing themselves: [Inside the prover](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Prover#epochs) lists which. A call or a write inside their callback can still drop facts. `includes` of a string drops facts like any other call. What a call of a project function leaves known about its arguments is in [One owner at a time](https://github.com/EggProject/easter-proven-ts/wiki/One-Owner-at-a-Time#what-a-call-leaves-known).

Do not change an object or an array in the callback of `map`, `filter`, `flatMap`, `every`, `some`, `find`, `reduce` or `reduceRight`: [the prover can miss the change](https://github.com/EggProject/easter-proven-ts/wiki/What-Is-Proven#wrong-programs-that-pass) and keep a fact that is no longer true. [Inside the prover](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Prover#epochs) says when it sees the change.

A fact about a `const` number or string is never dropped, so copy a mutable field into a `const` before a call when you need its old value. A `readonly` field and a `readonly` array keep their values across a call.

## Loops

The plugin looks for an invariant, a fact that is true before the loop and stays true in every iteration. It tries every condition of the library, and each part of such a condition, for each number and string the loop assigns, each boolean, that a variable is defined, and the condition of the loop. When these are not enough, it runs up to 3 iterations from the start to find a real counterexample; that search is not used for a result that depends on several loops, a loop inside a loop, a loop over an array that is mutable or unknown, a read at an index that is not a literal, `reduceRight`, and `reduce` without a start value.

## The same answer on every run

The limit of a query is a fixed number of solver steps, 70,000,000, and never a time; no option raises it. Names of variables do not reach the solver. Renaming and running again are no repairs. A new version of the plugin can bring a new z3 and with it other answers.

## The checks at run time

`npx ttsc build --emit` writes a check of every parameter at the start of a function and of every returned value. They follow the declared type into its fields and elements, decide with operators, `Array.isArray`, `entries()` of a `Map` and `values()` of a `Set`, and throw a `ContractViolation` that names the path. A function that returns `Promise<Type>` checks the value the promise resolves to and rejects it.

Sources: [the callbacks that are not followed](https://github.com/EggProject/easter-proven-ts/blob/main/docs/coverage/calls.md), [`case` and `try`](https://github.com/EggProject/easter-proven-ts/blob/main/docs/coverage/control-flow.md), [a callback with an index](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/wiki-errors/src/index-callback.ts), [the prover](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/prove.go), [calls](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/calls.go), [array methods](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/arrayoperations.go), [loops](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/loops.go) and [their candidates](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/invariants.go), [promises](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/promises.go), [the limit](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/settings/settings.go), [the renaming test](https://github.com/EggProject/easter-proven-ts/blob/main/tests/renaming.test.mjs), [the emitted checks](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/checks.go), [facts of fields and arrays](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/structures_test.go). How the code does this is in [Inside the prover](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Prover) and [Inside the solver](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Solver).
