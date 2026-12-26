// Tests that no test and no check is forgotten among the tasks of Turborepo: a test that no task runs would never fail. That a task states what it reads is not tested here: its traced run proves it (scripts/trace.mjs).
import {
  EMPTY_LENGTH,
  EXAMPLES_PATH,
  FIXTURES_PATH,
  PLUGIN_GO_PATH,
  REPOSITORY_ROOT,
  SCRIPTS_PATH,
  TURBOREPO_CONFIGURATION_PATH,
} from "#scripts/settings.mjs";
import { isStated, patternsOf } from "#scripts/statement.mjs";
import { lstat, readFile } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
import { renamingCases } from "./renaming-cases.mjs";
import { repositoryFiles } from "#scripts/repository-files.mjs";
import { test } from "node:test";

/**
 * A package.json, as far as the tests read it.
 * @typedef {{ readonly name: string, readonly private?: boolean, readonly scripts: Readonly<Record<string, string>>, readonly workspaces: readonly string[] }} Manifest
 */

const LINK_TO_SKILLS = ".claude/skills";
const PLUGIN = "@easter-proven-ts/plugin";
const RUNNER = "scripts/run-task.mjs ";
// They download from PyPI and keep every file that is in place. The server is slower than that: a run of the CI waited 56 seconds for a stored z3. Turborepo would also write a stored one over the z3 that other tasks are running.
const NOT_STORED = new Set([`${PLUGIN}#build:z3`, `${PLUGIN}#build:z3-packages`]);
// They read every file, or every file of a kind, and say nothing about whether a file is tested.
const GENERAL = new Set([
  "//#check:format",
  "//#check:lint-typescript",
  "//#check:scripts:repository",
]);
// Files that need no task of their own: texts for people and agents, the forms of GitHub, and what an editor, Git, Turborepo or the container for local runs reads. The tests of the workflows run for every change.
const UNTESTED = [
  /\.md$/u,
  /^\.agents\/(?:skills\/[^/]+\/(?:agents|references|source)|templates)\//u,
  /^\.github\//u,
  /^\.claude\/skills$/u,
  /^\.idea\//u,
  // Another test here finds the task of every test. The other two files belong to tests that read every file.
  /^tests\/(?:[^/]+\.test|affected-repository|repeated-settings)\.mjs$/u,
  // Programs that a person runs to record what the linter for texts is compared with.
  /^\.agents\/skills\/skill-authoring\/scripts\/test\/support\/record-/u,
  // A trial, taken out again after it. Its test, tests/hook-trial.test.mjs, runs with the tests that read every file.
  /^\.agents\/skills\/hook-trial\//u,
  /^(?:Dockerfile|LICENSE|\.editorconfig|\.gitignore|\.oxfmtrc\.json|turbo\.json)$/u,
];
const ONCE = 1;
const { matchesGlob } = path;

/**
 * Reads a JSON file.
 * @param {string} file - The path.
 * @returns {Promise<unknown>} The content.
 */
const readJson = async (file) => {
  const content = /** @type {unknown} */ (JSON.parse(await readFile(file, "utf8")));
  return content;
};

/**
 * Reads a package.json.
 * @param {string} folder - Its folder, from the root of the repository.
 * @returns {Promise<Manifest>} The content.
 */
const readManifest = async (folder) => {
  const content = await readJson(path.join(REPOSITORY_ROOT, folder, "package.json"));
  return /** @type {Manifest} */ (content);
};

/**
 * Sorts names.
 * @param {readonly string[]} names - The names.
 * @returns {string[]} The sorted names.
 */
const sorted = (names) => [...names].toSorted((first, second) => first.localeCompare(second, "en"));

const files = await repositoryFiles();
const [root, plugin, configuration] = await Promise.all([
  readManifest(""),
  readManifest("packages/plugin"),
  readJson(TURBOREPO_CONFIGURATION_PATH),
]);
const { globalDependencies, remoteCache, tasks } =
  /** @type {{ globalDependencies: readonly string[], remoteCache: unknown, tasks: Readonly<Record<string, Readonly<Record<string, unknown>>>> }} */ (
    configuration
  );
