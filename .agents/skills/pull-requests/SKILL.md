---
name: pull-requests
description: "Rules for branches, commits, pushes, pull requests, merges and tags in a GitHub repository. Use before creating a branch or continuing work on one, committing, pushing, opening a pull request or marking it ready, merging one, cleaning up a merged branch or worktree, or creating, moving or deleting a tag."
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

### The conflict check

```mermaid
flowchart TD
    A{"Does the branch have a pull request?"} -->|yes| B["gh pr view --json mergeable"]
    A -->|no| C["git fetch origin, then git merge-tree --write-tree origin/base HEAD"]
    B -->|UNKNOWN| B
    B -->|MERGEABLE| K(["keep the branch as it is"])
    B -->|CONFLICTING| M["merge origin/base, resolve, run the checks, push"]
    C -->|"exit 0"| K
    C -->|"exit 1"| M
```

A work branch takes the base branch again only when it conflicts with it. A branch without a conflict is continued, pushed and merged as it is, even when the base branch has moved since (the owner, in English: "if CI shows no conflict and the merge is possible, the branch does not need to be updated").

- For a pull request that exists, GitHub decides: `gh pr view <n> --json mergeable --jq .mergeable` reads `MERGEABLE` (no conflict) or `CONFLICTING`. `UNKNOWN` means GitHub is still calculating it: ask again until it reads one of the other two.
- For a branch with no pull request yet, Git decides: after `git fetch origin`, `git merge-tree --write-tree origin/<base> HEAD` exits 0 when the merge is clean and 1 on a conflict.

On a conflict, merge `origin/<base>` into the branch, resolve the conflict, run the checks again ("Checks before a push"), and push.

### Start from the current base branch

- **Work only from the base branch, freshly fetched from GitHub, and update the local base branch first.** That way nothing starts from an old state; no cached or offline fallback stands in for the fetch. Every step is required.
  1. Before new work or branch creation, run `git fetch origin` against the repository on GitHub and require exit code 0.
  2. Fast-forward the local base branch checkout to the freshly fetched `origin/<base>`: `git pull --ff-only origin <base>`, or, while on the base branch, a successful `git fetch origin` followed by `git merge --ff-only origin/<base>`.
  3. Verify that the local base branch equals the freshly fetched `origin/<base>`, and create the work branch from that commit. An existing work branch takes the freshly fetched base branch before implementation continues only when it conflicts with it ("The conflict check").
  4. Preserve uncommitted work: use a separate checkout of the base branch when needed; never stash, reset or discard it. A dirty or divergent base branch that cannot be updated is a blocker, not permission to start from an older commit.
  5. When the fetch fails, diagnose the actual error, retry the connection and, when available, check through the authenticated GitHub CLI; one failed attempt does not establish that GitHub is unavailable. A failed fetch gives no permission to proceed from the local base branch, a cached remote-tracking ref, or a local clone of an older checkout.
  6. If a fresh copy of the base branch still cannot be fetched, stop before branch creation or implementation and report the exact failed command, its error and the unresolved blocker. Do not substitute a cached commit, do not continue offline quietly, and do not claim that the remote or the local base branch is up to date without successful checks.
  7. Before pushing or opening a pull request, fetch again, update the local base branch, and merge `origin/<base>` into the branch only when the branch conflicts with it ("The conflict check").

### Branches and pull requests

