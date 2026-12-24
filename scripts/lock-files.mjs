// Finds the lock files of npm in the repository and compares their entries with the registry, for scripts/audit.mjs: npm audit judges what an entry states, and the installation can bring something else.
import {
  EMPTY_LENGTH,
  LOCK_FILES,
  NPM_SETTINGS_FILE,
  REGISTRY_TIMEOUT,
  SUCCESS,
} from "./settings.mjs";
import { decode } from "./git-objects.mjs";
import { findReplacedPackages } from "./installed-packages.mjs";
import { inspect } from "node:util";
import path from "node:path";
import { readFile } from "node:fs/promises";
import { runCapturedBytes } from "./child-process.mjs";

/**
 * An entry of a lock file: a package, or a link to a folder. npm accepts every value that JavaScript takes for true as the value of link and of both spellings of hasShrinkwrap.
 * @typedef {{ readonly _hasShrinkwrap?: unknown, readonly hasShrinkwrap?: unknown, readonly integrity?: string, readonly link?: boolean, readonly name?: string, readonly resolved?: string, readonly version?: string }} LockedPackage
 */

/**
 * The content of a lock file, as far as it is read here. A lock file of npm 6 has no packages.
 * @typedef {{ readonly packages?: Readonly<Record<string, LockedPackage>> }} LockFile
 */

/**
 * The entries of a lock file: those of the external packages, the folders of our own packages, and all entries for npm audit.
 * @typedef {{ readonly external: readonly (readonly [string, LockedPackage])[], readonly own: readonly string[], readonly packages: Readonly<Record<string, LockedPackage>> }} Entries
 */

/**
 * What the registry says about a version of a package. The registry sends the packages that it contains in one of two spellings, as its author wrote it.
 * @typedef {{ readonly _hasShrinkwrap?: unknown, readonly bundleDependencies?: unknown, readonly bundledDependencies?: unknown, readonly dist: { readonly integrity?: string, readonly tarball: string }, readonly name: string, readonly version: string }} Manifest
 */

/**
 * The answer of the registry about a version: its status, and what it says when it knows the version.
 * @typedef {{ readonly manifest?: Manifest, readonly status: number }} Answer
 */

/**
 * The registry: its address, and the question about one version of a package.
 * @typedef {{ readonly address: string, readonly ask: (name: string, version: string) => Promise<Answer> }} Registry
 */

// The folder that npm installs packages into, also inside a package.
const PACKAGE_FOLDER = "node_modules/";
const FIRST = 0;
const LAST = -1;
const ONE_SPELLING = 1;
// The registry of npm answers so when it does not know the version, or when the version is no version. Every other error says nothing about the package.
const UNKNOWN_VERSION = /^40[45]$/u;
// The names of the files that decide what npm installs.
const PACKAGE_FILES = new Set([...LOCK_FILES, "package.json", NPM_SETTINGS_FILE]);

// The characters that every file system takes for themselves, apart from the case of the letters, and a name that does not end with a period. Which other characters a file system takes for the same differs, so no list of our own could name them all.
const PORTABLE_PATH = /^(?:[\w.@()[\]+-]*[\w@()[\]+-](?:\/|$))+$/u;

/**
 * Finds the paths that another computer, such as one with macOS or Windows, can take for the path of another file: npm installs something else there than on the computer of the check.
 * @param {readonly string[]} files - The paths that Git tracks.
 * @returns {string[]} The paths.
 */