/**
 * Whether Turborepo runs a script; the others are for people.
 * @param {string} name - The name of the script.
 * @returns {boolean} True when it does.
 */
const isTask = (name) => /^(?:build|check:)/u.test(name);

/**
 * The names in the folder of a path that contain a file.
 * @param {string} folder - The absolute path of the folder.
 * @returns {string[]} The names.
 */
const namesIn = (folder) => {
  const start = `${path.relative(REPOSITORY_ROOT, folder)}/`;
  const below = files.filter((one) => one.startsWith(start));
  const inside = below
    .map((one) => one.slice(start.length).split("/"))
    .filter(({ length }) => length > ONCE);
  return sorted([...new Set(inside.map(([name]) => name))]);
};

await test("every script of a task is a task of turbo.json and the other way round, and runs under the trace", () => {
  const everyScript = [
    { packageName: "//", scripts: root.scripts },
    { packageName: PLUGIN, scripts: plugin.scripts },
  ].flatMap(({ packageName, scripts }) => {
    const names = Object.keys(scripts).filter((name) => isTask(name));
    return names.map((name) => ({ command: scripts[name], id: `${packageName}#${name}` }));
  });
  const ofPackages = Object.keys(tasks).filter((name) => name.includes("#"));
  assert.deepEqual(sorted(everyScript.map(({ id }) => id)), sorted(ofPackages));
  for (const { command, id } of everyScript) {
    assert.ok(command.includes(RUNNER), id);
  }
});

await test("no task leaves out its inputs, only z3 is not stored, and the results are signed", () => {
  for (const [name, { cache = true, inputs }] of Object.entries(tasks)) {
    assert.ok(Array.isArray(inputs), `${name} states its inputs`);
    assert.equal(cache, !NOT_STORED.has(name), `${name} is stored`);
  }
  assert.equal(/** @type {{ signature?: unknown }} */ (remoteCache).signature, true);
});

await test("every file is stated by a task that does not read them all, or is listed with the reason", () => {
  const fixtures = namesIn(FIXTURES_PATH).map((name) => `tests/fixtures/${name}`);
  const folders = new Map([
    ["//", [""]],
    [PLUGIN, ["packages/plugin"]],
  ]);
  const particular = Object.entries(tasks).filter(([name]) => !GENERAL.has(name));
  const patterns = particular.flatMap(([name, { inputs }]) => {
    const [owner] = name.split("#", ONCE);
    const inside = folders.get(owner) ?? fixtures;
    return inside.map((folder) => patternsOf(/** @type {string[]} */ (inputs), folder));
  });
  const tested = files.filter((file) => UNTESTED.every((pattern) => !pattern.test(file)));
  const unknown = tested.filter((file) => !isStated(file, patterns));
  assert.deepEqual(unknown, []);
});

await test("no folder below the root has a .gitattributes, because every task states only that of the root", () => {
  const below = files.filter((file) => file.toLowerCase().endsWith("/.gitattributes"));
  assert.deepEqual(below, []);
});

await test("every test file of JavaScript belongs to exactly one task", () => {
  const commands = Object.entries(root.scripts).filter(([name]) => isTask(name));
  const words = commands.flatMap(([, command]) => command.split(" "));
  // The tasks of the examples run one file, each with the name of its example. Those of the fixtures stand in their folders.
  const elsewhere = new Set(
    ["examples", "fixtures", "renaming"].map((name) => `tests/${name}.test.mjs`),
  );
  const tests = files.filter((file) => file.endsWith(".test.mjs") && !elsewhere.has(file));
  assert.notEqual(tests.length, EMPTY_LENGTH);
  assert.deepEqual(
    tests.filter((file) => words.filter((word) => matchesGlob(file, word)).length !== ONCE),
    [],
  );
});

