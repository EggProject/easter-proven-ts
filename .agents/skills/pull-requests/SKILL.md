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
  1. right before a review starts, so that the review reads the state that is going to be merged;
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
- **A pull request stays a draft until the reviews it needs have accepted it, where the CI skips drafts.** Then no commit of a repair starts the CI. `gh pr create --draft` opens it. During the work, the reviews and the repairs only the tests that "Checks" names run, on the author's machine. When no review is missing any more ("Review rounds"), bring in the base branch ("The base branch check"). When that brought a conflict, the resolved conflict needs a new review first. When it brought none, run `gh pr ready <n>` (or "Ready for review"): it starts the run of the CI on the current head within seconds; sometimes that run does not come, and step 2 of "Merge" says what to do then. The CI decides, and it too runs only what the change affects. The author's machine never runs a test that the change does not affect. When the CI is red, or a defect is found later, take the pull request back with `gh pr ready <n> --undo`, repair it, have the new head reviewed as "Review rounds" says, and mark it ready again. Where the CI runs on a draft too (its pull-request jobs carry no `if:` that skips a draft), a draft saves no CI time: open the pull request ready (`gh pr create` without `--draft`), and as a draft only while the work is not mergeable yet. How the CI treats a draft, a later push and `workflow_dispatch` stands in its workflow file. Merge only a ready pull request whose head has green CI; GitHub refuses to merge a draft. In a private repository on GitHub Free, branch protection, rulesets and required status checks are unavailable (the API answers 403, "Upgrade to GitHub Pro"): draft status is the only gate GitHub enforces, and a label or a job could block nothing. A workflow with a required check uses neither `paths` nor `paths-ignore`: a check that never starts stays pending and blocks the merge for ever. Every CI rule in this skill is binding, and together they keep CI from running where it adds nothing.

### A big piece of work

```mermaid
flowchart TD
    A["The plan of the work has several parts"] --> B["A collecting branch, made from the default branch"]
    B --> C["The next part: a branch and a small pull request into the collecting branch"]
    C --> D["Its reviews read only the part"]
    D --> E["Start the CI by hand on the branch of the part"]
    E --> F{"Is it green?"}
    F -->|no| G["Repair the part"]
    G --> D
    F -->|yes| H["Merge the part into the collecting branch"]
    H --> I{"Is a part missing?"}
    I -->|yes| J["Bring the default branch into the collecting branch"]
    J --> C
    I -->|no| N["Bring the default branch into the collecting branch"]
    N --> K["A pull request of the collecting branch into the default branch: its reviews read the whole"]
    K --> L(["The CI, and Merge"])
```

**A big piece of work goes into a collecting branch in small pull requests, and only the finished whole goes into the default branch,** because a review finds less in a big change, and the default branch never has a half of the work. The plan in the issue names the parts before the first one starts.

