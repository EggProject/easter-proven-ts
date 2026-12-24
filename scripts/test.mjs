// Runs the tests that a change affects: go vet and the Go tests of each package (with the Go toolchain bundled with ttsc), the tests of the scripts and of those of every skill, the fixtures, the renaming test, the test of the bundled solver and the example projects. scripts/steps.mjs has every step with what it reads, and scripts/affected.mjs selects from it, here and in the CI: a change that cannot be judged selects everything. The platform package of z3 for this platform is built first (scripts/build-solver-packages.mjs). A tool that is missing locally skips its tests with a notice; in continuous integration (CI or GITHUB_ACTIONS set) a missing tool fails the run.
//
// Arguments: names (vet, go, scripts, fixtures, renaming, solver, examples) select among the affected steps, and an unknown one fails, so that a misspelled name never passes without a test. --all runs every step, or every one of the given names. --base <commit> compares with another commit than the one where the branch left main. --list prints the name, the item and the command of the selected steps and runs nothing. --trace also proves with strace that each step reads what scripts/steps.mjs states, no more and no less (scripts/trace.mjs; Linux only).
import { ARGUMENTS_START, EMPTY_LENGTH, MILLISECONDS_IN_SECOND, SUCCESS } from "./settings.mjs";
import { buildSolverPackages, currentPlatform } from "./build-solver-packages.mjs";
import { bundledGo, writeGoWork } from "./go-environment.mjs";
import { describe, labelOf, readRequest, select } from "./affected.mjs";
import { GO } from "./go-steps.mjs";
import os from "node:os";
import { runCaptured } from "./child-process.mjs";
import { runTraced } from "./trace.mjs";

/**
 * A step.
 * @typedef {import("./steps.mjs").Step} Step
 */

const isContinuousIntegration =
  (process.env.CI ?? "") !== "" || (process.env.GITHUB_ACTIONS ?? "") !== "";

/**
 * Builds the z3 platform package of this platform, which the plugin and the tests use.
 * @returns {Promise<boolean>} True when it is built; false when it is unavailable locally.
 * @throws {Error} When it is unavailable in continuous integration.
 */
const solverAvailable = async () => {
  try {
    await buildSolverPackages([currentPlatform()]);
    return true;
  } catch (error) {
    if (isContinuousIntegration) {
      throw new Error("z3 is required in continuous integration", { cause: error });
    }
    console.warn(
      `NOTICE: z3 unavailable (${String(error)}); solver tests skip locally and fail in CI.`,
    );
    return false;
  }
};

/**
 * Runs a step and prints its output when it ended, so that the outputs of steps that run side by side do not mix.
 * @param {Step} step - The step.
 * @param {readonly Step[]} [traced] - Every step, when strace checks what this one reads.
 * @returns {Promise<string[]>} The label of the step when it failed, or nothing.
 */
const runStep = async (step, traced) => {
  const started = performance.now();
  const [program, ...commandArguments] = step.command;
  const command = program === GO ? await bundledGo() : program;
  const options = { directory: step.directory, environment: process.env };
  const { output, status } = await (traced === undefined
    ? runCaptured(command, commandArguments, options)
    : runTraced(command, commandArguments, options, { step, steps: traced }));
  const seconds = ((performance.now() - started) / MILLISECONDS_IN_SECOND).toFixed(1);
  console.log(
    `\n=== ${labelOf(step)} (${seconds} s)\n$ ${step.command.join(" ")}\n${output.trimEnd()}`,
  );
  return status === SUCCESS ? [] : [labelOf(step)];
};

/**
 * Runs steps, so many at a time, also after a failure.
 * @param {readonly Step[]} steps - The steps.
 * @param {number} limit - How many run side by side.
 * @param {readonly Step[]} [traced] - Every step, when strace checks what these read.
 * @returns {Promise<string[]>} The labels of the failed ones.
 */
const runSteps = async (steps, limit, traced) => {
  // The workers share the iterator, so each step goes to the first one that is free.
  const queue = steps.values();
  const workers = Array.from({ length: limit }, async () => {
    /**
     * The labels of the steps that failed here.
     * @type {string[]}
     */
    const failed = [];
    for (const step of queue) {
      // oxlint-disable-next-line eslint/no-await-in-loop -- a worker runs one step at a time
      failed.push(...(await runStep(step, traced)));
    }
    return failed;
  });
  const failures = await Promise.all(workers);
  return failures.flat();
};

/**
 * Runs the selected steps and sets the exit status.
 * @param {readonly Step[]} steps - The steps.
 * @param {readonly Step[]} [traced] - Every step, when strace checks what these read.
 * @returns {Promise<void>} When the steps ran.
 */
const run = async (steps, traced) => {
  const hasSolver = !steps.some(({ needsZ3 = false }) => needsZ3) || (await solverAvailable());
  if (steps.some(({ command }) => command[0] === GO)) {
    await writeGoWork();
  }
  const runnable = steps.filter(({ needsZ3 = false }) => hasSolver || !needsZ3);
  const together = runnable.filter(({ isParallel = false }) => isParallel);
  const alone = runnable.filter(({ isParallel = false }) => !isParallel);
  const failed = [
    ...(await runSteps(together, os.availableParallelism(), traced)),
    ...(await runSteps(alone, 1, traced)),
  ];
  if (failed.length > EMPTY_LENGTH) {
    console.error(`\nFailed: ${failed.join(", ")}.`);
    process.exitCode = 1;
  } else {
    console.log(`\nAll of ${String(runnable.length)} steps passed.`);
  }
};

const request = readRequest(process.argv.slice(ARGUMENTS_START));
const { selected, steps } = await select(request);
const chosen = selected.map(({ step }) => step);
// A linter and the check of the format run only when their name is given.
const isRun = (/** @type {Step} */ { isCheck = false, name }) =>
  !isCheck || request.names.includes(name);
const runs = chosen.filter((step) => isRun(step));
const checks = chosen.filter((step) => !isRun(step));
if (request.isList) {
  console.log(JSON.stringify(chosen.map(({ command, item, name }) => ({ command, item, name }))));
} else if (runs.length === EMPTY_LENGTH) {
  console.log("No test is affected by the change.");
} else {
  console.log(describe(selected));
  await run(runs, request.isTraced ? steps : undefined);
}
if (!request.isList && checks.length > EMPTY_LENGTH) {
  const names = checks.map(({ name }) => name).join(" ");
  console.log(`\nThe change affects these checks too, which did not run: npm test -- ${names}`);
}
