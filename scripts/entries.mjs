// Compares an entry of a lock file with what npm writes for the same package of the registry, for scripts/lock-files.mjs. The command `npm ci` believes the entry: it installs no package that the entry marks for another system, and none that the entry says another package brings with it.
import { EMPTY_LENGTH } from "./settings.mjs";
import { isDeepStrictEqual } from "node:util";

/**
 * What the registry says about a version of a package. The registry sends the packages that it contains in one of two spellings, as its author wrote it.
 * @typedef {{ readonly _hasShrinkwrap?: unknown, readonly bundleDependencies?: unknown, readonly bundledDependencies?: unknown, readonly dist: { readonly integrity?: string, readonly tarball: string }, readonly name: string, readonly version: string }} Manifest
 */

/**
 * An entry of a lock file: the name of its folder, its content, and the name of the package.
 * @typedef {{ readonly folder: string, readonly locked: import("./lock-files.mjs").LockedPackage, readonly name: string }} Entry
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

/**
 * Says whether a package brings other packages with it. They are installed whatever the lock file of the project says about them.
 * @param {Manifest} manifest - What the registry says about the package.
 * @returns {boolean} Whether it does.
 */
const hasPackages = ({ _hasShrinkwrap: hasLockFile, bundleDependencies, bundledDependencies }) => {
  const bundled = bundleDependencies ?? bundledDependencies ?? [];
  const hasBundled = bundled === true || Object.keys(bundled).length > EMPTY_LENGTH;
  return hasBundled || Boolean(hasLockFile);
};

/**
 * Lets npm work out the entry that it writes for a package of the registry.
 * @param {string} folder - The name of the folder that the package is installed in.
 * @param {Manifest} manifest - What the registry says about the package.
 * @param {Pick<import("./npm-parts.mjs").Npm, "Arborist" | "normalize">} npm - The parts of npm.
 * @returns {Readonly<Record<string, unknown>>} The entry.
 */
const entryFor = (folder, manifest, { Arborist: { Node, Shrinkwrap }, normalize }) => {
  const { integrity, tarball: resolved } = manifest.dist;
  const parent = new Node({ [CONTENT]: {}, path: "/" });
  const content = normalize(manifest);
  const node = new Node({ [CONTENT]: content, integrity, name: folder, parent, resolved });
  return Shrinkwrap.metaFromNode(node, "/");
};

/**
 * Compares the entry of a package with what the registry says about it.
 * @param {Entry} entry - The entry.
 * @param {Manifest} manifest - What the registry says.
 * @param {Pick<import("./npm-parts.mjs").Npm, "Arborist" | "normalize">} npm - The parts of npm.
 * @returns {string[]} The differences that let npm install something else than npm audit asks about; none when there is no such difference.
 */
const differencesOf = ({ folder, locked, name }, manifest, npm) => {
  if (manifest.name !== name || manifest.version !== locked.version) {
    return [`the registry calls it ${manifest.name} ${manifest.version}`];
  }
  if (hasPackages(manifest)) {
    return ["it brings other packages with it"];
  }
  const entry = /** @type {Readonly<Record<string, unknown>>} */ (locked);
  const expected = entryFor(folder, manifest, npm);
  const fields = Object.keys({ ...expected, ...entry })
    .filter((field) => !NOTES.has(field) && !isDeepStrictEqual(entry[field], expected[field]))
    .filter((field) => field !== LIBRARY || Object.hasOwn(entry, field));
  return fields.map((field) => {
    const isStated = Object.hasOwn(expected, field);
    const answer = isStated ? `${field} ${JSON.stringify(expected[field])}` : `no ${field}`;
    return `the registry states ${answer}`;
  });
};

export { differencesOf };
