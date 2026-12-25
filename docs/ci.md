# What a change runs

`npm test` and the CI run only the tests and checks that a change can affect. The same program selects them on the computer and in the CI, and the CI proves for every step that it runs that the selection is right for it.

## The parts

| File                                                               | What it does                                                                                                                                                                                                                                                     |
| ------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [scripts/steps.mjs](../scripts/steps.mjs)                          | every step that checks the repository, with what it reads: files of the repository and npm packages that the root depends on. A step is one command, for example the test of one fixture, of one Go package or of one example, a linter, the check of the format |
| [scripts/changes.mjs](../scripts/changes.mjs)                      | what changed: the files, and the npm packages by a comparison of the lock file and of `package.json` before and after                                                                                                                                            |
| [scripts/affected.mjs](../scripts/affected.mjs)                    | selects the steps that read something of what changed                                                                                                                                                                                                            |
| [scripts/test.mjs](../scripts/test.mjs)                            | `npm test`: runs the selected steps                                                                                                                                                                                                                              |
| [scripts/trace.mjs](../scripts/trace.mjs)                          | runs a step under strace and compares what it really read with what `scripts/steps.mjs` states                                                                                                                                                                   |
| [.github/actions/affected](../.github/actions/affected/action.yml) | asks `scripts/affected.mjs` in a job of the CI                                                                                                                                                                                                                   |

## How a step is selected

```mermaid
flowchart TD
  A["A change: the commits since the branch left main, and what is not committed yet"] --> B{"Can it be judged?"}
  B -->|"no: a file that no step states, a package that the root gains or loses, another field of package.json or of the lock file, a commit that Git does not find"| C["Every step runs"]
  B -->|yes| D{"Does the step state a changed file or a changed package?"}
  D -->|yes| E["The step runs, in the CI under strace"]
  D -->|no| F["The step does not run, and the output names it"]
  E --> G{"Did it read exactly what it states?"}
  G -->|yes| H(["Its own result counts"])
  G -->|"no, more or less"| I(["It fails and names the file or the package"])
```

A change that cannot be judged runs everything, so a gap in the statements costs time and hides nothing. A file that needs no step of its own, such as `Dockerfile` or a text for people, stands in the list `UNTESTED_FILES` of `scripts/affected.mjs`: a change of it selects only the steps that state it. [tests/steps.test.mjs](../tests/steps.test.mjs) fails for a file of the repository that stands neither in this list nor in the statement of a step that is not general (`isGeneral`, see below).

[tests/steps.test.mjs](../tests/steps.test.mjs) also refuses what neither the selection nor the trace can judge: a symbolic link other than the one to the skills, a submodule, a control character or a line break in the name of a file, and the name of a fixture or an example that means something else in a regular expression.

Some tests read files of every kind, for example the one that looks for a repeated setting. Each of them runs after a change of any file it states, which for most of them is every file. They are general (`isGeneral`): they do not count as a step that knows a file.

A change of what runs the steps (`scripts/test.mjs` and its modules, `.github/workflows/ci.yml`, `.github/actions/`) runs all of them. So does a `.gitattributes` in any folder, because Git can write other files differently by it, and no trace shows that.

The changed program decides that itself, so a defect in it could leave out its own test, and every job would be green without a test. Three things prevent that:

- The job `format` tests what selects, runs and traces the steps, and the workflows, for every pull request and without asking the selection: `tests/affected.test.mjs`, `tests/run.test.mjs`, `tests/steps.test.mjs`, `tests/trace.test.mjs` and `tests/workflows.test.mjs`.
- A job leaves out its steps only when the answer of the selection is the text `false`. When the answer does not arrive, the job runs.
- Where a step is left out because z3 is missing, `npm test` ends with an error in the CI. On the computer it names the step and goes on.

## An example

A change of `examples/react-vite/src/cart.ts` selects this. `node scripts/affected.mjs` prints it with the reason in front, and then the steps that are `not affected`:

```text
examples/react-vite/src/cart.ts: scripts settings, scripts steps, scripts text-files, scripts wiki, scripts workflows, examples react-vite, format, lint-typescript
```

In the CI the jobs `test-go`, `test-renaming`, `test-fixtures` and `lint-go` then end after the checkout and the selection, and are green. `build-plugin` runs, because an example needs the plugin, and `test-examples` runs one example of four.

## On the computer

```sh
npm test                    # the tests that the change affects, compared with the commit where the branch left main
npm test -- fixtures        # of those, only the steps of one name
npm test -- --all           # every test
npm test -- --base <commit> # compared with another commit
npm test -- --list          # prints the selected steps as JSON and runs nothing
npm test -- format          # a check runs only by its name: format, lint-typescript, lint-go
```

`npm test` names the checks that the change affects at its end, because it does not run them itself. `npm test -- --trace` needs Linux and strace, for example in `npm run container`.

## In the CI

