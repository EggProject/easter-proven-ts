// Runs a step under strace and compares the files of the repository and the npm packages that it read with what scripts/steps.mjs states. A file that it reads and does not state would let a change pass without its test; one that it states and does not read would run the test for nothing. Both fail the step. Linux only: strace writes every system call with a path, also those of the processes that the step starts.
import { EMPTY_LENGTH, PROJECT_NAME, REPOSITORY_ROOT, SUCCESS } from "./settings.mjs";
import { doesRead, isKnown, labelOf, needsOf } from "./affected.mjs";
import { installedFor, lockedPackages, repositoryFiles } from "./changes.mjs";
import { mkdtemp, readdir, rm } from "node:fs/promises";
import { createInterface } from "node:readline";
import { createReadStream } from "node:fs";
import os from "node:os";
import path from "node:path";
import { runCaptured } from "./child-process.mjs";

/**
 * A step.
 * @typedef {import("./steps.mjs").Step} Step
 */

/**
 * Absolute paths that a command opened or asked for, folders whose content it listed, and paths where it found nothing.
 * @typedef {{ readonly found: Set<string>, readonly listed: Set<string>, readonly missing: Set<string> }} Accesses
 */

// Every call with a path, the call that lists a folder, and the one that sets up a ring, through which a program can read files without a call that strace sees. That one fails here, as it does in a container of Docker, and programs then use the ordinary calls.
const TRACED_CALLS = "%file,getdents64,io_uring_setup";
const UNSEEN_CALL = "io_uring_setup";
// One file for each process, so that no other process splits a line, and the folder of each relative path resolved.
const STRACE = [
  "--follow-forks",
  "--output-separately",
  "--seccomp-bpf",
  "--decode-fds=path",
  "--signal=none",
  "--quiet=all",
  `--trace=${TRACED_CALLS}`,
  `--inject=${UNSEEN_CALL}:error=EPERM`,
];
// openat(AT_FDCWD</folder>, "file", O_RDONLY) = 3</folder/file>, access("/folder/file", F_OK) = -1 ENOENT (...) or getdents64(3</folder>, ...) = 48.
const CALL =
  /^(?<name>\w+)\((?:(?:AT_FDCWD|\d+)<(?<folder>[^>]*)>)?(?:, )?(?:"(?<file>(?:[^"\\]|\\.)*)")?.* = -?\d+(?:<(?<opened>[^>]*)>)?(?: (?<error>E[A-Z]+) .*)?$/u;
const CURRENT_FOLDER = "(AT_FDCWD<";
// strace writes a byte outside ASCII as its octal number.
const OCTAL_BYTE = /\\(?<digits>[0-7]{1,3})/gu;
const OCTAL = 8;
const NOTHING_THERE = new Set(["ENOENT", "ENOTDIR"]);
// A path of the repository that no change can touch: what npm, Git and our own builds put there.
const NOT_IN_A_CHANGE =
  /^(?:\.cache|\.tools|go\.work(?:\.sum)?)(?:\/|$)|(?:^|\/)(?:\.git|node_modules)(?:\/|$)/u;
// A file that nobody has. A step that lists a folder and reads some of its files would also read a new one that is named like those.
const NEW_FILE = "a-new-file";
// Of a file with one of these endings every program here asks by its full name.
const NAMED_FILES = new Set([".cjs", ".json", ".mod"]);
// The part of a path that names a package: node_modules/name or node_modules/@scope/name, the last one in it.
const PACKAGE_PATH = /^(?<location>(?:.*\/)?node_modules\/(?:@[^/]+\/)?[^/]+)\/(?<file>.+)$/u;
const MANIFEST = "package.json";

/**
 * What a step reads although a change of it cannot change its result.
 * @type {readonly { readonly file: RegExp, readonly reason: string }[]}
 */
const READ_WITHOUT_EFFECT = [
  {
    file: /(?:^|\/)package(?:-lock)?\.json$/u,
    reason:
      "scripts/changes.mjs judges those of the root by what changed in them, and Node.js looks for the type of a module in each folder above it",
  },
  {
    file: /^packages\/plugin\/go\/.*_test\.go$/u,
    reason:
      "Go and ttsc list the test files of every package, and compile only those of the tested one",
  },
];

/**
 * What selects a step that does not read it.
 * @type {readonly { readonly step: RegExp, readonly file: RegExp, readonly reason: string }[]}
 */
const STATED_WITHOUT_USE = [
  {
    file: /^packages\/(?:plugin|z3-[^/]+)\//u,
    reason: "it proves that the plugin does not run, so no file of it is read while it passes",
    step: /^fixtures config-disabled$/u,
  },
  {
    file: /^packages\/types\//u,
    reason: "a few fixtures use no type of the library, and all of them are stated alike",
    step: /^fixtures /u,
  },
  {
    file: /^tests\/fixtures\/[^/]+\/vendor\/.+\.js$/u,
    reason: "it belongs to a package of the fixture, of which only the declarations are read",
    step: /^fixtures /u,
  },
];