- **Every change goes through a branch and a pull request**; nothing is committed to the base branch directly. A unit that changes a script in the workspace's own repository, with its tests, goes through a draft pull request there, as in a project repository, and through CI there once that repository has one.
- **A change to the rules of a project repository reaches its default branch at once and waits for nothing.** The rules are its agent instruction files and its `.agents/`, and the change is a rule, a command, a process step or a fact about a tool or API the repository is built on. It goes in a pull request of its own, typed `docs`, opened and marked ready at once and merged as soon as the checks below allow, never left on a branch beside other work. It waits for no other pull request and no plan step. Every session and every harness reads these files from the default branch, so a rule left on a branch is a rule nobody follows (the owner's decision: a rule change goes back to the default branch immediately and does not wait). Text that describes code a branch adds or changes, such as the layout entry of a new file or a new CI job's description, goes with that code in its pull request, because the rules on the default branch describe the code on the default branch.
- **Open a pull request as a draft, and mark it ready only for its final verification, where the CI skips drafts.** `gh pr create --draft` opens it. Where the CI runs on a draft too (its pull-request jobs carry no `if:` that skips a draft, as the `ci-workflows` skill sets up), a draft saves no CI time: open the pull request ready (`gh pr create` without `--draft`), and as a draft only while the work is not mergeable yet (the owner, in English: "where CI starts on a draft, do not make a draft unless it is needed"). `gh pr ready <n>` (or "Ready for review") starts the full run on the current head. How CI treats a draft, a later push, `workflow_dispatch` and the `paths-ignore` list is set in the `ci-workflows` skill ("CI setup"). A push to the base branch starts no CI run, so a pull request's run is the only one a change gets. Merge only a ready pull request whose head has green CI, except while the account has no Actions minutes ([references/no-actions-minutes.md](references/no-actions-minutes.md)); GitHub refuses to merge a draft. In a private repository on GitHub Free, branch protection, rulesets and required status checks are unavailable (the API answers 403, "Upgrade to GitHub Pro"): draft status is the only gate GitHub enforces, and a label or a job could block nothing. A pull request that changes only the files `paths-ignore` lists starts no CI run; that is not a skip marker, and its report says no run started. Every CI rule in this skill and in the `ci-workflows` skill is binding, and together they keep CI from running where it adds nothing (the owner, in English: "save CI time, so CI does not run on every push to an open pull request"; "it will help so that not so much CI runs"; "following them is mandatory").

### Commit and pull request text

- Write the commit message following the template in the workspace's `.agents/templates/git/commit.md`.
- Write the pull request's title and body following the template in the workspace's `.agents/templates/git/pr.md`.

### Checks before a push

- **Everything is checked locally first; CI only runs it once more on the final head.** When its task is done and before each push, the coder runs every CI job whose inputs the change touches on the local machine, with the commands the project's agent instructions name, and they pass; a changed workflow file gets `actionlint` (`https://github.com/rhysd/actionlint`, a static checker for workflow files) and its changed jobs, run locally where they can be. That run counts only by the harness's own record of it. A pull request is marked ready only when all of these pass. CI is the final run on the final head, not the first test; while the account has no Actions minutes, a runner's local run on the final head is that final run ([references/no-actions-minutes.md](references/no-actions-minutes.md)). A red CI run, other than one whose jobs never started for lack of Actions minutes ([references/no-actions-minutes.md](references/no-actions-minutes.md)), is a finding about the local run: its cause is found and checked locally before the next push (the owner, in English: "we check everything locally, and CI is used only so that everything runs once more before the PR").
- **CI runs on the final head of a pull request.** The last commit sent to an open pull request carries no GitHub Actions skip marker and no skip-checks trailer in its message. A skip explicitly requested for intermediate work does not extend to the final verification, and a restriction on local CLI or model execution is no permission to skip CI. Keep the repository's normal CI enabled on the final head and report its actual results for that commit; while the account has no Actions minutes, a runner's local run on that head is the gate instead ([references/no-actions-minutes.md](references/no-actions-minutes.md)).

### Merge

- Merge a pull request only with the user's permission. The user can give it ahead for a whole session; note it for yourself when given.
- **Merge only a head that has no conflict with the current base branch and has green CI on it.** Right before `gh pr merge <n>`:
  1. Require that GitHub reports no conflict: `gh pr view <n> --json mergeable --jq .mergeable` reads `MERGEABLE` ("The conflict check"). A head without a conflict is not updated with the base branch, even when the base branch has moved since its run.
  2. Require green CI on that head for every CI run its files start, except while the account has no Actions minutes ([references/no-actions-minutes.md](references/no-actions-minutes.md)).

  A pull request whose every file is in the CI workflow's `paths-ignore` list starts no CI run and needs none: step 2 does not bind it. On `CONFLICTING`, merge the current base branch into the branch, resolve the conflict, push, and wait for green CI on the new head (while the account has no Actions minutes, a runner's local run on it, [references/no-actions-minutes.md](references/no-actions-minutes.md)).
