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
import { access, readFile } from "node:fs/promises";
import { bundledGo, writeGoWork } from "./go-environment.mjs";
import path from "node:path";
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
 * Whether a folder is missing.
 * @param {string} folder - Its path.
 * @returns {Promise<boolean>} True when nothing stands there.
 */
const isMissing = async (folder) => {
  try {
    await access(folder);
    return false;
  } catch {
    return true;
  }
};

/**
 * The folders with programs that npm puts in front of PATH for a package below the root, and that do not exist: npm names one in the folder of the package and in each folder above it, whether it is there or not.
 * @param {string} folder - The folder of the package, where npm starts its scripts.
 * @returns {Promise<string[]>} The folders. Those of the root and above it are the same for every task.
 */
const missingProgramFolders = async (folder) => {
  if (folder === REPOSITORY_ROOT || !folder.startsWith(`${REPOSITORY_ROOT}${path.sep}`)) {
    return [];
  }
  const programs = path.join(folder, "node_modules", ".bin");
  const above = await missingProgramFolders(path.dirname(folder));
  return (await isMissing(programs)) ? [programs, ...above] : above;
};

/**
 * The PATH of the command, without the folders of npm that do not exist. ttsc keeps what it prepared for the build of the plugin under the value of PATH: with the folder of the package in it, every fixture prepared the plugin again, which took longer than its check. No program is lost, because a folder that is not there has none.
 * @param {string} searched - The PATH of this process.
 * @returns {Promise<string>} The folders, in the same order.
 */
const pathOf = async (searched) => {
  const missing = new Set(await missingProgramFolders(process.cwd()));
  const folders = searched.split(path.delimiter);
  return folders.filter((folder) => !missing.has(folder)).join(path.delimiter);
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
  return {
    ...Object.fromEntries(kept),
    PATH: await pathOf(environment.PATH ?? ""),
    ...(isTraced ? TASK_ENVIRONMENT : PLUGIN_ENVIRONMENT),
  };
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
