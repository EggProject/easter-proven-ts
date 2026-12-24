// Finds the lock files of npm in the repository, reads which external packages they name, and compares these entries with the registry, for scripts/audit.mjs.
import { EMPTY_LENGTH, LOCK_FILES, SUCCESS } from "./settings.mjs";
import { decode } from "./git-objects.mjs";
import { runCapturedBytes } from "./child-process.mjs";

/**
 * An entry of a lock file: a package, or a link to a folder.
 * @typedef {{ readonly hasShrinkwrap?: boolean, readonly link?: boolean, readonly name?: string, readonly resolved?: string, readonly version?: string }} LockedPackage
 */

/**
 * The content of a lock file, as far as it is read here. A lock file of npm 6 has no packages.
 * @typedef {{ readonly packages?: Readonly<Record<string, LockedPackage>> }} LockFile
 */

/**
 * What the registry says about a version of a package. An old package can have the other spelling of the field with the packages that it contains.
 * @typedef {{ readonly bundleDependencies?: unknown, readonly bundledDependencies?: unknown, readonly dist: { readonly tarball: string }, readonly name: string, readonly version: string }} Manifest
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
 * Says whether a package contains other packages. They are installed with it, whatever the lock file says about them.
 * @param {Manifest} manifest - What the registry says about the package.
 * @returns {boolean} Whether it does.
 */
const hasPackages = ({ bundleDependencies, bundledDependencies }) => {
  const bundled = bundleDependencies ?? bundledDependencies ?? [];
  return bundled === true || Object.keys(bundled).length > EMPTY_LENGTH;
};

/**
 * Compares what an entry of a lock file states with what the registry states.
 * @param {string} name - The name of the package.
 * @param {LockedPackage} locked - The entry.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<string[]>} The difference; none when they agree.
 */
const differencesFrom = async (name, { resolved, version }, registry) => {
  const question = [name, String(version)].map((part) => encodeURIComponent(part)).join("/");
  const response = await fetch(new URL(question, registry));
  if (!response.ok) {
    return [`the registry answers ${response.status} for this name and version`];
  }
  const manifest = /** @type {Manifest} */ (await response.json());
  if (manifest.name !== name || manifest.version !== version) {
    return [`the registry calls it ${manifest.name} ${manifest.version}`];
  }
  if (manifest.dist.tarball !== resolved) {
    return [`the registry has it at ${manifest.dist.tarball}`];
  }
  return hasPackages(manifest) ? ["it contains other packages"] : [];
};

/**
 * Finds out why npm audit cannot judge an entry of a lock file. It asks only about the name and the version that the entry states, and about no package that a link leads to, while the installation takes the package from the address in the field resolved. So the entry has to state what the registry states.
 * @param {string} location - The key of the entry: the folder it is installed in.
 * @param {LockedPackage} locked - The entry.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<string[]>} The reason; none when npm audit can judge the entry.
 */
const objectionsTo = async (location, locked, registry) => {
  if (locked.link === true) {
    const isOwnFolder = locked.resolved?.includes(PACKAGE_FOLDER) === false;
    return isOwnFolder ? [] : ["it links to an installed package"];
  }
  if (locked.hasShrinkwrap === true) {
    return ["it brings a lock file of its own"];
  }
  const name = locked.name ?? location.split(PACKAGE_FOLDER).at(LAST) ?? "";
  return differencesFrom(name, locked, registry);
};

/**
 * Reads the entries of the external packages from a lock file, and compares each with the registry.
 * @param {LockFile} lockFile - The content of the lock file.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<string[]>} The folders of the packages.
 * @throws {Error} When there is none, the registry cannot be reached, or npm audit cannot judge an entry.
 */
const externalPackages = async ({ packages = {} }, registry) => {
  const external = Object.entries(packages).filter(([location]) =>
    location.includes(PACKAGE_FOLDER),
  );
  if (external.length === EMPTY_LENGTH) {
    throw new Error("The lock file names no package in the field packages.");
  }
  const objections = await Promise.all(
    external.map(async ([location, locked]) => {
      const reasons = await objectionsTo(location, locked, registry);
      return reasons.map((reason) => `  ${location}: ${reason}`);
    }),
  );
  const lines = objections.flat();
  if (lines.length > EMPTY_LENGTH) {
    throw new Error(`npm audit cannot judge these entries:\n${lines.join("\n")}`);
  }
  return external.filter(([, { link }]) => link !== true).map(([location]) => location);
};

export { PACKAGE_FOLDER, externalPackages, trackedLockFiles };
