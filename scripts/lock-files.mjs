// Compares the entries of a lock file of npm with the registry, for scripts/audit.mjs: npm audit judges what an entry states, and the installation can bring something else.
import { EMPTY_LENGTH, REGISTRY_TIMEOUT } from "./settings.mjs";
import { findOwnDifferences, readOwnPackages } from "./own-packages.mjs";
import { differencesOf } from "./entries.mjs";
import { findReplacedPackages } from "./installed-packages.mjs";
import { inspect } from "node:util";
import { npmParts } from "./npm-parts.mjs";
import path from "node:path";
import { refuseAmbiguousPaths } from "./tracked-files.mjs";

/**
 * An entry of a lock file: a package, or a link to a folder. npm accepts every value that JavaScript takes for true as the value of link.
 * @typedef {{ readonly integrity?: string, readonly link?: boolean, readonly name?: string, readonly resolved?: string, readonly version?: string, readonly workspaces?: unknown }} LockedPackage
 */

/**
 * The content of a lock file, as far as it is read here. A lock file of npm 6 has no packages.
 * @typedef {{ readonly lockfileVersion?: number, readonly packages?: Readonly<Record<string, LockedPackage>> }} LockFile
 */

/**
 * The entries of a lock file: those of the external packages, of the folders of our own packages and of the links to them, and all entries for npm audit.
 * @typedef {readonly (readonly [string, LockedPackage])[]} List
 * @typedef {{ readonly external: List, readonly links: List, readonly own: List, readonly packages: Readonly<Record<string, LockedPackage>> }} Entries
 */

/**
 * The answer of the registry about a version: its status, and what it says when it knows the version.
 * @typedef {{ readonly manifest?: Manifest, readonly status: number }} Answer
 * @typedef {import("./entries.mjs").Manifest} Manifest
 */

/**
 * The registry: its address, and the question about one version of a package.
 * @typedef {{ readonly address: string, readonly ask: (name: string, version: string) => Promise<Answer> }} Registry
 */

/**
 * Where the answers about a lock file come from: the folders with a lock file and the files of the checkout, and the registry.
 * @typedef {{ readonly lockFolders: readonly string[], readonly readJson: ReadJson, readonly registry: Registry }} Sources
 * @typedef {import("./tracked-files.mjs").ReadJson} ReadJson
 */

// The folder that npm installs packages into, also inside a package.
const PACKAGE_FOLDER = "node_modules/";
const LAST = -1;
// How the path of a folder outside of the project begins.
const OUTSIDE = "../";
// Where npm installs a package: in the project or in a folder of our own, also inside other packages.
const PLACE =
  /^(?:(?<folder>.+?)\/)??node_modules\/(?:@[^/]+\/)?[^/]+(?:\/node_modules\/(?:@[^/]+\/)?[^/]+)*$/u;
// The version of the lock file that npm writes since npm 9, and its fields. The older versions also have the field dependencies, which npm 6 reads and a newer one does not.
const LOCK_FILE_VERSION = 3;
const LOCK_FILE_FIELDS = new Set(["name", "version", "lockfileVersion", "requires", "packages"]);
// The registry of npm answers so when it does not know the version, or when the version is no version. Every other error says nothing about the package.
const UNKNOWN_VERSION = /^40[45]$/u;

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
 * Finds out why npm audit cannot judge the entry of an external package. It asks about the name and the version that the entry states, while the installation takes the package from the cache by the digest in the field integrity, or else from the address in the field resolved. So the entry has to state what the registry states.
 * @param {string} location - The key of the entry: the folder it is installed in.
 * @param {LockedPackage} locked - The entry.
 * @param {Registry} registry - The registry.
 * @returns {Promise<string[]>} The reason; none when npm audit can judge the entry.
 */
const objectionsTo = async (location, locked, registry) => {
  const folder = location.split(PACKAGE_FOLDER).at(LAST) ?? "";
  const { name = folder } = locked;
  const { manifest, status } = await registry.ask(name, String(locked.version));
  const npm = await npmParts();
  const reasons = manifest
    ? differencesOf({ folder, locked, name }, manifest, npm)
    : [`the registry answers ${status} for this name and version`];
  return reasons.map((reason) => `  ${location}: ${reason}`);
};

/**
 * Says whether npm installs a package into the folder that an entry names. It looks into the project and into each folder of our own, but not into one that is inside another one: it leaves out those packages, and says nothing.
 * @param {string} location - The key of the entry.
 * @param {readonly string[]} own - The folders of our own packages.
 * @returns {boolean} Whether it does.
 */
const isPlace = (location, own) => {
  const { folder = "" } = PLACE.exec(location)?.groups ?? { folder: location };
  const isInside = own.some((other) => folder.startsWith(`${other}/`));
  return own.includes(folder) && !folder.startsWith(OUTSIDE) && !isInside;
};

