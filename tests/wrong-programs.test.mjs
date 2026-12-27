// Compiles and runs every program that tests/wrong-programs/programs.json makes: each has to return a number below zero, although its type promises none, and its correct twin has to return one that keeps the promise. The Go tests of the plugin (packages/plugin/go/analyze/wrongprograms_test.go) take from here that a program is wrong.
import { allPrograms, compile, run, twinValues } from "./program-families.mjs";
import { mkdtemp, rm } from "node:fs/promises";
import { PROJECT_NAME } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

const ZERO = 0;

const wrong = allPrograms();
const wrongTexts = new Set(wrong.map(({ text }) => text));
// A program without a value for its twin has none.
const twins = allPrograms(twinValues).filter(({ text }) => !wrongTexts.has(text));

/**
 * Compiles programs, runs one after the other, and names those that do not give what is expected.
 * @param {readonly import("./program-families.mjs").Program[]} programs - The programs.
 * @param {(value: number) => boolean} isExpected - Whether a program may return a number.
 * @returns {Promise<string[]>} The names and what the programs returned.
 */
const unexpected = async (programs, isExpected) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-wrong-programs-`));
  try {
    assert.equal(await compile(directory, programs), "", "TypeScript accepts all of them");
    const values = await Promise.all(
      programs.map(async (_program, index) => run(directory, index)),
    );
    return programs.flatMap(({ name }, index) => {
      const value = values[index];
      return typeof value === "number" && isExpected(value) ? [] : `${name}: ${String(value)}`;
    });
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

await test("each wrong program breaks what its type promises", async () => {
  assert.deepEqual(await unexpected(wrong, (value) => value < ZERO), []);
});

await test("the correct twin of each keeps it", async () => {
  assert.deepEqual(await unexpected(twins, (value) => value >= ZERO), []);
});
