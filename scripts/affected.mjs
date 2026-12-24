// Selects the steps that a change affects, from what scripts/steps.mjs states that each one reads. "npm test" runs the selected ones, here and in the CI, and the CI asks this program for each job whether anything in it is affected. A change that it cannot judge selects every step: a file that no step knows, a commit that Git cannot compare with, or a field of package.json that is no dependency.
//
// Arguments: the names of steps (none means all of them), --all to select without looking at the change, and --base <commit> to compare with another commit than the one where the branch left main. In GitHub Actions only a pull request has a change to look at, so every other event (GITHUB_EVENT_NAME) selects all. It prints the selected steps with the reasons, and it writes the output "affected" there (GITHUB_OUTPUT).
//
// It uses only what Node.js brings, because in the CI it runs before "npm ci".
import { ARGUMENTS_START, EMPTY_LENGTH } from "./settings.mjs";
import { findChanges, repositoryFiles } from "./changes.mjs";
import { allSteps } from "./steps.mjs";
import { appendFile } from "node:fs/promises";
import { parseArgs } from "node:util";

/**
 * A step.
 * @typedef {import("./steps.mjs").Step} Step
 */

/**
 * What changed.
 * @typedef {import("./changes.mjs").Changes} Changes
 */

/**
 * What a run asks for: the names of steps, whether every step runs, the commit to compare with, and what the programs that select do themselves.
 * @typedef {{ readonly names: readonly string[], readonly isEverything: boolean, readonly base?: string, readonly isList: boolean, readonly isTraced: boolean }} Request
 */

/**
 * A selected step and what selected it.
 * @typedef {{ readonly step: Step, readonly reason: string }} Selected
 */

// The event of GitHub Actions whose run has a change to look at.
const PULL_REQUEST = "pull_request";
// The lock file and package.json: scripts/changes.mjs judges them by what changed in them. A step that reads their text states them all the same.
const JUDGED_FILES = new Set(["package-lock.json", "package.json"]);
// Files that only the general steps read, because no program and no test uses them: texts for people and agents, the forms of GitHub, and what only an editor or Git reads.
const UNTESTED_FILES = [
  /\.md$/u,
  /^\.agents\/(?:skills\/[^/]+\/(?:agents|references|source)|templates)\//u,
  /^\.github\/(?:ISSUE_TEMPLATE\/|[^/]+$)/u,
  /^\.claude\/skills$/u,
  /^\.idea\//u,
  // The image of the container for local runs, and the configuration of the formatter, whose check reads every file.
  /^(?:Dockerfile|\.oxfmtrc\.json)$/u,
  /^(?:LICENSE|\.gitattributes|\.gitignore|\.editorconfig)$/u,
];

/**
 * Whether a step reads a file, by what it states: a path, a folder with a slash at its end, or an expression.
 * @param {string | RegExp} input - What the step states.
 * @param {string} file - The file.
 * @returns {boolean} True when it does.
 */
const reads = (input, file) => {
  if (typeof input !== "string") {
    return input.test(file);
  }
  return input.endsWith("/") ? file.startsWith(input) : file === input;
};

/**
 * What a step needs: what it reads itself, and its surroundings.
 * @param {Step} step - The step.
 * @returns {import("./step-inputs.mjs").Inputs} The files and the packages.
 */
const needsOf = ({ inputs, surroundings }) => ({
  files: [...inputs.files, ...surroundings.files],
  packages: [...inputs.packages, ...surroundings.packages],
});

/**
 * Whether the selection knows what a file affects: a step that is not general reads it, or it is known that none does.
 * @param {readonly Step[]} steps - Every step.
 * @param {string} file - The file.
 * @returns {boolean} True when it does.
 */
const isKnown = (steps, file) =>
  JUDGED_FILES.has(file) ||
  UNTESTED_FILES.some((pattern) => pattern.test(file)) ||
  steps.some(
    (step) => !(step.isGeneral ?? false) && needsOf(step).files.some((input) => reads(input, file)),
  );

/**
 * Why every step has to run.
 * @param {readonly Step[]} steps - Every step.
 * @param {Changes} changes - What changed.
 * @returns {string | undefined} The reason; none when the change can be judged.
 */
