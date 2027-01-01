// Reads the diagnostics of a fixture in which one identifier has another name, as they are with the original name, so that the two can be compared. tests/renaming.test.mjs uses it, and tests/renamed-diagnostics.test.mjs shows which differences stay visible.

/**
 * The source of a fixture in which an identifier has another name.
 * @typedef {{ readonly name: string, readonly renamedIdentifier: string, readonly source: string }} RenamedSource
 */

// The first line and the first column of a file, as ttsc counts them.
const FIRST_POSITION = 1;
const START_OF_LINE = 0;

// The lines of a diagnostic: its header ("src/main.ts:8:10 - error TS200: [CP200] ...") and its detail lines ("  reason:      ..."). The source excerpt below them is left out, because the underline is as long as the renamed code.
const diagnosticLine = /^(?:\S+:\d+:\d+ - (?:error|warning) | {2}[a-z]+: )/u;
const headerPlace = /^(?<file>\S+):(?<row>\d+):(?<column>\d+)(?= - )/u;

/**
 * Matches a whole identifier.
 * @param {string} name - The identifier.
 * @returns {RegExp} A global expression that matches it as a whole word.
 */
const wholeWord = (name) => new RegExp(String.raw`\b${name}\b`, "gu");

/**
 * Writes the original identifier into a text in place of its other name.
 * @param {string} text - The text.
 * @param {RenamedSource} renamed - The other name and the original one.
 * @returns {string} The text with the original identifier.
 */
const withOriginalName = (text, renamed) =>
  text.replaceAll(wholeWord(renamed.name), () => renamed.renamedIdentifier);

/**
 * Writes the column of a header as it is in the original source. The column moves with the length of the name when the renamed identifier stands before the diagnostic in its line ("const current = await ..."); a diagnostic at another place of the line keeps another column.
 * @param {string} line - A line of a diagnostic.
 * @param {RenamedSource} renamed - The source that the diagnostic is about.
 * @returns {string} The line with the original column, or the same line when it is no header.
 */
const withOriginalColumn = (line, renamed) => {
  const { column = "", file = "", row = "" } = headerPlace.exec(line)?.groups ?? {};
  if (column === "") {
    return line;
  }
  const sourceLine = renamed.source.split("\n")[Number(row) - FIRST_POSITION] ?? "";
  const before = sourceLine.slice(START_OF_LINE, Number(column) - FIRST_POSITION);
  const original = withOriginalName(before, renamed).length + FIRST_POSITION;
  return line.replace(headerPlace, () => `${file}:${row}:${String(original)}`);
};

/**
 * The lines of the diagnostics that ttsc printed for a source, with the original identifier and the original columns.
 * @param {string} output - The output without terminal colors.
 * @param {RenamedSource} renamed - The source.
 * @returns {string[]} The lines.
 */
const originalDiagnostics = (output, renamed) => {
  const lines = output.split("\n").filter((line) => diagnosticLine.test(line));
  return lines.map((line) => withOriginalName(withOriginalColumn(line, renamed), renamed));
};

export { originalDiagnostics, wholeWord };
