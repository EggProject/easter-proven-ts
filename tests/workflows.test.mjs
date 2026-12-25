// Tests of the workflows: the jobs of the CI run every test and every check, each in one job, a job leaves its steps out only when the change affects nothing that it runs, and no failure is ignored.
import {
  EMPTY_LENGTH,
  REPOSITORY_ROOT,
  SUCCESS,
  TESTS_PATH,
  WORKFLOWS_PATH,
} from "#scripts/settings.mjs";
import { readFile, readdir } from "node:fs/promises";
import { allSteps } from "#scripts/steps.mjs";
import assert from "node:assert/strict";
import { parse } from "yaml";
import path from "node:path";
import { repositoryFiles } from "#scripts/changes.mjs";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

/**
 * A step of a job, as far as the tests below read it.
 * @typedef {{ readonly id?: string, readonly uses?: string, readonly run?: string, readonly if?: string, readonly with?: Readonly<Record<string, string | number | boolean>>, readonly "continue-on-error"?: unknown }} JobStep
 */

/**
 * A job of a workflow, as far as the tests below read it.
 * @typedef {{ readonly name?: string, readonly if?: string, readonly needs?: readonly string[], readonly "timeout-minutes"?: number, readonly "continue-on-error"?: unknown, readonly steps: readonly JobStep[] }} WorkflowJob
 */

/**
 * What starts a workflow for one event; null when nothing narrows the event.
 * @typedef {{ readonly branches?: readonly string[], readonly types?: readonly string[] } | null} Trigger
 */

/**
 * A workflow, as far as the tests below read it.
 * @typedef {{ readonly on: Readonly<Record<string, Trigger>>, readonly jobs: Readonly<Record<string, WorkflowJob>> }} Workflow
 */

// The condition of every job: only a draft starts none.
const NOT_A_DRAFT = "github.event_name != 'pull_request' || !github.event.pull_request.draft";
// The workflows whose jobs the ruleset of main requires.
const CHECKS = ["audit.yml", "ci.yml", "codeql.yml", "title.yml"];
// The job that is green only when every other job succeeded.
const FINAL_JOB = "test";
/**
 * The name of a job whose skipped run in a draft must not count as the check that main requires: GitHub does not evaluate the name of a skipped job.
 * @param {string} name - The name of the check.
 * @returns {string} The expression.
 */
const nameOutsideOfDrafts = (name) =>
  ["$", `{{ github.event.pull_request.draft && '${name}-draft' || '${name}' }}`].join("");

const FINAL_NAME = nameOutsideOfDrafts(FINAL_JOB);
// The job that runs without the selection: it also checks every commit of the pull request.
const UNSELECTED_JOB = "format";
// A defect in what they test could leave out its own test, and then every job would be green without a test.
const UNSELECTED_TESTS = ["affected", "run", "steps", "trace", "workflows"].map(
  (name) => `tests/${name}.test.mjs`,
);
const BUILDING_JOB = "build-plugin";
const SELECTION = "./.github/actions/affected";
const WHEN_AFFECTED = "steps.affected.outputs.affected != 'false'";
const CHECKOUT = "actions/checkout";
const WHOLE_HISTORY = 0;

/**
 * Reads a workflow.
 * @param {string} file - The file in .github/workflows.
 * @returns {Promise<Workflow>} The workflow.
 */
const readWorkflow = async (file) => {
  const text = await readFile(path.join(WORKFLOWS_PATH, file), "utf8");
  return /** @type {Workflow} */ (parse(text));
};

/**
 * The steps of the repository that the commands of a job run.
 * @param {WorkflowJob} job - The job.
 * @returns {string[]} Their names.
 */
const namesRunBy = ({ steps }) => {
  const commands = steps.map(({ run = "" }) => run).filter((run) => run.startsWith("npm test"));
  return commands.flatMap((command) => command.replace(/^npm test -- --trace /u, "").split(" "));
};

const { jobs, on } = await readWorkflow("ci.yml");
const repositorySteps = await allSteps(await repositoryFiles());

await test("the selected steps of the CI are those of the repository, each in one job and under the trace", () => {
  const names = new Set(repositorySteps.map(({ name }) => name));
  assert.deepEqual(
    Object.values(jobs)
      .flatMap((job) => namesRunBy(job))
      .toSorted((first, second) => first.localeCompare(second, "en")),
    [...names].toSorted((first, second) => first.localeCompare(second, "en")),
  );
});

