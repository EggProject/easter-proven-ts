// Fixture-based integration tests: every directory under tests/fixtures with
// an expect.json is checked with `ttsc check`, optionally built with
// `ttsc build --emit`, and the emitted JavaScript is executed with node.
//
// expect.json:
//   check:   { exit, diagnostics: [{ code, file, line, contains?: [] }] }   exact multiset of (code, file, line)
//   build:   { exit }                                                        optional
//   runtime: [{ module, expression, returns? | throws? }]                    optional; `module` is the emitted module
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readdirSync, readFileSync, existsSync, rmSync } from "node:fs";
import { createRequire } from "node:module";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixturesDirectory = path.join(root, "tests", "fixtures");
const ttsc = path.join(root, "node_modules", "ttsc", "lib", "launcher", "ttsc.js");
const require = createRequire(import.meta.url);

export function runTtsc(commandArguments, workingDirectory) {
  const result = spawnSync(process.execPath, [ttsc, ...commandArguments], { cwd: workingDirectory, encoding: "utf8", env: process.env });
  return { status: result.status, output: (result.stdout + result.stderr).replace(/\x1b\[[0-9;]*m/g, "") };
}

// Parses "src/a.ts:4:10 - error TS100: [CP100] ..." and "  - error TS900: [CP900] ...".
export function parseDiagnostics(output) {
  const lines = output.split("\n");
  const diagnostics = [];
  for (let index = 0; index < lines.length; index++) {
    let match = /^(\S+?):(\d+):(\d+) - error TS(\d+): (.*)$/.exec(lines[index]);
    let file, line, code, text;
    if (match) {
      [, file, line, , code, text] = match;
    } else if ((match = /^\s+- error TS(\d+): (.*)$/.exec(lines[index]))) {
      [, code, text] = match;
    } else if ((match = /^(\S+?)\((\d+),(\d+)\): error TS(\d+): (.*)$/.exec(lines[index]))) {
      [, file, line, , code, text] = match;
    } else continue;
    const contractCode = /^\[(CP\d{3})\]/.exec(text);
    const body = [text];
    for (let next = index + 1; next < lines.length && /^ {2}\S/.test(lines[next]) && !/^ {2}- error/.test(lines[next]); next++) body.push(lines[next]);
    diagnostics.push({ code: contractCode ? contractCode[1] : `TS${code}`, file: file ?? "", line: line ? Number(line) : 0, text: body.join("\n") });
  }
  return diagnostics;
}

function key(diagnostic) {
  return `${diagnostic.code} ${diagnostic.file}:${diagnostic.line}`;
}

function assertDiagnostics(actual, expected, output) {
  const actualKeys = actual.map(key).sort();
  const expectedKeys = expected.map((diagnostic) => key({ file: "", line: 0, ...diagnostic })).sort();
  assert.deepEqual(actualKeys, expectedKeys, `diagnostics differ.\n--- output ---\n${output}`);
  for (const diagnostic of expected) {
    const match = actual.find((candidate) => key(candidate) === key({ file: "", line: 0, ...diagnostic }));
    for (const text of diagnostic.contains ?? []) assert.ok(match.text.includes(text), `${key(diagnostic)} should contain ${JSON.stringify(text)}:\n${match.text}`);
  }
}

const fixtures = readdirSync(fixturesDirectory).filter((name) => existsSync(path.join(fixturesDirectory, name, "expect.json"))).sort();

for (const name of fixtures) {
  const directory = path.join(fixturesDirectory, name);
  const expectation = JSON.parse(readFileSync(path.join(directory, "expect.json"), "utf8"));
  test(`fixture ${name}`, () => {
    const check = runTtsc(["check", "--cwd", directory], directory);
    assertDiagnostics(parseDiagnostics(check.output), expectation.check.diagnostics, check.output);
    assert.equal(check.status, expectation.check.exit, `ttsc check exit code\n${check.output}`);
    if (!expectation.build) return;
    const outputDirectory = mkdtempSync(path.join(os.tmpdir(), `ts-contracts-${name}-`));
    try {
      const build = runTtsc(["build", "--emit", "--cwd", directory, "--outDir", outputDirectory], directory);
      assert.equal(build.status, expectation.build.exit, `ttsc build exit code\n${build.output}`);
      for (const call of expectation.runtime ?? []) {
        const emitted = require(path.join(outputDirectory, call.module));
        const run = () => new Function("module", `return (${call.expression});`)(emitted);
        if ("throws" in call) {
          assert.throws(run, (error) => error.name === call.throws && (!call.message || error.message.includes(call.message)), `${call.expression} should throw ${call.throws}`);
        } else {
          assert.deepEqual(run(), call.returns, call.expression);
        }
      }
    } finally {
      rmSync(outputDirectory, { recursive: true, force: true });
    }
  });
}
