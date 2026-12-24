// What a working tree changed since the commit where it left main: the files, also those that are not committed or not tracked yet, and the npm packages whose entry in the lock file differs. scripts/affected.mjs selects from it what has to run. It uses only what Node.js brings, because in the CI it runs before "npm ci".
import { EMPTY_LENGTH, MAIN_BRANCH, REPOSITORY_ROOT, SUCCESS } from "./settings.mjs";
import { decode } from "./git-objects.mjs";
import path from "node:path";
import { reachable } from "./reachable.mjs";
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
 * What changed: the files, the packages of the lock file of the root, and why everything has to run; the reason is empty when it has not to.
 * @typedef {{ readonly files: readonly string[], readonly packages: readonly string[], readonly everything: string }} Changes
 */

// How a lock file begins the folder of each package.
const PACKAGE_FOLDER = "node_modules/";
// The last package that the folder of an installed one names, with the slash before it.
const LAST_PACKAGE = /(?:^|\/)node_modules\/(?:@[^/]+\/)?[^/]+$/u;
const LOCK_FILE = "package-lock.json";
const MANIFEST = "package.json";
// The fields of package.json that name packages: a change of them is judged package by package.
const DEPENDENCY_FIELDS = new Set(["dependencies", "devDependencies", "optionalDependencies"]);
/**
 * What an unchanged file affects.
 * @type {Pick<Changes, "packages" | "everything">}
 */
const NOTHING = { everything: "", packages: [] };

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
  const files = new Set(entriesOf(listed));
  return [...files.difference(new Set(entriesOf(deleted)))];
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
  if (Object.hasOwn(packages, own)) {
    return [own];
  }
  if (location === "") {
    return [];
  }
  const above = location.replace(LAST_PACKAGE, "");
  return resolveDependency(packages, above, dependency);
};

/**
 * Everything that is installed for a package: itself, its dependencies and theirs.
 * @param {LockedPackages} packages - The entries.
 * @param {string} name - A dependency of the root.
 * @returns {ReadonlySet<string>} The folders.
 */
