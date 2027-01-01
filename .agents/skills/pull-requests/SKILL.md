---
name: pull-requests
description: "Rules for branches, commits, pushes, pull requests, merges and tags in a GitHub repository. Loaded before a branch is created or work on one continues, before a commit, a push, opening a pull request or marking it ready, merging one, cleaning up a merged branch or worktree, or creating, moving or deleting a tag."
---

# Pull requests

## Mikor használd

- Branchet hozol létre, vagy egy meglévő munkabranchen folytatod a munkát.
- Commitolsz, pusholsz, pull requestet nyitsz, vagy készre jelölsz.
- Pull requestet mergelsz, megmerge-elt branchet vagy worktree-t takarítasz.
- Taget hozol létre, mozgatsz vagy törölsz.

## Eljárás

### The base branch

`<base>` in this skill is the base branch of the work. Never assume that it is called `main`.

- For a pull request that exists, it is that pull request's base, which GitHub gives: `gh pr view <n> --json baseRefName --jq .baseRefName`.
- For work that has no pull request yet (new work, or an existing work branch), it is the starting branch that the task's brief or issue names. When neither names one, it is the repository's default branch, which GitHub gives: `gh repo view --json defaultBranchRef --jq .defaultBranchRef.name`.

### The base branch check

```mermaid
flowchart TD
    A["git fetch origin"] --> B{"git merge-base --is-ancestor: is origin/base in the branch?"}
    B -->|"exit 0"| D{"Do the conditions of Merge hold for the head?"}
    D -->|yes| K(["merge the pull request"])
    D -->|no| L["go on with the work, or wait for the review and the CI"]
    L -->|"right before a review, gh pr ready or the merge, or when the base branch has moved"| A
    B -->|"exit 1"| O{"Is a review, gh pr ready or the merge next, or did the base branch change the part the work touches?"}
    O -->|no| L
    O -->|yes| M["merge origin/base into the branch"]
    M --> C{"Conflict?"}
    C -->|yes| R["resolve it"]
    C -->|no| T["run the tests of the conflict and of the part that both sides changed, when there is one"] --> E{"Is it green?"}
    R --> T
    E -->|yes| P["push"]
    P --> L
    E -->|no| F["repair the break"]
    F --> T
```

A pull request is merged only when its branch contains the newest commit of the base branch. Where the ruleset of the base branch demands it, GitHub refuses every other merge, also one without a conflict; this command then prints `true`: `gh api repos/<owner>/<repo>/rules/branches/<base> --jq '.[] | select(.type == "required_status_checks") | .parameters.strict_required_status_checks_policy'`.

- After `git fetch origin`, `git merge-base --is-ancestor refs/remotes/origin/<base> <head>` exits 0 when the branch contains the newest base branch, and 1 when it does not. `<head>` is `HEAD` in the checkout of the branch, or `origin/<branch>`. `gh pr view <n> --json mergeable` does not answer this: it reads `MERGEABLE` also for a branch that lacks the newest commit of the base branch.
- On 1, at one of the three occasions below, merge `origin/<base>` into the branch, resolve a conflict when there is one, and push. After a conflict, or when both sides changed the same part, first run the tests of that part by name; otherwise no test runs on the author's machine, because the CI runs on the result. `gh pr update-branch <n>` makes this merge on GitHub, for a pull request without a conflict whose branch is not checked out. Use it only when the CI follows on the new head, never before a review.
- **Running work takes the base branch on three occasions, and on no other,** because every merge of it needs a push again, and starts the CI of a pull request that is ready once more:
  1. right before the review starts, so that the review reads the state that is going to be merged;
  2. right before `gh pr ready`, and right before the merge when the base branch has moved again;
  3. as soon as you learn that the base branch changed the part the work touches: the same file, or something the work builds on, such as a function it calls or a rule it follows. After `git fetch origin`, this command lists the files that both sides changed; for the rest read `git diff --stat HEAD...refs/remotes/origin/<base>`:

     ```bash
     comm -12 <(git diff --name-only HEAD...refs/remotes/origin/<base> | sort) <(git diff --name-only refs/remotes/origin/<base>...HEAD | sort)
     ```

  Commit what is not committed yet before the merge of the base branch, because Git refuses a merge that would overwrite uncommitted changes. Before the push, repair a break in the tests that the rule above names.
- The CI of a pull request that is ready for review starts again on every new head. Only the merge waits for it: merge when the check exits 0 and the conditions of "Merge" hold for that head.

### Start from the current base branch

- **Work only from the base branch, freshly fetched from GitHub, and update the local base branch first.** That way nothing starts from an old state; no cached or offline fallback stands in for the fetch. Every step is required.
  1. Before new work or branch creation, run `git fetch origin` against the repository on GitHub and require exit code 0.
  2. Fast-forward the local base branch checkout to the freshly fetched `origin/<base>`: `git pull --ff-only origin <base>`, or, while on the base branch, a successful `git fetch origin` followed by `git merge --ff-only refs/remotes/origin/<base>`.
  3. Verify that the local base branch equals the freshly fetched `origin/<base>`, and create the work branch from that commit. An existing work branch takes the freshly fetched base branch on the occasions that "The base branch check" names.
  4. A worktree goes into the worktree folder that the task gives, never inside a repository: `git worktree add <worktree folder>/<name> -b <branch> refs/remotes/origin/<base>`. A tool that puts its worktrees into the checkout by default is not used for it.
  5. Preserve uncommitted work: use a separate checkout of the base branch when needed; never stash, reset or discard it. A dirty or divergent base branch that cannot be updated is a blocker, not permission to start from an older commit.
  6. When the fetch fails, diagnose the actual error, retry the connection and, when available, check through the authenticated GitHub CLI; one failed attempt does not establish that GitHub is unavailable. A failed fetch gives no permission to proceed from the local base branch, a cached remote-tracking ref, or a local clone of an older checkout.
  7. If a fresh copy of the base branch still cannot be fetched, stop before branch creation or implementation and report the exact failed command, its error and the unresolved blocker. Do not substitute a cached commit, do not continue offline quietly, and do not claim that the remote or the local base branch is up to date without successful checks.
  8. Before pushing or opening a pull request, fetch again, update the local base branch, and merge `origin/<base>` into the branch when "The base branch check" asks for it.

