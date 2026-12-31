---
name: plugin-performance
description: >-
  Keeps the time and the memory of the plugin in proportion to the checked program: seven kinds of defects with the
  method that avoids each one, and the test that finds it. Loaded when Go code under packages/plugin/go is written,
  changed or reviewed, when a check is slow or runs out of memory, when a growth test fails, or when a query, a walk or
  a copied state is added ("the plugin is slow", "out of memory", "TestAProgramTwiceAsLargeTakesTwiceAsMuch fails").
---
# Performance of the plugin

## When to use

- Go code under `packages/plugin/go` is written, changed or reviewed.
- `ttsc check` or `ttsc build` is slow or needs much memory on some program.
- A growth test or a test that counts queries fails.

A program that is twice as large needs about twice the work. One more branch, call or type level never doubles it. A repair after the fact costs far more than the right method in the first version, because each of these defects passes every test with a small program.

## Procedure

```mermaid
flowchart TD
    A["Read the table: which kinds can the change contain?"] --> B["Write the change with the required method"]
    B --> C{"Does it walk, copy, compare or ask z3 for something new?"}
    C -->|no| G["Snapshot of all diagnostics and queries, before and after"]
    C -->|yes| D["Generator of a program with many of these things, and the test of its kind"]
    D --> E{"Does the test fail without the method?"}
    E -->|no| D
    E -->|yes| G
    G --> H{"Same diagnostics, no unexplained query?"}
    H -->|no| B
    H -->|yes| I["Measure, and write the numbers down"]
    I --> J(["Done"])
```

1. **Find the kinds** that the change can contain in the table below, before you write it.
2. **Write a generator for the new shape:** a small function that returns a program with `n` branches, calls, names or types. Programs of people are too small to show the growth. When the change compares each of one thing with each of another, such as every write with every receiver, write one generator for each form that the two can have: "Pitfalls", "A growth test with one form only".
3. **Add the test of the kind.** It fails when you take the method out again. When it does not, the program does not reach the code: make the step do more (write the object, use a `let`, ask for a proof), and not the limit smaller.
4. **Compare every fixture and example** before and after: the same code, file, line and text of each diagnostic, the same emitted files, and the number, the bytes and the steps of the queries (`count-solver-steps.mjs` of the skill `prover`). A gain that changes a diagnostic is a change of the proof and needs its own reason.
5. **Measure before the review** time and peak memory of the generated programs, on the base branch and on the change, and add a row to `docs/performance.md` with the numbers and with what was tried and rejected. After the repairs of the review, measure again beside the CI ("The review" of the skill `pull-requests`) and write the numbers into the pull request; correct the row only when they changed noticeably, because a new commit starts the CI again.

## The seven kinds of defects

| Kind | Forbidden | Required | Test that finds it |
| --- | --- | --- | --- |
| Superfluous question | A query for a goal that is constant, a hypothesis or already decided | First what the plugin knows, then the cheap procedure (unrolling), then the expensive one (Spacer) | `expectQueries` in `knowngoals_test.go`: a fixed number of queries. The loss is linear, so a growth test does not see it |
| Tree in place of a graph | A recursion without a set of visited elements, or with one that belongs to the current way only | One set for the whole search, and a limit where a type can grow without end (`typesearch.go`) | `expectGrowth` in `growth_test.go`: two more steps allocate at most 1.5 times as much |
| Text that doubles | A finished formula written into another one more than once | A name for the shared part, a `let` (`named` in `smt/shared.go`) | `TestAFormulaGrowsWithTheProgram` in `formulasize_test.go`: the bytes of the queries |
| Repeated copy | `slices.Clone`, `maps.Clone` or joining texts in a loop or for each path | A table whose copies share what they have in common (`sharedMap`, `sharedList`), and only the difference is passed on | `growthperdoubling_test.go`: twice the size allocates at most three times as much |
| Superfluous rounds | A comparison in a fixed point that sees data no proof uses, such as the place of a message | One result for each circle of calls (`components.go`); only a new fact counts as a change | `growthperdoubling_test.go` |
| Walk for each name | A walk through the scope or the file to answer a question about one name | One table of all uses, made once for each file (`nameuses.go`) or function | A count of the kept answers, as `TestTheNamesOfAFileAreReadOnce`. Memory does not show a walk that allocates nothing |
| Discarded work | A result that the command does not read, or the same input loaded twice | Only on request, once: `WithoutRuntimeChecks` for `check`, `LendFrom` for the second program of `build` | A test that the result is absent or shared, as `TestTheBuildParsesOnlyTheRewrittenFiles`. The loss has a constant factor, so the review looks for it |

## Pitfalls

