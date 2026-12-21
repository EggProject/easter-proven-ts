// Runs every test: Go unit tests (with the Go toolchain bundled with ttsc), the tests of the scripts and of the solver platform packages, the fixture integration tests, the renaming test, the tests of the bundled solver and the example projects. The platform package of z3 for this platform is built first (scripts/build-solver-packages.mjs). A tool that is missing locally skips its tests with a notice; in continuous integration (CI or GITHUB_ACTIONS set) a missing tool fails the run. Arguments (go, scripts, fixtures, examples) select steps.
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
const isContinuousIntegration = (process.env.CI ?? "") !== "" || (process.env.GITHUB_ACTIONS ?? "") !== "";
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
    console.warn(`NOTICE: z3 unavailable (${String(error)}); solver tests skip locally and fail in CI.`);
    return false;
  }
};

/**
 * The test steps, in the order they run.
 * @returns {Promise<TestStep[]>} The steps.
 */
const testSteps = async () => {
  const goBinary = await bundledGo();
  const node = process.execPath;
  const tests = path.join(root, "tests");
  return [
    { command: goBinary, commandArguments: ["vet", "./..."], directory: pluginGoDirectory, label: "go vet", name: "go", needsZ3: false },
    { command: goBinary, commandArguments: ["test", "-count=1", "-v", "./..."], directory: pluginGoDirectory, label: "go test", name: "go", needsZ3: false },
    { command: node, commandArguments: ["--test", "--test-reporter=spec", path.join(tests, "scripts.test.mjs")], directory: root, label: "script tests", name: "scripts", needsZ3: false },
    { command: node, commandArguments: ["--test", "--test-reporter=spec", path.join(tests, "solver-packages.test.mjs")], directory: root, label: "solver package tests", name: "scripts", needsZ3: false },
    { command: node, commandArguments: ["--test", "--test-reporter=spec", path.join(tests, "fixtures.test.mjs")], directory: root, label: "fixture tests", name: "fixtures", needsZ3: true },
    { command: node, commandArguments: ["--test", "--test-reporter=spec", path.join(tests, "renaming.test.mjs")], directory: root, label: "renaming test", name: "fixtures", needsZ3: true },
    { command: node, commandArguments: ["--test", "--test-reporter=spec", path.join(tests, "solver.test.mjs")], directory: root, label: "bundled solver test", name: "fixtures", needsZ3: true },
    { command: node, commandArguments: ["--test", "--test-concurrency=1", "--test-reporter=spec", path.join(tests, "examples.test.mjs")], directory: root, label: "example projects", name: "examples", needsZ3: true },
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
  const status = await runInherited(step.command, step.commandArguments, { directory: step.directory, environment: process.env });
  const failed = await runSteps(rest, hasSolver);
  return status === SUCCESS ? failed : [step.label, ...failed];
};

const allSteps = await testSteps();
const steps = allSteps.filter((step) => selected.length === EMPTY_LENGTH || selected.includes(step.name));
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