/**
 * Makes sure that every computer finds the packages of a lock file in the same folders, and that npm installs something there.
 * @param {readonly string[]} locations - The keys of the entries of external packages and of links.
 * @param {readonly string[]} own - The keys of the entries of our own packages.
 * @throws {Error} When it is not so.
 */
const refuseWrongFolders = (locations, own) => {
  const wrong = locations.filter((location) => !isPlace(location, own));
  if (wrong.length > EMPTY_LENGTH) {
    throw new Error(
      `npm installs packages only into the folder node_modules of the project and of each folder of our own that is inside the project and not inside another one of them. It installs nothing for these entries: ${wrong.join(", ")}`,
    );
  }
  refuseAmbiguousPaths(locations);
};

/**
 * Prepares the entries of a lock file for npm audit. The copy lies in another folder, from which a link can lead out of the topmost folder of the computer, and npm audit then fails, so it gets no link. Then it would also ask about our own packages, to which these links lead, unless they have no version.
 * @param {Readonly<Record<string, LockedPackage>>} packages - The entries.
 * @returns {Entries} The sorted entries.
 * @throws {Error} When npm installs nothing for an entry, or another computer can take the folder of a package for another one.
 */
const sortEntries = (packages) => {
  const all = Object.entries(packages);
  const links = all.filter(([, { link }]) => link ?? false);
  const entries = all.filter(([, { link }]) => !(link ?? false));
  const external = entries.filter(([location]) => location.includes(PACKAGE_FOLDER));
  const own = entries.filter(([location]) => !location.includes(PACKAGE_FOLDER));
  refuseWrongFolders(
    [...external, ...links].map(([location]) => location),
    own.map(([location]) => location),
  );
  const prepared = entries.map(([location, locked]) => {
    const isExternal = location.includes(PACKAGE_FOLDER);
    return /** @type {const} */ ([location, isExternal ? locked : { ...locked, version: "" }]);
  });
  return { external, links, own, packages: Object.fromEntries(prepared) };
};

/**
 * Finds out why npm audit cannot judge the lock file.
 * @param {string} directory - The folder of the lock file.
 * @param {Entries} entries - Its entries.
 * @param {Registry} registry - The registry.
 * @returns {Promise<string[]>} The reasons; none when npm audit can judge it.
 * @throws {Error} When the registry gives no usable answer, or npm cannot read a package.json.
 */
const findObjections = async (directory, entries, registry) => {
  const [own, ...external] = await Promise.all([
    findOwnDifferences(directory, entries),
    ...entries.external.map(async ([location, locked]) => objectionsTo(location, locked, registry)),
  ]);
  return [...external.flat(), ...own];
};

/**
 * Makes sure that a lock file has the form that npm 9 and newer write.
 * @param {LockFile} lockFile - The lock file.
 * @returns {Readonly<Record<string, LockedPackage>>} Its entries.
 * @throws {Error} When it has another form.
 */
const packagesOf = (lockFile) => {
  const others = Object.keys(lockFile).filter((field) => !LOCK_FILE_FIELDS.has(field));
  const { lockfileVersion, packages } = lockFile;
  if (!packages || lockfileVersion !== LOCK_FILE_VERSION || others.length > EMPTY_LENGTH) {
    const fields = [...LOCK_FILE_FIELDS].join(", ");
    throw new Error(
      `The lock file has to have the version ${LOCK_FILE_VERSION} and no other fields than ${fields}. Another version of npm reads other fields.`,
    );
  }
  return packages;
};

/**
 * Reads a lock file and makes sure that npm audit can judge it.
 * @param {string} file - The path of the lock file. The package.json of its project is in the same folder.
 * @param {Sources} sources - Where the answers about it come from.
 * @returns {Promise<{ readonly length: number, readonly lockFile: LockFile }>} The number of the external packages, and the content for npm audit.
 * @throws {Error} When a file cannot be read, the registry gives no usable answer, or npm audit cannot judge a package.
 */
const readLockFile = async (file, sources) => {
  const lockFile = /** @type {LockFile} */ (await sources.readJson(file));
  const packages = packagesOf(lockFile);
  const [directory, entries] = [path.dirname(file), sortEntries(packages)];
  await readOwnPackages(directory, entries, sources);
  const objections = await findObjections(directory, entries, sources.registry);
  // The program npm gives up at an entry that makes no sense, and does not name it.
  const lines =
    objections.length > EMPTY_LENGTH
      ? objections
      : await findReplacedPackages(directory, packages, sources.registry.address);
  if (lines.length > EMPTY_LENGTH) {
    throw new Error(`npm audit cannot judge these packages:\n${lines.join("\n")}`);
  }
  return { length: entries.external.length, lockFile: { ...lockFile, packages: entries.packages } };
};

export { PACKAGE_FOLDER, connectTo, readLockFile };
