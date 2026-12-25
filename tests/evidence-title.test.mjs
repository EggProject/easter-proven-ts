// Tests of the step of title.yml that runs scripts/evidence-check.mjs, as on GitHub.
import { FOUND, NOT_CHECKED } from "./home-folder-repository.mjs";
import { MOST_ISSUES, REPOSITORY_ADDRESS, SUCCESS } from "#scripts/settings.mjs";
import { SOURCES, STEP, runTitle } from "./evidence-title.mjs";
import { expression, readWorkflow } from "./home-folder-workflows.mjs";
import assert from "node:assert/strict";
import { test } from "node:test";

const NO_DEFECTS = "## Defects moved to an issue\n- None";
const MOVED = "## Defects moved to an issue\n- #12: it needs the new solver of #13";
const ISSUE_REASON = "## Miért külön issue\n- #17: it needs the new solver of #13";

/**
 * The description, the text of the issue, its comments and the status.
 * @type {Readonly<Record<string, readonly [string, string, readonly string[], number]>>}
 */
const MOVED_DEFECTS = {
  "a copied reason": [
    `## Defects moved to an issue\n- #12: <what prevents the repair in this pull request>`,
    ISSUE_REASON,
    [],
    FOUND,
  ],
  "a different issue in the link": [
    `## Defects moved to an issue\n- [#12](https://github.com/other/project/issues/12): it needs the solver`,
    ISSUE_REASON,
    [],
    FOUND,
  ],
  "a line without a colon": ["## Defects moved to an issue\n- #12 #13", ISSUE_REASON, [], FOUND],
  "a line without the number of its issue": [
    `${MOVED}\n- ${REPOSITORY_ADDRESS}/issues/16: it needs the solver`,
    ISSUE_REASON,
    [],
    FOUND,
  ],
  "a link to the issue": [
    `## Defects moved to an issue\n- [#12](${REPOSITORY_ADDRESS}/issues/12): it needs the solver`,
    ISSUE_REASON,
    [],
    SUCCESS,
  ],
  "a list below the reason": [
    `${MOVED}:\n  - the solver has no such theory`,
    ISSUE_REASON,
    [],
    SUCCESS,
  ],
  "an address beside none": [
    `## Defects moved to an issue\n- None\n\nMoved to ${REPOSITORY_ADDRESS}/issues/12`,
    ISSUE_REASON,
    [],
    FOUND,
  ],
  "an item below none": [
    `## Defects moved to an issue\n- None\n  - #12: later`,
    ISSUE_REASON,
    [],
    FOUND,
  ],
  "an open code block in an earlier comment": [
    MOVED,
    "text",
    ["```\ntext", ISSUE_REASON, "```\ntext\n```"],
    SUCCESS,
  ],
  "an open section in an earlier comment": [
    MOVED,
    "text",
    ["## Miért külön issue", "- #17: it needs the solver"],
    FOUND,
  ],
  "another item with a numbered mark": [`${MOVED}\n1. #13`, ISSUE_REASON, [], FOUND],
  "another item with a plus": [`${MOVED}\n+ #13`, ISSUE_REASON, [], FOUND],
  "another item with a space before it": [`${MOVED}\n - #13`, ISSUE_REASON, [], FOUND],
  "both reasons": [MOVED, ISSUE_REASON, [], SUCCESS],
  "both reasons, with a link in the issue": [
    MOVED,
    `## Miért külön issue\n- [#17](${REPOSITORY_ADDRESS}/pull/17): it needs the solver`,
    [],
    SUCCESS,
  ],
  "no reason in the description": ["## Defects moved to an issue\n- #12", ISSUE_REASON, [], FOUND],
  "no reason in the issue": [MOVED, "## Miért külön issue\n- #17:", [], FOUND],
  "no section in the issue": [MOVED, "- #17: it needs the solver", ["text"], FOUND],
  "none beside an issue": [
    "## Defects moved to an issue\nThe defect went to #12.\n\n- None",
    ISSUE_REASON,
    [],
    FOUND,
  ],
  "one line for two issues": [
    "## Defects moved to an issue\n- #12, #13: it needs the solver",
    ISSUE_REASON,
    [],
    FOUND,
  ],
  "the reason for another pull request": [MOVED, ISSUE_REASON.replace("17", "170"), [], FOUND],
  "the reason in a comment": [MOVED, "text", ["text", ISSUE_REASON], SUCCESS],
};

