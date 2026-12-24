// Tests of the program scripts/audit.mjs as the workflow audit runs it: its exit status and what it asks npm to do. A fake stands in for npm. tests/audit.test.mjs holds what npm answers.
import { REPOSITORY_ROOT, SUCCESS } from "#scripts/settings.mjs";
import { mkdir, readFile, readdir } from "node:fs/promises";
import { withDirectory, writeExecutable } from "./setup-fakes.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

// The workflow and the skill pull-requests tell the results apart by these numbers.
const NOT_CHECKED = 1;
const FOUND = 3;

// Keeps its arguments, one per line.
const SILENT_NPM = `#!/bin/sh
printf '%s\\n' "$@" >"$(dirname "$0")/$$.arguments"
`;

/**
 * A fake npm that reports two packages: the one that is asked about each time, found by its version, and another one.
 * @param {string} severity - The severity of the other one.
 * @returns {string} The text of the program.
 */
const fakeNpm = (severity) => {
  const program = `
  const { packages } = JSON.parse(require("node:fs").readFileSync("package-lock.json", "utf8"));
  const control = Object.keys(packages).filter((key) => packages[key].version === "0.1.1");
  const other = { fixAvailable: true, name: "other", nodes: ["other"], range: "*", severity: "${severity}", via: [] };
  console.log(JSON.stringify({ vulnerabilities: { control: { nodes: control }, other } }));`;
  return `${SILENT_NPM}exec "${process.execPath}" --eval '${program}'\n`;
};

/**
 * Runs the program with a fake npm.
 * @param {string} npm - The text of the fake.
 * @returns {Promise<{ readonly calls: readonly (readonly string[])[], readonly left: readonly string[], readonly output: string, readonly status: number }>} The exit status, the output, the arguments of each call of npm, and what is left in the folder for temporary files.
 */
const runWith = async (npm) => {
  const result = await withDirectory(async (directory) => {
    const programs = path.join(directory, "programs");
    const temporary = path.join(directory, "temporary");
    await mkdir(temporary);
    await writeExecutable(path.join(programs, "npm"), npm);
    const { output, status } = await runCaptured(process.execPath, ["scripts/audit.mjs"], {
      directory: REPOSITORY_ROOT,
      environment: {
        ...process.env,
        PATH: `${programs}${path.delimiter}${process.env.PATH}`,
        TMPDIR: temporary,
      },
    });
    const files = await readdir(programs);
    const logs = files.filter((file) => file.endsWith(".arguments"));
    const texts = await Promise.all(
      logs.map(async (file) => readFile(path.join(programs, file), "utf8")),
    );
    const calls = texts.map((text) => text.trim().split("\n"));
    return { calls, left: await readdir(temporary), output, status };
  });
  return result;
};

await test("the exit status tells a finding, no finding and no check apart", async (context) => {
  const cases = [
    { npm: fakeNpm("high"), status: FOUND },
    { npm: fakeNpm("critical"), status: FOUND },
    { npm: fakeNpm("moderate"), status: SUCCESS },
    { npm: SILENT_NPM, status: NOT_CHECKED },
  ];
  await Promise.all(
    cases.map(async ({ npm, status: expected }, index) => {
      await context.test(`case ${index}, status ${expected}`, async () => {
        const { left, output, status } = await runWith(npm);
        assert.equal(status, expected, output);
        assert.deepEqual(left, []);
      });
    }),
  );
});

await test("npm reads no configuration and asks the registry of npm", async () => {
  const { calls } = await runWith(fakeNpm("low"));
  assert.notDeepEqual(calls, []);
  for (const call of calls) {
    assert.ok(call.includes("--package-lock-only"));
    assert.ok(call.includes("--registry=https://registry.npmjs.org/"));
    const inside = call.flatMap(
      (argument) => /^--(?<option>[a-z]+)=.*\/temporary\//u.exec(argument)?.groups?.option ?? [],
    );
    assert.deepEqual(inside, ["prefix", "userconfig", "globalconfig", "cache"]);
  }
});
