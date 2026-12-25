# Contributing

These rules are for everyone who is not a member of the organization EggProject, also with write access. Members and their agents work under [AGENTS.md](AGENTS.md).

```mermaid
flowchart TD
  A["You open an issue with its form"] --> B{"Does the proof hold, and does the maintainer want the change?"}
  B -- no --> C["The issue is not accepted"]
  B -- yes --> D["The maintainer adds the label accepted"]
  D --> E["You open one pull request for it"]
  E --> F["The maintainer lets the CI run on GitHub and reviews"]
  F --> G{"All checks green, and the review passed?"}
  G -- no --> H["You correct the pull request"]
  H --> F
  G -- yes --> I["The maintainer merges"]
```

## Issues

- Anybody may [open an issue](https://github.com/EggProject/easter-proven-ts/issues/new/choose).
- An issue is accepted only with a proof, derived step by step, whoever reports it. The forms say what the proof has to show.
- [docs/coverage.md](docs/coverage.md) leads to the lists of what the plugin does not prove yet and the holes that are already known.
- A security problem is reported like every other bug: see [SECURITY.md](SECURITY.md).

## Pull requests

- Only for an issue with the label `accepted`, and only one open at a time.
- [README.md](README.md#development) has the commands for building and testing, and [AGENTS.md](AGENTS.md#rules) the rules for code and documents.
- A fix comes with a test that fails without it.
- Test what you changed before you push. The whole CI runs only on GitHub Actions: never for a draft, and for a fork it can wait until the maintainer lets it run.
- The template of the pull request has two sections that a check reads: the sources of a change of the plugin, and the reason for each defect that you found and moved to an issue.
- The title has the form of the header in the [commit template](.agents/templates/git/commit.md), for example `fix(prover): keep -0 out of a length (#123)` with the number of the issue.
- AI is allowed under the [AI policy](AI_POLICY.md).

The maintainer decides what is accepted and merged. The licence is [MIT](LICENSE), and what you contribute is published under it.
