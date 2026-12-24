// Finds the dependencies that npm does not take from its registry, for scripts/lock-files.mjs. npm takes them from the stated place also when the entry of the package in the lock file states the address of the registry.
import path from "node:path";

/**
 * A group of dependencies, each with the place that npm takes it from. The field overrides also has groups inside a group.
 * @typedef {{ readonly [name: string]: string | Sources }} Sources
 */

/**
 * What states dependencies: a package.json, or an entry of a lock file.
 * @typedef {{ readonly dependencies?: Sources, readonly devDependencies?: Sources, readonly optionalDependencies?: Sources, readonly overrides?: Sources, readonly peerDependencies?: Sources }} Dependent
 */

/**
 * What states dependencies, how a message calls it, and the folder that a path in it starts from.
 * @typedef {{ readonly dependent: Dependent, readonly folder: string, readonly statedBy: string }} Statement
 */

// A web address, a repository, a folder or an archive, and neither a version nor another name of a package (npm:).
const OUTSIDE_THE_REGISTRY = /^(?!npm:)[^]*[/:]|\.(?:tar|tar\.gz|tgz)\s*$/iu;
const FILE_PREFIX = /^file:/iu;
/**
 * Lists the dependencies of a group.
 * @param {Sources} group - The group.
 * @returns {(readonly [string, string])[]} The name of each one, and the place that npm takes it from.
 */
const sourcesIn = (group) => {
  const entries = Object.entries(group);
  return entries.flatMap(([name, source]) => {
    if (typeof source === "string") {
      return [/** @type {const} */ ([name, source])];
    }
    return sourcesIn(source);
  });
};

/**
 * Finds the dependencies that npm does not take from the registry, except the folders that a link of the lock file leads to.
 * @param {Statement} statement - What states them.
 * @param {readonly string[]} linkedFolders - The absolute paths of the folders that the links lead to.
 * @returns {string[]} The reasons why npm audit cannot judge them.
 */
const foreignSourcesIn = ({ dependent, folder, statedBy }, linkedFolders) => {
  const { dependencies, devDependencies, optionalDependencies, overrides, peerDependencies } =
    dependent;
  return [dependencies, devDependencies, optionalDependencies, overrides, peerDependencies]
    .flatMap((group) => sourcesIn(group ?? {}))
    .filter(([, source]) => OUTSIDE_THE_REGISTRY.test(source))
    .filter(([, source]) => {
      const target = path.resolve(folder, source.replace(FILE_PREFIX, ""));
      return !linkedFolders.includes(target);
    })
    .map(([name, source]) => `  ${name}: ${statedBy} takes it from ${source}`);
};

export { foreignSourcesIn };
