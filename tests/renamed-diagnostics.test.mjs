// Tests how the diagnostics of a renamed fixture are read: a column that moved only with the length of the name is the original one, and a diagnostic at another place of the same line stays another one, because a proof that depends on a name can report the wrong place too.
import assert from "node:assert/strict";
import { originalDiagnostics } from "./renamed-diagnostics.mjs";
import { test } from "node:test";

const ORIGINAL = "current";
const OTHER_NAMES = ["priceTheServiceAnsweredWith", "now"];
const FIRST_COLUMN = 1;

/**
 * What ttsc prints for one diagnostic of a line that has the name before, between and behind its two awaits.
 * @param {string} name - The name in the line.
 * @param {(source: string) => number} indexIn - Finds the place of the diagnostic in the line.
 * @returns {string[]} The lines of the diagnostic as they are with the original name.
 */
const readAt = (name, indexIn) => {
  const source = `const ${name} = await lookup(); lowest(${name}, await lookup(${name}));\n`;
  const column = String(indexIn(source) + FIRST_COLUMN);
  const output = `src/main.ts:1:${column} - warning TS201: [CP201] Not proven.\n  awaited:   lookup(${name})\n\n1 ${source}`;
  return originalDiagnostics(output, { name, renamedIdentifier: ORIGINAL, source });
};

/**
 * The place of the first await.
 * @param {string} source - The line.
 * @returns {number} Its index.
 */
const firstAwait = (source) => source.indexOf("await");

/**
 * The place of the last await.
 * @param {string} source - The line.
 * @returns {number} Its index.
 */
const lastAwait = (source) => source.lastIndexOf("await");

await test("a column that moves with the length of the name is the original one", () => {
  const first = [
    "src/main.ts:1:17 - warning TS201: [CP201] Not proven.",
    "  awaited:   lookup(current)",
  ];
  const last = [
    "src/main.ts:1:49 - warning TS201: [CP201] Not proven.",
    "  awaited:   lookup(current)",
  ];
  for (const name of [ORIGINAL, ...OTHER_NAMES]) {
    assert.deepEqual(readAt(name, firstAwait), first);
    assert.deepEqual(readAt(name, lastAwait), last);
  }
});

await test("a diagnostic at another place of the same line stays another one", () => {
  for (const name of OTHER_NAMES) {
    assert.notDeepEqual(readAt(name, firstAwait), readAt(ORIGINAL, lastAwait));
    assert.notDeepEqual(readAt(name, lastAwait), readAt(ORIGINAL, firstAwait));
  }
});