- For a part, `<base>` is the collecting branch, so every range of a review in this skill reads only the part.
- Bring the default branch into the collecting branch before each new part and before the last pull request, with a merge commit (`git merge refs/remotes/origin/<default branch>`), which is pushed without a pull request. The review of the whole also reads how a conflict was resolved.
- A pull request into another branch than `main` starts neither `ci.yml` nor `codeql.yml` nor `audit.yml`, because a result against another base branch must not count for `main`. So start the first two by hand on the branch of the part, after its reviews; the commands of step 2 of "Merge" then show their results. The audit runs on the last pull request.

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
- **The selection of the whole change runs once on the author's machine, before the first review, and is not repeated there,** because the CI runs the same selection on the final head, and a change in a central file of the plugin selects nearly every test. While a repair is in work, only its own test runs, by name, red before it and green after it. In every later round the new and changed tests, the tests of the changed functions, the linters and the check of the format run, and nothing else. After a failure only the failed tests and those of the repaired function are repeated. The author never runs every test (`npm test -- --all`) for a change. The steps, and what makes a narrow run green without a test: [references/test-runs.md](references/test-runs.md).
- **Before code that works is replaced, list what the old code does, and write the missing tests against the old code.** Read the code, its callers, its tests, its comments and the messages of its commits for the list. Every point of it needs a test that is green on the old code; the new tests go into a commit of their own, without a change of the code, and the rewrite starts only after that. The old and the new code give the same result for the same input, and no test is weakened to get there. The pull request says for each point which test shows it on the new code, or why it is given up. The first review starts only when the list is complete. The method is that of [Anthropic, September 2026](https://claude.com/resources/articles/how-to-prepare-for-ai-driven-code-modernization-projects) and of [Visual Studio Code, December 2026](https://code.visualstudio.com/docs/agents/guides/refactor-safely).
- **Before every review of a change of the plugin, wrong programs run on the base branch and on the change,** in a repository that has the skill `prover`: its [references/wrong-programs.md](../prover/references/wrong-programs.md) has the steps. What the base branch reports and the change lets pass is repaired before the review starts, and so is correct code that the base branch accepts and the change refuses.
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

### The author's own review

```mermaid
flowchart TD
    A["What Checks asks for before a review is done"] --> B{"How many lines of code changed?"}
    B -->|"0"| S
    B -->|"1 or more"| L["/code-review with the command of the table: the plugin with more than 100 lines gets the review in parts when it has not had one, everything else one run on the whole change; from the fourth run on, first the common cause, as the text below says"]
    L --> S{"Does the change, without its documents and tests, touch a sensitive part?"}
    S -->|yes| T["/security-review, once"]
    S -->|no| F
    T --> F["Verify each finding"]
    F --> X{"Is one of them the second failed repair of a defect that the base branch has too, and that this work does not have to repair?"}
    X -->|yes| Y["Take both repairs out, and give the defect an issue"]
    Y --> H{"Is a finding left that has to be repaired, after three runs or more, or after the closing run of a review in parts?"} -->|yes| I["Read the findings of all runs and name their common cause; when the same class came in three runs, or after a closing run, search the web and remove the cause everywhere at once"] -->|otherwise| R
    X -->|no| H -->|no| R["Repair the true ones that are left and have to be repaired, with a failing test"]
    I -->|"the plugin, after six rounds of repairs"| O["Ask the owner, and wait for the answer"] -->|"go on"| R
    R --> U["Close every finding, and commit what changed; when code changed after three runs or more, or after a review in parts or its closing run, with the line Common cause"] --> G{"Is the number of lines above 0 now, and has /code-review not run, or did code change since its last run?"}
    G -->|yes| K["Do what Checks asks for before a later review: the tests of what changed since, not the whole selection again"] --> P{"Which range does the rule below give?"}
    P -->|"the whole change"| W["/code-review on the whole change; in parts, when the table asks for that and it has not run yet"]
    P -->|"the repair: only in the plugin, from the third run on"| D["/code-review on the repair and on the other places with its class of defect"]
    W & D --> F
    G -->|no| V{"Did the last run read only a repair?"}
    V -->|yes| W
    V -->|no| Z(["Review rounds"])
```

- **The author of a change of code runs the skill `code-review` of Claude Code.** It is the review of the code: no independent review of the code follows ("Review rounds"). So commit first, and write the full hash of the commit that the last run read into the pull request. With 0 changed lines it does not run. This command, run in the root of the repository, counts the added and the deleted lines without documents, tests and lock files:

  ```bash
  git diff --numstat refs/remotes/origin/<base>...HEAD -- . ':(exclude)*.md' ':(exclude)*package-lock.json' ':(exclude)*go.sum' ':(exclude,glob)**/test/**' ':(exclude,glob)**/tests/**' ':(exclude,glob)**/testdata/**' ':(exclude)*_test.go' ':(exclude)*.test.*' | awk '{ lines += $1 + $2 } END { print lines + 0 }'
  ```

  The kind of the change and this number decide the command. The first row that fits counts, `<range>` is the target, to which the author adds the rules of `REVIEW.md` ("The rules that `code-review` reads" below), and "the plugin" is the first row of the table in "Who repairs a finding":

  | The change touches | Lines | Command |
  | --- | --- | --- |
  | the plugin | more than 100 | `/code-review medium --max-findings all --include-nits --include-pre-existing <range>`, the first time in parts, as the text below says |
  | the plugin | 1 to 100 | `/code-review medium --max-findings default --include-nits --include-pre-existing <range>` |
  | a sensitive part, the list of `security-review` below | 1 or more | `/code-review medium --max-findings default --include-nits <range>` |
  | anything else | more than 100 | `/code-review medium --max-findings default --include-nits <range>` |
  | anything else | 1 to 100 | `/code-review low --max-findings default --include-nits <range>` |

  Write every option out each time: Claude Code [remembers the level and `--max-findings`](https://code.claude.com/docs/en/code-review-local) of the last run, and without the two `--include` options it hides the nits and the defects that were there before.

  When code changed after a run, for example by the repair of a finding of this skill or of `security-review`, it runs again, within the limits of "Who repairs a finding". When code has to change after the third run or a later one, the author first reads the findings of all runs together and names the cause they share. When the same class of defect came in three runs, no single finding is repaired any more: search the web for the cause, and remove it in every place at once ("Review rounds"). Before the next run, the message of a commit made since the last one has the line `Common cause: <the cause>`, or `Common cause: none, <why the findings have nothing in common>`. The work ends with a run on the whole change after which no code changed.
- **In the first row, the first run is a review in parts, because one run reads only a sample of a big change.** The files are divided into parts that belong together; each part gets a `code-review` of its own that reads all of it, one more reads the whole change, and all of them read the same commit. Nothing is repaired before the last one has ended. Then every finding is run as a program, the true ones stand in one list by cause, and each cause is repaired once, in every place, in commits with the line `Common cause:`. When code changed, one closing run on the whole change follows; when that finds something that has to be repaired, no single repair follows: search the web for the cause that the findings of both rounds share, and remove it everywhere. The runs on that one commit count together as one run. The steps, the command, the sources and what speaks against it: [references/review-in-parts.md](references/review-in-parts.md).
- **The range is the whole change, `refs/remotes/origin/<base>...HEAD`, except in the plugin from the third run on.** There the range is `<commit>..HEAD`, where `<commit>` is the one that the last run read, and the text after it names the class of defect of the repair, so that the run also looks for it in other places: `<commit>..HEAD, and every other place with this defect: <class>`. Such a run still reads the whole change when the repair touches a folder that the change had not touched before, when it has more than 400 added and deleted lines, when the base branch came in since the last run, when it is the closing run of a review in parts, or when the next rule asks for it.
- **The last run before the merge reads the whole change.** When a run on a repair leaves nothing to repair, one more run on the whole change follows. When code changes after that one, for example by the repair of a finding, the next run reads the whole change again.
- **A finding does not always stop the merge.** A nit has to be repaired only when it is one of the grounds in "What rejects a change". A defect that the base branch has too stops nothing: it is repaired in the same pull request, or it gets an issue before the merge, with the reason that "Evidence in the texts" asks for. That part also says when its repair has to leave the pull request. The nits that are repaired go together into one commit. **Every finding is closed before the next run starts, and nothing is merged while one is open:** repaired, moved to an issue as the rule above allows, or declined with its reason in the section `## Reviews` of the pull request. This holds for every finding of every review, also for a nit, a remark and a false one ([Anthropic, October 2026](https://claude.dev/blog/solving-code-review-at-anthropic/)).
- **The rules that `code-review` reads stand in two files in the root of the repository, and the author writes those of `REVIEW.md` into every command.** `CLAUDE.md` has one line, which imports the rules of the repository, because the skill [follows this file](https://code.claude.com/docs/en/code-review-local). `REVIEW.md` says which finding is Important. A session that did not start in the folder of the repository, such as a cloud thread of a project, does not follow it, and says so in the line `REVIEW.md wasn't followed`; to name the file in the command does not help, its text does. So print the file of the default branch with `git show refs/remotes/origin/<default branch>:REVIEW.md`, and add all its lines word for word, on one line, after the range and after a class of defect: `<range>, and these rules of the repository hold for the report: <lines>`. A change of the file works only after its merge.
- **The author repairs the findings, without the option `--fix`,** because a repair by `--fix` can open a new hole while every test stays green, and because several runs of a review in parts would write the same files and repair their own examples, not the cause. The author verifies each finding, writes a test that fails, and then repairs it. A finding that is not true changes nothing; write down why.
- **The skill `security-review` runs once, in the same place, when the change touches one of these sensitive parts, and otherwise not at all:** a workflow, a permission or a secret; the reading of text from outside (an issue, a comment, an event, a package); the start of an external program or a shell; a download, a new dependency or an install script; a script that deletes, pushes or publishes. The number of lines does not matter here, because a new dependency can change nothing but a lock file. When only documents or tests changed, it does not run.

### Review rounds

```mermaid
flowchart TD
    P["The pull request is a draft: bring in the base branch, resolve a conflict, and have ready what Checks asks for before a review"] --> S{"What does the change outside the wiki still need?"}
    S -->|"code-review: the change has lines of code, and code changed since the last run or none has run"| CR["/code-review and its repairs, as in The author's own review"]
    CR --> P
    S -->|"an independent review: the change has no line of code, no accepted review is valid, and the next arrow does not fit"| A["Review everything outside the wiki, by the list of grounds; in the plugin from the third round on with the range of Who repairs a finding"]
    S -->|"only a small difference after an accepted review of the whole change, in a change without a line of code"| I
    A --> B{"Was a real defect found?"}
    B -->|"no: decline each remark that is left, with its reason"| P
    B -->|yes| C{"Do the repairs have to stop?"}
    C -->|"yes, in the plugin: six rounds of repairs are done"| AO["Ask the owner before the seventh, with the common cause, and wait for the answer"] -->|"go on"| E
    C -->|"yes, of a defect that the next arrow does not fit: the same class of defect in a third round, or outside the plugin a third run with a ground for a rejection"| E["Find the common cause in the findings of all rounds, search the web for it, and solve it in all places at once, with the line Common cause in the commit"]
    E --> P
    C -->|"yes, of one defect: its second repair failed, the base branch has it too, and this work does not have to repair it"| J["Take both repairs out"]
    J --> M
    C -->|"no, but it is a known defect without an issue, a remark whose repair cannot go into the same pull request, or a remark of the third run outside the plugin"| M["Each of these defects gets an issue with its proof, or goes into an open one that fits, with the reason why it is not repaired here"]
    M --> P
    C -->|no| R{"Which file does the repair change?"}
    R -->|"one outside the plugin and the wiki"| H["The reviewer repairs it in the same run"]
    R -->|"one of the plugin or of the wiki"| D["A new run repairs it"]
    D --> K{"Was it a ground for a rejection?"}
    K -->|"yes, or a file of the wiki"| P
    K -->|"no, a remark"| I
    H --> I["Another fresh run reads only the commits of the repair"]
    I --> B
    S -->|nothing| W{"Does the change of the wiki need its two reviews?"}
    W -->|yes| X["The two reviews of the wiki"]
    X --> Y{"Did both accept?"}
    Y -->|no| C
    Y -->|yes| P
    W -->|no| G["gh pr ready"]
    G --> N{"What comes out of the steps of Merge?"}
    N -->|"the CI is green, and the head contains the newest base branch"| Z(["Merge"])
    N -->|"a file has to change"| U["gh pr ready --undo"]
    U --> Q["A run repairs it"]
    Q --> O{"Which file did the repair change?"}
    O -->|"one of the plugin or of the wiki, or there was no independent review"| P
    O -->|"only others, after an independent review"| I
    N -->|"the base branch moved and brings a conflict"| V["gh pr ready --undo"]
    V --> P
    N -->|"the base branch moved without a conflict"| T["Bring it in, and wait for the CI"]
    T --> N
```

- **The review of a change of code is `code-review`, and no independent review of the code follows.** When code has changed since its last run, `code-review` runs again. The skill reads the change in [a subagent with a context window of its own](https://code.claude.com/docs/en/code-review-local), not in the run that wrote it, so a second review of the same code repeats the work. Code is here every file that is not a `*.md` file, also a test. The proof that no code has changed is that these two commands, run in the root of the repository, print nothing; `<commit>` is the commit that the last run read:

  ```bash
  git log --first-parent --no-merges --format= --name-only <commit>..HEAD -- . ':(exclude)*.md'
  git log --first-parent --merges --format= --remerge-diff <commit>..HEAD
  ```

  A change without a changed line of code, by the command of "The author's own review", has no run of `code-review` and gets the independent review. The two reviews of the wiki always stay.
- **A change also needs no review when an accepted one is still valid for it;** "Merge" says when that is so. After a resolved conflict none is valid any more. A pull request that changes only the wiki begins with the reviews of the wiki.
- **The same class of defect in a third round of review stops the repairs.** This holds for every review, also for those of the wiki. Findings are of one class when they come from the same cause, also in another file or sentence. The next step is then no further repair of the single finding: read the findings of all rounds together, name the cause they share, search the web for it, and remove it at once in every place that has it. Then the next review starts. A defect whose repairs have to leave the work ("Evidence in the texts") does not count here: they leave it, also when their second failure shows only in the third round.
- **The reviews of the wiki start only after the review of everything else has accepted it,** because the review of a page is wasted when the code it describes is rejected.
- **From the second round on, both reviews of the wiki read only the sentences that changed since the last round;** the review of the truth also reads the sentences about the same thing, on every page, and those about code that changed since then. Only a sentence that is false, that misleads or that hides the solution rejects. The skill `wiki` has the assignment of both.

#### Who repairs a finding

The table is about the independent review and the reviews of the wiki; a finding of `code-review` is repaired by the author, as "The author's own review" says. The two limits below hold for `code-review` and for the independent review alike, and the runs of both on one pull request count together.

| Files | Who repairs | Who looks at the repair |
| --- | --- | --- |
| The plugin and what proves it: `packages/`, `tests/fixtures/`, everything whose path begins with `docs/coverage`, and the files in `tests/` whose name begins with `coverage`, `elements`, `fixtures`, `renaming` or `solver` | a new run | a fresh review, from the third round on with the range that "The author's own review" gives for a run of `code-review`, so the last one reads the whole change, and only that one accepts it; for a remark, a fresh run that reads only the repair |
| `docs/wiki/` | a new run | the two reviews of the wiki |
| Everything else | the reviewer, in the same run | another fresh run, which reads only the commits of the repair |

- **A pull request with files of several kinds gets one review for everything outside the wiki.** The reviewer repairs what stands outside the plugin and reports the rest. A repair that has to change both follows the rule of the plugin.
- **The reviewer repairs the cause, not the single case,** and commits and pushes the repair to the branch of the pull request. A repair of code comes with a test that fails without it.
- **Nobody accepts a repair of their own.** The run that reads a repair is the review that "Merge" asks for on the new head. When it finds something in a file outside the plugin, it repairs that too, and the next fresh run reads its commits; in the plugin it only reports.
- **In the plugin a change gets at most six rounds of repairs; before the seventh, ask the owner,** with the findings of all rounds and the cause they share. A round is all repairs between two runs, and the runs of a review in parts on one commit are one run. A pull request that changes the plugin and other files has this limit. **Outside the plugin a change gets at most three runs:** the review, and two that read a repair. When the third still finds a ground for a rejection, the single repairs stop: before a fourth run, the common cause is found, written down in the line `Common cause:` of the commit ("The author's own review") and solved in every place, and every run after that needs the same again. A remark of the third run is not repaired any more: when it is a real defect, it gets an issue with its proof, and otherwise it is declined with its reason.
- **A small difference after the acceptance does not count towards the limits.** When the independent review accepted the whole change and a few sentences or lines outside the wiki change after that, one fresh run reads only this difference. When it finds a ground for a rejection, the ordinary rules go on.

#### What rejects a change

These grounds hold for every review outside the wiki, also in the plugin. Only they reject:

1. A wrong result. In the plugin this is every wrong program that passes without a message, however rare, and correct code that is refused. Elsewhere it is a case that the tools in use or an ordinary edit can produce.
2. The change is worse than the base branch.
3. An acceptance criterion of the issue is not met.
4. A false statement that makes an agent decide wrongly.
5. A broken rule of the repository, named by its text.
6. Changed logic without a test that catches its failure.
7. A known defect without an issue: a line that the change adds or alters, or the description of the pull request, names a defect that the change does not repair, and no open issue has it with its proof. A page of the wiki, a probe or a row in a list is no issue. The run that finds this opens the issue, or adds the defect to an open one that fits, and links it in the description of the pull request; this rejects the change only until the link stands there. A defect that was moved to an issue without a concrete reason why it is not repaired here, or with one that is not true, counts the same: the change is rejected until the reason stands in the issue and in the description, or the defect is repaired.

Everything else is a remark. A remark that is a real defect is repaired too, but it rejects nothing and causes no new review of the whole change: only its repair is read. A defect that the base branch has too, and that the change neither claims to solve nor makes worse, is a remark, also in the plugin; so is a rare case outside the plugin. When the repair of a remark cannot go into the same pull request, it gets an issue with its proof before the merge.

**The prompt of every review outside the wiki contains this list and the paragraph after it word for word, and adds no ground of its own.** From the second round on it also contains the findings of the earlier rounds and the range of commits since the last one.

### Merge

- **Merge without asking when every check is green on the final head, the required reviews have accepted it and every finding is closed.** The one exception is the pull request of a person outside the organization: the maintainer merges it, as the repository's `CONTRIBUTING.md` says.
- **When no independent review was needed, the agent that merges opens the links in the section `## Sources` before the merge,** and checks that they say what is claimed.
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
         G -->|"a file"| H["gh pr ready --undo, repair, review and gh pr ready: the new head has its own lists"]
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

  When the base branch has moved since, also without a conflict, bring it in as "The base branch check" says, and wait for green CI on the new head. When it brings a conflict, run `gh pr ready <n> --undo` first, because the resolved conflict needs a new review.
- **An accepted review stays valid when only the base branch came into the branch after it, without a conflict.** Green CI on the new head is enough then, because it runs on both changes together. This is a deliberate exception from the principle `evidence-bound-to-the-exact-version` of the skill `engineering-principles`, and it covers only the review: the CI has to be green on exactly the head that is merged. After a resolved conflict, or any other change, the new head needs a new review. For a change of code, that review is a new run of `code-review` ("Review rounds").
- **An accepted review of the code also stays valid when only the wiki changed after it.** Then only the reviews of the wiki run again. The proof is that these two commands, run in the root of the repository, print nothing; `<commit>` is the commit whose code was accepted. The first lists the files of the own commits since then, and the second shows every merge since then that had a conflict or in which something was changed by hand:

  ```bash
  git log --first-parent --no-merges --format= --name-only <commit>..HEAD -- . ':(exclude)docs/wiki'
  git log --first-parent --merges --format= --remerge-diff <commit>..HEAD
  ```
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
- **A pull request that is ready, but whose CI skipped everything:** after `gh pr ready` sometimes no run comes that is not `skipped`, seen when a commit was pushed only seconds before. The head then has only the skipped checks of the draft. The GraphQL field `statusCheckRollup.state` reads `SUCCESS`, and of the three commands of "Merge" only the second one shows it, so its `skipped` lines are never passed over.
- **The title or the description edited right before the merge:** where a required check runs on the event `edited`, the edit starts that check again on the same head. Until it ends, the merge is blocked, although every check was green before, and `gh pr merge` stops with "the base branch policy prohibits the merge". Edit first, then wait for the checks, then merge ("Merge").
- **A schedule in a workflow that a pull request needs:** in a public repository GitHub switches a workflow with a `schedule` off after 60 days without activity, for its other events too. A required check in that file then never starts, and nothing can be merged. A schedule stands in a workflow file of its own ("Checks").
- **The short name of a branch in a script that decides something:** Git takes a tag with the name `origin/main` before the remote-tracking branch, prints only a warning and exits with 0 ([gitrevisions](https://git-scm.com/docs/gitrevisions)). A program that compares a pull request with its base branch names it in full, `refs/remotes/origin/<base>` ("The base branch check").
- **An own CodeQL workflow beside GitHub's default setup:** the two exclude each other. While the default setup is on, GitHub refuses the results of the workflow, and every one of its jobs ends red. Switch the default setup off in the settings of the repository before the first run of an own workflow ("Checks").
- **Takarítás erőltetve:** a `git branch -D` és a `git worktree remove --force` nem használható, mert elvinné a pull requesten kívüli commitokat vagy a nem commitolt fájlokat; az ilyen branch vagy worktree marad, és blokkolóként jelented ("Merge").
- **Cleaning up by hand:** a squash merge puts a new commit on the base branch, so neither `git branch --merged` nor `git branch -d` on a branch that follows the base branch recognizes merged work, and a local branch that only lacks the last commits looks like unmerged work. The script compares the commits with the merged pull request instead ("Merge").
- **`--force-with-lease` for a branch that is gone:** with the full name of the ref Git answers `stale info`, the same as for a branch that moved, so the answer does not tell the two apart. Ask first whether the branch exists (`git ls-remote`), and let the lease guard only the deletion.
- **A setting of Git that changes what a command removes or publishes:** with `status.showUntrackedFiles=no`, `git worktree remove` deletes untracked files; with `fetch.pruneTags`, or a refspec for tags in `remote.<name>.fetch`, `git fetch --prune` deletes tags that exist only here; with `push.followTags`, every `git push` publishes annotated tags too, `--delete` included. None of them ends with an error. A command that removes or pushes in a script therefore states the option itself, and a test runs it with each of these settings. For `git fetch --prune` no option is enough: `--no-prune-tags` does not stop a configured refspec for tags. A refspec on the command line keeps the tags, but it replaces the configured refspecs, so the fetch deletes every ref below its destination that only they cover, for example `origin/pr/7` in a clone that also fetches `refs/pull/*/head`. To drop the remote-tracking ref of one branch, run `git ls-remote origin refs/heads/<branch>`, and only when it prints nothing and exits 0, `git update-ref -d refs/remotes/origin/<branch>` ("Merge").
- **Pull request link egy másnak szóló üzenetben:** ha egy üzenet (chat, issue-komment) arra mutat, amit egy pull request hoz létre (skill, dokumentum, szkript), az olvasónak a merge utáni, tartós helye kell: a fájl linkje a base branchen (`https://github.com/<owner>/<repo>/blob/<base>/<path>`). A pull request egyszeri változás, amely a merge után lezárul. Ha még nincs mergelve, előbb merge, vagy az üzenet megmondja, hogy a merge után hol lesz.

## Ellenőrzés

- A helyi alapbranch egyezik a frissen fetch-elt `origin/<base>`-zel, mielőtt a munkabranchet létrehozod.
- Merge előtt a friss `git fetch origin` után a `git merge-base --is-ancestor refs/remotes/origin/<base> refs/remotes/origin/<branch>` 0-val lép ki, a fejen zöld a CI, és a szükséges review-k elfogadták, or no independent review is needed ("Review rounds").
- Before a merge, `gh pr view <n> --json labels --jq '.labels[].name'` does not print `path-leak`.
- The script of the clean-up after a merge exits with 0, or its output stands in the report as a blocker.
- After a change of the script its tests pass, from the folder of the skill: `node --test scripts/test/` ([scripts/test/clean-merged.test.mjs](scripts/test/clean-merged.test.mjs)).
