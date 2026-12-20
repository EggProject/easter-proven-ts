// Runs every test: Go unit tests (with the Go toolchain bundled with ttsc),
// the fixture integration tests and the example projects. A tool that is
// missing locally skips its tests with a notice; in CI (CI or GITHUB_ACTIONS
// set) a missing tool fails the run.
import { spawnSync } from "node:child_process";
import { existsSync } from "node:fs";
import path from "node:path";

import { bundledGo, pluginGoDir, root, writeGoWork } from "./go-env.mjs";
import { installZ3 } from "./install-z3.mjs";

const inCI = Boolean(process.env.CI || process.env.GITHUB_ACTIONS);
const only = process.argv.slice(2);
const wants = (step) => only.length === 0 || only.includes(step);
let failed = false;

function run(label, cmd, args, opts = {}) {
  console.log(`\n=== ${label}\n$ ${[cmd, ...args].join(" ")}`);
  const r = spawnSync(cmd, args, { stdio: "inherit", ...opts });
  if (r.status !== 0) {
    console.error(`FAILED: ${label} (exit ${r.status})`);
    failed = true;
  }
  return r.status === 0;
}

let z3 = process.env.TS_CONTRACTS_Z3;
if (!z3) {
  try {
    z3 = await installZ3();
  } catch (e) {
    if (inCI) {
      console.error(`z3 is required in CI: ${e.message}`);
      process.exit(1);
    }
    console.warn(`NOTICE: z3 unavailable (${e.message}); solver tests skip locally and fail in CI.`);
  }
}
const env = { ...process.env, ...(z3 ? { TS_CONTRACTS_Z3: z3 } : {}) };

if (wants("go")) {
  writeGoWork();
  const go = bundledGo();
  run("go vet", go, ["vet", "./..."], { cwd: pluginGoDir, env });
  run("go test", go, ["test", "-count=1", "-v", "./..."], { cwd: pluginGoDir, env });
}

if (wants("fixtures")) {
  if (!z3 && !inCI) {
    console.warn("NOTICE: skipping fixture tests locally because z3 is unavailable.");
  } else {
    run("fixture tests", process.execPath, ["--test", "--test-reporter=spec", path.join(root, "tests", "fixtures.test.mjs")], { env });
  }
}

if (wants("examples") && existsSync(path.join(root, "tests", "examples.test.mjs"))) {
  if (!z3 && !inCI) {
    console.warn("NOTICE: skipping example projects locally because z3 is unavailable.");
  } else {
    run("example projects", process.execPath, ["--test", "--test-concurrency=1", "--test-reporter=spec", path.join(root, "tests", "examples.test.mjs")], { env });
  }
}

if (failed) {
  console.error("\nSome tests failed.");
  process.exit(1);
}
console.log("\nAll tests passed.");
