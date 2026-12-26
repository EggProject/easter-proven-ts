// Tests how the build of the solver platform packages (scripts/build-solver-packages.mjs) ends when the download fails: only a missing network has a status of its own, with which "npm test" leaves out what needs z3. The program runs as a copy in a folder of its own, where an answer of the test takes the place of the download.
import {
  BINARIES_PATH,
  NO_NETWORK,
  PROJECT_NAME,
  REPOSITORY_ROOT,
  SCRIPTS_PATH,
} from "#scripts/settings.mjs";
import { cp, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

/**
 * Copies the program that builds the packages, with the files that it reads.
 * @param {string} directory - The folder that takes the place of the repository.
 * @returns {Promise<void>} When they are copied.
 */
const copyBuild = async (directory) => {
  const scripts = ["build-solver-packages.mjs", "settings.mjs", "zip.mjs"];
  const files = [...scripts.map((file) => path.join(SCRIPTS_PATH, file)), BINARIES_PATH];
  await Promise.all(
    files.map(async (file) => {
      await cp(file, path.join(directory, path.relative(REPOSITORY_ROOT, file)));
    }),
  );
};

/**
 * Builds a package in a folder of its own, with an answer of the test in place of the download.
 * @param {string} directory - The folder.
 * @param {string} answer - What fetch does, as the body of an arrow function.
 * @returns {Promise<import("#scripts/child-process.mjs").CapturedRun>} The exit status and the output.
 */
const buildWith = async (directory, answer) => {
  const code = `globalThis.fetch = async () => ${answer}`;
  const program = path.join(directory, "scripts", "build-solver-packages.mjs");
  const replaced = `data:text/javascript,${encodeURIComponent(code)}`;
  return runCaptured(process.execPath, ["--import", replaced, program, "linux-x64"], { directory });
};

/**
 * Does something with a copy of the program that builds the packages.
 * @param {(directory: string) => Promise<void>} action - What is done, with the folder of the copy.
 * @returns {Promise<void>} When it is done and the folder is deleted.
 */
const withCopy = async (action) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-`));
  try {
    await copyBuild(directory);
    await action(directory);
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

await test("a build without a network ends with a status of its own, and one with a wrong file does not", async () => {
  await withCopy(async (directory) => {
    const offline = await buildWith(directory, '{ throw new TypeError("fetch failed"); }');
    assert.equal(offline.status, NO_NETWORK, offline.output);
    const wrong = await buildWith(directory, 'new Response("other")');
    assert.match(wrong.output, /sha256 mismatch/u);
    assert.notEqual(wrong.status, NO_NETWORK);
  });
});

await test("a wrong address is no missing network", async () => {
  await withCopy(async (directory) => {
    const pins = path.join(directory, path.relative(REPOSITORY_ROOT, BINARIES_PATH));
    const text = await readFile(pins, "utf8");
    await writeFile(pins, text.replaceAll('"https://', '"'));
    const { output, status } = await buildWith(directory, 'new Response("other")');
    assert.match(output, /Invalid URL/u);
    assert.notEqual(status, NO_NETWORK);
  });
});
