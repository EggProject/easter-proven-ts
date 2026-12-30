# The program that looks for the evidence

The rules stand in "Evidence in the texts" of [SKILL.md](../SKILL.md). This page says how a commit and a pull request come through the check, and what the check does not ask.

```mermaid
flowchart TD
    A["A bug, a feature or a decision"] --> B["Search the web, before the first edit"]
    B --> C["The change, and its commit with the line Research"]
    C --> D{"Does the hook refuse the commit?"}
    D -->|yes| E["Add the source, or the words of the search that found nothing"]
    E --> C
    D -->|no| F{"Was a defect found that does not go into this pull request?"}
    F -->|yes| G["Its issue: the proof, and why the repair does not go in here"]
    F -->|no| H
    G --> H["The sections Sources and Defects moved to an issue in the description"]
    H --> I{"Is the check title green once the pull request is ready?"}
    I -->|"no, something is missing"| J["Edit the description, or the issue and then start the run again"]
    J --> I
    I -->|yes| K(["The agent that merges judges the sources and the reasons"])
```

- **Where the repository has `scripts/evidence-check.mjs`, a program looks for these texts:** the hook `commit-msg` for the line `Research`, and the check `title` for both sections, on a pull request that is ready for review. It finds what is missing, and the agent that merges judges what is written. Try it on the description before you send it, from the root of the repository:

  ```bash
  node scripts/evidence-check.mjs sources refs/remotes/origin/<base> HEAD <file>
  node scripts/evidence-check.mjs moved-defects <n> <file>
  ```

- **What the program cannot see:** Git does not tell the hook that a commit replaces the last one, so an amend is judged by the files staged for it, and `git commit --amend` can take the line out of a message without a complaint. `git commit --no-verify` and a rebase run no such hook, also not with `git rebase --continue`; `reword` in a rebase runs it, but without staged files, so it asks for nothing; a cherry-pick and `git revert` run it only after a conflict, with `--continue`. `git commit --fixup` writes a message without the line, so the hook refuses it for the code of the plugin: add the line with a second `-m`. Keep or add the line there yourself; the check `title` asks the description for the whole pull request in any case. In an issue, the program takes the reason from whoever wrote it: the agent that merges judges it, and the text of an outsider is no reason. It does not ask either whether the issue is still open: an issue that was closed because its defect is repaired must not make an older pull request red. The agent that merges does.
- **The form is exact, on purpose:** the names, headings and numbers stand as the templates give them, without emphasis, and a refusal prints the form. A program that guesses more forms refuses a complete text or accepts an incomplete one at every form that it does not know. So do not teach it another form: write the text as the template says. It does not know what a code block is either, so do not quote one of these headings, or a sign that opens a comment and never closes it, at the beginning of a line in a code block.
- **What the program does not ask:** a merge commit needs no source, because the commits that it brings in have their own messages. The commits of a pull request are not read again in the CI, so a branch that is older than this check goes on without a rewritten history: only its description gets the two sections, and its next commit in the plugin the line `Research`. A pull request of Dependabot needs no word about moved defects; it needs the sources only when somebody adds code of the plugin to it.
