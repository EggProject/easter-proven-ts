# The review in parts

The first review of a change of the plugin with more than 100 lines of code. One run reads only a sample of a big change, so the defects that it leaves come out one round after the other. Here several runs read all of the code while it does not change, and the repair starts only when all their findings stand in one list.

```mermaid
flowchart TD
    A["1. The wrong programs that Checks asks for; when the changed rule reads a type, also every kind of type in every use"] --> B["2. Commit, and divide the files of the change into parts that belong together"]
    B --> C["3. One code-review for each part, and one on the whole change, all on this commit, without a repair"]
    C --> D{"Have all of them ended?"}
    D -->|"no, or one did not read all its files"| W["Wait for it, or start it again for the rest of its files"]
    W --> D
    D -->|yes| T["/security-review, when the change touches a sensitive part and it has not run yet"]
    T --> E["4. Run every finding as a program on the change and on the base branch"]
    E --> F["5. One list of the true findings, by cause"]
    F --> L{"Is there a finding to repair?"}
    L -->|no| Z
    L -->|yes| G["6. One repair for each cause, in every place, with tests that fail without it"]
    G --> N{"Did code change?"}
    N -->|no| Z
    N -->|yes| H["7. What Checks asks for before a review, once more, then the closing run: one fresh code-review on the whole change"]
    H --> I{"What did it find?"}
    I -->|"nothing that has to be repaired"| Z(["Review rounds in SKILL.md"])
    I -->|"a finding that has to be repaired"| J["No single repair: read the findings of both rounds together, search the web, and name the cause that they share"]
    J --> K["Repair it in every place, and commit with the line Common cause"]
    K --> Y(["The next run, as The author's own review in SKILL.md says"])
```

## The steps

1. **Generated programs come before the review,** as "Checks" in SKILL.md asks: a program finds in minutes what a reviewer finds one form at a time. What they find is repaired, or gets its issue where the steps for wrong programs in the skill `prover` allow it, before step 2.
2. **Divide the files, not the points of view.** `git diff --stat refs/remotes/origin/<base>...HEAD` lists them. Files that call each other or keep the same rule stand in one part, a test stands with the code that it tests, and every file stands in exactly one part. In our trial a part had 12 or 13 files and about 2400 changed lines; that another size is better or worse is unverified. A change that fits into one part has one run, which is then also the run on the whole change.
3. **Start one run for each part and one on the whole change.** The run on the whole change looks for the defects between the parts. No file changes until the last run has ended, so all of them read the same commit. The command for a part, on one line, with the lines of `REVIEW.md` after it:

   ```text
   /code-review medium --max-findings all --include-nits --include-pre-existing refs/remotes/origin/<base>...HEAD
   Review only this part of the change, but all of it: the files <files>.
   Read each of these files from the first to the last line, and the code they call.
   For every function, list the forms of TypeScript that can reach it, and look at each form that no branch handles.
   Report every defect found with the rule that is broken, and do not stop at the first ones.
   ```

   For the run on the whole change, the second line is `Look above all for defects between these parts: <the files of each part>.` The closing run of step 7 has no second line. In both, the third line begins with `Read each changed file`. A run that did not read all its files is started again for the rest. When the change touches a sensitive part, `security-review` runs after the last of these runs and before step 4, as "The author's own review" in SKILL.md says, and its findings go into the same list.
4. **Every finding is run before it is repaired.** Write it as a program, compile it with `tsc`, and check it with the plugin of the change and with that of the base branch, as the steps for wrong programs in the skill `prover` say. More runs find more defects, and they also give more false ones. What is no matter of a program, such as a slow function or a false sentence, is measured or read. A finding that is not true is declined with its reason.
5. **One list, by cause.** The findings of all runs go together: the same cause in several files is one entry, with all its places and programs.
6. **One repair for each cause, in all its places at once.** Before the repair, search the code for more places, and write the programs for the whole kind of defect, not only for the example. The repair comes at the place where the wrong decision is made. Each commit has the line `Common cause:` with the cause that it repairs. When no code changed, no closing run follows.
7. **One closing run,** after what "Checks" in SKILL.md asks for before every review, on the whole change, also when it is the third run or a later one, by a run that repaired nothing. A finding that has to be repaired shows here that a cause was missed or not removed, so another round of the same kind does not help: the flowchart says what follows, and the commit has the line `Common cause:` again.

