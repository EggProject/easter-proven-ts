// Tests of scripts/sources.mjs through scripts/audit.mjs: a text that says where a package comes from, and that another computer reads in another way.
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import { MEMBER, checkProject, entryOf, fit, lockFileWith } from "./audit-checkout.mjs";
import { realpath, writeFile } from "node:fs/promises";
import { NOT_CHECKED } from "#scripts/audit.mjs";
import { VERSION } from "./audit-registry.mjs";
import assert from "node:assert/strict";
import { homedir } from "node:os";
import path from "node:path";
import { test } from "node:test";

const [LOCK_FILE] = LOCK_FILES;
const LINK = { link: true, resolved: MEMBER };
// On Windows this is a folder. Elsewhere it is a range of versions, in which npm leaves out what it does not understand.
const FOLDER_OF_WINDOWS = String.raw`1.0.0 x\..\member`;
const OWN_PACKAGE = `${MEMBER}/package.json`;
const ROOT = "the root project";
const OVERRIDES = "the field overrides";

/**
 * Checks that a source is refused.
 * @param {string} report - The report of the check.
 * @param {string} source - The source.
 * @param {string} place - What names it.
 */
const assertRefused = (report, source, place) => {
  const line = `${JSON.stringify(source)} from ${place}: another computer can read it in another way`;
  assert.ok(report.includes(line), report);
};

/**
 * The projects with a source that Windows takes for a folder, and what names it.
 * @type {Readonly<Record<string, readonly [Readonly<Record<string, unknown>>, string]>>}
 */
const PROJECTS = {
  "a dependency": [{ devDependencies: { tool: FOLDER_OF_WINDOWS } }, ROOT],
  "a value of overrides": [
    { devDependencies: { tool: VERSION }, overrides: { other: { ".": FOLDER_OF_WINDOWS } } },
    OVERRIDES,
  ],
  "another accepted source": [
    { acceptDependencies: { tool: FOLDER_OF_WINDOWS }, devDependencies: { tool: VERSION } },
    ROOT,
  ],
};

await test("a source that Windows takes for a folder fails", async (context) => {
  await Promise.all(
    Object.entries(PROJECTS).map(async ([name, [project, place]]) => {
      await context.test(name, async () => {
        const { report, status } = await checkProject({ "package.json": JSON.stringify(project) });
        assert.equal(status, NOT_CHECKED, report);
        assertRefused(report, FOLDER_OF_WINDOWS, place);
      });
    }),
  );
});

await test("a name in the field overrides that Windows reads in another way fails", async () => {
  const name = `other@${FOLDER_OF_WINDOWS}`;
  const project = { devDependencies: { tool: VERSION }, overrides: { [name]: VERSION } };
  const { report, status } = await checkProject({ "package.json": JSON.stringify(project) });
  assert.equal(status, NOT_CHECKED, report);
  assertRefused(report, name, OVERRIDES);
});

await test("a source of a linked folder and of an entry of the lock file is read", async () => {
  const dependencies = { tool: FOLDER_OF_WINDOWS };
  const others = { "node_modules/other": { ...entryOf("other"), dependencies } };
  const { report, status } = await checkProject({
    [LOCK_FILE]: lockFileWith("tool", {}, others),
    [OWN_PACKAGE]: JSON.stringify({ dependencies }),
  });
  assert.equal(status, NOT_CHECKED, report);
  assertRefused(report, FOLDER_OF_WINDOWS, MEMBER);
  assertRefused(report, FOLDER_OF_WINDOWS, "node_modules/other");
});

await test("a source that the field overrides replaces is read", async () => {
  const asking = { ...entryOf("other"), dependencies: { tool: FOLDER_OF_WINDOWS } };
  const project = {
    dependencies: { other: VERSION },
    overrides: { tool: VERSION },
    workspaces: [MEMBER],
  };
  const { report, status } = await checkProject({
    [LOCK_FILE]: lockFileWith("tool", {}, { "node_modules/other": asking }),
    "package.json": JSON.stringify(project),
  });
  assert.equal(status, NOT_CHECKED, report);
  assertRefused(report, FOLDER_OF_WINDOWS, "node_modules/other");
});

await test("a path with file: in the field overrides fails, because npm links another folder than it plans", async () => {
  const source = `file:${MEMBER}`;
  const project = {
    devDependencies: { tool: VERSION },
    overrides: { tool: { other: source } },
    workspaces: [MEMBER],
  };
  const { report, status } = await checkProject({ "package.json": JSON.stringify(project) });
  assert.equal(status, NOT_CHECKED, report);
  const line = `"${source}" from ${OVERRIDES}: npm can link another folder`;
  assert.ok(report.includes(line), report);
});

/**
 * Names the folder of our second package in ways that hold for one computer only.
 * @type {Readonly<Record<string, (folder: string) => string>>}
 */
const FULL_PATHS = {
  "from the folder of a drive": () => `c:${MEMBER}`,
  "from the home folder": (folder) => `~/${path.relative(homedir(), folder)}`,
  "from the home folder, as a file": (folder) => `file:~/${path.relative(homedir(), folder)}`,
  "from the home folder, behind a period": (folder) => `./~/${path.relative(homedir(), folder)}`,
  "from the root folder": (folder) => folder,
  "from the root folder, as a file": (folder) => `file:${folder}`,
};

await test("a folder that is not named from the package.json fails", async (context) => {
  const lockFile = lockFileWith("tool", {}, { "node_modules/own": LINK });
  await Promise.all(
    Object.entries(FULL_PATHS).map(async ([name, sourceOf]) => {
      await context.test(name, async () => {
        const sources = [""];
        const { report, status } = await checkProject({ [LOCK_FILE]: lockFile }, async (root) => {
          const source = sourceOf(path.join(await realpath(root), MEMBER));
          sources.push(source);
          const project = { dependencies: { own: source }, devDependencies: { tool: VERSION } };
          const files = { [LOCK_FILE]: lockFile, "package.json": JSON.stringify(project) };
          await Promise.all(
            Object.entries(fit(LOCK_FILE, files)).map(async ([file, text]) =>
              writeFile(path.join(root, file), text),
            ),
          );
        });
        assert.equal(status, NOT_CHECKED, report);
        assertRefused(report, sources.join(""), ROOT);
      });
    }),
  );
});

// What honest packages ask for.
const HONEST_SOURCES = [
  "",
  "*",
  "1.x || >=0.9.0-rc.1+build <2",
  "0.9.0 - 2.0.0",
  "~1.0",
  "=v1.0.0",
  "latest",
  "npm:tool@^1.0.0",
];

await test("the sources of honest packages pass", async (context) => {
  await Promise.all(
    HONEST_SOURCES.map(async (source) => {
      await context.test(JSON.stringify(source), async () => {
        const project = {
          devDependencies: { tool: source },
          overrides: { "@scope/other@^1": { ".": "2.0.0" }, other: "$tool" },
          workspaces: [MEMBER],
        };
        const { report, status } = await checkProject({ "package.json": JSON.stringify(project) });
        assert.equal(status, SUCCESS, report);
      });
    }),
  );
});
