// Tests of what a release rests on (AGENTS.md, "Version and release"): every place that states the version of the packages states the placeholder, and the workflows release and title have no more rights than they need. tests/release-runs.test.mjs runs their steps.
import { INSTALL_STEP, stepsOf } from "./release-history.mjs";
import { REPOSITORY_ROOT, WORKFLOWS_PATH } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { readFile } from "node:fs/promises";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

const ONE = 1;
const PLACEHOLDER = "0.0.0-development";
// The samples put these two together, because the test of every file reads this one too.
const PACKAGE = "@easter-proven-ts/types";
const RELEASED = "0.2.4";

/**
 * The versions of the packages of this repository in a file: in a package.json and in the entries of a package-lock.json, in every dependency on such a package that is no path, and in the plugin.
 * @param {string} file - The path, relative to the repository.
 * @param {string} text - The text of the file.
 * @returns {string[]} The versions.
 */
const statedVersions = (file, text) => {
  const patterns = [
    /@easter-proven-ts\/[\w-]+@(?<version>\d[^"\s`]*)/gu,
    /"@easter-proven-ts\/[\w-]+": "(?!file:)(?<version>[^"]*)"/gu,
  ];
  if (/^packages\/[^/]+\/package\.json$/u.test(file)) {
    patterns.push(/^ {2}"version": "(?<version>[^"]*)"/gmu);
  }
  if (path.basename(file) === "package-lock.json") {
    patterns.push(
      /^ {4}"(?:\.\.\/\.\.\/)?packages\/[^"]*": \{\n(?: {6}"name": .*\n)?(?: {6}"version": "(?<version>[^"]*)")?/gmu,
    );
  }
  if (file === "packages/plugin/go/settings/settings.go") {
    patterns.push(/^\tPluginVersion = "(?<version>[^"]*)"/gmu);
  }
  return patterns.flatMap((pattern) =>
    Array.from(text.matchAll(pattern), ({ groups }) => groups?.version ?? "no version"),
  );
};

await test("a dependency on a package of this repository states every value but a path", () => {
  const versions = [RELEASED, "^0.2.4", "~0.2.4", ">=0.2.4 <1.0.0", "*", "latest", "", PLACEHOLDER];
  const samples = [...versions, "file:../../packages/types"].map(
    (value) => `    "${PACKAGE}": "${value}"`,
  );
  for (const file of ["package.json", "package-lock.json", "README.md"]) {
    assert.deepEqual(
      samples.flatMap((sample) => statedVersions(file, sample)),
      versions,
    );
  }
});

await test("every other place that states the version of a package of this repository is found", () => {
  const stated = `      "version": "${RELEASED}",\n`;
  const entry = `": {\n      "name": "${PACKAGE}",\n`;
  const lock = `    "packages/types${entry}${stated}    "../../packages/types${entry}${stated}`;
  /**
   * The file, its text and the versions in it.
   * @type {[string, string, string[]][]}
   */
  const samples = [
    ["README.md", `npm install ${PACKAGE}@${RELEASED}`, [RELEASED]],
    ["packages/types/package.json", `{\n  "version": "${RELEASED}"\n}`, [RELEASED]],
    ["package-lock.json", lock, [RELEASED, RELEASED]],
    ["examples/new/package-lock.json", `    "../../packages/types${entry}`, ["no version"]],
    ["packages/plugin/go/settings/settings.go", `\tPluginVersion = "${RELEASED}"\n`, [RELEASED]],
  ];
  for (const [file, text, versions] of samples) {
    assert.deepEqual(statedVersions(file, text), versions, file);
  }
});

await test("every place that states the version of the packages states the placeholder", async () => {
  const { output } = await runCaptured("git", ["ls-files", "-z"], { directory: REPOSITORY_ROOT });
  const files = output.split("\0").filter((file) => /\.(?:json|md|mjs|cjs|go|yml)$/u.test(file));
  const stated = await Promise.all(
    files.map(async (file) => {
      const text = await readFile(path.join(REPOSITORY_ROOT, file), "utf8");
      return statedVersions(file, text).map((version) => ({ file, version }));
    }),
  );
  assert.ok(stated.flat().length > ONE);
  assert.deepEqual(
    stated.flat().filter((place) => place.version !== PLACEHOLDER),
    [],
  );
});

await test("the release workflow never runs for a fork, takes no secret, and can only write contents", async () => {
  const workflow = await readFile(path.join(WORKFLOWS_PATH, "release.yml"), "utf8");
  assert.match(workflow, /^ {2}push:\n {4}branches: \[main\]\n {2}workflow_dispatch:\n\n/mu);
  assert.match(
    workflow,
    /^ {4}if: github\.repository == 'EggProject\/easter-proven-ts' && github\.ref == 'refs\/heads\/main'$/mu,
  );
  assert.match(workflow, /^ {2}group: release-main\n {2}cancel-in-progress: false$/mu);
  assert.match(workflow, /^permissions: \{\}$/mu);
  assert.match(workflow, /^ {4}permissions:\n {6}#.*\n {6}contents: write\n {4}steps:$/mu);
  assert.doesNotMatch(workflow, /secrets\.|environment:/u);
});

await test("the release workflow reads the whole history, and repairs before it releases", async () => {
  const [checkout, , ...named] = await stepsOf("release");
  assert.deepEqual(checkout.with, { "fetch-depth": 0, "persist-credentials": false });
  // The tool semantic-release starts from the latest tag and never looks for its release.
  assert.deepEqual(
    named.map(({ env, name }) => [name, Object.keys(env ?? {})]),
    [
      [INSTALL_STEP, []],
      ["Publish the missing release of the latest tag", ["GH_TOKEN"]],
      ["Tag and publish the next version", ["GITHUB_TOKEN"]],
    ],
  );
});

await test("the workflow title only reads, and checks every new head and every new title", async () => {
  const workflow = await readFile(path.join(WORKFLOWS_PATH, "title.yml"), "utf8");
  assert.match(
    workflow,
    /^ {4}types: \[opened, edited, synchronize, reopened, ready_for_review\]$/mu,
  );
  assert.match(workflow, /^permissions: \{\}$/mu);
  assert.match(
    workflow,
    /^ {4}permissions:\n {6}contents: read\n {6}issues: read\n {6}pull-requests: read\n {4}steps:$/mu,
  );
});

await test("both workflows install the release tools, without the scripts of a package", async () => {
  const lists = await Promise.all([stepsOf("release"), stepsOf("title")]);
  assert.deepEqual(
    lists.map((steps) => steps.find(({ name }) => name === INSTALL_STEP)?.run),
    lists.map(() => "npm ci --ignore-scripts --prefix scripts/release"),
  );
});
