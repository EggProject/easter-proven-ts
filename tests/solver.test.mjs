// The plugin runs only the z3 of its own platform package, checked against the SHA-256 compiled into the plugin. A fake z3 that answers unsat to every query, which would prove every contract, is never run from PATH, from the EASTER_PROVEN_TS_Z3 environment variable earlier versions read, or from the temporary directory, and the same fake put in place of the files of the platform package stops the build with CP900.
import {
  EXECUTABLE_MODE,
  FIXTURES_PATH,
  NODE_MODULES_PATH,
  PACKAGES_PATH,
  PLUGIN_CACHE_PATH,
  PROJECT_NAME,
  TTSC_PATH,
} from "#scripts/settings.mjs";
import { chmod, cp, mkdir, mkdtemp, rm, stat, symlink, writeFile } from "node:fs/promises";
import { currentPlatform, pinnedSolvers } from "#scripts/build-solver-packages.mjs";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

const fixture = path.join(FIXTURES_PATH, "steel-thread-buggy");
const DIAGNOSTICS_EXIT = 2;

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
  const result = await runCaptured(process.execPath, [TTSC_PATH, "check"], {
    directory,
    environment: { ...environment, TTSC_CACHE_DIR: PLUGIN_CACHE_PATH },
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
  const scope = path.join(directory, "node_modules", `@${PROJECT_NAME}`);
  const solverPackage = path.join(scope, `z3-${currentPlatform()}`);
  const { z3 } = await pinnedSolvers();
  const { files } = z3.platforms[currentPlatform()];
  await cp(path.join(PACKAGES_PATH, "plugin"), path.join(scope, "plugin"), { recursive: true });
  await cp(
    path.join(PACKAGES_PATH, `z3-${currentPlatform()}`, "package.json"),
    path.join(solverPackage, "package.json"),
  );
  await Promise.all([
    symlink(path.join(PACKAGES_PATH, "types"), path.join(scope, "types")),
    // The TypeScript compiler of the project, which ttsc runs.
    symlink(
      path.join(NODE_MODULES_PATH, "typescript"),
      path.join(directory, "node_modules", "typescript"),
    ),
    ...files.map(async (file) => writeFakeSolver(path.join(solverPackage, file.path), marker)),
    cp(fixture, path.join(directory, "project"), { recursive: true }),
  ]);
  return path.join(directory, "project");
};

await test("a z3 on PATH or in EASTER_PROVEN_TS_Z3 is never run", async () => {
  await inTemporaryDirectory(`${PROJECT_NAME}-fake-solver-`, async (directory) => {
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
  await inTemporaryDirectory(`${PROJECT_NAME}-swapped-solver-`, async (directory) => {
    const marker = path.join(directory, "ran");
    const temporary = path.join(directory, "temporary");
    // Everybody can write into the temporary directory of the system, so no solver may be taken from there either.
    await writeFakeSolver(path.join(temporary, `${PROJECT_NAME}-z3-unavailable`), marker);
    const environment = { ...process.env, TMPDIR: temporary };
    const result = await check(await projectWithSwappedSolver(directory, marker), environment);
    assert.equal(result.status, DIAGNOSTICS_EXIT, result.output);
    assert.match(result.output, /\[CP900\] .*is not the file the plugin was built with: SHA-256/u);
    assert.doesNotMatch(result.output, /\[CP100\]/u);
    assert.equal(await exists(marker), false, "the fake z3 ran");
  });
});

await test("a z3 swapped into the platform package stops the build of a project that asks it nothing", async () => {
  await inTemporaryDirectory(`${PROJECT_NAME}-unasked-solver-`, async (directory) => {
    const marker = path.join(directory, "ran");
    const project = await projectWithSwappedSolver(directory, marker);
    await rm(path.join(project, "src"), { recursive: true });
    await mkdir(path.join(project, "src"));
    await writeFile(path.join(project, "src", "index.ts"), "export const empty = 1;\n");
    const result = await check(project, process.env);
    assert.equal(result.status, DIAGNOSTICS_EXIT, result.output);
    assert.match(result.output, /\[CP900\] .*is not the file the plugin was built with: SHA-256/u);
    assert.equal(await exists(marker), false, "the fake z3 ran");
  });
});
