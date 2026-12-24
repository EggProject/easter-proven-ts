// Tests of the build and test tooling: the output of a child process is captured unchanged, the workflow runs every test and every check, the lint configuration covers every rule of eslint-plugin-unicorn, every file of the repository is valid UTF-8, and the packages ship the licence of the repository.
import {
  OXLINT_CONFIGURATION_PATH,
  OXLINT_PATH,
  REPOSITORY_ROOT,
  SCRIPTS_PATH,
  SUCCESS,
  TESTS_PATH,
  WORKFLOWS_PATH,
} from "#scripts/settings.mjs";
import { lstat, readFile, readdir } from "node:fs/promises";
import { runCaptured, runCapturedBytes } from "#scripts/child-process.mjs";
import assert from "node:assert/strict";
import { isUtf8 } from "node:buffer";
import { parse } from "yaml";
import path from "node:path";
import { test } from "node:test";
import unicorn from "eslint-plugin-unicorn";
import { withDirectory } from "./setup-fakes.mjs";

/**
 * A rule as `oxlint --rules --format=json` lists it.
 * @typedef {{ readonly scope: string, readonly value: string }} OxlintRule
 */

/**
 * Runs oxlint in the repository and parses its JSON output.
 * @param {readonly string[]} commandArguments - The arguments.
 * @returns {Promise<unknown>} The parsed output.
 */
const oxlintJson = async (commandArguments) => {
  const result = await runCaptured(OXLINT_PATH, commandArguments, {
    directory: REPOSITORY_ROOT,
    environment: process.env,
  });
  assert.equal(result.status, SUCCESS, result.output);
  const parsed = /** @type {unknown} */ (JSON.parse(result.output));
  return parsed;
};

/**
 * A job of a workflow, as far as the tests below read it.
 * @typedef {{ readonly if?: string, readonly needs?: readonly string[], readonly "timeout-minutes"?: number, readonly "continue-on-error"?: unknown, readonly steps: readonly { readonly run?: string, readonly if?: string, readonly "continue-on-error"?: unknown }[] }} WorkflowJob
 */

// The condition of every job: only a draft starts none.
const NOT_A_DRAFT = "github.event_name != 'pull_request' || !github.event.pull_request.draft";
// The job that is green only when every other job succeeded.
const FINAL_JOB = "test";
// So many characters of two bytes that a pipe hands them over in several pieces.
const SEVERAL_PIECES = 100_000;

/**
 * Orders text by UTF-16 code units, like the default sort of an array.
 * @param {string} first - A text.
 * @param {string} second - Another text.
 * @returns {number} Negative, zero or positive.
 */
const compareText = (first, second) => Number(first > second) - Number(first < second);

/**
 * Reads the jobs of a workflow.
 * @param {string} file - The file in .github/workflows.
 * @returns {Promise<Readonly<Record<string, WorkflowJob>>>} The jobs, keyed by name.
 */
const workflowJobs = async (file) => {
  const text = await readFile(path.join(WORKFLOWS_PATH, file), "utf8");
  const workflow = /** @type {{ jobs: Readonly<Record<string, WorkflowJob>> }} */ (parse(text));
  return workflow.jobs;
};

/**
 * Reads the steps of scripts/test.mjs.
 * @returns {Promise<{ readonly name: string, readonly command: readonly string[] }[]>} The name and the command of each.
 */
const testSteps = async () => {
  const result = await runCaptured(
    process.execPath,
    [path.join(SCRIPTS_PATH, "test.mjs"), "--list"],
    { directory: REPOSITORY_ROOT, environment: process.env },
  );
  assert.equal(result.status, SUCCESS, result.output);
  const steps = /** @type {{ readonly name: string, readonly command: readonly string[] }[]} */ (
    JSON.parse(result.output)
  );
  return steps;
};

await test("the captured output keeps a character of several bytes that arrives in two pieces", async () => {
  // The single byte at the start puts the border of a piece inside a character.
  const program = `process.stdout.write("a" + "é".repeat(${SEVERAL_PIECES}));`;
  const { output, status } = await runCaptured(process.execPath, ["--eval", program], {});
  assert.equal(status, SUCCESS);
  // Not assert.equal, which would print both texts.
  assert.ok(output === `a${"é".repeat(SEVERAL_PIECES)}`, "the output differs");
});

await test("the captured bytes and the input have one character for each byte", async () => {
  // A letter outside ASCII is one byte in ISO-8859-1 and two bytes in UTF-8. The errors show the bytes that arrived, the output sends them back.
  const text = "élö";
  const program =
    'process.stdin.on("data", (bytes) => { process.stderr.write(bytes.toString("hex")); process.stdout.write(bytes); });';
  const result = await runCapturedBytes(process.execPath, ["--eval", program], { input: text });
  assert.deepEqual(result, { errors: "e96cf6", output: text, status: SUCCESS });
});

