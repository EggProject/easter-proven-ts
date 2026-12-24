// Finds the lock files of npm in the repository and compares their entries with the registry, for scripts/audit.mjs: npm audit judges what an entry states, and the installation can bring something else.
import { EMPTY_LENGTH, LOCK_FILES, REGISTRY_TIMEOUT, SUCCESS } from "./settings.mjs";
import { decode } from "./git-objects.mjs";
import { inspect } from "node:util";
import path from "node:path";
import { readFile } from "node:fs/promises";
import { runCapturedBytes } from "./child-process.mjs";

/**
 * An entry of a lock file: a package, or a link to a folder. npm accepts every value that JavaScript takes for true as the value of link and of both spellings of hasShrinkwrap.
 * @typedef {{ readonly _hasShrinkwrap?: unknown, readonly hasShrinkwrap?: unknown, readonly link?: boolean, readonly name?: string, readonly resolved?: string, readonly version?: string }} LockedPackage
 */

/**
 * The content of a lock file, as far as it is read here. A lock file of npm 6 has no packages.
 * @typedef {{ readonly packages?: Readonly<Record<string, LockedPackage>> }} LockFile
 */

/**
 * What the registry says about a version of a package. The registry sends the packages that it contains in one of two spellings, as its author wrote it.
 * @typedef {{ readonly _hasShrinkwrap?: unknown, readonly bundleDependencies?: unknown, readonly bundledDependencies?: unknown, readonly dist: { readonly tarball: string }, readonly name: string, readonly version: string }} Manifest
 */

/**
 * The answer of the registry about a version: its status, and what it says when it knows the version.
 * @typedef {{ readonly manifest?: Manifest, readonly status: number }} Answer
 */

/**
 * The dependencies in a package.json.
 * @typedef {Readonly<Record<string, string>>} Dependencies
 */

/**
 * A package.json, as far as it is read here.
 * @typedef {{ readonly dependencies?: Dependencies, readonly devDependencies?: Dependencies, readonly optionalDependencies?: Dependencies, readonly peerDependencies?: Dependencies }} Project
 */

// The folder that npm installs packages into, also inside a package.
const PACKAGE_FOLDER = "node_modules/";
const LAST = -1;
// A web address or a repository, and neither a version, another name (npm:) nor a path.
const REMOTE = /^(?!npm:|file:|\.{0,2}\/|~\/).*[/:]/u;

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
 * Finds the dependencies of a project that npm takes from a web address or a repository. It installs them from there also when the lock file states the address of the registry.
 * @param {Project} project - The package.json of the project.
 * @returns {string[]} The reasons why npm audit cannot judge them.
 */
const remoteDependencies = (project) => {
  const { dependencies, devDependencies, optionalDependencies, peerDependencies } = project;
  const all = [dependencies, devDependencies, optionalDependencies, peerDependencies];
  return all
    .flatMap((group) => Object.entries(group ?? {}))
    .filter(([, source]) => REMOTE.test(source))
    .map(([name, source]) => `  ${name}: the package.json takes it from ${source}`);
};

/**
 * Fetches what the registry says about one version of a package.
 * @param {string} address - The address of the version.
 * @returns {Promise<Answer>} The answer.
 */
const fetchManifest = async (address) => {
  const response = await fetch(address, { signal: AbortSignal.timeout(REGISTRY_TIMEOUT) });
  const { status } = response;
  if (!response.ok) {
    return { status };
  }
  const manifest = /** @type {Manifest} */ (await response.json());
  return { manifest, status };
};

/**
 * Asks the registry about one version of a package.
 * @param {string} name - The name of the package.
 * @param {string} version - The version.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<Answer>} The answer.
 * @throws {Error} When the answer does not come or cannot be read.
 */
const askRegistry = async (name, version, registry) => {
  const question = [name, version].map((part) => encodeURIComponent(part)).join("/");
  try {
    return await fetchManifest(`${registry}${question}`);
  } catch (error) {
    const reason = `The registry gave no usable answer about ${name} ${version}. Run the check again.`;
    throw new Error(`${reason} The cause: ${inspect(error)}`, { cause: error });
  }
};

