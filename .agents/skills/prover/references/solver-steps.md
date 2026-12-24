# Count the steps of the solver

z3 counts the steps of a query (`rlimit`). The same query and the same z3 give the same number whatever else the computer does, while seconds change with its load. So the steps show whether a change makes the proofs cheaper; time and peak memory are measured beside them.

A program in place of z3 cannot record the queries: the plugin checks the SHA-256 of its z3 and stops with `CP900` (`z3 solver unavailable`). The source of the plugin records them instead, in a checkout that is never committed.

1. **Two checkouts:** a worktree of the base and a worktree of the change. Each has its own container volume.
2. **Record.** In both, put this at the start of `runScript` in `packages/plugin/go/smt/solver.go`, and `"crypto/sha256"` and `"os"` into its imports:

   ```go
   _ = os.MkdirAll("/workspace/.cache/queries", 0o755)
   _ = os.WriteFile(fmt.Sprintf("/workspace/.cache/queries/%x.smt2", sha256.Sum256([]byte(script))), []byte(script), 0o644)
   ```

   Then check the fixtures. A query is one file, also when several fixtures ask it, so compare only counts made this way: a row of `docs/performance.md` can count it once for each fixture. Fixtures with errors end with a status other than 0, which is expected here.

   ```bash
   npm run container -- sh -c 'rm -rf .cache/queries; for fixture in tests/fixtures/*/; do node node_modules/ttsc/lib/launcher/ttsc.js check --cwd "$fixture"; done'
   ```

3. **Ask every query again** with the z3 of the container, `<platform>` being `linux-arm64` or `linux-x64`. It prints the most expensive queries with their steps and answers, then how many queries stayed `unknown`, then the number of the queries and the sum of the steps.

   ```bash
   npm run container -- sh -c 'for query in .cache/queries/*.smt2; do { cat "$query"; echo "(get-info :rlimit)"; } | packages/z3-<platform>/bin/z3 -in -smt2 | tr "\n" " " | sed -E "s/^([a-z]+) .*:rlimit ([0-9]+).*/\2 \1/"; echo " $query"; done | sort -n -r > .cache/steps; head .cache/steps; grep -c " unknown " .cache/steps; awk "{ total += \$1 } END { printf \"%d %.0f\\n\", NR, total }" .cache/steps'
   ```

4. **Count on the final commit.** A probe added after the count can run to the limit and change the sum more than the change itself. Name the queries of new fixtures separately.
5. **Clean up:** `npm run container:clean` in both checkouts, then undo the edit in both, and only then remove the worktree of the base: `git worktree remove` refuses a worktree that still contains the edit.
