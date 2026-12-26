// Runs the command of a task of Turborepo. Every task of turbo.json starts it, from the scripts of package.json: node scripts/run-task.mjs <program> <arguments>. The program go is the toolchain that comes with ttsc.
//
// Turborepo stores a result under what turbo.json states that the task reads. A file that the task reads and turbo.json does not state would bring back an old green result, so on Linux the command runs under strace, and the task fails, which stores nothing, when the two differ (scripts/trace.mjs). Where no program is missing, a traced task runs as in continuous integration (CI is set), so that its result is the same there. Where one is missing, a test may skip itself, and turbo-cache-key.json keeps that result apart.
import {
  ARGUMENTS_START,
  CACHE_KEY_PATH,
  EMPTY_LENGTH,
  KEPT_VARIABLES,
  PLUGIN_ENVIRONMENT,
  PROJECT_NAME,
  REPOSITORY_ROOT,
  TASK_ENVIRONMENT,
} from "./settings.mjs";
import { ROOT_PACKAGE, readConfiguration } from "./statement.mjs";
import { bundledGo, writeGoWork } from "./go-environment.mjs";
import { readFile } from "node:fs/promises";
import { requireInstalled } from "./current-packages.mjs";
import { runInherited } from "./child-process.mjs";
import { runTraced } from "./trace.mjs";

const GO = "go";
// What Turborepo is configured with, the token of its cache among it. It hands these variables on to a task, and no task needs one.
const TURBOREPO_VARIABLES = "TURBO_";

/**
 * The names of the variables that turbo.json hands on: those of the network and of the caches of Go, and those that a task states.
 * @returns {Promise<string[]>} The names.
 */
const statedVariables = async () => {
  const { globalPassThroughEnv: handedOn = [], tasks } = await readConfiguration();
  return [handedOn, ...Object.values(tasks).map(({ env = [] }) => env)].flat();
};

/**
 * The environment of the command. The result of a traced task is stored for every computer, so it gets no other variable than those named here and in turbo.json: npm and Turborepo hand on more, for example NODE_OPTIONS.
 * @param {Readonly<Record<string, string | undefined>>} environment - The one of this process.
 * @param {boolean} isTraced - Whether the task has to prove what it reads.
 * @returns {Promise<Record<string, string | undefined>>} The variables.
 */
const environmentOf = async (environment, isTraced) => {
  const stated = new Set(await statedVariables());
  const names = stated.union(new Set(KEPT_VARIABLES));
  const kept = Object.entries(environment).filter(([name]) =>
    isTraced ? names.has(name) : !name.startsWith(TURBOREPO_VARIABLES),
  );
  return { ...Object.fromEntries(kept), ...(isTraced ? TASK_ENVIRONMENT : PLUGIN_ENVIRONMENT) };
};

/**
 * What scripts/cache-key.mjs found on this computer.
 * @returns {Promise<{ readonly missing: readonly string[], readonly traced: boolean }>} The programs without which a test skips itself, and whether the task has to prove what it reads: not when somebody starts it without Turborepo.
 */
const computer = async () => {
  if ((process.env.TURBO_HASH ?? "") === "") {
    return { missing: [], traced: false };
  }
  // Turborepo can be started without scripts/test.mjs, which looks at them too.
  await requireInstalled(REPOSITORY_ROOT);
  return /** @type {{ missing: string[], traced: boolean }} */ (
    JSON.parse(await readFile(CACHE_KEY_PATH, "utf8"))
  );
};

/**
 * The program that runs.
 * @param {string} name - The first argument.
 * @returns {Promise<string>} Its name or its path.
 */
const programOf = async (name) => {
  if (name !== GO) {
    return name;
  }
  await writeGoWork();
  return bundledGo();
};

/**
 * Says what this process waits for when somebody interrupts the run: the command gets the signal too and ends, and then its trace is deleted.
 * @param {string} signal - The signal.
 */
const explainSignal = (signal) => {
  console.error(`${signal}: waiting for the command to end`);
};

/**
 * What Turborepo says about the task: the hash under which it stores the result, the package and the task.
 * @param {Readonly<Record<string, string | undefined>>} environment - The environment of this process.
 * @returns {{ readonly hash: string, readonly packageName: string, readonly task: string }} The answer.
 */
const taskOf = ({
  TURBO_HASH: hash = "",
  npm_lifecycle_event: task = "",
  npm_package_name: name = "",
}) => ({ hash, packageName: name === PROJECT_NAME ? ROOT_PACKAGE : name, task });

/**
 * Runs the command, under strace when it has to prove what it reads.
 * @param {readonly string[]} command - The program and its arguments.
 * @returns {Promise<number>} The exit status.
 */
const runTask = async ([started = "", ...commandArguments]) => {
  const { missing, traced } = await computer();
  const environment = await environmentOf(process.env, traced);
  const options = { directory: process.cwd(), environment };
  const program = await programOf(started);
  if (!traced) {
    return runInherited(program, commandArguments, options);
  }
  const isComplete = missing.length === EMPTY_LENGTH;
  const { output, status } = await runTraced(
    [program, ...commandArguments],
    isComplete ? { ...options, environment: { ...environment, CI: "true" } } : options,
    { ...taskOf(process.env), isComplete },
  );
  console.log(output);
  return status;
};

process.on("SIGINT", explainSignal);
process.on("SIGTERM", explainSignal);
process.exitCode = await runTask(process.argv.slice(ARGUMENTS_START));