/**
 * Says whether a package brings other packages with it. They are installed whatever the lock file of the project says about them.
 * @param {LockedPackage} locked - The entry of the package in the lock file.
 * @param {Manifest} manifest - What the registry says about the package.
 * @returns {boolean} Whether it does.
 */
const hasPackages = (locked, manifest) => {
  const { _hasShrinkwrap: published, bundleDependencies, bundledDependencies } = manifest;
  const { _hasShrinkwrap: otherSpelling, hasShrinkwrap } = locked;
  const bundled = bundleDependencies ?? bundledDependencies ?? [];
  const hasBundled = bundled === true || Object.keys(bundled).length > EMPTY_LENGTH;
  return hasBundled || [published, hasShrinkwrap, otherSpelling].some(Boolean);
};

/**
 * Finds out why npm audit cannot judge the entry of an external package. It asks about the name and the version that the entry states, while the installation takes the package from the address in the field resolved. So the entry has to state what the registry states.
 * @param {string} location - The key of the entry: the folder it is installed in.
 * @param {LockedPackage} locked - The entry.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<string[]>} The reason; none when npm audit can judge the entry.
 */
const objectionsTo = async (location, locked, registry) => {
  const name = locked.name ?? location.split(PACKAGE_FOLDER).at(LAST) ?? "";
  const { manifest, status } = await askRegistry(name, String(locked.version), registry);
  if (!manifest) {
    return [`  ${location}: the registry answers ${status} for this name and version`];
  }
  if (manifest.name !== name || manifest.version !== locked.version) {
    return [`  ${location}: the registry calls it ${manifest.name} ${manifest.version}`];
  }
  if (manifest.dist.tarball !== locked.resolved) {
    return [`  ${location}: the registry has it at ${manifest.dist.tarball}`];
  }
  return hasPackages(locked, manifest) ? [`  ${location}: it brings other packages with it`] : [];
};

/**
 * Reads a file with JSON.
 * @param {string} file - Its path.
 * @returns {Promise<unknown>} Its content.
 */
const readJson = async (file) => JSON.parse(await readFile(file, "utf8"));

/**
 * Prepares the entries of a lock file for npm audit. It asks about no package that a link leads to, so it gets no link. Then it would also ask about our own packages, to which these links lead, unless they have no version.
 * @param {Readonly<Record<string, LockedPackage>>} packages - The entries.
 * @returns {{ readonly external: readonly [string, LockedPackage][], readonly packages: Readonly<Record<string, LockedPackage>> }} The entries of the external packages, and all of them.
 */
const withoutLinks = (packages) => {
  const entries = Object.entries(packages).filter(([, { link }]) => !(link ?? false));
  const external = entries.filter(([location]) => location.includes(PACKAGE_FOLDER));
  const prepared = entries.map(([location, locked]) => {
    const isExternal = location.includes(PACKAGE_FOLDER);
    return /** @type {const} */ ([location, isExternal ? locked : { ...locked, version: "" }]);
  });
  return { external, packages: Object.fromEntries(prepared) };
};

/**
 * Reads a lock file and makes sure that npm audit can judge it.
 * @param {string} file - The path of the lock file. The package.json of its project is in the same folder.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<{ readonly length: number, readonly lockFile: LockFile }>} The number of the external packages, and the content for npm audit.
 * @throws {Error} When a file cannot be read, the registry does not answer, or npm audit cannot judge a package.
 */
const readLockFile = async (file, registry) => {
  const lockFile = /** @type {LockFile} */ (await readJson(file));
  const project = /** @type {Project} */ (
    await readJson(path.join(path.dirname(file), "package.json"))
  );
  if (!lockFile.packages) {
    throw new Error("The lock file has no field packages. npm 7 and newer write it.");
  }
  const { external, packages } = withoutLinks(lockFile.packages);
  const objections = await Promise.all(
    external.map(async ([location, locked]) => objectionsTo(location, locked, registry)),
  );
  const lines = [...remoteDependencies(project), ...objections.flat()];
  if (lines.length > EMPTY_LENGTH) {
    throw new Error(`npm audit cannot judge these packages:\n${lines.join("\n")}`);
  }
  return { length: external.length, lockFile: { ...lockFile, packages } };
};

export { PACKAGE_FOLDER, readLockFile, trackedLockFiles };
