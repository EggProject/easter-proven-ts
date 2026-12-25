// Tests which steps a change selects, in a disposable repository (tests/affected-repository.mjs, tests/affected-cases.mjs): one case for each kind of change, the cases in which everything has to run, and that "npm test" selects the same as the CI. It needs no network and no z3. That the inputs in scripts/steps.mjs are right is not tested here: the traced run of the CI proves it (scripts/trace.mjs).
import {
  ALWAYS,
  EVERYTHING,
  EXAMPLE_SOURCE,
  FIXTURE_SOURCE,
  LOCKED,
  PLUGIN,
  cases,
  packages,
  readByEverything,
  unjudged,
} from "./affected-cases.mjs";
import { beforeEach, suite, test } from "node:test";
import {
  changeJson,
  directory,
  remove,
  reset,
  runScript,
  selection,
  summarize,
  upgrade,
  write,
} from "./affected-repository.mjs";
import { mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { SUCCESS } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import { git } from "./home-folder-repository.mjs";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";

// How "npm test" begins the output of a step that it ran.
const RAN = /^=== (?<label>.+) \([\d.]+ s\)$/gmu;
// The folders of programs without those of the npm packages, which the disposable repository does not have.
const FOLDERS = (process.env.PATH ?? "").split(path.delimiter);
const WITHOUT_PACKAGES = FOLDERS.filter((folder) => !folder.includes("node_modules")).join(
  path.delimiter,
);

/**
 * Sorts names as the selection does.
 * @param {readonly string[]} names - The names.
 * @returns {string[]} The sorted names.
 */
const sorted = (names) => names.toSorted((first, second) => first.localeCompare(second, "en"));

/**
 * Asserts that a selection has every one of some steps.
 * @param {readonly string[]} selected - The selection.
 * @param {readonly string[]} expected - The steps.
 * @returns {void}
 */
const assertSelected = (selected, expected) => {
  assert.deepEqual(
    expected.filter((name) => !selected.includes(name)),
    [],
    "the steps that are missing",
  );
};

/**
 * What "npm test" lists in the disposable repository.
 * @param {Readonly<Record<string, string>>} [variables] - Environment variables, as GitHub Actions sets them.
 * @returns {Promise<string[]>} The names of the steps.
 */
const listed = async (variables) => {
  const output = await runScript(["scripts/test.mjs", "--list"], variables);
  const everything = await runScript(["scripts/test.mjs", "--all", "--list"]);
  const [selected, steps] = [output, everything].map(
    (text) => /** @type {{ name: string, item: string }[]} */ (JSON.parse(text)),
  );
  return summarize(selected, steps);
};

await suite("the kinds of change", async () => {
  beforeEach(reset);
  await Promise.all(
    cases.map(async ({ file, selects }) => {
      await test(`a change of ${file} selects only what reads it`, async () => {
        await write(file);
        assert.deepEqual(await selection(), sorted([...ALWAYS, ...selects]));
      });
    }),
  );
});

await suite("the changes that select every step", async () => {
  beforeEach(reset);
  const changes = readByEverything.map((file) => {
    return {
      base: "",
      make: async () => write(file),
      title: `a change of ${file}`,
    };
  });
  await Promise.all(
    [...changes, ...unjudged].map(async ({ base = "", make, title }) => {
      await test(title, async () => {
        await make();
        assert.deepEqual(await selection({ base }), sorted(EVERYTHING));
      });
    }),
  );
});

await suite("the npm packages", async () => {
  beforeEach(reset);
  await Promise.all(
    packages.map(async ({ name, selects }) => {
      await test(`${name} selects only the steps that use it`, async () => {
        await upgrade(name);
        assert.deepEqual(await selection(), sorted([...ALWAYS, ...LOCKED, ...selects]));
      });
    }),
  );
});

await suite("how a package is named", async () => {
  beforeEach(reset);
  await test("a package that package.json names twice counts by each of its fields", async () => {
    // The field that comes first, as npm writes it.
    const dependencies = { oxlint: "0.0.1" };
    await changeJson("package.json", (content) => ({ dependencies, ...content }));
    assertSelected(await selection(), ["lint-typescript"]);
  });

  const imports = [
    "import type { ReactNode } from 'react';",
    'type Runtime = typeof import("react/jsx-runtime");',
  ];
  await Promise.all(
    imports.map(async (text) => {
      await test(`a fixture uses the package that it names in ${text}`, async () => {
        await writeFile(path.join(directory, FIXTURE_SOURCE), text);
        await git(directory, ["commit", "--all", "--quiet", "--message", "import"]);
        await upgrade("react");
        assertSelected(await selection({ base: "HEAD" }), ["fixtures config-disabled"]);
      });
    }),
  );
});

await suite("a change of what the plugin is made from", async () => {
  beforeEach(reset);
  await test("a change of a package of the plugin selects what is compiled from it", async () => {
    await write("packages/plugin/go/predicate/syntax.go");
    const selected = await selection();
    assertSelected(selected, [...PLUGIN, "go analyze", "go predicate", "lint-go"]);
    assert.ok(!selected.includes("go solvers"), "solvers does not depend on predicate");
  });

  await test("a change of the helpers for tests selects the tests that use them, and the plugin, whose whole folder ttsc reads", async () => {
    await write("packages/plugin/go/internal/testenvironment/testenvironment.go");
    const selected = await selection();
    assertSelected(selected, [...PLUGIN, "go solvers", "vet solvers", "lint-go"]);
    assert.ok(!selected.includes("go predicate"), "predicate does not import them here");
  });

  await test("a change of go.mod selects everything that uses the Go toolchain or the plugin", async () => {
    await write("packages/plugin/go/go.mod");
    assertSelected(await selection(), [...PLUGIN, "go", "vet", "lint-go"]);
  });

  await test("a change of the pinned solvers selects what runs the plugin and what embeds them", async () => {
    await write("packages/plugin/go/solvers/binaries.json");
    assertSelected(await selection(), [...PLUGIN, "go solvers", "vet solvers"]);
  });

  await test("a change of the library selects what runs the plugin and what reads the declarations", async () => {
    await write("packages/types/index.d.ts");
    assertSelected(await selection(), [...PLUGIN, "go analyze", "go predicate", "lint-typescript"]);
  });
});

await suite("the change of a branch", async () => {
  beforeEach(reset);
  await test("the check of the format runs for every kind of file, because Oxfmt formats more of them than the ones here", async () => {
    await write("examples/node-cli/src/added.css");
    assertSelected(await selection(), ["examples node-cli", "format"]);
  });

  await test("a deleted file selects what read it", async () => {
    await rm(path.join(directory, FIXTURE_SOURCE));
    assertSelected(await selection(), ["fixtures config-disabled"]);
  });

  await test("a renamed file selects also what read it under its old name", async () => {
    const renamed = "tests/fixtures/loops-wrong/src/moved.ts";
    await git(directory, ["mv", FIXTURE_SOURCE, renamed]);
    assertSelected(await selection(), ["fixtures config-disabled", "fixtures loops-wrong"]);
  });

  await test("a tag with the name of the branch of main does not take its place", async () => {
    await write(EXAMPLE_SOURCE);
    const expected = await selection();
    await git(directory, ["commit", "--all", "--quiet", "--message", "change"]);
    await git(directory, ["tag", "origin/main"]);
    try {
      assert.deepEqual(await selection(), expected);
    } finally {
      await git(directory, ["tag", "--delete", "origin/main"]);
    }
  });

  await test("a change that is not committed and a new file count like a commit", async () => {
    await write(EXAMPLE_SOURCE);
    const unstaged = await selection();
    await git(directory, ["commit", "--all", "--quiet", "--message", "change"]);
    assert.deepEqual(await selection(), unstaged);
    await reset();
    await write("examples/node-cli/src/added.ts");
    assert.deepEqual(await selection(), unstaged);
  });
});

await suite("npm test and the CI", async () => {
  beforeEach(reset);
  await test("without a change nothing is selected, unless everything is asked for", async () => {
    assert.deepEqual(await selection(), []);
    assert.match(await runScript(["scripts/test.mjs"]), /^No test is affected by the change\.$/mu);
    assert.deepEqual(await selection({ isEverything: true }), sorted(EVERYTHING));
    assert.deepEqual(await selection({ isEverything: true, names: ["solver"] }), ["solver"]);
  });

  await test("npm test selects the same, and everything in a run of the CI that has no pull request", async () => {
    await write(EXAMPLE_SOURCE);
    assert.deepEqual(await listed({ GITHUB_EVENT_NAME: "pull_request" }), await selection());
    assert.deepEqual(await listed(), await selection());
    assert.deepEqual(await listed({ GITHUB_EVENT_NAME: "workflow_dispatch" }), sorted(EVERYTHING));
  });

  await test("the output says for each step why it runs, or that it is not affected", async () => {
    await write(EXAMPLE_SOURCE);
    const output = await runScript(["scripts/affected.mjs", "examples", "vet"]);
    assert.ok(output.startsWith(`${EXAMPLE_SOURCE}: examples `));
    assert.match(output, /\nnot affected: vet .*, examples /u);
  });

  await test("the CI gets the answer for the steps that it names", async () => {
    await write(EXAMPLE_SOURCE);
    const answers = path.join(directory, "node_modules", "answers.txt");
    await mkdir(path.dirname(answers));
    await writeFile(answers, "");
    const variables = { GITHUB_EVENT_NAME: "pull_request", GITHUB_OUTPUT: answers };
    await runScript(["scripts/affected.mjs", "vet", "examples"], variables);
    await runScript(["scripts/affected.mjs", "vet", "go"], variables);
    assert.equal(await readFile(answers, "utf8"), "affected=true\naffected=false\n");
  });
});

await suite("a run of npm test", async () => {
  beforeEach(reset);
  await test("it runs every selected step that it is asked for, and fails when one of them fails", async () => {
    await write("docs/performance.md");
    const names = ["format", "scripts"];
    const list = await runScript(["scripts/test.mjs", "--list", ...names]);
    const asked = /** @type {{ name: string, item: string }[]} */ (JSON.parse(list));
    // Without the npm packages the steps fail here, which is what this test needs.
    const { output, status } = await runCaptured(process.execPath, ["scripts/test.mjs", ...names], {
      directory,
      environment: { PATH: WITHOUT_PACKAGES },
    });
    const ran = Array.from(output.matchAll(RAN), ({ groups }) => groups?.label ?? "");
    const labels = asked.map(({ item, name }) => `${name} ${item}`.trim());
    assert.deepEqual(sorted(ran), sorted(labels));
    assert.notEqual(status, SUCCESS);
    assert.match(output, /^Failed: .*\bformat\b/mu);
  });
});

await test("an unknown name of a step fails", async () => {
  await assert.rejects(selection({ names: ["fixture"] }), /no step is named fixture/u);
});

await remove();
