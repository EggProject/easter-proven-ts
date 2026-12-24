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
    L -->|"after the next commit, when the base branch has moved, or right before the merge"| A
    B -->|"exit 1"| M["merge origin/base into the branch"]
    M --> C{"Conflict?"}
    C -->|yes| R["resolve it"]
    C -->|no| P["push"]
    R --> P
    P --> T["run the tests of the part the work touches"]
    T --> E{"Do they pass?"}
    E -->|yes| L
    E -->|no| F["repair the break"]
    F --> T
```

A pull request is merged only when its branch contains the newest commit of the base branch. Where the ruleset of the base branch demands it, GitHub refuses every other merge, also one without a conflict; this command then prints `true`: `gh api repos/<owner>/<repo>/rules/branches/<base> --jq '.[] | select(.type == "required_status_checks") | .parameters.strict_required_status_checks_policy'`.

- After `git fetch origin`, `git merge-base --is-ancestor origin/<base> <head>` exits 0 when the branch contains the newest base branch, and 1 when it does not. `<head>` is `HEAD` in the checkout of the branch, or `origin/<branch>`. `gh pr view <n> --json mergeable` does not answer this: it reads `MERGEABLE` also for a branch that lacks the newest commit of the base branch.
- On 1, merge `origin/<base>` into the branch, resolve a conflict when there is one, and push. `gh pr update-branch <n>` does the same on GitHub for a pull request without a conflict whose branch is not checked out.
- **Running work takes every new commit of the base branch at once,** and does not wait for its own end. Work is running from its first commit until its merge, also while its pull request waits for the review or the CI. Make the check after every commit, as soon as you learn that the base branch has moved, and right before the merge; commit what is not committed yet before the merge of the base branch, because Git refuses a merge that would overwrite uncommitted changes. After the push, run the tests of the part the work touches in the checkout, and repair a break before you go on, so that it shows during the work and not at its end.
- The CI of a pull request that is ready for review starts again on every new head. Only the merge waits for it: merge when the check exits 0 and the conditions of "Merge" hold for that head.

### Start from the current base branch

- **Work only from the base branch, freshly fetched from GitHub, and update the local base branch first.** That way nothing starts from an old state; no cached or offline fallback stands in for the fetch. Every step is required.
  1. Before new work or branch creation, run `git fetch origin` against the repository on GitHub and require exit code 0.
  2. Fast-forward the local base branch checkout to the freshly fetched `origin/<base>`: `git pull --ff-only origin <base>`, or, while on the base branch, a successful `git fetch origin` followed by `git merge --ff-only origin/<base>`.
  3. Verify that the local base branch equals the freshly fetched `origin/<base>`, and create the work branch from that commit. An existing work branch takes the freshly fetched base branch before implementation continues ("The base branch check").
  4. A worktree goes into the worktree folder that the task gives, never inside a repository: `git worktree add <worktree folder>/<name> -b <branch> origin/<base>`. A tool that puts its worktrees into the checkout by default is not used for it.
  5. Preserve uncommitted work: use a separate checkout of the base branch when needed; never stash, reset or discard it. A dirty or divergent base branch that cannot be updated is a blocker, not permission to start from an older commit.
  6. When the fetch fails, diagnose the actual error, retry the connection and, when available, check through the authenticated GitHub CLI; one failed attempt does not establish that GitHub is unavailable. A failed fetch gives no permission to proceed from the local base branch, a cached remote-tracking ref, or a local clone of an older checkout.
  7. If a fresh copy of the base branch still cannot be fetched, stop before branch creation or implementation and report the exact failed command, its error and the unresolved blocker. Do not substitute a cached commit, do not continue offline quietly, and do not claim that the remote or the local base branch is up to date without successful checks.
  8. Before pushing or opening a pull request, fetch again, update the local base branch, and merge `origin/<base>` into the branch when the branch does not contain it ("The base branch check").

### Branches and pull requests

- **Every change goes through a branch and a pull request**; nothing is committed to the base branch directly. A unit that changes a script in the workspace's own repository, with its tests, goes through a draft pull request there, as in a project repository, and through CI there once that repository has one.
- **A change to the rules of a project repository reaches its default branch at once and waits for nothing.** The rules are its agent instruction files and its `.agents/`, and the change is a rule, a command, a process step or a fact about a tool or API the repository is built on. It goes in a pull request of its own, typed `docs`, opened and marked ready at once and merged as soon as the checks below allow, never left on a branch beside other work. It waits for no other pull request and no plan step. Every session and every harness reads these files from the default branch, so a rule left on a branch is a rule nobody follows. Text that describes code a branch adds or changes, such as the layout entry of a new file or a new CI job's description, goes with that code in its pull request, because the rules on the default branch describe the code on the default branch.
- **Open a pull request as a draft, and mark it ready only for its final verification, where the CI skips drafts.** `gh pr create --draft` opens it. Where the CI runs on a draft too (its pull-request jobs carry no `if:` that skips a draft), a draft saves no CI time: open the pull request ready (`gh pr create` without `--draft`), and as a draft only while the work is not mergeable yet. `gh pr ready <n>` (or "Ready for review") starts the full run on the current head. How the CI treats a draft, a later push and `workflow_dispatch` stands in its workflow file. Merge only a ready pull request whose head has green CI; GitHub refuses to merge a draft. In a private repository on GitHub Free, branch protection, rulesets and required status checks are unavailable (the API answers 403, "Upgrade to GitHub Pro"): draft status is the only gate GitHub enforces, and a label or a job could block nothing. A workflow with a required check uses neither `paths` nor `paths-ignore`: a check that never starts stays pending and blocks the merge for ever. Every CI rule in this skill is binding, and together they keep CI from running where it adds nothing.

### Commit and pull request text

- Write the commit message following the template in the workspace's `.agents/templates/git/commit.md`.
- Write the pull request's title and body following the template in the workspace's `.agents/templates/git/pr.md`.

### Checks

- **The CI runs only on GitHub Actions, and a push waits for no local run.** While working, the coder runs the tests of the part the change touches, with the project's own test commands; a changed workflow file gets `actionlint` (`https://github.com/rhysd/actionlint`, a static checker for workflow files). That run counts only by the harness's own record of it. A test whose tool is missing on the author's machine may be skipped there; in CI a missing tool fails the test. The cause of a red CI run is found and fixed before the next push; a test that fails only in CI is fixed at its cause, never skipped there.
- **A new CI job is required only after two changes:** its name stands in the `needs` of the job that reads the results of all others, where the workflow has one, and among the required checks in the ruleset of the base branch. After the merge, this command has to print the name: `gh api repos/<owner>/<repo>/rules/branches/<base> --jq '.[] | select(.type == "required_status_checks") | .parameters.required_status_checks[].context'`.
- **A path of a home folder in a commit is removed from the history, not by a further commit,** because every pushed commit stays readable. When the CI step "Check every commit for the path of a home folder" is red, or `node scripts/home-folder-check.mjs range origin/<base> HEAD` ends with 3, in a repository that has this script:
  1. Correct the files the finding names: a folder is named by its role.
  2. Put all commits of the branch into one, whose message does not contain the path either:

     ```bash
     git fetch origin
     git reset --soft "$(git merge-base origin/<base> HEAD)"
     git add --all
     git commit
     ```

  3. Run the command above again. When it ends with 0, push: `git push --force-with-lease --force-if-includes`. The second option is needed because the `git fetch` of step 2 renews the lease, so the first one alone overwrites a commit that somebody else pushed ([git push](https://git-scm.com/docs/git-push)). When Git refuses the push, the branch on GitHub has a commit that was never in this branch: run `git merge origin/<branch>`. When the merge stops, at a conflict or because the hook finds the path that it brings back, correct the files and finish it with `git add --all` and `git commit`, because Git refuses the `git reset --soft` of step 2 in the middle of a merge. Then begin again with step 1. This is the one case in which the history of a pushed branch is rewritten; only the person who works on the branch does it.
  4. Report to the user which commit contained the path: GitHub can still show a rewritten commit under its hash ([GitHub Docs](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/removing-sensitive-data-from-a-repository)).

  When the title or the description of the pull request contains it, edit it and delete the earlier version of the description, as the skill `github-issue-flow` says.
- **A red check `audit` is repaired, never switched off,** in a repository that has `scripts/audit.mjs`. `node scripts/audit.mjs` prints the same report on the computer, and installs nothing:

  ```mermaid
  flowchart TD
      A["The check audit is red"] --> B{"Does the report say NOT CHECKED, or is there none?"}
      B -->|yes| C{"What is the reason?"}
      C -->|"the registry gave no usable answer, npm audit did not report the vulnerable package, a step before the script failed, or the job was stopped"| K["Run the job again"]
      C -->|"npm audit cannot judge these packages"| N{"Does a line say about the package that it brings other packages with it?"}
      N -->|yes| F
      N -->|no| O{"Does a package.json of our own, also in its field overrides, ask for the package with an address, a repository, an archive or a tag?"}
      O -->|yes| P["State a version of the registry there, delete the entry of the package, and let npm write it again"]
      O -->|no| L["Delete the entry that the line is about, and let npm write it again"]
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

  - `<location>: the registry ...`: the entry with this key does not state what the registry states. When a `package.json` of our own asks for an address or a repository, npm wrote it that way.
  - `<location>: the lock file has ..., and npm installs ...`: when the line ends with `because of "<source>" from <place>`, the place is the package that asks for the source; otherwise the lock file does not fit the `package.json`, and npm writes what is missing or removes what is too much.
  - `npm installs without "<source>" from <place>`: npm could not fetch an optional dependency, or another package stands in the place of a peer dependency.

  A place with `node_modules/` is an entry of the lock file: the source stands in this entry, so delete this one, or in the field `overrides` of our `package.json`, which replaces what that package asks for. Every other place is a `package.json` of our own. The entry `""` of the lock file, and the entry of a folder of our own, repeat what the `package.json` there states: never delete them, npm writes them again from the `package.json`.

  When npm itself refuses the project, for example with `could not resolve`, `npm install --package-lock-only --ignore-scripts` in the folder of the lock file prints what does not fit together.

  An entry that npm audit cannot judge is never edited, and none is deleted to make the check green: `npm install` would install the package all the same, and `npm ci` would refuse. Delete the entry only to have it written again, with `npm install --package-lock-only --ignore-scripts` in the folder of the lock file; without the deletion npm keeps most wrong entries.

  For a vulnerability:

  1. **Read the advisory** that the report links. Also when our code does not reach the vulnerable part, the repair comes first, because it costs less than an exception.
  2. **Does a new version repair it?** The package that the report names is often a dependency of a dependency. The line `repair` of the report says what npm proposes; run its command in the folder of the lock file, with `--ignore-scripts`:
     - `npm audit fix --package-lock-only`: only the lock file changes.
     - `install <package> <version>`: raise this dependency in the `package.json`, then run `npm install --package-lock-only --ignore-scripts`. Compare the version with the installed one first: npm also proposes an older major version, and that is no repair.
     - `none is known to npm`, or an older version: raise the package that has the advisory with `overrides` in the `package.json` of that folder, then run `npm install --package-lock-only --ignore-scripts`. When no repaired version exists, or the package is bundled into another one, which `overrides` does not reach, replace the package that brings it in, or do without it.
  3. **Does it break our code?** The repair goes in a pull request of its own, with the whole CI green. When the finding came with your own pull request, repair it there.

  When none of this helps, for a vulnerability or for a lock file that stays `NOT CHECKED`, report the finding, what was tried and why it failed to the owner: only the owner allows an exception, and until then the check stays red.
- **CI runs on the final head of a pull request.** The last commit sent to an open pull request carries no GitHub Actions skip marker and no skip-checks trailer in its message. A skip explicitly requested for intermediate work does not extend to the final verification, and a restriction on local CLI or model execution is no permission to skip CI. Keep the repository's normal CI enabled on the final head and report its actual results for that commit.

### Merge

- **Merge without asking when every check is green on the final head and the required reviews have accepted it.** The one exception is the pull request of a person outside the organization: the maintainer merges it, as the repository's `CONTRIBUTING.md` says.
- **Merge only a head that contains the newest commit of the base branch and has green CI on it, and only a pull request without the label `path-leak`.** Right before `gh pr merge <n>`:
  1. Require that the head contains the freshly fetched base branch: `git merge-base --is-ancestor origin/<base> origin/<branch>` exits 0 ("The base branch check").
  2. Require green CI on that head: every check of every CI run its files start, not only the ones a ruleset names. `gh pr checks` does not show all of them, because GitHub evaluates for a pull request only [the checks of some events](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/troubleshooting-required-status-checks). So list what is not green on the head, with its result, name and address. `<commit>` is the full hash that `gh pr view <n> --json headRefOid --jq .headRefOid` prints, never `HEAD`, which the API reads as the newest commit of the default branch:

     ```bash
     gh api --paginate "repos/<owner>/<repo>/commits/<commit>/check-runs?per_page=100" --jq '.check_runs[] | select(.conclusion | IN("success", "neutral", "skipped") | not) | "\(.conclusion) \(.name) \(.html_url)"'
     gh api --paginate "repos/<owner>/<repo>/actions/runs?head_sha=<commit>&per_page=100" --jq '.workflow_runs[] | select(.conclusion | IN("success", "neutral", "skipped") | not) | "\(.conclusion) \(.name) \(.html_url)"'
     gh api --paginate "repos/<owner>/<repo>/commits/<commit>/status?per_page=100" --jq '.statuses[] | select(.state != "success") | "\(.state) \(.context) \(.target_url)"'
     ```

     All three outputs count, except the line of a cancelled run that a newer run of the same workflow for the same event replaced: the newer run counts. The first lists the check runs, also those of other programs. The second lists the workflow runs, also one that ended before it had a job (`startup_failure`, `action_required`) and therefore has no check run. The third lists the [commit statuses](https://docs.github.com/en/rest/commits/statuses), which some other programs write in place of a check run.

     Empty output also comes from a head on which nothing has started yet: the second command without its `select(...) |` lists every workflow run of the head, with `null` for a run that has not ended.

     ```mermaid
     flowchart TD
         A["Run the three commands for the head"] --> B{"What do the lines that count say?"}
         B -->|"nothing, and every check that the workflow files start on this head has ended"| Z(["The CI is green"])
         B -->|"null, pending, or nothing while such a check has not started or not ended"| C["Wait until the runs have ended"]
         C --> A
         B -->|"action_required"| P["Ask the user: a person has to approve the run"]
         P -->|"approved"| C
         B -->|"another result"| F["Open the address and repair the cause"]
         F --> G{"What did the repair change?"}
         G -->|"a file"| H["Push the next commit: it has its own lists"]
         G -->|"a text that came with the event of the run (a review, a comment)"| E["Push an empty commit: git commit --allow-empty"]
         G -->|"neither"| I["Start the run again"]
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

  When the base branch has moved since, also without a conflict, bring it in as "The base branch check" says, and wait for green CI on the new head.
- **An accepted review stays valid when only the base branch came into the branch after it, without a conflict.** Green CI on the new head is enough then, because it runs on both changes together. This is a deliberate exception from the principle `evidence-bound-to-the-exact-version` of the skill `engineering-principles`, and it covers only the review: the CI has to be green on exactly the head that is merged. After a resolved conflict, or any other change, the new head needs a new review.
- **After a pull request merges, wait until the workflow that releases has ended green,** where the repository has one. The skill `release` has the steps, also for a failed run.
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
- **A test that is red only in CI:** its result depends on something the machines do not share. Four cases: a name that contained a hash of the checkout path passed or failed with the first character of the hash; a tool chose another output format because `GITHUB_ACTIONS` was set; a test set a file back in time, which moves its birth time on macOS and not on Linux; and a test compared two short durations on a clock on the wall, which also counts the work of other processes. Run the test in another folder, with the variables of the CI, in a Linux container and in several copies side by side to see it fail, then take the dependence out of the test, for example by naming the output format, or by comparing processor time (`process.cpuUsage()`) and the smallest of several rounds ("Checks").
- **A CI job nobody requires:** the ruleset is a setting of the repository, so no file and no test shows that a new job is missing there, and a red job that no required check reads does not stop the merge. Compare the required checks with the jobs after the merge that adds one ("Checks").
- **A green summary of the checks:** `gh pr checks` and the field `statusCheckRollup` leave out the runs of some events altogether, and `gh pr checks` keeps [only the newest run](https://github.com/cli/cli/blob/402901daf95f1035868ff9b3ca73ed4e5a9c9e5c/pkg/cmd/pr/checks/aggregate.go) for each name, workflow and event. Nothing says that a red run is missing. A run that ended before it had a job stands only in the list of the workflow runs. So read all three lists: the check runs, the workflow runs and the commit statuses ("Merge").
- **The title or the description edited right before the merge:** where a required check runs on the event `edited`, the edit starts that check again on the same head. Until it ends, the merge is blocked, although every check was green before, and `gh pr merge` stops with "the base branch policy prohibits the merge". Edit first, then wait for the checks, then merge ("Merge").
- **An own CodeQL workflow beside GitHub's default setup:** the two exclude each other. While the default setup is on, GitHub refuses the results of the workflow, and every one of its jobs ends red. Switch the default setup off in the settings of the repository before the first run of an own workflow ("Checks").
- **Takarítás erőltetve:** a `git branch -D` és a `git worktree remove --force` nem használható, mert elvinné a pull requesten kívüli commitokat vagy a nem commitolt fájlokat; az ilyen branch vagy worktree marad, és blokkolóként jelented ("Merge").
- **Cleaning up by hand:** a squash merge puts a new commit on the base branch, so neither `git branch --merged` nor `git branch -d` on a branch that follows the base branch recognizes merged work, and a local branch that only lacks the last commits looks like unmerged work. The script compares the commits with the merged pull request instead ("Merge").
- **`--force-with-lease` for a branch that is gone:** with the full name of the ref Git answers `stale info`, the same as for a branch that moved, so the answer does not tell the two apart. Ask first whether the branch exists (`git ls-remote`), and let the lease guard only the deletion.
- **A setting of Git that changes what a command removes or publishes:** with `status.showUntrackedFiles=no`, `git worktree remove` deletes untracked files; with `fetch.pruneTags`, or a refspec for tags in `remote.<name>.fetch`, `git fetch --prune` deletes tags that exist only here; with `push.followTags`, every `git push` publishes annotated tags too, `--delete` included. None of them ends with an error. A command that removes or pushes in a script therefore states the option itself, and a test runs it with each of these settings. For `git fetch --prune` no option is enough: `--no-prune-tags` does not stop a configured refspec for tags. A refspec on the command line keeps the tags, but it replaces the configured refspecs, so the fetch deletes every ref below its destination that only they cover, for example `origin/pr/7` in a clone that also fetches `refs/pull/*/head`. To drop the remote-tracking ref of one branch, run `git ls-remote origin refs/heads/<branch>`, and only when it prints nothing and exits 0, `git update-ref -d refs/remotes/origin/<branch>` ("Merge").
- **Pull request link egy másnak szóló üzenetben:** ha egy üzenet (chat, issue-komment) arra mutat, amit egy pull request hoz létre (skill, dokumentum, szkript), az olvasónak a merge utáni, tartós helye kell: a fájl linkje a base branchen (`https://github.com/<owner>/<repo>/blob/<base>/<path>`). A pull request egyszeri változás, amely a merge után lezárul. Ha még nincs mergelve, előbb merge, vagy az üzenet megmondja, hogy a merge után hol lesz.

## Ellenőrzés

- A helyi alapbranch egyezik a frissen fetch-elt `origin/<base>`-zel, mielőtt a munkabranchet létrehozod.
- Merge előtt a friss `git fetch origin` után a `git merge-base --is-ancestor origin/<base> origin/<branch>` 0-val lép ki, a fejen zöld a CI, és a szükséges review-k elfogadták.
- Before a merge, `gh pr view <n> --json labels --jq '.labels[].name'` does not print `path-leak`.
- The script of the clean-up after a merge exits with 0, or its output stands in the report as a blocker.
- After a change of the script its tests pass, from the folder of the skill: `node --test scripts/test/` ([scripts/test/clean-merged.test.mjs](scripts/test/clean-merged.test.mjs)).
