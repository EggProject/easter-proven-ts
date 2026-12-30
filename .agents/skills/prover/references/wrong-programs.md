# Wrong programs before the review

Before the review of a change of the plugin, and again after its repairs, wrong programs run on the plugin of the base branch and on the changed one. A review reads only a sample of the forms that a construct can take; these programs go through all of them, and they show at once when the change lets something pass that was reported before.

```mermaid
flowchart TD
    A["Take the complete list of the syntax kinds"] --> B["For each kind: a wrong program where the changed rule meets it, or the reason why there is none; for a rule about types also every kind of type in every use"]
    B --> C{"Is each program really wrong, and each twin correct, as step 3 says?"}
    C -->|no| B
    C -->|yes| D["Check all of them with the plugin of the base branch and with the changed one"]
    D --> E{"Is the control program CP100 in both?"}
    E -->|no| F["Repair the project of the programs: the run shows nothing"]
    F --> D
    E -->|yes| N{"Does the changed plugin refuse both programs of a pair that has not been written in other forms yet?"}
    N -->|yes| O["Write the pair in another form whose correct twin is accepted, or note that there is none, as step 6 says"]
    O --> C
    N -->|no| G{"Does the change let a wrong program pass that the base branch reports, or refuse a correct twin that it accepts?"}
    G -->|yes| H["Repair the change, and keep the program as step 5 says"]
    H --> D
    G -->|no| I{"Does a wrong program pass on both, or do both refuse a correct twin that no row of docs/coverage has as CP200?"}
    I -->|yes| J{"A known defect: can it be repaired in the same work?"}
    J -->|yes| L["Repair it, and keep the program as step 5 says"]
    L --> D
    J -->|no| M["Give it an issue"]
    M --> K
    I -->|no| K(["Delete the project from both checkouts, write the numbers into the pull request, and go on with the tests that step 5 of SKILL.md names"])
```