await test("every test file of tests/ belongs to a step", async () => {
  const files = await readdir(TESTS_PATH);
  const run = new Set(repositorySteps.flatMap(({ command }) => command));
  const folder = path.relative(REPOSITORY_ROOT, TESTS_PATH);
  assert.deepEqual(
    files.filter((file) => file.endsWith(".test.mjs") && !run.has(path.join(folder, file))),
    [],
  );
});

await test("a job asks whether what it runs is affected before it does anything else", () => {
  const selected = Object.entries(jobs).filter(
    ([name]) => name !== FINAL_JOB && name !== UNSELECTED_JOB,
  );
  for (const [name, job] of selected) {
    const [checkout, selection, ...rest] = job.steps;
    assert.ok(checkout.uses?.startsWith(CHECKOUT) ?? false, `${name} begins with the checkout`);
    assert.equal(checkout.with?.["fetch-depth"], WHOLE_HISTORY, `${name} has the whole history`);
    assert.equal(selection.uses, SELECTION, name);
    assert.equal(selection.id, "affected", name);
    assert.ok(
      rest.every((step) => step.if === WHEN_AFFECTED),
      `every other step of ${name} runs exactly when something is affected`,
    );
  }
});

await test("a job asks for the steps that it runs, and the one that builds the plugin for those of every job that uses it", () => {
  const users = Object.values(jobs).filter(({ steps }) =>
    steps.some(({ with: inputs = {} }) => inputs.plugin === "true"),
  );
  for (const [name, job] of Object.entries(jobs)) {
    const { steps = "" } = job.steps.find(({ uses }) => uses === SELECTION)?.with ?? {};
    const expected =
      name === BUILDING_JOB ? users.flatMap((one) => namesRunBy(one)) : namesRunBy(job);
    const isSelected = name !== FINAL_JOB && name !== UNSELECTED_JOB;
    assert.equal(steps, isSelected ? expected.join(" ") : "", name);
  }
});

await test("the last job needs every other one and runs also when one of them failed", () => {
  const final = jobs[FINAL_JOB];
  const others = Object.keys(jobs).filter((name) => name !== FINAL_JOB);
  assert.equal(final.if, `always() && (${NOT_A_DRAFT})`);
  assert.equal(final.name, FINAL_NAME);
  assert.deepEqual(final.needs, others);
});

// The words themselves, because a run would need jq on every computer.
await test("the last job accepts nothing but success, and no cache that main has not saved", async () => {
  const [results, checkout, question, demand, ...others] = jobs[FINAL_JOB].steps;
  assert.equal(
    results.run,
    `jq --exit-status 'map_values(.result) | debug | all(. == "success")' <<< "$RESULTS"`,
  );
  assert.ok(checkout.uses?.startsWith(CHECKOUT) ?? false);
  assert.deepEqual(question, { id: "caches", uses: "./.github/actions/cache-trust" });
  const text = demand.run ?? "";
  const answers = await Promise.all(
    ["true", "false", ""].map(async (answer) => {
      const environment = { PATH: process.env.PATH, TRUSTED: answer };
      return runCaptured("bash", ["-e", "-c", text], { environment });
    }),
  );
  assert.deepEqual(
    answers.map(({ status }) => status === SUCCESS),
    [true, false, false],
  );
  // Nothing else: a step that restored something could replace the question.
  assert.deepEqual(others, []);
});

await test("what selects, runs and traces the steps is tested without asking the selection", () => {
  const command = `node --test ${UNSELECTED_TESTS.join(" ")}`;
  const step = jobs[UNSELECTED_JOB].steps.find(({ run }) => run === command);
  assert.ok(step, `${UNSELECTED_JOB} runs ${command}`);
  assert.ok(!("if" in step) && !("continue-on-error" in step));
});

await test("the answer of the selection reaches the job, and a selection that fails makes its job fail", async () => {
  const file = path.join(REPOSITORY_ROOT, SELECTION, "action.yml");
  const { outputs, runs } =
    /** @type {{ outputs: Readonly<Record<string, { value: string }>>, runs: { steps: readonly JobStep[] } }} */ (
      parse(await readFile(file, "utf8"))
    );
  const [selection, ...others] = runs.steps.filter(({ run = "" }) => run !== "");
  assert.deepEqual(others, []);
  assert.equal(selection.run, "node scripts/affected.mjs $STEPS");
  assert.equal(
    outputs.affected.value,
    ["$", `{{ steps.${selection.id ?? ""}.outputs.affected }}`].join(""),
  );
  assert.ok(runs.steps.every((step) => !("if" in step) && !("continue-on-error" in step)));
});