### Branches and pull requests

- **Every change goes through a branch and a pull request**; nothing is committed to the base branch directly. A unit that changes a script in the workspace's own repository, with its tests, goes through a draft pull request there, as in a project repository, and through CI there once that repository has one.
- **A change to the rules of a project repository reaches its default branch at once and waits for nothing.** The rules are its agent instruction files and its `.agents/`, and the change is a rule, a command, a process step or a fact about a tool or API the repository is built on. It goes in a pull request of its own, typed `docs`, opened and reviewed at once and merged as soon as the checks below allow, never left on a branch beside other work. It waits for no other pull request and no plan step. Every session and every harness reads these files from the default branch, so a rule left on a branch is a rule nobody follows. Text that describes code a branch adds or changes, such as the layout entry of a new file or a new CI job's description, goes with that code in its pull request, because the rules on the default branch describe the code on the default branch.
- **A pull request stays a draft until its review has run and every finding is closed, where the CI skips drafts.** Then no commit of a repair starts the CI. `gh pr create --draft` opens it. During the work, the review and the repairs only the tests that "Checks" names run, on the author's machine. When the findings of the review are closed ("The review"), bring in the base branch ("The base branch check") and run `gh pr ready <n>` (or "Ready for review"): it starts the run of the CI on the current head within seconds; sometimes that run does not come, and step 2 of "Merge" says what to do then. The CI decides, and it too runs only what the change affects. The author's machine never runs a test that the change does not affect. What does not decide whether the code is finished, such as the measurement repeated after the repairs, runs beside the CI and never holds `gh pr ready` back; only the merge waits for it. When the CI is red, or a defect is found later, take the pull request back with `gh pr ready <n> --undo`, repair it, run the tests of the repair, and mark it ready again. Where the CI runs on a draft too (its pull-request jobs carry no `if:` that skips a draft), a draft saves no CI time: open the pull request ready (`gh pr create` without `--draft`), and as a draft only while the work is not mergeable yet. How the CI treats a draft, a later push and `workflow_dispatch` stands in its workflow file. Merge only a ready pull request whose head has green CI; GitHub refuses to merge a draft. In a private repository on GitHub Free, branch protection, rulesets and required status checks are unavailable (the API answers 403, "Upgrade to GitHub Pro"): draft status is the only gate GitHub enforces, and a label or a job could block nothing. A workflow with a required check uses neither `paths` nor `paths-ignore`: a check that never starts stays pending and blocks the merge for ever. Every CI rule in this skill is binding, and together they keep CI from running where it adds nothing.

### A big piece of work

```mermaid
flowchart TD
    A["The plan of the work has several parts"] --> B["A collecting branch, made from the default branch"]
    B --> C["The next part: a branch and a small pull request into the collecting branch"]
    C --> D["Its review reads only the part"]
    D --> E["Start the CI by hand on the branch of the part"]
    E --> F{"Is it green?"}
    F -->|no| G["Repair the part"]
    G --> E
    F -->|yes| H["Merge the part into the collecting branch"]
    H --> I{"Is a part missing?"}
    I -->|yes| J["Bring the default branch into the collecting branch"]
    J --> C
    I -->|no| N["Bring the default branch into the collecting branch"]
    N --> K["A pull request of the collecting branch into the default branch: its review reads the whole"]
    K --> L(["The CI, and Merge"])
```

**A big piece of work goes into a collecting branch in small pull requests, and only the finished whole goes into the default branch,** because a review finds less in a big change, and the default branch never has a half of the work. The plan in the issue names the parts before the first one starts.

- For a part, `<base>` is the collecting branch, so its review reads only the part.
- Bring the default branch into the collecting branch before each new part and before the last pull request, with a merge commit (`git merge refs/remotes/origin/<default branch>`), which is pushed without a pull request. The review of the whole also reads how a conflict was resolved.
- A pull request into another branch than `main` starts neither `ci.yml` nor `codeql.yml` nor `audit.yml`, because a result against another base branch must not count for `main`. So start the first two by hand on the branch of the part, after its review; the commands of step 2 of "Merge" then show their results. The audit runs on the last pull request.

  ```bash
  gh workflow run ci.yml --ref <branch of the part>
  gh workflow run codeql.yml --ref <branch of the part>
  ```

- The merge of a part [closes no issue](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/linking-a-pull-request-to-an-issue), because GitHub does that only for the default branch. The last pull request names the issue that it closes.

### Commit and pull request text

- Write the commit message following the template in the workspace's `.agents/templates/git/commit.md`.
- Write the pull request's title and body following the template in the workspace's `.agents/templates/git/pr.md`.

### Evidence in the texts

- **The web search comes before the first edit,** for every bug, feature and design decision: has somebody met this problem, and is there a method, a paper, a library or a fixed version? Look also into the source code and the issues of the tool that the work builds on.
- **After the second repair of the same defect that failed, stop and search again,** with other words, before a third one is written: two failed repairs show that the cause or the method is not understood. The result goes into the message of the next commit. A repair has failed when a test or a review finds the defect again, or a new defect in the code of the repair.
- **When the base branch has that defect too, no third repair follows in this work: both repairs leave it, and the defect gets an issue of its own, or goes into an open one with the same cause,** because every further repair brings new defects into a change that is about something else. Take out all that the two repairs changed, their tests too, so that this part behaves as on the base branch again. The reason that the issue and the pull request state is what each of the two repairs got wrong; the new search belongs to the work on that issue. This does not hold for a defect that the work has to repair, because it belongs to its task or because the change makes it worse even without the two repairs: there the rule above applies.
- **A commit that changes the code of the plugin names its sources in the message:** one line `Research: <link>` for each source, a link outside of the repository, or `Research: searched "<the words>", nothing found`. The code of the plugin is everything in `packages/` except `package.json`, `package-lock.json`, `LICENSE`, `LICENSE.txt` and `*.md`.
- **The description of the pull request has the section `## Sources`:** `- Searched:` with the words, and `- Found:` with each claim, its primary link and two independent confirmations, or `- Found: nothing`.
- **A defect that goes into an issue instead of being repaired has its concrete reason in two places,** because otherwise nobody can judge whether it could have been repaired at once. In the description, below `## Defects moved to an issue`, one line `- #<issue>: <reason>`, or `- None`. In the issue, below `## Miért külön issue`, the line `- #<pull request>: <reason>`; an issue that existed before gets this section in a comment, or in its description when it has the label `needs-human`, because a comment there counts as an answer. The reason names what prevents the repair here, for example the open issue whose result it needs. "Out of scope", "later" and "it was there before" are none.
- **Where the repository has `scripts/evidence-check.mjs`, a program looks for these texts:** the hook `commit-msg` for the line `Research`, and the check `title` for both sections. The way through it, how to try a description before you send it, and what holds for merges, for older branches and for Dependabot: [references/evidence.md](references/evidence.md).

