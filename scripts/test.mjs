// Runs the checks of the repository with Turborepo: "npm test" runs the tests, and names run only the checks of these kinds, among them the linters, the check of the format and the build of the plugin and of the z3 packages, which run only by their name. turbo.json has every task with what it reads; the kind of a task stands after "check:" in its name, and a build is of the kind build.
//
// Turborepo leaves out what the change does not affect, compared with the commit where the branch left main, and takes a result that it has already from its cache. --all does not look at the change. The cache on the server is used when the environment has its variables (README.md, Development).
import {
  EMPTY_LENGTH,
  MAIN_BRANCH,
  NO_TELEMETRY,
  REPOSITORY_ROOT,
  SUCCESS,
  TURBOREPO_CONFIGURATION_PATH,
  TURBOREPO_PATH,
} from "./settings.mjs";
import { currentSettings, packageSettings, writeCacheKey } from "./cache-key.mjs";
import { runCaptured, runCapturedBytes, runInherited } from "./child-process.mjs";
import os from "node:os";
import { parseArgs as parseArguments } from "node:util";
import { readFile } from "node:fs/promises";
import { tasksWithoutSolver } from "./missing-solver.mjs";
import { writeGoWork } from "./go-environment.mjs";

const KIND = /(?:^|#)(?:check:)?(?<kind>[^#:]+)(?=:|$)/u;
// They run only when their name is given.
const NO_TESTS = new Set(["build", "format", "lint-go", "lint-typescript"]);
// Each of these uses every processor by itself, and the linter of TypeScript needs the packages of the examples, which their tests install again.
const ALONE = new Set(["lint-go", "lint-typescript", "renaming", "solver"]);
const ONE_AT_A_TIME = 1;
const ROOT_USER = 0;

/**
 * The tasks of turbo.json.
 * @returns {Promise<Readonly<Record<string, { readonly dependsOn?: readonly string[] }>>>} The tasks by the name that Turborepo takes.
 */
const readTasks = async () => {
  const { tasks } =
    /** @type {{ tasks: Readonly<Record<string, { readonly dependsOn?: readonly string[] }>> }} */ (
      JSON.parse(await readFile(TURBOREPO_CONFIGURATION_PATH, "utf8"))
    );
  return tasks;
};

/**
 * Why Turborepo cannot leave out what the change does not affect.
 * @param {string} base - The commit that the change is compared with. The container has a checkout without a history.
 * @returns {Promise<string>} The reason; empty when it can.
 */
const reasonForEverything = async (base) => {
  const before = await runCaptured("git", ["show", `${base}:package.json`], {
    directory: REPOSITORY_ROOT,
  });
  if (before.status !== SUCCESS) {
    return `Git does not have ${base}`;
  }
  return packageSettings(before.output) === (await currentSettings())
    ? ""
    : `package.json has other settings than in ${base}`;
};

/**
 * Where and how Turborepo runs.
 * @param {string} base - The commit that the change is compared with.
 * @returns {{ readonly directory: string, readonly environment: Readonly<Record<string, string | undefined>> }} The options.
 */
const optionsOfTurborepo = (base) => {
  return {
    directory: REPOSITORY_ROOT,
    environment: {
      ...NO_TELEMETRY,
      ...process.env,
      // Two tasks of turbo.json name it: root reads every file, so a test of an unreadable one skips itself.
      RUNS_AS_ROOT: String(process.getuid?.() === ROOT_USER),
      TURBO_SCM_BASE: base,
    },
  };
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
  return runInherited(
    TURBOREPO_PATH,
    ["run", ...tasks, ...options, ...run],
    optionsOfTurborepo(base),
  );
};

/**
 * The tasks that a run would start, those that others need among them.
 * @param {readonly string[]} tasks - The names of the tasks.
 * @param {{ readonly base: string, readonly options: readonly string[] }} comparison - As for a run.
 * @returns {Promise<string[]>} Their names, each with its package.
 * @throws {Error} When Turborepo fails.
 */
const plannedTasks = async (tasks, { base, options }) => {
  const words = ["run", ...tasks, ...options, "--dry=json"];
  const { errors, output, status } = await runCapturedBytes(
    TURBOREPO_PATH,
    words,
    optionsOfTurborepo(base),
  );
  if (status !== SUCCESS) {
    throw new Error(`turbo ${words.join(" ")}: ${errors}`);
  }
  const plan = /** @type {{ tasks: { taskId: string }[] }} */ (JSON.parse(output));
  return plan.tasks.map(({ taskId }) => taskId);
};

/**
 * What a run compares the change with.
 * @param {boolean} isEverything - Whether the run does not look at the change.
 * @returns {Promise<{ readonly base: string, readonly options: readonly string[] }>} The commit, and the option of Turborepo.
 */
const comparisonOf = async (isEverything) => {
  const { TURBO_SCM_BASE: given = "" } = process.env;
  const base = given === "" ? MAIN_BRANCH : given;
  if (isEverything) {
    return { base, options: [] };
  }
  const reason = await reasonForEverything(base);
  if (reason === "") {
    return { base, options: ["--affected"] };
  }
  console.log(`${reason}, so nothing is left out.`);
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
const everyTask = await readTasks();
const kinds = Map.groupBy(Object.keys(everyTask), (name) => KIND.exec(name)?.groups?.kind ?? "");
requireKnown(positionals, kinds);
const tests = kinds
  .keys()
  .filter((kind) => !NO_TESTS.has(kind))
  .toArray();
const chosen = positionals.length === EMPTY_LENGTH ? tests : positionals;
if (chosen === tests) {
  const others = [...NO_TESTS].join(" ");
  console.log(`These are the tests. The other checks run with: npm test -- ${others}`);
}
const tasks = Map.groupBy(new Set(chosen), (kind) => ALONE.has(kind));
const comparison = await comparisonOf(values.all);
await writeCacheKey();
// Before the tasks start, because a task that wrote it for the first time would disturb the build of the plugin.
await writeGoWork();
/**
 * The tasks of the chosen kinds that run together with others, or alone.
 * @param {boolean} isAlone - Whether they run alone.
 * @returns {string[]} The names.
 */
const chosenTasks = (isAlone) =>
  (tasks.get(isAlone) ?? []).flatMap((kind) => kinds.get(kind) ?? []);
const withoutComparison = { ...comparison, options: [] };
const leftOut = await tasksWithoutSolver(everyTask, [...chosenTasks(false), ...chosenTasks(true)], {
  plan: async (names) => plannedTasks(names, comparison),
  run: async (names) => runTasks(names, ONE_AT_A_TIME, withoutComparison),
});
const [several, single] = [false, true].map((isAlone) =>
  chosenTasks(isAlone).filter((name) => !leftOut.includes(name)),
);
const together = await runTasks(several, os.availableParallelism(), comparison);
const alone = await runTasks(single, ONE_AT_A_TIME, comparison);
process.exitCode = together === SUCCESS ? alone : together;
