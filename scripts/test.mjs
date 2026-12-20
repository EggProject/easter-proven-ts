// Runs every test: Go unit tests (with the Go toolchain bundled with ttsc), the tests of the scripts, the fixture integration tests, the renaming test and the example projects. A tool that is missing locally skips its tests with a notice; in continuous integration (CI or GITHUB_ACTIONS set) a missing tool fails the run. Arguments (go, scripts, fixtures, examples) select steps.
import { bundledGo, pluginGoDirectory, root, writeGoWork } from "./go-environment.mjs";
import { installZ3 } from "./install-z3.mjs";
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
 * The pinned z3 binary: EASTER_PROVEN_TS_Z3, or the one npm run z3:install installs; "" when it is unavailable locally.
 * @returns {Promise<string>} The path, or "".
 * @throws {Error} When z3 is unavailable in continuous integration.
 */
const findZ3 = async () => {
  const configured = process.env.EASTER_PROVEN_TS_Z3 ?? "";
  if (configured !== "") {
    return configured;
  }
  try {
    return await installZ3();
  } catch (error) {
    if (isContinuousIntegration) {
      throw new Error("z3 is required in continuous integration", { cause: error });
    }
    console.warn(`NOTICE: z3 unavailable (${String(error)}); solver tests skip locally and fail in CI.`);
    return "";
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
    { command: node, commandArguments: ["--test", "--test-reporter=spec", path.join(tests, "fixtures.test.mjs")], directory: root, label: "fixture tests", name: "fixtures", needsZ3: true },
    { command: node, commandArguments: ["--test", "--test-reporter=spec", path.join(tests, "renaming.test.mjs")], directory: root, label: "renaming test", name: "fixtures", needsZ3: true },
    { command: node, commandArguments: ["--test", "--test-concurrency=1", "--test-reporter=spec", path.join(tests, "examples.test.mjs")], directory: root, label: "example projects", name: "examples", needsZ3: true },
  ];
};

/**
 * Runs the steps one after the other, also after a failure.
 * @param {readonly TestStep[]} remaining - The steps still to run.
 * @param {string} z3 - The z3 binary, or "" when it is unavailable locally.
 * @returns {Promise<string[]>} The labels of the failed steps.
 */
const runSteps = async (remaining, z3) => {
  if (remaining.length === EMPTY_LENGTH) {
    return [];
  }
  const [step, ...rest] = remaining;
  if (z3 === "" && step.needsZ3) {
    console.warn(`NOTICE: skipping ${step.label} locally because z3 is unavailable.`);
    return runSteps(rest, z3);
  }
  console.log(`\n=== ${step.label}\n$ ${[step.command, ...step.commandArguments].join(" ")}`);
  const status = await runInherited(step.command, step.commandArguments, {
    directory: step.directory,
    environment: { ...process.env, EASTER_PROVEN_TS_Z3: z3 },
  });
  const failed = await runSteps(rest, z3);
  return status === SUCCESS ? failed : [step.label, ...failed];
};

const allSteps = await testSteps();
const steps = allSteps.filter((step) => selected.length === EMPTY_LENGTH || selected.includes(step.name));
const z3 = await findZ3();
if (steps.some((step) => step.name === "go")) {
  await writeGoWork();
}
const failed = await runSteps(steps, z3);
if (failed.length === EMPTY_LENGTH) {
  console.log("\nAll tests passed.");
} else {
  console.error(`\nSome tests failed: ${failed.join(", ")}.`);
  process.exitCode = 1;
}
