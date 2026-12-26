// Writes turbo-cache-key.json, which turbo.json names as a file that every task reads: what a result depends on and no file of a task states. scripts/test.mjs writes it before Turborepo starts.
import {
  CACHE_KEY_PATH,
  EMPTY_LENGTH,
  REPOSITORY_ROOT,
  SKIPPED_WITHOUT,
  SUCCESS,
} from "./settings.mjs";
import { readFile, writeFile } from "node:fs/promises";
import { canTrace } from "./system-calls.mjs";
import os from "node:os";
import path from "node:path";
import { pinnedGolangciLint } from "./golangci-lint.mjs";
import { requireInstalled } from "./current-packages.mjs";
import { runCaptured } from "./child-process.mjs";

// The name and the version of a Linux distribution. The number of a smaller release is left out: GitHub and we get those at different times.
const SYSTEM_LINE = /^(?:ID|VERSION_ID)=.*$/gmu;
// Turborepo looks at these fields of the package.json of the root itself, and runs only what a change of them affects.
const FIELDS_OF_TURBOREPO = new Set([
  "dependencies",
  "devDependencies",
  "optionalDependencies",
  "scripts",
  "workspaces",
]);

/**
 * The system that the programs of this computer come from.
 * @returns {Promise<string>} Its name and version.
 */
const systemVersion = async () => {
  if (process.platform === "linux") {
    const description = await readFile("/etc/os-release", "utf8");
    return (description.match(SYSTEM_LINE) ?? []).join(" ");
  }
  return os.release();
};

/**
 * Whether the pinned golangci-lint is installed. The test of another version skips itself too.
 * @returns {Promise<boolean>} True when it is.
 */
const hasGolangciLint = async () => {
  try {
    await pinnedGolangciLint();
    return true;
  } catch {
    return false;
  }
};

/**
 * Whether a program is installed.
 * @param {string} program - Its name.
 * @returns {Promise<boolean>} True when it starts.
 */
const isInstalled = async (program) => {
  const { status } = await runCaptured(program, ["--version"], {});
  return status === SUCCESS;
};

/**
 * The settings in a package.json of the root that count for every task, for example its imports. Turborepo runs only the tasks of the root for a change of them.
 * @param {string} text - The package.json.
 * @returns {string} The fields that Turborepo does not look at itself.
 */
const packageSettings = (text) => {
  const content = /** @type {Readonly<Record<string, unknown>>} */ (JSON.parse(text));
  const fields = Object.entries(content).filter(([name]) => !FIELDS_OF_TURBOREPO.has(name));
  return JSON.stringify(Object.fromEntries(fields));
};

/**
 * The settings in the package.json of the root as it is now.
 * @returns {Promise<string>} The settings.
 */
const currentSettings = async () =>
  packageSettings(await readFile(path.join(REPOSITORY_ROOT, "package.json"), "utf8"));

/**
 * The programs that are missing and without which a test skips itself.
 * @returns {Promise<string[]>} Their names.
 */
const missingPrograms = async () => {
  const answers = await Promise.all(
    SKIPPED_WITHOUT.map(async (program) => ({ isThere: await isInstalled(program), program })),
  );
  const missing = answers.filter(({ isThere }) => !isThere).map(({ program }) => program);
  return (await hasGolangciLint()) ? missing : ["golangci-lint", ...missing];
};

/**
 * What this checkout ignores besides .gitignore: the linters and the check of the format leave these files out too.
 * @returns {Promise<string[]>} The patterns.
 */
const ignoredHere = async () => {
  const words = ["rev-parse", "--git-path", "info/exclude"];
  const { output } = await runCaptured("git", words, { directory: REPOSITORY_ROOT });
  try {
    const text = await readFile(path.resolve(REPOSITORY_ROOT, output.trim()), "utf8");
    return text.split("\n").filter((line) => line !== "" && !line.startsWith("#"));
  } catch {
    return [];
  }
};

/**
 * Requires in continuous integration that nothing is missing. A task does not get CI or GITHUB_ACTIONS from its computer, so a test could not see there that it must not skip itself.
 * @param {boolean} isTraced - Whether the tasks can be traced.
 * @param {readonly string[]} missing - The programs that are missing.
 * @returns {void}
 * @throws {Error} When something is missing in continuous integration.
 */
const requireComplete = (isTraced, missing) => {
  const { CI = "", GITHUB_ACTIONS = "" } = process.env;
  if (CI + GITHUB_ACTIONS === "") {
    return;
  }
  if (!isTraced) {
    throw new Error(
      "strace is missing or cannot trace, and without it no task proves what it reads",
    );
  }
  if (missing.length > EMPTY_LENGTH) {
    throw new Error(`continuous integration needs what is missing here: ${missing.join(", ")}`);
  }
};

/**
 * Writes the file.
 * @returns {Promise<void>} When it is written.
 * @throws {Error} When the npm packages are not those of the lock file, because their result would be stored under it, and when something is missing in continuous integration.
 */
const writeCacheKey = async () => {
  await requireInstalled(REPOSITORY_ROOT);
  const [isTraced, missing] = await Promise.all([canTrace(), missingPrograms()]);
  requireComplete(isTraced, missing);
  const key = {
    architecture: process.arch,
    ignored: await ignoredHere(),
    missing,
    node: process.version,
    package: await currentSettings(),
    platform: process.platform,
    system: await systemVersion(),
    traced: isTraced,
  };
  await writeFile(CACHE_KEY_PATH, `${JSON.stringify(key)}\n`);
};

export { currentSettings, packageSettings, writeCacheKey };