const findAmbiguousPaths = (files) => {
  const folders = files.flatMap((file) => {
    const ends = file.matchAll(/\//gu);
    return ends.map(({ index }) => file.slice(FIRST, index)).toArray();
  });
  const paths = new Set(Iterator.concat(files, folders));
  const spellings = Map.groupBy(paths, (file) => file.toLowerCase()).values();
  const equal = spellings.filter(({ length }) => length > ONE_SPELLING).toArray();
  const unclear = files.filter((file) => {
    const name = path.posix.basename(file);
    const isMisspelled = PACKAGE_FILES.has(name.toLowerCase()) && !PACKAGE_FILES.has(name);
    return isMisspelled || !PORTABLE_PATH.test(file);
  });
  return [unclear, ...equal].flat();
};

/**
 * The lock files that Git tracks.
 * @param {string} root - The checkout.
 * @returns {Promise<string[]>} Their paths, relative to the checkout.
 * @throws {Error} When there is none, a path is ambiguous, or Git fails.
 */
const trackedLockFiles = async (root) => {
  const { errors, output, status } = await runCapturedBytes("git", ["ls-files", "-z"], {
    directory: root,
  });
  const files = decode(output).split("\0").filter(Boolean);
  const ambiguous = findAmbiguousPaths(files);
  if (ambiguous.length > EMPTY_LENGTH) {
    const reason = "Another computer can take these paths for others";
    throw new Error(`${reason}: ${ambiguous.join(", ")}`);
  }
  const found = files.filter((file) => LOCK_FILES.includes(path.posix.basename(file)));
  if (status !== SUCCESS || found.length === EMPTY_LENGTH) {
    throw new Error(`Git names no lock file: ${errors}`);
  }
  return found;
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
  if (UNKNOWN_VERSION.test(String(status))) {
    return { status };
  }
  const answer = await response.text();
  const manifest = /** @type {Manifest} */ (response.ok ? JSON.parse(answer) : {});
  if (!Object.hasOwn(manifest, "dist")) {
    throw new Error(`The registry answers ${status}: ${answer}`);
  }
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
 * Prepares the questions to the registry. Several lock files have the same packages, and each question is asked once.
 * @param {string} address - The address of the registry.
 * @returns {Registry} The registry.
 */
const connectTo = (address) => {
  /**
   * The answers, by the question.
   * @type {Map<string, Promise<Answer>>}
   */
  const answers = new Map();
  return {
    address,
    ask: async (name, version) => {
      const question = JSON.stringify([name, version]);
      return answers.getOrInsertComputed(question, async () => askRegistry(name, version, address));
    },
  };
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
 * @param {Registry} registry - The registry.
 * @returns {Promise<string[]>} The reason; none when npm audit can judge the entry.
 */
const objectionsTo = async (location, locked, registry) => {
  const name = locked.name ?? location.split(PACKAGE_FOLDER).at(LAST) ?? "";
  const { manifest, status } = await registry.ask(name, String(locked.version));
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
  return { external, own: [...own], packages: Object.fromEntries(prepared) };
};

/**
 * Reads a file with JSON.
 * @param {string} file - Its path.
 * @returns {Promise<unknown>} Its content.
 */
const readJson = async (file) => JSON.parse(await readFile(file, "utf8"));

/**
 * Makes sure that the package.json of each of our own packages can be read. For a missing one npm takes what the lock file states, and says nothing.
 * @param {string} directory - The folder of the lock file.
 * @param {Entries} entries - Its entries.
 * @returns {Promise<void>} When it is sure.
 * @throws {Error} When one cannot be read.
 */
const readOwnPackages = async (directory, { own }) => {
  await Promise.all(
    own.map(async (location) => readJson(path.resolve(directory, location, "package.json"))),
  );
};

/**
 * Finds out why npm audit cannot judge the external packages.
 * @param {Entries} entries - The entries of the lock file.
 * @param {Registry} registry - The registry.
 * @returns {Promise<string[]>} The reasons; none when npm audit can judge them.
 * @throws {Error} When the registry gives no usable answer.
 */
const findObjections = async ({ external }, registry) => {
  const objections = await Promise.all(
    external.map(async ([location, locked]) => objectionsTo(location, locked, registry)),
  );
  return objections.flat();
};

/**
 * Reads a lock file and makes sure that npm audit can judge it.
 * @param {string} file - The path of the lock file. The package.json of its project is in the same folder.
 * @param {Registry} registry - The registry.
 * @returns {Promise<{ readonly length: number, readonly lockFile: LockFile }>} The number of the external packages, and the content for npm audit.
 * @throws {Error} When a file cannot be read, the registry gives no usable answer, or npm audit cannot judge a package.
 */
const readLockFile = async (file, registry) => {
  const lockFile = /** @type {LockFile} */ (await readJson(file));
  if (!lockFile.packages) {
    throw new Error("The lock file has no field packages. npm 7 and newer write it.");
  }
  const entries = sortEntries(lockFile.packages);
  await readOwnPackages(path.dirname(file), entries);
  const objections = await findObjections(entries, registry);
  // The program npm gives up at an entry that makes no sense, and does not name it.
  const lines =
    objections.length > EMPTY_LENGTH
      ? objections
      : await findReplacedPackages(path.dirname(file), lockFile.packages, registry.address);
  if (lines.length > EMPTY_LENGTH) {
    throw new Error(`npm audit cannot judge these packages:\n${lines.join("\n")}`);
  }
  return { length: entries.external.length, lockFile: { ...lockFile, packages: entries.packages } };
};

export { PACKAGE_FOLDER, connectTo, readLockFile, trackedLockFiles };