const reasonForEverything = (steps, { everything, files, packages }) => {
  if (everything !== undefined) {
    return everything;
  }
  const unknown = files.find((file) => !isKnown(steps, file));
  if (unknown !== undefined) {
    return `no step states that it reads ${unknown}`;
  }
  const unused = packages.find(
    (name) => !steps.some((step) => needsOf(step).packages.includes(name)),
  );
  return unused === undefined ? undefined : `no step states that it uses the npm package ${unused}`;
};

/**
 * Selects the steps that a change affects.
 * @param {readonly Step[]} steps - Every step.
 * @param {Changes} changes - What changed.
 * @returns {Selected[]} The steps, each with the first thing that affects it.
 */
const selectAffected = (steps, changes) => {
  const everything = reasonForEverything(steps, changes);
  if (everything !== undefined) {
    return steps.map((step) => ({ reason: everything, step }));
  }
  return steps.flatMap((step) => {
    const { files, packages } = needsOf(step);
    const file = changes.files.find((name) => files.some((input) => reads(input, name)));
    const reason = file ?? changes.packages.find((name) => packages.includes(name));
    return reason === undefined ? [] : [{ reason, step }];
  });
};

/**
 * Reads the arguments that this program and "npm test" share.
 * @param {readonly string[]} commandArguments - The arguments.
 * @returns {Request} What they ask for.
 */
const readRequest = (commandArguments) => {
  const event = process.env.GITHUB_EVENT_NAME ?? PULL_REQUEST;
  const { positionals, values } = parseArgs({
    allowPositionals: true,
    args: [...commandArguments],
    options: {
      all: { default: false, type: "boolean" },
      base: { type: "string" },
      list: { default: false, type: "boolean" },
      trace: { default: false, type: "boolean" },
    },
  });
  return {
    base: values.base,
    isEverything: values.all || event !== PULL_REQUEST,
    isList: values.list,
    isTraced: values.trace,
    names: positionals,
  };
};

/**
 * The steps that a request selects.
 * @param {Request} request - The names and the commit.
 * @returns {Promise<{ readonly selected: Selected[], readonly steps: Step[] }>} The selected steps, and every step of the repository.
 * @throws {Error} When a name selects no step, so that a misspelled one never passes without a test.
 */
const select = async ({ base, isEverything, names }) => {
  const steps = await allSteps(await repositoryFiles());
  const known = [...new Set(steps.map(({ name }) => name))];
  const unknown = names.filter((name) => !known.includes(name));
  if (unknown.length > EMPTY_LENGTH) {
    throw new Error(`no step is named ${unknown.join(", ")}; the names: ${known.join(", ")}`);
  }
  const selected = isEverything
    ? steps.map((step) => ({ reason: "every step is asked for", step }))
    : selectAffected(steps, await findChanges(base));
  const hasName = names.length > EMPTY_LENGTH;
  return { selected: selected.filter(({ step }) => !hasName || names.includes(step.name)), steps };
};

/**
 * What tells a step apart from every other one.
 * @param {Step} step - The step.
 * @returns {string} Its name and its item.
 */
const labelOf = ({ item, name }) => (item === "" ? name : `${name} ${item}`);

/**
 * Describes a selection: one line for each reason, with the steps it selects.
 * @param {readonly Selected[]} selected - The selected steps.
 * @returns {string} The lines.
 */
const describe = (selected) =>
  Array.from(
    Map.groupBy(selected, ({ reason }) => reason),
    ([reason, group]) => `${reason}: ${group.map(({ step }) => labelOf(step)).join(", ")}`,
  ).join("\n");

if (import.meta.main) {
  const { selected } = await select(readRequest(process.argv.slice(ARGUMENTS_START)));
  const isAffected = selected.length > EMPTY_LENGTH;
  console.log(isAffected ? describe(selected) : "Nothing here is affected by the change.");
  if (process.env.GITHUB_OUTPUT !== undefined) {
    await appendFile(process.env.GITHUB_OUTPUT, `affected=${String(isAffected)}\n`);
  }
}

export { describe, isKnown, labelOf, needsOf, readRequest, reads, select, selectAffected };
