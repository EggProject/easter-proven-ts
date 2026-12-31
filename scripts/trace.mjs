// Runs the command of a task of Turborepo under strace and compares the files of the repository that it read with what turbo.json states. A file that it reads and does not state would bring back an old result after a change of that file; one that it states and does not read would run the task for nothing. Both fail the task. The npm packages of the root need no statement: Turborepo counts their entries in the lock file for every task.
import {
  EMPTY_LENGTH,
  PROJECT_NAME,
  REPOSITORY_ROOT,
  SUCCESS,
  TOOLS_DIRECTORY,
} from "./settings.mjs";
import { LITERAL_START, askTurborepo, isStated } from "./statement.mjs";
import { READ_WITHOUT_EFFECT, STATED_WITHOUT_USE } from "./trace-exceptions.mjs";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { readTrace, runUnderStrace } from "./system-calls.mjs";
import { foreignFiles } from "./surroundings.mjs";
import os from "node:os";
import path from "node:path";
import { repositoryFiles } from "./repository-files.mjs";

/**
 * Links that npm made to our own packages: the folder of the link, and the folder of the package, both from the root of the repository.
 * @typedef {Pick<ReadonlyMap<string, string>, "get">} Links
 */

/**
 * What a task states.
 * @typedef {import("./statement.mjs").Statement} Statement
 */

/**
 * What a task used of the repository: files by their path from its root, the folders that it listed, those that it listed or asked for, paths where it looked for a file and found none, and what it opened.
 * @typedef {{ readonly files: ReadonlySet<string>, readonly folders: ReadonlySet<string>, readonly reached: ReadonlySet<string>, readonly missing: ReadonlySet<string>, readonly opened: ReadonlySet<string> }} Used
 */

const FAILURE = 1;
// The folder of an npm package of the root, at the start of a path.
const PACKAGE_FOLDER = /^node_modules\/(?:@[^/]+\/)?[^/]+/u;
// A path of the repository that no change can touch: what npm, Git, Turborepo, Next.js and our own builds put there.
const NOT_IN_A_CHANGE = new RegExp(
  String.raw`^(?:\.cache|${RegExp.escape(TOOLS_DIRECTORY)}|packages/(?:plugin|types)/LICENSE|packages/z3-[^/]+/bin|turbo-cache-key\.json)(?:/|$)|(?:^|/)(?:\.git|\.next|\.turbo|dist|go\.work(?:\.\w+)?|next-env\.d\.ts|node_modules)(?:/|$)`,
  "u",
);
// A file that nobody has. A task that lists a folder and reads some of its files would also read a new one that is named like those.
const ADDED_FILE = "a-new-file";
// Of a file with one of these endings, or without one, every program here asks by its full name.
const NAMED_FILES = new Set(["", ".cjs", ".json", ".mod"]);

/**
 * The path of a file or folder from the root of the repository, with a package that is a link to our own source as that source.
 * @param {string} location - The absolute path.
 * @param {Links} links - The links.
 * @returns {string} The path; one that begins with ".." is outside of the repository.
 */