await test("npm test is the program that runs the steps, and nothing hides its exit status", async () => {
  const manifest = /** @type {{ scripts: Readonly<Record<string, string>> }} */ (
    JSON.parse(await readFile(path.join(REPOSITORY_ROOT, "package.json"), "utf8"))
  );
  assert.equal(manifest.scripts.test, "node scripts/test.mjs");
});

await test("a skipped run of a draft does not count as the checks audit and title", async () => {
  const workflows = await Promise.all(
    ["audit.yml", "title.yml"].map(async (file) => readWorkflow(file)),
  );
  const entries = workflows.flatMap((workflow) => Object.entries(workflow.jobs));
  assert.deepEqual(
    entries.map(([name, job]) => [name, job.name]),
    ["audit", "title"].map((name) => [name, nameOutsideOfDrafts(name)]),
  );
});

await test("only a draft skips a job, and no failure is ignored", async () => {
  const workflows = await Promise.all(CHECKS.map(async (file) => readWorkflow(file)));
  const entries = workflows.flatMap((workflow) => Object.entries(workflow.jobs));
  for (const [name, job] of entries) {
    assert.ok(name === FINAL_JOB || job.if === NOT_A_DRAFT, `the condition of ${name}`);
    assert.ok("timeout-minutes" in job, `${name} has a time limit`);
    assert.ok(!("continue-on-error" in job), `${name} ignores no failure`);
    assert.ok(
      job.steps.every((step) => !("continue-on-error" in step)),
      `no step of ${name} ignores a failure`,
    );
    assert.ok(
      job.steps.every((step) => (step.if ?? WHEN_AFFECTED) === WHEN_AFFECTED),
      `${name} skips a step only when nothing is affected`,
    );
  }
});

// GitHub switches a workflow with a schedule off after 60 days without activity in a public repository, for every event. Then a check that main requires never starts, and nothing can be merged.
await test("no workflow that checks a pull request has a schedule", async () => {
  const files = await readdir(WORKFLOWS_PATH);
  const workflows = await Promise.all(
    files.map(async (file) => {
      const workflow = await readWorkflow(file);
      return { events: Object.keys(workflow.on), file };
    }),
  );
  const checks = workflows.filter(({ events }) => events.includes("pull_request"));
  assert.notEqual(checks.length, EMPTY_LENGTH);
  assert.deepEqual(
    checks.filter(({ events }) => events.includes("schedule")).map(({ file }) => file),
    [],
  );
});

// The checks of a pull request run on its merge with its base branch, and a new base branch starts only a workflow with the activity "edited". Without this rule, checks that ran against another branch would count for main.
await test("no check that ran against another base branch counts for main", async () => {
  const files = await readdir(WORKFLOWS_PATH);
  const workflows = await Promise.all(files.map(async (file) => readWorkflow(file)));
  const triggers = workflows.flatMap((workflow) =>
    Object.hasOwn(workflow.on, "pull_request") ? [workflow.on.pull_request] : [],
  );
  assert.notEqual(triggers.length, EMPTY_LENGTH);
  for (const trigger of triggers) {
    const isStartedAgain = trigger?.types?.includes("edited") === true;
    assert.ok(isStartedAgain || trigger?.branches?.join(",") === "main");
  }
});

await test("a merge tests nothing again, and saves the caches for the next pull requests", async () => {
  const merged = await readWorkflow("main.yml");
  assert.deepEqual(Object.keys(on), ["pull_request", "workflow_dispatch"]);
  assert.deepEqual(merged.on.push, { branches: ["main"] });
  const steps = Object.values(merged.jobs).flatMap((job) => job.steps);
  assert.ok(steps.some(({ uses }) => uses === "./.github/actions/build-plugin"));
  // A run on main with the name of a required check would stand for that check.
  const checks = await Promise.all(CHECKS.map(async (file) => readWorkflow(file)));
  const required = new Set(checks.flatMap((workflow) => Object.keys(workflow.jobs)));
  assert.deepEqual(
    Object.keys(merged.jobs).filter((name) => required.has(name)),
    [],
  );
});
