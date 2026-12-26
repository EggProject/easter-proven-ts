// What "npm test" leaves out on a computer that cannot get z3, for example without a network: the tasks that need it. In continuous integration nothing is left out, so its build fails there.
import { EMPTY_LENGTH, NO_NETWORK } from "./settings.mjs";

/**
 * The tasks of turbo.json by their name.
 * @typedef {Readonly<Record<string, { readonly dependsOn?: readonly string[] }>>} Tasks
 */

/**
 * How Turborepo is asked and started: the names of the tasks that a run would start, and a run with its exit status.
 * @typedef {{ readonly plan: (names: readonly string[]) => Promise<readonly string[]>, readonly run: (names: readonly string[]) => Promise<number> }} Turborepo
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
 * The builds of z3 that a run would start and that fail without a network. Every other failure is a defect: the run starts such a build again and fails with it.
 * @param {readonly string[]} chosen - The names of the tasks that are going to run.
 * @param {Turborepo} turborepo - Asks and starts Turborepo.
 * @returns {Promise<readonly string[]>} The names of those without one.
 */
const buildsWithoutNetwork = async (chosen, { plan, run }) => {
  const planned = await plan(chosen);
  const builds = planned.filter((name) => BUILD.test(name));
  const failed = [];
  for (const build of builds) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- both write the package of this computer
    if ((await run([build])) === NO_NETWORK) {
      failed.push(build);
    }
  }
  return failed;
};

/**
 * The tasks that need z3 and cannot get it on this computer.
 * @param {Tasks} tasks - The tasks of turbo.json.
 * @param {readonly string[]} chosen - The names of the tasks that are going to run.
 * @param {Turborepo} turborepo - Asks and starts Turborepo.
 * @returns {Promise<readonly string[]>} Their names.
 */
const tasksWithoutSolver = async (tasks, chosen, turborepo) => {
  const { CI = "", GITHUB_ACTIONS = "" } = process.env;
  if (chosen.length === EMPTY_LENGTH || CI + GITHUB_ACTIONS !== "") {
    return [];
  }
  const failed = await buildsWithoutNetwork(chosen, turborepo);
  const leftOut = failed.flatMap((build) => tasksThatNeed(tasks, chosen, build));
  if (leftOut.length !== EMPTY_LENGTH) {
    console.log(`NOTICE: z3 cannot be downloaded. Not checked: ${leftOut.join(", ")}`);
  }
  return leftOut;
};

export { tasksWithoutSolver };
