// What a task of Turborepo states: which files count for its result, by the plan of Turborepo and by turbo.json. scripts/trace.mjs compares it with what the task reads.
import {
  EMPTY_LENGTH,
  NO_TELEMETRY,
  REPOSITORY_ROOT,
  SUCCESS,
  TURBOREPO_CONFIGURATION_PATH,
  TURBOREPO_PATH,
} from "./settings.mjs";
import path from "node:path";
import { readFile } from "node:fs/promises";
import { runCapturedBytes } from "./child-process.mjs";

/**
 * The files that Turborepo watches for a task, by their path from the root of the repository: patterns, of which one that begins with an exclamation mark takes files out again.
 * @typedef {readonly string[]} Patterns
 */

/**
 * What a task states: its name, the hash under which Turborepo would store its result now, the files that count for its result, those of them that it names itself, and the patterns behind them, one list for each task that it depends on and for itself.
 * @typedef {{ readonly name: string, readonly files: ReadonlySet<string>, readonly hash: string, readonly own: readonly string[], readonly patterns: readonly Patterns[] }} Statement
 */

/**
 * A task in the answer of "turbo run --dry=json".
 * @typedef {{ readonly taskId: string, readonly hash: string, readonly task: string, readonly directory: string, readonly inputs: Readonly<Record<string, string>> }} PlannedTask
 */

/**
 * The answer of "turbo run --dry=json", as far as it is read here.
 * @typedef {{ readonly globalCacheInputs: { readonly files: Readonly<Record<string, string>> }, readonly tasks: readonly PlannedTask[] }} Plan
 */

/**
 * The file turbo.json, as far as it is read here.
 * @typedef {{ readonly globalDependencies: readonly string[], readonly globalPassThroughEnv?: readonly string[], readonly tasks: Readonly<Record<string, { readonly env?: readonly string[], readonly inputs?: readonly string[] }>> }} Configuration
 */

