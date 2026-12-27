// What the tests of docs/coverage and of docs/coverage-elements share: the probes, and how a row of a table is read.
import { FIXTURES_PATH, KNOWN_HOLE_PREFIX } from "#scripts/settings.mjs";
import { glob, readdir } from "node:fs/promises";
import path from "node:path";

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
 * @param {string} [directory] - The folder of the fixtures.
 * @returns {Promise<string[]>} The probes.
 */
const allProbes = async (directory = FIXTURES_PATH) => {
  // Turborepo leaves the folder of its logs behind when Git removes a fixture.
  const pattern = `{${COVERAGE_PREFIX},${KNOWN_HOLE_PREFIX}}*/expect.json`;
  const expectations = await Array.fromAsync(glob(pattern, { cwd: directory }));
  const fixtures = expectations.map((file) => path.dirname(file));
  const probesOfFixtures = await Promise.all(
    fixtures.toSorted(compareText).map(async (fixture) => {
      const sources = path.join(directory, fixture, "src");
      const files = await readdir(sources);
      return files.map((file) => path.join(sources, file));
    }),
  );
  return probesOfFixtures.flat();
};

export { allProbes, cellsOf, compareText };