### Checks

- **Before a push, the tests of what changed since the last green run, the linters and the check of the format are green on the author's machine. Before the merge, the CI is green on the final head.** The local run finds a defect sooner, and the CI is the proof that does not come from the author ([Anthropic, October 2026](https://claude.dev/blog/solving-code-review-at-anthropic/), [OpenAI, March 2026](https://developers.openai.com/blog/skills-agents-sdk), [David Tandoh, November 2026](https://davidtandoh.com/playbooks/ci-for-agentic-engineering/)). So commit each repair, and push when the run of the next rule is green; a commit with the same files as a green run needs no new run. The CI runs only on GitHub Actions. The local run uses the project's own commands, which select by the change; a changed workflow file gets `actionlint` (`https://github.com/rhysd/actionlint`, a static checker for workflow files). That run counts only by the harness's own record of it. A test whose tool is missing on the author's machine may be skipped there; in CI a missing tool fails the test. The cause of a red CI run is found and fixed before the next push; a test that fails only in CI is fixed at its cause, never skipped there.
- **The selection of the whole change runs once on the author's machine, before the review, and is not repeated there,** because the CI runs the same selection on the final head, and a change in a central file of the plugin selects nearly every test. While a repair is in work, only its own test runs, by name, red before it and green after it. After the review the new and changed tests, the tests of the changed functions, the linters and the check of the format run, and nothing else. After a failure only the failed tests and those of the repaired function are repeated. The author never runs every test (`npm test -- --all`) for a change. The steps, and what makes a narrow run green without a test: [references/test-runs.md](references/test-runs.md).
- **Before code that works is replaced, list what the old code does, and write the missing tests against the old code.** Read the code, its callers, its tests, its comments and the messages of its commits for the list. Every point of it needs a test that is green on the old code; the new tests go into a commit of their own, without a change of the code, and the rewrite starts only after that. The old and the new code give the same result for the same input, and no test is weakened to get there. The pull request says for each point which test shows it on the new code, or why it is given up. The review starts only when the list is complete. The method is that of [Anthropic, September 2026](https://claude.com/resources/articles/how-to-prepare-for-ai-driven-code-modernization-projects) and of [Visual Studio Code, December 2026](https://code.visualstudio.com/docs/agents/guides/refactor-safely).
- **Before the review of a change of the plugin, and again after its repairs, wrong programs run on the base branch and on the change,** in a repository that has the skill `prover`: its [references/wrong-programs.md](../prover/references/wrong-programs.md) has the steps. What the base branch reports and the change lets pass is repaired before the review starts, and so is correct code that the base branch accepts and the change refuses, and a crash of the changed plugin alone.
- **A new CI job is required only after two changes,** and only a job that runs on every head of a pull request is made required: one that runs only on a comment, a review, an issue or a schedule would stop every pull request, because its check is missing on most heads. The two changes: its name stands in the `needs` of the job that reads the results of all others, where the workflow has one, and among the required checks in the ruleset of the base branch. After the merge, this command has to print the name: `gh api repos/<owner>/<repo>/rules/branches/<base> --jq '.[] | select(.type == "required_status_checks") | .parameters.required_status_checks[].context'`.
- **A path of a home folder in a commit is removed from the history, not by a further commit,** because every pushed commit stays readable. When the CI step "Check every commit for the path of a home folder" is red, or `node scripts/home-folder-check.mjs range refs/remotes/origin/<base> HEAD` ends with 3, in a repository that has this script:
  1. Correct the files the finding names: a folder is named by its role.
  2. Put all commits of the branch into one, whose message does not contain the path either:

     ```bash
     git fetch origin
     git reset --soft "$(git merge-base refs/remotes/origin/<base> HEAD)"
     git add --all
     git commit
     ```

  3. Run the command above again. When it ends with 0, push: `git push --force-with-lease --force-if-includes`. The second option is needed because the `git fetch` of step 2 renews the lease, so the first one alone overwrites a commit that somebody else pushed ([git push](https://git-scm.com/docs/git-push)). When Git refuses the push, the branch on GitHub has a commit that was never in this branch: run `git merge refs/remotes/origin/<branch>`. When the merge stops, at a conflict or because the hook finds the path that it brings back, correct the files and finish it with `git add --all` and `git commit`, because Git refuses the `git reset --soft` of step 2 in the middle of a merge. Then begin again with step 1. This is the one case in which the history of a pushed branch is rewritten; only the person who works on the branch does it.
  4. Report to the user which commit contained the path: GitHub can still show a rewritten commit under its hash ([GitHub Docs](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/removing-sensitive-data-from-a-repository)).

  When the title or the description of the pull request contains it, edit it and delete the earlier version of the description, as the skill `github-issue-flow` says.
- **A red check `audit`, or a red run of the workflow `daily-audit` on `main`, is repaired, never switched off,** in a repository that has `scripts/audit.mjs`. `node scripts/audit.mjs` prints the same report on the computer, and installs nothing:

  ```mermaid
  flowchart TD
      A["The check audit is red"] --> B{"Does the report say NOT CHECKED, or is there none?"}
      B -->|yes| C{"What is the reason?"}
      C -->|"the registry gave no usable answer, npm audit did not report the vulnerable package, a step before the script failed, or the job was stopped"| K["Run the job again"]
      C -->|"npm audit cannot judge these packages, or fetching packages of a type has been disabled"| N{"Does a line say about a package that is not our own that it brings other packages with it?"}
      N -->|yes| F
      N -->|no| O{"Does a package.json of our own, also in its field overrides, ask for the package with an address, a repository, an archive or a tag?"}
      O -->|yes| P["State a version of the registry there, delete the entry of the package, and let npm write it again"]
      O -->|no| L["Let npm write the entry again, as the text below says for the line"]
      L --> Y{"Is the line gone?"}
      Y -->|yes| G
      Y -->|no| F
      P -->|"the registry does not have the package"| F
      P --> G
      C -->|"another one"| M["Repair what the reason names: the lock file, a package.json, an .npmrc or the spelling of a path"]
      K --> G
      M --> G
      B -->|no| D{"Does a new version repair it?"}
      D -->|yes| E["Raise it"]
      D -->|no| F["Replace the package that brings it in, or do without it"]
      E --> Z{"Is the vulnerability gone from the report?"}
      Z -->|yes| G{"Is the whole CI green?"}
      Z -->|no| F
      F --> G
      G -->|yes| H(["Merge"])
      G -->|"no, audit is red for a new reason"| B
      G -->|"no, audit is red for the same reason"| J
      G -->|"no, another check is red"| I["Adapt our code to the change"]
      I --> G
      F -->|"not possible"| J(["Report it to the owner, who alone allows an exception"])
  ```

  A vulnerability makes the check red only when its severity is high, critical or a word that npm does not know; the report lists the others too. It can say both, `NOT CHECKED` for one lock file and a vulnerability in another: repair both.

  One cause can give several lines, and lines about what npm installs appear only after every entry is right. Begin with a package that brings others with it: npm writes the entries of the packages inside its folder without an address, so their lines go away only together with it. The other lines:

  - `<location>: the registry ...`: the entry with this key does not state what npm writes for this package of the registry; the line names the field. When a `package.json` of our own asks for an address or a repository, npm wrote it that way.
  - `<folder>: the package.json states ...`, where the folder is one of our own, or `the root project`: the lock file is older than the `package.json` there. `npm install --package-lock-only --ignore-scripts` in the folder of the lock file writes the entry again. When the line stays, delete the field that it names from the entry, and run the command again.
  - `<location>: npm states ...`: the entry of a link has another field than npm writes. The same command repairs it.
  - `<folder>: it brings other packages with it`, where the folder is one of our own: take `bundleDependencies` out of its `package.json`, and run the same command.
  - `<location>: the lock file has ..., and npm installs ...`: the lock file does not fit what the packages ask for. `npm install --package-lock-only --ignore-scripts` in the folder of the lock file writes what is missing and removes what is too much. This can also happen to a lock file that npm has just written, and the same command repairs it. When the line ends with `because of "<source>" from <place>`, the place is the package that asks for the source; when the line stays after the command, repair the source there.
  - `npm installs without "<source>" from <place>`: npm could not get a peer dependency, also an optional one, and keeps the package that stands in its place.
  - `"<source>" from <place>: another computer can read it in another way`: the source has a character that a version, a range, a tag, `npm:<name>@<range>` or `file:<path from the package.json>` does not need, such as a backslash, or it is a path from the root folder or the home folder. Write it in one of these forms.
  - `"<source>" from the field overrides: npm can link another folder`: take the folder out of `overrides`, and name it as a dependency in the `package.json` that needs it.

  The reason `npm cannot get what <place> asks for` names at its end what is asked for. When it says that fetching packages of a type has been `disabled`, the place asks for a repository (`git`), a web address (`remote`) or an archive (`file`), and the check fetches nothing from there. Otherwise the registry did not answer, or it has no such version. The reason `The registry gave npm no usable answer` lists the questions that failed: run the check again, and when the same question fails again, open its address, because the package may no longer exist.

  `Another computer can take these paths for others` names paths that macOS or Windows can read as the path of another file. Rename them: a path has only the letters A to Z, digits and `. _ - + @ ( ) [ ]`, no name in it ends with a period, two paths differ in more than the case of letters, and the files of npm are written as npm writes them. A path with `node_modules/` is the folder of a package in the lock file: give the dependency another name in the `package.json` that asks for it.

  `Git has no file <path>, or a symbolic link stands in its path` names a lock file or a `package.json` that another computer can fail to read. Put an ordinary file there and `git add` it. When the path leads out of the repository, make our own `package.json` ask for a folder inside of it. When only the lock file names the folder, delete its entry there.

  `Another computer can get another content through the attributes of Git` names a `.gitattributes`. Delete it.

  `No lock file names what Git has in the folders of npm` names files in a folder `node_modules`. Take them out of Git with `git rm -r --cached <folder>`, and let the `package.json` ask the registry for the package.

  `Git has only the address of these repositories` names submodules. Remove the submodule with `git rm <path>`, and use what it holds as a package of the registry.

  `These workspaces are not the path of a folder` names what stands in the field `workspaces` of a `package.json`. Name each folder there, such as `packages/plugin`, without a pattern, and let `npm install --package-lock-only --ignore-scripts` write the lock file again.

  `npm does not read the lock files of these workspaces` names folders that have a lock file of their own, although a project above names them as workspaces. Delete the lock file in the folder: the one of the project counts.

  `It installs nothing for these entries` names entries in a place that `npm ci` passes over. The part of the key before the first `node_modules/` is the folder; what it is decides the repair. Delete the named entries, repair the cause, and let `npm install --package-lock-only --ignore-scripts` write the lock file again:
  - a folder that starts with `../`: when it is one of our own packages, make it a workspace of one project, whose lock file has its packages; otherwise take the dependency out of its `package.json`;
  - a folder of our own inside another one of our own: ask in both for versions that fit together, so that npm needs one package only, or move the inner folder out of the other one, and delete the entry of its old place too;
  - a folder that has no entry, or none at all: nothing else to repair.

  `The lock file has to have the version 3` says that another version of npm wrote the lock file, or that it has a field that npm does not write. Delete such a field, and run `npm install --package-lock-only --ignore-scripts --lockfile-version=3` in its folder.

  A place with `node_modules/` is an entry of the lock file: the source stands in this entry, so delete this one, or in the field `overrides` of our `package.json`, which replaces what that package asks for. Every other place is a `package.json` of our own. The entry `""` of the lock file, and the entry of a folder of our own, repeat what the `package.json` there states: never delete them, npm writes them again from the `package.json`.

  When npm itself refuses the project, for example with `could not resolve`, `npm install --package-lock-only --ignore-scripts` in the folder of the lock file prints what does not fit together.

  An entry of an external package that npm audit cannot judge is never edited, and none is deleted to make the check green: `npm install` would install the package all the same, and `npm ci` would refuse. Delete the entry only to have it written again, with `npm install --package-lock-only --ignore-scripts` in the folder of the lock file; without the deletion npm keeps most wrong entries.

  For a vulnerability:

  1. **Read the advisory** that the report links. Also when our code does not reach the vulnerable part, the repair comes first, because it costs less than an exception.
  2. **Does a new version repair it?** The package that the report names is often a dependency of a dependency. The line `repair` of the report says what npm proposes; run its command in the folder of the lock file, with `--ignore-scripts`:
     - `npm audit fix --package-lock-only`: only the lock file changes.
     - `install <package> <version>`: raise this dependency in the `package.json`, then run `npm install --package-lock-only --ignore-scripts`. Compare the version with the installed one first: npm also proposes an older major version, and that is no repair.
     - `none is known to npm`, or an older version: raise the package that has the advisory with `overrides` in the `package.json` of that folder, then run `npm install --package-lock-only --ignore-scripts`. When no repaired version exists, or the package is bundled into another one, which `overrides` does not reach, replace the package that brings it in, or do without it.
  3. **Does it break our code?** The repair goes in a pull request of its own, with the whole CI green. When the finding came with your own pull request, repair it there.

  When none of this helps, for a vulnerability or for a lock file that stays `NOT CHECKED`, report the finding, what was tried and why it failed to the owner: only the owner allows an exception, and until then the check stays red.
- **CI runs on the final head of a pull request.** The last commit sent to an open pull request carries no GitHub Actions skip marker and no skip-checks trailer in its message. A skip explicitly requested for intermediate work does not extend to the final verification, and a restriction on local CLI or model execution is no permission to skip CI. Keep the repository's normal CI enabled on the final head and report its actual results for that commit.

### The review

```mermaid
flowchart TD
    A["The work is finished and committed, and the tests that Checks names are green; for the plugin also the wrong programs and the measurement"] --> B["Bring in the base branch, and push"]
    B --> C["One /code-review with --fix on the whole change"]
    C --> S{"Does the change touch a sensitive part?"}
    S -->|yes| T["Commit the repairs, then /security-review, once"]
    S -->|no| D
    T --> D["Close every finding: repaired, moved to an issue, or declined with its reason"]
    D --> E["Run the tests of what the repairs changed, for the plugin the wrong programs again"]
    E --> F{"Is it green?"}
    F -->|no| G["Repair the cause"]
    G --> E
    F -->|yes| H["Commit, bring in the base branch, push and gh pr ready: the CI starts, and for the plugin the measurement runs beside it"]
    H --> J{"For the plugin: is a cost worse without a reason?"}
    J -->|yes| K["gh pr ready --undo, and repair the cause"]
    K --> E
    J -->|"no, or it is not the plugin"| I(["Merge, without another review"])
```

- **Every pull request gets exactly one review: one run of the skill `code-review` of Claude Code with `--fix`, on the whole change,** also when the change is only documents, rules or pages of the wiki. The run repairs what it finds, and the pull request goes in. No second run reads the repairs, no closing run and no review in parts follows, and nobody asks the user about the findings. The skill reads the change in [a context window of its own, and `--fix` writes the repairs into the working tree](https://code.claude.com/docs/en/code-review-local). This is a deliberate exception from the principle `proof-gives-authority-not-role` of the skill `engineering-principles`: nobody else reads the repairs, so the tests, the wrong programs and the CI have to carry their proof.
- **The command,** run in the root of the repository on a commit, so that Git shows what the run changed. "The plugin" is `packages/` and what proves it: `tests/fixtures/`, everything whose path begins with `docs/coverage`, and the files in `tests/` whose name begins with `coverage`, `elements`, `fixtures`, `renaming` or `solver`. `<range>` is the whole change, `refs/remotes/origin/<base>...HEAD`, to which the rules of `REVIEW.md` are added, as the next point says.

  | The change touches | Lines of code | Command |
  | --- | --- | --- |
  | the plugin | more than 100 | `/code-review high --fix --max-findings all --include-nits --include-pre-existing <range>` |
  | the plugin | at most 100 | `/code-review high --fix --max-findings default --include-nits --include-pre-existing <range>` |
  | anything else | any number | `/code-review medium --fix --max-findings default --include-nits <range>` |

  Write every option out each time: Claude Code [remembers the level and `--max-findings`](https://code.claude.com/docs/en/code-review-local) of the last run, and without the two `--include` options it hides the nits and the defects that were there before. This command counts the added and the deleted lines without documents, tests and lock files:

  ```bash
  git diff --numstat refs/remotes/origin/<base>...HEAD -- . ':(exclude)*.md' ':(exclude)*package-lock.json' ':(exclude)*go.sum' ':(exclude,glob)**/test/**' ':(exclude,glob)**/tests/**' ':(exclude,glob)**/testdata/**' ':(exclude)*_test.go' ':(exclude)*.test.*' | awk '{ lines += $1 + $2 } END { print lines + 0 }'
  ```
- **The rules that `code-review` reads stand in two files in the root of the repository, and the author writes those of `REVIEW.md` into every command.** `CLAUDE.md` has one line, which imports the rules of the repository, because the skill [follows this file](https://code.claude.com/docs/en/code-review-local). `REVIEW.md` says which finding is Important. A session that did not start in the folder of the repository, such as a cloud thread of a project, does not follow it, and says so in the line `REVIEW.md wasn't followed`; to name the file in the command does not help, its text does. So print the file of the default branch with `git show refs/remotes/origin/<default branch>:REVIEW.md`, and add all its lines word for word, on one line, after the range: `<range>, and these rules of the repository hold for the report: <lines>`. A change of the file works only after its merge.
- **Every finding is closed before the merge.** What the run left open, the author closes in the same way: repaired at its cause with a test that fails without the repair, moved to an issue with the reason that "Evidence in the texts" asks for, or declined with its reason in the section `## Reviews` of the pull request. A repair of the run that is wrong is taken back. That section also has the full hash of the commit that the run read.
- **After the repairs the tests run, not a review:** the tests of what changed, by name, the linters and the check of the format, and for a change of the plugin the wrong programs again. What the base branch reports and the repaired change lets pass is repaired before the merge, and so is correct code that the base branch accepts and the repaired change refuses, and a crash of the repaired plugin alone. The measurement of a change of the plugin is repeated too, beside the CI: a cost that got worse without a reason is repaired before the merge.
- **The skill `security-review` runs once, after `code-review`, when the change touches one of these sensitive parts, and otherwise not at all:** a workflow, a permission or a secret; the reading of text from outside (an issue, a comment, an event, a package); the start of an external program or a shell; a download, a new dependency or an install script; a script that deletes, pushes or publishes. Commit the repairs of `code-review` first, because `security-review` reads [the diff between the branch and the default branch](https://code.claude.com/docs/en/commands), and `--fix` leaves its repairs uncommitted in the working tree. It is no second review of the code. When only documents or tests changed, it does not run.
- **What changes after the review needs no new one:** the repair of a red CI run, a base branch that came in, a resolved conflict. The tests of that part and the CI on the new head are the proof. This is a deliberate exception from the principle `evidence-bound-to-the-exact-version` of the skill `engineering-principles`, and it covers only the review: the CI has to be green on exactly the head that is merged.

### Merge

- **Merge without asking when every check is green on the final head, the review has run, every finding is closed and, for a change of the plugin, the measurement repeated after the repairs has ended and its numbers stand in the pull request.** The one exception is the pull request of a person outside the organization: the maintainer merges it, as the repository's `CONTRIBUTING.md` says.
- **The agent that merges opens the links in the section `## Sources` before the merge,** and checks that they say what is claimed. It also checks what `code-review` does not read, because that run gets only the diff: that the type in the title and the text of the squash are true for the change, as the skill `release` says, and that each reason below `## Defects moved to an issue` is true and its issue has the proof. What is false is corrected before the merge.
- **Merge only a head that contains the newest commit of the base branch and has green CI on it, and only a pull request without the label `path-leak`.** Right before `gh pr merge <n>`:
  1. Require that the head contains the freshly fetched base branch: `git merge-base --is-ancestor refs/remotes/origin/<base> refs/remotes/origin/<branch>` exits 0 ("The base branch check").
  2. Require green CI on that head: every check of every CI run its files start, not only the ones a ruleset names. `gh pr checks` does not show all of them, because GitHub evaluates for a pull request only [the checks of some events](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/troubleshooting-required-status-checks). So list what is not green on the head, with its result, name and address. `<commit>` is the full hash that `gh pr view <n> --json headRefOid --jq .headRefOid` prints, never `HEAD`, which the API reads as the newest commit of the default branch:

     ```bash
     gh api --paginate "repos/<owner>/<repo>/commits/<commit>/check-runs?per_page=100" --jq '.check_runs[] | select(.app.slug != "github-actions") | select(.conclusion | IN("success", "neutral", "skipped") | not) | "\(.conclusion) \(.name) \(.html_url)"'
     gh api --paginate "repos/<owner>/<repo>/actions/runs?head_sha=<commit>&per_page=100" --jq '.workflow_runs | group_by([.workflow_id, .event])[] | map(select(.conclusion | IN("skipped", "cancelled") | not)) as $ran | .[] | . as $run | ({"skipped": 60, "cancelled": 0}[$run.conclusion // ""]) as $window | select($window == null or (any($ran[]; (.created_at | fromdate) + $window >= ($run.created_at | fromdate)) | not)) | select(.conclusion | IN("success", "neutral") | not) | "\(.conclusion) \(.name) \(.event) \(.html_url)"'
     gh api --paginate "repos/<owner>/<repo>/commits/<commit>/status?per_page=100" --jq '.statuses[] | select(.state != "success") | "\(.state) \(.context) \(.target_url)"'
     ```

     Every line of the three outputs counts, without an exception, and each output lists what the other two do not. The first lists the check runs of programs other than GitHub Actions. The second lists the workflow runs of GitHub Actions, each with the result of all its jobs, also a run that ended before it had a job (`startup_failure`, `action_required`). The third lists the [commit statuses](https://docs.github.com/en/rest/commits/statuses), which some programs write in place of a check run.

     The second command leaves out a `cancelled` or `skipped` run that another run of the same workflow for the same event replaced. That other run is neither cancelled nor skipped, and it was created at the same time or later; for a `skipped` run, also at most 60 seconds earlier. GitHub creates the runs of one moment in any order, and a run from long before a draft was edited has not checked the edited title.

     A `skipped` line means that the workflow has checked nothing on this head, although GitHub counts [a skipped job as successful](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/control-jobs-with-conditions), also for a required check. The real run comes some seconds after `gh pr ready <n>`, and sometimes it does not come. The flowchart below shows what to do then.

     Empty output also comes from a head on which nothing has started yet: `gh api --paginate "repos/<owner>/<repo>/actions/runs?head_sha=<commit>&per_page=100" --jq '.workflow_runs[] | "\(.conclusion) \(.name)"'` lists every workflow run of the head, with `null` for a run that has not ended.

     ```mermaid
     flowchart TD
         A["Run the three commands for the head"] --> B{"What do the lines say?"}
         B -->|"nothing, and every check that the workflow files start on this head has ended"| Z(["The CI is green"])
         B -->|"null, pending, or nothing while such a check has not started or not ended"| C["Wait until the runs have ended"]
         C --> A
         B -->|"action_required"| P["Ask the user: a person has to approve the run"]
         P -->|"approved"| C
         B -->|"skipped"| S{"Has a minute passed since the last gh pr ready?"}
         S -->|no| W["Wait until that minute has passed"]
         W --> A
         S -->|yes| T{"Was gh pr ready already repeated for this head?"}
         T -->|no| R["gh pr ready --undo, then gh pr ready"]
         R --> W
         T -->|yes| U["Report it to the user as a blocker"]
         B -->|"another result"| F["Open the address and find the cause"]
         F --> G{"What does the repair change?"}
         G -->|"a file"| H["gh pr ready --undo, repair, test and gh pr ready: the new head has its own lists"]
         G -->|"a text that came with the event of the run (a review, a comment)"| E["Repair the text, then push an empty commit: git commit --allow-empty"]
         G -->|"neither"| I["Remove the cause, then start the run again"]
         H --> A
         E --> A
         I -->|"started"| C
         I -->|"GitHub refuses, or the line is a commit status, which has no run"| E
     ```

     `gh run rerun <run id>` starts a run again; the run id stands in the address after `/actions/runs/`. The new result replaces the old one in the lists. For a repaired review or comment this does not help, because the run reads the old text again.
  3. Where the repository has the label `path-leak`, require that the pull request does not have it. The label says that a text of the pull request contains the path of a home folder. This command must not print it:

     ```bash
     gh pr view <n> --json labels --jq '.labels[].name'
     ```

     The label is needed beside the lists of step 2, because these show only the runs of this head: the run for a comment in the conversation of the pull request stands on the default branch, and the run for an earlier review can stand on an earlier head. When the command prints the label, first follow the section "A path that was sent" in `references/rules.md` of the skill `github-issue-flow`. Then begin again with step 1, because the edit of a review starts a new run on this head.

  When the base branch has moved since, also without a conflict, bring it in as "The base branch check" says, and wait for green CI on the new head. When it brings a conflict, run `gh pr ready <n> --undo` first, and after the resolution the tests of that part.
- **After a pull request merges, wait until every workflow run that the merge started has ended, and report the work as done only when all of them are green.** What runs only after a merge, such as the release or the publication of a wiki, does not show in the checks of the pull request, and an unstable test can end red although the same files were green before the merge. The commands of step 2 show what has not ended and what is not green, with the commit that `gh pr view <n> --json mergeCommit --jq .mergeCommit.oid` prints. A run for an issue or a comment (event `issues` or `issue_comment`) can stand on the same commit, but the merge did not start it. A red run is handled as "Checks" says. For a workflow that releases, the skill `release` has the steps, also for a failed run.
- **Pull the base branch after every merge** into the local checkout before starting new work.
- **Clean up a pull request's branch and worktrees once it has merged**, right after pulling the base branch, with [scripts/clean-merged.mjs](scripts/clean-merged.mjs). Run it in a checkout of the repository, outside of the worktree that goes:

  ```bash
  node scripts/clean-merged.mjs --repo <owner>/<repository> <n>
  ```

  ```mermaid
  flowchart TD
      A{"MERGED, and not from a fork?"} -->|no| X(["Exit code 1: nothing was removed"])
      A -->|yes| C{"Is there a local branch?"}
      C -->|no| R
      C -->|yes| D{"Is it the merged commit, if needed after a fast-forward?"}
      D -->|no| X
      D -->|yes| W{"Does Git remove every worktree of the branch?"}
      W -->|no| K(["Exit code 1: the branch stays here, nothing is deleted on GitHub"])
      W -->|yes| L["Delete the local branch"]
      L --> R{"Does the branch on GitHub still stand at the merged commit?"}
      R -->|"yes, or it is already gone"| P["Delete it and its remote-tracking ref"]
      P --> Z(["Exit code 0"])
      R -->|no| Y(["Exit code 1: it stays on GitHub, the rest is removed"])
  ```

  On exit code 1 something stayed in place, and the output says what and why: commits outside of the merged pull request, an uncommitted or untracked file, a locked worktree, a worktree inside another one, a branch that the main worktree has checked out, or work that somebody pushed after the merge. Report it as a blocker with that output, and never remove it by force: `git branch -D` and `git worktree remove --force` are not used. After the cause is gone, run the script again; what is already removed does not disturb it. It touches only the branch and the worktrees of that pull request, never a tag ("Tags"). A stale branch or worktree makes it unclear what is still in progress and invites new work on an old base.

### Tags

- **A pushed tag is never moved or deleted**: a version has to name the same files wherever it was installed.

## Buktatók

- **A `main` nevű alapbranch feltételezése:** az alapbranch a pull request vagy a feladat megnevezte branch, ennek híján a repository alapértelmezett branche; a nevét nem találod ki ("The base branch").
- **Egyetlen elbukott `git fetch`:** nem bizonyítja, hogy a GitHub nem érhető el, és nem ad engedélyt arra, hogy a helyi vagy gyorsítótárazott alapbranchről indulj; a hibát diagnosztizálod, és újrapróbálod ("Start from the current base branch").
- **Draft ott, ahol a CI drafton is fut:** ha a CI a draftot nem hagyja ki, a draft CI-időt nem spórol, csak a merge-et tartja vissza, és egy ready előtt véget érő futás után a munka nem kerül be. Ezért ott a PR ready-ként nyílik, és draft csak addig, amíg a munka még nem mergelhető ("Branches and pull requests").
- **Skip-jelölő a végső fejen:** az utolsó commit, amelyet egy nyitott pull requestre küldesz, nem hordoz GitHub Actions skip-jelölőt, mert a köztes munkára kért kihagyás nem terjed ki a végső ellenőrzésre ("Checks").
- **A test that is red only in CI:** its result depends on something the machines do not share. Five cases: a name that contained a hash of the checkout path passed or failed with the first character of the hash; a tool chose another output format because `GITHUB_ACTIONS` was set; a test set a file back in time, which moves its birth time on macOS and not on Linux; a test started `bash -c` from Node.js without `SHLVL` in its environment, so bash took its input, a socket, for a remote shell and read the `.bashrc` of the computer, which [`--norc` prevents](https://www.gnu.org/software/bash/manual/html_node/Bash-Startup-Files.html); and a test compared two short durations on a clock on the wall, which also counts the work of other processes. Run the test in another folder, with the variables of the CI, in a Linux container and in several copies side by side to see it fail, then take the dependence out of the test, for example by naming the output format, or by comparing processor time (`process.cpuUsage()`) and the smallest of several rounds. That time still contains the helper threads of the runtime, such as the garbage collector, so a test of the growth of a cost compares sizes that lie far apart: a linear and a quadratic cost then differ by far more than the disturbance ("Checks").
- **A CI job nobody requires:** the ruleset is a setting of the repository, so no file and no test shows that a new job that belongs there is missing, and a red job that no required check reads does not stop the merge. Compare the required checks with the jobs after the merge that adds one ("Checks").
- **A green summary of the checks:** `gh pr checks` and the field `statusCheckRollup` leave out the runs of some events altogether, and `gh pr checks` keeps [only the newest run](https://github.com/cli/cli/blob/402901daf95f1035868ff9b3ca73ed4e5a9c9e5c/pkg/cmd/pr/checks/aggregate.go) for each name, workflow and event. Nothing says that a red run is missing. A run that ended before it had a job stands only in the list of the workflow runs. So read all three lists: the check runs, the workflow runs and the commit statuses ("Merge").
- **A pull request that is ready, but whose CI skipped everything:** after `gh pr ready` sometimes no run comes that is not `skipped`, seen when a commit was pushed only seconds before. The head then has only the skipped checks of the draft. A skipped run of the draft, from a push or an edit of the description, can also start later than the real one and hide its green checks: the merge is then refused with `N of 15 required status checks are expected`. So let the runs of the last push and of the last edit end before `gh pr ready`. When it has happened, make the pull request a draft again, wait until no run is left, and mark it ready once more. The GraphQL field `statusCheckRollup.state` reads `SUCCESS`, and of the three commands of "Merge" only the second one shows it, so its `skipped` lines are never passed over.
- **The title or the description edited right before the merge:** where a required check runs on the event `edited`, the edit starts that check again on the same head. Until it ends, the merge is blocked, although every check was green before, and `gh pr merge` stops with "the base branch policy prohibits the merge". Edit first, then wait for the checks, then merge ("Merge").
- **A schedule in a workflow that a pull request needs:** in a public repository GitHub switches a workflow with a `schedule` off after 60 days without activity, for its other events too. A required check in that file then never starts, and nothing can be merged. A schedule stands in a workflow file of its own ("Checks").
- **A conflict that spans a whole Markdown table:** the formatter pads every cell of a column to the longest one, so one long cell changes every row, and two branches that each add a row to the same table conflict in all of it. Take the merge back with `git merge --abort` and repeat it with `git merge -Xignore-space-change refs/remotes/origin/<base>`, then run the formatter, which pads the table again. Git then [counts a line in which only the amount of white space differs as unchanged](https://git-scm.com/docs/merge-strategies), so only the rows that both sides changed stay in conflict. The option holds for every file that both sides changed, and there it drops without a message an indentation that only one side changed, also when the other side did not touch the line. So before the commit, take the files that both sides changed ("The base branch check" has the command, which compares with `HEAD` and so still works in the middle of the merge), and read each one in which the indentation has a meaning, such as a workflow, in two comparisons: `git diff HEAD -- <file>` shows an indentation of our branch that was lost, and only `git diff refs/remotes/origin/<base> -- <file>` shows one of the base branch.
- **The short name of a branch in a script that decides something:** Git takes a tag with the name `origin/main` before the remote-tracking branch, prints only a warning and exits with 0 ([gitrevisions](https://git-scm.com/docs/gitrevisions)). A program that compares a pull request with its base branch names it in full, `refs/remotes/origin/<base>` ("The base branch check").
- **An own CodeQL workflow beside GitHub's default setup:** the two exclude each other. While the default setup is on, GitHub refuses the results of the workflow, and every one of its jobs ends red. Switch the default setup off in the settings of the repository before the first run of an own workflow ("Checks").
- **Takarítás erőltetve:** a `git branch -D` és a `git worktree remove --force` nem használható, mert elvinné a pull requesten kívüli commitokat vagy a nem commitolt fájlokat; az ilyen branch vagy worktree marad, és blokkolóként jelented ("Merge").
- **Cleaning up by hand:** a squash merge puts a new commit on the base branch, so neither `git branch --merged` nor `git branch -d` on a branch that follows the base branch recognizes merged work, and a local branch that only lacks the last commits looks like unmerged work. The script compares the commits with the merged pull request instead ("Merge").
- **`--force-with-lease` for a branch that is gone:** with the full name of the ref Git answers `stale info`, the same as for a branch that moved, so the answer does not tell the two apart. Ask first whether the branch exists (`git ls-remote`), and let the lease guard only the deletion.
- **A setting of Git that changes what a command removes or publishes:** with `status.showUntrackedFiles=no`, `git worktree remove` deletes untracked files; with `fetch.pruneTags`, or a refspec for tags in `remote.<name>.fetch`, `git fetch --prune` deletes tags that exist only here; with `push.followTags`, every `git push` publishes annotated tags too, `--delete` included. None of them ends with an error. A command that removes or pushes in a script therefore states the option itself, and a test runs it with each of these settings. For `git fetch --prune` no option is enough: `--no-prune-tags` does not stop a configured refspec for tags. A refspec on the command line keeps the tags, but it replaces the configured refspecs, so the fetch deletes every ref below its destination that only they cover, for example `origin/pr/7` in a clone that also fetches `refs/pull/*/head`. To drop the remote-tracking ref of one branch, run `git ls-remote origin refs/heads/<branch>`, and only when it prints nothing and exits 0, `git update-ref -d refs/remotes/origin/<branch>` ("Merge").
- **Pull request link egy másnak szóló üzenetben:** ha egy üzenet (chat, issue-komment) arra mutat, amit egy pull request hoz létre (skill, dokumentum, szkript), az olvasónak a merge utáni, tartós helye kell: a fájl linkje a base branchen (`https://github.com/<owner>/<repo>/blob/<base>/<path>`). A pull request egyszeri változás, amely a merge után lezárul. Ha még nincs mergelve, előbb merge, vagy az üzenet megmondja, hogy a merge után hol lesz.

## Ellenőrzés

- A helyi alapbranch egyezik a frissen fetch-elt `origin/<base>`-zel, mielőtt a munkabranchet létrehozod.
- Merge előtt a friss `git fetch origin` után a `git merge-base --is-ancestor refs/remotes/origin/<base> refs/remotes/origin/<branch>` 0-val lép ki, a fejen zöld a CI, the one review has run, every finding is closed, and for a change of the plugin the repeated measurement has ended ("The review").
- Before a merge, `gh pr view <n> --json labels --jq '.labels[].name'` does not print `path-leak`.
- The script of the clean-up after a merge exits with 0, or its output stands in the report as a blocker.
- After a change of the script its tests pass, from the folder of the skill: `node --test scripts/test/` ([scripts/test/clean-merged.test.mjs](scripts/test/clean-merged.test.mjs)).
