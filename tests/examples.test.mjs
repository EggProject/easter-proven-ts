// Builds every example project under examples/ and runs the steps in its example.json: commands with expected exit codes and output, and a broken variant (a bug injected into a temporary copy) that must fail with CP100. A copy that imports files outside of "include" is built too.
import {
  EMPTY_LENGTH,
  EXAMPLES_PATH,
  SHOWN_DIAGNOSTIC_LINES,
  SHOWN_LINES,
} from "#scripts/settings.mjs";
import { after, suite, test } from "node:test";
import { copyExample, execute, exists, expectStep, temporaryFolder } from "./example-runs.mjs";
import { mkdtemp, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { areInstalled } from "#scripts/current-packages.mjs";
import assert from "node:assert/strict";
import { checkImporting } from "./importing-example.mjs";
import { expectNoBrittleProof } from "./brittleness.mjs";
import os from "node:os";
import path from "node:path";

/**
 * @import { BrokenVariant, ExampleDescription, ExampleStep } from "./example-runs.mjs"
 */

const FIRST_LINE = 0;
/**
 * Orders text by UTF-16 code units, like the default sort of an array.
 * @param {string} first - A text.
 * @param {string} second - Another text.
 * @returns {number} Negative, zero or positive.
 */
const compareText = (first, second) => Number(first > second) - Number(first < second);

/**
 * Prints lines of output indented below the command.
 * @param {readonly string[]} lines - The lines.
 */
const show = (lines) => {
  process.stdout.write(`${lines.map((line) => `  | ${line}`).join("\n")}\n`);
};

/**
 * Runs the steps of an example one after the other.
 * @param {readonly ExampleStep[]} steps - The steps still to run.
 * @param {string} name - The example.
 * @param {string} directory - Its directory.
 * @returns {Promise<void>} When every step passed.
 */
const runSteps = async (steps, name, directory) => {
  if (steps.length === EMPTY_LENGTH) {
    return;
  }
  const [step, ...rest] = steps;
  console.log(`[${name}] $ ${step.command.join(" ")}`);
  const result = await execute(step.command, path.join(directory, step.directory ?? "."));
  show(result.output.split("\n").slice(-SHOWN_LINES));
  expectStep(step, result, `${name}: ${step.command.join(" ")}`);
  await runSteps(rest, name, directory);
};

/**
 * Installs the dependencies of the directories of an example: always where CI is set, as it is in the CI and in a traced run on a computer that has every program, otherwise only where they are not those of the lock file.
 * @param {readonly string[]} directories - The directories still to install.
 * @param {string} name - The example.
 * @returns {Promise<void>} When every directory is installed.
 */
const install = async (directories, name) => {
  if (directories.length === EMPTY_LENGTH) {
    return;
  }
  const [directory, ...rest] = directories;
  const isContinuousIntegration = (process.env.CI ?? "") !== "";
  if (isContinuousIntegration || !(await areInstalled(directory))) {
    const result = await execute(["npm", "ci", "--no-audit", "--no-fund"], directory);
    expectStep({ command: ["npm", "ci"], exit: 0 }, result, `${name}: npm ci in ${directory}`);
  }
  await install(rest, name);
};

/**
 * Copies an example and injects the bug.
 * @param {ExampleDescription} description - The example.json of the example.
 * @param {BrokenVariant} broken - The bug.
 * @param {{ readonly directory: string, readonly copy: string }} locations - The example directory and the directory of the copy.
 * @returns {Promise<void>} When the copy is ready.
 */
const prepareCopy = async (description, broken, locations) => {
  await copyExample(description, locations);
  const file = path.join(locations.copy, broken.file);
  const text = await readFile(file, "utf8");
  const [pattern, replacement] = broken.replace;
  assert.ok(text.includes(pattern), `broken variant pattern not found in ${broken.file}`);
  await writeFile(
    file,
    text.replace(pattern, () => replacement),
  );
};

/**
 * Builds the broken variant in a prepared copy; the build must fail as described.
 * @param {BrokenVariant} broken - The bug.
 * @param {string} name - The example.
 * @param {string} copy - The directory of the copy.
 * @returns {Promise<void>} When the variant failed as described.
 */
const buildBroken = async (broken, name, copy) => {
  const [, replacement] = broken.replace;
  console.log(
    `[${name}] broken variant: ${broken.file}: ${replacement}\n[${name}] $ ${broken.command.join(" ")}`,
  );
  const result = await execute(broken.command, path.join(copy, broken.directory ?? "."));
  show(
    result.output
      .split("\n")
      .filter((line) => /CP\d{3}|counterexample|error/u.test(line))
      .slice(FIRST_LINE, SHOWN_DIAGNOSTIC_LINES),
  );
  expectStep(broken, result, `${name}: broken variant`);
};

/**
 * Prepares the copy of an example with the bug, and builds it.
 * @param {ExampleDescription} description - The example.json of the example.
 * @param {BrokenVariant} broken - The bug.
 * @param {{ readonly name: string, readonly directory: string, readonly copy: string }} locations - The example, its directory and the directory of the copy.
 * @returns {Promise<void>} When the variant failed as described.
 */
const prepareAndBuild = async (description, broken, locations) => {
  await prepareCopy(description, broken, locations);
  await buildBroken(broken, locations.name, locations.copy);
};

/**
 * Builds the broken variant of an example in a temporary copy.
 * @param {ExampleDescription} description - The example.json of the example.
 * @param {BrokenVariant} broken - The bug.
 * @param {{ readonly name: string, readonly directory: string }} example - The example and its directory.
 * @returns {Promise<void>} When the variant failed as described.
 */
const checkBroken = async (description, broken, example) => {
  const copy = await mkdtemp(path.join(temporaryFolder, `${example.name}-`));
  try {
    await prepareAndBuild(description, broken, {
      copy,
      directory: example.directory,
      name: example.name,
    });
  } finally {
    await rm(copy, { force: true, recursive: true });
  }
};

/**
 * Checks one example: its installation, the steps of its example.json and its two variants.
 * @param {string} name - The example.
 * @returns {Promise<void>} When every check passed.
 */
const checkExample = async (name) => {
  const directory = path.join(EXAMPLES_PATH, name);
  const description = /** @type {ExampleDescription} */ (
    JSON.parse(await readFile(path.join(directory, "example.json"), "utf8"))
  );
  await install(
    description.install.map((subdirectory) => path.join(directory, subdirectory)),
    name,
  );
  await runSteps(description.steps, name, directory);
  await expectNoBrittleProof(directory);
  if (description.broken) {
    await checkBroken(description, description.broken, { directory, name });
  }
  if (description.importing) {
    await checkImporting(description, description.importing, { directory, name });
  }
};

const entries = await readdir(EXAMPLES_PATH, { withFileTypes: true });
const directories = entries.filter((entry) => entry.isDirectory()).map((entry) => entry.name);
const described = await Promise.all(
  directories.map(async (name) => exists(path.join(EXAMPLES_PATH, name, "example.json"))),
);
const names = directories.filter((_name, index) => described[index]).toSorted(compareText);
// An example shares only the built plugin with the others, so as many run side by side as there are processors.
await suite("examples", { concurrency: os.availableParallelism() }, async () => {
  after(async () => {
    await rm(temporaryFolder, { force: true, recursive: true });
  });
  await Promise.all(
    names.map(async (name) => {
      await test(`example ${name}`, async () => {
        await checkExample(name);
      });
    }),
  );
});
