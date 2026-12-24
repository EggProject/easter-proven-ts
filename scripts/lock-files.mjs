// Finds the lock files of npm in the repository and compares their entries with the registry, for scripts/audit.mjs: npm audit judges what an entry states, and the installation can bring something else.
import { EMPTY_LENGTH, LOCK_FILES, REGISTRY_TIMEOUT, SUCCESS } from "./settings.mjs";
import { decode } from "./git-objects.mjs";
import { foreignSourcesIn } from "./package-sources.mjs";
import { inspect } from "node:util";
import path from "node:path";
import { readFile } from "node:fs/promises";
import { runCapturedBytes } from "./child-process.mjs";

/**
 * What states dependencies.
 * @typedef {import("./package-sources.mjs").Dependent} Dependent
 */

/**
 * An entry of a lock file: a package, or a link to a folder. npm accepts every value that JavaScript takes for true as the value of link and of both spellings of hasShrinkwrap.
 * @typedef {Dependent & { readonly _hasShrinkwrap?: unknown, readonly hasShrinkwrap?: unknown, readonly integrity?: string, readonly link?: boolean, readonly name?: string, readonly resolved?: string, readonly version?: string }} LockedPackage
 */

/**
 * The content of a lock file, as far as it is read here. A lock file of npm 6 has no packages.
 * @typedef {{ readonly packages?: Readonly<Record<string, LockedPackage>> }} LockFile
 */

/**
 * The entries of a lock file: those of the external packages, the folders that the links lead to, the folders of our own packages, and all entries for npm audit.
 * @typedef {{ readonly external: readonly (readonly [string, LockedPackage])[], readonly links: readonly string[], readonly own: readonly string[], readonly packages: Readonly<Record<string, LockedPackage>> }} Entries
 */

/**
 * What the registry says about a version of a package. The registry sends the packages that it contains in one of two spellings, as its author wrote it.
 * @typedef {{ readonly _hasShrinkwrap?: unknown, readonly bundleDependencies?: unknown, readonly bundledDependencies?: unknown, readonly dist: { readonly integrity?: string, readonly tarball: string }, readonly name: string, readonly version: string }} Manifest
 */

/**
 * The answer of the registry about a version: its status, and what it says when it knows the version.
 * @typedef {{ readonly manifest?: Manifest, readonly status: number }} Answer
 */

// The folder that npm installs packages into, also inside a package.
const PACKAGE_FOLDER = "node_modules/";
const LAST = -1;
// These answers say nothing about the package: too many questions, or an error of the registry.
const UNUSABLE_STATUS = /^(?:429|5\d\d)$/u;

/**
 * The lock files that Git tracks.
 * @param {string} root - The checkout.
 * @returns {Promise<string[]>} Their paths, relative to the checkout.
 * @throws {Error} When there is none, or Git fails.
 */
