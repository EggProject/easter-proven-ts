// Compares a lock file with what the command `npm ci` installs, for scripts/lock-files.mjs. npm itself works it out: the program npm brings Arborist with it, the part that decides what an installation puts where. It is asked here in the same way as by that command, and stops before anything is installed.
import { NPM_SETTINGS_FILE, REGISTRY_TIMEOUT } from "./settings.mjs";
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
 * What a package asks for: who asks, for which name and source, and whether npm takes the package that is there for it.
 * @typedef {{ readonly from: Installed, readonly name: string, readonly spec: string, readonly valid: boolean }} Edge
 */

/**
 * A package that npm installs, what it asks for, and what asks for it.
 * @typedef {{ readonly edgesIn: Collection<Edge>, readonly edgesOut: Collection<Edge>, readonly location: string }} Installed
 */

/**
 * Everything that npm installs, and the lock file that it would write for it.
 * @typedef {{ readonly inventory: Collection<Installed> & { readonly get: (location: string) => Installed | undefined }, readonly meta: { readonly commit: () => unknown, readonly data: { readonly packages: Packages } } }} Tree
 */

/**
 * Reads what a package asks for, by the name and the source. An alias asks for another package, its subSpec.
 * @typedef {(name: string, spec: string) => { readonly subSpec?: { readonly type: string }, readonly type: string }} Parser
 */

/**
 * The parts of npm that are used here.
 * @typedef {{ readonly Arborist: new (options: object) => { readonly buildIdealTree: () => Promise<Tree> }, readonly parser: Parser }} Npm
 */

// npm calls these the kinds of what a package asks for. The registry decides alone what they mean, and always in the same way.
const VERSIONS = new Set(["range", "version"]);

/**
 * Loads the parts of the npm that the computer has, the same ones that an installation runs.
 * @returns {Promise<Npm>} The parts.
 * @throws {Error} When npm does not say where it is, or does not have them there.
 */
const loadNpm = async () => {
  const { errors, output } = await withEmptyDirectory(async (directory) =>
    runNpm(directory, ["root", "--global"]),
  );
  const folder = output.trim();
  if (!path.isAbsolute(folder)) {
    throw new Error(`npm does not say where it is installed. It printed:\n${output}${errors}`);
  }
  const load = createRequire(path.join(folder, "npm", "package.json"));
  const Arborist = /** @type {Npm["Arborist"]} */ (load("@npmcli/arborist"));
  const { resolve } = /** @type {{ readonly resolve: Parser }} */ (load("npm-package-arg"));
  return { Arborist, parser: resolve };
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
 * Lists what asks for something else than a version: a tag, an address, a repository, an archive or a folder.
 * @param {readonly Edge[]} edges - What packages ask for.
 * @param {Parser} parser - Reads it.
 * @returns {string[]} What is asked for, and who asks.
 */
const sourcesOf = (edges, parser) => {
  const sources = edges.filter(({ name, spec }) => {
    const { subSpec, type } = parser(name, spec);
    return !VERSIONS.has(subSpec?.type ?? type);
  });
  return sources.map(({ from, spec }) => {
    const place = from.location === "" ? "the root project" : from.location;
    return `${JSON.stringify(spec)} from ${place}`;
  });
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
 * @param {Parser} parser - Reads what a package asks for.
 * @returns {string[]} A line about each difference, with what asks for the other package.
 */
const compare = ({ inventory, meta }, packages, parser) => {
  meta.commit();
  const installed = meta.data.packages;
  const locations = new Set(Object.keys({ ...packages, ...installed }));
  return [...locations].flatMap((location) => {
    const [locked, other] = [describe(location, packages), describe(location, installed)];
    const sources = sourcesOf(inventory.get(location)?.edgesIn.values().toArray() ?? [], parser);
    const line = `  ${location}: the lock file has ${locked}, and npm installs ${other}`;
    const lines = [[line, ...sources].join(", because of ")];
    return locked === other ? [] : lines;
  });
};

/**
 * Finds what a package asks for and does not get, although npm goes on: an optional dependency that npm could not fetch, or a peer dependency in whose place another package stands. The next installation can get it.
 * @param {Tree} tree - What npm installs.
 * @param {Parser} parser - Reads what a package asks for.
 * @returns {string[]} A line about each.
 */
const findDoubts = ({ inventory }, parser) => {
  const edges = inventory.values().flatMap(({ edgesOut }) => edgesOut.values());
  const invalid = edges.filter(({ valid }) => !valid);
  return sourcesOf(invalid.toArray(), parser).map((source) => `  npm installs without ${source}`);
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
  const { Arborist, parser } = await loaded.getOrInsertComputed("npm", loadNpm);
  return withEmptyDirectory(async (cache) => {
    const arborist = new Arborist({
      cache,
      packageLock: true,
      path: await realpath(directory),
      registry,
      retry: { retries: 0 },
      save: false,
      timeout: REGISTRY_TIMEOUT,
    });
    const tree = await arborist.buildIdealTree();
    return [...compare(tree, packages, parser), ...findDoubts(tree, parser)];
  });
};

export { findReplacedPackages };