const repositoryPath = (location, links) => {
  const relative = path.relative(REPOSITORY_ROOT, location);
  const link = PACKAGE_FOLDER.exec(relative)?.[EMPTY_LENGTH] ?? "";
  return `${links.get(link) ?? link}${relative.slice(link.length)}`;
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
 * Whether a step listed the folder of a file.
 * @param {string} file - The file.
 * @param {ReadonlySet<string>} folders - The folders that the step listed; the root is empty.
 * @returns {boolean} True when it did.
 */
const isListed = (file, folders) => folders.has(path.dirname(`/${file}`).slice("/".length));

/**
 * A name with its small letters as capital ones and the other way round, as ttsc writes it.
 * @param {string} name - The name.
 * @returns {string} The other spelling.
 */
const otherCase = (name) => {
  return name.replaceAll(/[a-z]/giu, (letter) => {
    const small = letter.toLowerCase();
    return letter === small ? letter.toUpperCase() : small;
  });
};

/**
 * The questions by which ttsc learns whether a file system tells small letters from capital ones: it lists a folder, looks for one of its names in the other case, and asks for the name itself when it finds nothing. Which name it takes depends on the order in which the computer lists the folder, and what the file holds changes nothing. It never opens the file, so one that the task opened counts.
 * @param {Pick<Used, "folders" | "missing" | "opened">} used - The folders that the task listed, where it found nothing, and what it opened.
 * @param {ReadonlySet<string>} known - The files and the folders of the repository.
 * @returns {Set<string>} Both spellings of each name, or only the other one of a file that the task opened.
 */
const caseQuestions = ({ folders, missing, opened }, known) => {
  const spellings = [...missing]
    .filter((file) => isListed(file, folders))
    .map((file) => [file, path.join(path.dirname(file), otherCase(path.basename(file)))])
    .filter(([, name = ""]) => known.has(name));
  return new Set(spellings.flat().filter((name) => !opened.has(name)));
};

/**
 * Sorts the accesses of a step by what they mean for the repository.
 * @param {import("./system-calls.mjs").Accesses} accesses - The accesses.
 * @param {{ readonly files: readonly string[], readonly links: Links }} repository - The files of the repository and the links to our own packages.
 * @returns {Used} What the step used.
 */
const usedBy = ({ found, listed, missing, opened }, { files, links }) => {
  /**
   * Turns absolute paths into paths of the repository.
   * @param {ReadonlySet<string>} locations - The absolute paths.
   * @returns {string[]} The paths, without those that no change can touch.
   */
  const inRepository = (locations) => {
    const paths = [...locations].map((location) => repositoryPath(location, links));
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
    opened: new Set(inRepository(opened)),
    reached: listedFolders.union(new Set(asked.filter((folder) => folders.has(folder)))),
  };
};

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
 * What a task read although a change of it would not run the task again.
 * @param {Statement} statement - What the task states.
 * @param {Used} used - What it used.
 * @param {readonly string[]} known - The files of the repository.
 * @returns {string[]} The files and the folders.
 */
const notStated = ({ files: stated, name, patterns }, used, known) => {
  const exceptions = READ_WITHOUT_EFFECT.filter((one) => one.task?.test(name) ?? true);
  const questions = caseQuestions(
    used,
    new Set(known.flatMap((file) => [file, ...ancestorsOf(file)])),
  );
  const read = used.files.difference(questions);
  const possible = [...read]
    .filter((file) => !NAMED_FILES.has(path.extname(file)) && isListed(file, used.folders))
    .map((file) => path.join(path.dirname(file), `${ADDED_FILE}${path.extname(file)}`));
  const absent = used.missing.difference(questions).union(new Set(possible));
  const starts = patterns
    .flat()
    .map((pattern) => LITERAL_START.exec(pattern)?.[EMPTY_LENGTH] ?? "");
  /**
   * Whether a path is a folder on the way to a stated one, with which it counts.
   * @param {string} folder - The path, with a slash at its end.
   * @returns {boolean} True when it is.
   */
  const isOnTheWay = (folder) => starts.some((start) => start.startsWith(folder));
  /**
   * Whether the task does not run for a change of a file that can change its result.
   * @param {string} file - The file.
   * @returns {boolean} True when it does not.
   */
  const isUnnoticed = (file) => {
    const isCounted = absent.has(file)
      ? isStated(file, patterns) || isOnTheWay(`${file}/`)
      : stated.has(file);
    return !isCounted && exceptions.every((exception) => !exception.file.test(file));
  };
  return [
    ...[...read.union(absent)].filter((file) => isUnnoticed(file)),
    ...foldersNotStated(used, known, isUnnoticed).filter((folder) => !isOnTheWay(folder)),
  ];
};

/**
 * What runs a task again although the task does not read it.
 * @param {Statement} statement - What the task states.
 * @param {Used} used - What it used.
 * @returns {string[]} The files.
 */
const notRead = ({ name, own }, used) => {
  const exceptions = STATED_WITHOUT_USE.filter((exception) => exception.task.test(name));
  const unread = own.filter((file) => !used.files.has(file) && !isListed(file, used.folders));
  return unread.filter((file) => exceptions.every((exception) => !exception.used.test(file)));
};

/**
 * Compares what a task used with what it states.
 * @param {Statement} statement - What it states.
 * @param {Used} used - What it used.
 * @param {{ readonly isComplete: boolean, readonly known: readonly string[] }} repository - Whether every program is there, because a test that skips itself without one does not read its files, and the files of the repository.
 * @returns {string[]} One line for each difference.
 */
const compare = (statement, used, { isComplete, known }) => {
  const unread = isComplete ? notRead(statement, used) : [];
  return [
    ...notStated(statement, used, known).map(
      (file) => `✖ ${statement.name} reads ${file}, but turbo.json does not state it`,
    ),
    ...unread.map((file) => `✖ ${statement.name} does not read ${file}, but turbo.json states it`),
  ];
};

/**
 * The links of npm to our own packages.
 * @returns {Promise<Links>} The links.
 */
const ownLinks = async () => {
  const text = await readFile(path.join(REPOSITORY_ROOT, "package-lock.json"), "utf8");
  const { packages } =
    /** @type {{ packages: Readonly<Record<string, { link?: boolean, resolved?: string }>> }} */ (
      JSON.parse(text)
    );
  const links = Object.entries(packages).filter(([, { link = false }]) => link);
  return new Map(links.map(([location, { resolved = "" }]) => [location, resolved]));
};

/**
 * Adds to the run of a task what differs from its statement. What a failed task read says nothing: it may have ended early.
 * @param {import("./child-process.mjs").CapturedRun} run - The run.
 * @param {import("./system-calls.mjs").Accesses} accesses - What its processes accessed.
 * @param {{ readonly ask: () => Promise<Statement>, readonly hash: string, readonly isComplete: boolean }} started - Asks what the task states, the hash under which Turborepo is going to store the result, and whether every program is there without which a test skips itself.
 * @returns {Promise<import("./child-process.mjs").CapturedRun>} The run; a failed one when something differs.
 */
const judge = async (run, accesses, { ask, hash, isComplete }) => {
  if (run.status !== SUCCESS) {
    return run;
  }
  const [statement, files, links] = await Promise.all([ask(), repositoryFiles(), ownLinks()]);
  const known = new Set(files);
  const foreign = await foreignFiles(
    accesses.found,
    (file) => known.has(file) || NOT_IN_A_CHANGE.test(file),
  );
  const differences = [
    ...foreign.map(
      (file) => `✖ ${statement.name} reads ${file}, which no commit has: move or delete it`,
    ),
    // Turborepo computed the hash before the run. The result belongs to other files when somebody has changed one since then.
    ...(statement.hash === hash
      ? []
      : [`✖ a file that ${statement.name} states changed in the run`]),
    ...compare(statement, usedBy(accesses, { files, links }), { isComplete, known: files }),
  ];
  return {
    output: [run.output.trimEnd(), ...differences].join("\n"),
    status: differences.length === EMPTY_LENGTH ? SUCCESS : FAILURE,
  };
};

/**
 * Runs the command of a task under strace. It fails also when the task reads something else than turbo.json states.
 * @param {readonly string[]} command - The program and its arguments.
 * @param {{ readonly directory: string, readonly environment: Readonly<Record<string, string | undefined>> }} options - Where and how it runs.
 * @param {{ readonly hash: string, readonly isComplete: boolean, readonly packageName: string, readonly task: string }} traced - The hash of the task, whether every program is there without which a test skips itself, the package of the task and the task.
 * @returns {Promise<import("./child-process.mjs").CapturedRun>} The exit status and the output, with what differs at its end.
 */
const runTraced = async (command, options, { hash, isComplete, packageName, task }) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-trace-`));
  try {
    const run = await runUnderStrace(command, options, directory);
    const accesses = await readTrace(directory, options.directory);
    return await judge(run, accesses, {
      ask: async () => askTurborepo(packageName, task, options.environment),
      hash,
      isComplete,
    });
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

export { notRead, notStated, runTraced, usedBy };
