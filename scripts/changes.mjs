// What a working tree changed since the commit where it left main: the files, also those that are not committed or not tracked yet, and the npm packages whose entry in the lock file differs. scripts/affected.mjs selects from it what has to run. It uses only what Node.js brings, because in the CI it runs before "npm ci".
import { EMPTY_LENGTH, MAIN_BRANCH, REPOSITORY_ROOT, SUCCESS } from "./settings.mjs";
import { decode } from "./git-objects.mjs";
import path from "node:path";
import { readFile } from "node:fs/promises";
import { runCapturedBytes } from "./child-process.mjs";

/**
 * An entry of a lock file of npm, as far as it is read here.
 * @typedef {{ readonly dependencies?: Readonly<Record<string, string>>, readonly devDependencies?: Readonly<Record<string, string>>, readonly optionalDependencies?: Readonly<Record<string, string>>, readonly peerDependencies?: Readonly<Record<string, string>>, readonly link?: boolean, readonly resolved?: string }} LockedPackage
 */

/**
 * The entries of a lock file, by the folder they are installed in.
 * @typedef {Readonly<Record<string, LockedPackage>>} LockedPackages
 */

/**
 * What changed: the files, the packages of the lock file of the root, and why everything has to run, when it has to.
 * @typedef {{ readonly files: readonly string[], readonly packages: readonly string[], readonly everything?: string }} Changes
 */

// How a lock file begins the folder of each package.
const PACKAGE_FOLDER = "node_modules/";
const LOCK_FILE = "package-lock.json";
const MANIFEST = "package.json";
// The fields of package.json that the lock file repeats: a change of them is judged there, package by package.
const DEPENDENCY_FIELDS = ["dependencies", "devDependencies", "optionalDependencies"];

/**
 * Runs Git in the repository.
 * @param {readonly string[]} commandArguments - The arguments.
 * @returns {Promise<string>} The output.
 * @throws {Error} When Git fails.
 */
const git = async (commandArguments) => {
  const { errors, output, status } = await runCapturedBytes("git", commandArguments, {
    directory: REPOSITORY_ROOT,
  });
  if (status !== SUCCESS) {
    throw new Error(`git ${commandArguments.join(" ")}: ${errors.trim()}`);
  }
  return decode(output);
};

/**
 * Splits a list of Git whose entries end with a null character, which no path contains.
 * @param {string} output - The list.
 * @returns {string[]} The entries.
 */
const entriesOf = (output) => output.split("\0").filter((entry) => entry !== "");

/**
 * The files of the working tree: the tracked ones and the new ones that Git does not ignore, without those that are deleted.
 * @returns {Promise<string[]>} Their paths from the root of the repository.
 */
const repositoryFiles = async () => {
  const [listed, deleted] = await Promise.all([
    git(["ls-files", "--cached", "--others", "--exclude-standard", "-z"]),
    git(["ls-files", "--deleted", "-z"]),
  ]);
  const missing = new Set(entriesOf(deleted));
  return [...new Set(entriesOf(listed))].filter((file) => !missing.has(file));
};

/**
 * Reads the entries of a lock file.
 * @param {string} text - The text of the file.
 * @returns {LockedPackages} The entries.
 */
const parseLockFile = (text) => {
  const { packages } = /** @type {{ packages: LockedPackages }} */ (JSON.parse(text));
  return packages;
};

/**
 * The entries of the lock file of the root, as it stands in the working tree.
 * @returns {Promise<LockedPackages>} The entries.
 */
const lockedPackages = async () =>
  parseLockFile(await readFile(path.join(REPOSITORY_ROOT, LOCK_FILE), "utf8"));

/**
 * The entry that a package finds when it asks for a dependency: npm looks in the node_modules of the package itself, and then in each one above it.
 * @param {LockedPackages} packages - The entries.
 * @param {string} location - The folder of the package; the root is empty.
 * @param {string} dependency - The name of the dependency.
 * @returns {string[]} The folder of the dependency; none when it is not installed, as an optional one for another system.
 */
const resolveDependency = (packages, location, dependency) => {
  const own = `${location === "" ? "" : `${location}/`}${PACKAGE_FOLDER}${dependency}`;
  if (own in packages) {
    return [own];
  }
  if (location === "") {
    return [];
  }
  // The folder above: the part before the last node_modules, without the slash.
  const above = location.slice(0, location.lastIndexOf(PACKAGE_FOLDER)).replace(/\/$/u, "");
  return resolveDependency(packages, above, dependency);
};

/**
 * Everything that is installed for a package: itself, its dependencies and theirs.
 * @param {LockedPackages} packages - The entries.
 * @param {string} name - A dependency of the root.
 * @returns {Set<string>} The folders.
 */