The runs of step 3 count together as one run and lead to one round of repairs; the closing run is the next one. A change that already had runs, but none in parts, for example because it grew above 100 lines, gets the review in parts in place of its next run on the whole change.

## Why no `--fix`

The number of rounds falls because more defects are known at once, not because the reviewer writes the repair. Several runs with `--fix` would write the same files, and each would repair its own example in place of the cause. In our trial on one commit, one run with `--fix` on the whole change repaired 16 of its 20 findings, and none of the 50 wrong behaviours that later rounds found; two runs in parts, without a repair, gave 75 findings, with the cause of 32 of the 50 by our own comparison. 54 of the 56 findings that were written as programs were real.

A reviewer that repairs works elsewhere: [Orbi, December 2026](https://orbi.build/blog/claude-code-team-code-review/) reports that 93 percent of 1963 pull requests needed one round, and also that nobody looks at such a repair. [Stark, December 2026](https://dev.to/stark97/our-agents-fixed-the-bugs-the-fixes-brought-40-new-findings-2ael) found that at least 6 of the 16 findings of the later readings came from the repairs.

## Where this comes from

| Step | Sources |
| --- | --- |
| 1 | [Morgan Stanley, December 2026](https://github.com/morganstanley/hobbes/pull/825): 2000 generated programs run on every change of a compiler. [FeatureFuzz, January 2026](https://arxiv.org/html/2601.12360v2): 113 defects in GCC and LLVM through combined features. [RICE, October 2026](https://dl.acm.org/doi/10.1145/3832277): 37 crashes of the Rust compiler |
| 2 and 3 | [Qwen Code, July 2026](https://github.com/QwenLM/qwen-code/pull/6612): one owner for each part found only 2 of 9 known defects, as many as the review before; together with runs that had a list of questions for the whole file it was 5 to 7. So the command of step 3 asks for the forms of each function. [PyTorch, November 2026](https://github.com/pytorch/pytorch/pull/202952): one run found 48 percent of the known defects, four side by side 77 percent. [Coval, September 2026](https://www.coval.ai/blog/how-we-built-our-code-reviewer/): 47 percent with one run, 81 percent with four |
| 4 | [Anthropic, October 2026](https://claude.dev/blog/solving-code-review-at-anthropic/) and PyTorch: findings are verified before anybody gets them. [Javad Zareei, December 2026](https://dev.to/javadzareei/37-pull-requests-with-green-tests-what-a-second-claude-session-still-found-3237): only what the reviewer saw in a run is open. [Song, March 2026](https://arxiv.org/abs/2603.16244): repeated reviews also give 62 percent more false alarms |
| 5 and 6 | Anthropic: the reviewer names the kind of defect, and the author repairs every place at once. [Shimoda, November 2026](https://www.shuto-engineer.com/articles/review-fix-loop-limits/) and Stark: a repair of the shown example leaves the other forms wrong |
| 7 | Shimoda: one thorough reading and one check after the repair, then the work is planned again. [PyTorch, October 2026](https://github.com/pytorch/test-infra/issues/9243): later reviews read the difference, and one whole review stays before the merge |

Against it: [Minh Dang Le, December 2026](https://dev.to/0xnairb/i-stopped-trusting-my-coding-agents-done-and-deleted-3-months-of-eval-code-after-measuring-why-5efg) found less with a review split by files, 41 of 48 defects, and [prata0x, October 2026](https://prata0x.com/ai-ops/splitting-code-review-across-subagents/) lost defects between files when a reviewer did not open the other file. So a part has files that belong together, its run also reads the code they call, and one run reads the whole change. How many rounds remain with all steps together is unverified.
