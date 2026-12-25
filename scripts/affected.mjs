// Selects the steps that a change affects, from what scripts/steps.mjs states that each one reads. "npm test" runs the selected ones, here and in the CI, and the CI asks this program for each job whether anything in it is affected. A change that it cannot judge selects every step: a file that no step knows, a commit that Git cannot compare with, or something in package.json or the lock file that is no dependency.
//
// Arguments: the names of steps (none means all of them), --all to select without looking at the change, and --base <commit> to compare with another commit than the one where the branch left main. In GitHub Actions only a pull request has a change to look at, so every other event (GITHUB_EVENT_NAME) selects all. It prints the selected steps with the reasons, and it writes the output "affected" there (GITHUB_OUTPUT).
//
// It uses only what Node.js brings, because in the CI it runs before "npm ci".
import { EMPTY_LENGTH, WORKFLOWS_PATH } from "./settings.mjs";
import { findChanges, repositoryFiles } from "./changes.mjs";
import { allSteps } from "./steps.mjs";
import { appendFile } from "node:fs/promises";
import { inRepository } from "./step-inputs.mjs";
import { parseArgs as parseArguments } from "node:util";

/**
 * A step.
 * @typedef {import("./steps.mjs").Step} Step
 */

/**
 * What changed.
 * @typedef {import("./changes.mjs").Changes} Changes
 */

/**
 * What a run asks for: the names of steps, whether every step runs, the commit to compare with (empty for the one where the branch left main), and what the programs that select do themselves.
 * @typedef {{ readonly names: readonly string[], readonly isEverything: boolean, readonly base: string, readonly isList: boolean, readonly isTraced: boolean }} Request
 */

/**
 * A selected step and what selected it.
 * @typedef {{ readonly step: Step, readonly reason: string }} Selected
 */

// The event of GitHub Actions whose run has a change to look at.
const PULL_REQUEST = "pull_request";
// The lock file and package.json: scripts/changes.mjs judges them by what changed in them. A step that reads their text states them all the same.
const JUDGED_FILES = new Set(["package-lock.json", "package.json"]);
// Files that need no step of their own: texts for people and agents, the forms of GitHub, and what an editor or Git reads. A change of one selects only the steps that state it, and not every step.
const UNTESTED_FILES = [
  /\.md$/u,
  /^\.agents\/(?:skills\/[^/]+\/(?:agents|references|source)|templates)\//u,
  /^\.github\/(?:ISSUE_TEMPLATE\/|[^/]+$)/u,
  /^\.claude\/skills$/u,
  // The test of the workflows runs for every change.
  new RegExp(`^${inRepository(WORKFLOWS_PATH)}/`, "u"),
  /^\.idea\//u,
  // Programs that a person runs to record what the linter for texts is compared with.
  /^\.agents\/skills\/skill-authoring\/scripts\/test\/support\/record-/u,
  // The image of the container for local runs, and the configuration of the formatter, whose check reads every file.
  /^(?:Dockerfile|\.oxfmtrc\.json)$/u,
  /^(?:LICENSE|\.gitignore|\.editorconfig)$/u,
];

/**
 * Whether a step reads a file, by what it states: a path, a folder with a slash at its end, or an expression.
 * @param {string | import("./step-inputs.mjs").FilePattern} input - What the step states.
 * @param {string} file - The file.
 * @returns {boolean} True when it does.
 */
