// Tests of the workflows: the jobs of the CI run every kind of task, each in one job, no step is left out and no failure is ignored, and the CI only reads the cache of Turborepo.
import {
  EMPTY_LENGTH,
  REPOSITORY_ROOT,
  TURBOREPO_CONFIGURATION_PATH,
  WORKFLOWS_PATH,
} from "#scripts/settings.mjs";
import { readFile, readdir } from "node:fs/promises";
import assert from "node:assert/strict";
import { isDeepStrictEqual } from "node:util";
import { parse } from "yaml";
import path from "node:path";
import { test } from "node:test";

/**
 * A step of a job, as far as the tests below read it.
 * @typedef {{ readonly id?: string, readonly uses?: string, readonly run?: string, readonly if?: string, readonly with?: Readonly<Record<string, string | number | boolean>>, readonly env?: Readonly<Record<string, string>>, readonly "continue-on-error"?: unknown }} JobStep
 */

/**
 * A job of a workflow, as far as the tests below read it.
 * @typedef {{ readonly name?: string, readonly if?: string, readonly needs?: readonly string[], readonly "timeout-minutes"?: number, readonly "continue-on-error"?: unknown, readonly env?: Readonly<Record<string, string>>, readonly steps: readonly JobStep[] }} WorkflowJob
 */

/**
 * What starts a workflow for one event; null when nothing narrows the event.
 * @typedef {{ readonly branches?: readonly string[], readonly types?: readonly string[] } | null} Trigger
 */

/**
 * A workflow, as far as the tests below read it.
 * @typedef {{ readonly on: Readonly<Record<string, Trigger>>, readonly env?: Readonly<Record<string, string>>, readonly jobs: Readonly<Record<string, WorkflowJob>> }} Workflow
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
// A defect in what they test could leave out its own test, and then every job would be green without a test. The job format runs them without Turborepo.
const TESTED_OUTSIDE = [
  "affected",
  "cache-server",
  "run-task",
  "runner",
  "surroundings",
  "system-calls",
  "tasks",
  "trace",
  "workflows",
].map((name) => `tests/${name}.test.mjs`);
const TEST_COMMAND = "npm test -- ";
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
 * An expression of GitHub.
 * @param {string} text - What stands between the brackets.
 * @returns {string} The expression.
 */
const expression = (text) => ["$", `{{ ${text} }}`].join("");
/**
 * Sorts names.
 * @param {readonly string[]} names - The names.
 * @returns {string[]} The sorted names.
 */
const sorted = (names) => names.toSorted((first, second) => first.localeCompare(second, "en"));
/**
 * The variables of a workflow, of its jobs and of the steps that run no task.
 * @param {Workflow} workflow - The workflow.
 * @returns {(Readonly<Record<string, string>> | undefined)[]} The variables of each.
 */
const otherVariables = ({ env, jobs: every }) => {
  const list = Object.values(every);
  const steps = list.flatMap((job) => job.steps);
  const others = steps.filter(({ run = "" }) => !run.startsWith(TEST_COMMAND));
  return [env, ...[...list, ...others].map((one) => one.env)];
};

const EVERYTHING_BY_HAND = expression("github.event_name == 'workflow_dispatch' && '--all' || ''");
// What a job needs for the cache on the server. The token in the secrets can only read, and the mode says the same, so that Turborepo does not try to write.
const CACHE = {
  TURBO_API: expression("secrets.TURBO_API"),
  TURBO_CACHE: "local:rw,remote:r",
  TURBO_FORCE: expression("inputs.fresh == true"),
  TURBO_REMOTE_CACHE_SIGNATURE_KEY: expression("secrets.TURBO_REMOTE_CACHE_SIGNATURE_KEY"),
  TURBO_TEAM: expression("secrets.TURBO_TEAM"),
  TURBO_TOKEN: expression("secrets.TURBO_TOKEN"),
};

const { jobs, on } = await readWorkflow("ci.yml");
const running = Object.values(jobs)
  .flatMap(({ steps }) => steps)
  .filter(({ run = "" }) => run.startsWith(TEST_COMMAND));

