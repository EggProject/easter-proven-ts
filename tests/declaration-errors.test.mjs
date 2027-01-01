// TypeScript finds an error of a declaration file only while it makes the file, or with noEmit. ttsc check makes none, so the plugin has to ask for these errors: it must report every one that ttsc check reports without the plugin.
import { NODE_MODULES_PATH, PLUGIN_CACHE_PATH, PROJECT_NAME, SUCCESS } from "#scripts/settings.mjs";
import { hasCrash, runTtsc } from "#scripts/ttsc-diagnostics.mjs";
import { mkdir, mkdtemp, readFile, readdir, rm, symlink, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

// The class has a private member and no name, and the type of the constant comes from a package that only another package can import. The plugin writes a runtime check in front of the class, in the same line.
const PACKAGE = '{ "version": "1.0.0", "types": "index.d.ts" }';
const FILES = {
  "node_modules/market/index.d.ts":
    'import type { Shape } from "inner";\nexport declare const value: Shape;\n',
  "node_modules/market/node_modules/inner/index.d.ts":
    "export interface Shape {\n  readonly size: number;\n}\n",
  "node_modules/market/node_modules/inner/package.json": PACKAGE,
  "node_modules/market/package.json": PACKAGE,
  "src/main.ts": `import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
import { value } from "market";
export const shown = value;
export function price(amount: PositiveOrZeroNumber): PositiveOrZeroNumber { return amount; } export const Counter = class { private count = 0; };
`,
};
const PLUGINS = [{ transform: `@${PROJECT_NAME}/plugin` }];
const UNPROVEN = {
  "src/unproven.ts": `import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function smaller(amount: number): PositiveOrZeroNumber { return amount - 1; }
`,
};
// The exit code of a run that has found errors.
const ERRORS = 2;
const UNNAMED_CLASS = "src/main.ts:4:107 - error TS4094";
const UNNAMED_TYPES = ["src/main.ts:3:14 - error TS2883", UNNAMED_CLASS];
const MISSING_ANNOTATIONS = [
  "src/main.ts:3:14 - error TS2883",
  "src/main.ts:3:14 - error TS9010",
  UNNAMED_CLASS,
  "src/main.ts:4:117 - error TS9022",
];

/**
 * The options of one project.
 * @typedef {Readonly<Record<string, boolean>>} ProjectOptions
 */

/**
 * One project: the text of each file, and what its configuration states.
 * @typedef {{ readonly files: Readonly<Record<string, string>>, readonly options: ProjectOptions, readonly plugins: readonly Readonly<{ transform: string }>[] }} Project
 */

/**
 * An error that stands in a project beside those of its declaration files: the file with it, and what else is reported.
 * @typedef {{ readonly commands: readonly (readonly string[])[], readonly name: string, readonly options: ProjectOptions, readonly others: readonly string[], readonly text: string, readonly written: string }} OtherError
 */

/**
 * The projects, and the codes that TypeScript reports for each.
 * @type {readonly { readonly options: ProjectOptions, readonly expected: readonly string[] }[]}
 */
const PROJECTS = [
  { expected: UNNAMED_TYPES, options: { declaration: true } },
  { expected: UNNAMED_TYPES, options: { declaration: true, noEmit: true } },
  { expected: UNNAMED_TYPES, options: { composite: true } },
  { expected: UNNAMED_TYPES, options: { declaration: true, noEmitOnError: true } },
  {
    expected: MISSING_ANNOTATIONS,
    options: { declaration: true, isolatedDeclarations: true },
  },
  { expected: [], options: { declaration: false } },
];

/**
 * Writes the project into a directory.
 * @param {string} directory - The directory.
 * @param {Project} project - The project.
 */
const writeProject = async (directory, { files, options, plugins }) => {
  await Promise.all(
    Object.entries(files).map(async ([name, text]) => {
      const file = path.join(directory, name);
      await mkdir(path.dirname(file), { recursive: true });
      await writeFile(file, text);
    }),
  );
  await writeFile(
    path.join(directory, "tsconfig.json"),
    JSON.stringify({
      compilerOptions: {
        module: "esnext",
        moduleResolution: "bundler",
        strict: true,
        target: "ES2022",
        ...options,
        plugins,
      },
      include: ["src"],
    }),
  );
  await Promise.all(
    [`@${PROJECT_NAME}`, "typescript"].map(async (name) => {
      await symlink(
        path.join(NODE_MODULES_PATH, name),
        path.join(directory, "node_modules", name),
        "dir",
      );
    }),
  );
};

/**
 * Reads the declaration file of the main file of a project.
 * @param {string} directory - The directory of the project.
 * @returns {Promise<string>} The text, empty when there is no such file.
 */
const declarationOf = async (directory) => {
  const written = await readdir(path.join(directory, "src"));
  return written.includes("main.d.ts")
    ? readFile(path.join(directory, "src/main.d.ts"), "utf8")
    : "";
};

/**
 * Runs ttsc in a new project.
 * @param {readonly string[]} command - The command and its options.
 * @param {Project} project - The project.
 * @returns {Promise<{ readonly declaration: string, readonly status: number, readonly output: string, readonly places: readonly string[] }>} The declaration file of the main file, empty when there is none, the exit code, what ttsc prints, and the place and the code of each error.
 */
const resultOf = async (command, project) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-declaration-`));
  try {
    await writeProject(directory, project);
    const { output, status } = await runTtsc(
      [...command, "--cwd", directory, "--cache-dir", PLUGIN_CACHE_PATH],
      directory,
    );
    // The plugin can print the right errors and crash after them.
    assert.ok(!hasCrash(output), output);
    // Without the plugin ttsc prints "src/main.ts(3,14): error TS2883", because its output is no terminal.
    const header =
      /^(?<file>src\/[^\s(:]+)[(:](?<line>\d+)[,:](?<column>\d+)(?:\):| -) error (?<code>TS\d+)/gmu;
    const places = output
      .matchAll(header)
      .map(([, file, line, column, code]) => `${file}:${line}:${column} - error ${code}`)
      .toArray();
    return { declaration: await declarationOf(directory), output, places, status };
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

for (const { expected, options } of PROJECTS) {
  // oxlint-disable-next-line eslint/no-await-in-loop -- each test runs ttsc with all processors
  await test(`ttsc check reports the errors of declaration files with ${JSON.stringify(options)}`, async () => {
    const withoutPlugin = await resultOf(["check"], { files: FILES, options, plugins: [] });
    const project = { files: FILES, options, plugins: PLUGINS };
    assert.deepEqual(withoutPlugin.places, expected);
    for (const command of [["check"], ["build", "--emit"]]) {
      // oxlint-disable-next-line eslint/no-await-in-loop -- each run of ttsc uses all processors
      const { output, places, status } = await resultOf(command, project);
      assert.deepEqual({ places, status }, { places: expected, status: withoutPlugin.status });
      // Below this error TypeScript suggests a repair.
      assert.equal(
        output.includes("Add a type annotation to the variable Counter."),
        expected.includes(UNNAMED_CLASS),
      );
    }
  });
}

for (const command of [["check"], ["build"], ["build", "--emit"]]) {
  // oxlint-disable-next-line eslint/no-await-in-loop -- each test runs ttsc with all processors
  await test(`ttsc ${command.join(" ")} reports them beside an error of the plugin`, async () => {
    const files = { ...FILES, ...UNPROVEN };
    const { places } = await resultOf(command, {
      files,
      options: { declaration: true },
      plugins: PLUGINS,
    });
    assert.deepEqual(places, [...UNNAMED_TYPES, "src/unproven.ts:2:72 - error TS100"]);
  });
}

/**
 * What TypeScript has found or stopped at before must not decide whether these errors are reported, where, and with the suggested repair.
 * @type {readonly OtherError[]}
 */
const OTHER_ERRORS = [
  {
    commands: [["check"], ["build", "--emit"]],
    name: "an error that a comment hides",
    options: { declaration: true },
    others: ["src/hidden.ts:2:7 - error TS2322", "src/hidden.ts:2:23 - error TS200"],
    text: '// @ts-ignore\nconst wrong: number = "text";\nexport const right = wrong;\n',
    written: "src/hidden.ts",
  },
  {
    commands: [["check"], ["build"]],
    name: "a harmless error that a comment hides, without an emit",
    options: { declaration: true, noEmit: true, noUnusedParameters: true },
    others: [],
    text: "// @ts-ignore\nexport function right(unused: number): number { return 1; }\n",
    written: "src/hidden.ts",
  },
  {
    commands: [["check"], ["build", "--emit"]],
    name: "an error of a package that noCheck hides",
    options: { declaration: true, noCheck: true, noEmitOnError: true },
    others: [],
    text: "export interface Shape {\n  readonly size: number;\n}\nexport declare const wrong: Missing;\n",
    written: "node_modules/market/node_modules/inner/index.d.ts",
  },
];

for (const { commands, name, options, others, text, written } of OTHER_ERRORS) {
  const project = { files: { ...FILES, [written]: text }, options, plugins: PLUGINS };
  for (const command of commands) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- each test runs ttsc with all processors
    await test(`ttsc ${command.join(" ")} reports them beside ${name}`, async () => {
      const { output, places, status } = await resultOf(command, project);
      assert.deepEqual(
        { places, status },
        { places: [...others, ...UNNAMED_TYPES], status: ERRORS },
      );
      assert.match(output, /Add a type annotation to the variable Counter\./u);
    });
  }
}

await test("ttsc build reports a file that it cannot write beside them", async () => {
  // A folder has the name of the file.
  const files = { ...FILES, "src/main.js/kept.txt": "" };
  const { output, places } = await resultOf(["build", "--emit"], {
    files,
    options: { declaration: true },
    plugins: PLUGINS,
  });
  assert.deepEqual(places, UNNAMED_TYPES);
  assert.match(output, /error TS5033: Could not write file '[^']*main\.js'/u);
});

await test("a declaration file repeats a computed key without the check before it", async () => {
  const text = `export function keyOf(price: number): "price" { return price > 0 ? "price" : "price"; }
export function priceOf(count: number, { [keyOf(count)]: kept }: { readonly price: number }): number { return count > 0 ? kept : count; }
export class Priced { constructor(count: number, { [keyOf(1)]: kept }: { readonly price: number }) { priceOf(count, { price: kept }); } }
`;
  const project = { files: { ...FILES, "src/main.ts": text }, options: { declaration: true } };
  const withoutPlugin = await resultOf(["build", "--emit"], { ...project, plugins: [] });
  const { declaration, output, status } = await resultOf(["build", "--emit"], {
    ...project,
    plugins: PLUGINS,
  });
  assert.equal(status, SUCCESS, output);
  assert.match(declaration, /\[keyOf\(count\)\]: kept/u);
  assert.equal(declaration, withoutPlugin.declaration);
});
