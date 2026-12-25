// Runs npm for scripts/audit.mjs and scripts/installed-packages.mjs, without the settings of the user, of the computer and of the environment: a setting such as omit or offline would leave packages out without an error.
import { PROJECT_NAME, REGISTRY_TIMEOUT } from "./settings.mjs";
import { mkdtemp, rm } from "node:fs/promises";
import { decode } from "./git-objects.mjs";
import os from "node:os";
import path from "node:path";
import { runCapturedBytes } from "./child-process.mjs";

/**
 * Runs an action in an empty directory.
 * @template Result - What the action gives.
 * @param {(directory: string) => Promise<Result>} action - The action.
 * @returns {Promise<Result>} Its result, when the directory is deleted.
 */
const withEmptyDirectory = async (action) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-audit-`));
  try {
    return await action(directory);
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

/**
 * Runs npm.
 * @param {string} directory - A directory of this program: npm works in it, and keeps its cache there.
 * @param {readonly string[]} commandArguments - The command and its arguments.
 * @returns {Promise<{ readonly errors: string, readonly output: string }>} What npm prints.
 */
const runNpm = async (directory, commandArguments) => {
  const { errors, output } = await runCapturedBytes(
    "npm",
    [
      ...commandArguments,
      `--fetch-timeout=${REGISTRY_TIMEOUT}`,
      // Two files that do not exist, in the place of those of the user and of the computer.
      `--userconfig=${path.join(directory, "user")}`,
      `--globalconfig=${path.join(directory, "global")}`,
      // The cache of npm keeps every advisory, also after its severity has changed.
      `--cache=${path.join(directory, "cache")}`,
    ],
    { directory, environment: { PATH: process.env.PATH } },
  );
  return { errors, output: decode(output) };
};

export { runNpm, withEmptyDirectory };
