---
name: release
description: >-
  Publishes a version of this repository with release-please: the title and the body of a squash that decide the version
  and the changelog, the review and the merge of the version pull request, and the check of the tag and the GitHub release.
  Loaded when a pull request that changes something for a user is merged, when a version pull request
  ("chore(main): release ...") is open or has to be merged, when the workflow release has failed, when a new file states the version of the packages, or when
  somebody asks for a release ("make a release", "merge the version pull request", "what will the changelog say").
---
# Release

## When to use

- Before a squash into `main`: its title and body become the version and the changelog.
- When a version pull request is open.
- When the workflow `release` has failed.
- When a new file states the version of the packages.

## Procedure

```mermaid
flowchart TD
    A["Squash a pull request: title and body checked against the code"] --> B["The workflow release runs on main"]
    B --> C{"release finished on the newest commit of main?"}
    C -->|no| C
    C -->|yes| D{"Version pull request open?"}
    D -->|no| Z(["Done: nothing to release"])
    D -->|yes| E{"Checks green, and version and entries accepted by a review that is still valid or by a new one?"}
    E -->|no| F["Repair through a pull request of its own"]
    F --> A
    E -->|yes| N{"Does the head contain the newest commit of main?"}
    N -->|no| U["Bring the newest main in as pull-requests says, wait for the checks"]
    U --> C
    N -->|yes| G["Squash the version pull request"]
    G --> H{"release green on that commit?"}
    H -->|no| I{"Is the cause in the repository?"}
    I -->|yes| L["Merge only a repair of that run"]
    I -->|"no, a permission or a setting"| M["Repair the cause, start the workflow again"]
    L --> H
    M --> H
    H -->|yes| J["Check the release and its tag"]
    J --> K(["Done: other merges go on"])
```

1. **Title.** `feat` raises the minor version, `fix`, `perf` and `revert` the patch version, and `!` before 1.0.0 only the minor version. The other types release nothing. The check `title` requires the form, because release-please skips a title of another form without an error.
2. **Body.** Write the What, Why and How of `.agents/templates/git/commit.md` into a file and give it to the squash; GitHub would leave the body empty. Every paragraph of the body that begins like a title (`feat: ...`) becomes a changelog entry of its own.

   ```bash
   gh pr merge <number> --squash --match-head-commit <head> --subject "<title>" --body-file <file>
   ```

   Where `gh pr` fails because GraphQL is not available, the REST API does the same:

   ```bash
   gh api -X PUT repos/<owner>/<repo>/pulls/<number>/merge -f merge_method=squash -f sha=<head> -f commit_title="<title>" -F commit_message=@<file>
   ```

3. **Wait for the workflow `release`.** The run is `completed` and `success`, and its `headSha` is the newest commit of `main`. A commit that reaches `main` after the version pull request was last updated and before it is merged is part of the version, but in no changelog.

   ```bash
   gh run list --workflow release.yml --branch main --limit 1 --json headSha,status,conclusion
   ```

4. **Review the version pull request,** `chore(main): release <version>`. The version is the same in every changed file, every changelog entry is true for the code on `main`, and all checks are green. Its title, description and labels stay as they are, because release-please reads them in the next run. Its branch and `CHANGELOG.md` are not edited, because the next run writes them again.
5. **Squash it** as in step 2, with its own title and an empty body. Right before that, check that the head contains the newest commit of `main`, because GitHub refuses the merge without it. When it does not, bring that commit into the branch as the skill `pull-requests` says ("The base branch check"); this is the only change made to the branch. In a conflict, the version numbers are those of the version branch, and everything else is that of `main`. The branch is behind after a merge that changes nothing in the changelog, because release-please then leaves its pull request as it is ([its source](https://github.com/googleapis/release-please/blob/main/src/manifest.ts), `maybeUpdateExistingPullRequest`). After the checks on the new head, go back to step 3, because `main` can have moved in the meantime. After an update without a conflict, step 4 then needs only green checks on the new head: its review stays valid (`pull-requests`, "Merge"). After a resolved conflict, or when release-please has written the branch again, step 4 needs a new review too.
6. **Merge nothing else until the workflow `release` has ended green on that commit,** except a repair of that run. This run makes the tag and the GitHub release.
7. **Start a failed run again** when its cause was not in the repository, for example a permission or a setting: no merge repairs that, so no new run starts by itself. Repair the cause first. This step has not been used in earnest yet.

   ```bash
   gh workflow run release.yml --ref main
   ```

8. **Check the result.** The first command prints the tag, the second one the hash of the squash of step 5.

   ```bash
   gh api repos/<owner>/<repo>/releases/tags/v<version> --jq .tag_name
   git ls-remote origin refs/tags/v<version>
   ```

**A new place that states the version** (a package, a lock file of an example, a constant) goes into `extra-files` of `release-please-config.json` in the same commit. Otherwise the version pull request leaves it on the old version, and `tests/release.test.mjs` fails there.

## Pitfalls

- **A changelog entry that promises more than the code does:** entries come from the commits on `main`, so a correction in the description of a merged pull request changes nothing (`ignore-pull-request-overrides`), and with the release the entry is published. Compare words such as "every" and "all" with the lists of `docs/coverage.md` before the squash (steps 1 and 2), and the finished entries again before the version pull request is merged (step 4).

## Checks

- The release `v<version>` exists, its tag names the squash of the version pull request, and the label of that pull request is `autorelease: tagged`.
- `node --test tests/release.test.mjs` passes when a place that states the version was added.
