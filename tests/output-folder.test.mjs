// The options of ttsc on the command line decide where the JavaScript of a project is written, and a program looks for its packages and its data from there. The plugin has to analyse the project with these options, not with those of tsconfig.json.
import { NODE_MODULES_PATH, PLUGIN_CACHE_PATH, PROJECT_NAME } from "#scripts/settings.mjs";
import { hasCrash, parseDiagnostics, runTtsc } from "#scripts/ttsc-diagnostics.mjs";
import { mkdir, mkdtemp, rm, symlink, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";

// The configuration writes nothing. The folder built has JavaScript with the name of the data file, and beside server/out stands a package of the project whose types come from an installed one.
const FILES = {
  "built/shop.data.js": 'exports.title = "wrong";\n',
  "node_modules/@types/shop/index.d.ts": "export declare const count: number;\n",
  "node_modules/shop/index.js": "exports.count = 1;\n",
  "own/shop/index.js": 'exports.count = "wrong";\n',
  "own/shop/package.json": '{ "name": "shop" }',
  "src/main.ts":
    'import { count } from "shop";\nimport { title } from "./shop.data";\nexport const label: string = title + String(count);\n',
  "src/shop.d.data.ts": "export declare const title: string;\n",
  "src/shop.data": "",
  "tsconfig.json": `{
    "compilerOptions": {
      "target": "ES2022",
      "module": "commonjs",
      "strict": true,
      "allowArbitraryExtensions": true,
      "noEmit": true,
      "rootDir": "src",
      "outDir": "built",
      "plugins": [{ "transform": "@easter-proven-ts/plugin" }]
    },
    "include": ["src"]
  }`,
};

/**
 * Makes a symbolic link to a directory, and the directories above the link.
 * @param {string} linked - The directory.
 * @param {string} link - The link.
 */
const writeLink = async (linked, link) => {
  await mkdir(path.dirname(link), { recursive: true });
  await symlink(linked, link, "dir");
};

/**
 * Writes the project into a directory.
 * @param {string} directory - The directory.
 */
const writeProject = async (directory) => {
  await Promise.all(
    Object.entries(FILES).map(async ([name, text]) => {
      const file = path.join(directory, name);
      await mkdir(path.dirname(file), { recursive: true });
      await writeFile(file, text);
    }),
  );
  await writeLink(
    path.join(directory, "own", "shop"),
    path.join(directory, "server", "node_modules", "shop"),
  );
  await Promise.all(
    [`@${PROJECT_NAME}`, "typescript"].map(async (name) => {
      await writeLink(
        path.join(NODE_MODULES_PATH, name),
        path.join(directory, "node_modules", name),
      );
    }),
  );
};

/**
 * Runs ttsc in a new project and returns what it prints.
 * @param {readonly string[]} command - The command and its options.
 * @returns {Promise<string[]>} The code, the line and the text of each diagnostic.
 */
const messagesOf = async (command) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-output-`));
  try {
    await writeProject(directory);
    // The project has a node_modules of its own, and without the shared cache ttsc would build the plugin again in it.
    const { output } = await runTtsc(
      [...command, "--cwd", directory, "--cache-dir", PLUGIN_CACHE_PATH],
      directory,
    );
    // A crash prints no diagnostic, like a project without an error.
    assert.ok(!hasCrash(output), output);
    return parseDiagnostics(output).map(
      ({ code, line, text }) => `${code} in line ${String(line)}: ${text}`,
    );
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

for (const command of [["check"], ["build"], ["build", "--emit", "--outDir", "other"]]) {
  // oxlint-disable-next-line eslint/no-await-in-loop -- each test runs ttsc with all processors
  await test(`ttsc ${command.join(" ")} writes to no folder with other JavaScript`, async () => {
    assert.deepEqual(await messagesOf(command), []);
  });
}

await test("ttsc build --emit writes in spite of noEmit, beside JavaScript with the name of the data", async () => {
  const [message = "", ...more] = await messagesOf(["build", "--emit"]);
  assert.deepEqual(more, []);
  assert.match(message, /^CP200 in line 2: /u);
  assert.match(message, /remove built\/shop\.data\.js/u);
});

await test("ttsc build --emit --outDir writes beside a package of the project", async () => {
  const [message = "", ...more] = await messagesOf(["build", "--emit", "--outDir", "server/out"]);
  assert.deepEqual(more, []);
  assert.match(message, /^CP900 in line 1: .*own\/shop is JavaScript that this import runs/u);
});
