// The disposable repository of tests/affected.test.mjs: a copy of the files of this one with a history of its own, whose main branch has one commit. The selection runs in the test itself, from the scripts of the copy, because a process for each case would cost more than the selection.
import { PROJECT_NAME, REPOSITORY_ROOT, SUCCESS } from "#scripts/settings.mjs";
import { appendFile, cp, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import { git } from "./home-folder-repository.mjs";
import os from "node:os";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { repositoryFiles } from "#scripts/changes.mjs";
import { runCaptured } from "#scripts/child-process.mjs";

/**
 * What the lock file and package.json contain.
 * @typedef {Readonly<Record<string, unknown>>} Content
 */

const LOCK_FILE = "package-lock.json";
const PACKAGE_FOLDER = "node_modules/";

const files = await repositoryFiles();
const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-affected-`));
await Promise.all(
  files.map(async (file) =>
    cp(path.join(REPOSITORY_ROOT, file), path.join(directory, file), { verbatimSymlinks: true }),
  ),
);
await git(directory, ["init", "--quiet", "--initial-branch=main"]);
await git(directory, ["add", "--all"]);
await git(directory, ["commit", "--quiet", "--message", "base"]);
await git(directory, ["update-ref", "refs/remotes/origin/main", "HEAD"]);

const { select } = /** @type {typeof import("../scripts/affected.mjs")} */ (
  await import(pathToFileURL(path.join(directory, "scripts", "affected.mjs")).href)
);

/**
 * Puts the names of steps together: a name alone stands for all of its steps.
 * @param {readonly { readonly name: string, readonly item: string }[]} selected - The steps.
 * @param {readonly { readonly name: string }[]} steps - Every step.
 * @returns {string[]} The names, sorted.
 */
const summarize = (selected, steps) => {
  const names = [...Map.groupBy(selected, ({ name }) => name)].flatMap(([name, group]) => {
    const { length } = steps.filter((step) => step.name === name);
    return group.length === length ? [name] : group.map(({ item }) => `${name} ${item}`);
  });
  return names.toSorted((first, second) => first.localeCompare(second, "en"));
};

/**
 * What a change of the disposable repository selects.
 * @param {Partial<import("#scripts/affected.mjs").Request>} [request] - What differs from "npm test" without arguments.
 * @returns {Promise<string[]>} The names of the steps.
 */
const selection = async (request = {}) => {
  const { selected, steps } = await select({
    base: "",
    isEverything: false,
    isList: false,
    isTraced: false,
    names: [],
    ...request,
  });
  return summarize(
    selected.map(({ step }) => step),
    steps,
  );
};

/**
 * Takes back every change of the disposable repository.
 * @returns {Promise<void>} When its files are those of the commit on main.
 */
const reset = async () => {
  await git(directory, ["checkout", "--quiet", "--force", "-B", "work", "origin/main"]);
  await git(directory, ["clean", "--quiet", "--force", "-d"]);
};

/**
 * Writes an empty line at the end of a file of the disposable repository, or makes the file.
 * @param {string} file - The file.
 * @returns {Promise<void>} When it is written.
 */
const write = async (file) => {
  await appendFile(path.join(directory, file), "\n");
};

/**
 * Changes the lock file or package.json of the root.
 * @param {string} file - The file.
 * @param {(content: Content) => Content} change - Returns the new content.
 * @returns {Promise<void>} When it is written.
 */
const changeJson = async (file, change) => {
  const location = path.join(directory, file);
  const content = /** @type {Content} */ (JSON.parse(await readFile(location, "utf8")));
  await writeFile(location, JSON.stringify(change(content)));
};

/**
 * Gives an npm package another version in the lock file, or adds one that nobody needs.
 * @param {string} name - The package.
 * @param {Content} [fields] - Other fields of its entry that change.
 * @returns {Promise<void>} When it is written.
 */
const upgrade = async (name, fields = {}) => {
  await changeJson(LOCK_FILE, (content) => {
    const { packages } = /** @type {{ packages: Readonly<Record<string, object>> }} */ (content);
    const location = `${PACKAGE_FOLDER}${name}`;
    const upgraded = { ...packages[location], ...fields, version: "999.0.0" };
    return { ...content, packages: { ...packages, [location]: upgraded } };
  });
};

/**
 * Runs a program of scripts/ in the disposable repository.
 * @param {readonly string[]} commandArguments - The program and its arguments.
 * @param {Readonly<Record<string, string>>} [variables] - Environment variables, as GitHub Actions sets them.
 * @returns {Promise<string>} What it prints.
 */
const runScript = async (commandArguments, variables = {}) => {
  const { output, status } = await runCaptured(process.execPath, commandArguments, {
    directory,
    environment: { PATH: process.env.PATH, ...variables },
  });
  assert.equal(status, SUCCESS, output);
  return output;
};

/**
 * Deletes the disposable repository.
 * @returns {Promise<void>} When it is gone.
 */
const remove = async () => {
  await rm(directory, { force: true, recursive: true });
};

export {
  changeJson,
  directory,
  files,
  remove,
  reset,
  runScript,
  selection,
  summarize,
  upgrade,
  write,
};
