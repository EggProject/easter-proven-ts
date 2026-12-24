// Tests which steps a change selects, in a disposable repository with the files of this one and a history of its own: one case for each kind of change, the cases in which everything has to run, and that "npm test" selects the same as the CI. It needs no network and no z3. That the inputs in scripts/steps.mjs are right is not tested here: the traced run of the CI proves it (scripts/trace.mjs).
import { PROJECT_NAME, REPOSITORY_ROOT, SUCCESS } from "#scripts/settings.mjs";
import { appendFile, cp, mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { git, stage } from "./home-folder-repository.mjs";
import { allSteps } from "#scripts/steps.mjs";
import assert from "node:assert/strict";
import { isKnown } from "#scripts/affected.mjs";
import os from "node:os";
import path from "node:path";
import { repositoryFiles } from "#scripts/changes.mjs";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

/**
 * A step as "npm test -- --list" prints it.
 * @typedef {{ readonly name: string, readonly item: string }} ListedStep
 */

/**
 * A change of one file, and the steps it selects besides those that every change selects. A name alone means every step of that name.
 * @typedef {{ readonly file: string, readonly selects: readonly string[] }} Case
 */

// These read files of every kind, so every change selects them.
const ALWAYS = ["format", "scripts affected", "scripts settings", "scripts text-files"];
// This one reads every file that can state our version.
const VERSIONED = "scripts release";
const PLUGIN = ["examples", "fixtures", "renaming", "solver"];
const GO_NAMES = ["go", "vet"];
const CHECKS = ["format", "lint-go", "lint-typescript"];
const EVERYTHING = [...CHECKS, ...GO_NAMES, ...PLUGIN, "scripts"].toSorted();
const LOCK_FILE = "package-lock.json";
const MANIFEST = "package.json";
const PACKAGE_FOLDER = "node_modules/";

/**
 * One case for each kind of change that docs/ci.md names.
 * @type {readonly Case[]}
 */
const cases = [
  { file: "docs/performance.md", selects: [VERSIONED, "scripts wiki"] },
  { file: "docs/coverage.md", selects: [VERSIONED, "scripts coverage", "scripts wiki"] },
  { file: "README.md", selects: [VERSIONED, "go diagnostic", "scripts wiki"] },
  { file: "docs/wiki/Home.md", selects: [VERSIONED, "scripts wiki"] },
  {
    file: "tests/fixtures/config-disabled/src/discount.ts",
    selects: ["fixtures config-disabled", "scripts wiki"],
  },
  {
    file: "tests/fixtures/steel-thread-buggy/src/discount.ts",
    selects: ["fixtures steel-thread-buggy", "scripts wiki", "solver"],
  },
  {
    file: "tests/fixtures/coverage-calls/src/recursion.ts",
    selects: ["fixtures coverage-calls", "scripts coverage", "scripts elements", "scripts wiki"],
  },
  {
    file: "examples/node-cli/src/cart.ts",
    selects: ["examples node-cli", "lint-typescript", "scripts wiki"],
  },
  {
    file: "examples/node-cli/package-lock.json",
    selects: [VERSIONED, "examples node-cli", "lint-typescript"],
  },
  {
    file: "packages/plugin/go/analyze/new_test.go",
    selects: [VERSIONED, "go analyze", "lint-go", "scripts scripts", "vet analyze"],
  },
  {
    file: "tests/setup.test.mjs",
    selects: [VERSIONED, "lint-typescript", "scripts setup", "scripts wiki"],
  },
  { file: ".golangci.yml", selects: [VERSIONED, "lint-go", "scripts linters"] },
  {
    file: ".oxlintrc.json",
    selects: [VERSIONED, "lint-typescript", "scripts linters", "scripts scripts"],
  },
  { file: ".oxfmtrc.json", selects: [VERSIONED] },
  { file: "scripts/setup.sh", selects: ["scripts container", "scripts setup", "scripts wiki"] },
  {
    file: ".agents/skills/clean/scripts/clean-inventory.mjs",
    selects: [VERSIONED, "scripts skill clean"],
  },
  { file: ".agents/skills/clean/SKILL.md", selects: [VERSIONED] },
  {
    file: ".agents/skills/engineering-principles/SKILL.md",
    selects: [VERSIONED, "scripts skill engineering-principles"],
  },
  { file: ".github/workflows/codeql.yml", selects: [VERSIONED, "scripts scripts"] },
];

/**
 * Files whose change touches every step.
 * @type {readonly string[]}
 */
const readByEverything = [
  ".github/actions/setup/action.yml",
  ".github/workflows/ci.yml",
  "scripts/affected.mjs",
  "scripts/test.mjs",
];

const files = await repositoryFiles();
const steps = await allSteps(files);
const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-affected-`));

/**
 * Runs a program of scripts/ in the disposable repository.
 * @param {readonly string[]} commandArguments - The program and its arguments.
 * @param {Readonly<Record<string, string>>} [variables] - Environment variables, as GitHub Actions sets them.
 * @returns {Promise<string>} What it prints.
 */
const runScript = async (commandArguments, variables = {}) => {
  const { output, status } = await runCaptured(process.execPath, commandArguments, {
    directory,
    environment: { PATH: process.env.PATH, ...variables },
  });
  assert.equal(status, SUCCESS, output);
  return output;
};

/**
 * Puts the names of steps together: a name alone stands for all of its steps.
 * @param {readonly ListedStep[]} selected - The steps.
 * @returns {string[]} The names, sorted.
 */
const summarize = (selected) =>
  [...Map.groupBy(selected, ({ name }) => name).entries()]
    .flatMap(([name, group]) => {
      const { length } = steps.filter((step) => step.name === name);
      return group.length === length ? [name] : group.map(({ item }) => `${name} ${item}`);
    })
    .toSorted();

/**
 * What "npm test" selects in the disposable repository.
 * @param {readonly string[]} [commandArguments] - Further arguments.
 * @returns {Promise<string[]>} The names of the steps.
 */
const selection = async (commandArguments = []) => {
  const output = await runScript(["scripts/test.mjs", "--list", ...commandArguments]);
  return summarize(/** @type {ListedStep[]} */ (JSON.parse(output)));
};

/**
 * Takes back every change of the disposable repository.
 * @returns {Promise<void>} When its files are those of the commit on main.
 */
const reset = async () => {
  await git(directory, ["checkout", "--quiet", "--force", "-B", "work", "origin/main"]);
  await git(directory, ["clean", "--quiet", "--force", "-d"]);
};

/**
 * Changes the lock file or package.json of the root.
 * @template Content What the file contains.
 * @param {string} file - The file.
 * @param {(content: Content) => unknown} change - Returns the new content.
 * @returns {Promise<void>} When it is written.
 */
const changeJson = async (file, change) => {
  const text = await readFile(path.join(directory, file), "utf8");
  const content = /** @type {Content} */ (JSON.parse(text));
  await stage(directory, { [file]: JSON.stringify(change(content)) });
};

/**
 * Gives an installed package another version in the lock file.
 * @param {string} name - The package.
 * @returns {Promise<void>} When it is written.
 */
const upgrade = async (name) => {
  await changeJson(
    LOCK_FILE,
    (/** @type {{ packages: Record<string, object> }} */ { packages, ...rest }) => {
      const location = `${PACKAGE_FOLDER}${name}`;
      const upgraded = { ...packages[location], version: "999.0.0" };
      return { ...rest, packages: { ...packages, [location]: upgraded } };
    },
  );
};

await Promise.all(
  files.map(async (file) =>
    cp(path.join(REPOSITORY_ROOT, file), path.join(directory, file), { verbatimSymlinks: true }),
  ),
);
await git(directory, ["init", "--quiet", "--initial-branch=main"]);
await git(directory, ["add", "--all"]);
await git(directory, ["commit", "--quiet", "--message", "base"]);
await git(directory, ["update-ref", "refs/remotes/origin/main", "HEAD"]);

for (const { file, selects } of cases) {
  await test(`a change of ${file} selects only what reads it`, async () => {
    await reset();
    await appendFile(path.join(directory, file), "\n");
    assert.deepEqual(await selection(), [...ALWAYS, ...selects].toSorted());
  });
}

await test("a change of the plugin or of its library selects every step that runs the plugin", async () => {
  await reset();
  await appendFile(path.join(directory, "packages/plugin/go/predicate/syntax.go"), "\n");
  const predicate = await selection();
  for (const name of [...PLUGIN, "go analyze", "go predicate", "lint-go"]) {
    assert.ok(predicate.includes(name), `${name} runs`);
  }
  assert.ok(!predicate.includes("go solvers"), "solvers does not depend on predicate");
  await reset();
  await appendFile(path.join(directory, "packages/types/index.d.ts"), "\n");
  const library = await selection();
  for (const name of [...PLUGIN, "lint-typescript"]) {
    assert.ok(library.includes(name), `${name} runs`);
  }
  assert.ok(!library.includes("go"), "no Go test reads the library");
});

await test("a package that only the tests of Go use selects no step that runs the plugin", async () => {
  await reset();
  const file = "packages/plugin/go/internal/testenvironment/new.go";
  await stage(directory, { [file]: "package testenvironment\n" });
  const selected = await selection();
  assert.ok(selected.includes("go analyze"));
  assert.deepEqual(
    selected.filter((name) => PLUGIN.includes(name)),
    [],
  );
});

for (const file of readByEverything) {
  await test(`a change of ${file} selects every step`, async () => {
    await reset();
    await appendFile(path.join(directory, file), "\n");
    assert.deepEqual(await selection(), EVERYTHING);
  });
}

await test("an npm package selects the steps that use it", async () => {
  const users = {
    "@types/react": ["fixtures coverage-jsx-and-packages"],
    oxfmt: ["format"],
    oxlint: ["lint-typescript", "scripts linters", "scripts scripts"],
    ttsc: [...GO_NAMES, ...PLUGIN, "lint-go"],
  };
  for (const [name, expected] of Object.entries(users)) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- the cases share one repository
    await reset();
    // oxlint-disable-next-line eslint/no-await-in-loop -- the cases share one repository
    await upgrade(name);
    // oxlint-disable-next-line eslint/no-await-in-loop -- the cases share one repository
    const selected = await selection();
    for (const step of expected) {
      assert.ok(selected.includes(step), `${name} selects ${step}`);
    }
    assert.equal(selected.includes("fixtures"), name === "ttsc", `${name} and the fixtures`);
  }
});

await test("a package that an installed one needs selects the steps that use that one", async () => {
  await reset();
  await upgrade("@oxlint-tsgolint/linux-x64");
  assert.ok((await selection()).includes("lint-typescript"));
});

await test("a change that is not committed, one that is not staged and a new file count like a commit", async () => {
  await reset();
  await appendFile(path.join(directory, "examples/node-cli/src/cart.ts"), "\n");
  const unstaged = await selection();
  await git(directory, ["add", "--all"]);
  assert.deepEqual(await selection(), unstaged);
  await git(directory, ["commit", "--quiet", "--message", "change"]);
  assert.deepEqual(await selection(), unstaged);
  await reset();
  await writeFile(path.join(directory, "examples/node-cli/src/new.ts"), "");
  assert.deepEqual(await selection(), unstaged);
});

await test("without a change nothing is selected, and --all selects everything", async () => {
  await reset();
  assert.deepEqual(await selection(), []);
  assert.match(await runScript(["scripts/test.mjs"]), /^No test is affected by the change\.$/mu);
  assert.deepEqual(await selection(["--all"]), EVERYTHING);
  assert.deepEqual(await selection(["--all", "solver"]), ["solver"]);
});

await test("a change that cannot be judged selects everything", async () => {
  await reset();
  await writeFile(path.join(directory, "unknown.file"), "");
  assert.deepEqual(await selection(), EVERYTHING, "a file that no step knows");
  await reset();
  await rm(path.join(directory, "tests/fixtures/config-disabled/src/discount.ts"));
  assert.ok((await selection()).includes("fixtures config-disabled"), "a deleted file");
  await reset();
  await changeJson(MANIFEST, (/** @type {object} */ manifest) => ({ ...manifest, type: "module" }));
  assert.deepEqual(await selection(), EVERYTHING, "a field that is no dependency");
  await reset();
  await changeJson(
    LOCK_FILE,
    (/** @type {{ packages: Record<string, object> }} */ { packages, ...rest }) => ({
      ...rest,
      packages: { ...packages, [`${PACKAGE_FOLDER}nobody-needs-this`]: {} },
    }),
  );
  assert.deepEqual(await selection(), EVERYTHING, "a package that no dependency needs");
  await reset();
  assert.deepEqual(await selection(["--base", "missing"]), EVERYTHING, "a commit that is missing");
  await git(directory, ["checkout", "--quiet", "--orphan", "unrelated"]);
  await git(directory, ["commit", "--quiet", "--message", "unrelated"]);
  assert.deepEqual(await selection(), EVERYTHING, "a history without a common commit");
});

await test("the CI selects what npm test selects, and everything when no pull request started it", async () => {
  await reset();
  await appendFile(path.join(directory, "examples/node-cli/src/cart.ts"), "\n");
  const answers = path.join(directory, "node_modules", "answers.txt");
  await mkdir(path.dirname(answers));
  const pullRequest = { GITHUB_EVENT_NAME: "pull_request", GITHUB_OUTPUT: answers };
  const local = await selection();
  for (const name of EVERYTHING) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- the answers come in one file, in this order
    await runScript(["scripts/affected.mjs", name], pullRequest);
  }
  assert.deepEqual(
    (await readFile(answers, "utf8")).trimEnd().split("\n"),
    EVERYTHING.map((name) => {
      const isSelected = local.some((step) => step === name || step.startsWith(`${name} `));
      return `affected=${String(isSelected)}`;
    }),
  );
  const byHand = await runScript(["scripts/test.mjs", "--list"], {
    GITHUB_EVENT_NAME: "workflow_dispatch",
  });
  assert.deepEqual(summarize(/** @type {ListedStep[]} */ (JSON.parse(byHand))), EVERYTHING);
});

await test("an unknown name of a step fails", async () => {
  await assert.rejects(selection(["fixture"]), /no step is named fixture/u);
});

await test("every file of the repository is known to a step or listed with the reason", () => {
  assert.deepEqual(
    files.filter((file) => !isKnown(steps, file)),
    [],
  );
});

await test("every Go step names its package, because without one Go would test the folder it runs in", () => {
  const commands = steps
    .filter(({ name }) => GO_NAMES.includes(name))
    .map(({ command }) => command.at(-1) ?? "");
  assert.ok(commands.length > 0);
  assert.ok(commands.every((argument) => argument.startsWith("./")));
});

await rm(directory, { force: true, recursive: true });
