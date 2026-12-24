// Tests of the program scripts/audit.mjs as the workflow audit runs it: its exit status and what it asks npm to do. Fakes stand in for npm and for the registry. tests/audit.test.mjs holds what npm answers.
import { REPOSITORY_ROOT, SUCCESS } from "#scripts/settings.mjs";
import { mkdir, readFile, readdir, writeFile } from "node:fs/promises";
import { withDirectory, writeExecutable } from "./setup-fakes.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { pathToFileURL } from "node:url";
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

// Answers for the registry with the entries of the lock files of this repository.
const REGISTRY = `
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
const files = execFileSync("git", ["ls-files", "*package-lock.json"], { encoding: "utf8" }).trim();
const manifests = {};
for (const file of files.split("\\n")) {
  const { packages } = JSON.parse(readFileSync(file, "utf8"));
  for (const [location, { resolved, version }] of Object.entries(packages)) {
    const name = location.split("node_modules/").at(-1);
    manifests[\`\${name} \${version}\`] = { dist: { tarball: resolved }, name, version };
  }
}
globalThis.fetch = async (address, { signal }) => {
  // Without a time limit the check would wait until the job is stopped, and say nothing.
  signal.throwIfAborted();
  const [name, version] = address.replace("https://registry.npmjs.org/", "").split("/");
  return Response.json(manifests[\`\${decodeURIComponent(name)} \${version}\`]);
};
`;

/**
 * The arguments of each call of the fake npm.
 * @param {string} programs - The folder of the fake.
 * @returns {Promise<string[][]>} The arguments.
 */
const callsIn = async (programs) => {
  const files = await readdir(programs);
  const logs = files.filter((file) => file.endsWith(".arguments"));
  return Promise.all(
    logs.map(async (file) => {
      const text = await readFile(path.join(programs, file), "utf8");
      return text.trim().split("\n");
    }),
  );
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
    const preload = path.join(directory, "registry.mjs");
    await mkdir(temporary);
    await writeFile(preload, REGISTRY);
    await writeExecutable(path.join(programs, "npm"), npm);
    const { output, status } = await runCaptured(
      process.execPath,
      ["--import", pathToFileURL(preload).href, "scripts/audit.mjs"],
      {
        directory: REPOSITORY_ROOT,
        environment: {
          ...process.env,
          PATH: `${programs}${path.delimiter}${process.env.PATH}`,
          TMPDIR: temporary,
        },
      },
    );
    return { calls: await callsIn(programs), left: await readdir(temporary), output, status };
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