- **A pull request** runs the affected steps. A draft runs nothing, and the full selection starts when it is marked ready for review.
- **A pull request into another branch than `main`** starts neither the CI nor CodeQL. They run on the merge of the pull request with its base branch, and a later change of the base branch [starts no run](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#pull_request), so green results against another branch would otherwise count for `main`. After its base branch was changed to `main`, `gh pr ready --undo` and then `gh pr ready` start them.
- **A run that somebody starts by hand** (`workflow_dispatch`) runs every step, because it has no change to compare with.
- **A merge** tests nothing again. The ruleset of `main` lets only a pull request in that contains the newest commit of `main`, so its checks ran on exactly the files that the merge puts there. [main.yml](../.github/workflows/main.yml) only checks the message of the merge and saves the caches, which every later pull request can read (see below).
- **CodeQL always runs.** The ruleset waits for a result of every language, and GitHub has no documented way to say that a language was left out, so a pull request without a result cannot be merged. It has no weekly run: in a public repository [GitHub switches a workflow with a schedule off](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule) after 60 days without activity, and then its required checks would no longer start. New queries of CodeQL therefore reach the code with the next pull request or merge, or with a run that somebody starts by hand.
- **Every job still starts,** because `main` requires each one by its name, and a job that never starts would block the merge for ever. A job in which nothing is affected ends green within seconds.
- **The job `title` reads the texts of a pull request:** the title, the sources of a change of the plugin and the reason for each defect that was moved to an issue. From the merge commit and its first parent it takes the names of the changed files, which say whether the plugin changes; the checkout has `fetch-depth: 2` for this. An edit of the title or the description starts it again, but an edit of an issue does not: start the failed run again. The skill [pull-requests](../.agents/skills/pull-requests/SKILL.md), "Evidence in the texts", has the form, and `scripts/evidence-check.mjs` the check.
- **A skipped run cannot replace the jobs `test` and `title`.** GitHub counts a skipped job as successful. The name of these two is an expression that GitHub does not evaluate for a skipped job, so the run of a draft leaves no check with the name `test` or `title`, and the merge waits for the real ones. `test` needs every other job of the CI, so it stands for all of them.

## Whose caches the CI uses

Only the ones that a run on `main` has saved. A cache holds the npm packages, the z3 packages, the compiled Go packages and the plugin, and [GitHub checks the content of an entry against nothing](https://docs.github.com/en/actions/reference/workflows-and-actions/dependency-caching#best-practices-for-using-caches-securely). A run of a pull request can also read what its earlier runs have saved, and it finds those entries before the ones of `main`. An early commit could so save another plugin under the key of the last one, with a change of the workflow that the last commit takes back: the tests would then pass with a plugin that was not built from the code that is merged.

```mermaid
flowchart TD
  A["A job needs the npm packages, the z3 packages, compiled Go packages or the plugin"] --> B{"Does it run on main?"}
  B -->|yes| E{"Has main saved it?"}
  B -->|no| C{"Has its pull request or its branch saved a cache?"}
  C -->|"no"| E
  C -->|"yes, or GitHub gives no answer"| F["The job downloads or builds it itself"]
  E -->|yes| D["The job restores it"]
  E -->|no| F
```

- **Only `main` saves.** Every other workflow has [`cache-mode: read`](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#cache-mode), which GitHub enforces with the token of the job, and the job `save-caches` of [main.yml](../.github/workflows/main.yml) saves after each merge. When GitHub has deleted one of them, the jobs build it for themselves until the next merge saves it again. The npm packages and the compiled packages of the plugin are saved again only together with another one.
- **Every job looks before it restores.** An early commit can change its own workflow, also this mode. So [cache-trust](../.github/actions/cache-trust/action.yml) asks GitHub whether the reference of the run has an entry of its own. One entry is enough, whatever its key is, and the job uses no cache at all.
- **Each job builds the plugin itself** when `main` has not saved it, from the compiled packages of `main`. No job hands it to another one, because that needs a cache which the pull request writes. The job `build-plugin` shows whether it can be built, and no other job waits for it.
- **CodeQL uses no cache of its own,** because it restores them without this question: [codeql.yml](../.github/workflows/codeql.yml) switches them off.
- **What this does not cover** ([#177](https://github.com/EggProject/easter-proven-ts/issues/177)): a run of an early commit that is still going on and saves an entry between the question and the restores of the last run. Such a run needs no cache for that: with [its own token](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/troubleshooting-required-status-checks) it can report a green result for the last commit. A newer push cancels our runs, but an early commit can take that out of its workflow. And a last commit that changes the workflow itself: the review sees that.

When a job prints `No cache is used`, its result is right, but it takes minutes longer. GitHub deletes an entry that nobody has read for seven days. The number `unknown` means that GitHub gave no answer, and a new run asks again. Otherwise, to be faster at once, delete the entries of the reference that the message names, for example of a pull request:

```sh
gh cache delete --all --ref refs/pull/<number>/merge
```

## When a step fails because of what it read

The message names the step and the file, the folder or the package:

```text
✖ examples react-vite reads examples/shared.json, but scripts/steps.mjs does not state it
✖ examples react-vite does not read examples/old.json, but scripts/steps.mjs states it
```

1. Read why the step reads the file. When it should not, repair the test.
2. Otherwise state the file where the step is made: `scripts/go-steps.mjs`, `scripts/plugin-steps.mjs`, `scripts/script-steps.mjs` or `scripts/steps.mjs`. The imports of a JavaScript file are found without a statement.
3. An entry in [scripts/trace-exceptions.mjs](../scripts/trace-exceptions.mjs) is right only when a change of the file cannot change the result of the step. It has the reason with it.

The name `a-new-file` in a message stands for a file that does not exist: the step lists the folder and reads the files of this kind in it, so a new one would change what it does. A name with a slash at its end is a folder that the step asks for by its name, although it states no file in it: when the folder is renamed, the step can fail.
