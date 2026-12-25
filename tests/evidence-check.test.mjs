// Tests of scripts/evidence-check.mjs, and of the step of title.yml that runs it, as on GitHub. tests/home-folder-hooks.test.mjs tests the hook.
import {
  ENVIRONMENT,
  FOUND,
  NOT_CHECKED,
  commit,
  git,
  stage,
  withRepository,
} from "./home-folder-repository.mjs";
import { REPOSITORY_ADDRESS, SCRIPTS_PATH, SUCCESS } from "#scripts/settings.mjs";
import { expression, readWorkflow, runWithGitHub } from "./home-folder-workflows.mjs";
import { symlink, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

/**
 * What a command printed, and its exit status.
 * @typedef {import("#scripts/child-process.mjs").CapturedRun} CapturedRun
 */

const SCRIPT = path.join(SCRIPTS_PATH, "evidence-check.mjs");
const STEP =
  "Check the description for its sources and for the reason of each defect that was moved to an issue";
const PLUGIN_FILE = "packages/plugin/go/analyze/file.go";
const LINK = "https://example.invalid/paper";
const SOURCES = `## Sources\n- Searched: growing types\n- Found: a method: ${LINK}`;
const NO_DEFECTS = "## Defects moved to an issue\n- None";
const MOVED = "## Defects moved to an issue\n- #12: it needs the new solver of #13";
const ISSUE_REASON = "## Miért külön issue\n- #17: it needs the new solver of #13";

/**
 * Runs the check.
 * @param {string} directory - The repository.
 * @param {readonly string[]} commandArguments - The arguments before the file.
 * @param {string} text - The text of the file.
 * @returns {Promise<CapturedRun>} What it prints and its exit status.
 */
const check = async (directory, commandArguments, text) => {
  const file = path.join(directory, ".git", "text");
  await writeFile(file, text);
  const options = { directory, environment: ENVIRONMENT };
  const result = await runCaptured(process.execPath, [SCRIPT, ...commandArguments, file], options);
  return result;
};

/**
 * Checks several texts one after the other and expects a status for each.
 * @param {string} directory - The repository.
 * @param {readonly string[]} commandArguments - The arguments before the file.
 * @param {readonly (readonly [string, number])[]} cases - Each text and its status.
 * @returns {Promise<void>} When they are compared.
 */
const expectStatuses = async (directory, commandArguments, cases) => {
  const [next, ...rest] = cases;
  const [text, expected] = next;
  const { output, status } = await check(directory, commandArguments, text);
  assert.equal(status, expected, `${text}\n${output}`);
  if (rest.length > SUCCESS) {
    await expectStatuses(directory, commandArguments, rest);
  }
};

/**
 * Runs the step of the workflow title on a pull request that changes one file.
 * @param {string} description - The description.
 * @param {{ readonly author?: string, readonly comments?: readonly string[], readonly file?: string, readonly issue?: string, readonly outage?: string }} [options] - The author, the changed file, the text of the issue and its comments, and the call that fails.
 * @returns {Promise<CapturedRun & { readonly calls: string }>} What it prints, its exit status, and what it asked GitHub.
 */
const runTitle = async (description, options = {}) => {
  const {
    author = "member",
    comments = [],
    file = PLUGIN_FILE,
    issue = "",
    outage = "no outage",
  } = options;
  /**
   * The results, of which there is one.
   * @type {(CapturedRun & { readonly calls: string })[]}
   */
  const results = [];
  await withRepository(async (directory) => {
    await git(directory, ["switch", "--quiet", "--create", "work"]);
    await commit(directory, "work", { [file]: "changed\n" });
    await git(directory, ["switch", "--quiet", "main"]);
    // A change that only the base branch has is none of the pull request.
    await commit(directory, "other", { "packages/plugin/plugin.cjs": "other\n" });
    await git(directory, ["merge", "--quiet", "--no-ff", "--message", "merge", "work"]);
    await symlink(SCRIPTS_PATH, path.join(directory, "scripts"));
    const variables = {
      AUTHOR: author,
      FAKE_CONVERSATION: JSON.stringify(comments.map((body) => ({ body }))),
      FAKE_DESCRIPTION: description,
      FAKE_ISSUE: issue,
      FAKE_OUTAGE: outage,
      NUMBER: "17",
    };
    results.push(await runWithGitHub("title", STEP, { directory, variables }));
  });
  const [result] = results;
  return result;
};

await test("a commit that changes the code of the plugin needs a source or the words of a search", async () => {
  await withRepository(async (directory) => {
    await stage(directory, { [PLUGIN_FILE]: "changed\n" });
    await expectStatuses(
      directory,
      ["commit"],
      [
        ["fix: repair it", FOUND],
        [`fix: repair it\n\nsee ${LINK}`, FOUND],
        ["fix: repair it\n\nResearch:", FOUND],
        ["fix: repair it\n\nResearch: done", FOUND],
        ["fix: repair it\n\nResearch: nothing found", FOUND],
        ['fix: repair it\n\nResearch: searched "", nothing found', FOUND],
        [`fix: repair it\n\nResearch: ${REPOSITORY_ADDRESS}/issues/30`, FOUND],
        [`fix: repair it\n\nResearch: ${LINK}\nRefs: #30`, SUCCESS],
        [`fix: repair it\n\nResearch: a method: <${LINK}>`, SUCCESS],
        ['fix: repair it\n\nResearch: searched "growing types", nothing found', SUCCESS],
      ],
    );
    const { output } = await check(directory, ["commit"], "fix: repair it");
    assert.ok(output.includes(PLUGIN_FILE), output);
    assert.match(output, /^Research: <the link/mu);
    assert.match(output, /^Research: searched "<the words>", nothing found$/mu);
  });
});

await test("only the code of the plugin asks a commit for its sources", async (context) => {
  /**
   * The status of each changed file.
   * @type {Readonly<Record<string, number>>}
   */
  const cases = {
    "docs/packages/file.go": SUCCESS,
    "package-lock.json": SUCCESS,
    "packages/plugin/README.md": SUCCESS,
    "packages/plugin/go/solvers/binaries.json": FOUND,
    "packages/plugin/package.json": SUCCESS,
    "packages/plugin/package.json.go": FOUND,
    "packages/types/index.d.ts": FOUND,
    "packages/z3-linux-x64/LICENSE.txt": SUCCESS,
    "scripts/file.mjs": SUCCESS,
  };
  await Promise.all(
    Object.entries(cases).map(async ([file, expected]) => {
      await context.test(file, async () => {
        await withRepository(async (directory) => {
          await stage(directory, { [file]: "changed\n" });
          await expectStatuses(directory, ["commit"], [["fix: repair it", expected]]);
        });
      });
    }),
  );
});

await test("a deleted and a moved file of the plugin count as a change", async () => {
  await withRepository(async (directory) => {
    await commit(directory, "add", { [PLUGIN_FILE]: "content\n" });
    await git(directory, ["mv", PLUGIN_FILE, "file.go"]);
    await expectStatuses(directory, ["commit"], [["refactor: move it", FOUND]]);
    await git(directory, ["rm", "--quiet", "--cached", "file.go"]);
    await expectStatuses(directory, ["commit"], [["refactor: delete it", FOUND]]);
  });
});

await test("a description names the sources of a change of the plugin", async () => {
  await withRepository(async (directory) => {
    await commit(directory, "work", { [PLUGIN_FILE]: "changed\n" });
    await expectStatuses(
      directory,
      ["sources", "base", "HEAD"],
      [
        ["", FOUND],
        [`- Searched: types\n- Found: ${LINK}`, FOUND],
        ["## Sources\n- Searched: {{words}}\n- Found: {{claim}}: {{link}}", FOUND],
        [`## Sources\n- Searched:\n- Found: ${LINK}`, FOUND],
        ["## Sources\n- Searched: types\n- Found: a method", FOUND],
        [`## Sources\n- Searched: types\n- Found: ${REPOSITORY_ADDRESS}`, FOUND],
        [`## Sources\n- Searched: types\n## Why\n- Found: ${LINK}`, FOUND],
        [`<!--\n${SOURCES}\n-->`, FOUND],
        [`\`\`\`md\n${SOURCES}\n\`\`\``, FOUND],
        [SOURCES, SUCCESS],
        [SOURCES.replaceAll("\n", "\r\n"), SUCCESS],
        ["## Sources\nSearched: types\nFound: nothing", SUCCESS],
        [`## What\ntext\n\n${SOURCES}\n\n</details>\n\n## Why\ntext`, SUCCESS],
      ],
    );
  });
});

await test("a wrong command and a missing commit end as not checked", async () => {
  await withRepository(async (directory) => {
    await expectStatuses(directory, ["unknown"], [["", NOT_CHECKED]]);
    await expectStatuses(directory, ["sources", "missing", "HEAD"], [[SOURCES, NOT_CHECKED]]);
  });
});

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
  /**
   * The description, the text of the issue, its comments and the status.
   * @type {Readonly<Record<string, readonly [string, string, readonly string[], number]>>}
   */
  const cases = {
    "a link to the issue": [
      `## Defects moved to an issue\n- [#12](${REPOSITORY_ADDRESS}/issues/12): it needs the solver`,
      ISSUE_REASON,
      [],
      SUCCESS,
    ],
    "both reasons": [MOVED, ISSUE_REASON, [], SUCCESS],
    "no reason in the description": [
      "## Defects moved to an issue\n- #12",
      ISSUE_REASON,
      [],
      FOUND,
    ],
    "no reason in the issue": [MOVED, "## Miért külön issue\n- #17:", [], FOUND],
    "no section in the issue": [MOVED, "- #17: it needs the solver", ["text"], FOUND],
    "the reason for another pull request": [MOVED, ISSUE_REASON.replace("17", "170"), [], FOUND],
    "the reason in a comment": [MOVED, "text", ["text", ISSUE_REASON], SUCCESS],
  };
  await Promise.all(
    Object.entries(cases).map(async ([name, [defects, issue, comments, expected]]) => {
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
