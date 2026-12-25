// Compares an entry of a lock file with what npm writes for the same package, for scripts/lock-files.mjs. The command `npm ci` believes the entry: it installs no package that the entry marks for another system, and none that the entry says another package brings with it.
import { EMPTY_LENGTH } from "./settings.mjs";
import { isDeepStrictEqual } from "node:util";
import path from "node:path";

/**
 * What the registry says about a version of a package. The registry sends the packages that it contains in one of two spellings, as its author wrote it.
 * @typedef {Content & { readonly bundledDependencies?: unknown, readonly dist: { readonly integrity?: string, readonly tarball: string }, readonly name: string, readonly version: string }} Manifest
 * @typedef {import("./npm-parts.mjs").Content} Content
 */

/**
 * The parts of npm, an entry of a lock file, and its fields.
 * @typedef {import("./npm-parts.mjs").Npm} Npm
 * @typedef {import("./lock-files.mjs").LockedPackage} LockedPackage
 * @typedef {Readonly<Record<string, unknown>>} Fields
 */

/**
 * An entry of a lock file: the name of its folder, its content, and the name of the package.
 * @typedef {{ readonly folder: string, readonly locked: LockedPackage, readonly name: string }} Entry
 */

/**
 * An entry of a folder of our own: the folder of the lock file, the folder of the package, and the content.
 * @typedef {{ readonly directory: string, readonly folder: string, readonly locked: LockedPackage }} OwnEntry
 */

// The fields that decide nothing about the installed files. The first ones say why the package is there: npm works them out again from what the packages ask for, and the registry does not know them. The others are texts for people; the registry can change one later, and some versions of npm do not write it.
const NOTES = new Set([
  "dev",
  "devOptional",
  "extraneous",
  "optional",
  "peer",
  "deprecated",
  "funding",
  "license",
]);
// The kind of the C library that a package needs. An older npm does not write it, and then installs the package on every system.
const LIBRARY = "libc";
// The program npm calls the package.json of a package so.
const CONTENT = "pkg";
// The folder of the project in which npm works out an entry of the registry.
const ROOT = "/";
// How a path begins that leads out of a folder.
const ABOVE = "..";
const BRINGS_PACKAGES = "it brings other packages with it";

/**
 * Says whether a package brings other packages with it. They are installed whatever the lock file of the project says about them.
 * @param {Content & { readonly bundledDependencies?: unknown }} content - What the registry says about the package, or its package.json.
 * @returns {boolean} Whether it does.
 */
const hasPackages = ({ _hasShrinkwrap: hasLockFile, bundleDependencies, bundledDependencies }) => {
  const bundled = bundleDependencies ?? bundledDependencies ?? [];
  const hasBundled = bundled === true || Object.keys(bundled).length > EMPTY_LENGTH;
  return hasBundled || Boolean(hasLockFile);
};

/**
 * Compares an entry with the one that npm writes.
 * @param {object} entry - The entry.
 * @param {Fields} expected - What npm writes.
 * @param {string} source - Where npm has it from.
 * @returns {string[]} The differences.
 */
const compareFields = (entry, expected, source) => {
  const locked = /** @type {Fields} */ (entry);
  const fields = Object.keys({ ...expected, ...locked }).filter(
    (field) => !NOTES.has(field) && !isDeepStrictEqual(locked[field], expected[field]),
  );
  return fields.map((field) => {
    const value = JSON.stringify(expected[field]);
    return `${source} states ${value ? `${field} ${value}` : `no ${field}`}`;
  });
};

/**
 * Compares the entry of a package with what the registry says about it.
 * @param {Entry} entry - The entry.
 * @param {Manifest} manifest - What the registry says.
 * @param {Pick<Npm, "Arborist" | "normalize">} npm - The parts of npm.
 * @returns {string[]} The differences that let npm install something else than npm audit asks about; none when there is no such difference.
 */
const differencesOf = ({ folder, locked, name }, manifest, npm) => {
  if (manifest.name !== name || manifest.version !== locked.version) {
    return [`the registry calls it ${manifest.name} ${manifest.version}`];
  }
  if (hasPackages(manifest)) {
    return [BRINGS_PACKAGES];
  }
  const { Node, Shrinkwrap } = npm.Arborist;
  const { integrity, tarball: resolved } = manifest.dist;
  const parent = new Node({ [CONTENT]: {}, path: ROOT });
  const content = { [CONTENT]: npm.normalize(manifest), integrity, name: folder, parent, resolved };
  const expected = Shrinkwrap.metaFromNode(new Node(content), ROOT);
  return compareFields({ [LIBRARY]: expected[LIBRARY], ...locked }, expected, "the registry");
};

/**
 * Works out the entry that npm writes for a folder of our own.
 * @param {Pick<OwnEntry, "directory" | "folder">} entry - The folder of the lock file, and the folder of the package.
 * @param {import("./npm-parts.mjs").Content} content - The package.json.
 * @param {Pick<Npm, "Arborist">} npm - The parts of npm.
 * @returns {Fields} The entry.
 */
const writtenFor = ({ directory, folder }, content, { Arborist: { Node, Shrinkwrap } }) => {
  // For the project itself npm always writes the name, for another folder only when the folder has a different one.
  const root = folder === directory ? {} : { root: new Node({ [CONTENT]: {}, path: directory }) };
  const node = new Node({ [CONTENT]: content, path: folder, ...root });
  return Shrinkwrap.metaFromNode(node, directory);
};

/**
 * Compares the entry of a folder of our own with its package.json. The command `npm ci` believes marks in the entry that no package.json has: with one of them it installs nothing that the package asks for, and says nothing.
 * @param {OwnEntry} entry - The entry.
 * @param {Pick<Npm, "Arborist" | "readPackage">} npm - The parts of npm.
 * @returns {Promise<string[]>} The differences; none when there is no difference.
 * @throws {Error} When npm cannot read the package.json. An installation then takes the entry in its place, and says nothing.
 */
const ownDifferencesOf = async ({ directory, folder, locked }, npm) => {
  const { content } = await npm.readPackage(folder);
  if (hasPackages(content)) {
    return [BRINGS_PACKAGES];
  }
  const expected = writtenFor({ directory, folder }, content, npm);
  // A folder that contains the project can have another name on another computer, so the entry can state the name of the package or not.
  const isAbove = folder !== directory && !path.relative(folder, directory).startsWith(ABOVE);
  const name = isAbove ? { name: content.name } : {};
  return compareFields({ ...name, ...locked }, { ...expected, ...name }, "the package.json");
};

/**
 * Compares the entry of a link with the only fields that npm writes for it.
 * @param {LockedPackage} locked - The entry.
 * @returns {string[]} The differences; none when there is no difference.
 */
const linkDifferencesOf = (locked) =>
  compareFields(locked, { link: true, resolved: locked.resolved }, "npm");

export { differencesOf, linkDifferencesOf, ownDifferencesOf };
