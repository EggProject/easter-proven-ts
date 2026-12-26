// What "npm test" leaves out on a computer that cannot get z3, for example without a network: the tasks that need it. In continuous integration nothing is left out, so its build fails there.
import { EMPTY_LENGTH, SUCCESS } from "./settings.mjs";

/**
 * The tasks of turbo.json by their name.
 * @typedef {Readonly<Record<string, { readonly dependsOn?: readonly string[] }>>} Tasks
 */

// The build of the z3 of this computer, and that of every platform. Both keep the files that are in place.
const BUILD = /#build:z3(?:-packages)?$/u;

/**
 * The name of a task without its package.
 * @param {string} name - The name, with its package or without.
 * @returns {string} The name without it.
 */
const shortName = (name) => name.slice(name.indexOf("#") + "#".length);

/**
 * The chosen tasks that need a build.
 * @param {Tasks} tasks - The tasks of turbo.json.
 * @param {readonly string[]} chosen - The names of the tasks that are going to run.
 * @param {string} build - The name of the build.
 * @returns {string[]} Their names.
 */
const tasksThatNeed = (tasks, chosen, build) => {
  return chosen.filter((name) => {
    const { dependsOn = [] } = tasks[name];
    return dependsOn.some((needed) => shortName(needed) === shortName(build));
  });
};

/**
 * The tasks that need z3 and cannot get it on this computer.
 * @param {Tasks} tasks - The tasks of turbo.json.
 * @param {readonly string[]} chosen - The names of the tasks that are going to run.
 * @param {(names: readonly string[]) => Promise<number>} run - Runs tasks and returns the exit status.
 * @returns {Promise<readonly string[]>} Their names.
 */
const tasksWithoutSolver = async (tasks, chosen, run) => {
  const { CI = "", GITHUB_ACTIONS = "" } = process.env;
  const isRemote = CI + GITHUB_ACTIONS !== "";
  const builds = isRemote ? [] : Object.keys(tasks).filter((name) => BUILD.test(name));
  const leftOut = [];
  for (const build of builds) {
    const needing = tasksThatNeed(tasks, chosen, build);
    // oxlint-disable-next-line eslint/no-await-in-loop -- both write the package of this computer
    const status = needing.length === EMPTY_LENGTH ? SUCCESS : await run([build]);
    if (status !== SUCCESS) {
      console.log(`NOTICE: z3 cannot be built (${build}). Not checked: ${needing.join(", ")}`);
      leftOut.push(...needing);
    }
  }
  return leftOut;
};

export { tasksWithoutSolver };
