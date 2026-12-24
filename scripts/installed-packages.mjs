// Compares a lock file with what the command `npm ci` installs, for scripts/lock-files.mjs. npm itself works it out: the program npm brings Arborist with it, the part that decides what an installation puts where. It is asked here in the same way as by that command, and stops before anything is installed. It gets nothing that does not come from the registry: npm runs the installation scripts of a repository as soon as it reads what the repository contains.
import { NPM_SETTINGS_FILE, OLDEST_NPM, REGISTRY_TIMEOUT } from "./settings.mjs";
import { readdir, realpath } from "node:fs/promises";
import { runNpm, withEmptyDirectory } from "./npm-program.mjs";
import { createRequire } from "node:module";
import path from "node:path";

/**
 * The entries of a lock file, by the folder that each package is installed in.
 * @typedef {Readonly<Record<string, import("./lock-files.mjs").LockedPackage>>} Packages
 */

/**
 * The part that is used here of the maps and sets of npm.
 * @template Value - What is in it.
 * @typedef {{ readonly values: () => IteratorObject<Value> }} Collection
 */

/**
 * What a package asks for: who asks, for which name and which source, and whether it gets it.
 * @typedef {{ readonly from: Installed, readonly name: string, readonly spec: string, readonly type: string, readonly valid: boolean }} Edge
 */

/**
 * An error of npm. When npm cannot get a package, it names what is asked for, unless the message says it, and the folder of the package that asks.
 * @typedef {{ readonly message: string, readonly package?: string, readonly requiredBy?: string }} Failure
 */

/**
 * A package that npm installs, what asks for it, and what it asks for. The errors say why npm cannot get it: npm goes on without an optional package.
 * @typedef {{ readonly edgesIn: Collection<Edge>, readonly edgesOut: Collection<Edge>, readonly errors: readonly Failure[], readonly isDescendantOf: (tree: Tree) => boolean, readonly location: string }} Installed
 */

/**
 * Everything that npm installs, and the lock file that it would write for it.
 * @typedef {{ readonly inventory: Collection<Installed> & { readonly get: (location: string) => Installed | undefined }, readonly meta: { readonly commit: () => unknown, readonly data: { readonly packages: Packages } } }} Tree
 */

/**
 * What a package asks for: a package, the versions of it, and whether it comes from the registry.
 * @typedef {{ readonly fetchSpec: string, readonly name: string, readonly registry?: boolean }} Source
 */

/**
 * Reads what a package asks for, by the name and the source. An alias asks for another package, its subSpec.
 * @typedef {(name: string, spec: string) => Source & { readonly subSpec?: Source }} Parser
 */

/**
 * What the registry says about all versions of a package.
 * @typedef {{ readonly name: string }} Answer
 */

/**
 * The parts of npm that are used here.
 * @typedef {{ readonly Arborist: new (options: object) => { readonly buildIdealTree: () => Promise<Tree> }, readonly parser: Parser, readonly pick: (answer: Answer, versions: string) => unknown }} Npm
 */

// The program npm leaves the place of such a dependency as the lock file has it, and asks for nothing.
const OPTIONAL_PEER = "peerOptional";
// The result of a comparison of two equal texts.
const SAME = 0;
// The option of npm that allows no package of a kind.
const NOWHERE = "none";

/**
 * Finds the npm that the computer has, the same one that an installation runs.
 * @returns {Promise<string>} Its folder.
 * @throws {Error} When npm does not say where it is.
 */
const findNpm = async () => {
  const { errors, output } = await withEmptyDirectory(async (directory) =>
    runNpm(directory, ["root", "--global"]),
  );
  const folder = output.trim();
  if (!path.isAbsolute(folder)) {
    throw new Error(`npm does not say where it is installed. It printed:\n${output}${errors}`);
  }
  return path.join(folder, "npm");
};

/**
 * Loads the parts of npm.
 * @returns {Promise<Npm>} The parts.
 * @throws {Error} When npm does not have them, or is too old.
 */
const loadNpm = async () => {
  const load = createRequire(path.join(await findNpm(), "package.json"));
  const { version } = /** @type {{ readonly version: string }} */ (load("./package.json"));
  if (version.localeCompare(OLDEST_NPM, "en", { numeric: true }) < SAME) {
    const danger = "can fetch a repository and run the scripts in it";
    throw new Error(`npm ${version} ${danger}. Install npm ${OLDEST_NPM} or a newer one.`);
  }
  const Arborist = /** @type {Npm["Arborist"]} */ (load("@npmcli/arborist"));
  const { resolve } = /** @type {{ readonly resolve: Parser }} */ (load("npm-package-arg"));
  const pick = /** @type {Npm["pick"]} */ (load("npm-pick-manifest"));
  return { Arborist, parser: resolve, pick };
};

/**
 * The parts of npm, loaded for the first lock file and used for all of them.
 * @type {Map<string, Promise<Npm>>}
 */
const loaded = new Map();

/**
 * Makes sure that the installation has the settings that this program has.
 * @param {string} directory - The folder of the lock file.
 * @returns {Promise<void>} When it is sure.
 * @throws {Error} When the folder has settings of npm.
 */
const refuseSettings = async (directory) => {
  const files = await readdir(directory);
  if (files.includes(NPM_SETTINGS_FILE)) {
    throw new Error(
      `The folder has the file ${NPM_SETTINGS_FILE}. A setting in it can change what npm installs, so none is allowed.`,
    );
  }
};

/**
 * Names a package that asks for another one.
 * @param {string} location - The folder that it is installed in.
 * @returns {string} The name.
 */
const placeOf = (location) => (["", "."].includes(location) ? "the root project" : location);

