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
const examplesDirectory = path.join(root, "examples");
const environment = {
  ...process.env,
  // All examples share the plugin build cache of the repository.
  TTSC_CACHE_DIR: process.env.TTSC_CACHE_DIR ?? path.join(root, "node_modules", ".cache", "ttsc"),
  NEXT_TELEMETRY_DISABLED: "1",
};

function execute(command, workingDirectory) {
  const [binary, ...commandArguments] = command;
  const local = path.join(workingDirectory, "node_modules", ".bin", binary);
  const file = binary === "node" ? process.execPath : existsSync(local) ? local : binary;
  const result = spawnSync(file, commandArguments, { cwd: workingDirectory, env: environment, encoding: "utf8", maxBuffer: 64 * 1024 * 1024 });
  return { status: result.status, output: `${result.stdout ?? ""}${result.stderr ?? ""}`.replace(/\x1b\[[0-9;]*m/g, ""), error: result.error };
}

function expectStep(step, result, label) {
  assert.ok(!result.error, `${label}: ${result.error}`);
  assert.equal(result.status, step.exit, `${label}: exit code\n${result.output}`);
  for (const text of step.contains ?? []) assert.ok(result.output.includes(text), `${label}: output should contain ${JSON.stringify(text)}\n${result.output}`);
  for (const text of step.absent ?? []) assert.ok(!result.output.includes(text), `${label}: output should not contain ${JSON.stringify(text)}\n${result.output}`);
}

const SKIP = new Set(["node_modules", "dist", ".next"]);

for (const name of readdirSync(examplesDirectory).sort()) {
  const configurationPath = path.join(examplesDirectory, name, "example.json");
  if (!existsSync(configurationPath)) continue;
  const configuration = JSON.parse(readFileSync(configurationPath, "utf8"));
  const directory = path.join(examplesDirectory, name);

  test(`example ${name}`, () => {
    for (const subdirectory of configuration.install) {
      const workingDirectory = path.join(directory, subdirectory);
      if (process.env.CI || !existsSync(path.join(workingDirectory, "node_modules"))) {
        expectStep({ exit: 0 }, execute(["npm", "ci", "--no-audit", "--no-fund"], workingDirectory), `${name}: npm ci in ${subdirectory}`);
      }
    }
    for (const step of configuration.steps) {
      const workingDirectory = path.join(directory, step.directory ?? ".");
      console.log(`[${name}] $ ${step.command.join(" ")}`);
      const result = execute(step.command, workingDirectory);
      process.stdout.write(result.output.split("\n").slice(-12).map((line) => `  | ${line}`).join("\n") + "\n");
      expectStep(step, result, `${name}: ${step.command.join(" ")}`);
    }
    if (configuration.broken) {
      const broken = configuration.broken;
      const copy = mkdtempSync(path.join(os.tmpdir(), `ts-contracts-example-${name}-`));
      try {
        cpSync(directory, copy, {
          recursive: true,
          filter: (source) => {
            const parts = path.relative(directory, source).split(path.sep);
            return !parts.includes("node_modules") && !SKIP.has(parts[0]);
          },
        });
        for (const subdirectory of configuration.install) symlinkSync(path.join(directory, subdirectory, "node_modules"), path.join(copy, subdirectory, "node_modules"), "dir");
        const file = path.join(copy, broken.file);
        const text = readFileSync(file, "utf8");
        assert.ok(text.includes(broken.replace[0]), `${name}: broken variant pattern not found in ${broken.file}`);
        writeFileSync(file, text.replace(broken.replace[0], broken.replace[1]));
        console.log(`[${name}] broken variant: ${broken.file}: ${broken.replace[1]}\n[${name}] $ ${broken.command.join(" ")}`);
        const result = execute(broken.command, path.join(copy, broken.directory ?? "."));
        process.stdout.write(result.output.split("\n").filter((line) => /CP\d{3}|counterexample|error/.test(line)).slice(0, 6).map((line) => `  | ${line}`).join("\n") + "\n");
        expectStep(broken, result, `${name}: broken variant`);
      } finally {
        rmSync(copy, { recursive: true, force: true });
      }
    }
  });
}
