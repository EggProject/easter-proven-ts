// Runs the commands of an example project in it or in a copy, for examples.test.mjs and importing-example.mjs.
import { PLUGIN_CACHE_PATH, PROJECT_NAME } from "#scripts/settings.mjs";
import { access, cp, mkdtemp, symlink } from "node:fs/promises";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";

/**
 * A command of an example and what it must exit with and print.
 * @typedef {{ readonly command: readonly string[], readonly directory?: string, readonly exit: number, readonly contains?: readonly string[], readonly absent?: readonly string[] }} ExampleStep
 */

/**
 * The broken variant of an example: a text replaced in one file, and the command that must then fail.
 * @typedef {{ readonly file: string, readonly replace: readonly [string, string], readonly command: readonly string[], readonly directory?: string, readonly exit: number, readonly contains?: readonly string[], readonly absent?: readonly string[] }} BrokenVariant
 */

/**
 * The variant of an example that imports files outside of "include": the file that gets the imports, the command that builds it, and how that exits when an imported file is wrong.
 * @typedef {{ readonly file: string, readonly command: readonly string[], readonly exit: number }} ImportingVariant
 */

/**
 * The example.json of an example.
 * @typedef {{ readonly install: readonly string[], readonly steps: readonly ExampleStep[], readonly broken?: BrokenVariant, readonly importing?: ImportingVariant }} ExampleDescription
 */

const NOT_COPIED = new Set(["node_modules", "dist", ".next"]);
// The bundler plugin of ttsc leaves a folder ttsc-unplugin-* in the temporary folder, so the examples get one that is removed at the end.
const temporaryFolder = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-examples-`));
const environment = {
  ...process.env,
  NEXT_TELEMETRY_DISABLED: "1",
  // All examples share the plugin build cache of the repository.
  TMPDIR: temporaryFolder,
  TTSC_CACHE_DIR: PLUGIN_CACHE_PATH,
};

/**
 * Whether a path exists.
 * @param {string} location - The path.
 * @returns {Promise<boolean>} True when it exists.
 */
const exists = async (location) => {
  try {
    await access(location);
    return true;
  } catch {
    return false;
  }
};

/**
 * The program that runs a command of an example: this node for node, the example's node_modules/.bin for the programs it installs, otherwise the program on PATH.
 * @param {string} binary - The program of the command.
 * @param {string} directory - Where the command runs.
 * @returns {Promise<string>} The program to run.
 */
const programOf = async (binary, directory) => {
  if (binary === "node") {
    return process.execPath;
  }
  const local = path.join(directory, "node_modules", ".bin", binary);
  return (await exists(local)) ? local : binary;
};

/**
 * Runs a command of an example.
 * @param {readonly string[]} command - The program and its arguments.
 * @param {string} directory - Where it runs.
 * @returns {Promise<{ status: number, output: string }>} The exit status and the output without terminal colors.
 */
const execute = async (command, directory) => {
  const [binary = "", ...commandArguments] = command;
  const result = await runCaptured(await programOf(binary, directory), commandArguments, {
    directory,
    environment,
  });
  // oxlint-disable-next-line eslint/no-control-regex -- the escape character starts the terminal color codes this removes
  return { output: result.output.replaceAll(/\u{1B}\[[\d;]*m/gu, ""), status: result.status };
};

/**
 * Checks the exit status and the output of a command against its step.
 * @param {ExampleStep | BrokenVariant} step - What the command must exit with and print.
 * @param {{ readonly status: number, readonly output: string }} result - What it did.
 * @param {string} label - The command, for the failure messages.
 */
const expectStep = (step, result, label) => {
  assert.equal(result.status, step.exit, `${label}: exit code\n${result.output}`);
  const contained = step.contains ?? [];
  for (const text of contained) {
    assert.ok(
      result.output.includes(text),
      `${label}: output should contain ${JSON.stringify(text)}\n${result.output}`,
    );
  }
  const absent = step.absent ?? [];
  for (const text of absent) {
    assert.ok(
      !result.output.includes(text),
      `${label}: output should not contain ${JSON.stringify(text)}\n${result.output}`,
    );
  }
};

/**
 * Copies an example without its dependencies and build output, and links the dependencies of the original.
 * @param {ExampleDescription} description - The example.json of the example.
 * @param {{ readonly directory: string, readonly copy: string }} locations - The example directory and the directory of the copy.
 * @returns {Promise<void>} When the copy is ready.
 */
const copyExample = async (description, locations) => {
  await cp(locations.directory, locations.copy, {
    filter: (source) => {
      const parts = path.relative(locations.directory, source).split(path.sep);
      const [first = ""] = parts;
      return !parts.includes("node_modules") && !NOT_COPIED.has(first);
    },
    recursive: true,
  });
  await Promise.all(
    description.install.map(async (subdirectory) => {
      const target = path.join(locations.directory, subdirectory, "node_modules");
      await symlink(target, path.join(locations.copy, subdirectory, "node_modules"), "dir");
    }),
  );
};

export { copyExample, execute, exists, expectStep, temporaryFolder };
