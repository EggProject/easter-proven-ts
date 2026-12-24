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

  3. Run the command above again. When it ends with 0, push: `git push --force-with-lease --force-if-includes`. The second option is needed because the `git fetch` of step 2 renews the lease, so the first one alone overwrites a commit that somebody else pushed ([git push](https://git-scm.com/docs/git-push)). When Git refuses the push, the branch on GitHub has a commit that was never in this branch: run `git merge origin/<branch>` and begin again with step 1. This is the one case in which the history of a pushed branch is rewritten; only the person who works on the branch does it.
  4. Report to the user which commit contained the path: GitHub can still show a rewritten commit under its hash ([GitHub Docs](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/removing-sensitive-data-from-a-repository)).

  When the title or the description of the pull request contains it, edit it and delete the earlier version of the description, as the skill `github-issue-flow` says.
- **CI runs on the final head of a pull request.** The last commit sent to an open pull request carries no GitHub Actions skip marker and no skip-checks trailer in its message. A skip explicitly requested for intermediate work does not extend to the final verification, and a restriction on local CLI or model execution is no permission to skip CI. Keep the repository's normal CI enabled on the final head and report its actual results for that commit.

### Merge

- **Merge without asking when every check is green on the final head and the required reviews have accepted it.** The one exception is the pull request of a person outside the organization: the maintainer merges it, as the repository's `CONTRIBUTING.md` says.
- **Merge only a head that contains the newest commit of the base branch and has green CI on it.** Right before `gh pr merge <n>`:
  1. Require that the head contains the freshly fetched base branch: `git merge-base --is-ancestor origin/<base> origin/<branch>` exits 0 ("The base branch check").
  2. Require green CI on that head: every check of every CI run its files start, not only the ones a ruleset names.

  When the base branch has moved since, also without a conflict, bring it in as "The base branch check" says, and wait for green CI on the new head.
- **An accepted review stays valid when only the base branch came into the branch after it, without a conflict.** Green CI on the new head is enough then, because it runs on both changes together. This is a deliberate exception from the principle `evidence-bound-to-the-exact-version` of the skill `engineering-principles`, and it covers only the review: the CI has to be green on exactly the head that is merged. After a resolved conflict, or any other change, the new head needs a new review.
- **After a pull request merges, wait until the workflow that releases has ended green,** where the repository has one. The skill `release` has the steps, also for a failed run.
- **Pull the base branch after every merge** into the local checkout before starting new work.
- **Clean up a pull request's branch and worktrees once it has merged**, right after pulling the base branch:

  ```mermaid
  flowchart TD
      A{"Does the pull request read MERGED?"} -->|no| N(["No cleanup yet"])
      A -->|yes| B["Fetch its head into origin/branch"]
      B --> C{"Is there a local branch?"}
      C -->|no| S4
      C -->|yes| D{"Does it equal headRefOid?"}
      D -->|"no, first comparison"| F["Fast-forward the local branch"]
      F -->|compare again| D
      D -->|"no, second comparison"| X(["Blocker: leave the branch and its worktrees, report"])
      D -->|yes| S1{"Step 1: does Git remove every worktree of the branch?"}
      S1 -->|no| X
      S1 -->|yes| S2["Step 2: let the local branch follow origin/branch"]
      S2 --> S3["Step 3: delete the local branch"]
      S3 --> S4{"Step 4: delete the branch on GitHub. What does Git answer?"}
      S4 -->|"deleted, or: remote ref does not exist"| S5["Step 5: drop the refs of deleted branches"]
      S4 -->|stale info| Y["Blocker: leave the branch on GitHub, report"]
      Y --> S5
      S5 --> Z(["Done"])
  ```

  First check that it merged: `gh pr view <n> --json state,headRefOid` reads `MERGED`. Then run `git fetch origin +refs/pull/<n>/head:refs/remotes/origin/<branch>`, because step 3 needs this ref at the merged head, and it can be stale, already gone, or moved by a later push. Every local commit was merged when `headRefOid` equals the output of `git rev-parse <branch>`. When the two differ, the local branch may only lack the last commits, for example after `gh pr update-branch`: run `git merge --ff-only <headRefOid>` in the worktree of the branch, or, when no worktree has it checked out, `git fetch origin refs/pull/<n>/head:<branch>`, and compare again. When they still differ, the local branch holds commits that were not merged, or an uncommitted or untracked file stopped the fast-forward: leave it and its worktrees in place, and report it as a blocker. Without a local branch, only steps 4 and 5 remain. Do not ask whether the base branch contains the head: a squash merge puts a new commit there, never the commits of the branch. When the two are equal, go on in this order:
  1. Remove every worktree that has the branch checked out: `git worktree remove <path>`.
  2. Make the local branch follow its own remote-tracking ref: `git branch --set-upstream-to=origin/<branch> <branch>`. `git branch -d` compares a branch with the ref it follows, and a branch made with `git worktree add ... origin/<base>` follows the base branch until it is pushed with `-u`.
  3. Delete the local branch: `git branch -d <branch>`. After a squash merge Git warns that the branch is not yet merged to `HEAD`, and deletes it.
  4. Delete the branch on GitHub, but only while it still stands at the merged head: `git push origin --delete --force-with-lease=<branch>:<headRefOid> <branch>`. The option forces nothing here. It is the guard: without it, the command also deletes a commit that somebody pushed after the merge, or new work under the same name. Two errors are expected, both with exit code 1:
     - `remote ref does not exist`: the branch is already gone, because GitHub deletes it by itself where the repository's `delete_branch_on_merge` setting is on. Go on.
     - `stale info`: the branch on GitHub holds other work. Leave it in place there, report it as a blocker, and go on.
  5. Drop the remote-tracking refs of deleted branches: `git fetch --prune origin`.

  When nothing had to be left in place, `git branch -a` and `git worktree list` then name neither the branch nor its worktree. The cleanup touches only that merged pull request's own branch and worktrees, never a tag ("Tags"). It never forces: `git branch -D` and `git worktree remove --force` are not used, so a branch with commits outside its merged pull request, or a worktree with uncommitted or untracked files, is left in place and reported as a blocker, never discarded. A stale branch or worktree makes it unclear what is still in progress and invites new work on an old base.

### Tags

- **A pushed tag is never moved or deleted**: a version has to name the same files wherever it was installed.

## Buktatók

- **A `main` nevű alapbranch feltételezése:** az alapbranch a pull request vagy a feladat megnevezte branch, ennek híján a repository alapértelmezett branche; a nevét nem találod ki ("The base branch").
- **Egyetlen elbukott `git fetch`:** nem bizonyítja, hogy a GitHub nem érhető el, és nem ad engedélyt arra, hogy a helyi vagy gyorsítótárazott alapbranchről indulj; a hibát diagnosztizálod, és újrapróbálod ("Start from the current base branch").
- **Draft ott, ahol a CI drafton is fut:** ha a CI a draftot nem hagyja ki, a draft CI-időt nem spórol, csak a merge-et tartja vissza, és egy ready előtt véget érő futás után a munka nem kerül be. Ezért ott a PR ready-ként nyílik, és draft csak addig, amíg a munka még nem mergelhető ("Branches and pull requests").
- **Skip-jelölő a végső fejen:** az utolsó commit, amelyet egy nyitott pull requestre küldesz, nem hordoz GitHub Actions skip-jelölőt, mert a köztes munkára kért kihagyás nem terjed ki a végső ellenőrzésre ("Checks").
- **A test that is red only in CI:** its result depends on something the machines do not share. Four cases: a name that contained a hash of the checkout path passed or failed with the first character of the hash; a tool chose another output format because `GITHUB_ACTIONS` was set; a test set a file back in time, which moves its birth time on macOS and not on Linux; and a test compared two short durations on a clock on the wall, which also counts the work of other processes. Run the test in another folder, with the variables of the CI, in a Linux container and in several copies side by side to see it fail, then take the dependence out of the test, for example by naming the output format, or by comparing processor time (`process.cpuUsage()`) and the smallest of several rounds ("Checks").
- **A CI job nobody requires:** the ruleset is a setting of the repository, so no file and no test shows that a new job is missing there, and a red job that no required check reads does not stop the merge. Compare the required checks with the jobs after the merge that adds one ("Checks").
- **The title or the description edited right before the merge:** where a required check runs on the event `edited`, the edit starts that check again on the same head. Until it ends, the merge is blocked, although every check was green before, and `gh pr merge` stops with "the base branch policy prohibits the merge". Edit first, then wait for the checks, then merge ("Merge").
- **An own CodeQL workflow beside GitHub's default setup:** the two exclude each other. While the default setup is on, GitHub refuses the results of the workflow, and every one of its jobs ends red. Switch the default setup off in the settings of the repository before the first run of an own workflow ("Checks").
- **Takarítás erőltetve:** a `git branch -D` és a `git worktree remove --force` nem használható, mert elvinné a pull requesten kívüli commitokat vagy a nem commitolt fájlokat; az ilyen branch vagy worktree marad, és blokkolóként jelented ("Merge").
- **A local branch that differs from the merged head:** this is no proof of unmerged work. Fast-forward first; only a difference that remains is a blocker: commits that were not merged, or a file that stopped the fast-forward ("Merge").
- **Pull request link egy másnak szóló üzenetben:** ha egy üzenet (chat, issue-komment) arra mutat, amit egy pull request hoz létre (skill, dokumentum, szkript), az olvasónak a merge utáni, tartós helye kell: a fájl linkje a base branchen (`https://github.com/<owner>/<repo>/blob/<base>/<path>`). A pull request egyszeri változás, amely a merge után lezárul. Ha még nincs mergelve, előbb merge, vagy az üzenet megmondja, hogy a merge után hol lesz.

## Ellenőrzés

- A helyi alapbranch egyezik a frissen fetch-elt `origin/<base>`-zel, mielőtt a munkabranchet létrehozod.
- Merge előtt a friss `git fetch origin` után a `git merge-base --is-ancestor origin/<base> origin/<branch>` 0-val lép ki, a fejen zöld a CI, és a szükséges review-k elfogadták.
- Takarítás után a `git branch -a` és a `git worktree list` nem nevezi meg a merge-elt branchet és a worktree-jét.
