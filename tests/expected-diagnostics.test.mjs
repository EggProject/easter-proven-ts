// Tests the comparison of the diagnostics that ttsc printed with an expect.json: a missing, an additional and a wrong warning each fail, and so do an error in the place of a warning and a warning in the place of an error. The output is recorded from ttsc.
import assert from "node:assert/strict";
import { assertDiagnostics } from "./expected-diagnostics.mjs";
import { parseDiagnostics } from "#scripts/ttsc-diagnostics.mjs";
import { test } from "node:test";

/**
 * @typedef {import("#scripts/ttsc-diagnostics.mjs").ExpectedDiagnostic} ExpectedDiagnostic
 */

const FIRST_LINE = 14;
const SECOND_LINE = 15;
const OTHER_LINE = 16;

/**
 * The output of a diagnostic of an await, as ttsc prints it.
 * @param {string} severity - The word that ttsc prints for the severity.
 * @param {number} line - The line of the await.
 * @returns {string} The output.
 */
const printed = (severity, line) => {
  return `src/main.ts:${String(line)}:19 - ${severity} TS201: [CP201] Not proven that discounted goes on after this await.
  at:        src/main.ts:${String(line)}
  function:  discounted
  reason:    the proof that the program goes on stops at this await, because it is not proven that the awaited Promise settles; the build does not fail for this
  awaited:   lookupPrice(price)

${String(line)}   const current = await lookupPrice(price);
                       ~~~~~~~~~~~~~~~~~~~~~~~~

`;
};

/**
 * The entry of an expect.json for the warning in a line.
 * @param {number} line - The line of the await.
 * @returns {ExpectedDiagnostic} The entry.
 */
const warning = (line) => {
  return {
    code: "CP201",
    contains: ["function:  discounted", "awaited:   lookupPrice(price)"],
    file: "src/main.ts",
    line,
    severity: "warning",
  };
};

/**
 * Compares an output with the entries of an expect.json.
 * @param {string} output - The output of ttsc.
 * @param {readonly ExpectedDiagnostic[]} expected - The entries.
 */
const compare = (output, expected) => {
  assertDiagnostics(parseDiagnostics(output), expected, output);
};

const bothWarnings = printed("warning", FIRST_LINE) + printed("warning", SECOND_LINE);

await test("the stated warnings pass, in every order", () => {
  compare(bothWarnings, [warning(SECOND_LINE), warning(FIRST_LINE)]);
});

await test("a warning is read in the three forms of ttsc", () => {
  const output = [
    "src/a.ts:4:10 - warning TS201: [CP201] first",
    "  - warning TS201: [CP201] second",
    "src/a.ts(4,10): warning TS201: [CP201] third",
  ].join("\n");
  assert.deepEqual(
    parseDiagnostics(output).map(({ code, severity, text }) => `${severity} ${code}: ${text}`),
    [
      "warning CP201: [CP201] first",
      "warning CP201: [CP201] second",
      "warning CP201: [CP201] third",
    ],
  );
});

await test("a missing warning fails", () => {
  assert.throws(() => {
    compare(printed("warning", FIRST_LINE), [warning(FIRST_LINE), warning(SECOND_LINE)]);
  }, /diagnostics differ/u);
});

await test("an additional warning fails", () => {
  assert.throws(() => {
    compare(bothWarnings, [warning(FIRST_LINE)]);
  }, /diagnostics differ/u);
  assert.throws(() => {
    compare(printed("warning", FIRST_LINE), []);
  }, /diagnostics differ/u);
});

await test("a wrong warning fails: another line, another code or another text", () => {
  const output = printed("warning", FIRST_LINE);
  assert.throws(() => {
    compare(output, [warning(OTHER_LINE)]);
  }, /diagnostics differ/u);
  assert.throws(() => {
    compare(output, [{ ...warning(FIRST_LINE), code: "CP200" }]);
  }, /diagnostics differ/u);
  assert.throws(() => {
    compare(output, [{ ...warning(FIRST_LINE), contains: ["awaited:   otherPrice(price)"] }]);
  }, /should contain/u);
});

await test("an error in the place of a warning fails, and a warning in the place of an error", () => {
  const { severity, ...error } = warning(FIRST_LINE);
  assert.equal(severity, "warning");
  assert.throws(() => {
    compare(printed("error", FIRST_LINE), [warning(FIRST_LINE)]);
  }, /diagnostics differ/u);
  assert.throws(() => {
    compare(printed("warning", FIRST_LINE), [error]);
  }, /diagnostics differ/u);
  compare(printed("error", FIRST_LINE), [error]);
});
