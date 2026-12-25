// Tests of the build and test tooling: the output of a child process is captured unchanged, the lint configuration covers every rule of eslint-plugin-unicorn, and the packages ship the licence of the repository.
import {
  OXLINT_CONFIGURATION_PATH,
  OXLINT_PATH,
  REPOSITORY_ROOT,
  SUCCESS,
} from "#scripts/settings.mjs";
import { readFile, readdir } from "node:fs/promises";
import { runCaptured, runCapturedBytes } from "#scripts/child-process.mjs";
import assert from "node:assert/strict";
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

// So many characters of two bytes that a pipe hands them over in several pieces.
const SEVERAL_PIECES = 100_000;
const MANY_RUNS = 100;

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

// On Linux an empty text is written into the pipe too, and that fails when the program has already ended. Only some of many runs come so late.
await test("a program without input that ends at once leaves no error of its pipe", async (context) => {
  const cases = { "an empty input": { input: "" }, "no input": {} };
  await Promise.all(
    Object.entries(cases).map(async ([name, options]) => {
      await context.test(name, async () => {
        const runs = await Promise.all(
          Array.from({ length: MANY_RUNS }, async () => {
            const { errors } = await runCapturedBytes("sh", ["-c", "exit 0"], options);
            const { output } = await runCaptured("sh", ["-c", "exit 0"], options);
            return `${errors}${output}`;
          }),
        );
        assert.deepEqual(
          runs.filter((text) => text !== ""),
          [],
        );
      });
    }),
  );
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
