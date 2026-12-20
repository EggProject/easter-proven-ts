// A proof must not depend on the names in the source: z3 can answer differently for the same formula under other symbol names, so the plugin never puts a source name in a query. A fixture is checked with one identifier renamed, and every diagnostic (code, file, line, condition, reason, counterexample) must be the same, apart from the name itself.
import { copyFile, mkdir, mkdtemp, readFile, rm, symlink, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

const root = path.resolve(import.meta.dirname, "..");
const fixture = path.join(root, "tests", "fixtures", "cp200-unsupported");
const ttsc = path.join(root, "node_modules", "ttsc", "lib", "launcher", "ttsc.js");
const renamedIdentifier = "quantity";
const otherNames = ["qty", "units", "count", "amount", "numberOfItemsInTheShoppingCartOfTheCustomer"];

/**
 * Matches a whole identifier.
 * @param {string} name - The identifier.
 * @returns {RegExp} A global expression that matches it as a whole word.
 */
const wholeWord = (name) => new RegExp(String.raw`\b${name}\b`, "gu");

// The lines of a diagnostic: its header ("src/main.ts:8:10 - error TS200: [CP200] ...") and its detail lines ("  reason:      ..."). The source excerpt below them is left out, because the underline is as long as the renamed code.
const diagnosticLine = /^(?:\S+:\d+:\d+ - error | {2}[a-z]+: )/u;

/**
 * Writes a copy of the fixture in which the renamed identifier has another name.
 * @param {string} name - The name the identifier gets.
 * @param {string} copy - The directory of the copy.
 */
const writeRenamedCopy = async (name, copy) => {
  const source = await readFile(path.join(fixture, "src", "main.ts"), "utf8");
  const renamed = source.replaceAll(wholeWord(renamedIdentifier), () => name);
  await mkdir(path.join(copy, "src"));
  await Promise.all([
    copyFile(path.join(fixture, "tsconfig.json"), path.join(copy, "tsconfig.json")),
    writeFile(path.join(copy, "src", "main.ts"), renamed),
    symlink(path.join(root, "node_modules"), path.join(copy, "node_modules"), "dir"),
  ]);
};

/**
 * Checks a copy of the fixture in which the renamed identifier has another name.
 * @param {string} name - The name the identifier gets.
 * @returns {Promise<{ status: number, diagnostics: string[] }>} The exit status and the lines of the diagnostics without terminal colors, with the name written back as the original identifier.
 */
const checkRenamed = async (name) => {
  const copy = await mkdtemp(path.join(os.tmpdir(), `easter-proven-ts-rename-${name}-`));
  try {
    await writeRenamedCopy(name, copy);
    const result = await runCaptured(process.execPath, [ttsc, "check", "--cwd", copy], { directory: copy, environment: process.env });
    // oxlint-disable-next-line eslint/no-control-regex -- the escape character starts the terminal color codes this removes
    const lines = result.output.replaceAll(/\u{1B}\[[\d;]*m/gu, "").split("\n");
    const diagnostics = lines.filter((line) => diagnosticLine.test(line)).map((line) => line.replaceAll(wholeWord(name), () => renamedIdentifier));
    return { diagnostics, status: result.status };
  } finally {
    await rm(copy, { force: true, recursive: true });
  }
};

await test(`cp200-unsupported gives the same diagnostics for every name of ${renamedIdentifier}`, async () => {
  const [baseline, ...renamed] = await Promise.all([renamedIdentifier, ...otherNames].map(async (name) => checkRenamed(name)));
  assert.ok(
    baseline.diagnostics.some((line) => line.includes("[CP200]")),
    "the fixture reports its diagnostics",
  );
  for (const [index, result] of renamed.entries()) {
    assert.deepEqual(result, baseline, `renaming ${renamedIdentifier} to ${otherNames[index] ?? ""} changed the diagnostics`);
  }
});
