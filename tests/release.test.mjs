// Tests of what the version pull request and the release rest on (AGENTS.md, "Version and release"): every place that states the version agrees, the release workflow has no more rights than it needs, and the workflow title accepts what release-please can read.
import { REPOSITORY_ROOT, SUCCESS, WORKFLOWS_PATH } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { readFile } from "node:fs/promises";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

const FAILURE = 1;
const ONE = 1;
const PARTS = 2;

/**
 * The versions of the packages of this repository in a file: in a package.json and in the entries of a package-lock.json, in every dependency on such a package, and in the plugin.
 * @param {string} file - The path, relative to the repository.
 * @param {string} text - The text of the file.
 * @returns {string[]} The versions.
 */
const statedVersions = (file, text) => {
  const patterns = [/@easter-proven-ts\/[\w-]+(?:": "|@)(?<version>\d[^"\s`]*)/gu];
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

await test("every place that states the version of the packages states the same", async () => {
  const { output } = await runCaptured("git", ["ls-files", "-z"], { directory: REPOSITORY_ROOT });
  const files = output.split("\0").filter((file) => /\.(?:json|md|mjs|cjs|go|yml)$/u.test(file));
  const stated = await Promise.all(
    files.map(async (file) => {
      const text = await readFile(path.join(REPOSITORY_ROOT, file), "utf8");
      return statedVersions(file, text).map((version) => ({ file, version }));
    }),
  );
  const manifest = await readFile(
    path.join(REPOSITORY_ROOT, ".release-please-manifest.json"),
    "utf8",
  );
  const { ".": released } = /** @type {{ ".": string }} */ (JSON.parse(manifest));
  // Nothing is released yet: the packages state the version the first release will have.
  const version = released === "0.0.0" ? "0.1.0" : released;
  assert.ok(stated.flat().length > ONE);
  assert.deepEqual(
    stated.flat().filter((place) => place.version !== version),
    [],
  );
});

await test("release-please writes an open version pull request again after every commit on main", async () => {
  const text = await readFile(path.join(REPOSITORY_ROOT, "release-please-config.json"), "utf8");
  const configuration = /** @type {{ "always-update"?: unknown }} */ (JSON.parse(text));
  // Without it, a commit that stays out of the changelog leaves the version branch as it is, and a new file that states the version stays on the old one there. Below "packages", release-please ignores the setting.
  assert.equal(configuration["always-update"], true);
});

await test("the release workflow never runs for a fork, and its token can only write contents and pull requests", async () => {
  const workflow = await readFile(path.join(WORKFLOWS_PATH, "release.yml"), "utf8");
  assert.match(workflow, /^ {2}push:\n {4}branches: \[main\]\n {2}workflow_dispatch:\n\n/mu);
  assert.match(
    workflow,
    /^ {4}if: github\.repository == 'EggProject\/easter-proven-ts' && github\.ref == 'refs\/heads\/main'$/mu,
  );
  // A secret of this environment is out of reach of other branches, a repository secret is not.
  assert.match(workflow, /^ {4}environment: release$/mu);
  assert.deepEqual(
    Array.from(workflow.matchAll(/^\s*(?<permission>permission.*)$/gmu), ([, line]) => line),
    ["permissions: {}", "permission-contents: write", "permission-pull-requests: write"],
  );
});

await test("the workflow title accepts exactly the titles release-please can read", async (context) => {
  const workflow = await readFile(path.join(WORKFLOWS_PATH, "title.yml"), "utf8");
  const [, script = ""] = workflow.split("run: |\n", PARTS);
  assert.notEqual(script, "");
  /**
   * The titles and the exit status of the check.
   * @type {[string, number][]}
   */
  const cases = [
    ["feat: prove more", SUCCESS],
    ["fix(prover)!: keep -0 out (#29)", SUCCESS],
    ["chore(main): release 0.1.0", SUCCESS],
    ['docs: quote "$(exit 7)" and `exit 7`; exit 7', SUCCESS],
    ["", FAILURE],
    ["Prove more", FAILURE],
    ["feature: prove more", FAILURE],
    ["feat prove more", FAILURE],
    ["feat:prove more", FAILURE],
    ["feat(a b): prove more", FAILURE],
    ["$(exit 0)", FAILURE],
  ];
  await Promise.all(
    cases.map(async ([title, expected]) => {
      await context.test(title, async () => {
        const environment = { PATH: process.env.PATH, TITLE: title };
        const { output, status } = await runCaptured("bash", ["-e", "-c", script], { environment });
        assert.equal(status, expected, output);
      });
    }),
  );
});

await test("every file that release-please changes at a marker has the marker behind a version", async () => {
  const text = await readFile(path.join(REPOSITORY_ROOT, "release-please-config.json"), "utf8");
  const configuration =
    /** @type {{ packages: { ".": { "extra-files": (string | object)[] } } }} */ (JSON.parse(text));
  // An entry that is an object names the place in a JSON file and needs no marker.
  const files = configuration.packages["."]["extra-files"].filter(
    (entry) => typeof entry === "string",
  );
  assert.notDeepEqual(files, []);
  await Promise.all(
    files.map(async (file) => {
      const marked = await readFile(path.join(REPOSITORY_ROOT, file), "utf8");
      assert.match(marked, /"\d+\.\d+\.\d+" \/\/ x-release-please-version$/mu, file);
    }),
  );
});
