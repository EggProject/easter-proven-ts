// Fixture-based integration tests: every directory under tests/fixtures with
// an expect.json is checked with `ttsc check`, optionally built with
// `ttsc build --emit`, and the emitted JavaScript is executed with node.
//
// expect.json:
//   check:   { exit, diagnostics: [{ code, file, line, contains?: [] }] }   exact multiset of (code, file, line)
//   build:   { exit }                                                        optional
//   runtime: [{ module, expr, returns? | throws? }]                          optional; `m` is the module
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, readdirSync, readFileSync, existsSync, rmSync } from "node:fs";
import { createRequire } from "node:module";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const fixturesDir = path.join(root, "tests", "fixtures");
const ttsc = path.join(root, "node_modules", "ttsc", "lib", "launcher", "ttsc.js");
const require = createRequire(import.meta.url);

export function runTtsc(args, cwd) {
  const r = spawnSync(process.execPath, [ttsc, ...args], { cwd, encoding: "utf8", env: process.env });
  return { status: r.status, output: (r.stdout + r.stderr).replace(/\x1b\[[0-9;]*m/g, "") };
}

// Parses "src/a.ts:4:10 - error TS100: [CP100] ..." and "  - error TS900: [CP900] ...".
export function parseDiagnostics(output) {
  const lines = output.split("\n");
  const diags = [];
  for (let i = 0; i < lines.length; i++) {
    let m = /^(\S+?):(\d+):(\d+) - error TS(\d+): (.*)$/.exec(lines[i]);
    let file, line, code, text;
    if (m) {
      [, file, line, , code, text] = m;
    } else if ((m = /^\s+- error TS(\d+): (.*)$/.exec(lines[i]))) {
      [, code, text] = m;
    } else if ((m = /^(\S+?)\((\d+),(\d+)\): error TS(\d+): (.*)$/.exec(lines[i]))) {
      [, file, line, , code, text] = m;
    } else continue;
    const cp = /^\[(CP\d{3})\]/.exec(text);
    const body = [text];
    for (let j = i + 1; j < lines.length && /^ {2}\S/.test(lines[j]) && !/^ {2}- error/.test(lines[j]); j++) body.push(lines[j]);
    diags.push({ code: cp ? cp[1] : `TS${code}`, file: file ?? "", line: line ? Number(line) : 0, text: body.join("\n") });
  }
  return diags;
}

function key(d) {
  return `${d.code} ${d.file}:${d.line}`;
}

function assertDiagnostics(actual, expected, output) {
  const a = actual.map(key).sort();
  const e = expected.map((d) => key({ file: "", line: 0, ...d })).sort();
  assert.deepEqual(a, e, `diagnostics differ.\n--- output ---\n${output}`);
  for (const d of expected) {
    const match = actual.find((x) => key(x) === key({ file: "", line: 0, ...d }));
    for (const s of d.contains ?? []) assert.ok(match.text.includes(s), `${key(d)} should contain ${JSON.stringify(s)}:\n${match.text}`);
  }
}

const fixtures = readdirSync(fixturesDir).filter((d) => existsSync(path.join(fixturesDir, d, "expect.json"))).sort();

for (const name of fixtures) {
  const dir = path.join(fixturesDir, name);
  const expect = JSON.parse(readFileSync(path.join(dir, "expect.json"), "utf8"));
  test(`fixture ${name}`, () => {
    const check = runTtsc(["check", "--cwd", dir], dir);
    assertDiagnostics(parseDiagnostics(check.output), expect.check.diagnostics, check.output);
    assert.equal(check.status, expect.check.exit, `ttsc check exit code\n${check.output}`);
    if (!expect.build) return;
    const out = mkdtempSync(path.join(os.tmpdir(), `ts-contracts-${name}-`));
    try {
      const build = runTtsc(["build", "--emit", "--cwd", dir, "--outDir", out], dir);
      assert.equal(build.status, expect.build.exit, `ttsc build exit code\n${build.output}`);
      for (const r of expect.runtime ?? []) {
        const m = require(path.join(out, r.module));
        const run = () => new Function("m", `return (${r.expr});`)(m);
        if ("throws" in r) {
          assert.throws(run, (e) => e.name === r.throws && (!r.message || e.message.includes(r.message)), `${r.expr} should throw ${r.throws}`);
        } else {
          assert.deepEqual(run(), r.returns, r.expr);
        }
      }
    } finally {
      rmSync(out, { recursive: true, force: true });
    }
  });
}
