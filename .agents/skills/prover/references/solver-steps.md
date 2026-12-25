# Count the steps of the solver

z3 counts the steps of a query (`rlimit`). The same query and the same z3 give the same number whatever else the computer does, while seconds change with its load. So the steps show whether a change makes the proofs cheaper; time and peak memory are measured beside them.

```bash
node scripts/count-solver-steps.mjs --temporary <folder for temporary files> <base commit> <changed commit>
```

The script counts the queries of every fixture at both commits and prints a comparison in Markdown, which goes into the pull request. It works on copies outside of the checkout, so the checkout stays as it is, and it removes its containers and copies at the end, also after a failure, a signal or a closed output. Only what is committed counts.

- **Count on the final commit.** A probe added after the count can run to the limit and change the sum more than the change itself.
- **Read the new fixtures separately.** Their own queries stand in a row of their own, because they are no cost of the change to the prover.
- **A query counts once,** also when several fixtures ask it. A row of `docs/performance.md` can count it once for each fixture, so compare only numbers of this script.
- **A query in both commits with other steps or another answer** has the same text, so not the query has changed, but the version of z3 or the way the plugin starts it.
- **An error is no zero.** The script gives no number when the status, the diagnostics or the crash of a fixture are not those of its `expect.json`, when z3 answers without steps, or when `runScript` in `packages/plugin/go/smt/solver.go` has changed so that the recording does not fit. In the last case, bring the recording in the script in line with it.
- **A query that reaches the memory limit** (`MemoryLimit` in `packages/plugin/go/settings/settings.go`) counts as unknown with 0 steps, because z3 stops before it can say how many it took. So the sum is too small by the steps of these queries.
- **When the clean-up is not complete,** the script ends with an error and prints the command that repeats it. Remove the copies only after that command succeeded: their path is the name of the containers.
- **Why the plugin records, and no program in place of z3:** the plugin checks the SHA-256 of its z3 and stops with `CP900` (`z3 solver unavailable`).
