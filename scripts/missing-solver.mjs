// What "npm test" leaves out on a computer that cannot get z3, for example without a network: the tasks that need it. In continuous integration nothing is left out, so its build fails there.
import { PACKAGES_PATH, SUCCESS } from "./settings.mjs";
import { access } from "node:fs/promises";
import path from "node:path";

/**
 * The tasks of turbo.json by their name.
 * @typedef {Readonly<Record<string, { readonly dependsOn?: readonly string[] }>>} Tasks
 */

const BUILD = "#build:z3";
const NEEDS_SOLVER = /#build:z3(?:-packages)?$|^build:z3$/u;

/**
 * Whether the z3 package of this computer is built.
 * @returns {Promise<boolean>} True when it is.
 */
const isBuilt = async () => {
  try {
    await access(path.join(PACKAGES_PATH, `z3-${process.platform}-${process.arch}`, "bin"));
    return true;
  } catch {
    return false;
  }
};

/**
 * The tasks that need z3.
 * @param {Tasks} tasks - The tasks of turbo.json.
 * @returns {string[]} Their names.
 */
const tasksWithSolver = (tasks) => {
  return Object.keys(tasks).filter((name) => {
    const { dependsOn = [] } = tasks[name];
    return dependsOn.some((needed) => NEEDS_SOLVER.test(needed));
  });
};

/**
 * The tasks that cannot run on this computer, because z3 is missing and cannot be built.
 * @param {Tasks} tasks - The tasks of turbo.json.
 * @param {(names: readonly string[]) => Promise<number>} run - Runs tasks and returns the exit status.
 * @returns {Promise<readonly string[]>} Their names.
 */
const tasksWithoutSolver = async (tasks, run) => {
  const { CI = "", GITHUB_ACTIONS = "" } = process.env;
  if (CI + GITHUB_ACTIONS !== "" || (await isBuilt())) {
    return [];
  }
  const status = await run(Object.keys(tasks).filter((name) => name.endsWith(BUILD)));
  if (status === SUCCESS) {
    return [];
  }
  const names = tasksWithSolver(tasks);
  console.log(`NOTICE: z3 is missing and cannot be built. Not checked: ${names.join(", ")}`);
  return names;
};

export { tasksWithoutSolver };
