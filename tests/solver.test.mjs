// The plugin runs only the z3 of its own platform package, checked against the SHA-256 compiled into the plugin. A fake z3 that answers unsat to every query, which would prove every contract, is never run from PATH or from the EASTER_PROVEN_TS_Z3 environment variable earlier versions read, and the same fake put in place of the files of the platform package stops the build with CP900.
import { chmod, cp, mkdir, mkdtemp, rm, stat, symlink, writeFile } from "node:fs/promises";
import { currentPlatform, pinnedSolvers } from "#scripts/build-solver-packages.mjs";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

const root = path.resolve(import.meta.dirname, "..");
const ttsc = path.join(root, "node_modules", "ttsc", "lib", "launcher", "ttsc.js");
const fixture = path.join(root, "tests", "fixtures", "steel-thread-buggy");
const pluginCache = process.env.TTSC_CACHE_DIR ?? path.join(root, "node_modules", ".cache", "ttsc");
const DIAGNOSTICS_EXIT = 2;
const EXECUTABLE_MODE = 0o755;

/**
 * Runs a function with a new temporary directory and removes the directory afterwards.
 * @template Result The value the body returns.
 * @param {string} prefix - The start of the directory name.
 * @param {(directory: string) => Promise<Result>} body - What runs in the directory.
 * @returns {Promise<Result>} What the body returns.
 */
const inTemporaryDirectory = async (prefix, body) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), prefix));
  try {
    return await body(directory);
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

/**
 * Writes a fake z3 that records that it ran and answers unsat.
 * @param {string} location - Where the fake goes.
 * @param {string} marker - The file the fake creates when it runs.
 * @returns {Promise<void>} When it is written.
 */
const writeFakeSolver = async (location, marker) => {
  await mkdir(path.dirname(location), { recursive: true });
  await writeFile(location, `#!/bin/sh\n: > '${marker}'\necho unsat\n`);
  await chmod(location, EXECUTABLE_MODE);
};

/**
 * Whether a path exists.
 * @param {string} location - The path.
 * @returns {Promise<boolean>} True when it exists.
 */
const exists = async (location) => {
  try {
    await stat(location);
    return true;
  } catch {
    return false;
  }
};

/**
 * Runs ttsc check in a directory, with the plugin build cache of the repository, as the examples do.
 * @param {string} directory - The project directory.
 * @param {Readonly<Record<string, string | undefined>>} environment - The environment of ttsc.
 * @returns {Promise<{ status: number, output: string }>} The exit status and the output.
 */
const check = async (directory, environment) => {
  const result = await runCaptured(process.execPath, [ttsc, "check"], {
    directory,
    environment: { ...environment, TTSC_CACHE_DIR: pluginCache },
  });
  return result;
};

/**
 * Lays out a project with a copy of the plugin whose z3 platform package holds a fake z3 in place of every pinned file.
 * @param {string} directory - Where the project goes.
 * @param {string} marker - The file the fake creates when it runs.
 * @returns {Promise<string>} The project directory.
 */
const projectWithSwappedSolver = async (directory, marker) => {
  const scope = path.join(directory, "node_modules", "@easter-proven-ts");
  const solverPackage = path.join(scope, `z3-${currentPlatform()}`);
  const { z3 } = await pinnedSolvers();
  const { files } = z3.platforms[currentPlatform()];
  await cp(path.join(root, "packages", "plugin"), path.join(scope, "plugin"), { recursive: true });
  await cp(
    path.join(root, "packages", `z3-${currentPlatform()}`, "package.json"),
    path.join(solverPackage, "package.json"),
  );
  await Promise.all([
    symlink(path.join(root, "packages", "types"), path.join(scope, "types")),
    // The TypeScript compiler of the project, which ttsc runs.
    symlink(
      path.join(root, "node_modules", "typescript"),
      path.join(directory, "node_modules", "typescript"),
    ),
    ...files.map(async (file) => writeFakeSolver(path.join(solverPackage, file.path), marker)),
    cp(fixture, path.join(directory, "project"), { recursive: true }),
  ]);
  return path.join(directory, "project");
};

await test("a z3 on PATH or in EASTER_PROVEN_TS_Z3 is never run", async () => {
  await inTemporaryDirectory("easter-proven-ts-fake-solver-", async (directory) => {
    const marker = path.join(directory, "ran");
    const fake = path.join(directory, "bin", "z3");
    await writeFakeSolver(fake, marker);
    const result = await check(fixture, {
      ...process.env,
      EASTER_PROVEN_TS_Z3: fake,
      PATH: [path.dirname(fake), process.env.PATH ?? ""].join(path.delimiter),
    });
    assert.equal(result.status, DIAGNOSTICS_EXIT, result.output);
    assert.match(result.output, /\[CP100\] Contract violated: return value of applyDiscount/u);
    assert.equal(await exists(marker), false, "the fake z3 ran");
  });
});

await test("a z3 swapped into the platform package stops the build with CP900", async () => {
  await inTemporaryDirectory("easter-proven-ts-swapped-solver-", async (directory) => {
    const marker = path.join(directory, "ran");
    const result = await check(await projectWithSwappedSolver(directory, marker), process.env);
    assert.equal(result.status, DIAGNOSTICS_EXIT, result.output);
    assert.match(result.output, /\[CP900\] .*is not the file the plugin was built with: SHA-256/u);
    assert.doesNotMatch(result.output, /\[CP100\]/u);
    assert.equal(await exists(marker), false, "the fake z3 ran");
  });
});