/**
 * Decodes a path that strace wrote.
 * @param {string} text - The path as strace wrote it.
 * @returns {string} The path.
 */
const decodePath = (text) =>
  text.includes("\\")
    ? Buffer.from(
        text.replaceAll(OCTAL_BYTE, (_escape, /** @type {string} */ digits) =>
          String.fromCodePoint(Number.parseInt(digits, OCTAL)),
        ),
        "latin1",
      ).toString("utf8")
    : text;

/**
 * Adds what one line of strace says to the accesses.
 * @param {string} line - The line.
 * @param {string} current - The folder of a relative path that names none.
 * @param {Accesses} accesses - The accesses so far.
 * @returns {string} The folder that the process works in, as far as the line shows it.
 * @throws {Error} When the process can read files that strace does not see.
 */
const addCall = (line, current, accesses) => {
  const groups = CALL.exec(line)?.groups;
  if (groups === undefined) {
    return current;
  }
  const { error, file, folder, name, opened } = groups;
  if (name === UNSEEN_CALL && error === undefined) {
    throw new Error(`a process reads files in a way that strace does not see: ${line}`);
  }
  if (name === "getdents64") {
    accesses.listed.add(folder);
  } else if (file !== undefined) {
    const asked = path.resolve(folder ?? current, decodePath(file));
    if (error === undefined) {
      accesses.found.add(asked);
      accesses.found.add(decodePath(opened ?? asked));
    } else if (NOTHING_THERE.has(error)) {
      accesses.missing.add(asked);
    }
  }
  return line.includes(CURRENT_FOLDER) ? folder : current;
};

/**
 * Reads what strace wrote about the processes of a step.
 * @param {string} directory - The folder with one file for each process.
 * @param {string} started - The folder where the step started.
 * @returns {Promise<Accesses>} What they accessed.
 */
const readTrace = async (directory, started) => {
  /**
   * The accesses of every process.
   * @type {Accesses}
   */
  const accesses = { found: new Set(), listed: new Set(), missing: new Set() };
  const files = await readdir(directory);
  await Promise.all(
    files.map(async (file) => {
      let current = started;
      const input = createReadStream(path.join(directory, file));
      for await (const line of createInterface({ input })) {
        current = addCall(line, current, accesses);
      }
    }),
  );
  return accesses;
};

/**
 * What a step used of the repository: files and folders by their path from its root, and the folders of npm packages, each with a file of it that was read.
 * @typedef {{ readonly files: ReadonlySet<string>, readonly folders: ReadonlySet<string>, readonly missing: ReadonlySet<string>, readonly packages: ReadonlyMap<string, string> }} Used
 */

/**
 * The path of a file or folder from the root of the repository, with a package that is a link to our own source as that source.
 * @param {string} location - The absolute path.
 * @param {import("./changes.mjs").LockedPackages} locked - The entries of the lock file.
 * @returns {string} The path; one that begins with ".." is outside of the repository.
 */
const repositoryPath = (location, locked) => {
  const relative = path.relative(REPOSITORY_ROOT, location);
  const link = Object.entries(locked).find(
    ([name, entry]) => (entry.link ?? false) && `${relative}/`.startsWith(`${name}/`),
  );
  return link === undefined
    ? relative
    : path.join(link[1].resolved ?? "", relative.slice(link[0].length));
};

/**
 * The folders above a path, from the root of the repository down.
 * @param {string} file - The path.
 * @returns {string[]} The folders; the root is empty.
 */
const ancestorsOf = (file) => {
  const parts = file.split("/");
  return parts.map((_part, index) => parts.slice(0, index).join("/"));
};

/**
 * Sorts the accesses of a step by what they mean for the repository.
 * @param {Accesses} accesses - The accesses.
 * @param {import("./changes.mjs").LockedPackages} locked - The entries of the lock file.
 * @param {readonly string[]} repository - The files of the repository.
 * @returns {Used} What the step used.
 */
