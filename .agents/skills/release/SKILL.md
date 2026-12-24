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
    B --> C{"How did release end on the newest commit of main?"}
    C -->|not finished yet| C
    C -->|green| D{"Version pull request open?"}
    C -->|failed| P{"Is the cause in the repository?"}
    P -->|yes| F
    P -->|"no, a permission or a setting"| Q["Repair the cause, start the workflow again"]
    Q --> C
    D -->|no| Z(["Done: nothing to release"])
    D -->|yes| W["Wait until the checks of this head have ended, and have this head reviewed"]
    W -->|"main moves meanwhile"| C
    W --> E{"Checks green, and version and entries accepted by the review of this head?"}
    E -->|no| R{"Is the cause in the repository? A refused review always is"}
    R -->|yes| F["Repair through a pull request of its own"]
    R -->|"no, a lost runner or an outage"| S["When the cause is gone, start the failed check again on the same head"]
    S --> W
    F --> A
    E -->|yes| N{"Does the head contain the newest commit of main?"}
    N -->|"no, main has moved"| C
    N -->|"no, although main has not moved"| F
    N -->|yes| G["Squash the version pull request"]
    G --> H{"How did release end on the newest commit of main?"}
    H -->|"not finished yet"| H
    H -->|failed| I{"Is the cause in the repository?"}
    I -->|yes| L["Merge only a repair of that run"]
    I -->|"no, a permission or a setting"| M["Repair the cause, start the workflow again"]
    L --> H
    M --> H
    H -->|green| J["Check the release and its tag"]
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

3. **Wait for the workflow `release`.** The run is `completed` and `success`, and its `headSha` is the newest commit of `main`. When it has failed, repair a cause in the repository through a pull request of its own, and for any other cause follow step 7; then wait here again. Every green run writes the branch of an open version pull request again from the newest `main`, also after a commit that is in no changelog (`always-update` in `release-please-config.json`, see the [documentation of release-please](https://github.com/googleapis/release-please/blob/main/docs/manifest-releaser.md)). Its checks start again on the new head, so review the head that the last run wrote.

   ```bash
   gh run list --workflow release.yml --branch main --limit 1 --json headSha,status,conclusion
   ```

4. **Review the version pull request,** `chore(main): release <version>`. Wait until all checks of the head have ended, then review it; when `main` moves meanwhile, go back to step 3, because the new head cancels the running checks. The version is the same in every changed file, every changelog entry is true for the code on `main`, and all checks are green. A check that is red for a cause outside the repository, for example a lost runner or an outage, is started again on the same head with `gh run rerun <run> --failed` as soon as the cause is gone, and then the wait begins again. When anything else does not hold, repair the cause through a pull request of its own, from step 1. The title, description and labels of the version pull request stay as they are, because release-please reads them in the next run. The branch of the version pull request and `CHANGELOG.md` are not edited, because the next run writes them again.
5. **Squash it** as in step 2, with its own title and an empty body. Right before that, check that the head contains the newest commit of `main`, because GitHub refuses the merge without it. When it does not, `main` has moved: go back to step 3, and review the new head in step 4, because release-please has written it again and the earlier review does not count. Do not bring `main` into the branch yourself: a new file that states the version would come in with the old version, and `tests/release.test.mjs` would fail. When the run of step 3 has ended green and the head still lacks that commit, `always-update` does not work: repair the cause through a pull request of its own.
6. **Merge nothing else until the workflow `release` has ended green on the newest commit of `main`,** except a repair of a failed run: the newest commit is the squash of step 5, or that repair. The green run makes the tag and the GitHub release.
7. **Start a failed run again** when its cause was not in the repository, for example a permission or a setting: no merge repairs that, so no new run starts by itself. Repair the cause first.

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
- **A remark in this skill about what has or has not been tried yet:** it goes stale without a sign, and a later reader takes it for the present state. What was not checked stands in the pull request.

## Checks

- The release `v<version>` exists, its tag names the squash of the version pull request, and the label of that pull request is `autorelease: tagged`.
- `node --test tests/release.test.mjs` passes when a place that states the version was added.
