// Tests what the fixtures ask of the output of ttsc and no fixture shows: a crash, which no expect.json names now.
import { hasCrash, hasExpectedCrash, parseDiagnostics } from "#scripts/ttsc-diagnostics.mjs";
import { NO_LINE } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import { test } from "node:test";

const NO_INPUTS = "No inputs were found in config file 'tsconfig.json'.";
const REPORT = `error TS18003: ${NO_INPUTS}\n\nFound 1 error.\n\n`;

await test("a crash after the right error is seen", () => {
  const panic =
    "panic: runtime error: invalid memory address or nil pointer dereference\n[signal SIGSEGV: segmentation violation code=0x1 addr=0x0]\n";
  const overflow =
    "runtime: goroutine stack exceeds 1000000000-byte limit\nfatal error: stack overflow\n";
  assert.ok(hasCrash(REPORT + panic));
  assert.ok(hasCrash(REPORT + overflow));
  assert.ok(!hasCrash(REPORT));
  assert.ok(!hasCrash("src/main.ts:1:1 - error TS100: [CP100] panic: is a word of the program\n"));
});

await test("a crash is expected only when expect.json names it", () => {
  const output = `${REPORT}panic: nil program\n`;
  assert.ok(hasExpectedCrash(REPORT));
  assert.ok(!hasExpectedCrash(output));
  assert.ok(hasExpectedCrash(output, "nil program"));
  assert.ok(!hasExpectedCrash(output, "stack overflow"));
  assert.ok(!hasExpectedCrash(REPORT, "No inputs were found"));
});

await test("an error without a file is a diagnostic", () => {
  assert.deepEqual(parseDiagnostics(REPORT), [
    { code: "TS18003", file: "", line: NO_LINE, severity: "error", text: NO_INPUTS },
  ]);
});
