// A proof must not depend on the names in the source: z3 can answer differently for the same formula under other symbol names, so the plugin never puts a source name in a query. Each fixture below is checked with one identifier renamed (a parameter, a field of an object type), and every diagnostic (code, file, line, condition, reason, counterexample) must be the same, apart from the name itself.
import {
  EMPTY_LENGTH,
  FIXTURES_PATH,
  NODE_MODULES_PATH,
  PROJECT_NAME,
  TTSC_PATH,
} from "#scripts/settings.mjs";
import { copyFile, mkdir, mkdtemp, readFile, rm, symlink, writeFile } from "node:fs/promises";
import { originalDiagnostics, wholeWord } from "./renamed-diagnostics.mjs";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { renamingCases } from "./renaming-cases.mjs";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

/**
 * @typedef {import("./renaming-cases.mjs").RenamingCase} RenamingCase
 */

/**
 * Writes a copy of the fixture in which the renamed identifier has another name.
 * @param {RenamingCase} renaming - The fixture and the renamed identifier.
 * @param {string} name - The name the identifier gets.
 * @param {string} copy - The directory of the copy.
 * @returns {Promise<string>} The source with the other name.
 */
const writeRenamedCopy = async (renaming, name, copy) => {
  const fixture = path.join(FIXTURES_PATH, renaming.fixture);
  const source = await readFile(path.join(fixture, "src", "main.ts"), "utf8");
  const renamed = source.replaceAll(wholeWord(renaming.renamedIdentifier), () => name);
  await mkdir(path.join(copy, "src"));
  await Promise.all([
    copyFile(path.join(fixture, "tsconfig.json"), path.join(copy, "tsconfig.json")),
    writeFile(path.join(copy, "src", "main.ts"), renamed),
    symlink(NODE_MODULES_PATH, path.join(copy, "node_modules"), "dir"),
  ]);
  return renamed;
};

/**
 * Checks a copy of the fixture in which the renamed identifier has another name.
 * @param {RenamingCase} renaming - The fixture and the renamed identifier.
 * @param {string} name - The name the identifier gets.
 * @returns {Promise<{ status: number, diagnostics: string[] }>} The exit status and the lines of the diagnostics without terminal colors, with the original identifier and the columns it gives.
 */
const checkRenamed = async (renaming, name) => {
  const copy = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-rename-${name}-`));
  try {
    const source = await writeRenamedCopy(renaming, name, copy);
    const result = await runCaptured(process.execPath, [TTSC_PATH, "check", "--cwd", copy], {
      directory: copy,
      environment: process.env,
    });
    // oxlint-disable-next-line eslint/no-control-regex -- the escape character starts the terminal color codes this removes
    const output = result.output.replaceAll(/\u{1B}\[[\d;]*m/gu, "");
    const { renamedIdentifier } = renaming;
    return {
      diagnostics: originalDiagnostics(output, { name, renamedIdentifier, source }),
      status: result.status,
    };
  } finally {
    await rm(copy, { force: true, recursive: true });
  }
};

/**
 * Checks that a fixture gives the same diagnostics for every name of its renamed identifier.
 * @param {RenamingCase} renaming - The fixture and the renamed identifier.
 * @returns {Promise<void>} When the test is done.
 */
const testRenaming = async (renaming) => {
  await test(`${renaming.fixture} gives the same diagnostics for every name of ${renaming.renamedIdentifier}`, async () => {
    const names = [renaming.renamedIdentifier, ...renaming.otherNames];
    const [baseline, ...renamed] = await Promise.all(
      names.map(async (name) => checkRenamed(renaming, name)),
    );
    assert.ok(
      baseline.diagnostics.some((line) => line.includes("[CP")),
      "the fixture reports its diagnostics",
    );
    for (const [index, result] of renamed.entries()) {
      assert.deepEqual(
        result,
        baseline,
        `renaming ${renaming.renamedIdentifier} to ${renaming.otherNames[index] ?? ""} changed the diagnostics`,
      );
    }
  });
};

// Started in the folder of a fixture, by the task check:renaming of its package.json.
const cases = renamingCases.filter(({ fixture }) => fixture === path.basename(process.cwd()));
assert.notEqual(cases.length, EMPTY_LENGTH, "the folder is a fixture of the cases");
for (const renaming of cases) {
  // oxlint-disable-next-line eslint/no-await-in-loop -- the renaming tests run one after the other, each with its copies in parallel
  await testRenaming(renaming);
}