await test("the CI runs every kind of task, each in one job, and everything when somebody starts it", async () => {
  const { tasks } = /** @type {{ tasks: Readonly<Record<string, unknown>> }} */ (
    JSON.parse(await readFile(TURBOREPO_CONFIGURATION_PATH, "utf8"))
  );
  const kinds = Object.keys(tasks).map((name) => {
    return name
      .replace(/^.*#/u, "")
      .replace(/^check:/u, "")
      .replace(/:.*$/u, "");
  });
  const commands = running.map(({ run = "" }) => run.slice(TEST_COMMAND.length));
  assert.ok(commands.every((command) => command.startsWith(`${EVERYTHING_BY_HAND} `)));
  const named = commands.map((command) => command.slice(`${EVERYTHING_BY_HAND} `.length));
  assert.deepEqual(sorted(named.flatMap((names) => names.split(" "))), sorted([...new Set(kinds)]));
});

await test("a job that runs tasks has the whole history, from which Turborepo sees the change", () => {
  const selecting = Object.entries(jobs).filter(([, { steps }]) =>
    steps.some((step) => running.includes(step)),
  );
  assert.equal(selecting.length, Object.keys(jobs).filter((name) => name !== FINAL_JOB).length);
  for (const [name, { steps }] of selecting) {
    const [checkout] = steps;
    assert.ok(checkout.uses?.startsWith(CHECKOUT) ?? false, `${name} begins with the checkout`);
    assert.equal(checkout.with?.["fetch-depth"], WHOLE_HISTORY, `${name} has the whole history`);
  }
});

await test("the CI reads the cache on the server and never writes to it, and no other step gets its variables", async () => {
  const files = await readdir(WORKFLOWS_PATH);
  const workflows = await Promise.all(files.map(async (file) => readWorkflow(file)));
  assert.ok(running.every(({ env }) => isDeepStrictEqual(env, CACHE)));
  const text = JSON.stringify(workflows.flatMap((workflow) => otherVariables(workflow)));
  assert.ok(!text.includes("TURBO_"), "the variables stand only in the steps that run the tasks");
});

await test("the last job needs every other one and runs also when one of them failed", () => {
  const final = jobs[FINAL_JOB];
  const others = Object.keys(jobs).filter((name) => name !== FINAL_JOB);
  assert.equal(final.if, `always() && (${NOT_A_DRAFT})`);
  assert.equal(final.name, FINAL_NAME);
  assert.deepEqual(final.needs, others);
});

// The words themselves, because a run would need jq on every computer.
await test("the last job accepts nothing but success", () => {
  assert.deepEqual(
    jobs[FINAL_JOB].steps.map(({ run }) => run),
    [`jq --exit-status 'map_values(.result) | debug | all(. == "success")' <<< "$RESULTS"`],
  );
});

await test("what selects, runs and traces the tasks is tested outside of the tasks", () => {
  const command = `node --test ${TESTED_OUTSIDE.join(" ")}`;
  const step = jobs.format.steps.find(({ run }) => run === command);
  assert.ok(step, `format runs ${command}`);
});

await test("npm test is the program that runs the tasks, and nothing hides its exit status", async () => {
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
      job.steps.every((step) => !("if" in step)),
      `${name} skips no step`,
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

await test("a merge tests nothing again, and saves the compiled Go packages for the next pull requests", async () => {
  const merged = await readWorkflow("main.yml");
  assert.deepEqual(Object.keys(on), ["pull_request", "workflow_dispatch"]);
  assert.deepEqual(merged.on.push, { branches: ["main"] });
  const steps = Object.values(merged.jobs).flatMap((job) => job.steps);
  assert.ok(steps.some(({ uses }) => uses?.startsWith("actions/cache/save@") ?? false));
  // A run on main with the name of a required check would stand for that check.
  const checks = await Promise.all(CHECKS.map(async (file) => readWorkflow(file)));
  const required = new Set(checks.flatMap((workflow) => Object.keys(workflow.jobs)));
  assert.deepEqual(
    Object.keys(merged.jobs).filter((name) => required.has(name)),
    [],
  );
});
