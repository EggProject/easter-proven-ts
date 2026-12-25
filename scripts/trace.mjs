// Runs a step under strace and compares the files of the repository and the npm packages that it read with what scripts/steps.mjs states. A file that it reads and does not state would let a change pass without its test; one that it states and does not read would run the test for nothing. Both fail the step.
import { EMPTY_LENGTH, PROJECT_NAME, REPOSITORY_ROOT, SUCCESS } from "./settings.mjs";
import { READ_WITHOUT_EFFECT, STATED_WITHOUT_USE } from "./trace-exceptions.mjs";
import { doesRead, isKnown, labelOf, needsOf } from "./affected.mjs";
import { installedFor, lockedPackages, repositoryFiles } from "./changes.mjs";
import { mkdtemp, rm } from "node:fs/promises";
import { readTrace, runUnderStrace } from "./system-calls.mjs";
import os from "node:os";
import path from "node:path";

/**
 * A step.
 * @typedef {import("./step-inputs.mjs").Step} Step
 */

/**
 * The entries of the lock file.
 * @typedef {import("./changes.mjs").LockedPackages} LockedPackages
 */

/**
 * What a step used of the repository: files by their path from its root, the folders that it listed, those that it listed or asked for, paths where it looked for a file and found none, and the folders of npm packages, each with a file of it that was read.
 * @typedef {{ readonly files: ReadonlySet<string>, readonly folders: ReadonlySet<string>, readonly reached: ReadonlySet<string>, readonly missing: ReadonlySet<string>, readonly packages: ReadonlyMap<string, string> }} Used
 */

/**
 * What a step is compared with: every step, the entries of the lock file and the files of the repository.
 * @typedef {{ readonly steps: readonly Step[], readonly locked: LockedPackages, readonly files: readonly string[] }} Repository
 */

const FAILURE = 1;
// A path of the repository that no change can touch: what npm, Git and our own builds put there.
const NOT_IN_A_CHANGE =
  /^(?:\.cache|\.tools|go\.work(?:\.sum)?|packages\/z3-[^/]+\/bin)(?:\/|$)|(?:^|\/)(?:\.git|node_modules)(?:\/|$)/u;
// A file that nobody has. A step that lists a folder and reads some of its files would also read a new one that is named like those.
const ADDED_FILE = "a-new-file";
// Of a file with one of these endings every program here asks by its full name.
const NAMED_FILES = new Set([".cjs", ".json", ".mod"]);
// The part of a path that names a package: node_modules/name or node_modules/@scope/name, the last one in it.
const PACKAGE_PATH = /^(?<location>(?:.*\/)?node_modules\/(?:@[^/]+\/)?[^/]+)\/(?<file>.+)$/u;
const MANIFEST = "package.json";

/**
 * The path of a file or folder from the root of the repository, with a package that is a link to our own source as that source.
 * @param {string} location - The absolute path.
 * @param {LockedPackages} locked - The entries of the lock file.
 * @returns {string} The path; one that begins with ".." is outside of the repository.
 */
const repositoryPath = (location, locked) => {
  const relative = path.relative(REPOSITORY_ROOT, location);
  const links = Object.entries(locked).filter(
    ([name, { link = false }]) => link && `${relative}/`.startsWith(`${name}/`),
  );
  const [source = relative] = links.map(([name, { resolved = "" }]) =>
    path.join(resolved, relative.slice(name.length)),
  );
  return source;
};

/**
 * The folders above a path, from the root of the repository down.
 * @param {string} file - The path.
 * @returns {string[]} The folders; the root is empty.
 */
const ancestorsOf = (file) => {
  const parts = file.split("/");
  return parts.map((_part, index) => parts.slice(EMPTY_LENGTH, index).join("/"));
};

/**
 * The npm packages that a step read. A file that it only asks for does not count, because its content can then have no effect: TypeScript does that for a package without types. TypeScript also looks into the package.json of every dependency of the root, whether a program imports it or not, so that file alone is no use of a package. One that is a link to our own source counts by the files of that source.
 * @param {ReadonlySet<string>} opened - The absolute paths that it opened.
 * @param {LockedPackages} locked - The entries of the lock file.
 * @returns {ReadonlyMap<string, string>} The folder of each package, with a file of it that was read.
 */
