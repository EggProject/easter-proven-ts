// Tests which files outside of a commit a traced task may not read (scripts/surroundings.mjs). The program runs as a copy in a folder of its own, so that the folders above its repository belong to the test.
import { SCRIPTS_PATH, SUCCESS } from "#scripts/settings.mjs";
import { cp, mkdir, realpath, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";
import { withDirectory } from "./setup-fakes.mjs";

const ASK = `import { foreignFiles } from "./scripts/surroundings.mjs";
const found = new Set(JSON.parse(process.argv[1]));
console.log(JSON.stringify(await foreignFiles(found, (file) => file === "known.txt")));`;

const FOREIGN = ["../.editorconfig", "../node_modules/one/index.js", "ignored.log"];
const FILES = [...FOREIGN, "known.txt", "../beside/other.txt"];
const FOLDERS = ["..", "../beside", "../node_modules", "."];

/**
 * Makes the repository with a copy of the scripts, and the files in it and above it.
 * @param {string} directory - The repository.
 * @returns {Promise<void>} When they are made.
 */
const makeFiles = async (directory) => {
  await cp(SCRIPTS_PATH, path.join(directory, "scripts"), {
    filter: (file) => !file.includes("node_modules"),
    recursive: true,
  });
  await Promise.all(
    FILES.map(async (file) => {
      const location = path.join(directory, file);
      await mkdir(path.dirname(location), { recursive: true });
      await writeFile(location, "");
    }),
  );
};

await test("a file that Git ignores and one above the repository are foreign, and no folder is", async () => {
  await withDirectory(async (created) => {
    const directory = path.join(await realpath(created), "repository");
    await makeFiles(directory);
    const found = [...FILES, ...FOLDERS, "gone.txt"].map((name) => path.join(directory, name));
    const words = ["--input-type=module", "--eval", ASK, JSON.stringify(found)];
    const { output, status } = await runCaptured(process.execPath, words, { directory });
    assert.equal(status, SUCCESS, output);
    assert.deepEqual(JSON.parse(output), FOREIGN);
  });
});
