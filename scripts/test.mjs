// Runs every test: Go unit tests (with the Go toolchain bundled with ttsc), the tests of the scripts and of the solver platform packages, the tests of the scripts of every skill (a pattern finds them, so a new test file needs no change here), the tests of docs/wiki and docs/coverage, the fixture integration tests, the renaming test, the tests of the bundled solver and the example projects. The platform package of z3 for this platform is built first (scripts/build-solver-packages.mjs). A tool that is missing locally skips its tests with a notice; in continuous integration (CI or GITHUB_ACTIONS set) a missing tool fails the run. Arguments (vet, go, scripts, fixtures, renaming, solver, examples) select steps by name; an unknown name fails, so that a misspelled one never passes without a test. With --list it prints the name and the command of every step and runs nothing.
import {
  ARGUMENTS_START,
  EMPTY_LENGTH,
  PLUGIN_GO_PATH,
  REPOSITORY_ROOT,
  SUCCESS,
  TESTS_PATH,
} from "./settings.mjs";
import { buildSolverPackages, currentPlatform } from "./build-solver-packages.mjs";
import { bundledGo, writeGoWork } from "./go-environment.mjs";
import path from "node:path";
import { runInherited } from "./child-process.mjs";

/**
 * One test step: a command, where it runs, and whether it needs z3.
 * @typedef {{ readonly name: string, readonly label: string, readonly command: string, readonly commandArguments: readonly string[], readonly directory: string, readonly needsZ3: boolean }} TestStep
 */

const isContinuousIntegration =
  (process.env.CI ?? "") !== "" || (process.env.GITHUB_ACTIONS ?? "") !== "";
const LIST = "--list";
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
 * A test step that runs test files of the repository with the Node.js test runner.
 * @param {string} file - The test file, or a glob pattern of test files, relative to the tests directory.
 * @param {{ readonly label: string, readonly name: string, readonly needsZ3: boolean }} description - Its label, the name that selects it and whether it needs z3.
 * @returns {TestStep} The step.
 */
const nodeTest = (file, description) => {
  return {
    command: process.execPath,
    commandArguments: ["--test", "--test-reporter=spec", path.join(TESTS_PATH, file)],
    directory: REPOSITORY_ROOT,
    label: description.label,
    name: description.name,
    needsZ3: description.needsZ3,
  };
};

/**
 * A test step that runs the Go toolchain on the plugin.
 * @param {string} goBinary - The program go.
 * @param {readonly string[]} commandArguments - The arguments of go.
 * @param {{ readonly label: string, readonly name: string }} description - The label of the step and the name that selects it.
 * @returns {TestStep} The step.
 */
const goStep = (goBinary, commandArguments, description) => {
  return {
    command: goBinary,
    commandArguments,
    directory: PLUGIN_GO_PATH,
    label: description.label,
    name: description.name,
    needsZ3: false,
  };
};

/**
 * The test steps of the check for the path of a home folder.
 * @type {readonly TestStep[]}
 */
const homeFolderSteps = ["check", "submodules", "hooks", "places", "reviews"].map((part) => {
  const label = `home folder tests: ${part}`;
  return nodeTest(`home-folder-${part}.test.mjs`, { label, name: "scripts", needsZ3: false });
});

/**
 * The test steps of the check for packages with a known vulnerability.
 * @type {readonly TestStep[]}
 */
const auditSteps = [
  "audit",
  "audit-program",
  "entries",
  "lock-files",
  "own-packages",
  "tracked-files",
  "installed-packages",
  "peer-dependencies",
  "sources",
].map((part) =>
  nodeTest(`${part}.test.mjs`, { label: `audit tests: ${part}`, name: "scripts", needsZ3: false }),
);

/**
 * The test steps, in the order they run.
 * @returns {Promise<TestStep[]>} The steps.
 */
const testSteps = async () => {
  const goBinary = await bundledGo();
  return [
    goStep(goBinary, ["vet", "./..."], { label: "go vet", name: "vet" }),
    goStep(goBinary, ["test", "-count=1", "-v", "./..."], { label: "go test", name: "go" }),
    nodeTest("scripts.test.mjs", { label: "script tests", name: "scripts", needsZ3: false }),
    nodeTest("linters.test.mjs", { label: "linter tests", name: "scripts", needsZ3: false }),
    nodeTest("settings.test.mjs", { label: "settings tests", name: "scripts", needsZ3: false }),
    nodeTest("container.test.mjs", { label: "container tests", name: "scripts", needsZ3: false }),
    nodeTest("setup.test.mjs", { label: "setup tests", name: "scripts", needsZ3: false }),
    nodeTest("solver-packages.test.mjs", {
      label: "solver package tests",
      name: "scripts",
      needsZ3: false,
    }),
    nodeTest("../.agents/skills/*/scripts/test/*.test.mjs", {
      label: "tests of the scripts of the skills",
      name: "scripts",
      needsZ3: false,
    }),
    ...homeFolderSteps,
    ...auditSteps,
    nodeTest("release.test.mjs", { label: "release tests", name: "scripts", needsZ3: false }),
    nodeTest("release-runs.test.mjs", {
      label: "tests of the title and release workflows",
      name: "scripts",
      needsZ3: false,
    }),
    nodeTest("wiki.test.mjs", { label: "wiki test", name: "scripts", needsZ3: false }),
    nodeTest("coverage.test.mjs", { label: "coverage test", name: "scripts", needsZ3: false }),
    nodeTest("elements.test.mjs", { label: "elements test", name: "scripts", needsZ3: false }),
    nodeTest("fixtures.test.mjs", { label: "fixture tests", name: "fixtures", needsZ3: true }),
    nodeTest("renaming.test.mjs", { label: "renaming test", name: "renaming", needsZ3: true }),
    nodeTest("solver.test.mjs", { label: "bundled solver test", name: "solver", needsZ3: true }),
    nodeTest("examples.test.mjs", { label: "example projects", name: "examples", needsZ3: true }),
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

/**
 * The steps a run asks for.
 * @param {readonly TestStep[]} steps - Every step.
 * @returns {TestStep[]} The steps with a selected name, or every step when no name is given.
 * @throws {Error} When a name selects no step.
 */
const selectedSteps = (steps) => {
  const names = new Set(steps.map((step) => step.name));
  const unknown = selected.filter((name) => !names.has(name));
  if (unknown.length > EMPTY_LENGTH) {
    throw new Error(
      `no test step is named ${unknown.join(", ")}; the names: ${[...names].join(", ")}`,
    );
  }
  return steps.filter((step) => selected.length === EMPTY_LENGTH || selected.includes(step.name));
};

/**
 * Runs the selected steps and sets the exit status.
 * @param {readonly TestStep[]} steps - Every step.
 * @returns {Promise<void>} When the steps ran.
 */
const run = async (steps) => {
  const chosen = selectedSteps(steps);
  const hasSolver = await solverAvailable();
  if (chosen.some((step) => step.directory === PLUGIN_GO_PATH)) {
    await writeGoWork();
  }
  const failed = await runSteps(chosen, hasSolver);
  if (failed.length === EMPTY_LENGTH) {
    console.log("\nAll tests passed.");
  } else {
    console.error(`\nSome tests failed: ${failed.join(", ")}.`);
    process.exitCode = 1;
  }
};

const steps = await testSteps();
if (selected.includes(LIST)) {
  console.log(
    JSON.stringify(
      steps.map((step) => ({ command: [step.command, ...step.commandArguments], name: step.name })),
    ),
  );
} else {
  await run(steps);
}
