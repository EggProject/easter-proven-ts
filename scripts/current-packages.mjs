// Whether the installed npm packages are those of the lock file. Turborepo stores a result under the lock file, so a run with older packages would leave a green result that the new ones never had.
import path from "node:path";
import { readFile } from "node:fs/promises";

/**
 * An entry of a lock file, as far as it is compared.
 * @typedef {{ readonly integrity?: string, readonly link?: boolean, readonly optional?: boolean, readonly resolved?: string, readonly version?: string }} LockedPackage
 */

/**
 * Reads the packages of a lock file.
 * @param {string} file - Its path.
 * @returns {Promise<ReadonlyMap<string, LockedPackage>>} The packages by their place; none when there is no such file.
 */
const lockedPackages = async (file) => {
  try {
    const { packages } = /** @type {{ packages: Record<string, LockedPackage> }} */ (
      JSON.parse(await readFile(file, "utf8"))
    );
    return new Map(Object.entries(packages));
  } catch {
    return new Map();
  }
};

/**
 * What tells a package from another version of it.
 * @param {LockedPackage | undefined} entry - Its entry.
 * @returns {string} The text to compare.
 */
const identity = (entry) => JSON.stringify([entry?.version, entry?.resolved, entry?.integrity]);

/**
 * Whether the packages in the node_modules of a folder are those of its lock file. npm writes what it installed into node_modules/.package-lock.json (https://docs.npmjs.com/cli/v11/configuring-npm/package-lock-json#hidden-lockfiles); a link and an optional package of another platform can be missing there.
 * @param {string} directory - The folder.
 * @returns {Promise<boolean>} True when they are.
 */
const areInstalled = async (directory) => {
  const [locked, installed] = await Promise.all([
    lockedPackages(path.join(directory, "package-lock.json")),
    lockedPackages(path.join(directory, "node_modules", ".package-lock.json")),
  ]);
  const isThere = locked
    .entries()
    .filter(([place, { link = false, optional = false }]) => place !== "" && !link && !optional)
    .every(([place]) => installed.has(place));
  const isSame = installed
    .entries()
    .every(
      ([place, entry]) => locked.has(place) && identity(entry) === identity(locked.get(place)),
    );
  return locked.size > installed.size && isThere && isSame;
};

/**
 * Requires that the installed npm packages are those of the lock file, because a result would be stored under it.
 * @param {string} directory - The folder of the repository.
 * @returns {Promise<void>} When they are.
 * @throws {Error} When they are not.
 */
const requireInstalled = async (directory) => {
  if (!(await areInstalled(directory))) {
    throw new Error("the installed npm packages are not those of package-lock.json: run npm ci");
  }
};

export { areInstalled, requireInstalled };
