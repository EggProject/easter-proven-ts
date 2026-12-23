// Tests of the build and test tooling: the local CI runs the steps of the workflow, the lint configuration covers every rule of eslint-plugin-unicorn, and a JSDoc type in a TypeScript file is a lint error.
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { steps } from "#scripts/ci-steps.mjs";
import { test } from "node:test";
import unicorn from "eslint-plugin-unicorn";

const root = path.resolve(import.meta.dirname, "..");
const oxlint = path.join(root, "node_modules", ".bin", "oxlint");
const SUCCESS = 0;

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
  const result = await runCaptured(oxlint, commandArguments, {
    directory: root,
    environment: process.env,
  });
  assert.equal(result.status, SUCCESS, result.output);
  const parsed = /** @type {unknown} */ (JSON.parse(result.output));
  return parsed;
};

await test("npm run ci runs exactly the commands of .github/workflows/ci.yml", async () => {
  const workflow = await readFile(path.join(root, ".github", "workflows", "ci.yml"), "utf8");
  const commands = Array.from(
    workflow.matchAll(/^\s+run: (?<command>.+)$/gmu),
    (match) => match.groups?.command ?? "",
  );
  assert.deepEqual(
    steps.map((step) => step.join(" ")),
    commands,
  );
});

await test("Oxlint runs every rule of eslint-plugin-unicorn, natively or as unicorn-js, unless turned off with a reason", async () => {
  const native = /** @type {OxlintRule[]} */ (await oxlintJson(["--rules", "--format=json"]));
  // The configuration has comments on lines of their own; a rule turned off there carries its reason.
  const text = await readFile(path.join(root, ".oxlintrc.json"), "utf8");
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

await test("Oxlint rejects a JSDoc type in a TypeScript file", async () => {
  const directory = await mkdtemp(path.join(os.tmpdir(), "easter-proven-ts-jsdoc-"));
  try {
    const file = path.join(directory, "typed.ts");
    await writeFile(
      file,
      "/**\n * Returns the value.\n * @param {number} value - The value.\n * @returns {number} The same value.\n */\nexport const same = (value: number): number => value;\n",
    );
    // On GitHub Actions Oxlint chooses another output format by itself.
    const configuration = path.join(root, ".oxlintrc.json");
    const result = await runCaptured(oxlint, ["--format=default", "-c", configuration, file], {
      directory: root,
      environment: process.env,
    });
    assert.notEqual(result.status, SUCCESS, result.output);
    assert.match(result.output, /jsdoc-js\(no-types\): Types are not permitted on @param/u);
    assert.match(result.output, /jsdoc-js\(no-types\): Types are not permitted on @returns/u);
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
});
