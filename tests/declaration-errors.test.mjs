// TypeScript finds an error of a declaration file only while it makes the file, or with noEmit. ttsc check makes none, so the plugin has to ask for these errors: it must report every one that ttsc check reports without the plugin.
import { NODE_MODULES_PATH, PLUGIN_CACHE_PATH, PROJECT_NAME } from "#scripts/settings.mjs";
import { mkdir, mkdtemp, rm, symlink, writeFile } from "node:fs/promises";
import { parseDiagnostics, runTtsc } from "#scripts/ttsc-diagnostics.mjs";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

// The class has a private member and no name, and the type of the constant comes from a package that only another package can import.
const PACKAGE = '{ "version": "1.0.0", "types": "index.d.ts" }';
const FILES = {
  "node_modules/market/index.d.ts":
    'import type { Shape } from "inner";\nexport declare const value: Shape;\n',
  "node_modules/market/node_modules/inner/index.d.ts":
    "export interface Shape {\n  readonly size: number;\n}\n",
  "node_modules/market/node_modules/inner/package.json": PACKAGE,
  "node_modules/market/package.json": PACKAGE,
  "src/main.ts": `import { value } from "market";
export const shown = value;
export const Counter = class {
  private readonly count: number = 0;
};
`,
};
const PLUGINS = [{ transform: `@${PROJECT_NAME}/plugin` }];
const UNNAMED_TYPES = ["TS2883", "TS4094"];
const MISSING_ANNOTATIONS = ["TS2883", "TS4094", "TS9010", "TS9022"];

/**
 * The options of one project.
 * @typedef {Readonly<Record<string, boolean>>} ProjectOptions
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
 * @param {ProjectOptions} options - The options of the project.
 * @param {readonly Readonly<{ transform: string }>[]} plugins - The plugins of the project.
 */
const writeProject = async (directory, options, plugins) => {
  await Promise.all(
    Object.entries(FILES).map(async ([name, text]) => {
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
 * Runs ttsc in a new project.
 * @param {readonly string[]} command - The command and its options.
 * @param {ProjectOptions} options - The options of the project.
 * @param {readonly Readonly<{ transform: string }>[]} plugins - The plugins of the project.
 * @returns {Promise<{ readonly status: number | null, readonly codes: readonly string[] }>} The exit code, and the code of each diagnostic.
 */
const resultOf = async (command, options, plugins) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-declaration-`));
  try {
    await writeProject(directory, options, plugins);
    const { output, status } = await runTtsc(
      [...command, "--cwd", directory, "--cache-dir", PLUGIN_CACHE_PATH],
      directory,
    );
    return {
      codes: parseDiagnostics(output)
        .map(({ code }) => code)
        .toSorted((first, second) => first.localeCompare(second)),
      status,
    };
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

for (const { expected, options } of PROJECTS) {
  // oxlint-disable-next-line eslint/no-await-in-loop -- each test runs ttsc with all processors
  await test(`ttsc check reports the errors of declaration files with ${JSON.stringify(options)}`, async () => {
    const withoutPlugin = await resultOf(["check"], options, []);
    assert.deepEqual(withoutPlugin.codes, expected);
    assert.deepEqual(await resultOf(["check"], options, PLUGINS), withoutPlugin);
    assert.deepEqual(await resultOf(["build", "--emit"], options, PLUGINS), withoutPlugin);
  });
}
