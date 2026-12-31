// Fixture-based integration test, started in the folder of a fixture by the task check:fixtures of its package.json: the fixture is checked with `ttsc check`, optionally built with `ttsc build --emit`, and the emitted JavaScript is executed with node.
//
// The expect.json of a fixture has check (exit, diagnostics: code, file, line, contains, and crashes, a text the output of a check that crashes contains), the exact multiset of (code, file, line); build (exit, and notWritten, the emitted files a failed build must not write), optional; runtime (module, expression, and returns, throws and message, resolves, or rejects and message), optional, where module is the emitted module; hasByteMarkers, optional, true when a marker such as {{ED A0 80}} in a file stands for bytes that are not valid UTF-8, which the test writes into a copy of the fixture; packages, optional, the files of installed packages by the name of the package, which the test writes beside a copy of the fixture. resolves and rejects require a promise: an async function rejects instead of throwing.
import {
  FIXTURES_PATH,
  NODE_MODULES_PATH,
  NOT_FOUND,
  NO_LINE,
  PROJECT_NAME,
} from "#scripts/settings.mjs";
import { cp, mkdir, mkdtemp, readFile, readdir, rm, symlink, writeFile } from "node:fs/promises";
import { hasCrash, parseDiagnostics, runTtsc } from "#scripts/ttsc-diagnostics.mjs";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { test } from "node:test";
import vm from "node:vm";

/**
 * @typedef {import("#scripts/ttsc-diagnostics.mjs").ExpectedDiagnostic} ExpectedDiagnostic
 * @typedef {import("#scripts/ttsc-diagnostics.mjs").RuntimeCall} RuntimeCall
 * @typedef {import("#scripts/ttsc-diagnostics.mjs").Expectation} Expectation
 * @typedef {import("#scripts/ttsc-diagnostics.mjs").PrintedDiagnostic} PrintedDiagnostic
 */

const SINGLE_ELEMENT = 1;
// Bytes as two hexadecimal digits each, for example {{E9}} or {{ED A0 80}}. No file of the repository holds bytes that are not valid UTF-8: an editor can replace them, and the CodeQL extractor, a required check, crashed on a file with such bytes.
const BYTE_MARKER = /\{\{(?<bytes>[\dA-F]{2}(?: [\dA-F]{2})*)\}\}/gu;

/**
 * Orders text by UTF-16 code units, like the default sort of an array.
 * @param {string} first - A text.
 * @param {string} second - Another text.
 * @returns {number} Negative, zero or positive.
 */
const compareText = (first, second) => Number(first > second) - Number(first < second);

/**
 * The key a diagnostic is matched by: its code, file and line.
 * @param {{ readonly code: string, readonly file?: string, readonly line?: number }} diagnostic - The diagnostic.
 * @returns {string} The key.
 */
const keyOf = (diagnostic) =>
  `${diagnostic.code} ${diagnostic.file ?? ""}:${diagnostic.line ?? NO_LINE}`;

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

/**
 * Checks that a command crashed only when expect.json says so. The diagnostics and the exit code do not show it: the plugin can print the right error and crash after it.
 * @param {Expectation} expectation - The expect.json of the fixture.
 * @param {string} output - What the command printed.
 */