- **A memory test in parallel with others** measures their memory too. A test that calls `allocated` has no `test.Parallel()`, analyses one program first to load what every later one uses, and subtracts the empty program. Without that subtraction the constant part hides the square.
- **A growth test with one form only:** the first growth test of a change that compares every write with every object wrote into plain object literals, and twice the size allocated 1.9 times as much. With a `Record`, a class that fills it and a copy in each module, twice the size allocated 5.8 times as much, and 200 modules took 62 seconds in place of 0.65. Neither the tests, nor 13,440 made-up programs, nor the review showed it, only the measurement, and that ran after the review, so the programs and the tests had to run once more.
- **The time as a test:** it depends on the load of the machine, so it fails without a defect and passes with one. Allocated memory, queries and counted answers do not.
- **A limit for each call:** a search with a limit of its own for every call still takes calls times limit. One limit ends the whole search, also in the depth, and what it leaves out is unknown, never proven.
- **An answer kept from inside a circle:** the answer to a question about a recursive type or function rests on an assumption until the circle is closed. Keep it only when nothing unfinished was used (`typequestions.go`, `unfinished` in `effects.go`); otherwise a later question gets a wrong answer, and a wrong program passes.
- **An answer kept under too small a key:** a kept answer, and the set of a walk too, is right only for a question that agrees in everything the answer was made from. When the key leaves one of these out, the first question answers for the others: a wrong program passes or a correct one is refused, depending on the order of the code. Three keys were too small: the names of a key variable were kept for its symbol, but the type predicates that count for it depend also on the file that asks and on the name of the variable there (`askedVariable`); the functions behind a member of an array were kept for "is an array", but they depend on the whole type of the array, because a `readonly number[]` can have one that a `number[]` cannot (`fittingMembers`); and a walk kept the identity of an object, but a literal has no type and the variable that holds the same object has one (`visitedValue`). So list what the function reads besides its parameters and which parts of a parameter it uses, and put each into the key, or work that part out again for every question. The test has for each part of the key two questions that differ only in this part, asks them in both orders, checks that the wrong use is the only one reported, and fails when this part alone is taken out: two questions that differ in two parts do not show that one of them is missing. `TestAKeyIsNamedInEachFile` does this for the file and for the name in it.
- **An order that changes the counterexample:** a shorter formula with the parts in another order gives z3 another search. A proven function became `CP200` with `:named`, and one query needed 41 percent more steps with `define-fun`. Keep the order of the parts, and compare the steps of every query, not only the sum.
- **Two maps that do not come from one map:** each `newSharedMap` numbers its own keys, and `differences` reads both maps with the numbers of the first. So it pairs the values of different keys, and a wrong program can pass. Compare or join only states that come from one state, and get an empty one with `emptied`, not from `newSharedMap`.
- **A value that is held twice:** a condition that chooses between two objects, and a literal that names one object twice, make a graph of the values, also in a program with no recursive type. So a recursion through `partsOfValue`, `choices` or the fields of a literal takes a set of the values it has met (`firstVisit`), handed to every call of the search. When it was missing in one search, look at once at all callers of these three: four of them had the same defect, and a review finds them one by one.
- **A generator that measures TypeScript:** long chains of conditions or of `+` in one function spend most of the time in the checker of TypeScript itself. Look at a profile before you blame or change our code.
- **A question that makes TypeScript write a type out:** the members of a generic conditional type are those of its constraint, and the checker finds it by building the type for every member of a union. One such question took 25 seconds and gigabytes that the checker keeps to its end. Before a member of every type in a project is read, take the names from the annotation, and ask the checker only for the types that can have the answer (`waitingobjects.go`). The generated program of the growth test needs such a type, because a program of plain interfaces shows nothing.
- **A quick answer from the type or from one function:** a test that skips a walk because a name has the type of a number, or because the state of this function does not know the variable, loses a check. A type assertion or a type predicate gives an object such a type, and a captured variable is known only outside. Ask which holders the name has (`canBeObject`, `ownHolders`), and use the type only to say yes sooner, never to say no alone. When a rule of our own answers in place of the checker of TypeScript, let a trial build ask both for every made-up program and print each difference: this showed that the type of an object literal accepts no further member.
- **A gain that removes a check:** the wrong program next to the generated one still has to be reported. Write it for every gain that skips a question or shares a state.

## Checks

- The new test fails without the change and passes with it.
- The tests of the changed functions are green, and `npm run lint:go` reports nothing. "Checks" of the skill `pull-requests` says when the whole selection of the change runs.
- The review of a change under `packages/plugin/go` goes through the seven kinds, first through "Superfluous question" and "Discarded work", which no growth test finds.