await test("the job title accepts a pull request with its sources and without a moved defect", async () => {
  const { calls, output, status } = await runTitle(`${SOURCES}\n${NO_DEFECTS}`);
  assert.equal(status, SUCCESS, output);
  assert.doesNotMatch(calls, /\/issues\//u);
});

await test("the job title names everything that is missing in one run", async () => {
  const { output, status } = await runTitle("text");
  assert.equal(status, FOUND, output);
  assert.match(output, /does not say what the web search found/u);
  assert.match(output, /does not say which defects were found and moved/u);
});

await test("the job title asks for sources only when the pull request itself changes the plugin", async () => {
  const { output, status } = await runTitle(NO_DEFECTS, { file: "docs/file.md" });
  assert.equal(status, SUCCESS, output);
});

await test("a pull request of Dependabot needs no word about moved defects, but sources for the code of the plugin", async () => {
  const author = "dependabot[bot]";
  const [update, code, stranger] = await Promise.all([
    runTitle("Bumps the npm group", { author, file: "packages/plugin/package.json" }),
    runTitle("Bumps the npm group", { author }),
    runTitle("Bumps the npm group", { file: "packages/plugin/package.json" }),
  ]);
  assert.deepEqual([update.status, code.status, stranger.status], [SUCCESS, FOUND, FOUND]);
});

await test("a moved defect needs its reason in the description and in the issue", async (context) => {
  await Promise.all(
    Object.entries(MOVED_DEFECTS).map(async ([name, [defects, issue, comments, expected]]) => {
      await context.test(name, async () => {
        const result = await runTitle(`${SOURCES}\n${defects}`, { comments, issue });
        assert.equal(result.status, expected, result.output);
      });
    }),
  );
});

await test("an issue that GitHub does not return ends as not checked", async () => {
  const { output, status } = await runTitle(`${SOURCES}\n${MOVED}`, { outage: "issues/12" });
  assert.equal(status, NOT_CHECKED, output);
});

await test("a description with too many issues asks GitHub about none", async () => {
  const issues = [...Array.from({ length: MOST_ISSUES }).keys(), MOST_ISSUES];
  const lines = issues.map((issue) => `- #${issue}: it is large`);
  const description = `${SOURCES}\n## Defects moved to an issue\n${lines.join("\n")}`;
  const { calls, output, status } = await runTitle(description);
  assert.equal(status, NOT_CHECKED, output);
  assert.doesNotMatch(calls, /\/issues\//u);
});

await test("an issue in a list below a reason took no defect", async () => {
  const description = `${SOURCES}\n${MOVED}:\n  - #13: it has the solver`;
  const { calls, output, status } = await runTitle(description, { issue: ISSUE_REASON });
  assert.equal(status, SUCCESS, output);
  assert.doesNotMatch(calls, /issues\/13/u);
});

await test("an issue that GitHub does not return hides nothing else that is missing", async () => {
  const description = `${SOURCES}\n${MOVED}\n- #14: it needs the solver\n- #15`;
  const { output, status } = await runTitle(description, { outage: "issues/12" });
  assert.equal(status, NOT_CHECKED, output);
  assert.match(output, /issues\/12.* failed/u);
  assert.match(output, /the issue #14 does not say/u);
  assert.match(output, /here: - #15$/mu);
});

await test("the job title compares the merge of the pull request with its base branch", async () => {
  const { jobs } = await readWorkflow("title");
  const [checkout, ...steps] = jobs.title.steps;
  const step = steps.find(({ name }) => name === STEP);
  // The merge and its parents.
  const parents = 2;
  assert.equal(checkout.with?.["fetch-depth"], parents);
  assert.deepEqual(step?.env, {
    AUTHOR: expression("github.event.pull_request.user.login"),
    GH_TOKEN: expression("github.token"),
    NUMBER: expression("github.event.pull_request.number"),
  });
  assert.deepEqual(jobs.title.permissions, {
    contents: "read",
    issues: "read",
    "pull-requests": "read",
  });
});