const assertCrash = (expectation, output) => {
  const { crashes } = expectation.check;
  assert.equal(
    hasCrash(output),
    crashes !== undefined,
    `ttsc should ${crashes === undefined ? "not " : ""}crash\n${output}`,
  );
  assert.ok(output.includes(crashes ?? ""), `ttsc should crash with ${crashes ?? ""}\n${output}`);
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
      (error) => {
        return (
          Error.isError(error) &&
          error.name === call.rejects &&
          error.message.includes(call.message ?? "")
        );
      },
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
  const emitted = /** @type {{ default: unknown }} */ (
    await import(pathToFileURL(path.join(outputDirectory, call.module)).href)
  );
  /**
   * Evaluates the expression of the call with the emitted module as module.
   * @returns {unknown} Its value.
   */
  const evaluate = () => {
    const value = /** @type {unknown} */ (
      vm.runInNewContext(call.expression, { module: emitted.default })
    );
    return value;
  };
  if ("throws" in call) {
    assert.throws(
      evaluate,
      (error) => {
        return (
          Error.isError(error) &&
          error.name === call.throws &&
          error.message.includes(call.message ?? "")
        );
      },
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
  const build = await runTtsc(
    ["build", "--emit", "--cwd", directory, "--outDir", outputDirectory],
    directory,
  );
  // Only the build writes the runtime checks, and writing them reports nothing.
  assertDiagnostics(parseDiagnostics(build.output), expectation.check.diagnostics, build.output);
  assert.equal(build.status, expectation.build?.exit, `ttsc build exit code\n${build.output}`);
  assertCrash(expectation, build.output);
  if (expectation.build?.notWritten) {
    const written = new Set(await readdir(outputDirectory, { recursive: true }));
    assert.deepEqual(
      expectation.build.notWritten.filter((file) => written.has(file)),
      [],
      "ttsc build should not write these files",
    );
  }
  // The emitted JavaScript finds the packages it imports the way the fixture does.
  await symlink(NODE_MODULES_PATH, path.join(outputDirectory, "node_modules"));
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
  // The packages of expect.json stand beside the copy of the fixture, where the JavaScript finds them too.
  const place = "packages" in expectation ? path.dirname(directory) : os.tmpdir();
  const outputDirectory = await mkdtemp(path.join(place, `${PROJECT_NAME}-${name}-`));
  try {
    await buildAndRun(expectation, directory, outputDirectory);
  } finally {
    await rm(outputDirectory, { force: true, recursive: true });
  }
};

/**
 * Writes the bytes the markers of a file name in place of the markers. Latin-1 has one character for each byte, so every other byte stays as it is.
 * @param {string} file - The file.
 */
const writeMarkedBytes = async (file) => {
  const text = await readFile(file, "latin1");
  const written = text.replaceAll(BYTE_MARKER, (_marker, /** @type {string} */ bytes) =>
    String.fromCodePoint(...Uint8Array.fromHex(bytes.replaceAll(" ", ""))),
  );
  await writeFile(file, written, "latin1");
};

/**
 * Copies a fixture and writes the bytes its markers name into the copy.
 * @param {string} directory - The fixture directory.
 * @param {string} copy - The directory of the copy.
 */
const writeCopyWithBytes = async (directory, copy) => {
  await cp(directory, copy, { recursive: true });
  const copied = await readdir(copy, { recursive: true, withFileTypes: true });
  await Promise.all(
    copied
      .filter((entry) => entry.isFile())
      .map(async (entry) => writeMarkedBytes(path.join(entry.parentPath, entry.name))),
  );
  await symlink(NODE_MODULES_PATH, path.join(copy, "node_modules"), "dir");
};

/**
 * Checks a fixture in a directory: its diagnostics and, when expect.json asks for it, its build and runtime calls.
 * @param {Expectation} expectation - The expect.json of the fixture.
 * @param {string} name - The fixture.
 * @param {string} directory - The fixture directory or its copy.
 * @returns {Promise<void>} When every check passed.
 */
const checkDirectory = async (expectation, name, directory) => {
  const check = await runTtsc(["check", "--cwd", directory], directory);
  assertDiagnostics(parseDiagnostics(check.output), expectation.check.diagnostics, check.output);
  assert.equal(check.status, expectation.check.exit, `ttsc check exit code\n${check.output}`);
  assertCrash(expectation, check.output);
  if ("build" in expectation) {
    await checkBuild(expectation, name, directory);
  }
};

/**
 * Writes the packages that expect.json holds into the folder above the copy of a fixture. TypeScript and Node.js look there after the node_modules of the copy, which are those of the repository. Their types name the conditions of the library, so it stands beside them.
 * @param {Readonly<Record<string, Readonly<Record<string, string>>>>} packages - The files of each package and their texts.
 * @param {string} parent - The folder above the copy.
 */
const writePackages = async (packages, parent) => {
  const installed = path.join(parent, "node_modules");
  await mkdir(installed, { recursive: true });
  const scope = `@${PROJECT_NAME}`;
  await symlink(path.join(NODE_MODULES_PATH, scope), path.join(installed, scope), "dir");
  await Promise.all(
    Object.entries(packages).map(async ([packageName, files]) => {
      const directory = path.join(installed, packageName);
      await Promise.all(
        Object.entries(files).map(async ([file, text]) => {
          await mkdir(path.dirname(path.join(directory, file)), { recursive: true });
          await writeFile(path.join(directory, file), text);
        }),
      );
    }),
  );
};

/**
 * Checks a copy of a fixture, with the bytes its markers name and the packages its expect.json holds.
 * @param {Expectation} expectation - The expect.json of the fixture.
 * @param {string} name - The fixture.
 * @param {string} directory - The fixture directory.
 * @returns {Promise<void>} When every check passed.
 */
const checkCopy = async (expectation, name, directory) => {
  const packages = expectation.packages ?? {};
  const parent = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-${name}-copy-`));
  const copy = path.join(parent, name);
  try {
    await writePackages(packages, parent);
    await writeCopyWithBytes(directory, copy);
    await checkDirectory(expectation, name, copy);
  } finally {
    await rm(parent, { force: true, recursive: true });
  }
};

/**
 * Checks one fixture, in a copy when its files have markers for bytes or its expect.json holds packages.
 * @param {string} name - The fixture.
 * @returns {Promise<void>} When every check passed.
 */
const checkFixture = async (name) => {
  const directory = path.join(FIXTURES_PATH, name);
  const expectation = /** @type {Expectation} */ (
    JSON.parse(await readFile(path.join(directory, "expect.json"), "utf8"))
  );
  const isCopied = (expectation.hasByteMarkers ?? false) || "packages" in expectation;
  const check = isCopied ? checkCopy : checkDirectory;
  await check(expectation, name, directory);
};

const name = path.basename(process.cwd());

await test(`fixture ${name}`, async () => {
  await checkFixture(name);
});