const packagesIn = (opened, locked) => {
  const files = [...opened].map((location) => path.relative(REPOSITORY_ROOT, location));
  const uses = files
    .filter((file) => PACKAGE_PATH.test(file))
    .map((file) => PACKAGE_PATH.exec(file)?.groups ?? {});
  return new Map(
    uses
      .filter(({ file, location = "" }) => {
        const isInstalled = Object.hasOwn(locked, location) && !(locked[location].link ?? false);
        return isInstalled && file !== MANIFEST;
      })
      .map(({ file, location }) => [location, file]),
  );
};

/**
 * Sorts the accesses of a step by what they mean for the repository.
 * @param {import("./system-calls.mjs").Accesses} accesses - The accesses.
 * @param {Pick<Repository, "files" | "locked">} repository - The entries of the lock file and the files.
 * @returns {Used} What the step used.
 */
const usedBy = ({ found, listed, missing, opened }, { files, locked }) => {
  /**
   * Turns absolute paths into paths of the repository.
   * @param {ReadonlySet<string>} locations - The absolute paths.
   * @returns {string[]} The paths, without those that no change can touch.
   */
  const inRepository = (locations) => {
    const paths = [...locations].map((location) => repositoryPath(location, locked));
    return paths.filter((file) => !file.startsWith("..") && !NOT_IN_A_CHANGE.test(file));
  };
  const known = new Set(files);
  const folders = new Set(files.flatMap((file) => ancestorsOf(file)));
  // Where a folder of the repository stands, or below one of its files, no change can add a file.
  const possible = inRepository(missing).filter(
    (file) => !folders.has(file) && ancestorsOf(file).every((above) => !known.has(above)),
  );
  const asked = inRepository(found);
  const listedFolders = new Set(inRepository(listed).filter((folder) => folders.has(folder)));
  return {
    files: new Set(asked.filter((file) => known.has(file))),
    folders: listedFolders,
    missing: new Set(possible),
    packages: packagesIn(opened, locked),
    reached: listedFolders.union(new Set(asked.filter((folder) => folders.has(folder)))),
  };
};

/**
 * Whether a step listed the folder of a file.
 * @param {string} file - The file.
 * @param {ReadonlySet<string>} folders - The folders that the step listed; the root is empty.
 * @returns {boolean} True when it did.
 */
const isListed = (file, folders) => folders.has(path.dirname(`/${file}`).slice("/".length));

/**
 * The folders that a step asked for by their name although it states no file in them. When such a folder goes, the step can fail, as for a link to it, and nothing selects the step. One that it found in the list of the folder above goes from that list too.
 * @param {Pick<Used, "folders" | "reached">} used - The folders that it listed, and those that it listed or asked for; the root, which cannot go, is empty.
 * @param {readonly string[]} files - The files of the repository.
 * @param {(file: string) => boolean} isUnnoticed - Whether the step does not run when a file goes, although that can change its result.
 * @returns {string[]} The folders, each with a slash at its end.
 */
const foldersNotStated = ({ folders, reached }, files, isUnnoticed) => {
  const named = [...reached].filter((folder) => folder !== "" && !isListed(folder, folders));
  const paths = named.map((folder) => `${folder}/`);
  return paths.filter((folder) => {
    const inside = files.filter((file) => file.startsWith(folder));
    return inside.every((file) => isUnnoticed(file));
  });
};

/**
 * What a step read although a change of it would not select the step. A file that no step knows selects every one, so it is none of these.
 * @param {Step} step - The step.
 * @param {Used} used - What it used.
 * @param {Repository} repository - What it is compared with.
 * @returns {string[]} The files, the folders and the packages.
 */
