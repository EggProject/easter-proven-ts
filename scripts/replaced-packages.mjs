// Finds the packages that the installation takes from another place than their entry in the lock file states, for scripts/lock-files.mjs. npm itself says it: npm ls reads the same files with the same code as an installation, and installs nothing.
import { NPM_SETTINGS_FILE } from "./settings.mjs";
import { access } from "node:fs/promises";
import path from "node:path";
import { runNpm } from "./npm-program.mjs";

/**
 * A package as npm ls prints it: what asks for another one than the lock file has, and the packages it depends on.
 * @typedef {{ readonly dependencies?: Readonly<Record<string, InstalledPackage>>, readonly invalid?: string }} InstalledPackage
 */

/**
 * The answer of npm ls: the project, and an error when a package is missing or invalid, or when npm ls did not work.
 * @typedef {InstalledPackage & { readonly error?: { readonly code?: string } }} Project
 */

// The error of npm ls that comes with a complete answer.
const FOUND_PROBLEMS = "ELSPROBLEMS";
// The texts in quotation marks that npm ls prints: the first one is what a package asks for.
const QUOTED = /"(?:[^"\\]|\\.)*"/gu;
// One or more ranges of versions. A tag of the registry is none, also when it looks like one: 2-stable, x-legacy, or a number too long for a version.
const RANGES =
  /^"(?:(?:[<>]=?|[=^~])?\s*\d{1,15}(?:(?:\.\d{1,15}){2}(?:-[\da-z-]+(?:\.[\da-z-]+)*)?|\.\d{1,15})?(?:\s*\|\|\s*|\s+|(?="$)))+"$/iu;

/**
 * Says whether the installation can bring another package under the version that the lock file states. npm replaces a package that is not what another one asks for. When a range of versions is asked for, the new package has another version than the lock file, and an installation refuses. A tag, an address, a repository or a folder can bring the same version.
 * @param {string} invalid - What asks for another package, as npm ls prints it.
 * @returns {boolean} Whether it can.
 */
const isReplaced = (invalid) => invalid.matchAll(QUOTED).some(([asked]) => !RANGES.test(asked));

/**
 * Lists every package below a package.
 * @param {InstalledPackage} dependent - The package.
 * @returns {(readonly [string, InstalledPackage])[]} The name and the package.
 */
const packagesBelow = ({ dependencies = {} }) => {
  const direct = Object.entries(dependencies);
  const indirect = direct.flatMap(([, dependency]) => packagesBelow(dependency));
  return [...direct, ...indirect];
};

/**
 * Makes sure that npm ls sees everything that an installation installs.
 * @param {string} directory - The folder of the lock file.
 * @returns {Promise<void>} When it is sure.
 * @throws {Error} When the folder has settings of npm.
 */
const refuseSettings = async (directory) => {
  try {
    await access(path.join(directory, NPM_SETTINGS_FILE));
  } catch {
    return;
  }
  throw new Error(
    `The folder has the file ${NPM_SETTINGS_FILE}. A setting in it can hide packages from npm ls, so none is allowed.`,
  );
};

/**
 * Finds the packages that an installation replaces with a package from another place, although their version stays that of the lock file.
 * @param {string} directory - The folder of the lock file.
 * @returns {Promise<string[]>} A reason for each one, why npm audit cannot judge it.
 * @throws {Error} When the folder has settings of npm, or npm ls gives no usable answer.
 */
const findReplacedPackages = async (directory) => {
  await refuseSettings(directory);
  const { errors, output } = await runNpm(directory, ["ls", "--all"]);
  const project = /** @type {Project} */ (JSON.parse(output));
  if ((project.error?.code ?? FOUND_PROBLEMS) !== FOUND_PROBLEMS) {
    throw new Error(`npm ls gave no usable answer:\n${output}${errors}`);
  }
  const reasons = packagesBelow(project)
    .filter(([, { invalid = "" }]) => isReplaced(invalid))
    .map(([name, { invalid }]) => `  ${name}: it is not what is asked for: ${invalid}`);
  return [...new Set(reasons)];
};

export { findReplacedPackages };
