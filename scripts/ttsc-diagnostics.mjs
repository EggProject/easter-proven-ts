// Runs ttsc on a fixture and parses the diagnostics it prints. tests/fixtures.test.mjs uses it to compare a fixture with its expect.json (tests/expected-diagnostics.mjs), and tests/coverage.test.mjs reads the same expect.json types.
import { EMPTY_LENGTH, NO_LINE, TTSC_PATH } from "./settings.mjs";
import { runCaptured } from "./child-process.mjs";

/**
 * A diagnostic an expect.json requires: an error, or a warning when severity says so. A warning does not change the exit code.
 * @typedef {{ readonly code: string, readonly severity?: "warning", readonly file?: string, readonly line?: number, readonly contains?: readonly string[] }} ExpectedDiagnostic
 */

/**
 * A call of the emitted JavaScript and what it must return or throw.
 * @typedef {{ readonly module: string, readonly expression: string, readonly returns?: unknown, readonly throws?: string, readonly resolves?: unknown, readonly rejects?: string, readonly message?: string }} RuntimeCall
 */

/**
 * The expect.json of a fixture. hasByteMarkers says that its files name bytes that are not valid UTF-8 with markers such as {{ED A0 80}}. packages holds the packages that are written beside the copy of the fixture before the check: no package without conditions in its types is a dependency of the repository. build.notWritten lists the emitted files a failed build must not write. check.crashes says that the check crashes, and the build too when there is one, and is a text that the output of both contains, such as the message of a Go panic of the plugin.
 * @typedef {{ readonly hasByteMarkers?: boolean, readonly packages?: Readonly<Record<string, Readonly<Record<string, string>>>>, readonly check: { readonly exit: number, readonly diagnostics: readonly ExpectedDiagnostic[], readonly crashes?: string }, readonly build?: { readonly exit: number, readonly notWritten?: readonly string[] }, readonly runtime?: readonly RuntimeCall[] }} Expectation
 */

/**
 * A diagnostic printed by ttsc: its code (CPnnn or TSnnnn), severity, file, line and text with its detail lines.
 * @typedef {{ readonly code: string, readonly severity: "error" | "warning", readonly file: string, readonly line: number, readonly text: string }} PrintedDiagnostic
 */

// The four forms ttsc prints a diagnostic in: "src/a.ts:4:10 - error TS100: [CP100] ...", "  - error TS900: [CP900] ...", "src/a.ts(4,10): error TS100: ..." and, for one without a file, "error TS18003: ...". A warning has the word warning in place of error.
const headerPatterns = [
  /^(?<file>\S+?):(?<line>\d+):\d+ - (?<severity>error|warning) TS(?<code>\d+): (?<text>.*)$/u,
  /^\s+- (?<severity>error|warning) TS(?<code>\d+): (?<text>.*)$/u,
  /^(?<file>\S+?)\((?<line>\d+),\d+\): (?<severity>error|warning) TS(?<code>\d+): (?<text>.*)$/u,
  /^(?<severity>error|warning) TS(?<code>\d+): (?<text>.*)$/u,
];
// The first line of the message with which a Go program such as the plugin ends in a crash.
const crashPattern = /^(?:panic|fatal error): /mu;

/**
 * Runs ttsc in a fixture directory.
 * @param {readonly string[]} commandArguments - The ttsc command and its options.
 * @param {string} directory - The fixture directory.
 * @returns {Promise<{ status: number, output: string }>} The exit status and the output without terminal colors.
 */
const runTtsc = async (commandArguments, directory) => {
  const result = await runCaptured(process.execPath, [TTSC_PATH, ...commandArguments], {
    directory,
    environment: process.env,
  });
  // oxlint-disable-next-line eslint/no-control-regex -- the escape character starts the terminal color codes this removes
  return { output: result.output.replaceAll(/\u{1B}\[[\d;]*m/gu, ""), status: result.status };
};

/**
 * Parses the header line of a diagnostic.
 * @param {string} line - A line of ttsc output.
 * @returns {PrintedDiagnostic[]} The diagnostic, or nothing when the line is not a header.
 */
const parseHeader = (line) => {
  const groups =
    headerPatterns
      .map((pattern) => pattern.exec(line)?.groups ?? {})
      .find((found) => "code" in found) ?? {};
  if (!("code" in groups)) {
    return [];
  }
  const { text } = groups;
  const code = /^\[(?<code>CP\d{3})\]/u.exec(text)?.groups?.code ?? `TS${groups.code}`;
  return [
    {
      code,
      file: "file" in groups ? groups.file : "",
      line: "line" in groups ? Number(groups.line) : NO_LINE,
      severity: groups.severity === "warning" ? "warning" : "error",
      text,
    },
  ];
};

/**
 * Splits ttsc output into the lines of each diagnostic: its header and the detail lines indented below it.
 * @param {string} output - The output.
 * @returns {string[][]} The lines of each diagnostic.
 */
const diagnosticBlocks = (output) => {
  /**
   * The lines of each diagnostic so far.
   * @type {string[][]}
   */
  const blocks = [];
  /**
   * The lines of the diagnostic being read.
   * @type {string[]}
   */
  let current = [];
  for (const line of output.split("\n")) {
    if (parseHeader(line).length > EMPTY_LENGTH) {
      current = [line];
      blocks.push(current);
    } else if (
      current.length > EMPTY_LENGTH &&
      /^ {2}\S/u.test(line) &&
      !/^ {2}- (?:error|warning)/u.test(line)
    ) {
      current.push(line);
    } else {
      current = [];
    }
  }
  return blocks;
};

/**
 * Parses every diagnostic of ttsc output.
 * @param {string} output - The output.
 * @returns {PrintedDiagnostic[]} The diagnostics.
 */
const parseDiagnostics = (output) => {
  return diagnosticBlocks(output).flatMap(([header = "", ...details]) => {
    return parseHeader(header).map((diagnostic) => {
      return {
        code: diagnostic.code,
        file: diagnostic.file,
        line: diagnostic.line,
        severity: diagnostic.severity,
        text: [diagnostic.text, ...details].join("\n"),
      };
    });
  });
};

/**
 * Whether ttsc output has the message of a crash of the plugin or of TypeScript.
 * @param {string} output - The output.
 * @returns {boolean} The answer.
 */
const hasCrash = (output) => crashPattern.test(output);

/**
 * Whether ttsc output has the crash that an expect.json names, or none when it names none.
 * @param {string} output - The output.
 * @param {string} [crashes] - The crash that the expect.json names, if it names one.
 * @returns {boolean} The answer.
 */
const hasExpectedCrash = (output, crashes = "") =>
  hasCrash(output) === (crashes !== "") && output.includes(crashes);

export { hasCrash, hasExpectedCrash, parseDiagnostics, runTtsc };
