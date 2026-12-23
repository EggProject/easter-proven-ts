# No Actions minutes

The merge gate of the `pull-requests` skill for the time the GitHub account has no Actions minutes.

- **When the GitHub account has no Actions minutes, the local run is the merge gate.** The account has none when a CI run's jobs report "not started because recent account payments have failed or your spending limit needs to be increased" (measured in one repository's pull request run), or when the owner says so. Then:
  1. Right before the merge, on the final head (which GitHub reports `MERGEABLE` against the current base branch), a runner, never the orchestrator, runs locally, on the developer's Mac, every CI job the pull request's files would start, with the exact commands of the CI workflow and the project's agent instructions; the run counts only by the harness's own record of it.
  2. Jobs and steps that run only on Linux (a Linux container, a Linux-only step) are skipped, and the run's report names each skipped job. A test that runs a tool in Docker, because the tool does not come from a programming-language package manager, is not such a job: it runs, and Docker is started for it.
  3. The tests run with `CI=true` set, so no test skips silently for a missing tool.
  4. The pull request keeps its path: draft, review, ready (GitHub refuses to merge a draft). The CI run that marking it ready starts, which never starts its jobs, is red and does not block.
  5. Once the minutes are back (a run starts its jobs normally), green CI on the head is the merge gate, as "Merge" in [SKILL.md](../SKILL.md) sets.

  (the owner, in English: "I cannot give CI time, you used up all the free minutes! From now on it is your responsibility to run the CI tests locally before a pull request merges"; "a new rule: when there are no minutes, this is how to proceed"; "what is Linux we skip then, we do not start Docker now").
