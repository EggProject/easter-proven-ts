// Compares a lock file with what the command `npm ci` installs, for scripts/lock-files.mjs. npm itself works it out: the program npm brings Arborist with it, the part that decides what an installation puts where. It is asked here in the same way as by that command, and stops before anything is installed. It gets nothing that does not come from the registry: npm runs the installation scripts of a repository as soon as it reads what the repository contains.
import { EMPTY_LENGTH, NPM_SETTINGS_FILE, OLDEST_NPM, REGISTRY_TIMEOUT } from "./settings.mjs";
import { findOtherReadings, placeOf } from "./sources.mjs";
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
 * What a package asks for: who asks, for which name and which source, whether it gets it, the source that the package.json states when the field overrides replaces it, another source that the package accepts, and the field that asks.
 * @typedef {{ readonly accept?: string, readonly from: Installed, readonly name: string, readonly rawSpec: string, readonly spec: string, readonly type: string, readonly valid: boolean }} Edge
 */

/**
 * An error of npm. When npm cannot get a package, it names what is asked for, unless the message says it, and the folder of the package that asks.
 * @typedef {{ readonly message: string, readonly package?: string, readonly requiredBy?: string }} Failure
 */

/**
 * A package that npm installs, what asks for it, and what it asks for. The errors say why npm cannot get it: npm goes on without an optional package.
 * @typedef {{ readonly edgesIn: Collection<Edge>, readonly edgesOut: Collection<Edge>, readonly errors: readonly Failure[], readonly location: string }} Installed
 */

/**
 * Everything that npm installs, and the lock file that it would write for it.
 * @typedef {{ readonly inventory: Collection<Installed> & { readonly get: (location: string) => Installed | undefined }, readonly meta: { readonly commit: () => unknown, readonly data: { readonly packages: Packages } }, readonly package: { readonly overrides?: import("./sources.mjs").Overrides } }} Tree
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

// The result of a comparison of two equal texts.
const SAME = 0;
// The option of npm that allows no package of a kind.
const NOWHERE = "none";

/**
 * What the registry told npm about packages. npm deletes the entry of a question that fails.
 * @augments {Map<string, Answer>}
 */
class Answers extends Map {
  /**
   * The questions that failed.
   * @type {string[]}
   */
  failed = [];

  /**
   * Notes a question that failed.
   * @param {string} question - The question.
   * @returns {boolean} Whether it had an answer.
   */
  delete(question) {
    this.failed.push(question);
    return super.delete(question);
  }
}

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
    const reason = "does not know all options that keep it from fetching repositories";
    throw new Error(`npm ${version} ${reason}. Install npm ${OLDEST_NPM} or a newer one.`);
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
 * Describes what a package is and where it comes from. As each entry of the lock file states what the registry states, the address alone decides; the other fields say in the report which package it is. The folders of our own packages are not described: npm reads their package.json, which openCheckout makes sure of, and not what the lock file repeats of it.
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
 * Says whether the next installation can get what npm did not get now.
 * @param {Source} source - What is asked for.
 * @param {readonly Answer[]} answers - What the registry told npm.
 * @param {Npm["pick"]} pick - Finds the version in the answer as npm does, and throws when there is none.
 * @returns {boolean} Whether it can: from outside of the registry, or when a version that fits is published. Without an answer npm has not asked, because each question that failed is an error before.
 */
const isDoubtful = ({ fetchSpec, name, registry }, answers, pick) => {
  const answer = answers.find((other) => other.name === name);
  if (registry !== true || !answer) {
    return registry !== true;
  }
  try {
    pick(answer, fetchSpec);
    return false;
  } catch {
    return true;
  }
};

/**
 * Finds what a package asks for and does not have, although npm goes on without a word. This happens when another package stands in the place of a peer dependency.
 * @param {Tree} tree - What npm installs.
 * @param {readonly Answer[]} answers - What the registry told npm.
 * @param {Npm} npm - The parts of npm.
 * @returns {string[]} A line about each that the next installation can get.
 */
const findDoubts = ({ inventory }, answers, { parser, pick }) => {
  const edges = inventory.values().flatMap(({ edgesOut }) => edgesOut.values());
  const doubts = edges.filter(({ name, spec, valid }) => {
    const source = parser(name, spec);
    return !valid && isDoubtful(source.subSpec ?? source, answers, pick);
  });
  return doubts
    .map(({ from, spec }) => `  npm installs without "${spec}" from ${placeOf(from.location)}`)
    .toArray();
};

/**
 * Makes sure that npm got everything that it asked for. It goes on without an optional package, and without a word when another package stands in the place of a peer dependency; the next installation can get both.
 * @param {Tree} tree - What npm installs.
 * @param {readonly string[]} failed - Its questions to the registry that failed.
 * @throws {Error} When npm did not get something.
 */
const refuseFailures = ({ inventory }, failed) => {
  const failures = inventory.values().flatMap(({ errors }) => errors);
  const failure = failures.find(Boolean);
  if (failure) {
    throw explain(failure);
  }
  if (failed.length === EMPTY_LENGTH) {
    return;
  }
  const reason = "The registry gave npm no usable answer. Run the check again. The questions";
  throw new Error(`${reason}: ${failed.join(", ")}`);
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
  const answers = new Answers();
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
    refuseFailures(tree, answers.failed);
    const doubts = findDoubts(tree, answers.values().toArray(), npm);
    return [...findOtherReadings(tree), ...compare(tree, packages), ...doubts];
  });
};

export { findReplacedPackages };