const usedBy = ({ found, listed, missing }, locked, repository) => {
  /**
   * Turns absolute paths into paths of the repository.
   * @param {ReadonlySet<string>} locations - The absolute paths.
   * @returns {string[]} The paths, without those that no change can touch.
   */
  const inRepository = (locations) =>
    [...locations]
      .map((location) => repositoryPath(location, locked))
      .filter((file) => !file.startsWith("..") && !NOT_IN_A_CHANGE.test(file));
  const known = new Set(repository);
  const folders = new Set(repository.flatMap((file) => ancestorsOf(file)));
  // TypeScript looks into the package.json of every dependency of the root, whether a program imports it or not. So that file alone is no use of a package.
  const packages = [...found].flatMap((location) => {
    const groups = PACKAGE_PATH.exec(path.relative(REPOSITORY_ROOT, location))?.groups;
    return groups === undefined || groups.file === MANIFEST
      ? []
      : [/** @type {const} */ ([groups.location, groups.file])];
  });
  return {
    files: new Set(inRepository(found).filter((file) => known.has(file))),
    folders: new Set(inRepository(listed).filter((folder) => folders.has(folder))),
    // Where a file or a folder of the repository stands, or below a file, no change can add a file.
    missing: new Set(
      inRepository(missing).filter(
        (file) => !folders.has(file) && !ancestorsOf(file).some((above) => known.has(above)),
      ),
    ),
    // A package that is a link to our own source counts by the files of that source.
    packages: new Map(
      packages.filter(
        ([location]) => Object.hasOwn(locked, location) && !(locked[location].link ?? false),
      ),
    ),
  };
};

/**
 * What a step read although a change of it would not select the step.
 * @param {Step} step - The step.
 * @param {Used} used - What it used.
 * @param {{ readonly locked: import("./changes.mjs").LockedPackages, readonly steps: readonly Step[] }} repository - The entries of the lock file and every step.
 * @returns {string[]} The files and the packages.
 */
const notStated = (step, used, { locked, steps }) => {
  const needs = needsOf(step);
  const newFiles = Array.from(used.files)
    .filter((file) => !NAMED_FILES.has(path.extname(file)))
    .filter((file) => used.folders.has(path.dirname(file).replace(/^\.$/u, "")))
    .map((file) => path.join(path.dirname(file), `${NEW_FILE}${path.extname(file)}`));
  const files = new Set([...used.files, ...used.missing, ...newFiles]);
  const installed = new Set(needs.packages.flatMap((name) => [...installedFor(locked, name)]));
  return [
    ...[...files].filter(
      (file) =>
        !READ_WITHOUT_EFFECT.some((exception) => exception.file.test(file)) &&
        // A file that no step knows selects every step.
        isKnown(steps, file) &&
        !needs.files.some((input) => doesRead(input, file)),
    ),
    ...[...used.packages]
      .filter(([location]) => !installed.has(location))
      .map(([location, file]) => `${location}/${file}`),
  ];
};

/**
 * What selects a step although the step does not read it.
 * @param {Step} step - The step.
 * @param {Used} used - What it used.
 * @param {{ readonly locked: import("./changes.mjs").LockedPackages, readonly files: readonly string[] }} repository - The entries of the lock file and the files.
 * @returns {string[]} The files and the packages.
 */
const notRead = (step, used, { files, locked }) => [
  ...files.filter(
    (file) =>
      step.inputs.files.some((input) => doesRead(input, file)) &&
      !used.files.has(file) &&
      !STATED_WITHOUT_USE.some(
        (exception) => exception.step.test(labelOf(step)) && exception.file.test(file),
      ) &&
      !used.folders.has(path.dirname(file)),
  ),
  ...step.inputs.packages.filter(
    (name) => !used.packages.keys().some((location) => installedFor(locked, name).has(location)),
  ),
];

/**
 * Runs the command of a step under strace. It fails also when the step reads something else than scripts/steps.mjs states.
 * @param {string} command - The program.
 * @param {readonly string[]} commandArguments - Its arguments.
 * @param {{ readonly directory: string, readonly environment: Readonly<Record<string, string | undefined>> }} options - Where and how it runs.
 * @param {{ readonly step: Step, readonly steps: readonly Step[] }} traced - The step, and every step of the repository.
 * @returns {Promise<import("./child-process.mjs").CapturedRun>} The exit status and the output, with what differs at its end.
 */
const runTraced = async (command, commandArguments, options, { step, steps }) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-trace-`));
  try {
    const run = await runCaptured(
      "strace",
      [...STRACE, `--output=${path.join(directory, "process")}`, command, ...commandArguments],
      options,
    );
    if (run.status !== SUCCESS) {
      return run;
    }
    const [accesses, locked, files] = await Promise.all([
      readTrace(directory, options.directory),
      lockedPackages(),
      repositoryFiles(),
    ]);
    const used = usedBy(accesses, locked, files);
    const findings = [
      ...notStated(step, used, { locked, steps }).map(
        (name) => `reads ${name}, but scripts/steps.mjs does not state it`,
      ),
      ...notRead(step, used, { files, locked }).map(
        (name) => `does not read ${name}, but scripts/steps.mjs states it`,
      ),
    ];
    return {
      output: [
        run.output.trimEnd(),
        ...findings.map((finding) => `✖ ${labelOf(step)} ${finding}`),
      ].join("\n"),
      status: findings.length === EMPTY_LENGTH ? SUCCESS : 1,
    };
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

export { addCall, notRead, notStated, runTraced, usedBy };
