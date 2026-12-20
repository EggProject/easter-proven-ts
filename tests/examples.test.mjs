// Builds every example project under examples/ and runs the steps in its
// example.json: commands with expected exit codes and output, and a broken
// variant (a bug injected into a temporary copy) that must fail with CP100.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { cpSync, existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const examplesDir = path.join(root, "examples");
const env = {
  ...process.env,
  // All examples share the plugin build cache of the repository.
  TTSC_CACHE_DIR: process.env.TTSC_CACHE_DIR ?? path.join(root, "node_modules", ".cache", "ttsc"),
  NEXT_TELEMETRY_DISABLED: "1",
  NG_CLI_ANALYTICS: "false",
};

function exec(cmd, cwd) {
  const [bin, ...args] = cmd;
  const local = path.join(cwd, "node_modules", ".bin", bin);
  const file = bin === "node" ? process.execPath : existsSync(local) ? local : bin;
  const r = spawnSync(file, args, { cwd, env, encoding: "utf8", maxBuffer: 64 * 1024 * 1024 });
  return { status: r.status, output: `${r.stdout ?? ""}${r.stderr ?? ""}`.replace(/\x1b\[[0-9;]*m/g, ""), error: r.error };
}

function expectStep(step, r, label) {
  assert.ok(!r.error, `${label}: ${r.error}`);
  assert.equal(r.status, step.exit, `${label}: exit code\n${r.output}`);
  for (const s of step.contains ?? []) assert.ok(r.output.includes(s), `${label}: output should contain ${JSON.stringify(s)}\n${r.output}`);
  for (const s of step.absent ?? []) assert.ok(!r.output.includes(s), `${label}: output should not contain ${JSON.stringify(s)}\n${r.output}`);
}

const SKIP = new Set(["node_modules", "dist", ".next", ".angular"]);

for (const name of readdirSync(examplesDir).sort()) {
  const configPath = path.join(examplesDir, name, "example.json");
  if (!existsSync(configPath)) continue;
  const config = JSON.parse(readFileSync(configPath, "utf8"));
  const dir = path.join(examplesDir, name);

  test(`example ${name}`, () => {
    for (const sub of config.install) {
      const cwd = path.join(dir, sub);
      if (process.env.CI || !existsSync(path.join(cwd, "node_modules"))) {
        expectStep({ exit: 0 }, exec(["npm", "ci", "--no-audit", "--no-fund"], cwd), `${name}: npm ci in ${sub}`);
      }
    }
    for (const step of config.steps) {
      const cwd = path.join(dir, step.cwd ?? ".");
      console.log(`[${name}] $ ${step.cmd.join(" ")}`);
      const r = exec(step.cmd, cwd);
      process.stdout.write(r.output.split("\n").slice(-12).map((l) => `  | ${l}`).join("\n") + "\n");
      expectStep(step, r, `${name}: ${step.cmd.join(" ")}`);
    }
    if (config.broken) {
      const b = config.broken;
      const copy = mkdtempSync(path.join(os.tmpdir(), `ts-contracts-example-${name}-`));
      try {
        cpSync(dir, copy, {
          recursive: true,
          filter: (src) => {
            const parts = path.relative(dir, src).split(path.sep);
            return !parts.includes("node_modules") && !SKIP.has(parts[0]);
          },
        });
        for (const sub of config.install) symlinkSync(path.join(dir, sub, "node_modules"), path.join(copy, sub, "node_modules"), "dir");
        const file = path.join(copy, b.file);
        const text = readFileSync(file, "utf8");
        assert.ok(text.includes(b.replace[0]), `${name}: broken variant pattern not found in ${b.file}`);
        writeFileSync(file, text.replace(b.replace[0], b.replace[1]));
        console.log(`[${name}] broken variant: ${b.file}: ${b.replace[1]}\n[${name}] $ ${b.cmd.join(" ")}`);
        const r = exec(b.cmd, path.join(copy, b.cwd ?? "."));
        process.stdout.write(r.output.split("\n").filter((l) => /CP\d{3}|counterexample|error/.test(l)).slice(0, 6).map((l) => `  | ${l}`).join("\n") + "\n");
        expectStep(b, r, `${name}: broken variant`);
      } finally {
        rmSync(copy, { recursive: true, force: true });
      }
    }
  });
}
