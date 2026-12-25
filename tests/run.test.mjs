// Tests that "npm test" runs what it selects and that it fails when a step fails, did not run, or read something else than it states, in the disposable repository of tests/affected-repository.mjs. A step that did not run must never look like one that passed. A small program stands in for strace, so the test needs neither strace, z3 nor a network.
import { beforeEach, suite, test } from "node:test";
import { directory, remove, reset, runScript, write } from "./affected-repository.mjs";
import { realpath, writeFile } from "node:fs/promises";
import { runCaptured, runCapturedBytes, runInherited } from "#scripts/child-process.mjs";
import { withDirectory, writeExecutable } from "./setup-fakes.mjs";
import { SUCCESS } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import path from "node:path";

const PROGRAM = "scripts/test.mjs";
// How "npm test" begins the output of a step that it ran.
const RAN = /^=== (?<label>.+) \([\d.]+ s\)$/gmu;
// The folders of programs without those of the npm packages, which the disposable repository does not have.
const FOLDERS = (process.env.PATH ?? "").split(path.delimiter);
const WITHOUT_PACKAGES = FOLDERS.filter((folder) => !folder.includes("node_modules"));
const FAILED = 3;
// Gives FAKE_TRACE as what strace wrote about the command, and ends as the command would, without running it.
const FAKE_STRACE = `#!/bin/sh
for argument; do
  case "$argument" in --output=*) cp "$FAKE_TRACE" "\${argument#--output=}.1" ;; esac
done
exit "$FAKE_STATUS"
`;

/**
 * Sorts names.
 * @param {readonly string[]} names - The names.
 * @returns {string[]} The sorted names.
 */
const sorted = (names) => names.toSorted((first, second) => first.localeCompare(second, "en"));

/**
 * Runs "npm test" in the disposable repository.
 * @param {readonly string[]} names - The names of the steps, and options.
 * @param {Readonly<Record<string, string>>} [variables] - Environment variables.
 * @returns {Promise<import("#scripts/child-process.mjs").CapturedRun>} The exit status and the output.
 */
const runTests = async (names, variables = {}) => {
  const environment = { PATH: WITHOUT_PACKAGES.join(path.delimiter), ...variables };
  return runCaptured(process.execPath, [PROGRAM, ...names], { directory, environment });
};

/**
 * What strace writes when a program opened a file of the disposable repository.
 * @param {string} file - The path from the root.
 * @returns {Promise<string>} The line.
 */
const opened = async (file) => {
  // On macOS the temporary folder is a link, and the programs see the folder that it leads to.
  const folder = await realpath(directory);
  const target = path.join(folder, file);
  return `openat(AT_FDCWD<${folder}>, "${target}", O_RDONLY) = 3<${target}>`;
};

/**
 * Runs a step in the disposable repository under the stand-in for strace.
 * @param {string} name - The name of the step.
 * @param {string} trace - What strace writes.
 * @param {number} status - The exit status of the step.
 * @returns {Promise<import("#scripts/child-process.mjs").CapturedRun>} The exit status and the output.
 */
const runTraced = async (name, trace, status) => {
  return withDirectory(async (programs) => {
    const file = path.join(programs, "trace.txt");
    await writeFile(file, `${trace}\n`);
    await writeExecutable(path.join(programs, "strace"), FAKE_STRACE);
    return runTests(["--trace", name], {
      FAKE_STATUS: String(status),
      FAKE_TRACE: file,
      PATH: [programs, ...WITHOUT_PACKAGES].join(path.delimiter),
    });
  });
};

await suite("a run of npm test", async () => {
  beforeEach(reset);
  await test("without names it runs every affected test, names the affected checks, and fails when a step fails", async () => {
    await write("docs/performance.md");
    const list = await runScript([PROGRAM, "--list"]);
    const asked = /** @type {{ name: string, item: string }[]} */ (JSON.parse(list));
    const tests = asked.filter(({ name }) => name !== "format");
    // Without the npm packages the steps fail here, which is what this test needs.
    const { output, status } = await runTests([]);
    const ran = Array.from(output.matchAll(RAN), ({ groups }) => groups?.label ?? "");
    assert.deepEqual(sorted(ran), sorted(tests.map(({ item, name }) => `${name} ${item}`)));
    assert.notEqual(status, SUCCESS);
    assert.match(output, /^Failed: scripts /mu);
    assert.match(output, /^The change affects these checks too.*: npm test -- format$/mu);
  });

  await test("a step that needs z3 is skipped without it on the computer, and fails the CI", async () => {
    await write("tests/fixtures/config-disabled/src/discount.ts");
    const local = await runTests(["fixtures"]);
    assert.equal(local.status, SUCCESS, local.output);
    assert.match(local.output, /^Skipped without z3: fixtures config-disabled\.$/mu);
    for (const variable of ["CI", "GITHUB_ACTIONS"]) {
      // oxlint-disable-next-line eslint/no-await-in-loop -- both runs prepare the same repository
      const { output, status } = await runTests(["fixtures"], { [variable]: "true" });
      assert.notEqual(status, SUCCESS, output);
      assert.match(output, /did not run, although the CI needs them: fixtures config-disabled/u);
    }
  });
});

await suite("a run of npm test under a trace, as in the CI", async () => {
  beforeEach(reset);
  await test("a traced step passes only when it succeeds and reads what it states", async () => {
    await write("docs/performance.md");
    // The other files that the check of the format states are in scripts/trace-exceptions.mjs.
    const trace = await opened("node_modules/oxfmt/index.js");
    const passed = await runTraced("format", trace, SUCCESS);
    assert.equal(passed.status, SUCCESS, passed.output);
    const failed = await runTraced("format", trace, FAILED);
    assert.notEqual(failed.status, SUCCESS);
    assert.doesNotMatch(failed.output, /✖/u);
    const unread = await runTraced("format", "", SUCCESS);
    assert.notEqual(unread.status, SUCCESS);
    assert.match(unread.output, /^✖ format does not read oxfmt, but/mu);
  });

  await test("a traced step that reads a file it does not state fails", async () => {
    await write(".golangci.yml");
    const { output, status } = await runTraced(
      "lint-go",
      await opened("scripts/setup.sh"),
      SUCCESS,
    );
    assert.notEqual(status, SUCCESS);
    assert.match(output, /^✖ lint-go reads scripts\/setup\.sh, but/mu);
  });
});

await test("a program that cannot start, or that a signal ends, has not succeeded", async () => {
  const missing = path.join(directory, "missing-program");
  const killed = ["-e", "process.kill(process.pid, 'SIGKILL')"];
  const runs = await Promise.all([
    runCaptured(missing, [], {}),
    runCapturedBytes(missing, [], {}),
    runInherited(missing, [], {}),
    runCaptured(process.execPath, killed, {}),
  ]);
  const statuses = runs.map((run) => (typeof run === "number" ? run : run.status));
  assert.ok(!statuses.includes(SUCCESS), statuses.join(", "));
});

await remove();
