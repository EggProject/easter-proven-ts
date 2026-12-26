// The disposable copy of the repository in which tests/affected.test.mjs makes its changes, and what the installed Turborepo selects there.
import {
  MAIN_BRANCH,
  PROJECT_NAME,
  REPOSITORY_ROOT,
  SUCCESS,
  TURBOREPO_PATH,
} from "#scripts/settings.mjs";
import { appendFile, cp, mkdtemp, readFile, realpath, symlink, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { repositoryFiles } from "#scripts/repository-files.mjs";
import { runCaptured } from "#scripts/child-process.mjs";

const FIXTURE_PREFIX = `@${PROJECT_NAME}/fixture-`;
const PLUGIN_PREFIX = `@${PROJECT_NAME}/plugin#`;
const GIT_SETTINGS = ["-c", "user.name=test", "-c", "user.email=test@example.com"];
// What Turborepo gives as the command of a package that has none for a task.
const NO_COMMAND = "<NONEXISTENT>";
// As scripts/test.mjs asks. Above the answer stands why nothing is left out.
const ASK_COMPARISON =
  'import { comparisonOf } from "./scripts/comparison.mjs"; console.log(JSON.stringify(await comparisonOf(false)));';

const created = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-`));
const directory = await realpath(created);

/**
 * Runs a program in the copy.
 * @param {string} program - The program.
 * @param {readonly string[]} given - Its arguments.
 * @returns {Promise<string>} Its output.
 */
const run = async (program, given) => {
  // The variables of a run of Turborepo around the test would reach the one that it starts.
  const others = Object.entries(process.env).filter(([name]) => !name.startsWith("TURBO_"));
  const environment = {
    ...Object.fromEntries(others),
    TURBO_SCM_BASE: MAIN_BRANCH,
    TURBO_TELEMETRY_DISABLED: "1",
  };
  const { output, status } = await runCaptured(program, given, { directory, environment });
  assert.equal(status, SUCCESS, output);
  return output;
};

/**
 * Commits everything in the copy.
 * @returns {Promise<void>} When it is done.
 */
const commit = async () => {
  await run("git", ["add", "--all"]);
  await run("git", [...GIT_SETTINGS, "commit", "--quiet", "--message", "change"]);
};

/**
 * Copies a file of the repository.
 * @param {string} file - The path from the root.
 * @returns {Promise<void>} When it is copied; a link stays a link.
 */
const copyFile = async (file) =>
  cp(path.join(REPOSITORY_ROOT, file), path.join(directory, file), { verbatimSymlinks: true });

/**
 * Makes the copy, with its only commit as that of main.
 * @returns {Promise<void>} When it is ready.
 */
const create = async () => {
  const files = await repositoryFiles();
  await Promise.all(files.map(async (file) => copyFile(file)));
  await symlink(path.join(REPOSITORY_ROOT, "node_modules"), path.join(directory, "node_modules"));
  await run("git", ["init", "--quiet"]);
  // The link is no folder, so .gitignore does not leave it out.
  await writeFile(path.join(directory, ".git", "info", "exclude"), "node_modules\n");
  await commit();
  await run("git", ["update-ref", MAIN_BRANCH, "HEAD"]);
};

/**
 * Takes every change of the copy back.
 * @returns {Promise<void>} When it is done.
 */
const reset = async () => {
  await run("git", ["reset", "--quiet", "--hard", MAIN_BRANCH]);
  await run("git", ["clean", "--quiet", "--force", "-d"]);
};

/**
 * Adds an empty line to a file, which is made when there is none.
 * @param {string} file - The path from the root of the repository.
 * @returns {Promise<void>} When it is written.
 */
const touch = async (file) => appendFile(path.join(directory, file), "\n");

/**
 * Reads a JSON file of the copy.
 * @param {string} file - The path from the root of the repository.
 * @returns {Promise<Record<string, object>>} Its content.
 */
const readJson = async (file) => {
  const text = await readFile(path.join(directory, file), "utf8");
  return /** @type {Record<string, object>} */ (JSON.parse(text));
};

/**
 * Adds entries to a field of a JSON file in the copy.
 * @param {string} file - The path from the root of the repository.
 * @param {string} field - The name of the field.
 * @param {Readonly<Record<string, unknown>>} entries - The entries, in the place of those with the same name.
 * @returns {Promise<void>} When it is written.
 */
const addToJson = async (file, field, entries) => {
  const content = await readJson(file);
  const changed = { ...content, [field]: { ...content[field], ...entries } };
  await writeFile(path.join(directory, file), JSON.stringify(changed));
};

/**
 * The name of a task in the cases.
 * @param {string} task - The name that Turborepo gives it.
 * @returns {string} The short name.
 */
const shortName = (task) => {
  const name = task.replace(FIXTURE_PREFIX, "").replace(PLUGIN_PREFIX, "").replace("//#", "");
  return name
    .replace(/^(?<item>.+)#check:(?<kind>.+)$/u, "$<kind> $<item>")
    .replace(/^check:/u, "");
};

/**
 * The tasks that a run would start, without the builds.
 * @param {readonly string[]} options - Whether the run looks at the change.
 * @returns {Promise<string[]>} Their short names.
 */
const planned = async (options) => {
  const { tasks: stated } = await readJson("turbo.json");
  const words = ["run", ...Object.keys(stated), ...options, "--dry=json"];
  const output = await run(TURBOREPO_PATH, words);
  const { tasks } = /** @type {{ tasks: { command: string, taskId: string }[] }} */ (
    JSON.parse(output.slice(output.indexOf("{")))
  );
  const chosen = tasks.filter(
    ({ command, taskId }) => command !== NO_COMMAND && !taskId.includes("#build"),
  );
  return chosen.map(({ taskId }) => shortName(taskId));
};

/**
 * The tasks that "npm test" would ask for after the change in the copy.
 * @returns {Promise<string[]>} Their short names.
 */
const selection = async () => {
  const output = await run(process.execPath, ["--input-type=module", "--eval", ASK_COMPARISON]);
  const answer = output.slice(output.lastIndexOf('{"base"'));
  const { options } = /** @type {{ options: readonly string[] }} */ (JSON.parse(answer));
  return planned(options);
};

export { addToJson, commit, create, directory, planned, reset, run, selection, touch };
