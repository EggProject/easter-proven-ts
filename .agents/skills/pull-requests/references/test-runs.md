# Which tests run when

One round is everything between two reviews: the repairs, their tests, the push, and the review. The selection of the whole change runs once on the author's machine, before the first review. The CI runs the same selection on the final head, so a second one on the author's machine finds nothing that the CI does not find.

```mermaid
flowchart TD
    A["The findings of a review, or the first version of the change"] --> B["Take the next defect, or the next step of the work"]
    B --> C["Run its own test by name: red before the repair, green after it"]
    C --> D{"Is another one open?"}
    D -->|yes| B
    D -->|no| E["Commit, and bring in the base branch when the review needs it"]
    E --> S{"Has the selection of the whole change run in this work?"}
    S -->|no| F["Run it once, with the linters and the check of the format"]
    S -->|yes| N["Run by name the tests of what changed since the last green run, with the linters and the check of the format"]
    F --> G{"Green?"}
    N --> G
    G -->|no| H["Repair the cause, commit, and repeat only what failed and the tests of the repaired function"]
    H --> G
    G -->|yes| L["Push"]
    L --> I["The review reads this commit"]
    I --> J{"Does a finding have to be repaired?"}
    J -->|yes| A
    J -->|no| K(["The next step of Review rounds in SKILL.md; at the end the CI runs on the final head"])
```

## The steps

1. **During a repair, by name.** Run the test that shows the defect, and the tests of the function that the repair changes. In Go that is `go test ./<package> -run '<name>'`, in Node.js `node --test --test-name-pattern='<name>' <file>`. A whole Go package or all fixtures are no narrow run.
2. **Once in the work, everything that the change affects.** Before the first review, commit, bring in the base branch when the review needs it, so that the result belongs to the commit that the review reads, and run the project's command that selects the tests by the change, without the option for all tests, and its linters and the check of the format. Where another skill names test commands for a change, they are part of this one run, not a step after each repair. Push when all of it is green. A kind of test that was already green on the same files is not run again.
3. **In every later round, only what changed since the last green run.** Run by name the new and changed tests and those of the changed functions, and the linters and the check of the format. Do not start the selection again: for a central file it is nearly every test. A test that this leaves out and that the repair broke is found by the CI.
4. **After a failure, the failed tests only,** with the tests of the function that the repair changed. The selection is not started again.
5. **After the base branch came in,** run the tests of a resolved conflict and of a part that both sides changed, by name. Without such a part no test runs.
6. **While a run goes, do work that changes no file that the tests read,** such as the description of the pull request. An edit of the code makes the run worthless.
7. **The option for all tests is not for a change.** Neither the author's machine nor the CI of a pull request into the default branch runs a test that the change does not affect. The CI on the final head stays required, whatever ran before it.

A result stands for as long as no file changed that the test reads. The same command on the same files is not started again, except to look for a test that is not stable.

## A narrow run that is green without a test

A name that fits no test ends with exit code 0: `go test` prints `[no tests to run]`, and `node --test` counts the file itself as one test that passed. So see the test red before the repair with exactly the command that shows it green afterwards. When it cannot be red, look in the output for its name (`go test -v`).
