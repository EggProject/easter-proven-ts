// Compiles and runs the programs of tests/language-programs.mjs, and has the plugin check them.
import {
  EMPTY_LENGTH,
  PLUGIN_GO_PATH,
  PROJECT_NAME,
  REPOSITORY_ROOT,
  SUCCESS,
} from "#scripts/settings.mjs";
import { bundledGo, writeGoWork } from "#scripts/go-environment.mjs";
import { mkdir, mkdtemp, readFile, rm, symlink, writeFile } from "node:fs/promises";
import { COMMON } from "./language-expressions.mjs";
import os from "node:os";
import path from "node:path";
import { pathToFileURL } from "node:url";
import { runCaptured } from "#scripts/child-process.mjs";
import { running } from "./language-programs.mjs";
import v8 from "node:v8";

/**
 * A program.
 * @typedef {import("./language-programs.mjs").Program} Program
 */

const COMPILER = path.join(REPOSITORY_ROOT, "node_modules/typescript/bin/tsc");
const CONTRACT_TYPES = path.join(REPOSITORY_ROOT, "packages/types");
const DIAGNOSTIC = /^\S*?src\/(?<index>\d+)\/\S+?\(\d+,\d+\): error (?<message>.*)$/gmu;
const ELEMENT = /\ba: (?<kind>\w+) \} interface/u;
const READER = "read.ts";
const ONLY_FIRST = 1;

// The engine has "import defer" only behind this flag.
v8.setFlagsFromString("--js-defer-import-eval");

/**
 * Runs something in a new folder and removes the folder.
 * @template Result - What it gives.
 * @param {(directory: string) => Promise<Result>} work - What to do with the folder.
 * @returns {Promise<Result>} What it gives back.
 */
const inFolder = async (work) => {
  const directory = await mkdtemp(path.join(os.tmpdir(), `${PROJECT_NAME}-language-`));
  try {
    return await work(directory);
  } finally {
    await rm(directory, { force: true, recursive: true });
  }
};

/**
 * What a program gives back: the number, or why there is none.
 * @param {string} file - Its compiled module.
 * @returns {Promise<unknown>} The value, or the text of the error.
 */
const valueOf = async (file) => {
  // Without this, a program that never calls the function whose parameter has a condition gives back what the one before it has left (KEEPS in tests/language-programs.mjs).
  Reflect.deleteProperty(globalThis, "given");
  try {
    const compiled = /** @type {{ readonly use: () => unknown }} */ (
      await import(pathToFileURL(file).href)
    );
    return await compiled.use();
  } catch (error) {
    return String(error);
  }
};

/**
 * Writes a project with a folder for each program.
 * @param {string} directory - The folder of the project.
 * @param {readonly Program[]} programs - The programs.
 * @param {string} modules - The kind of their modules.
 * @returns {Promise<void>} When everything is written.
 */
const writeProject = async (directory, programs, modules) => {
  const packages = path.join(directory, "node_modules/@easter-proven-ts");
  await mkdir(packages, { recursive: true });
  const configuration = `{ "compilerOptions": { "allowJs": true, "checkJs": true, "jsx": "react", "lib": ["ESNext", "DOM"], "module": "${modules}", "moduleResolution": "bundler", "outDir": "out", "rootDir": "src", "skipLibCheck": true, "strict": true, "target": "ES2022", "types": [] }, "include": ["src"] }`;
  const type = modules === COMMON ? COMMON : "module";
  await Promise.all([
    symlink(CONTRACT_TYPES, path.join(packages, "types"), "dir"),
    writeFile(path.join(directory, "tsconfig.json"), configuration),
    writeFile(path.join(directory, "package.json"), JSON.stringify({ type })),
    ...programs.map(async ({ files }, index) => {
      const folder = path.join(directory, "src", String(index));
      await mkdir(folder, { recursive: true });
      const texts = Object.entries(running(files));
      await Promise.all(
        texts.map(async ([name, text]) => {
          await writeFile(path.join(folder, name), text);
        }),
      );
    }),
  ]);
};

/**
 * Compiles a project.
 * @param {string} directory - Its folder.
 * @returns {Promise<ReadonlyMap<number, string>>} An error for each program that has one, by the number of its folder.
 */
const compile = async (directory) => {
  const { output } = await runCaptured(process.execPath, [COMPILER, "--project", directory], {
    directory,
  });
  return new Map(
    output
      .matchAll(DIAGNOSTIC)
      .map(({ groups: { index = "", message = "" } = {} }) => [Number(index), message]),
  );
};

