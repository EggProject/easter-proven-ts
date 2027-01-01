# Upgrade z3

A new release of z3 can change every answer: a proof can become unknown, a counterexample can get other numbers, and a query that was too hard can become easy.

```mermaid
flowchart TD
    A["New version, wheels and digests in binaries.json"] --> B["The old version replaced in every other place"]
    B --> C["npm run solvers:build"]
    C --> D["npm test, once"]
    D --> E{"Is a changed result left?"}
    E -->|yes| F["Find the cause of each one"]
    F --> G["Repair the prover, or correct the expectation when both answers are right"]
    G --> N["Run by name the tests whose result changed, and those of the repaired function"]
    N --> E
    E -->|no| H["Try the recorded limits of the old version again"]
    H --> I(["Done"])
```

1. **The pins** are in `packages/plugin/go/solvers/binaries.json`: the version, and for each platform the address and the SHA-256 of the wheel and the SHA-256 of every file taken from it. PyPI publishes the digest of a wheel (`https://pypi.org/pypi/z3-solver/<version>/json`); the digest of a file is taken from a wheel whose own digest agreed.
2. **The other places:** `git grep -n -F "<old version>"` finds the names of workflow steps, the descriptions in `packages/z3-*/package.json`, the README and the comments.
3. **Build and test:** `npm run solvers:build` checks every digest, then `npm test`. This is the one run of the whole selection that "Checks" of the skill `pull-requests` asks for. After a repair, run by name only the tests whose result changed and those of the repaired function.
4. **Every changed result is explained before an expectation is changed:**

   | What changed | What it was | What repaired it |
   | --- | --- | --- |
   | `CP100` became `CP200`, z3 says `incomplete` | a new theory solver could not decide a string length beside floating-point terms | another tactic for these queries (`StringTactic` in `packages/plugin/go/settings/settings.go`) |
   | `CP100` became `CP200`, the resource limit is exhausted | the same disproof needs more steps | the limit of its kind in the same file (`DirectProofLimit`, `InvariantLimit`, `SpacerLimit`, `UnrolledLimit`) raised to a measured value, so that the check for brittle proofs in `tests/fixtures.test.mjs` is green, with a row in `docs/performance.md` |
   | the counterexample holds a value the program can never have, such as a length of -0 | a fact was missing in the prover, also with the old version | the fact, with a test of its own |
   | the same disproof with other numbers | z3 found another counterexample | the expected text of the test |

5. **Try the recorded limits again.** A sentence such as "z3 cannot decide this" is true for the version it was measured with. `seq.map` over floating-point numbers was unknown in one version and proven in the next, while a sequence in the query still made a small proof many times more expensive. Run the old query with the new binary before a design rests on it, and correct the sentence.
