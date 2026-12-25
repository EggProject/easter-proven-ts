// Tests that a run uses only caches that a run on main has saved: what a cache holds is checked against nothing, and an earlier commit of a pull request can save any content under any key. A fake of the program gh stands in for GitHub.
import { EMPTY_LENGTH, REPOSITORY_ROOT, SUCCESS, WORKFLOWS_PATH } from "#scripts/settings.mjs";
import { pathWith, withDirectory, writeExecutable } from "./setup-fakes.mjs";
import { readFile, readdir, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import { parse } from "yaml";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

/**
 * A step of an action or of a job, as far as the tests read it.
 * @typedef {{ readonly id?: string, readonly if?: string, readonly run?: string, readonly uses?: string, readonly with?: Readonly<Record<string, unknown>> }} Step
 */

/**
 * An action or a workflow, by its path, with every step in it.
 * @typedef {{ readonly file: string, readonly modes: readonly (string | undefined)[], readonly events: readonly string[], readonly steps: readonly Step[] }} StepsFile
 */

/**
 * What the program gh answers, and whether it fails.
 * @typedef {{ readonly answer?: string, readonly isDown?: boolean, readonly isRequired?: boolean, readonly reference: string }} Situation
 */

const ACTIONS = path.join(".github", "actions");
const WORKFLOWS = path.relative(REPOSITORY_ROOT, WORKFLOWS_PATH);
const TRUST = "./.github/actions/cache-trust";
const TRUSTED = "steps.caches.outputs.trusted == 'true'";
const RESTORE = "actions/cache/restore@";
const SAVE = "actions/cache/save@";
const MAIN = "refs/heads/main";
const QUESTION = "api --method GET repos/owner/repository/actions/caches --raw-field ref=";
const PULL_REQUEST = "refs/pull/17/merge";
// Logs its arguments, and answers with FAKE_ANSWER. With FAKE_OUTAGE set, GitHub gives no answer.
const FAKE_GH = `#!/bin/sh
echo "$*" >>"$FAKE_CALLS"
if [ -n "$FAKE_OUTAGE" ]; then echo "HTTP 503" >&2; exit 1; fi
echo "$FAKE_ANSWER"
`;

/**
 * Reads an action.
 * @param {string} name - The name of its folder.
 * @returns {Promise<StepsFile>} The action.
 */
const readAction = async (name) => {
  const file = path.join(ACTIONS, name, "action.yml");
  const { runs } = /** @type {{ runs: { steps: readonly Step[] } }} */ (
    parse(await readFile(path.join(REPOSITORY_ROOT, file), "utf8"))
  );
  return { events: [], file, modes: [], steps: runs.steps };
};

/**
 * Reads a workflow.
 * @param {string} name - The name of the file.
 * @returns {Promise<StepsFile>} The workflow.
 */
const readWorkflow = async (name) => {
  const file = path.join(WORKFLOWS, name);
  const workflow =
    /** @type {{ on: Readonly<Record<string, unknown>>, "cache-mode"?: string, jobs: Readonly<Record<string, { "cache-mode"?: string, steps: readonly Step[] }>> }} */ (
      parse(await readFile(path.join(REPOSITORY_ROOT, file), "utf8"))
    );
  const { "cache-mode": mode } = workflow;
  const jobs = Object.values(workflow.jobs);
  return {
    events: Object.keys(workflow.on),
    file,
    // The mode of a job counts more than the one of its workflow.
    modes: jobs.map((job) => job["cache-mode"] ?? mode),
    steps: jobs.flatMap(({ steps }) => steps),
  };
};

const actionNames = await readdir(path.join(REPOSITORY_ROOT, ACTIONS));
const workflowNames = await readdir(WORKFLOWS_PATH);
const actions = await Promise.all(actionNames.map(async (name) => readAction(name)));
const workflows = await Promise.all(workflowNames.map(async (name) => readWorkflow(name)));
const everyFile = [...actions, ...workflows];

/**
 * The paths of the files with a step that uses an action.
 * @param {string} action - How the text begins that names the action.
 * @returns {string[]} The paths.
 */
const usersOf = (action) => {
  const users = everyFile.filter(({ steps }) =>
    steps.some(({ uses = "" }) => uses.startsWith(action)),
  );
  return users.map(({ file }) => file);
};

/**
 * The step that builds what no cache has given.
 * @param {string} name - The input of the action, which is also the name of the step that restores.
 * @returns {{ readonly condition: string, readonly run: string }} Its condition and its command.
 */
const buildOf = (name) => {
  const missing = `steps.${name}.outputs.cache-hit != 'true'`;
  const condition = `inputs.${name} == 'true' && inputs.lookup-only != 'true' && ${missing}`;
  return { condition, run: `npm run ${name}:build` };
};

/**
 * What a step of the actions caches and setup is for.
 * @param {Step} step - The step.
 * @returns {string} Whether it asks for the trust, asks again and fails without it, restores, or runs a command.
 */
const kindOf = ({ uses = "", with: inputs = {} }) => {
  if (uses === TRUST) {
    return inputs.required === "true" ? "ask again" : "ask";
  }
  return uses === "" ? "run" : "restore";
};

/**
 * Asks the action cache-trust, as a run of GitHub does.
 * @param {Situation} situation - The reference of the run, and what GitHub answers.
 * @returns {Promise<{ readonly answer: string, readonly calls: string, readonly status: number | null }>} What the action gives, what it asked GitHub, and its exit code.
 */
const askTrust = async ({ answer = "", isDown = false, isRequired = false, reference }) => {
  const { steps } = await readAction("cache-trust");
  const [{ run = "" }] = steps;
  const result = await withDirectory(async (directory) => {
    const calls = path.join(directory, "calls");
    const answers = path.join(directory, "answers");
    await Promise.all([calls, answers].map(async (file) => writeFile(file, "")));
    await writeExecutable(path.join(directory, "gh"), FAKE_GH);
    // The options of the shell that GitHub runs a step with.
    const options = ["--noprofile", "--norc", "-eo", "pipefail", "-c", run];
    const { status } = await runCaptured("bash", options, {
      environment: {
        FAKE_ANSWER: answer,
        FAKE_CALLS: calls,
        FAKE_OUTAGE: isDown ? "yes" : "",
        GITHUB_OUTPUT: answers,
        GITHUB_REF: reference,
        GITHUB_REPOSITORY: "owner/repository",
        PATH: pathWith(directory),
        REQUIRED: String(isRequired),
      },
    });
    return {
      answer: await readFile(answers, "utf8"),
      calls: await readFile(calls, "utf8"),
      status,
    };
  });
  return result;
};

await test("a run on main trusts the caches of main, and a pull request without a cache of its own does too", async () => {
  assert.deepEqual(await askTrust({ reference: MAIN }), {
    answer: "trusted=true\n",
    calls: "",
    status: SUCCESS,
  });
  assert.deepEqual(await askTrust({ answer: "0", reference: PULL_REQUEST }), {
    answer: "trusted=true\n",
    calls: `${QUESTION}${PULL_REQUEST} --jq .total_count\n`,
    status: SUCCESS,
  });
});

await test("a branch is asked for by its whole name, whatever characters it has", async () => {
  const reference = "refs/heads/fix/a#1&key=b+c%20d";
  const { calls } = await askTrust({ answer: "0", reference });
  // As a field of its own: in the address, the program gh would leave the characters as they are.
  assert.equal(calls, `${QUESTION}${reference} --jq .total_count\n`);
});

await test("a run trusts no cache when its pull request has saved one, or when GitHub does not say so", async () => {
  /**
   * What GitHub can answer when no cache may be used.
   * @type {readonly Situation[]}
   */
  const situations = [
    { answer: "1", reference: PULL_REQUEST },
    { answer: "2", reference: "refs/heads/main-of-somebody" },
    { answer: "", reference: PULL_REQUEST },
    { answer: "null", reference: PULL_REQUEST },
    { isDown: true, reference: PULL_REQUEST },
  ];
  const results = await Promise.all(situations.map(async (situation) => askTrust(situation)));
  assert.deepEqual(
    results.map(({ answer, status }) => ({ answer, status })),
    situations.map(() => ({ answer: "trusted=false\n", status: SUCCESS })),
  );
  // After the restores it is too late to build instead.
  const required = await Promise.all(
    situations.map(async (situation) => askTrust({ ...situation, isRequired: true })),
  );
  assert.ok(required.every(({ answer, status }) => answer === "" && status !== SUCCESS));
});

await test("no cache is restored without that trust", () => {
  const restoring = everyFile.filter(({ steps }) =>
    steps.some(({ uses = "", with: inputs = {} }) => uses.startsWith(RESTORE) || "cache" in inputs),
  );
  assert.deepEqual(
    restoring.map(({ file }) => file),
    ["caches", "setup"].map((name) => path.join(ACTIONS, name, "action.yml")),
  );
  for (const { file, steps } of restoring) {
    const [first, ...rest] = steps;
    assert.deepEqual(first, { id: "caches", uses: TRUST }, file);
    for (const { if: condition = "", uses = "" } of rest) {
      const isTrusted = condition.split(" && ").includes(TRUSTED) && !condition.includes("||");
      assert.ok(!uses.startsWith(RESTORE) || isTrusted, `${file}: ${condition}`);
    }
  }
});

await test("the trust is asked for again after the restores, before anything uses them", async () => {
  const orders = await Promise.all(
    ["caches", "setup"].map(async (name) => {
      const { steps } = await readAction(name);
      return steps.map((step) => kindOf(step));
    }),
  );
  assert.deepEqual(orders, [
    ["ask", "restore", "restore", "restore", "restore", "ask again", "run", "run"],
    ["ask", "restore", "ask again", "run"],
  ]);
  const again = actions.flatMap(({ steps }) =>
    steps.filter((step) => kindOf(step) === "ask again"),
  );
  assert.deepEqual(
    again.map(({ if: condition }) => condition),
    [`${TRUSTED} && inputs.lookup-only != 'true'`, TRUSTED],
  );
});

await test("the packages of npm come from a cache only with that trust", () => {
  const steps = everyFile.flatMap((file) => file.steps);
  const installing = steps.filter(({ uses = "" }) => uses.startsWith("actions/setup-node@"));
  const inputs = installing.map(({ with: values = {} }) => values);
  assert.deepEqual(
    inputs.filter((values) => "cache" in values).map(({ cache }) => cache),
    [["$", `{{ ${TRUSTED} && 'npm' || '' }}`].join("")],
  );
  // Otherwise setup-node restores a cache that nobody asked for once package.json names its package manager.
  assert.ok(inputs.every((values) => values["package-manager-cache"] === false));
});

await test("CodeQL restores no cache of its own", async () => {
  const text = await readFile(path.join(WORKFLOWS_PATH, "codeql.yml"), "utf8");
  const { env } = /** @type {{ env: unknown }} */ (parse(text));
  assert.deepEqual(env, { CODEQL_OVERLAY_DATABASE_MODE: "none" });
  const { steps } = await readWorkflow("codeql.yml");
  const starts = steps.filter(({ uses = "" }) => uses.startsWith("github/codeql-action/init@"));
  assert.notEqual(starts.length, EMPTY_LENGTH);
  assert.ok(starts.every(({ with: inputs = {} }) => inputs["trap-caching"] === false));
});

await test("what no trusted cache holds is built", async () => {
  const { steps } = await readAction("caches");
  const builds = steps.filter(({ run = "" }) => run !== "");
  // Behind every restore, so that a run that is still going on has little time to save an entry after the question.
  assert.deepEqual(steps.slice(-builds.length), builds);
  assert.deepEqual(
    builds.map(({ if: condition, run }) => ({ condition, run })),
    ["solvers", "plugin"].map((name) => buildOf(name)),
  );
});

await test("only main saves caches", () => {
  const build = path.join(ACTIONS, "build-plugin", "action.yml");
  assert.deepEqual(usersOf(SAVE), [build]);
  assert.deepEqual(usersOf("./.github/actions/build-plugin"), [path.join(WORKFLOWS, "main.yml")]);
  // The action that restores and saves in one.
  assert.deepEqual(usersOf("actions/cache@"), []);
  const checks = workflows.filter(({ events }) =>
    events.some((event) => event.startsWith("pull_request")),
  );
  assert.notEqual(checks.length, EMPTY_LENGTH);
  assert.deepEqual(
    checks.filter(({ modes }) => modes.some((mode) => mode !== "read")).map(({ file }) => file),
    [],
  );
});
