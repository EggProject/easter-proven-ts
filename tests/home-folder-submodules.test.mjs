// Tests of scripts/home-folder-check.mjs on a repository with a submodule, whose commit stands in another repository.
import {
  FOUND,
  PERSON,
  check,
  expectFinding,
  git,
  withRepository,
} from "./home-folder-repository.mjs";
import { SUCCESS } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { test } from "node:test";
import { writeFile } from "node:fs/promises";

const OBJECT_NAME_LENGTH = 40;
const SUBMODULE_COMMIT = "1".repeat(OBJECT_NAME_LENGTH);

/**
 * Stages a submodule, without the repository it leads to.
 * @param {string} directory - The repository.
 * @param {string} name - The name of the submodule.
 * @returns {Promise<void>} When it is staged.
 */
const stageSubmodule = async (directory, name) => {
  const entry = `160000,${SUBMODULE_COMMIT},${name}`;
  await git(directory, ["update-index", "--add", "--cacheinfo", entry]);
};

await test("range and staged find the path in the name of a submodule", async (context) => {
  const name = `Users/${PERSON}`;
  /**
   * The file with the configuration of each case, and what is added to it.
   * @type {Readonly<Record<string, readonly [string, string]>>}
   */
  const cases = {
    "ignored in .gitmodules": [
      ".gitmodules",
      `[submodule "module"]\npath = ${name}\nignore = all\n`,
    ],
    "ignored with diff.ignoreSubmodules": [".git/config", "[diff]\nignoreSubmodules = all\n"],
    "not ignored": [".git/config", ""],
  };
  await Promise.all(
    Object.entries(cases).map(async ([title, [file, configuration]]) => {
      await context.test(title, async () => {
        await withRepository(async (directory) => {
          await writeFile(path.join(directory, file), configuration, { flag: "a" });
          await stageSubmodule(directory, name);
          const place = `the name of the file with the object ${SUBMODULE_COMMIT}`;
          const { output, status } = await check(directory, ["staged"]);
          assert.equal(status, FOUND, output);
          assert.ok(output.startsWith(`home folder in ${place}\n`), output);
          await git(directory, ["commit", "--quiet", "--allow-empty", "--message", "submodule"]);
          await expectFinding(directory, `${await git(directory, ["rev-parse", "HEAD"])} ${place}`);
        });
      });
    }),
  );
});

await test("range does not read the commit of a submodule, which stands in another repository", async () => {
  await withRepository(async (directory) => {
    await stageSubmodule(directory, "module");
    await git(directory, ["commit", "--quiet", "--message", "submodule"]);
    const { output, status } = await check(directory, ["range", "base", "HEAD"]);
    assert.equal(status, SUCCESS, output);
    assert.match(output, /1 commits and 1 changed files/u);
  });
});