- After a pull request merges, check whether a version (release) pull request exists, and merge it too with the user's permission, or with the session permission already given.
- **Pull the base branch after every merge**, a release pull request's included, into the local checkout before starting new work (the owner, in English: "after a PR merge main must always be pulled, so the change is local too, so nothing starts from an old state").
- **Clean up a pull request's branch and worktrees once it has merged**, right after pulling the base branch. First check that it merged (`gh pr view <n> --json state,headRefName` reads `MERGED`) and that its head is in the base branch (`git merge-base --is-ancestor <head> origin/<base>` exits 0). Then delete its branch on GitHub (`git push origin --delete <branch>`; while the repository's `delete_branch_on_merge` setting is off, GitHub keeps it), remove every worktree that has the branch checked out (`git worktree remove <path>`, then `git worktree prune`), delete the local branch (`git branch -d <branch>`), and drop the remote-tracking refs of deleted branches (`git fetch --prune origin`). `git branch -a` and `git worktree list` then name neither the branch nor its worktree. The cleanup touches only that merged pull request's own branch and worktrees, never a tag ("Tags"). It never forces: `git branch -D` and `git worktree remove --force` are not used, so a branch with commits outside the base branch, or a worktree with uncommitted or untracked files, is left in place and reported as a blocker, never discarded. A stale branch or worktree makes it unclear what is still in progress and invites new work on an old base (the owner, in English: "after a PR is merged the remote branch must be deleted and the local one too, the worktree deleted, cleaned up").

### Tags

- **A pushed tag is never moved or deleted**: a version has to name the same files wherever it was installed.

### No Actions minutes

When a CI run's jobs report "not started because recent account payments have failed or your spending limit needs to be increased", or the owner says the account has no Actions minutes, read [references/no-actions-minutes.md](references/no-actions-minutes.md) and follow it.

## Buktatók

- **A `main` nevű alapbranch feltételezése:** az alapbranch a pull request vagy a feladat megnevezte branch, ennek híján a repository alapértelmezett branche; a nevét nem találod ki ("The base branch").
- **Egyetlen elbukott `git fetch`:** nem bizonyítja, hogy a GitHub nem érhető el, és nem ad engedélyt arra, hogy a helyi vagy gyorsítótárazott alapbranchről indulj; a hibát diagnosztizálod, és újrapróbálod ("Start from the current base branch").
- **Draft ott, ahol a CI drafton is fut:** ha a CI a draftot nem hagyja ki, a draft CI-időt nem spórol, csak a merge-et tartja vissza, és egy ready előtt véget érő futás után a munka nem kerül be. Ezért ott a PR ready-ként nyílik, és draft csak addig, amíg a munka még nem mergelhető ("Branches and pull requests").
- **Skip-jelölő a végső fejen:** az utolsó commit, amelyet egy nyitott pull requestre küldesz, nem hordoz GitHub Actions skip-jelölőt, mert a köztes munkára kért kihagyás nem terjed ki a végső ellenőrzésre ("Checks before a push").
- **Ütközés nélküli alapbranch-frissítés:** ha egy ütközésmentes, zöld CI-jű branchbe az elmozdult alapbranchet is bemergeled, új fej, új CI-futás és új review jön, és a merge órákat késik. Ezért az alapbranchet csak ütközésnél húzod be ("The conflict check").
- **Takarítás erőltetve:** a `git branch -D` és a `git worktree remove --force` nem használható, mert elvinné a base-en kívüli commitokat vagy a nem commitolt fájlokat; az ilyen branch vagy worktree marad, és blokkolóként jelented ("Merge").
- **Pull request link egy másnak szóló üzenetben:** ha egy üzenet (chat, issue-komment) arra mutat, amit egy pull request hoz létre (skill, dokumentum, szkript), az olvasónak a merge utáni, tartós helye kell: a fájl linkje a base branchen (`https://github.com/<owner>/<repo>/blob/<base>/<path>`). A pull request egyszeri változás, amely a merge után lezárul. Ha még nincs mergelve, előbb merge (engedéllyel), vagy az üzenet megmondja, hogy a merge után hol lesz.

## Ellenőrzés

- A helyi alapbranch egyezik a frissen fetch-elt `origin/<base>`-zel, mielőtt a munkabranchet létrehozod.
- Merge előtt a `gh pr view <n> --json mergeable --jq .mergeable` értéke `MERGEABLE`, és a fejen zöld a CI (kivéve a csak `paths-ignore` fájlokat érintő PR-t, amely nem indít CI-t).
- Takarítás után a `git branch -a` és a `git worktree list` nem nevezi meg a merge-elt branchet és a worktree-jét.
