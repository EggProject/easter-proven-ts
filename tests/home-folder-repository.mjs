// What the tests of the check for the path of a home folder share: a repository to commit to, and the check itself. The path is invented and put together here from parts, because the check reads this file too.
import { SCRIPTS_PATH, SUCCESS } from "#scripts/settings.mjs";
import { mkdir, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { withDirectory } from "./setup-fakes.mjs";

/**
 * What a command printed, and its exit status.
 * @typedef {import("#scripts/child-process.mjs").CapturedRun} CapturedRun
 */

/**
 * The files of a commit, by their name.
 * @typedef {Readonly<Record<string, string | Buffer>>} Files
 */

const NOT_CHECKED = 1;
const FOUND = 3;
const SCRIPT = path.join(SCRIPTS_PATH, "home-folder-check.mjs");
const PERSON = "invented.person";
const HOME = ["", "Users", PERSON].join("/");
const SECRET = `${HOME}/project`;
const ENVIRONMENT = {
  GIT_AUTHOR_EMAIL: "test@example.invalid",
  GIT_AUTHOR_NAME: "Test",
  GIT_COMMITTER_EMAIL: "test@example.invalid",
  GIT_COMMITTER_NAME: "Test",
  GIT_CONFIG_GLOBAL: "/dev/null",
  GIT_CONFIG_NOSYSTEM: "1",
  PATH: process.env.PATH,
};

/**
 * Runs the check.
 * @param {string} directory - The working directory.
 * @param {readonly string[]} commandArguments - Its arguments.
 * @returns {Promise<CapturedRun>} What it prints and its exit status. It never prints the path.
 */
const check = async (directory, commandArguments) => {
  const result = await runCaptured(process.execPath, [SCRIPT, ...commandArguments], {
    directory,
    environment: ENVIRONMENT,
  });
  assert.ok(!result.output.includes(PERSON), "the output contains the path");
  return result;
};

/**
 * Runs Git and expects that it succeeds.
 * @param {string} directory - The repository.
 * @param {readonly string[]} commandArguments - The arguments.
 * @returns {Promise<string>} What it prints.
 */
const git = async (directory, commandArguments) => {
  const options = { directory, environment: ENVIRONMENT };
  const { output, status } = await runCaptured("git", commandArguments, options);
  assert.equal(status, SUCCESS, output);
  return output.trim();
};

/**
 * Writes files and stages every change.
 * @param {string} directory - The repository.
 * @param {Files} files - The files.
 * @returns {Promise<void>} When they are staged.
 */
const stage = async (directory, files) => {
  await Promise.all(
    Object.entries(files).map(async ([name, content]) => {
      const file = path.join(directory, name);
      await mkdir(path.dirname(file), { recursive: true });
      await writeFile(file, content);
    }),
  );
  await git(directory, ["add", "--all"]);
};

/**
 * Commits files.
 * @param {string} directory - The repository.
 * @param {string} message - The message.
 * @param {Files} [files] - The files.
 * @returns {Promise<string>} The name of the commit.
 */
const commit = async (directory, message, files = {}) => {
  await stage(directory, files);
  await git(directory, ["commit", "--quiet", "--allow-empty", "--message", message]);
  return git(directory, ["rev-parse", "HEAD"]);
};

/**
 * Checks the commits after base and expects one finding, and the message that the history has to be rewritten.
 * @param {string} directory - The repository.
 * @param {string} place - The finding, without the words before it.
 * @returns {Promise<void>} When it is compared.
 */
const expectFinding = async (directory, place) => {
  const { output, status } = await check(directory, ["range", "base", "HEAD"]);
  assert.equal(status, FOUND, output);
  const findings = output.split("\n").filter((line) => line.startsWith("home folder in "));
  assert.deepEqual(findings, [`home folder in ${place}`]);
  const repair = "A further commit does not remove it: rewrite the history of the branch";
  assert.ok(output.includes(repair), output);
};

/**
 * Runs an action on a new repository with one commit, whose tag is base, and deletes the repository.
 * @param {(directory: string) => Promise<void>} action - The action.
 * @returns {Promise<void>} When it is deleted.
 */
const withRepository = async (action) => {
  await withDirectory(async (directory) => {
    await git(directory, ["init", "--quiet", "--initial-branch=main"]);
    await commit(directory, "base", { "kept.txt": "kept\n" });
    await git(directory, ["tag", "base"]);
    await action(directory);
  });
};

export {
  ENVIRONMENT,
  FOUND,
  NOT_CHECKED,
  PERSON,
  SECRET,
  check,
  commit,
  expectFinding,
  git,
  stage,
  withRepository,
};
