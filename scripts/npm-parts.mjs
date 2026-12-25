// Loads the parts of the npm on this computer that work out what an installation brings, for scripts/installed-packages.mjs and scripts/entries.mjs: Arborist, and what it uses.
import { runNpm, withEmptyDirectory } from "./npm-program.mjs";
import { OLDEST_NPM } from "./settings.mjs";
import { createRequire } from "node:module";
import path from "node:path";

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
 * A package as Arborist keeps it. The first one is the root, and each other one has it as its parent.
 * @typedef {{ readonly integrity?: string, readonly name?: string, readonly parent?: Package, readonly path?: string, readonly pkg: unknown, readonly resolved?: string }} Package
 */

/**
 * The parts of npm that are used here. The function metaFromNode works out the entry of a package for a lock file in a folder, and normalize writes the programs of a package in one way.
 * @typedef {{ readonly Node: new (options: Package) => Package, readonly Shrinkwrap: { readonly metaFromNode: (node: Package, folder: string) => Readonly<Record<string, unknown>> } }} Classes
 * @typedef {{ readonly Arborist: Classes & (new (options: object) => { readonly buildIdealTree: () => Promise<import("./installed-packages.mjs").Tree> }), readonly normalize: (manifest: unknown) => unknown, readonly parser: Parser, readonly pick: (answer: Answer, versions: string) => unknown }} Npm
 */

// The result of a comparison of two equal texts.
const SAME = 0;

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
  const normalize = /** @type {Npm["normalize"]} */ (load("npm-normalize-package-bin"));
  return { Arborist, normalize, parser: resolve, pick };
};

/**
 * The parts of npm, loaded for the first lock file and used for all of them.
 * @type {Map<string, Promise<Npm>>}
 */
const loaded = new Map();

/**
 * Gives the parts of npm.
 * @returns {Promise<Npm>} The parts.
 */
const npmParts = async () => loaded.getOrInsertComputed("npm", loadNpm);

export { npmParts };