const installedFor = (packages, name) => {
  const found = new Set(resolveDependency(packages, "", name));
  // A set also visits what is added while it is read.
  for (const location of found) {
    const { dependencies, optionalDependencies, peerDependencies } = packages[location];
    const names = Object.keys({ ...dependencies, ...optionalDependencies, ...peerDependencies });
    for (const resolved of names.flatMap((dependency) =>
      resolveDependency(packages, location, dependency),
    )) {
      found.add(resolved);
    }
  }
  return found;
};

/**
 * The dependencies of the root in a lock file.
 * @param {LockedPackages} packages - The entries.
 * @returns {string[]} Their names.
 */
const rootDependencies = (packages) => {
  const { dependencies, devDependencies, optionalDependencies } = packages[""];
  return Object.keys({ ...dependencies, ...devDependencies, ...optionalDependencies });
};

/**
 * Compares two lock files package by package.
 * @param {LockedPackages} before - The entries before the change.
 * @param {LockedPackages} after - The entries after it.
 * @returns {Pick<Changes, "packages" | "everything">} The dependencies of the root for which something else is installed, and the entries that belong to none of them as the reason to run everything.
 */
const comparePackages = (before, after) => {
  const changed = [...new Set([...Object.keys(before), ...Object.keys(after)])].filter(
    (location) =>
      location.includes(PACKAGE_FOLDER) &&
      JSON.stringify(before[location]) !== JSON.stringify(after[location]),
  );
  const installed = [before, after].flatMap((packages) =>
    rootDependencies(packages).map((name) => ({ locations: installedFor(packages, name), name })),
  );
  const packages = installed
    .filter(({ locations }) => changed.some((location) => locations.has(location)))
    .map(({ name }) => name);
  const unowned = changed.filter(
    (location) => !installed.some(({ locations }) => locations.has(location)),
  );
  return {
    ...(unowned.length > EMPTY_LENGTH && {
      everything: `${LOCK_FILE} changes ${unowned.join(", ")}, which no dependency of the root needs`,
    }),
    packages: [...new Set(packages)],
  };
};

/**
 * A package.json without the fields that the lock file repeats.
 * @param {string} text - The text of the file.
 * @returns {string} The other fields.
 */
const otherFields = (text) => {
  const manifest = /** @type {Record<string, unknown>} */ (JSON.parse(text));
  return JSON.stringify(
    Object.entries(manifest).filter(([field]) => !DEPENDENCY_FIELDS.includes(field)),
  );
};

/**
 * Judges the change of package.json and of the lock file of the root, which every step reads, by what changed in them.
 * @param {string} base - The commit to compare with.
 * @param {readonly string[]} files - The changed files.
 * @returns {Promise<Changes>} The changes.
 */
const judgeRootFiles = async (base, files) => {
  /**
   * Reads a file before and after the change.
   * @param {string} file - The file.
   * @returns {Promise<string[]>} The two texts.
   */
  const texts = async (file) =>
    Promise.all([
      git(["show", `${base}:${file}`]),
      readFile(path.join(REPOSITORY_ROOT, file), "utf8"),
    ]);
  if (files.includes(MANIFEST)) {
    const [before, after] = (await texts(MANIFEST)).map((text) => otherFields(text));
    if (before !== after) {
      const everything = `${MANIFEST} changes more than its dependencies`;
      return { everything, files, packages: [] };
    }
  }
  if (!files.includes(LOCK_FILE)) {
    return { files, packages: [] };
  }
  const [before, after] = (await texts(LOCK_FILE)).map((text) => parseLockFile(text));
  return { files, ...comparePackages(before, after) };
};

/**
 * Finds what changed since a commit, by default since the one where the branch left main.
 * @param {string} [since] - The commit.
 * @returns {Promise<Changes>} The changes. When Git cannot tell them, the reason to run everything.
 */
const findChanges = async (since) => {
  try {
    const base = since ?? (await git(["merge-base", MAIN_BRANCH, "HEAD"])).trim();
    const [changed, untracked] = await Promise.all([
      git(["diff", "--name-only", "--no-renames", "-z", base, "--"]),
      git(["ls-files", "--others", "--exclude-standard", "-z"]),
    ]);
    const files = [...new Set([...entriesOf(changed), ...entriesOf(untracked)])];
    return await judgeRootFiles(base, files);
  } catch (error) {
    const everything = `the change is unknown: ${Error.isError(error) ? error.message : String(error)}`;
    return { everything, files: [], packages: [] };
  }
};

export { comparePackages, findChanges, installedFor, lockedPackages, repositoryFiles };