/**
 * Compiles a project until no program that is left has an error: the compiler looks at no type while the syntax of one program is wrong. The programs with an error go.
 * @param {string} directory - Its folder.
 * @returns {Promise<ReadonlyMap<number, string>>} An error for each program that has one, by the number of its folder.
 */
const compileAll = async (directory) => {
  const errors = await compile(directory);
  if (errors.size === EMPTY_LENGTH) {
    return errors;
  }
  const folders = errors.keys().map((index) => path.join(directory, "src", String(index)));
  await Promise.all(folders.map(async (folder) => rm(folder, { recursive: true })));
  const others = await compileAll(directory);
  return new Map(Iterator.concat(errors, others));
};

/**
 * Compiles programs of one kind together, which takes a hundredth of the time of a project for each, and runs them one after the other.
 * @param {readonly Program[]} programs - The programs.
 * @param {string} modules - The kind of their modules.
 * @returns {Promise<readonly unknown[]>} What each gives back: a number, or the text of an error.
 */
const runTogether = async (programs, modules) => {
  const values = await inFolder(async (directory) => {
    await writeProject(directory, programs, modules);
    const errors = await compileAll(directory);
    const found = [];
    for (const [index, { files }] of programs.entries()) {
      const name = Object.hasOwn(files, READER) ? "read.js" : "main.js";
      const file = path.join(directory, "out", String(index), name);
      // oxlint-disable-next-line eslint/no-await-in-loop -- a program reads what the one before has written into the global object
      found.push(errors.has(index) ? errors.get(index) : await valueOf(file));
    }
    return found;
  });
  return values;
};

/**
 * Compiles and runs programs.
 * @param {readonly Program[]} programs - The programs.
 * @returns {Promise<ReadonlyMap<Program, unknown>>} What each gives back: a number, or the text of an error.
 */
const run = async (programs) => {
  // Two programs that declare the same JSX types differently cannot be compiled together.
  const groups = Map.groupBy(programs, ({ files, modules }) => {
    const [, kind = ""] = ELEMENT.exec(files["main.tsx"] ?? "") ?? [];
    return `${modules} ${kind}`;
  });
  const results = /** @type {Map<Program, unknown>} */ (new Map());
  for (const [key, group] of groups) {
    const [modules = ""] = key.split(" ", ONLY_FIRST);
    // oxlint-disable-next-line eslint/no-await-in-loop -- the programs of all groups write into the same global object
    const values = await runTogether(group, modules);
    for (const [index, program] of group.entries()) {
      results.set(program, values[index]);
    }
  }
  return results;
};

/**
 * Has the plugin check the programs of a file (packages/plugin/go/analyze/languageprograms_test.go).
 * @param {string} file - The file.
 * @returns {Promise<readonly (readonly string[] | null)[]>} The messages for each program, or null when there is none.
 * @throws {Error} When the plugin does not check all of them.
 */
const checkFile = async (file) => {
  const environment = { ...process.env, GOWORK: await writeGoWork(), LANGUAGE_PROGRAMS: file };
  const { output, status } = await runCaptured(
    await bundledGo(),
    // The matrices of pairs take more than an hour, so there is no limit here. In the CI the job has one.
    ["test", "-count=1", "-timeout=0", "-run=^TestLanguagePrograms$", "./analyze"],
    { directory: PLUGIN_GO_PATH, environment },
  );
  if (status !== SUCCESS) {
    throw new Error(`the plugin did not check the programs:\n${output}`);
  }
  const text = await readFile(`${file}.messages`, "utf8");
  return /** @type {readonly (readonly string[] | null)[]} */ (JSON.parse(text));
};

/**
 * Has the plugin check programs, each as a project of its own.
 * @param {readonly Program[]} programs - The programs.
 * @returns {Promise<ReadonlyMap<Program, readonly string[]>>} The messages for each.
 */
const check = async (programs) => {
  const messages = await inFolder(async (directory) => {
    const file = path.join(directory, "programs.json");
    const checked = programs.map(({ files, modules }) => {
      const seen = Object.entries(files).filter(([name]) => name !== READER);
      return { files: Object.fromEntries(seen), modules };
    });
    await writeFile(file, JSON.stringify(checked));
    const found = await checkFile(file);
    return found;
  });
  return new Map(programs.map((program, index) => [program, messages[index] ?? []]));
};

export { check, run };
