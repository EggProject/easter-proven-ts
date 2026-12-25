---
name: wiki
description: >-
  Writes and maintains the GitHub wiki of the project: when a page has to be written or changed, where the pages are,
  how their text is written, how the two mandatory independent reviews run, and how the wiki is published. The wiki is
  the mandatory place for knowledge about the code.
  Loaded when a change touches the behaviour, an error code, an error message, a setting or a known limit, when
  something about the inner working of the code has to be described or looked up, when a file of `docs/wiki/` is written
  or changed, or when the wiki is the subject ("write the wiki", "update the wiki", "new wiki page", "review the wiki
  page", "the wiki is wrong", „írd meg a wikit”, „frissítsd a wikit”, „új wikioldal”, „nézd át a wikioldalt”, „hibás a
  wiki”).
---
# Writing the wiki

## When to use

- You change the code, or want to know how it works: open the page about the part from the table of the Home page, and read it before the work.
- After a change the code does something else than a wiki page states: a new or removed error code, another error message, another setting, an intended limit that was added or lifted. A defect that was discovered goes into an issue, not onto a page (ground rule 7).
- The inner working of the code changes where a page describes it, or a fact about it comes to light that the next agent who changes the code needs.
- A new page is needed, or a page is wrong, incomplete or cannot be understood.
- A pull request that touches the wiki has to be reviewed ([references/review.md](references/review.md)).

No page has to be written when the change is not visible from outside and no page describes what it touches (a renaming, an inner restructuring, a test).

## Ground rules

1. **Using the wiki is mandatory, and the knowledge about the code is here:** how the code works, why it works that way, and what breaks when it changes. Whoever changes the code first reads the page about the part, and writes there what they learn.
2. **The reader is an AI agent** that writes or repairs the checked code, or works on the code of the tool itself. It arrives with an error code or a concrete question and reads a single page. So every page can be understood on its own, and a human can read it too.
3. **There is one source: the folder `docs/wiki/` of the repository.** The GitHub wiki is its published image. Nobody edits the wiki by hand: the next publication overwrites it.
4. **There is no copy.** What another file of the repository already describes, the page links to. When an existing section becomes a page, a link takes the place of the section in the same commit.
5. **It changes together with the code.** Whoever changes the behaviour rewrites the page in the same pull request. The page describes what is true today; it names an intended limit as a limit of today, without a promise. A defect is no limit (ground rule 7).
6. **Every change is published only after two independent reviews,** without exception (see Procedure).
7. **The wiki does not collect defects.** A wrong program that passes, correct code that is reported as wrong or that throws when it runs, a crash: each goes into an issue with its proof, at once, before the pull request that found it is merged, and with the reason why that pull request does not repair it, in the form that the skill `pull-requests` gives ("Evidence in the texts"). Correct code that the tool leaves undecided (`CP200`) is a limit of today and no defect, unless its row in `docs/coverage` has the status BUG. Defects with the same cause share one issue, and an open issue that fits takes the new one. A page gets no list and no table of defects, because nobody takes work from it: it has no status and no order. A row that already stands in one is deleted only when an issue has the defect, because otherwise the defect is lost. Where a reader would write wrong code without knowing of a defect, the page has one sentence at that place, with the link to the open issue; the pull request that repairs the defect deletes the sentence.

## Procedure

```mermaid
flowchart TD
    O["Read the page about the part before the work"] --> A
    A["The behaviour or a page changes"] --> B["Read the code, the tests and a real run"]
    B --> C["Write the page in the folder docs/wiki"]
    C --> D["Check by machine: text, links, diagrams, formatting"]
    D --> E{"Does it report an error?"}
    E -->|yes| C
    E -->|no| F["Commit and pull request"]
    F --> R{"Does a change outside docs/wiki still need its review?"}
    R -->|no| G
    R -->|yes| S["Review of everything outside docs/wiki, repaired until it is accepted"]
    S --> G["Two independent reviewers on the same commit: truth and text"]
    G --> H{"Did both accept?"}
    H -->|no| N{"Is this at least the third round, with the same class of defect again?"}
    N -->|no| I["Repair with evidence, new commit"]
    N -->|yes| P["Find the common cause and solve it in all places at once, new commit"]
    I --> D
    P --> D
    H -->|yes| J["Both verdicts with the hash of the commit in the pull request"]
    J --> K{"Did anything change since the verdict, other than by a merge of the base branch without a conflict?"}
    K -->|yes| D
    K -->|no| L["Merge"]
    L --> M(["The workflow publishes the wiki"])
```

1. **Source.** Read the code and the tests about which the page states something. A description (README, comment, old page) is no evidence: it may be out of date.
2. **Example.** The example is a word for word excerpt from a test or an example project, and the page links to it, because the CI checks that on every run. When there is no suitable one, a test is made of it first: a wrong version with the complete expected message, and a correct one that passes without an error. The error message on the page is an excerpt of the text expected in the test, which a real run printed.
3. **Writing** follows "The structure of a page" and "The rules of the text". The name of the page is the name of the file, with a hyphen in place of a space. A new page also goes into the sidebar (`_Sidebar.md`).
4. **Links.** A complete URL points to another page and to a file of the repository (`https://github.com/<owner>/<repo>/wiki/<Page>`, `https://github.com/<owner>/<repo>/blob/<base branch>/<file>`), because this is the form GitHub documents, and it also works when the page is read in the repository.
5. **Check by machine:** see Checks.
6. **Two reviews.** They start only after the review of everything outside `docs/wiki/`, where one is needed, has accepted it, because a page about code that is then rejected has to be reviewed again; a pull request that changes only the wiki has them at once. Two fresh agents start, who wrote nothing of the page and do not see each other's verdict. One examines the truth, the other the text, with the assignment in [references/review.md](references/review.md). It says what an error is; a remark about the style rejects nothing.
7. **The verdicts** go into the pull request before the merge, with the complete hash of the commit. A verdict is only about that commit: when anything changes in the pull request afterwards, also outside the folder `docs/wiki/`, both reviews are needed again, with fresh reviewers, because a change of the code can make a page false. A merge of the base branch without a conflict is no such change. The other way round, a change of the wiki alone does not touch the accepted review of the code: only the two reviews of the wiki run again. The skill `pull-requests` has the commands that prove it.
8. **Publication.** After the merge, the workflow that publishes the wiki replaces the whole content of the wiki with the content of the folder.