1. **The list comes from the compiler, never from memory.** A list made by hand lacks exactly the form that nobody thought of, and then every test made from it lacks the form too. [docs/coverage-elements/syntax-kinds.md](../../../../docs/coverage-elements/syntax-kinds.md) has every kind of `SyntaxKind` of the installed TypeScript with a probe, or with the reason why no program contains it, and `tests/elements.test.mjs` fails when one is missing. When the change is about built-in functions, also take [the list of these](../../../../docs/coverage-elements/built-in-functions-and-values.md).
2. **One wrong program for each kind,** with the construct in the place that the changed rule reads: for a rule about calls, for example, as the callee, as an argument and around the call. A probe of the list shows how the construct is written. Where a kind cannot stand there, write down the reason, for example that it is a token of a construct that another program has. Forms that only a combination gives, such as a conditional expression inside a spread, belong to the kind that stands outside. **When the changed rule reads a type, a script also writes the product: every kind of type** (interface, class, generic, mapped, conditional, `infer`, intersection, utility type and the rest of the type nodes of the list) **in every use that the rule reads** (field, key, method, destructuring, element of a loop, callback, optional chain and the like), each once wrong and once correct. The defects that a list of single kinds leaves stand in such pairs, and the correct twin shows when the change refuses correct code.
3. **A program is wrong only when a call returns a wrong value.** Compile the programs without the plugin and run them; one that returns a correct value shows nothing. A correct twin is the opposite: every call of it returns a correct value. When the changed rule is not about a value but, for example, about a missing type (`CP001`) or a second holder of an object (`CP403`), the program is wrong when it breaks this rule, and this run is left out.
4. **The control program** stands in the same project, for example a function that returns -1 as `PositiveOrZeroNumber`. When it is not `CP100`, the plugin did not read the project, and no other result counts.
5. **Both plugins.** Make a worktree of the freshly fetched base branch, in the worktree folder, and run `npm ci` and `npm run solvers:build` in it. Put the same project, with the `tsconfig.json` of a fixture, into a folder below `tests/fixtures/` of each checkout, and run `npx ttsc check --cwd <folder>` in each; the first run in a checkout builds its plugin, which takes minutes. Compare for each program whether it is reported, not the wording. The folder is not committed, and it is deleted before `npm test`, which takes every folder there for a fixture; keep the programs in the temp folder for the run after the review. A program that found a defect stays as a test: when the defect depends on a combination of forms, as the value or the axis that makes it, in a family of [tests/wrong-programs/programs.json](../../../../tests/wrong-programs/programs.json), because the tests then try it in every combination and with its correct twin; otherwise as a fixture. The form of a family stands in the wiki, in ["Programs made to be wrong"](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Ownership-Rules#programs-made-to-be-wrong).
6. **What the result means:**
   - The changed plugin refuses a wrong program and its correct twin: the pair shows nothing about the wrong value, because the plugin says the same without it. Such a `CP200` hid a wrong program that passed. `read<T extends Loose>(shelf: Shelf<T>): PositiveNumber { return shelf.item.price; }` was `CP200`, and so was its twin with `T extends Item`, while `make(): Shelf<Item> { return { item: { price: -1 } }; }` passed without a message on the same plugin (`Shelf<T extends Loose>` has the field `item: T`; `price` is a `number` in `Loose` and a `PositiveNumber` in `Item`). So write the pair again in a form whose twin is accepted, and keep the first one: a concrete type in place of a type parameter, or a value that the function makes in place of one that it reads. Where no form has an accepted twin, the kind counts as undecided, not as reported.
   - The base branch reports a wrong program and the change lets it pass: a regression. It is repaired before the review starts, also when the form is rare. A correct twin that the base branch accepts and the change refuses is one too.
   - Both let a wrong program pass, or both refuse a correct twin: a known defect, which is repaired in the same work or gets an issue, as step 6 of the skill says. A twin that both refuse with `CP200` is none when a row in `docs/coverage` has its construct with the status CP200 or CP200-BY-DESIGN.
   - The base branch lets a wrong program pass and the change reports it: a hole that the change closes. Its row in `docs/coverage` changes.
7. **The pull request** says in its section `## Testing` how many kinds the list has, how many programs ran, how many kinds have none, the commit of both plugins, how many wrong programs each of them let pass, how many correct twins each of them refused, and how many kinds are undecided because no form of them has an accepted twin.

After a repair, the programs run again on the changed plugin, after a repair of the review before the merge; the result of the base branch stays valid as long as the base branch and the programs do not change.

## Where this comes from

- [PROGnosticator, July 2026](https://futures.cs.utah.edu/papers/26FSE-a.pdf) tests translators of source code with one program after the other for each construct of the language, alone and combined, and found 77 defects in seven of them. It lets a language model list the constructs; to take the list from the compiler is our own step, because a test can then show that nothing is missing.
- [FeatureFuzz, January 2026](https://arxiv.org/html/2601.12360v2) combines features of the language in one program, and found 113 defects in GCC and LLVM; [Morgan Stanley, December 2026](https://github.com/morganstanley/hobbes/pull/825) runs 2000 generated programs on every change of a compiler. In our own trial, 850 programs of such a product showed in a minute and a half 74 wrong ones that passed on the first reviewed state of a change, where the list of single kinds had shown no regression; its later repairs closed all of them.
- [NIST, SATE V](https://nvlpubs.nist.gov/nistpubs/SpecialPublications/NIST.SP.500-326.pdf) counts a defect as found only when the tool reports the bad code and not the corrected one: a tool that reports both reaches a discrimination rate of 0 percent. [PrimeVul's pairs, as VulRef uses them, December 2026](https://arxiv.org/html/2612.23103) and [PairCVE](https://www.maxor-global.com/papers/flagged-on-both-sides.en.pdf) count the same way; in PairCVE 55 to 96 percent of the bad files that a tool reported were reported again after the repair. In our own run of 104 pairs, the plugin of the base branch reported every wrong program and refused 95 of the correct twins, so 95 of its 104 reports showed nothing.
- [VibeCheck, September 2026](https://arxiv.org/abs/2609.05978): tests that an agent writes run, but often lack the edge cases. So the agent does not choose the forms.
- [Testora, September 2026](https://dl.acm.org/doi/10.1145/3744916.3764527) runs the same generated tests on the code before and after a pull request, and found 19 regressions this way.
- [TDAD, March 2026](https://arxiv.org/abs/2603.17973): coding agents often break what worked before, and break less when they know what to check before they hand the change over.