const trackedLockFiles = async (root) => {
  // A computer whose file system ignores the case of letters takes NPM-SHRINKWRAP.JSON for a lock file.
  const patterns = LOCK_FILES.map((name) => `:(top,glob,icase)**/${name}`);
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
 * Fetches what the registry says about one version of a package.
 * @param {string} address - The address of the version.
 * @returns {Promise<Answer>} The answer.
 * @throws {Error} When the answer does not come, cannot be read, or says nothing about the package.
 */
const fetchManifest = async (address) => {
  const response = await fetch(address, { signal: AbortSignal.timeout(REGISTRY_TIMEOUT) });
  const { status } = response;
  if (UNUSABLE_STATUS.test(String(status))) {
    throw new Error(`The registry answers ${status}.`);
  }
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
 * Compares the entry of a package with what the registry says about it.
 * @param {string} name - The name that the entry states.
 * @param {LockedPackage} locked - The entry.
 * @param {Manifest} manifest - What the registry says.
 * @returns {string[]} The first difference that lets npm install something else than npm audit asks about; none when there is no such difference.
 */
const differencesOf = (name, locked, manifest) => {
  const { integrity, tarball } = manifest.dist;
  if (manifest.name !== name || manifest.version !== locked.version) {
    return [`the registry calls it ${manifest.name} ${manifest.version}`];
  }
  if (tarball !== locked.resolved) {
    return [`the registry has it at ${tarball}`];
  }
  if (integrity !== locked.integrity) {
    return [`the registry states the digest ${integrity}`];
  }
  return hasPackages(locked, manifest) ? ["it brings other packages with it"] : [];
};

/**
 * Finds out why npm audit cannot judge the entry of an external package. It asks about the name and the version that the entry states, while the installation takes the package from the cache by the digest in the field integrity, or else from the address in the field resolved. So the entry has to state what the registry states.
 * @param {string} location - The key of the entry: the folder it is installed in.
 * @param {LockedPackage} locked - The entry.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<string[]>} The reason; none when npm audit can judge the entry.
 */
const objectionsTo = async (location, locked, registry) => {
  const name = locked.name ?? location.split(PACKAGE_FOLDER).at(LAST) ?? "";
  const { manifest, status } = await askRegistry(name, String(locked.version), registry);
  const reasons = manifest
    ? differencesOf(name, locked, manifest)
    : [`the registry answers ${status} for this name and version`];
  return reasons.map((reason) => `  ${location}: ${reason}`);
};

/**
 * Prepares the entries of a lock file for npm audit. It asks about no package that a link leads to, so it gets no link. Then it would also ask about our own packages, to which these links lead, unless they have no version.
 * @param {Readonly<Record<string, LockedPackage>>} packages - The entries.
 * @returns {Entries} The sorted entries.
 */
const sortEntries = (packages) => {
  const all = Object.entries(packages);
  const links = all.flatMap(([, { link, resolved = "" }]) => ((link ?? false) ? [resolved] : []));
  const entries = all.filter(([, { link }]) => !(link ?? false));
  const external = entries.filter(([location]) => location.includes(PACKAGE_FOLDER));
  // The program npm reads the package.json of each folder that a link leads to, whatever the path of the folder is.
  const own = new Set(["", ...links]);
  const prepared = entries.map(([location, locked]) => {
    const isExternal = location.includes(PACKAGE_FOLDER);
    return /** @type {const} */ ([location, isExternal ? locked : { ...locked, version: "" }]);
  });
  return { external, links, own: [...own], packages: Object.fromEntries(prepared) };
};

/**
 * Reads a file with JSON.
 * @param {string} file - Its path.
 * @returns {Promise<unknown>} Its content.
 */
const readJson = async (file) => JSON.parse(await readFile(file, "utf8"));

/**
 * Finds the dependencies that npm installs from another place than the registry. Both the package.json of each of our own packages and the entries of the lock file can state such a place.
 * @param {string} directory - The folder of the lock file.
 * @param {Entries} entries - Its entries.
 * @returns {Promise<string[]>} The reasons why npm audit cannot judge them.
 * @throws {Error} When a package.json cannot be read.
 */
const findForeignSources = async (directory, { links, own, packages }) => {
  const linkedFolders = links.map((link) => path.resolve(directory, link));
  const projects = await Promise.all(
    own.map(async (location) => {
      const statedBy = path.join(location, "package.json");
      const dependent = /** @type {Dependent} */ (await readJson(path.join(directory, statedBy)));
      return { dependent, folder: path.resolve(directory, location), statedBy };
    }),
  );
  const locked = Object.entries(packages).map(([location, dependent]) => {
    const statedBy = `the entry "${location}" of the lock file`;
    return { dependent, folder: path.resolve(directory, location), statedBy };
  });
  return [...projects, ...locked].flatMap((statement) =>
    foreignSourcesIn(statement, linkedFolders),
  );
};

/**
 * Finds out why npm audit cannot judge a lock file.
 * @param {string} directory - The folder of the lock file.
 * @param {Entries} entries - Its entries.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<string[]>} The reasons; none when npm audit can judge it.
 * @throws {Error} When a package.json cannot be read, or the registry gives no usable answer.
 */
const findObjections = async (directory, entries, registry) => {
  const objections = await Promise.all([
    findForeignSources(directory, entries),
    ...entries.external.map(async ([location, locked]) => objectionsTo(location, locked, registry)),
  ]);
  return objections.flat();
};

/**
 * Reads a lock file and makes sure that npm audit can judge it.
 * @param {string} file - The path of the lock file. The package.json of its project is in the same folder.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<{ readonly length: number, readonly lockFile: LockFile }>} The number of the external packages, and the content for npm audit.
 * @throws {Error} When a file cannot be read, the registry gives no usable answer, or npm audit cannot judge a package.
 */
const readLockFile = async (file, registry) => {
  const lockFile = /** @type {LockFile} */ (await readJson(file));
  if (!lockFile.packages) {
    throw new Error("The lock file has no field packages. npm 7 and newer write it.");
  }
  const entries = sortEntries(lockFile.packages);
  const lines = await findObjections(path.dirname(file), entries, registry);
  if (lines.length > EMPTY_LENGTH) {
    throw new Error(`npm audit cannot judge these packages:\n${lines.join("\n")}`);
  }
  return { length: entries.external.length, lockFile: { ...lockFile, packages: entries.packages } };
};

export { PACKAGE_FOLDER, readLockFile, trackedLockFiles };