const notStated = (step, used, { files: known, locked, steps }) => {
  const needs = needsOf(step);
  const label = labelOf(step);
  const exceptions = READ_WITHOUT_EFFECT.filter((one) => one.step?.test(label) ?? true);
  /**
   * Whether a change of a file can change the result of the step.
   * @param {string} file - The file.
   * @returns {boolean} False when an exception says so.
   */
  const hasEffect = (file) => exceptions.every((exception) => !exception.file.test(file));
  const possible = [...used.files]
    .filter((file) => !NAMED_FILES.has(path.extname(file)) && isListed(file, used.folders))
    .map((file) => path.join(path.dirname(file), `${ADDED_FILE}${path.extname(file)}`));
  const files = used.files.union(used.missing).union(new Set(possible));
  /**
   * Whether the step does not run for a change of a file that can change its result.
   * @param {string} file - The file.
   * @returns {boolean} True when nothing selects it.
   */
  const isUnnoticed = (file) => {
    const isStated = needs.files.some((input) => doesRead(input, file));
    return hasEffect(file) && !isStated && isKnown(steps, file);
  };
  const installed = new Set(needs.packages.values().flatMap((name) => installedFor(locked, name)));
  return [
    ...[...files].filter((file) => isUnnoticed(file)),
    // A folder on the way to a stated path counts with that path.
    ...foldersNotStated(used, known, isUnnoticed).filter((folder) =>
      needs.files.every((input) => typeof input !== "string" || !input.startsWith(folder)),
    ),
    ...[...used.packages]
      .filter(([location]) => !installed.has(location))
      .map(([location, file]) => `${location}/${file}`)
      .filter((file) => hasEffect(file)),
  ];
};

/**
 * What selects a step although the step does not read it.
 * @param {Step} step - The step.
 * @param {Used} used - What it used.
 * @param {Pick<Repository, "files" | "locked">} repository - The entries of the lock file and the files.
 * @returns {string[]} The files and the packages.
 */
const notRead = (step, used, { files, locked }) => {
  const label = labelOf(step);
  const exceptions = STATED_WITHOUT_USE.filter((exception) => exception.step.test(label));
  const stated = files.filter((file) => step.inputs.files.some((input) => doesRead(input, file)));
  const unread = stated.filter((file) => !used.files.has(file) && !isListed(file, used.folders));
  const packages = new Set(used.packages.keys());
  const unused = step.inputs.packages.filter((name) =>
    packages.isDisjointFrom(installedFor(locked, name)),
  );
  return [...unread, ...unused].filter((name) =>
    exceptions.every((exception) => !exception.used.test(name)),
  );
};

/**
 * Compares what a step used with what it states.
 * @param {Step} step - The step.
 * @param {Used} used - What it used.
 * @param {Repository} repository - What it is compared with.
 * @returns {string[]} One line for each difference.
 */
const compare = (step, used, repository) => {
  const label = labelOf(step);
  return [
    ...notStated(step, used, repository).map(
      (name) => `✖ ${label} reads ${name}, but scripts/steps.mjs does not state it`,
    ),
    ...notRead(step, used, repository).map(
      (name) => `✖ ${label} does not read ${name}, but scripts/steps.mjs states it`,
    ),
  ];
};

/**
 * Adds to the run of a step what differs from its statement. What a failed step read says nothing: it may have ended early.
 * @param {import("./child-process.mjs").CapturedRun} run - The run.
 * @param {import("./system-calls.mjs").Accesses} accesses - What its processes accessed.
 * @param {{ readonly step: Step, readonly steps: readonly Step[] }} traced - The step, and every step of the repository.
 * @returns {Promise<import("./child-process.mjs").CapturedRun>} The run; a failed one when something differs.
 */
const judge = async (run, accesses, { step, steps }) => {
  if (run.status !== SUCCESS) {
    return run;
  }
  const [locked, files] = await Promise.all([lockedPackages(), repositoryFiles()]);
  const repository = { files, locked, steps };
  const differences = compare(step, usedBy(accesses, repository), repository);
  return {
    output: [run.output.trimEnd(), ...differences].join("\n"),
    status: differences.length === EMPTY_LENGTH ? SUCCESS : FAILURE,
  };
};

/**
 * Runs the command of a step under strace. It fails also when the step reads something else than scripts/steps.mjs states.
 * @param {readonly string[]} command - The program and its arguments.
 * @param {{ readonly directory: string, readonly environment: Readonly<Record<string, string | undefined>> }} options - Where and how it runs.
 * @param {{ readonly step: Step, readonly steps: readonly Step[] }} traced - The step, and every step of the repository.
 * @returns {Promise<import("./child-process.mjs").CapturedRun>} The exit status and the output, with what differs at its end.
 */
const runTraced = async (command, options, { step, steps }) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-trace-`));
  try {
    const run = await runUnderStrace(command, options, directory);
    const accesses = await readTrace(directory, options.directory);
    return await judge(run, accesses, { step, steps });
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

export { notRead, notStated, runTraced, usedBy };
