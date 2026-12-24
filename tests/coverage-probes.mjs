// What the tests of docs/coverage and of docs/coverage-elements.md share: the probes, and how a row of a table is read.
import path from "node:path";
import { readdir } from "node:fs/promises";

const fixturesDirectory = path.join(import.meta.dirname, "fixtures");
// A fixture of known holes asserts today's wrong behaviour, so it fails once the hole is fixed (docs/wiki/Inside-the-Plugin.md).
const KNOWN_HOLE_PREFIX = "known-hole-";
const COVERAGE_PREFIX = "coverage-";

/**
 * Orders text by UTF-16 code units, like the default sort of an array.
 * @param {string} first - A text.
 * @param {string} second - Another text.
 * @returns {number} Negative, zero or positive.
 */
const compareText = (first, second) => Number(first > second) - Number(first < second);

/**
 * Splits a row of a Markdown table into its cells.
 * @param {string} line - The row.
 * @returns {string[]} Its cells, trimmed.
 */
const cellsOf = (line) => {
  return line
    .slice(line.indexOf("|") + "|".length, line.lastIndexOf("|"))
    .split("|")
    .map((cell) => cell.trim());
};

/**
 * Every probe of the coverage and known-hole fixtures, as absolute paths.
 * @returns {Promise<string[]>} The probes.
 */
const allProbes = async () => {
  const entries = await readdir(fixturesDirectory, { withFileTypes: true });
  const fixtures = entries
    .filter((entry) => entry.isDirectory())
    .map((entry) => entry.name)
    .filter((name) => name.startsWith(COVERAGE_PREFIX) || name.startsWith(KNOWN_HOLE_PREFIX));
  const probesOfFixtures = await Promise.all(
    fixtures.map(async (fixture) => {
      const sources = path.join(fixturesDirectory, fixture, "src");
      const files = await readdir(sources);
      return files.map((file) => path.join(sources, file));
    }),
  );
  return probesOfFixtures.flat();
};

export { KNOWN_HOLE_PREFIX, allProbes, cellsOf, compareText, fixturesDirectory };