const installedFor = (packages, name) => {
  return reachable(new Set(resolveDependency(packages, "", name)), (location) => {
    const { dependencies, optionalDependencies, peerDependencies } = packages[location];
    const names = Object.keys({ ...dependencies, ...optionalDependencies, ...peerDependencies });
    return names.flatMap((dependency) => resolveDependency(packages, location, dependency));
  });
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
 * @returns {Pick<Changes, "packages" | "everything">} The dependencies of the root for which something else is installed, and the reason to run everything: entries that belong to none of them, and a package that the root gains or loses.
 */
const comparePackages = (before, after) => {
  const locations = new Set([before, after].flatMap((packages) => Object.keys(packages)));
  const changed = [...locations].filter((location) => {
    return (
      location.includes(PACKAGE_FOLDER) &&
      JSON.stringify(before[location]) !== JSON.stringify(after[location])
    );
  });
  const installed = [before, after].flatMap((packages) =>
    rootDependencies(packages).map((name) => ({ folders: installedFor(packages, name), name })),
  );
  const users = installed.filter(({ folders }) => changed.some((folder) => folders.has(folder)));
  const unused = changed.filter((folder) => installed.every(({ folders }) => !folders.has(folder)));
  // Node.js and TypeScript also look for a package in the folders above, so an example, which has packages of its own, can meet one that the root gains or loses.
  const moved = changed.filter((folder) => {
    const isInBoth = Object.hasOwn(before, folder) && Object.hasOwn(after, folder);
    return !isInBoth && folder.lastIndexOf(PACKAGE_FOLDER) === EMPTY_LENGTH;
  });
  const unjudged = new Set(Iterator.concat(unused, moved));
  const everything =
    unjudged.size === EMPTY_LENGTH
      ? ""
      : `${LOCK_FILE} changes ${[...unjudged].join(", ")}, which can affect every step`;
  return { everything, packages: [...new Set(users.map(({ name }) => name))] };
};

/**
 * Splits a package.json into the packages that it names and the rest.
 * @param {string} text - The text of the file.
 * @returns {{ readonly others: string, readonly packages: ReadonlyMap<string, string> }} The other fields, and for each package the field that names it with the version it asks for.
 */
const parseManifest = (text) => {
  const manifest = /** @type {Record<string, unknown>} */ (JSON.parse(text));
  const [named = [], others = []] = [true, false].map((isNamed) =>
    Object.entries(manifest).filter(([field]) => DEPENDENCY_FIELDS.has(field) === isNamed),
  );
  const packages = named.flatMap(([field, versions]) => {
    const asked = Object.entries(/** @type {Record<string, string>} */ (versions));
    return asked.map(([name, version]) => /** @type {const} */ ([name, `${field} ${version}`]));
  });
  return { others: JSON.stringify(others), packages: new Map(packages) };
};

/**
 * Compares two package.json.
 * @param {string} before - The text before the change.
 * @param {string} after - The text after it.
 * @returns {Pick<Changes, "packages" | "everything">} The packages that are named otherwise, also when the lock file installs the same for them, and the reason to run everything.
 */
const compareManifests = (before, after) => {
  const [first, second] = [parseManifest(before), parseManifest(after)];
  const names = new Set(Iterator.concat(first.packages.keys(), second.packages.keys()));
  return {
    everything:
      first.others === second.others ? "" : `${MANIFEST} changes more than its dependencies`,
    packages: [...names].filter((name) => first.packages.get(name) !== second.packages.get(name)),
  };
};

/**
 * Reads a file before and after the change.
 * @param {string} base - The commit to compare with.
 * @param {string} file - The file.
 * @returns {Promise<string[]>} The two texts.
 */
const bothTexts = async (base, file) => {
  return Promise.all([
    git(["show", `${base}:${file}`]),
    readFile(path.join(REPOSITORY_ROOT, file), "utf8"),
  ]);
};

/**
 * Judges the change of package.json and of the lock file of the root, which every step reads, by what changed in them.
 * @param {string} base - The commit to compare with.
 * @param {readonly string[]} files - The changed files.
 * @returns {Promise<Pick<Changes, "packages" | "everything">>} The packages, and the reason to run everything.
 */
const judgeRootFiles = async (base, files) => {
  const [manifests, locks] = await Promise.all(
    [MANIFEST, LOCK_FILE].map(async (file) => (files.includes(file) ? bothTexts(base, file) : [])),
  );
  const [manifestBefore, manifestAfter] = manifests;
  const [lockBefore, lockAfter] = locks;
  const named =
    manifests.length === EMPTY_LENGTH ? NOTHING : compareManifests(manifestBefore, manifestAfter);
  const installed =
    locks.length === EMPTY_LENGTH
      ? NOTHING
      : comparePackages(parseLockFile(lockBefore), parseLockFile(lockAfter));
  return {
    everything: named.everything === "" ? installed.everything : named.everything,
    packages: [...new Set(Iterator.concat(named.packages, installed.packages))],
  };
};

/**
 * Finds what changed since a commit.
 * @param {string} since - The commit; when it is empty, the one where the branch left main.
 * @returns {Promise<Changes>} The changes.
 */
const changesSince = async (since) => {
  const base = since === "" ? await git(["merge-base", MAIN_BRANCH, "HEAD"]) : since;
  const [changed, untracked] = await Promise.all([
    git(["diff", "--name-only", "--no-renames", "-z", base.trim(), "--"]),
    git(["ls-files", "--others", "--exclude-standard", "-z"]),
  ]);
  const files = entriesOf(`${changed}${untracked}`);
  return { files, ...(await judgeRootFiles(base.trim(), files)) };
};

/**
 * Finds what changed since a commit, also when Git cannot tell it.
 * @param {string} since - The commit; when it is empty, the one where the branch left main.
 * @returns {Promise<Changes>} The changes, or the reason to run everything.
 */
const findChanges = async (since) => {
  try {
    return await changesSince(since);
  } catch (error) {
    const reason = Error.isError(error) ? error.message : String(error);
    return { everything: `the change is unknown: ${reason}`, files: [], packages: [] };
  }
};

export { findChanges, installedFor, lockedPackages, repositoryFiles };
