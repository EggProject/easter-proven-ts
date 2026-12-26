// Runs the checks of the repository with Turborepo: "npm test" runs the tests, and names run only the checks of these kinds, among them the linters, the check of the format and the build of the plugin and of the z3 packages, which run only by their name. turbo.json has every task with what it reads; the kind of a task stands after "check:" in its name, and a build is of the kind build.
//
// Turborepo leaves out what the change does not affect, compared with the commit where the branch left main, and takes a result that it has already from its cache. --all does not look at the change. The cache on the server is used when the environment has its variables (README.md, Development).
import {
  CACHE_KEY_PATH,
  EMPTY_LENGTH,
  MAIN_BRANCH,
  REPOSITORY_ROOT,
  SUCCESS,
  TURBOREPO_CONFIGURATION_PATH,
  TURBOREPO_PATH,
} from "./settings.mjs";
import { readFile, writeFile } from "node:fs/promises";
import { runCaptured, runInherited } from "./child-process.mjs";
import os from "node:os";
import { parseArgs as parseArguments } from "node:util";

const KIND = /(?:^|#)(?:check:)?(?<kind>[^#:]+)(?=:|$)/u;
// They run only when their name is given.
const NO_TESTS = new Set(["build", "format", "lint-go", "lint-typescript"]);
// Each of these uses every processor by itself, and the linter of TypeScript needs the packages of the examples, which their tests install again.
const ALONE = new Set(["lint-go", "lint-typescript", "renaming", "solver"]);
const ONE_AT_A_TIME = 1;

// The name and the version of a Linux distribution. The number of a smaller release is left out: GitHub and we get those at different times.
const SYSTEM_LINE = /^(?:ID|VERSION_ID)=.*$/gmu;

/**
 * The system that the programs of this computer come from.
 * @returns {Promise<string>} Its name and version.
 */
const systemVersion = async () => {
  if (process.platform === "linux") {
    const description = await readFile("/etc/os-release", "utf8");
    return (description.match(SYSTEM_LINE) ?? []).join(" ");
  }
  return os.release();
};

/**
 * The tasks of turbo.json by their kind.
 * @returns {Promise<ReadonlyMap<string, readonly string[]>>} The names of the tasks as Turborepo takes them.
 */
const tasksByKind = async () => {
  const { tasks } = /** @type {{ tasks: Readonly<Record<string, unknown>> }} */ (
    JSON.parse(await readFile(TURBOREPO_CONFIGURATION_PATH, "utf8"))
  );
  return Map.groupBy(Object.keys(tasks), (name) => KIND.exec(name)?.groups?.kind ?? "");
};

/**
 * Writes what tells the results of this computer from those of another: a stored result is valid only for the same system and the same Node.js, and one of a task that was not traced never stands for one that was (scripts/run-task.mjs).
 * @returns {Promise<void>} When it is written.
 * @throws {Error} When continuous integration has no strace: its results have to be traced.
 */
const writeCacheKey = async () => {
  const { status } = await runCaptured("strace", ["--version"], {});
  const { CI = "", GITHUB_ACTIONS = "" } = process.env;
  if (status !== SUCCESS && CI + GITHUB_ACTIONS !== "") {
    throw new Error("strace is missing, and without it no task proves what it reads");
  }
  const key = {
    architecture: process.arch,
    node: process.version,
    platform: process.platform,
    system: await systemVersion(),
    traced: process.platform === "linux" && status === SUCCESS,
  };
  await writeFile(CACHE_KEY_PATH, `${JSON.stringify(key)}\n`);
};

/**
 * Whether Git has the commit that the change is compared with. The container has a checkout without a history.
 * @param {string} base - The name of the commit.
 * @returns {Promise<boolean>} True when it does.
 */
const hasCommit = async (base) => {
  const { status } = await runCaptured("git", ["rev-parse", "--verify", `${base}^0`], {
    directory: REPOSITORY_ROOT,
  });
  return status === SUCCESS;
};

/**
 * Runs tasks with Turborepo.
 * @param {readonly string[]} tasks - The names of the tasks.
 * @param {number} limit - How many run side by side.
 * @param {{ readonly base: string, readonly options: readonly string[] }} comparison - The commit that the change is compared with, and the option that leaves out what the change does not affect.
 * @returns {Promise<number>} The exit status.
 */
const runTasks = async (tasks, limit, { base, options }) => {
  if (tasks.length === EMPTY_LENGTH) {
    return SUCCESS;
  }
  // A failure stops only what needs the failed task.
  const run = [`--concurrency=${String(limit)}`, "--continue=dependencies-successful"];
  return runInherited(TURBOREPO_PATH, ["run", ...tasks, ...options, ...run], {
    directory: REPOSITORY_ROOT,
    environment: { TURBO_TELEMETRY_DISABLED: "1", ...process.env, TURBO_SCM_BASE: base },
  });
};

/**
 * What a run compares the change with.
 * @param {boolean} isEverything - Whether the run does not look at the change.
 * @returns {Promise<{ readonly base: string, readonly options: readonly string[] }>} The commit, and the option of Turborepo.
 */
const comparisonOf = async (isEverything) => {
  const { TURBO_SCM_BASE: base = MAIN_BRANCH } = process.env;
  if (isEverything) {
    return { base, options: [] };
  }
  if (await hasCommit(base)) {
    return { base, options: ["--affected"] };
  }
  console.log(`Git does not have ${base}, so nothing is left out.`);
  return { base, options: [] };
};

/**
 * Requires that every name is a kind, because a misspelled one must never pass without a check.
 * @param {readonly string[]} names - The names that were given.
 * @param {ReadonlyMap<string, readonly string[]>} kinds - The tasks by their kind.
 * @returns {void}
 * @throws {Error} When a name is no kind.
 */
const requireKnown = (names, kinds) => {
  const unknown = names.filter((name) => !kinds.has(name));
  if (unknown.length === EMPTY_LENGTH) {
    return;
  }
  const known = kinds.keys().toArray().join(", ");
  throw new Error(`no check is named ${unknown.join(", ")}; the names: ${known}`);
};

const { positionals, values } = parseArguments({
  allowPositionals: true,
  options: { all: { default: false, type: "boolean" } },
});
const kinds = await tasksByKind();
requireKnown(positionals, kinds);
const tests = kinds
  .keys()
  .filter((kind) => !NO_TESTS.has(kind))
  .toArray();
const chosen = positionals.length === EMPTY_LENGTH ? tests : positionals;
const tasks = Map.groupBy(new Set(chosen), (kind) => ALONE.has(kind));
/**
 * The tasks of the chosen kinds that run together with others, or alone.
 * @param {boolean} isAlone - Whether they run alone.
 * @returns {string[]} The names.
 */
const chosenTasks = (isAlone) =>
  (tasks.get(isAlone) ?? []).flatMap((kind) => kinds.get(kind) ?? []);
const comparison = await comparisonOf(values.all);
await writeCacheKey();
const together = await runTasks(chosenTasks(false), os.availableParallelism(), comparison);
const alone = await runTasks(chosenTasks(true), ONE_AT_A_TIME, comparison);
process.exitCode = together === SUCCESS ? alone : together;