await test("the workflow runs every test step and every check exactly once", async () => {
  const jobs = await workflowJobs("ci.yml");
  const commands = Object.values(jobs).flatMap((job) => job.steps.map((step) => step.run ?? ""));
  const selected = commands
    .filter((command) => command.startsWith("npm test"))
    .flatMap((command) => command.replace(/^npm test(?: -- )?/u, "").split(" "));
  const steps = await testSteps();
  const names = [...new Set(steps.map((step) => step.name))];
  assert.deepEqual(selected.toSorted(compareText), names.toSorted(compareText));
  assert.deepEqual(
    commands.filter((command) => /^npm run (?:format|lint)/u.test(command)).toSorted(compareText),
    ["npm run format:check", "npm run lint:go", "npm run lint:ts"],
  );
});

await test("every test file of tests/ belongs to a step of npm test", async () => {
  const files = await readdir(TESTS_PATH);
  const steps = await testSteps();
  const run = new Set(steps.flatMap((step) => step.command));
  assert.deepEqual(
    files.filter((file) => file.endsWith(".test.mjs") && !run.has(path.join(TESTS_PATH, file))),
    [],
  );
});

await test("the last job needs every other one and runs also when one of them failed", async () => {
  const jobs = await workflowJobs("ci.yml");
  const final = jobs[FINAL_JOB];
  assert.equal(final.if, `always() && (${NOT_A_DRAFT})`);
  assert.deepEqual(
    [FINAL_JOB, ...(final.needs ?? [])].toSorted(compareText),
    Object.keys(jobs).toSorted(compareText),
  );
});

await test("only a draft skips a job, and no failure is ignored", async () => {
  const workflows = await Promise.all([
    workflowJobs("audit.yml"),
    workflowJobs("ci.yml"),
    workflowJobs("codeql.yml"),
    workflowJobs("title.yml"),
  ]);
  const jobs = workflows.flatMap((workflow) => Object.entries(workflow));
  for (const [name, job] of jobs) {
    assert.ok(name === FINAL_JOB || job.if === NOT_A_DRAFT, `the condition of ${name}`);
    assert.ok("timeout-minutes" in job, `${name} has a time limit`);
    assert.ok(!("continue-on-error" in job), `${name} ignores no failure`);
    assert.ok(
      job.steps.every((step) => !("if" in step || "continue-on-error" in step)),
      `${name} skips no step and ignores no failure`,
    );
  }
});

await test("Oxlint runs every rule of eslint-plugin-unicorn, natively or as unicorn-js, unless turned off with a reason", async () => {
  const native = /** @type {OxlintRule[]} */ (await oxlintJson(["--rules", "--format=json"]));
  // The configuration has comments on lines of their own; a rule turned off there carries its reason.
  const text = await readFile(OXLINT_CONFIGURATION_PATH, "utf8");
  const configuration = /** @type {{ rules: Record<string, unknown> }} */ (
    JSON.parse(text.replaceAll(/^\s*\/\/.*$/gmu, ""))
  );
  const configured = new Set(Object.keys(configuration.rules));
  const nativeUnicorn = new Set(
    native.filter((rule) => rule.scope === "unicorn").map((rule) => rule.value),
  );
  const missing = Object.entries(unicorn.rules ?? {})
    .filter(([, rule]) => (rule.meta?.deprecated ?? false) === false)
    .map(([name]) => name)
    .filter((name) => !nativeUnicorn.has(name) && !configured.has(`unicorn-js/${name}`));
  assert.deepEqual(missing, []);
});

/**
 * Packs a package as npm publishes it and reads the licence in the archive.
 * @param {string} name - The directory of the package in packages/.
 * @param {string} directory - An empty directory for the archive.
 * @returns {Promise<string>} The text of package/LICENSE.
 */
const packedLicence = async (name, directory) => {
  const options = { directory: REPOSITORY_ROOT, environment: process.env };
  const packed = await runCaptured(
    "npm",
    ["pack", `./packages/${name}`, "--pack-destination", directory],
    options,
  );
  assert.equal(packed.status, SUCCESS, packed.output);
  const [archive] = await readdir(directory);
  const { output } = await runCaptured(
    "tar",
    ["-xOf", path.join(directory, archive), "package/LICENSE"],
    options,
  );
  return output;
};

// The CodeQL extractor of JavaScript and TypeScript, a required check, crashed on a file with bytes that are not valid UTF-8. A fixture that needs them names them with markers (tests/fixtures.test.mjs).
await test("every file of the repository is valid UTF-8", async () => {
  const { output } = await runCaptured("git", ["ls-files", "-z"], { directory: REPOSITORY_ROOT });
  const files = output.split("\0").filter((file) => file !== "");
  const invalid = await Promise.all(
    files.map(async (file) => {
      const location = path.join(REPOSITORY_ROOT, file);
      // A link to a directory, such as .claude/skills, has no text of its own.
      const status = await lstat(location);
      return !status.isFile() || isUtf8(await readFile(location)) ? [] : [file];
    }),
  );
  assert.ok(files.includes("package.json"));
  assert.deepEqual(invalid.flat(), []);
});

await test("npm packs the LICENSE of the repository into the plugin and the types", async (context) => {
  const licence = await readFile(path.join(REPOSITORY_ROOT, "LICENSE"), "utf8");
  await Promise.all(
    ["plugin", "types"].map(async (name) => {
      await context.test(name, async () => {
        assert.equal(
          await withDirectory(async (directory) => packedLicence(name, directory)),
          licence,
        );
      });
    }),
  );
});
