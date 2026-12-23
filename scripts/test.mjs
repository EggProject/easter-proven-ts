// Runs every test: Go unit tests (with the Go toolchain bundled with ttsc), the tests of the scripts, of the solver platform packages and of the issue flow skill, the test of docs/coverage.md, the fixture integration tests, the renaming test, the tests of the bundled solver and the example projects. The platform package of z3 for this platform is built first (scripts/build-solver-packages.mjs). A tool that is missing locally skips its tests with a notice; in continuous integration (CI or GITHUB_ACTIONS set) a missing tool fails the run. Arguments (go, scripts, fixtures, examples) select steps.
import { buildSolverPackages, currentPlatform } from "./build-solver-packages.mjs";
import { bundledGo, pluginGoDirectory, root, writeGoWork } from "./go-environment.mjs";
import path from "node:path";
import { runInherited } from "./child-process.mjs";

/**
 * One test step: a command, where it runs, and whether it needs z3.
 * @typedef {{ readonly name: string, readonly label: string, readonly command: string, readonly commandArguments: readonly string[], readonly directory: string, readonly needsZ3: boolean }} TestStep
 */

const SUCCESS = 0;
const EMPTY_LENGTH = 0;
const ARGUMENTS_START = 2;
const isContinuousIntegration =
  (process.env.CI ?? "") !== "" || (process.env.GITHUB_ACTIONS ?? "") !== "";
const selected = process.argv.slice(ARGUMENTS_START);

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
 * A test step that runs one test file of the repository with the Node.js test runner.
 * @param {string} file - The test file, relative to the tests directory.
 * @param {{ readonly label: string, readonly name: string, readonly needsZ3: boolean, readonly runnerArguments?: readonly string[] }} description - Its label, the name that selects it, whether it needs z3 and more arguments of the test runner.
 * @returns {TestStep} The step.
 */
const nodeTest = (file, description) => {
  const runnerArguments = description.runnerArguments ?? [];
  return {
    command: process.execPath,
    commandArguments: [
      "--test",
      ...runnerArguments,
      "--test-reporter=spec",
      path.join(root, "tests", file),
    ],
    directory: root,
    label: description.label,
    name: description.name,
    needsZ3: description.needsZ3,
  };
};

/**
 * The test steps, in the order they run.
 * @returns {Promise<TestStep[]>} The steps.
 */
const testSteps = async () => {
  const goBinary = await bundledGo();
  /**
   * A step that runs the Go toolchain on the plugin.
   * @param {readonly string[]} commandArguments - The arguments of go.
   * @param {string} label - The label of the step.
   * @returns {TestStep} The step.
   */
  const goStep = (commandArguments, label) => {
    return {
      command: goBinary,
      commandArguments,
      directory: pluginGoDirectory,
      label,
      name: "go",
      needsZ3: false,
    };
  };
  return [
    goStep(["vet", "./..."], "go vet"),
    goStep(["test", "-count=1", "-v", "./..."], "go test"),
    nodeTest("scripts.test.mjs", { label: "script tests", name: "scripts", needsZ3: false }),
    nodeTest("solver-packages.test.mjs", {
      label: "solver package tests",
      name: "scripts",
      needsZ3: false,
    }),
    nodeTest("../.agents/skills/github-issue-flow/scripts/test/github-issue-flow.test.mjs", {
      label: "issue flow skill tests",
      name: "scripts",
      needsZ3: false,
    }),
    nodeTest("coverage.test.mjs", { label: "coverage test", name: "scripts", needsZ3: false }),
    nodeTest("fixtures.test.mjs", { label: "fixture tests", name: "fixtures", needsZ3: true }),
    nodeTest("renaming.test.mjs", { label: "renaming test", name: "fixtures", needsZ3: true }),
    nodeTest("solver.test.mjs", { label: "bundled solver test", name: "fixtures", needsZ3: true }),
    nodeTest("examples.test.mjs", {
      label: "example projects",
      name: "examples",
      needsZ3: true,
      runnerArguments: ["--test-concurrency=1"],
    }),
  ];
};

/**
 * Runs the steps one after the other, also after a failure.
 * @param {readonly TestStep[]} remaining - The steps still to run.
 * @param {boolean} hasSolver - Whether the z3 platform package is built.
 * @returns {Promise<string[]>} The labels of the failed steps.
 */
const runSteps = async (remaining, hasSolver) => {
  if (remaining.length === EMPTY_LENGTH) {
    return [];
  }
  const [step, ...rest] = remaining;
  if (!hasSolver && step.needsZ3) {
    console.warn(`NOTICE: skipping ${step.label} locally because z3 is unavailable.`);
    return runSteps(rest, hasSolver);
  }
  console.log(`\n=== ${step.label}\n$ ${[step.command, ...step.commandArguments].join(" ")}`);
  const status = await runInherited(step.command, step.commandArguments, {
    directory: step.directory,
    environment: process.env,
  });
  const failed = await runSteps(rest, hasSolver);
  return status === SUCCESS ? failed : [step.label, ...failed];
};

const allSteps = await testSteps();
const steps = allSteps.filter(
  (step) => selected.length === EMPTY_LENGTH || selected.includes(step.name),
);
const hasSolver = await solverAvailable();
if (steps.some((step) => step.name === "go")) {
  await writeGoWork();
}
const failed = await runSteps(steps, hasSolver);
if (failed.length === EMPTY_LENGTH) {
  console.log("\nAll tests passed.");
} else {
  console.error(`\nSome tests failed: ${failed.join(", ")}.`);
  process.exitCode = 1;
}
