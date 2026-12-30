---
name: release
description: >-
  Publishes a version of this repository with semantic-release: the title and the body of a squash that decide the version
  and the notes of the release, the run of the workflow release after the merge, and the check of the tag and the GitHub release.
  Loaded when a pull request is squashed into main, when the workflow release has failed or left a tag without its release,
  when the release notes are wrong, when a new file states the version of the packages, or when somebody asks for a release
  ("make a release", "why is there no new version", "what will the release notes say").
---
# Release

## When to use

- Before a squash into `main`: its title and body become the version and the release notes.
- After a squash into `main`: the workflow `release` tags and publishes the version by itself.
- When the workflow `release` has failed, or the latest tag has no release.
- When a new file states the version of the packages.

## Procedure

```mermaid
flowchart TD
    A["Title: the type of the most far-reaching change. The agent that merges compares title and body with the code"] --> B["Squash into main, with the title and the body"]
    B --> C{"How did the workflow release end on the newest commit of main?"}
    C -->|"not finished yet"| C
    C -->|failed| D{"Is the cause in the repository?"}
    D -->|yes| E["Repair it through a pull request of its own"]
    E --> A
    D -->|"no, a permission, a setting or an outage"| F["Repair the cause, start the workflow again"]
    F --> C
    C -->|green| G{"Does a commit since the latest tag change something for a user?"}
    G -->|no| Z(["Done: no new version"])
    G -->|yes| H["Check the tag and the release"]
    H --> K(["Done"])
```

1. **Title.** It names the type of the most far-reaching change of the pull request, because the version follows from it alone. The first row that applies counts:

   | The pull request | Title | Version before 1.0.0 |
   |---|---|---|
   | breaks something users rely on | any type with `!`, and the footer of step 2 | minor |
   | gives users something new | `feat` | minor |
   | repairs, speeds up or takes back something for users | `fix`, `perf`, `revert` | patch |
   | changes nothing for users | `docs`, `build`, `refactor`, `test`, `ci`, `style`, `chore` | none |

   The check `title` refuses a form that semantic-release cannot read. It also refuses a title over 100 characters, a subject that ends with a period, and a subject that begins with a capital letter, also with a code such as `CP200` or a name such as `Z3`: put a word in lower case before it. Whether the type is true, only the agent that merges sees. The rules of the version stand in `.releaserc.json`, those of the check in `scripts/release/title-rules.json`.
2. **Body.** Write the What, Why and How of `.agents/templates/git/commit.md` into a file and give it to the squash; GitHub would leave the body empty. For a breaking change it ends with the footer `BREAKING CHANGE: <what breaks, and what the user has to do>`, whose text goes into the release notes. Nothing else of the body does, except the issues it refers to.

   ```bash
   gh pr merge <number> --squash --match-head-commit <head> --subject "<title>" --body-file <file>
   ```

   Where `gh pr` fails because GraphQL is not available, the REST API does the same:

   ```bash
   gh api -X PUT repos/<owner>/<repo>/pulls/<number>/merge -f merge_method=squash -f sha=<head> -f commit_title="<title>" -F commit_message=@<file>
   ```

3. **Wait for the workflow `release`.** The run is `completed` and `success`, and its `headSha` is the newest commit of `main`. It needs no pull request and writes no commit to `main`. A run that finds a newer commit on `main` than its own releases nothing, and the run of the newer commit releases both. With the tag, semantic-release pushes the Git note `refs/notes/semantic-release-v<version>`: it belongs to semantic-release, starts no workflow, and stays.

   ```bash
   gh run list --workflow release.yml --branch main --limit 1 --json headSha,status,conclusion
   ```

4. **When it has failed,** read its log and repair the cause: in the repository through a pull request of its own, whose merge starts the workflow again; for any other cause, for example a permission or an outage, start it by hand afterwards:

   ```bash
   gh workflow run release.yml --ref main
   ```

   Never make the tag or the release by hand. When the run stopped after it had pushed the tag, the next run first publishes the missing release (`scripts/publish-missing-release.mjs`), with the same notes except for the date in the heading, which is the day of the publication.
5. **Check the result.** The first command prints the newest release, the second one the commit of its tag: the newest commit of `main` when the run began.

   ```bash
   gh release view --repo <owner>/<repo> --json tagName,url
   git ls-remote origin refs/tags/v<version>
   ```

**A new place that states the version** (a package, a lock file of an example, a constant) states the placeholder `0.0.0-development`. No file states the version of a release after 0.2.3, so that a release changes none; its tag and its GitHub release state it. `tests/release.test.mjs` fails on any other version in a package, a lock file, a dependency on one of our packages and `PluginVersion` in `packages/plugin/go/settings/settings.go`. It does not find a constant of another name or in another file: give that one a pattern of its own in `statedVersions` of the test, and a sample.

## Pitfalls

- **Release notes that promise more than the code does:** they are published right after the merge, and nobody reviews them in between. So the agent that merges compares words such as "every" and "all" in the title and the footer with the lists of `docs/coverage.md`. The text of a published release can be corrected with `gh release edit v<version> --notes-file <file>`; its version and its tag cannot.
- **A line of the body that begins with `breaking change:`,** in any letter case, also in the middle of a wrapped sentence: semantic-release reads it as the footer and raises the minor version. `BREAKING-CHANGE:` and `* breaking change:` do the same. Wrap such a sentence differently.
- **The version 1.0.0:** while `.releaserc.json` holds the rule `"breaking": true`, a breaking change raises only the minor version. That rule is taken out for 1.0.0, which is a decision of the owner.
- **A remark in this skill about what has or has not been tried yet:** it goes stale without a sign, and a later reader takes it for the present state. What was not checked stands in the pull request.

## Checks

- The run of `release` on the newest commit of `main` is green, and the latest tag has its release.
- `node --test tests/release.test.mjs` passes when a place that states the version was added; `npm test -- scripts` passes when the workflow, its configuration or its tools changed.