## The structure of a page

- The first sentence says which question the page answers.
- The section of an error code has this order: the exact code and its meaning, when it appears, the smallest wrong code, the real message, the smallest correct code, what must not be done to silence it (weakening the type, exclusion, a cast), the link to the source. Where the cause and the repair are one line each, one row of a table with the links to the two tests is enough.
- A page about the tool's own code names the file and the function, the reason, and the test that fails when the described behaviour breaks.
- Every page links to the file that implements or tests what it describes.
- The top of the home page, the sidebar and the footer say in one line that the reader is an AI agent that writes or repairs the checked code, or works on the code of the tool. The home page says for every page when to open it.
- The end of a way to repair always allows stopping: when there is no repair, the build stays red, and the agent reports what it tried.
- Where there is a flow, a decision or an order, there is a Mermaid diagram too.

## The rules of the text

The wiki is in English. The rules forbid the known marks of machine-made filler text ([Wikipedia: Signs of AI writing](https://en.wikipedia.org/wiki/Wikipedia:Signs_of_AI_writing), [Kobak and others on the words that became suspiciously frequent](https://arxiv.org/abs/2406.07016), [Google: Voice and tone](https://developers.google.com/style/tone), [Microsoft: Use simple words, concise sentences](https://learn.microsoft.com/en-us/style-guide/word-choice/use-simple-words-concise-sentences)).

| # | Rule | Who checks it |
|---|---|---|
| 1 | Every sentence states a fact, an instruction or a reason. What can be deleted without a loss is left out. | reviewer; the filler words: the script |
| 2 | There is no praise and no inflating word: the text describes what the tool does. | script and reviewer |
| 3 | There is no introduction and no summary that repeats the text next to it. | reviewer |
| 4 | There is no denial whose positive half nobody claimed ("not only X but Y"). | script and reviewer |
| 5 | A list has as many items as there are facts; it is not filled up to three. | reviewer |
| 6 | A number or a name stands where "various", "many" or "experts" would stand. | script and reviewer |
| 7 | Every statement has a source in the code, in a test or in a run. What is not verified does not go onto the page. | reviewer |
| 8 | There is no invented example, output or number. | reviewer |
| 9 | A concept has one name on all pages. | reviewer |
| 10 | There is no em dash and no exclamation mark in the prose. | script |

The list of the forbidden words stands in one place: [scripts/wiki-text-lint.mjs](scripts/wiki-text-lint.mjs). When a reviewer finds a filler word that keeps coming back, the list grows, together with its test ([scripts/test/wiki-text-lint.test.mjs](scripts/test/wiki-text-lint.test.mjs)).

## Pitfalls

- **The first page of the wiki is made by hand.** GitHub creates the git repository of the wiki only after the first page saved in its interface; until then the workflow that publishes stops with an error. Any content will do, the first publication replaces it.
- **A clean script, a bad text:** the script knows only words. An empty sentence is empty without a forbidden word too, so the review of the text is never left out.
- **Replacing a forbidden word by a synonym** is no repair: when the sentence says nothing without the word, the sentence is to be deleted.
- **Output from another version:** the counterexample the solver gives can differ from version to version. The output always comes from a run of the commit the page goes into.
- **A changed behaviour, a new rule or an exception in one place only:** the other places keep the old statement, and the reader stands between two statements. Before the review, search all pages and the other documents of the repository (the README, the lists of what is proven) for every statement the change makes false or limits, also in other words, and for every table and diagram that lists its cases, and change them in the same commit. Then run a program for each instruction of the new text and for each branch of its diagram: a general sentence is easily false for one of the cases it names.
- **A list of conditions that claims to be complete** ("is followed when ...", "all except ...", "otherwise ..."): one form that meets every condition and still behaves differently makes it false, and the condition a repair adds often leaves out the next form, because several functions of the code decide. Name the forms that were run instead, those that work and those that do not, each with its result and a link to its test, and claim nothing about the others. Keep a complete list only when it was compared with every condition in the code, also in the functions that it calls.
- **The page describes the future:** when a planned behaviour gets onto the page, the agent writes code that fails today. The plan stays in the issue.

## Checks

Run the text checker from the folder of the skill, with the wiki folder of the project:

```bash
node scripts/wiki-text-lint.mjs <project>/docs/wiki
node --test scripts/test/     # when the script or the word list changed
npx --yes @mermaid-lint/cli@0.53.1 --no-semantic <project>/docs/wiki/*.md     # the syntax of the diagrams
```

The project's own test checks the links, that no page links the probe of a known defect, the sidebar, that the error codes are complete, and that every code example and message stands in a test (`npm test -- scripts`); `npm run format:check` checks the formatting. The work is done when these are clean and both accepting verdicts stand in the pull request with the hash of the final commit, or of the commit after which only a merge of the base branch without a conflict came in.
