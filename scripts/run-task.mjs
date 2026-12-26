// Runs the command of a task of Turborepo. Every task of turbo.json starts it, from the scripts of package.json: node scripts/run-task.mjs <program> <arguments>. The program go is the toolchain that comes with ttsc.
//
// Turborepo stores a result under what turbo.json states that the task reads. A file that the task reads and turbo.json does not state would bring back an old green result, so on Linux the command runs under strace, and the task fails, which stores nothing, when the two differ (scripts/trace.mjs). A traced task runs as in continuous integration (CI is set), where a missing tool fails a test: a test that skipped itself must not be stored as one that passed.
import { ARGUMENTS_START, CACHE_KEY_PATH, NO_C_COMPILER, PROJECT_NAME } from "./settings.mjs";
import { bundledGo, writeGoWork } from "./go-environment.mjs";
import { ROOT_PACKAGE } from "./statement.mjs";
import { readFile } from "node:fs/promises";
import { runInherited } from "./child-process.mjs";
import { runTraced } from "./trace.mjs";

const GO = "go";
// What Turborepo is configured with, the token of its cache among it. It hands these variables on to a task, and no task needs one.
const TURBOREPO_VARIABLES = "TURBO_";

/**
 * The environment of the command.
 * @param {Readonly<Record<string, string | undefined>>} environment - The one of this process.
 * @returns {Record<string, string | undefined>} The same without the variables of Turborepo, and without a C compiler.
 */
const environmentOf = (environment) => {
  const others = Object.entries(environment).filter(
    ([name]) => !name.startsWith(TURBOREPO_VARIABLES),
  );
  return { ...Object.fromEntries(others), ...NO_C_COMPILER };
};

/**
 * Whether the task has to prove what it reads.
 * @returns {Promise<boolean>} True when Turborepo runs it and scripts/test.mjs has found strace.
 */
const isTraced = async () => {
  if ((process.env.TURBO_HASH ?? "") === "") {
    return false;
  }
  const { traced } = /** @type {{ traced?: boolean }} */ (
    JSON.parse(await readFile(CACHE_KEY_PATH, "utf8"))
  );
  return traced ?? false;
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
 * Runs the command, under strace when it has to prove what it reads.
 * @param {readonly string[]} command - The program and its arguments.
 * @returns {Promise<number>} The exit status.
 */
const runTask = async ([started = "", ...commandArguments]) => {
  const environment = environmentOf(process.env);
  const options = { directory: process.cwd(), environment };
  const program = await programOf(started);
  if (!(await isTraced())) {
    return runInherited(program, commandArguments, options);
  }
  const {
    TURBO_HASH: hash = "",
    npm_lifecycle_event: task = "",
    npm_package_name: name = "",
  } = process.env;
  const { output, status } = await runTraced(
    [program, ...commandArguments],
    { ...options, environment: { ...environment, CI: "true" } },
    { hash, packageName: name === PROJECT_NAME ? ROOT_PACKAGE : name, task },
  );
  console.log(output);
  return status;
};

process.exitCode = await runTask(process.argv.slice(ARGUMENTS_START));
