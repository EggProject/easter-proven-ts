// Compares the diagnostics that ttsc printed with those an expect.json states. tests/fixtures.test.mjs uses it for every fixture, and tests/expected-diagnostics.test.mjs shows which differences it finds.
import { NOT_FOUND, NO_LINE } from "#scripts/settings.mjs";
import assert from "node:assert/strict";

/**
 * @typedef {import("#scripts/ttsc-diagnostics.mjs").ExpectedDiagnostic} ExpectedDiagnostic
 * @typedef {import("#scripts/ttsc-diagnostics.mjs").PrintedDiagnostic} PrintedDiagnostic
 */

const SINGLE_ELEMENT = 1;

/**
 * Orders text by UTF-16 code units, like the default sort of an array.
 * @param {string} first - A text.
 * @param {string} second - Another text.
 * @returns {number} Negative, zero or positive.
 */
const compareText = (first, second) => Number(first > second) - Number(first < second);

/**
 * The key a diagnostic is matched by: its severity, code, file and line. A diagnostic without a severity is an error.
 * @param {{ readonly code: string, readonly severity?: string, readonly file?: string, readonly line?: number }} diagnostic - The diagnostic.
 * @returns {string} The key.
 */
const keyOf = (diagnostic) =>
  `${diagnostic.severity ?? "error"} ${diagnostic.code} ${diagnostic.file ?? ""}:${diagnostic.line ?? NO_LINE}`;

/**
 * Compares the printed diagnostics with the expected ones: the same multiset of keys, and every expected text in its diagnostic.
 * @param {readonly PrintedDiagnostic[]} actual - The printed diagnostics.
 * @param {readonly ExpectedDiagnostic[]} expected - The expected diagnostics.
 * @param {string} output - The output, for the failure message.
 */
const assertDiagnostics = (actual, expected, output) => {
  assert.deepEqual(
    actual.map((diagnostic) => keyOf(diagnostic)).toSorted(compareText),
    expected.map((diagnostic) => keyOf(diagnostic)).toSorted(compareText),
    `diagnostics differ.\n--- output ---\n${output}`,
  );
  // Several diagnostics can share a code, file and line (a return value and a borrowed parameter when the function returns): each expected one is matched with a printed one of its own that contains all its texts.
  const unmatched = [...actual];
  for (const diagnostic of expected) {
    const texts = diagnostic.contains ?? [];
    const candidates = unmatched.filter((candidate) => keyOf(candidate) === keyOf(diagnostic));
    const index = unmatched.findIndex((candidate) => {
      const containsAll = texts.every((text) => candidate.text.includes(text));
      return keyOf(candidate) === keyOf(diagnostic) && containsAll;
    });
    assert.ok(
      index !== NOT_FOUND,
      `${keyOf(diagnostic)} should contain ${JSON.stringify(texts)}, printed:\n${candidates.map((candidate) => candidate.text).join("\n")}`,
    );
    unmatched.splice(index, SINGLE_ELEMENT);
  }
};

export { assertDiagnostics, compareText };