const doesRead = (input, file) => {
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
const needsOf = ({ inputs, surroundings }) => {
  return {
    files: [...inputs.files, ...surroundings.files],
    packages: [...inputs.packages, ...surroundings.packages],
  };
};

/**
 * Whether the selection knows what a file affects: a step that is not general reads it, or it is known that none does.
 * @param {readonly Step[]} steps - Every step.
 * @param {string} file - The file.
 * @returns {boolean} True when it does.
 */
const isKnown = (steps, file) => {
  return (
    JUDGED_FILES.has(file) ||
    UNTESTED_FILES.some((pattern) => pattern.test(file)) ||
    steps.some(
      (step) =>
        !(step.isGeneral ?? false) && needsOf(step).files.some((input) => doesRead(input, file)),
    )
  );
};

/**
 * Why every step has to run.
 * @param {readonly Step[]} steps - Every step.
 * @param {Changes} changes - What changed.
 * @returns {string[]} The reasons; none when the change can be judged.
 */
const reasonsForEverything = (steps, { everything, files, packages }) => {
  const used = new Set(steps.flatMap((step) => needsOf(step).packages));
  const unknown = files.filter((file) => !isKnown(steps, file));
  const unused = packages.filter((name) => !used.has(name));
  return [
    ...(everything === "" ? [] : [everything]),
    ...unknown.map((file) => `no step states that it reads ${file}`),
    ...unused.map((name) => `no step states that it uses the npm package ${name}`),
  ];
};

/**
 * Selects the steps that a change affects.
 * @param {readonly Step[]} steps - Every step.
 * @param {Changes} changes - What changed.
 * @returns {Selected[]} The steps, each with the first thing that affects it.
 */
const selectAffected = (steps, changes) => {
  const everything = reasonsForEverything(steps, changes);
  const selections = steps.map((step) => {
    const { files, packages } = needsOf(step);
    const [reason = ""] = [
      ...everything,
      ...changes.files.filter((file) => files.some((input) => doesRead(input, file))),
      ...changes.packages.filter((name) => packages.includes(name)),
    ];
    return { reason, step };
  });
  return selections.filter(({ reason }) => reason !== "");
};

/**
 * Reads the arguments that this program and "npm test" share.
 * @returns {Request} What they ask for.
 */
const readRequest = () => {
  const event = process.env.GITHUB_EVENT_NAME ?? PULL_REQUEST;
  const { positionals, values } = parseArguments({
    allowPositionals: true,
    options: {
      all: { default: false, type: "boolean" },
      base: { default: "", type: "string" },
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
 * @returns {Promise<{ readonly leftOut: Step[], readonly selected: Selected[], readonly steps: Step[] }>} The selected steps, those that have a given name and are not affected, and every step of the repository.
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
  const asked = new Set(
    names.length === EMPTY_LENGTH ? steps : steps.filter(({ name }) => names.includes(name)),
  );
  const chosen = selected.filter(({ step }) => asked.has(step));
  const leftOut = asked.difference(new Set(chosen.map(({ step }) => step)));
  return { leftOut: [...leftOut], selected: chosen, steps };
};

/**
 * What tells a step apart from every other one.
 * @param {Step} step - The step.
 * @returns {string} Its name and its item.
 */
const labelOf = ({ item, name }) => (item === "" ? name : `${name} ${item}`);

/**
 * Describes a selection: one line for each reason, with the steps it selects, and one with the steps that are left out.
 * @param {{ readonly leftOut: readonly Step[], readonly selected: readonly Selected[] }} selection - The steps.
 * @returns {string} The lines.
 */
const describe = ({ leftOut, selected }) => {
  const reasons = Array.from(
    Map.groupBy(selected, ({ reason }) => reason),
    ([reason, group]) => `${reason}: ${group.map(({ step }) => labelOf(step)).join(", ")}`,
  );
  const rest = leftOut.map((step) => labelOf(step)).join(", ");
  return [...reasons, ...(rest === "" ? [] : [`not affected: ${rest}`])].join("\n");
};

if (import.meta.main) {
  const selection = await select(readRequest());
  const isAffected = selection.selected.length > EMPTY_LENGTH;
  console.log(describe(selection));
  const { GITHUB_OUTPUT = "" } = process.env;
  if (GITHUB_OUTPUT !== "") {
    await appendFile(GITHUB_OUTPUT, `affected=${String(isAffected)}\n`);
  }
}

export { describe, doesRead, isKnown, labelOf, needsOf, readRequest, select, selectAffected };
