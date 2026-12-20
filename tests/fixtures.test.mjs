// Fixture-based integration tests: every directory under tests/fixtures with an expect.json is checked with `ttsc check`, optionally built with `ttsc build --emit`, and the emitted JavaScript is executed with node.
//
// The expect.json of a fixture has check (exit, diagnostics: code, file, line, contains), the exact multiset of (code, file, line); build (exit), optional; runtime (module, expression, and returns, throws and message, resolves, or rejects and message), optional, where module is the emitted module. resolves and rejects require a promise: an async function rejects instead of throwing.
import { mkdtemp, readFile, readdir, rm } from "node:fs/promises";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";
import vm from "node:vm";

/**
 * A diagnostic an expect.json requires.
 * @typedef {{ readonly code: string, readonly file?: string, readonly line?: number, readonly contains?: readonly string[] }} ExpectedDiagnostic
 */

/**
 * A call of the emitted JavaScript and what it must return or throw.
 * @typedef {{ readonly module: string, readonly expression: string, readonly returns?: unknown, readonly throws?: string, readonly resolves?: unknown, readonly rejects?: string, readonly message?: string }} RuntimeCall
 */

/**
 * The expect.json of a fixture.
 * @typedef {{ readonly check: { readonly exit: number, readonly diagnostics: readonly ExpectedDiagnostic[] }, readonly build?: { readonly exit: number }, readonly runtime?: readonly RuntimeCall[] }} Expectation
 */

/**
 * A diagnostic printed by ttsc: its code (CPnnn or TSnnnn), file, line and text with its detail lines.
 * @typedef {{ readonly code: string, readonly file: string, readonly line: number, readonly text: string }} PrintedDiagnostic
 */

const root = path.resolve(import.meta.dirname, "..");
const fixturesDirectory = path.join(root, "tests", "fixtures");
const ttsc = path.join(root, "node_modules", "ttsc", "lib", "launcher", "ttsc.js");
const NO_LINE = 0;
const EMPTY_LENGTH = 0;
const NOT_FOUND = -1;
const SINGLE_ELEMENT = 1;

/**
 * Orders text by UTF-16 code units, like the default sort of an array.
 * @param {string} first - A text.
 * @param {string} second - Another text.
 * @returns {number} Negative, zero or positive.
 */
const compareText = (first, second) => Number(first > second) - Number(first < second);

// The three forms ttsc prints a diagnostic in: "src/a.ts:4:10 - error TS100: [CP100] ...", "  - error TS900: [CP900] ..." and "src/a.ts(4,10): error TS100: ...".
const headerPatterns = [
  /^(?<file>\S+?):(?<line>\d+):\d+ - error TS(?<code>\d+): (?<text>.*)$/u,
  /^\s+- error TS(?<code>\d+): (?<text>.*)$/u,
  /^(?<file>\S+?)\((?<line>\d+),\d+\): error TS(?<code>\d+): (?<text>.*)$/u,
];

/**
 * Runs ttsc in a fixture directory.
 * @param {readonly string[]} commandArguments - The ttsc command and its options.
 * @param {string} directory - The fixture directory.
 * @returns {Promise<{ status: number, output: string }>} The exit status and the output without terminal colors.
 */
const runTtsc = async (commandArguments, directory) => {
  const result = await runCaptured(process.execPath, [ttsc, ...commandArguments], { directory, environment: process.env });
  // oxlint-disable-next-line eslint/no-control-regex -- the escape character starts the terminal color codes this removes
  return { output: result.output.replaceAll(/\u{1B}\[[\d;]*m/gu, ""), status: result.status };
};

/**
 * Parses the header line of a diagnostic.
 * @param {string} line - A line of ttsc output.
 * @returns {PrintedDiagnostic[]} The diagnostic, or nothing when the line is not a header.
 */
const parseHeader = (line) => {
  const groups = headerPatterns.map((pattern) => pattern.exec(line)?.groups ?? {}).find((found) => "code" in found) ?? {};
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
    } else if (current.length > EMPTY_LENGTH && /^ {2}\S/u.test(line) && !/^ {2}- error/u.test(line)) {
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
        text: [diagnostic.text, ...details].join("\n"),
      };
    });
  });
};

/**
 * The key a diagnostic is matched by: its code, file and line.
 * @param {{ readonly code: string, readonly file?: string, readonly line?: number }} diagnostic - The diagnostic.
 * @returns {string} The key.
 */
const keyOf = (diagnostic) => `${diagnostic.code} ${diagnostic.file ?? ""}:${diagnostic.line ?? NO_LINE}`;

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
    const index = unmatched.findIndex((candidate) => keyOf(candidate) === keyOf(diagnostic) && texts.every((text) => candidate.text.includes(text)));
    assert.ok(index !== NOT_FOUND, `${keyOf(diagnostic)} should contain ${JSON.stringify(texts)}, printed:\n${candidates.map((candidate) => candidate.text).join("\n")}`);
    unmatched.splice(index, SINGLE_ELEMENT);
  }
};

