Why a check takes long, and what you can change in the checked code.

## Where the time goes

- A question about the ranges of numbers alone, such as whether a counter stays an integer, needs no solver, and neither does a script that this check asked before ([Inside the solver](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Solver#a-query)). Every other query is at least one z3 process, and they run one after the other. A query about the length of a text can need a second one, and so can a query that the plugin first asks with only what it depends on ([Inside the solver](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Solver#what-a-question-leaves-out)). Every return, argument and write to a type with a condition has to be proven, an object once per field with a condition. What is already known needs no query, such as a value that is passed on with the type it was checked with. A table of literals needs one for all its rows, and further ones only when that one does not prove every row ([Inside the prover](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Prover#execution)).
- A query the solver cannot decide runs to the limit of 70,000,000 steps, a loop that Spacer cannot decide to 65,000,000. These are the slow ones, and they end as `CP200`. The fixture [cp200-unsupported](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/cp200-unsupported/src/main.ts), three functions in 19 lines, took 18.4 s and 19.6 s in two measurements of 2026-12-23 for this reason ([docs/performance.md](https://github.com/EggProject/easter-proven-ts/blob/main/docs/performance.md)).
- A query also ends as `CP200` when z3 needs more than 512 megabytes (`MemoryLimit` in [settings.go](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/settings/settings.go)).
- Products and quotients of variables are expensive, and how expensive depends on chance. A product whose sign decides the goal, or whose factor is from -1 to 1, is cheap, because the query states this ([Inside the solver](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Solver#how-a-value-is-written)): the counterexample for `isBulk(quantity) ? price * quantity * 0.9 : price * quantity` in that fixture takes 2,341,643 steps.
- A query has the facts that are connected with its goal and its path. When these do not prove the goal, it is asked again with all facts of the function, so a long function makes a wrong or undecided condition expensive.
- The first run also compiles the plugin.

## What helps

1. Repair the `CP200` errors first whose reason contains `resource limit (rlimit) exhausted` or `memory limit exhausted`: their queries ran to a limit.
2. Move a product or a quotient into a small function whose return type has a condition. The caller then uses the condition and not the arithmetic:

   ```ts
   export function lineTotal(
     price: PositiveOrZeroNumber,
     quantity: PositiveOrZeroNumber,
   ): PositiveOrZeroNumber {
     const total = price * quantity;
     if (total === Infinity) {
       throw new RangeError("line total too large");
     }
     return total;
   }
   ```

3. Split a long function in the same way.

No option makes a check faster or gives it more steps. The answer does not depend on the speed of the machine, so a slow machine is no cause of a `CP200`.

There are no measurements for projects of hundreds of files.

Sources: [one process per script](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/smt/solver.go), [the limit](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/settings/settings.go), [the facts in a query](https://github.com/EggProject/easter-proven-ts/blob/main/packages/plugin/go/analyze/report.go), [the function above](https://github.com/EggProject/easter-proven-ts/blob/main/tests/fixtures/parse-price/src/main.ts), [the measurements](https://github.com/EggProject/easter-proven-ts/blob/main/docs/performance.md).
