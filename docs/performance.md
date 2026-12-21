# Performance log

Every change that makes the plugin's own time or peak memory noticeably worse, or that changes the solver or its budget, has a row here with what was measured before and after it and the reason (AGENTS.md, Rules). Solver time is outside our control, but the solver budget and the version of the solver are our choice, so they are logged too.

Time is the wall-clock time of the command; peak memory is the largest resident set of any process the command ran (`getrusage(RUSAGE_CHILDREN).ru_maxrss`). Each row says where it was measured.

| Date | Change | Measured on | Before | After | Reason |
| --- | --- | --- | --- | --- | --- |
| 2026-12-21 | z3 4.13.4 to 5.5.0, resource limit 50,000,000 to 70,000,000 | `ttsc check` of `tests/fixtures/cp200-unsupported`, Linux x64 development container | z3 4.13.4, limit 50,000,000: 21.8 s, 90,212 KB | z3 5.5.0, limit 70,000,000: 34.7 s, 128,268 KB | The owner's rule requires the newest z3. z3 5.5.0 needs 65,107,966 to disprove `lineTotal`, which z3 4.13.4 disproved with 37,822,767; at the old limit of 50,000,000 its CP200 no longer named the unanalysed value `isBulk(quantity)` it depends on and only said "resource limit (rlimit) exhausted". The extra time is spent by z3 on the queries it cannot decide (the Spacer query of `sumTo` runs to the limit). With z3 5.5.0 at the old limit the same command took 27.5 s and 127,472 KB, so most of the memory growth comes from the new z3 itself. |
| 2026-12-21 | The plugin checks the SHA-256 of its z3 at every run (`solvers.Locate`) | `solvers.Locate` called 10 times in a Go test on the 30,584,408-byte linux-x64 binary, Linux x64 development container | no check | 21.5 ms per run; 475,664 bytes allocated for 10 runs, because the file is hashed as a stream and never held in memory | A fake z3 that answers unsat would prove every contract; the check is what keeps the plugin from running anything but the pinned binary. |
