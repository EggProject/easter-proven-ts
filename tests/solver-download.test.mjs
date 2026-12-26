// Tests that the build of the solver platform packages (scripts/build-solver-packages.mjs) fails when a download gives no answer, or another file than the pinned one: a build that ends well without z3 would leave out the tests that need it. The program runs as a copy in a folder of its own, where an answer of the test takes the place of the download.
import {
  BINARIES_PATH,
  PROJECT_NAME,
  REPOSITORY_ROOT,
  SCRIPTS_PATH,
  SUCCESS,
} from "#scripts/settings.mjs";
import { cp, mkdtemp, rm } from "node:fs/promises";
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

const answers = [
  {
    answer: '{ throw new TypeError("fetch failed"); }',
    message: /fetch failed/u,
    name: "no answer",
  },
  { answer: 'new Response("", { status: 503 })', message: /HTTP 503/u, name: "an error" },
  { answer: 'new Response("other")', message: /sha256 mismatch/u, name: "another file" },
];

for (const { answer, message, name } of answers) {
  // oxlint-disable-next-line eslint/no-await-in-loop -- node:test runs them one after the other
  await test(`the build fails with ${name}`, async () => {
    await withCopy(async (directory) => {
      const { output, status } = await buildWith(directory, answer);
      assert.notEqual(status, SUCCESS);
      assert.match(output, message);
    });
  });
}

await test("a download that fails is tried again", async () => {
  await withCopy(async (directory) => {
    // The second answer is there, but it is another file, and that is no reason to ask again.
    const answer = `{
      globalThis.asked = (globalThis.asked ?? 0) + 1;
      console.log("asked", globalThis.asked);
      return globalThis.asked === 1 ? new Response("", { status: 503 }) : new Response("other");
    }`;
    const { output, status } = await buildWith(directory, answer);
    assert.notEqual(status, SUCCESS);
    assert.deepEqual(output.match(/^asked \d$/gmu), ["asked 1", "asked 2"]);
    assert.match(output, /sha256 mismatch/u);
  });
});