// The name of the package in the root of the repository, for Turborepo.
const ROOT_PACKAGE = "//";
const ROOT_MARKER = "$TURBO_ROOT$/";
// Every file of the package that Git does not ignore.
const DEFAULT_MARKER = "$TURBO_DEFAULT$";
const EVERY_FILE = "**";
const EVERYTHING_BELOW = "/**";
// Turborepo counts them for every task of their package, without a statement.
const COUNTED_ANYWAY = new Set(["package.json", "turbo.json"]);
const EXCLUDED = "!";
// The start of a pattern before its first character that stands for others.
const LITERAL_START = /^[^*?[{]*/u;
/**
 * Whether a file belongs to what a pattern names.
 * @param {string} file - The file.
 * @param {string} pattern - The pattern, without an exclamation mark.
 * @returns {boolean} True when it does.
 */
const isMatched = (file, pattern) => {
  // Two stars of Node.js leave out what begins with a dot, those of Turborepo do not.
  const folder = pattern.slice(EMPTY_LENGTH, -EVERY_FILE.length);
  return pattern.endsWith(EVERYTHING_BELOW) && folder === LITERAL_START.exec(folder)?.[EMPTY_LENGTH]
    ? file.startsWith(folder)
    : path.matchesGlob(file, pattern);
};

/**
 * Whether Turborepo would count a file for a task, also one that does not exist yet.
 * @param {string} file - The file.
 * @param {readonly Patterns[]} patterns - What the task and those that it depends on state.
 * @returns {boolean} True when it would.
 */
const isStated = (file, patterns) => {
  return patterns.some((list) => {
    const excluded = list.filter((pattern) => pattern.startsWith(EXCLUDED));
    const included = list.filter((pattern) => !pattern.startsWith(EXCLUDED));
    return (
      included.some((pattern) => pattern === EVERY_FILE || isMatched(file, pattern)) &&
      excluded.every((pattern) => !isMatched(file, pattern.slice(EXCLUDED.length)))
    );
  });
};

/**
 * The patterns of a task from the root of the repository.
 * @param {readonly string[]} inputs - The inputs of the task in turbo.json.
 * @param {string} directory - The folder of its package; the root is empty.
 * @returns {Patterns} The patterns.
 */
const patternsOf = (inputs, directory) => {
  return inputs.map((input) => {
    const isExcluded = input.startsWith(EXCLUDED);
    const pattern = isExcluded ? input.slice(EXCLUDED.length) : input;
    const everyFile = directory === "" ? EVERY_FILE : `${directory}${EVERYTHING_BELOW}`;
    const own = pattern === DEFAULT_MARKER ? everyFile : path.join(directory, pattern);
    const rooted = pattern.startsWith(ROOT_MARKER) ? pattern.slice(ROOT_MARKER.length) : own;
    return `${isExcluded ? EXCLUDED : ""}${rooted}`;
  });
};

/**
 * The files that Turborepo counts for a task itself.
 * @param {Pick<PlannedTask, "directory" | "inputs">} task - The task in the plan.
 * @returns {string[]} The paths from the root of the repository.
 */
const filesOf = ({ directory, inputs }) =>
  Object.keys(inputs).map((file) => path.join(directory, file));

/**
 * What a task states, by the plan of Turborepo and by turbo.json.
 * @param {string} name - The task, as Turborepo names it.
 * @param {Plan} plan - The plan of the task.
 * @param {Configuration} configuration - The file turbo.json.
 * @returns {Statement} The statement.
 */
const statementOf = (name, { globalCacheInputs, tasks }, { globalDependencies, tasks: stated }) => {
  const itself = tasks.filter(({ taskId }) => taskId === name);
  const own = itself.flatMap((task) => filesOf(task));
  const files = new Set(Object.keys(globalCacheInputs.files));
  const counted = tasks.flatMap((task) => filesOf(task));
  for (const file of counted) {
    files.add(file);
  }
  return {
    files,
    hash: itself.map(({ hash }) => hash).join(""),
    name,
    own: own.filter((file) => !COUNTED_ANYWAY.has(path.basename(file))),
    patterns: [
      globalDependencies,
      ...tasks.map(({ directory, task, taskId }) => {
        // A name with its package counts more than one that stands for every package.
        const { inputs = [DEFAULT_MARKER] } = stated[Object.hasOwn(stated, taskId) ? taskId : task];
        return patternsOf(inputs, directory);
      }),
    ],
  };
};

/**
 * Reads turbo.json.
 * @returns {Promise<Configuration>} Its content.
 */
const readConfiguration = async () =>
  /** @type {Configuration} */ (JSON.parse(await readFile(TURBOREPO_CONFIGURATION_PATH, "utf8")));

/**
 * Asks Turborepo which files it counts for a task.
 * @param {string} packageName - The package of the task.
 * @param {string} task - The task.
 * @param {Readonly<Record<string, string | undefined>>} environment - The environment of the program.
 * @returns {Promise<Statement>} The statement.
 * @throws {Error} When Turborepo fails.
 */
const askTurborepo = async (packageName, task, environment) => {
  const [{ errors, output, status }, configuration] = await Promise.all([
    runCapturedBytes(TURBOREPO_PATH, ["run", task, `--filter=${packageName}`, "--dry=json"], {
      directory: REPOSITORY_ROOT,
      environment: { ...NO_TELEMETRY, ...environment },
    }),
    readConfiguration(),
  ]);
  if (status !== SUCCESS) {
    throw new Error(`turbo run ${task} --filter=${packageName} --dry=json: ${errors}`);
  }
  return statementOf(
    `${packageName}#${task}`,
    /** @type {Plan} */ (JSON.parse(Buffer.from(output, "latin1").toString("utf8"))),
    configuration,
  );
};

export {
  LITERAL_START,
  ROOT_PACKAGE,
  askTurborepo,
  isStated,
  patternsOf,
  readConfiguration,
  statementOf,
};
