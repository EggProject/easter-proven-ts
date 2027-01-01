# What a change runs

`npm test` and the CI run only the tests and checks that a change can affect, and take a result that is already stored from a cache. [Turborepo](https://turborepo.dev/docs) does both, on the computer and in the CI alike, from what [turbo.json](../turbo.json) states about each task, and every run of a task proves that this statement is right.

## The parts

| File                                                                                                                              | What it does                                                                                                                                                                                                                                                          |
| --------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| [turbo.json](../turbo.json)                                                                                                       | every task with the files that it reads (`inputs`), the tasks that it needs (`dependsOn`) and the files that it makes (`outputs`). A task is one command, for example the test of one fixture, of one Go package or of one example, a linter, the build of the plugin |
| [package.json](../package.json), [packages/plugin/package.json](../packages/plugin/package.json), `tests/fixtures/*/package.json` | the command of each task, as a script. Each fixture is a package of its own, so its task runs only for a change of its files                                                                                                                                          |
| [scripts/test.mjs](../scripts/test.mjs)                                                                                           | `npm test`: asks Turborepo for the tasks of the given kinds                                                                                                                                                                                                           |
| [scripts/run-task.mjs](../scripts/run-task.mjs)                                                                                   | runs the command of a task                                                                                                                                                                                                                                            |
| [scripts/trace.mjs](../scripts/trace.mjs)                                                                                         | runs it under strace and compares what it really read with what `turbo.json` states                                                                                                                                                                                   |

## How a task runs, or does not

```mermaid
flowchart TD
  A["A change: the commits since the branch left main, and what is not committed yet"] --> B{"Does the task, or one that it needs, state a changed file?"}
  B -->|no| C(["It is left out"])
  B -->|yes| D{"Is a result stored for exactly these files: in the checkout, or on the server?"}
  D -->|yes| E(["The stored result counts, and its files are put in place"])
  D -->|no| F["The task runs, on Linux under strace"]
  F --> G{"Did it succeed and read exactly what it states?"}
  G -->|yes| H["The result is stored: here, and on the server when this computer may write"]
  G -->|"no"| I(["It fails, names the file, and nothing is stored"])
```

Turborepo makes a hash of the content of every file that a task states, of its command and of the hashes of the tasks that it needs, and stores the result under it ([Turborepo on caching](https://turborepo.dev/docs/crafting-your-repository/caching)). A result is found only when all of them are the same. These count for every task:

- **The npm packages of the root.** Turborepo counts them in the hash of every task, but with `--affected` it selects only the tasks of the root for a new version ([how it detects that](https://github.com/vercel/turborepo/blob/main/crates/turborepo-task-filter/src/task_change_detector.rs)). [scripts/comparison.mjs](../scripts/comparison.mjs) therefore leaves nothing out when an entry of a downloaded package in `package-lock.json` differs.
- **What runs the tasks:** the files in `globalDependencies` of `turbo.json`, among them the workflow `ci.yml` and what prepares its jobs.
- **The settings of the root:** Turborepo itself looks at the packages, the commands and the workspaces in `package.json`. For a change of another field, for example `imports`, `npm test` leaves nothing out either.
- **The computer:** `npm test` writes the system, its version, the processor, the version of Node.js, whether strace works and which programs are missing, without which a test skips itself, into `turbo-cache-key.json`, which Git ignores. A result from macOS therefore never stands for one from Linux, and one without a trace never for one with it. Two tests of a file that cannot be read skip themselves for root, who reads everything, so their two tasks also state `RUNS_AS_ROOT`, which `npm test` sets, and the test of the skill `clean` states `HAS_ZSH`, because it asks that shell for its commands where it is there. The file also has the patterns of `.git/info/exclude`, which take files away from the linters in one checkout only.

A stored result stands for every computer, so nothing else of the computer where it was made may change it. For a traced task [scripts/run-task.mjs](../scripts/run-task.mjs) and [scripts/surroundings.mjs](../scripts/surroundings.mjs) take care of that, in the way of the build systems that share results ([Bazel on the environment of a test](https://bazel.build/reference/test-encyclopedia#initial-conditions), [Nix](https://nix.dev/manual/nix/2.36/store/building)):

| Of the computer                                                                           | What happens to it                                                                                                                                                                             |
| ----------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| variables of the environment, for example `NODE_OPTIONS`, `GOFLAGS` or `TZ`               | the command gets only those in `KEPT_VARIABLES` and `TASK_ENVIRONMENT` of [scripts/settings.mjs](../scripts/settings.mjs), and those that `turbo.json` names                                   |
| `CI` and `GITHUB_ACTIONS`, by which a test knows that it must not skip itself             | `CI` is set where no program is missing. Where one is missing, the test may skip itself, and its result has a key of its own; the CI stops before the first task and names the program         |
| `TTSC_CACHE_DIR`, the folder of the built plugin                                          | every task gets `.cache/ttsc`, also one without a trace (`PLUGIN_ENVIRONMENT`), because Turborepo stores this folder. The Dockerfile sets the same one for a command that starts ttsc directly |
| the settings of the user of npm, Git, Go and other programs                               | the home folder of the command is `.cache/home` in the repository, where only the caches of these programs are                                                                                 |
| the folders of programs that npm puts in front of `PATH` for the package of a task        | those that do not exist are left out, so `PATH` is the same for every fixture: ttsc keeps what it prepared for the build of the plugin under the value of `PATH`                               |
| an `.npmrc` in the root, which npm reads before the task starts                           | it stands in `globalDependencies`                                                                                                                                                              |
| a file that Git ignores, or one in a folder above the repository, such as `.editorconfig` | the task that reads it fails, so nothing is stored                                                                                                                                             |
| the versions of the programs of the system, such as Git, its load, the time, the network  | they do not count: two computers would never share a result. A run of the CI with the input `fresh` looks at every check again on the computers of GitHub                                      |

A change of a Go test also runs what uses the plugin: ttsc names a built plugin after every file in its folder, the tests too, and would build a stored one again when one of them differs. It names it after the C compiler as well, which can differ between two computers, so the tasks run without one (`NO_C_COMPILER` in [scripts/settings.mjs](../scripts/settings.mjs)).

A file that a task reads and does not state would bring back an old green result after a change of that file. Turborepo does not notice that itself ([its notes on undeclared inputs](https://github.com/vercel/turborepo/blob/6a2f50cb98c6b9e18f317bb0a7076bddf67f251e/skills/turborepo/references/caching/gotchas.md)), so the trace makes the task fail, and Turborepo stores no result of a task that fails. The trace also fails a task that states a file it does not read, because that file would run it for nothing, and one whose files changed while it ran.

[tests/affected.test.mjs](../tests/affected.test.mjs) changes files in a copy of the repository and asks the installed Turborepo which tasks it would run: not one less and not one more than those that read the file.

[tests/tasks.test.mjs](../tests/tasks.test.mjs) finds a test, a fixture, a Go package or an example that no task runs. It also fails for a new file that no task states except those that read every file, until the file has a test or stands in its list `UNTESTED`. It refuses what neither Turborepo nor the trace can judge: a symbolic link other than the one to the skills, a submodule, and a control character or a line break in the name of a file.

A defect in these programs could leave out its own test, and every job would be green without a test. The job `format` therefore runs their tests and those of the workflows for every pull request with `node --test`, without Turborepo.

## Brittle proofs

The test of each fixture, unless its check ends with a crash, and of each example also runs [tests/brittleness.mjs](../tests/brittleness.mjs): a program asks z3 every proof of the project again in several variants, and the test fails when a variant finds no proof or a proof comes too near to its limit. [Inside the solver](https://github.com/EggProject/easter-proven-ts/wiki/Inside-the-Solver#brittle-proofs) has the rule and its reasons. So a change runs it only for the fixtures and the examples that it affects, and a result that Turborepo stored counts here too: it stands for the same files, and z3 takes the same steps for them on every computer.

```mermaid
flowchart TD
  A["The task of a fixture or an example runs"] --> B["Its check, its build and its calls"]
  A --> C["The program analyses the project and keeps every question to z3"]
  C --> D["z3 answers each proof again with other seeds, another order and other names"]
  D --> E{"Does every variant find the proof, far enough below the limit?"}
  E -->|yes| F(["Green"])
  E -->|no| G(["Red: the output has the reason and the query"])
```

On the computer, build the program once and give it the folder of any project that has the plugin installed. It prints the processor time and the peak memory of our own code and of z3 apart (for the memory of z3 an upper bound), and the questions and steps of each limit:

```sh
npx turbo run build:brittleness build:z3
.cache/brittleness/brittleness tests/fixtures/loops-proven
```

## The cache on the server

The results are also stored on a server of the owner, a [DuckTors cache server](https://ducktors.github.io/turborepo-remote-cache/). Everything stands there: the output of the tests and the linters, and the built plugin. Only the z3 packages do not: their programs download them from PyPI, check their digests and keep every file that is in place. The server took 56 seconds for them in a run of the CI, and Turborepo would write a stored z3 over the one that other tasks are running.

| Who                                                                | Reads | Writes |
| ------------------------------------------------------------------ | ----- | ------ |
| a session in the cloud whose environment has the token that writes | yes   | yes    |
| every run of the CI, on a pull request and by hand                 | yes   | no     |
| a computer without the variables, and a pull request from a fork   | no    | no     |

- **The CI never writes.** What a pull request could store, every later run would trust. Its token can only read, and `TURBO_CACHE=local:rw,remote:r` in [ci.yml](../.github/workflows/ci.yml) keeps Turborepo from trying.
- **Every result is signed** (`signature` in `turbo.json`), and Turborepo ignores one whose signature is wrong ([Turborepo on signatures](https://turborepo.dev/docs/core-concepts/remote-caching#artifact-integrity-and-authenticity-verification)).
- **Only the step that runs the tasks gets the variables,** and [scripts/run-task.mjs](../scripts/run-task.mjs) leaves them out of the environment of every command. That keeps them out of the output and out of what a program reads by accident. It is no protection against a hostile one: it runs as the same user as Turborepo and could read them there. So a dependency that runs in a task is trusted like the code of the repository, and a pull request from a fork gets no variables at all.
- **Without the server everything still works.** `npm test` asks it for a sign of life first ([scripts/cache-server.mjs](../scripts/cache-server.mjs)). Without an answer in time (`CACHE_SERVER_TIMEOUT`) it prints a notice and runs everything without the server, because Turborepo would wait the time limit of `turbo.json` again for each task: with a limit of 5 seconds, a run of 12 empty tasks took 28 seconds. When the server stops in the middle of a run, Turborepo does wait, up to the time limit of the job; start the run again then. With a server that answers, Turborepo runs what it does not find. A wrong token shows itself only in that: every task says `cache miss`.

| Message of Turborepo or the server | Meaning                                                                 |
| ---------------------------------- | ----------------------------------------------------------------------- |
| 401                                | the token does not belong to this address                               |
| 403                                | the token can only read, and `TURBO_CACHE=local:rw,remote:r` is missing |
| 404                                | the address is wrong                                                    |
| 400                                | the signature is missing                                                |
| 413                                | the result has more than 500 MB                                         |

[README.md](../README.md#development) says how a computer reads the results.

## On the computer

```sh
npm test                 # the tests that the change affects, compared with the commit where the branch left main
npm test -- fixtures     # of those, only the ones of one kind
npm test -- --all        # every test, whatever changed; a stored result still counts
npm test -- format       # these run only by their name: format, lint-go, lint-typescript; and build, where no chosen task needs it
```

- **Compared with another commit:** set `TURBO_SCM_BASE` to it.
- **Without a stored result:** Turborepo's own command has the option, for example `npx turbo run check:fixtures --filter=@easter-proven-ts/fixture-loops-wrong --force`. Run `npm test -- format` once before it, because every run of `npm test`, also with a name, writes `turbo-cache-key.json`.
- **One run at a time in a checkout.** Two would build the plugin into the same folder.
- **Without a network** a z3 package that is not in place cannot be downloaded, and the tasks that need it fail with its build, on every computer, after `DOWNLOAD_RETRIES` more tries. The others still run. z3 is no tool that somebody installs, and whose test may skip itself on a computer without it: the repository makes this package itself, so without it a task of the repository has failed.
- **After a change of `package-lock.json`** run `npm ci`. With other installed packages `npm test` and every task stop, because a run would store what the old packages gave as the result of the new ones.

## An example

A change of `examples/react-vite/src/cart.ts` runs `check:examples:react-vite`, and of the scripts `check:scripts:repository`, which reads every file. In the CI, `lint-typescript` and `format` run too. The plugin is not built for it: its files did not change, so its stored result counts. All other jobs find nothing to do and are green.

## In the CI

- **A pull request** runs the affected tasks whose results are not stored. A draft runs nothing, and the run starts when it is marked ready for review.
- **A pull request into another branch than `main`** starts neither the CI nor CodeQL. They run on the merge of the pull request with its base branch, and a later change of the base branch [starts no run](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#pull_request), so green results against another branch would otherwise count for `main`. After its base branch was changed to `main`, `gh pr ready --undo` and then `gh pr ready` start them.
- **A run that somebody starts by hand** (`workflow_dispatch`) does not look at a change (`--all`). A stored result still counts, except with the input `fresh`: then every check runs again, for example when a stored result is in doubt.
- **A merge** tests nothing again. The ruleset of `main` lets only a pull request in that contains the newest commit of `main`, so its checks ran on exactly the files that the merge puts there. [main.yml](../.github/workflows/main.yml) only checks the message of the merge and saves the compiled Go packages for CodeQL (see below).
- **CodeQL always runs.** The ruleset waits for a result of every language, and GitHub has no documented way to say that a language was left out, so a pull request without a result cannot be merged. It has no weekly run: in a public repository [GitHub switches a workflow with a schedule off](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule) after 60 days without activity, and then its required checks would no longer start. New queries of CodeQL therefore reach the code with the next pull request or merge, or with a run that somebody starts by hand.
- **Every job still starts,** because `main` requires each one by its name, and a job that never starts would block the merge for ever. A job in which nothing is affected ends green after it has installed the packages, because Turborepo is one of them.
- **The job `title` reads the texts of a pull request:** the title, the sources of a change of the plugin and the reason for each defect that was moved to an issue. From the merge commit and its first parent it takes the names of the changed files, which say whether the plugin changes; the checkout has `fetch-depth: 2` for this. An edit of the title or the description starts it again, but an edit of an issue does not: start the failed run again. The skill [pull-requests](../.agents/skills/pull-requests/SKILL.md), "Evidence in the texts", has the form, and `scripts/evidence-check.mjs` the check.
- **A skipped run cannot replace the jobs `test` and `title`.** GitHub counts a skipped job as successful. The name of these two is an expression that GitHub does not evaluate for a skipped job, so the run of a draft leaves no check with the name `test` or `title`, and the merge waits for the real ones. `test` needs every other job of the CI, so it stands for all of them.

## The one cache of GitHub that is left

CodeQL compiles the plugin again for every pull request, because it has to watch the compiler, so a stored result does not help it. It uses the compiled Go packages that a run on `main` has saved, and only those: [GitHub checks the content of an entry against nothing](https://docs.github.com/en/actions/reference/workflows-and-actions/dependency-caching#best-practices-for-using-caches-securely), and a run of a pull request can also read what its earlier runs have saved, before the entries of `main`.

```mermaid
flowchart TD
  A["The analysis of the Go code needs the compiled packages"] --> C{"Has its pull request or its branch saved a cache?"}
  C -->|"no"| E{"Has main saved them?"}
  C -->|"yes, or GitHub gives no answer"| F["The job compiles them itself"]
  E -->|yes| D["The job restores them"]
  E -->|no| F
```

- **Only `main` saves.** Every other workflow has [`cache-mode: read`](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#cache-mode), which GitHub enforces with the token of the job, and the job `save-caches` of [main.yml](../.github/workflows/main.yml) saves them after a merge that changes `package-lock.json`.
- **The job looks before it restores.** An early commit can change its own workflow, also this mode. So [cache-trust](../.github/actions/cache-trust/action.yml) asks GitHub whether the reference of the run has an entry of its own. One entry is enough, whatever its key is, and the job uses no cache at all.
- **CodeQL uses no cache of its own,** because it restores them without this question: [codeql.yml](../.github/workflows/codeql.yml) switches them off. For the same reason no action that installs programs restores one.
- **What this does not cover** ([#177](https://github.com/EggProject/easter-proven-ts/issues/177)): a run of an early commit that is still going on and saves an entry between the question and the restores of the last run. Such a run needs no cache for that: with [its own token](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/troubleshooting-required-status-checks) it can report a green result for the last commit. A newer push cancels our runs, but an early commit can take that out of its workflow. And a last commit that changes the workflow itself: the review sees that.

When the job prints `No cache is used`, its result is right, but it takes minutes longer. GitHub deletes an entry that nobody has read for seven days. The number `unknown` means that GitHub gave no answer, and a new run asks again. Otherwise, to be faster at once, delete the entries of the reference that the message names, for example of a pull request:

```sh
gh cache delete --all --ref refs/pull/<number>/merge
```

## When a task fails because of what it read

The message names the task and the file or the folder:

```text
✖ //#check:examples:react-vite reads examples/shared.json, but turbo.json does not state it
✖ //#check:examples:react-vite does not read examples/old.json, but turbo.json states it
✖ //#check:examples:react-vite reads ../.editorconfig, which no commit has: move or delete it
✖ a file that //#check:examples:react-vite states changed in the run
```

1. Read why the task reads the file. When it should not, repair the test.
2. Otherwise state the file in the `inputs` of the task in `turbo.json`. `//` stands for the root, and the paths begin in the folder of the package; `$TURBO_ROOT$/` begins one in the root. A task that shall run for a new kind of test gets a script and an entry there.
3. An entry in [scripts/trace-exceptions.mjs](../scripts/trace-exceptions.mjs) is right only when a change of the file cannot change the result of the task. It has the reason with it.
4. When a file changed in the run, start it again and change nothing until it has ended.

The name `a-new-file` in a message stands for a file that does not exist: the task lists the folder and reads the files of this kind in it, so a new one would change what it does. A name with a slash at its end is a folder that the task asks for by its name, although it states no file in it: when the folder is renamed, the task can fail.

One question does not count as reading: ttsc asks in a folder for any name of it with capital letters in place of small ones, finds nothing, and asks for the name itself, to learn whether the file system tells the two apart. The answer is the same for every file, so [scripts/system-calls.mjs](../scripts/system-calls.mjs) leaves both names out. A program that opens the file reads it all the same.

## Adding a fixture

A fixture is a package, so that a change of its files runs only its own test:

1. Give its folder a `package.json` like the ones beside it, with the name `@easter-proven-ts/fixture-<folder>`. npm leaves a name that equals the folder out of the lock file, and then [scripts/audit.mjs](../scripts/audit.mjs) refuses the lock file.
2. Add the folder to `workspaces` in the `package.json` of the root, in the order of the alphabet, and run `npm install`, which writes it into the lock file. The same program refuses a pattern there, so every folder stands in the list.
3. Run `npm test -- format`, which also writes `turbo-cache-key.json`, and then the new fixture alone: `npx turbo run check:fixtures --filter=@easter-proven-ts/fixture-<folder>`. `npm test -- fixtures` would run every fixture when the plugin changed too.
4. Run `node --test tests/tasks.test.mjs`.

[tests/tasks.test.mjs](../tests/tasks.test.mjs) fails when the first or the second step was forgotten.