/**
 * Says what npm cannot do.
 * @param {Failure} failure - The error of npm.
 * @returns {Error} The error, with the package that asks when npm cannot get what it asks for.
 */
const explain = (failure) => {
  const { message, package: asked = "", requiredBy = "" } = failure;
  const reason = Object.hasOwn(failure, "requiredBy")
    ? `npm cannot get what ${placeOf(requiredBy)} asks for. When the registry did not answer, run the check again. The cause: ${message} ${asked}`
    : `npm cannot work out what it installs: ${message}`;
  return new Error(reason, { cause: failure });
};

/**
 * Lets npm work out what it installs.
 * @param {InstanceType<Npm["Arborist"]>} arborist - The part of npm that does it.
 * @returns {Promise<Tree>} What it installs.
 * @throws {Error} When npm cannot do it.
 */
const buildTree = async (arborist) => {
  try {
    return await arborist.buildIdealTree();
  } catch (error) {
    throw explain(/** @type {Failure} */ (error));
  }
};

/**
 * Describes what a package is and where it comes from. As each entry of the lock file states what the registry states, the address alone decides; the other fields say in the report which package it is. The folders of our own packages are not described, because the lock file has nothing in them.
 * @param {string} location - The folder that it is installed in.
 * @param {Packages} packages - The packages.
 * @returns {string} The text.
 */
const describe = (location, packages) => {
  if (!Object.hasOwn(packages, location)) {
    return "nothing";
  }
  const { integrity, link, name, resolved, version } = packages[location] ?? {};
  const isOwn = !location.includes("node_modules/");
  return isOwn ? "a folder" : JSON.stringify({ integrity, link, name, resolved, version });
};

/**
 * Compares the lock file with what npm installs.
 * @param {Tree} tree - What npm installs.
 * @param {Packages} packages - The entries of the lock file.
 * @returns {string[]} A line about each difference, with what asks for the package.
 */
const compare = ({ inventory, meta }, packages) => {
  meta.commit();
  const installed = meta.data.packages;
  const locations = new Set(Object.keys({ ...packages, ...installed }));
  return [...locations].flatMap((location) => {
    const [locked, other] = [describe(location, packages), describe(location, installed)];
    const edges = inventory.get(location)?.edgesIn.values().toArray() ?? [];
    const sources = edges.map(({ from, spec }) => `"${spec}" from ${placeOf(from.location)}`);
    const line = `  ${location}: the lock file has ${locked}, and npm installs ${other}`;
    const lines = [[line, ...sources].join(", because of ")];
    return locked === other ? [] : lines;
  });
};

/**
 * Says whether npm got what a package asks for.
 * @param {Source} source - What is asked for.
 * @param {readonly Answer[]} answers - What the registry told npm.
 * @param {Npm["pick"]} pick - Finds the version in the answer as npm does, and throws when there is none.
 * @returns {boolean} Whether npm got it.
 */
const isReceived = ({ fetchSpec, name, registry }, answers, pick) => {
  const answer = answers.find((other) => other.name === name);
  if (registry !== true || !answer) {
    return false;
  }
  try {
    pick(answer, fetchSpec);
    return true;
  } catch {
    return false;
  }
};

/**
 * Finds the peer dependencies that npm could not get, when another package stands in their place: npm goes on without a word, and the next installation can get them. A folder outside of the project is left out, because npm installs nothing for it.
 * @param {Tree} tree - What npm installs.
 * @param {readonly Answer[]} answers - What the registry told npm.
 * @param {Npm} npm - The parts of npm.
 * @returns {string[]} A line about each.
 */
const findDoubts = (tree, answers, { parser, pick }) => {
  const edges = tree.inventory.values().flatMap(({ edgesOut }) => edgesOut.values());
  const lost = edges.filter(
    ({ from, type, valid }) => !valid && type !== OPTIONAL_PEER && from.isDescendantOf(tree),
  );
  const doubts = lost.filter(({ name, spec }) => {
    const source = parser(name, spec);
    return !isReceived(source.subSpec ?? source, answers, pick);
  });
  return doubts
    .map(({ from, spec }) => `  npm installs without "${spec}" from ${placeOf(from.location)}`)
    .toArray();
};

/**
 * Finds the packages that npm installs from elsewhere than their entries in the lock file state.
 * @param {string} directory - The folder of the lock file.
 * @param {Packages} packages - The entries of the lock file.
 * @param {string} registry - The address of the registry.
 * @returns {Promise<string[]>} A line about each of them.
 * @throws {Error} When the folder has settings of npm, or npm cannot install the packages.
 */
const findReplacedPackages = async (directory, packages, registry) => {
  await refuseSettings(directory);
  const npm = await loaded.getOrInsertComputed("npm", loadNpm);
  /**
   * What the registry told npm about packages. npm keeps only its answers here, no failure.
   * @type {Map<string, Answer>}
   */
  const answers = new Map();
  return withEmptyDirectory(async (cache) => {
    const arborist = new npm.Arborist({
      allowFile: NOWHERE,
      allowGit: NOWHERE,
      allowRemote: NOWHERE,
      cache,
      packageLock: true,
      packumentCache: answers,
      path: await realpath(directory),
      registry,
      retry: { retries: 0 },
      save: false,
      timeout: REGISTRY_TIMEOUT,
    });
    const tree = await buildTree(arborist);
    const failures = tree.inventory.values().flatMap(({ errors }) => errors);
    const failure = failures.find(Boolean);
    // The program npm goes on without an optional package, and the next installation can get it.
    if (failure) {
      throw explain(failure);
    }
    return [...compare(tree, packages), ...findDoubts(tree, answers.values().toArray(), npm)];
  });
};

export { findReplacedPackages };
