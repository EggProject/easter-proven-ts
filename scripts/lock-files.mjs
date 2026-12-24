// Finds the lock files of npm in the repository and reads which external packages they name, for scripts/audit.mjs.
import { EMPTY_LENGTH, LOCK_FILES, REGISTRY_ADDRESS, SUCCESS } from "./settings.mjs";
import { decode } from "./git-objects.mjs";
import path from "node:path";
import { runCapturedBytes } from "./child-process.mjs";

/**
 * An entry of a lock file: a package, or a link to a folder.
 * @typedef {{ readonly link?: boolean, readonly name?: string, readonly resolved?: string, readonly version?: string }} LockedPackage
 */

/**
 * The content of a lock file, as far as it is read here. A lock file of npm 6 has no packages.
 * @typedef {{ readonly packages?: Readonly<Record<string, LockedPackage>> }} LockFile
 */

// The folder that npm installs packages into, also inside a package.
const PACKAGE_FOLDER = "node_modules/";
const LAST = -1;
/**
 * The lock files that Git tracks.
 * @param {string} root - The checkout.
 * @returns {Promise<string[]>} Their paths, relative to the checkout.
 * @throws {Error} When there is none, or Git fails.
 */
const trackedLockFiles = async (root) => {
  const patterns = LOCK_FILES.map((name) => `:(top,glob)**/${name}`);
  const { errors, output, status } = await runCapturedBytes(
    "git",
    ["ls-files", "-z", "--", ...patterns],
    { directory: root },
  );
  const files = decode(output)
    .split("\0")
    .filter((file) => file !== "");
  if (status !== SUCCESS || files.length === EMPTY_LENGTH) {
    throw new Error(`Git names no lock file: ${errors}`);
  }
  return files;
};

/**
 * Says whether npm audit can judge an entry of a lock file. It asks only about the name and the version that the entry states, and about no package that a link leads to, while the installation takes the package from the address in the field resolved. So only a package whose address belongs to its name and version, and a link to a folder of the repository, are judged by what is installed.
 * @param {string} location - The key of the entry: the folder it is installed in.
 * @param {LockedPackage} locked - The entry.
 * @returns {boolean} Whether it can.
 */
const isJudged = (location, { link, name, resolved, version }) => {
  if (link === true) {
    return resolved?.includes(PACKAGE_FOLDER) === false;
  }
  const installedName = name ?? location.split(PACKAGE_FOLDER).at(LAST) ?? "";
  const fileName = `${path.basename(installedName)}-${version}.tgz`;
  return resolved === `${REGISTRY_ADDRESS}${installedName}/-/${fileName}`;
};

/**
 * Reads the entries of the external packages from a lock file.
 * @param {LockFile} lockFile - The content of the lock file.
 * @returns {string[]} The folders of the packages.
 * @throws {Error} When there is none, or npm audit cannot judge one.
 */
const externalPackages = ({ packages = {} }) => {
  const external = Object.entries(packages).filter(([location]) =>
    location.includes(PACKAGE_FOLDER),
  );
  if (external.length === EMPTY_LENGTH) {
    throw new Error("The lock file names no package in the field packages.");
  }
  const unjudged = external.filter(([location, locked]) => !isJudged(location, locked));
  if (unjudged.length > EMPTY_LENGTH) {
    const lines = unjudged.map(([location, locked]) => `  ${location}: ${JSON.stringify(locked)}`);
    throw new Error(
      `npm audit cannot judge these entries, because the address in resolved is missing or does not belong to the name and the version:\n${lines.join("\n")}`,
    );
  }
  return external.filter(([, { link }]) => link !== true).map(([location]) => location);
};

export { PACKAGE_FOLDER, externalPackages, trackedLockFiles };
