// Runs the step of title.yml that checks the description of a pull request for its evidence, as on GitHub, for the tests of scripts/evidence-check.mjs.
import { commit, git, withRepository } from "./home-folder-repository.mjs";
import { SCRIPTS_PATH } from "#scripts/settings.mjs";
import path from "node:path";
import { runWithGitHub } from "./home-folder-workflows.mjs";
import { symlink } from "node:fs/promises";

/**
 * What a command printed, and its exit status.
 * @typedef {import("#scripts/child-process.mjs").CapturedRun} CapturedRun
 */

const STEP =
  "Check the description for its sources and for the reason of each defect that was moved to an issue";
const PLUGIN_FILE = "packages/plugin/go/analyze/file.go";
const LINK = "https://example.invalid/paper";
const SOURCES = `## Sources\n- Searched: growing types\n- Found: a method: ${LINK}`;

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

export { LINK, PLUGIN_FILE, SOURCES, STEP, runTitle };
