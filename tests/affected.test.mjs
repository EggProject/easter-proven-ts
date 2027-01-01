// Tests with the installed Turborepo which tasks a change selects, in a disposable copy of the repository: only those that read what changed. scripts/run-task.mjs proves that a task states what it reads; this proves that the statements select.
import {
  addToJson,
  commit,
  create,
  directory,
  planned,
  reset,
  run,
  selection,
  touch,
} from "./affected-repository.mjs";
import { beforeEach, suite, test } from "node:test";
import { mkdir, rename, rm } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";

/**
 * A change of a file, and the tasks it selects besides those that every change selects.
 * @typedef {{ readonly file: string, readonly selects: readonly string[] }} Case
 */

// These read files of every kind.
const ALWAYS = ["format", "scripts:repository"];
// What runs the plugin. The builds of it and of z3 are left out of every comparison.
const PLUGIN = ["examples:", "fixtures ", "renaming ", "solver"];
const LINT = "lint-typescript";
const FIXTURE_SOURCE = "tests/fixtures/config-disabled/src/discount.ts";
const EXAMPLE_SOURCE = "examples/node-cli/src/cart.ts";

/**
 * One case for each kind of change that docs/ci.md names.
 * @type {readonly Case[]}
 */
const cases = [
  { file: "docs/performance.md", selects: [] },
  { file: "docs/coverage.md", selects: ["scripts:coverage"] },
  { file: FIXTURE_SOURCE, selects: ["fixtures config-disabled"] },
  {
    file: "tests/fixtures/loops-wrong/src/main.ts",
    selects: ["fixtures loops-wrong", "renaming loops-wrong"],
  },
  { file: EXAMPLE_SOURCE, selects: ["examples:node-cli", LINT] },
  {
    file: "packages/plugin/go/predicate/syntax.go",
    selects: [
      ...PLUGIN,
      "fixtures:declaration-errors",
      "fixtures:output-folder",
      "go:analyze",
      "go:brittleness",
      "go:plugin",
      "go:predicate",
      "go:smt",
      "lint-go",
      "scripts:documentation",
      "scripts:language-programs",
      "scripts:skill-prover",
      "vet",
    ],
  },
  {
    file: "packages/plugin/go/analyze/testdata/computed-keys.txt",
    selects: [
      ...PLUGIN,
      "fixtures:declaration-errors",
      "fixtures:output-folder",
      "go:analyze",
      "scripts:documentation",
      "scripts:skill-prover",
    ],
  },
  {
    file: "packages/types/index.d.ts",
    selects: [
      "examples:nextjs",
      "examples:node-cli",
      "examples:react-vite",
      "examples:vanilla-vite",
      "fixtures ",
      "go:analyze",
      "go:predicate",
      LINT,
      "renaming ",
      "scripts:documentation",
      "scripts:language-programs",
      "scripts:wrong-programs",
      "solver",
    ],
  },
  // What imports the package as an ECMAScript module gets this declaration: every example, the projects of the test of declaration files, the program that the tests of go:plugin build, and the language programs of this kind of modules.
  {
    file: "packages/types/index.d.mts",
    selects: [
      "examples:",
      "fixtures ",
      "fixtures:declaration-errors",
      "go:analyze",
      "go:plugin",
      LINT,
      "scripts:documentation",
      "scripts:language-programs",
    ],
  },
  {
    file: ".agents/skills/clean/scripts/clean-inventory.mjs",
    selects: [LINT, "scripts:skill-clean"],
  },
];

// Git applies .gitattributes to other files when it checks them out, in the folder where it stands. The others prepare or run every task.
const readByEverything = [
  "examples/node-cli/.gitattributes",
  ".github/actions/setup/action.yml",
  ".github/workflows/ci.yml",
  "scripts/comparison.mjs",
  "turbo.json",
];

/**
 * Deletes the copy.
 * @returns {Promise<void>} When it is gone.
 */
const deleteCopy = async () => rm(directory, { force: true, recursive: true });

/**
 * Makes the copy. node:test runs no hook when this fails, so it cleans up itself.
 * @returns {Promise<string[]>} Every task.
 */
const prepare = async () => {
  try {
    await create();
    return await planned([]);
  } catch (error) {
    await deleteCopy();
    throw error;
  }
};

const everything = await prepare();
const byKind = Map.groupBy(everything, (name) => name.replace(/(?<=^\w+[: ]).*/u, ""));

/**
 * Compares the tasks that the change in the copy selects with the expected ones.
 * @param {readonly string[]} expected - The tasks besides those that every change selects. One that ends with the character after a kind means every task of that kind.
 * @returns {Promise<void>} When they are the same.
 */
const assertSelected = async (expected) => {
  const names = [...ALWAYS, ...expected];
  const wanted = new Set(names.flatMap((name) => byKind.get(name) ?? [name]));
  const selected = new Set(await selection());
  assert.deepEqual([...wanted.difference(selected)], [], "the tasks that are missing");
  assert.deepEqual([...selected.difference(wanted)], [], "the tasks that have no reason to run");
};

beforeEach(reset);

await suite("a change selects only what reads the file", async () => {
  await Promise.all(
    cases.map(async ({ file, selects }) => {
      await test(file, async () => {
        await touch(file);
        await assertSelected(selects);
      });
    }),
  );
});

await suite("a change selects everything", async () => {
  await Promise.all(
    readByEverything.map(async (file) => {
      await test(file, async () => {
        await touch(file);
        await assertSelected(everything);
      });
    }),
  );

  await test("another version of an npm package", async () => {
    await addToJson("package-lock.json", "packages", {
      "node_modules/ttsc": { version: "999.0.0" },
    });
    await assertSelected(everything);
  });
});

await test("a new fixture is no new npm package, although it stands in the lock file", async () => {
  const folder = "tests/fixtures/new-one";
  const name = "@easter-proven-ts/fixture-new-one";
  await mkdir(path.join(directory, folder));
  await touch(`${folder}/package.json`);
  await addToJson("package-lock.json", "packages", {
    [`node_modules/${name}`]: { link: true, resolved: folder },
    [folder]: { name },
  });
  await assertSelected([LINT, "scripts:audit"]);
});

await test("a deleted file selects what read it", async () => {
  await rm(path.join(directory, FIXTURE_SOURCE));
  await assertSelected(["fixtures config-disabled"]);
});

await test("a renamed file selects also what read it under its old name", async () => {
  const renamed = "tests/fixtures/loops-wrong/src/moved.ts";
  await rename(path.join(directory, FIXTURE_SOURCE), path.join(directory, renamed));
  await commit();
  await assertSelected(["fixtures config-disabled", "fixtures loops-wrong"]);
});

await test("a new file that is not committed counts", async () => {
  await touch("examples/node-cli/src/added.ts");
  await assertSelected(["examples:node-cli", LINT]);
});

await test("a tag with the name of the branch of main does not take its place", async () => {
  await touch(EXAMPLE_SOURCE);
  await commit();
  await run("git", ["tag", "origin/main"]);
  await assertSelected(["examples:node-cli", LINT]);
});

await deleteCopy();