await test("every fixture is a package whose tasks check it", async () => {
  const fixtures = namesIn(FIXTURES_PATH);
  const folder = path.relative(REPOSITORY_ROOT, FIXTURES_PATH);
  const renamed = new Set(renamingCases.map(({ fixture }) => fixture));
  assert.deepEqual(
    sorted(root.workspaces.filter((workspace) => workspace.startsWith(`${folder}/`))),
    sorted(fixtures.map((name) => `${folder}/${name}`)),
  );
  const manifests = await Promise.all(
    fixtures.map(async (name) => ({ manifest: await readManifest(path.join(folder, name)), name })),
  );
  for (const { manifest, name } of manifests) {
    const run = `node ../../../${RUNNER}node --test ../..`;
    assert.equal(manifest.private, true, name);
    assert.deepEqual(
      manifest.scripts,
      {
        "check:fixtures": `${run}/fixtures.test.mjs`,
        ...(renamed.has(name) && { "check:renaming": `${run}/renaming.test.mjs` }),
      },
      name,
    );
  }
});

await test("no two packages have the same name", async () => {
  const everyName = await Promise.all(
    root.workspaces.map(async (folder) => {
      const { name } = await readManifest(folder);
      return name;
    }),
  );
  const { size } = new Set(everyName);
  assert.equal(size, root.workspaces.length);
});

await test("every example has a task", () => {
  const examples = namesIn(EXAMPLES_PATH);
  for (const name of examples) {
    assert.ok(
      root.scripts[`check:examples:${name}`].endsWith(
        `--test-name-pattern='^example ${name}$' tests/examples.test.mjs`,
      ),
      name,
    );
  }
  // An expression that matches no test succeeds.
  assert.deepEqual(
    examples.filter((name) => !/^[\w-]+$/u.test(name)),
    [],
  );
});

await test("every package of Go with a test has a task that names it", () => {
  const start = path.relative(REPOSITORY_ROOT, PLUGIN_GO_PATH);
  const tests = files.filter((one) => one.startsWith(`${start}/`) && one.endsWith("_test.go"));
  const folders = tests.map((one) => path.relative(start, path.dirname(one)));
  const named = Object.entries(plugin.scripts).filter(([name]) => name.startsWith("check:go:"));
  assert.deepEqual(
    sorted(named.map(([, command]) => command.split(" ").at(-ONCE) ?? "")),
    sorted([...new Set(folders)].map((folder) => `./${folder}`)),
  );
});

// What a link leads to changes without a change of the link, and .gitmodules can hide a new commit of a submodule from Git. A pattern does not match a line break in a name.
await test("the repository has no other link than the one to the skills, no submodule and no name with a control character or a line break", async () => {
  const kinds = await Promise.all(
    files.map(async (file) => {
      const status = await lstat(path.join(REPOSITORY_ROOT, file));
      return { file, isPlain: status.isFile() && !/[\p{Cc}\p{Zl}\p{Zp}]/u.test(file) };
    }),
  );
  assert.deepEqual(
    kinds.filter(({ isPlain }) => !isPlain).map(({ file }) => file),
    [LINK_TO_SKILLS],
  );
});

/**
 * Adds a script and what it imports from the other scripts.
 * @param {Pick<Set<string>, "add" | "has">} loaded - The names so far.
 * @param {string} file - The name of the script.
 * @returns {Promise<void>} When they are added.
 */
const addLoaded = async (loaded, file) => {
  if (loaded.has(file)) {
    return;
  }
  loaded.add(file);
  const text = await readFile(path.join(SCRIPTS_PATH, file), "utf8");
  for (const { groups } of text.matchAll(/ from "\.\/(?<name>[^"]+)";/gu)) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- each call needs the names of the one before it
    await addLoaded(loaded, groups?.name ?? "");
  }
};

await test("what starts and guards the tasks counts for every task", async () => {
  /**
   * The names of the scripts.
   * @type {Set<string>}
   */
  const loaded = new Set();
  await addLoaded(loaded, "test.mjs");
  await addLoaded(loaded, "run-task.mjs");
  assert.deepEqual(
    [...loaded].filter((file) => !globalDependencies.includes(`scripts/${file}`)),
    [],
  );
});