/**
 * Checks the promise a call returns: it resolves to the expected value, or it rejects with the expected error.
 * @param {RuntimeCall} call - The call.
 * @param {unknown} result - What the call returned.
 */
const checkSettled = async (call, result) => {
  assert.ok(result instanceof Promise, `${call.expression} should return a promise`);
  if ("rejects" in call) {
    await assert.rejects(
      result,
      (error) => error instanceof Error && error.name === call.rejects && error.message.includes(call.message ?? ""),
      `${call.expression} should reject with ${call.rejects ?? ""}`,
    );
    return;
  }
  assert.deepEqual(await result, call.resolves, call.expression);
};

/**
 * Runs a call of the emitted JavaScript and checks what it returns, throws, resolves to or rejects with.
 * @param {RuntimeCall} call - The call.
 * @param {string} outputDirectory - Where the JavaScript was emitted.
 */
const checkRuntimeCall = async (call, outputDirectory) => {
  const emitted = /** @type {{ default: unknown }} */ (await import(pathToFileURL(path.join(outputDirectory, call.module)).href));
  /**
   * Evaluates the expression of the call with the emitted module as module.
   * @returns {unknown} Its value.
   */
  const evaluate = () => {
    const value = /** @type {unknown} */ (vm.runInNewContext(call.expression, { module: emitted.default }));
    return value;
  };
  if ("throws" in call) {
    assert.throws(
      evaluate,
      (error) => error instanceof Error && error.name === call.throws && error.message.includes(call.message ?? ""),
      `${call.expression} should throw ${call.throws ?? ""}`,
    );
    return;
  }
  if ("resolves" in call || "rejects" in call) {
    await checkSettled(call, evaluate());
    return;
  }
  assert.deepEqual(evaluate(), call.returns, call.expression);
};

/**
 * Builds a fixture into a directory and runs its calls, in the order expect.json lists them: a call can depend on the state an earlier call left in the module.
 * @param {Expectation} expectation - The expect.json of the fixture.
 * @param {string} directory - The fixture directory.
 * @param {string} outputDirectory - Where the JavaScript is emitted.
 */
const buildAndRun = async (expectation, directory, outputDirectory) => {
  const build = await runTtsc(["build", "--emit", "--cwd", directory, "--outDir", outputDirectory], directory);
  assert.equal(build.status, expectation.build?.exit, `ttsc build exit code\n${build.output}`);
  const calls = expectation.runtime ?? [];
  for (const call of calls) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- the calls of a fixture run in the order expect.json lists them
    await checkRuntimeCall(call, outputDirectory);
  }
};

/**
 * Builds a fixture with the runtime checks and runs its calls.
 * @param {Expectation} expectation - The expect.json of the fixture.
 * @param {string} name - The fixture.
 * @param {string} directory - Its directory.
 */
const checkBuild = async (expectation, name, directory) => {
  const outputDirectory = await mkdtemp(path.join(os.tmpdir(), `easter-proven-ts-${name}-`));
  try {
    await buildAndRun(expectation, directory, outputDirectory);
  } finally {
    await rm(outputDirectory, { force: true, recursive: true });
  }
};

const entries = await readdir(fixturesDirectory, { withFileTypes: true });
const fixtures = entries
  .filter((entry) => entry.isDirectory())
  .map((entry) => entry.name)
  .toSorted(compareText);

/**
 * Checks one fixture: its diagnostics and, when expect.json asks for it, its build and runtime calls.
 * @param {string} name - The fixture.
 * @returns {Promise<void>} When the test is registered and done.
 */
const testFixture = async (name) => {
  const directory = path.join(fixturesDirectory, name);
  const expectation = /** @type {Expectation} */ (JSON.parse(await readFile(path.join(directory, "expect.json"), "utf8")));
  await test(`fixture ${name}`, async () => {
    const check = await runTtsc(["check", "--cwd", directory], directory);
    assertDiagnostics(parseDiagnostics(check.output), expectation.check.diagnostics, check.output);
    assert.equal(check.status, expectation.check.exit, `ttsc check exit code\n${check.output}`);
    if ("build" in expectation) {
      await checkBuild(expectation, name, directory);
    }
  });
};

/**
 * Tests the fixtures one after the other, in alphabetical order.
 * @param {readonly string[]} names - The fixtures still to test.
 * @returns {Promise<void>} When every fixture is tested.
 */
const testInOrder = async (names) => {
  if (names.length === EMPTY_LENGTH) {
    return;
  }
  const [name, ...rest] = names;
  await testFixture(name);
  await testInOrder(rest);
};

await testInOrder(fixtures);
