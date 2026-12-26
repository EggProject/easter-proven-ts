// The disposable repository of tests/affected.test.mjs and tests/run.test.mjs, whose main branch has one commit. It has the scripts, the tests and the npm packages of this one, and a few made-up files in place of the others, so that a change of a document or of a fixture here does not have to run these tests. The selection runs in the test itself, from the scripts of the copy, because a process for each case would cost more than the selection.
import { FILES_ADDRESS, PROJECT_NAME, REPOSITORY_ROOT, SUCCESS } from "#scripts/settings.mjs";
import { appendFile, cp, glob, mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import { git } from "./home-folder-repository.mjs";
import os from "node:os";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { runCaptured } from "#scripts/child-process.mjs";

/**
 * What the lock file and package.json contain.
 * @typedef {Readonly<Record<string, unknown>>} Content
 */

const LOCK_FILE = "package-lock.json";
const PACKAGE_FOLDER = "node_modules/";

// What decides about the selection is copied: the modules, whose imports are followed, and the npm packages.
const COPIED = [LOCK_FILE, "package.json", "scripts/*.mjs", "tests/*.mjs"];
const GO = "packages/plugin/go";
const PREDICATE = `import "example.invalid/${GO}/predicate"\n`;
const TEST_ENVIRONMENT = `import "example.invalid/${GO}/internal/testenvironment"\n`;
const EMBEDDED = "//go:embed binaries.json\n";
/**
 * The made-up files with their content.
 * @type {Readonly<Record<string, string>>}
 */
const MADE_UP = {
  ".agents/skills/clean/SKILL.md": "",
  ".agents/skills/clean/scripts/clean-inventory.mjs": "",
  ".agents/skills/clean/scripts/test/clean-inventory.test.mjs": "",
  ".agents/skills/engineering-principles/SKILL.md": "",
  ".agents/skills/engineering-principles/scripts/test/sync-principles.test.mjs": "",
  ".agents/skills/wiki/scripts/test/wiki-text-lint.test.mjs": "",
  ".agents/skills/wiki/scripts/wiki-text-lint.mjs": "",
  ".github/actions/setup/action.yml": "",
  ".github/workflows/ci.yml": "",
  ".github/workflows/codeql.yml": "",
  ".gitignore": "node_modules\n",
  ".golangci.yml": "",
  ".oxfmtrc.json": "",
  ".oxlintrc.json": "",
  "README.md": "",
  "docs/coverage.md": "",
  "docs/performance.md": "",
  "docs/wiki/Home.md": `[The measurements](${FILES_ADDRESS}docs/performance.md)`,
  "examples/node-cli/example.json": "",
  "examples/node-cli/package-lock.json": "",
  "examples/node-cli/src/cart.ts": "",
  "examples/other/src/main.ts": "",
  [`${GO}/analyze/analyze.go`]: PREDICATE,
  [`${GO}/analyze/analyze_test.go`]: "",
  [`${GO}/diagnostic/diagnostic.go`]: "",
  [`${GO}/analyze/testdata/programs.txt`]: "",
  [`${GO}/diagnostic/diagnostic_test.go`]: "",
  [`${GO}/go.mod`]: "",
  [`${GO}/internal/testenvironment/testenvironment.go`]: "",
  [`${GO}/predicate/predicate_test.go`]: "",
  [`${GO}/predicate/syntax.go`]: "",
  [`${GO}/solvers/binaries.json`]: "",
  [`${GO}/solvers/solvers.go`]: EMBEDDED,
  [`${GO}/solvers/solvers_test.go`]: TEST_ENVIRONMENT,
  "packages/types/index.d.ts": "",
  "scripts/setup.sh": "",
  // Empty, as tests/run.test.mjs below: both start steps here, and with a defect in the selection they would start themselves again without an end.
  "tests/affected.test.mjs": "",
  "tests/fixtures/config-disabled/src/discount.ts": "",
  "tests/fixtures/config-disabled/tsconfig.json": "",
  "tests/fixtures/coverage-calls/src/recursion.ts": "",
  "tests/fixtures/coverage-jsx-and-packages/src/main.tsx":
    'import type { ReactNode } from "react";\n',
  "tests/fixtures/loops-wrong/src/main.ts": 'import type { Script } from "node:vm";\n',
  "tests/fixtures/steel-thread-buggy/src/discount.ts": "",
  "tests/fixtures/steel-thread-buggy/tsconfig.json":
    '{ "compilerOptions": { "types": ["node"] } }\n',
  "tests/run.test.mjs": "",
};

const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-affected-`));
const copied = await Array.fromAsync(glob(COPIED, { cwd: REPOSITORY_ROOT }));
await Promise.all(
  copied.map(async (file) => cp(path.join(REPOSITORY_ROOT, file), path.join(directory, file))),
);
await Promise.all(
  Object.entries(MADE_UP).map(async ([file, content]) => {
    const location = path.join(directory, file);
    await mkdir(path.dirname(location), { recursive: true });
    await writeFile(location, content);
  }),
);
await git(directory, ["init", "--quiet", "--initial-branch=main"]);
await git(directory, ["add", "--all"]);
await git(directory, ["commit", "--quiet", "--message", "base"]);
await git(directory, ["update-ref", "refs/remotes/origin/main", "HEAD"]);

const { select } = /** @type {typeof import("../scripts/affected.mjs")} */ (
  await import(pathToFileURL(path.join(directory, "scripts", "affected.mjs")).href)
);

/**
 * Puts the names of steps together: a name alone stands for all of its steps.
 * @param {readonly { readonly name: string, readonly item: string }[]} selected - The steps.
 * @param {readonly { readonly name: string }[]} steps - Every step.
 * @returns {string[]} The names, sorted.
 */
const summarize = (selected, steps) => {
  const names = [...Map.groupBy(selected, ({ name }) => name)].flatMap(([name, group]) => {
    const { length } = steps.filter((step) => step.name === name);
    return group.length === length ? [name] : group.map(({ item }) => `${name} ${item}`);
  });
  return names.toSorted((first, second) => first.localeCompare(second, "en"));
};

/**
 * What a change of the disposable repository selects.
 * @param {Partial<import("#scripts/affected.mjs").Request>} [request] - What differs from "npm test" without arguments.
 * @returns {Promise<string[]>} The names of the steps.
 */
const selection = async (request = {}) => {
  const { selected, steps } = await select({
    base: "",
    isEverything: false,
    isList: false,
    isTraced: false,
    names: [],
    ...request,
  });
  return summarize(
    selected.map(({ step }) => step),
    steps,
  );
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
 * Writes an empty line at the end of a file of the disposable repository, or makes the file.
 * @param {string} file - The file.
 * @returns {Promise<void>} When it is written.
 */
const write = async (file) => {
  await appendFile(path.join(directory, file), "\n");
};

/**
 * Changes the lock file or package.json of the root.
 * @param {string} file - The file.
 * @param {(content: Content) => Content} change - Returns the new content.
 * @returns {Promise<void>} When it is written.
 */
const changeJson = async (file, change) => {
  const location = path.join(directory, file);
  const content = /** @type {Content} */ (JSON.parse(await readFile(location, "utf8")));
  await writeFile(location, JSON.stringify(change(content)));
};

/**
 * Gives an npm package another version in the lock file, or adds one that nobody needs.
 * @param {string} name - The package.
 * @param {Content} [fields] - Other fields of its entry that change.
 * @returns {Promise<void>} When it is written.
 */
const upgrade = async (name, fields = {}) => {
  await changeJson(LOCK_FILE, (content) => {
    const { packages } = /** @type {{ packages: Readonly<Record<string, object>> }} */ (content);
    const location = `${PACKAGE_FOLDER}${name}`;
    const upgraded = { ...packages[location], ...fields, version: "999.0.0" };
    return { ...content, packages: { ...packages, [location]: upgraded } };
  });
};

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
 * Deletes the disposable repository.
 * @returns {Promise<void>} When it is gone.
 */
const remove = async () => {
  await rm(directory, { force: true, recursive: true });
};

export { changeJson, directory, remove, reset, runScript, selection, summarize, upgrade, write };
