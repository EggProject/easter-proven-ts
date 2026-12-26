// Tests how scripts/current-packages.mjs compares the installed npm packages with the lock file.
import { mkdir, writeFile } from "node:fs/promises";
import { areInstalled } from "#scripts/current-packages.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { test } from "node:test";
import { withDirectory } from "./setup-fakes.mjs";

const ONE = {
  integrity: "sha512-one",
  resolved: "https://registry.npmjs.org/one",
  version: "1.0.0",
};
const LOCKED = {
  "": { name: "root" },
  "node_modules/linked": { link: true, resolved: "packages/linked" },
  "node_modules/one": ONE,
  "node_modules/other-platform": { ...ONE, optional: true },
};

/**
 * Asks about a folder with these packages.
 * @param {Readonly<Record<string, unknown>>} [installed] - What npm says that it installed. Without it there is no node_modules.
 * @returns {Promise<boolean>} The answer.
 */
const ask = async (installed) => {
  return withDirectory(async (directory) => {
    const text = JSON.stringify({ packages: LOCKED });
    await writeFile(path.join(directory, "package-lock.json"), text);
    if (installed) {
      const modules = path.join(directory, "node_modules");
      await mkdir(modules);
      await writeFile(
        path.join(modules, ".package-lock.json"),
        JSON.stringify({ packages: installed }),
      );
    }
    return areInstalled(directory);
  });
};

await test("the packages of the lock file are installed, also without those of another platform", async () => {
  assert.equal(await ask({ "node_modules/one": ONE }), true);
});

await test("a missing, an older, a changed and a needless package are found", async () => {
  const wrong = {
    changed: { "node_modules/one": { ...ONE, integrity: "sha512-two" } },
    missing: {},
    needless: { "node_modules/one": ONE, "node_modules/two": ONE },
    older: { "node_modules/one": { ...ONE, version: "0.9.0" } },
  };
  for (const [name, installed] of Object.entries(wrong)) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- the name of the case stands in the failure
    assert.equal(await ask(installed), false, name);
  }
  assert.equal(await ask(), false);
});
