// Judges what a lock file states about the folders of our own packages, for scripts/lock-files.mjs. The registry does not know them, so their package.json decides.
import { linkDifferencesOf, ownDifferencesOf } from "./entries.mjs";
import { EMPTY_LENGTH } from "./settings.mjs";
import { npmParts } from "./npm-parts.mjs";
import path from "node:path";
import { placeOf } from "./sources.mjs";

/**
 * The entries of a lock file, and where the answers about them come from.
 * @typedef {import("./lock-files.mjs").Entries} Entries
 * @typedef {import("./lock-files.mjs").Sources} Sources
 */

/**
 * A package.json, as far as it is read here.
 * @typedef {{ readonly workspaces?: unknown }} Project
 */

// The path of a folder without a sign that a pattern has.
const FOLDER = /^[\w-][\w.-]*(?:\/[\w-][\w.-]*)*$/u;

/**
 * Finds the folders that a project names as workspaces. Which folders a pattern fits depends on the computer: npm ignores the case of the letters on macOS and Windows, and finds folders that Git does not have. So only the path of a folder is allowed.
 * @param {Project} project - The package.json. The lock file repeats it, and findOwnDifferences compares the two.
 * @returns {readonly string[]} The folders.
 * @throws {Error} When something else is named.
 */
const workspacesOf = ({ workspaces = [] }) => {
  const names = [workspaces]
    .flat()
    .map((name) => (typeof name === "string" ? name : JSON.stringify(name)));
  const others = names.filter((name) => !FOLDER.test(name));
  if (others.length > EMPTY_LENGTH) {
    throw new Error(
      `These workspaces are not the path of a folder, such as packages/plugin, so another computer can find other folders: ${others.join(", ")}`,
    );
  }
  return names;
};

/**
 * Makes sure that the package.json of each of our own packages can be read. For a missing one npm takes what the lock file states, and says nothing.
 * @param {string} directory - The folder of the lock file.
 * @param {Pick<Entries, "links" | "own">} entries - Its entries.
 * @param {Sources} sources - Reads a file that is the same on every computer.
 * @returns {Promise<void>} When it is sure.
 * @throws {Error} When one cannot be read, or a workspace has a lock file: in its folder, npm reads the one of the project.
 */
const readOwnPackages = async (directory, { links, own }, { lockFolders, readJson }) => {
  /**
   * Reads the package.json of a folder.
   * @param {string} location - The folder, relative to the lock file.
   * @returns {Promise<Project>} Its content.
   */
  const read = async (location) =>
    /** @type {Project} */ (await readJson(path.resolve(directory, location, "package.json")));
  const folders = workspacesOf(await read(""));
  const unread = folders.filter((folder) => lockFolders.includes(path.resolve(directory, folder)));
  if (unread.length > EMPTY_LENGTH) {
    throw new Error(`npm does not read the lock files of these workspaces: ${unread.join(", ")}`);
  }
  // The program npm reads the package.json of each folder that a link leads to, whatever the path of the folder is. It also keeps the entry of a folder to which no link leads.
  const targets = links.map(([, { resolved = "" }]) => resolved);
  const locations = new Set([targets, own.map(([location]) => location), folders].flat());
  await Promise.all([...locations].map(async (location) => read(location)));
};

/**
 * Compares the entries of our own packages, and of the links to them, with what npm writes.
 * @param {string} directory - The folder of the lock file.
 * @param {Pick<Entries, "links" | "own">} entries - The entries.
 * @returns {Promise<string[]>} A line about each difference.
 * @throws {Error} When npm cannot read a package.json.
 */
const findOwnDifferences = async (directory, { links, own }) => {
  const npm = await npmParts();
  const folders = await Promise.all(
    own.map(async ([location, locked]) => {
      const folder = path.resolve(directory, location);
      const reasons = await ownDifferencesOf({ directory, folder, locked }, npm);
      return reasons.map((reason) => `  ${placeOf(location)}: ${reason}`);
    }),
  );
  const reasons = links.flatMap(([location, locked]) =>
    linkDifferencesOf(locked).map((reason) => `  ${location}: ${reason}`),
  );
  return [...folders.flat(), ...reasons];
};

export { findOwnDifferences, readOwnPackages };
