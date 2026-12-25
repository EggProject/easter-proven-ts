// Runs the tests that a change affects: go vet and the Go tests of each package (with the Go toolchain bundled with ttsc), the tests of the scripts and of those of every skill, the fixtures, the renaming test, the test of the bundled solver and the example projects. scripts/steps.mjs has every step with what it reads, and scripts/affected.mjs selects from it, here and in the CI: a change that cannot be judged selects everything. The platform package of z3 for this platform is built first (scripts/build-solver-packages.mjs). A tool that is missing locally skips its tests with a notice; in continuous integration (CI or GITHUB_ACTIONS set) a missing tool fails the run.
//
// Arguments: names (vet, go, scripts, fixtures, renaming, solver, examples) select among the affected steps, and an unknown one fails, so that a misspelled name never passes without a test. --all selects every step, or every one of the given names. The linters and the check of the format run only when their name is given. --base <commit> compares with another commit than the one where the branch left main. --list prints the name, the item and the command of the selected steps and runs nothing. --trace also proves with strace that each step reads what scripts/steps.mjs states, no more and no less (scripts/trace.mjs; Linux only).
import { EMPTY_LENGTH, MILLISECONDS_IN_SECOND, SUCCESS } from "./settings.mjs";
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

const ONE_AT_A_TIME = 1;
const SHOWN_DECIMALS = 1;
const isContinuousIntegration =
  (process.env.CI ?? "") !== "" || (process.env.GITHUB_ACTIONS ?? "") !== "";

/**
 * Builds the z3 platform package of this platform, which the plugin and the tests use.
 * @returns {Promise<boolean>} True when it is built; false when it is unavailable.
 */
const solverAvailable = async () => {
  try {
    await buildSolverPackages([currentPlatform()]);
    return true;
  } catch (error) {
    console.warn(`NOTICE: z3 unavailable (${String(error)}).`);
    return false;
  }
};

/**
 * Runs a command in place of runCaptured, for example under strace.
 * @typedef {(command: readonly string[], options: { readonly directory: string, readonly environment: Readonly<Record<string, string | undefined>> }, step: Step) => Promise<import("./child-process.mjs").CapturedRun>} Runner
 */

/**
 * Runs a step and prints its output when it ended, so that the outputs of steps that run side by side do not mix.
 * @param {Step} step - The step.
 * @param {Runner} runCommand - Runs its command.
 * @returns {Promise<string[]>} The label of the step when it failed, or nothing.
 */
const runStep = async (step, runCommand) => {
  const started = performance.now();
  const [program, ...commandArguments] = step.command;
  const { output, status } = await runCommand(
    [program === GO ? await bundledGo() : program, ...commandArguments],
    { directory: step.directory, environment: process.env },
    step,
  );
  const seconds = ((performance.now() - started) / MILLISECONDS_IN_SECOND).toFixed(SHOWN_DECIMALS);
  console.log(
    `\n=== ${labelOf(step)} (${seconds} s)\n$ ${step.command.join(" ")}\n${output.trimEnd()}`,
  );
  return status === SUCCESS ? [] : [labelOf(step)];
};

/**
 * Runs steps, so many at a time, also after a failure.
 * @param {readonly Step[]} steps - The steps.
 * @param {number} limit - How many run side by side.
 * @param {Runner} runCommand - Runs the command of a step.
 * @returns {Promise<string[]>} The labels of the failed ones.
 */
const runSteps = async (steps, limit, runCommand) => {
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
      failed.push(...(await runStep(step, runCommand)));
    }
    return failed;
  });
  const failures = await Promise.all(workers);
  return failures.flat();
};

/**
 * Says which steps the preparation left out.
 * @param {readonly Step[]} skipped - The steps.
 * @returns {void}
 * @throws {Error} In continuous integration, when there is one: a step that did not run must never look like one that passed.
 */
const reportSkipped = (skipped) => {
  const names = skipped.map((step) => labelOf(step)).join(", ");
  if (isContinuousIntegration && names !== "") {
    throw new Error(`did not run, although the CI needs them: ${names}`);
  }
  if (names !== "") {
    console.warn(`Skipped without z3: ${names}.`);
  }
};

/**
 * Prepares what steps need besides the installed packages.
 * @param {readonly Step[]} steps - The steps.
 * @returns {Promise<Step[]>} Those that can run here: without z3 the others are skipped locally.
 */
const prepare = async (steps) => {
  if (steps.some(({ command }) => command.includes(GO))) {
    await writeGoWork();
  }
  const isAsked = steps.some(({ needsZ3 = false, usesZ3 = false }) => needsZ3 || usesZ3);
  const isMissing = isAsked && !(await solverAvailable());
  const runnable = steps.filter(({ needsZ3 = false }) => !(isMissing && needsZ3));
  reportSkipped(steps.filter((step) => !runnable.includes(step)));
  return runnable;
};

/**
 * Runs the selected steps and sets the exit status.
 * @param {readonly Step[]} steps - The steps.
 * @param {Runner} runCommand - Runs the command of a step.
 * @returns {Promise<void>} When the steps ran.
 */
const run = async (steps, runCommand) => {
  const runnable = await prepare(steps);
  const together = runnable.filter(({ isParallel = false }) => isParallel);
  const alone = runnable.filter(({ isParallel = false }) => !isParallel);
  const failed = [
    ...(await runSteps(together, os.availableParallelism(), runCommand)),
    ...(await runSteps(alone, ONE_AT_A_TIME, runCommand)),
  ];
  if (failed.length > EMPTY_LENGTH) {
    console.error(`\nFailed: ${failed.join(", ")}.`);
    process.exitCode = 1;
  } else {
    console.log(`\nAll of ${String(runnable.length)} steps passed.`);
  }
};

const request = readRequest();
const { leftOut, selected, steps } = await select(request);

/**
 * Runs the command of a step, under strace when the request asks for it.
 * @type {Runner}
 */
const runCommand = async ([program, ...commandArguments], options, step) => {
  return request.isTraced
    ? runTraced([program, ...commandArguments], options, { step, steps })
    : runCaptured(program, commandArguments, options);
};

/**
 * Whether the request runs a step: a linter and the check of the format run only when their name is given.
 * @param {import("./affected.mjs").Selected} selection - The selected step.
 * @returns {boolean} True when it does.
 */
const isRun = ({ step: { isCheck = false, name } }) => !isCheck || request.names.includes(name);

const chosen = selected.map(({ step }) => step);
const runs = selected.filter((selection) => isRun(selection)).map(({ step }) => step);
const checks = selected.filter((selection) => !isRun(selection)).map(({ step }) => step);
if (request.isList) {
  console.log(JSON.stringify(chosen.map(({ command, item, name }) => ({ command, item, name }))));
} else if (runs.length === EMPTY_LENGTH) {
  console.log("No test is affected by the change.");
} else {
  console.log(describe({ leftOut, selected }));
  await run(runs, runCommand);
}
if (!request.isList && checks.length > EMPTY_LENGTH) {
  const names = checks.map(({ name }) => name).join(" ");
  console.log(`\nThe change affects these checks too, which did not run: npm test -- ${names}`);
}
