# Which tests run when

One round is everything between two reviews: the repairs, one run of the tests that the change affects, and the review.

```mermaid
flowchart TD
    A["The findings of a review, or the first version of the change"] --> B["Take the next defect, or the next step of the work"]
    B --> C["Run its own test by name: red before the repair, green after it"]
    C --> D{"Is another one open?"}
    D -->|yes| B
    D -->|no| E["Commit, and bring in the base branch when the review needs it"]
    E --> F["Run every test that the change affects, once"]
    F --> G{"Green?"}
    G -->|no| H["Repair the cause, and repeat only the failed tests until they are green"]
    H --> E
    G -->|yes| L{"Is this before the first review of a change of a workflow, of the test runner or of what the tests are started with?"}
    L -->|yes| M["Push, and start the whole CI by hand on the branch"]
    M --> N{"Green?"}
    N -->|no| H
    N -->|yes| I["The review reads this commit"]
    L -->|no| I
    I --> J{"Does a finding have to be repaired?"}
    J -->|yes| A
    J -->|no| K(["The next step of Review rounds in SKILL.md; at the end the CI runs on the final head"])
```

## The steps

1. **During a repair, by name.** Run the test that shows the defect, and the tests of the function that the repair changes. In Go that is `go test ./<package> -run '<name>'`, in Node.js `node --test --test-name-pattern='<name>' <file>`. A whole Go package or all fixtures are no narrow run.
2. **Once in a round, everything that the change affects.** Commit first, and bring in the base branch when the review needs it, so that the result belongs to the commit that the review reads. Then run the project's command that selects the tests by the change, without the option for all tests. Where another skill names test commands for a change, they are part of this one run, not a step after each repair.
3. **Compare with the last green run.** Where the command can compare with another commit, give it the commit of the last green run of this step. The tests that nothing touched since then keep their result. After a repair of documents alone, that leaves only the tests that read texts. Without a green run on this branch, compare with the base branch.
4. **After a failure, the failed tests only.** When they are green again, step 2 runs once more, because the repair can have broken another test.
5. **While the run goes, do work that changes no file that the tests read,** such as the description of the pull request. An edit of the code makes the run worthless.
6. **The option for all tests is for the CI.** The CI on the final head stays required, whatever ran before it.

A result stands for as long as no file changed that the test reads. The same command on the same files is not started again, except to look for a test that is not stable.

## A narrow run that is green without a test

A name that fits no test ends with exit code 0: `go test` prints `[no tests to run]`, and `node --test` counts the file itself as one test that passed. So see the test red before the repair with exactly the command that shows it green afterwards. When it cannot be red, look in the output for its name (`go test -v`).
