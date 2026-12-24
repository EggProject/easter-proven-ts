// What a step reads, and how it is found for a JavaScript file: its imports and the imports of those. The text of the files is read, because this runs before "npm ci".
import { EMPTY_LENGTH, FIXTURES_PATH, PLUGIN_GO_PATH, REPOSITORY_ROOT } from "./settings.mjs";
import path from "node:path";
import { readFile } from "node:fs/promises";

/**
 * An expression that a path matches or not: a regular expression, by the only part of it that is used.
 * @typedef {{ readonly test: (file: string) => boolean }} FilePattern
 */

/**
 * What a step reads: files, each by its path, by a folder with a slash at its end or by an expression, and npm packages that the root depends on.
 * @typedef {{ readonly files: readonly (string | FilePattern)[], readonly packages: readonly string[] }} Inputs
 */

/**
 * One step: the name that selects it together with others, what tells it apart from those, its command, the folder it runs in, and what it reads. Its surroundings are what it does not read itself: the program that runs it, and how the CI does that. A general step reads files of every kind, so it does not count as the one that knows a file. The parallel steps run side by side. A check is no test: "npm test" runs it only by its name.
 * @typedef {{ readonly name: string, readonly item: string, readonly command: readonly string[], readonly directory: string, readonly inputs: Inputs, readonly surroundings: Inputs, readonly isCheck?: boolean, readonly isGeneral?: boolean, readonly isParallel?: boolean, readonly needsZ3?: boolean, readonly usesZ3?: boolean }} Step
 */

/**
 * A step without its surroundings, which scripts/steps.mjs adds to all of them.
 * @typedef {Omit<Step, "surroundings">} BareStep
 */

const MODULE =
  /^(?:import|\}|export) (?:.*from )?"(?<fixed>[^"]+)";$|\bawait import\("(?<dynamic>[^"]+)"\)/gmu;
const OWN_SCRIPTS = "#scripts/";
// The name of a package is the first part of what is imported, or the first two when it begins with a scope.
const PACKAGE = /^(?<name>(?:@[^/]+\/)?[^./#@][^/]*)/u;
// How a test file runs. The tests of one file run in a process of their own.
const NODE_TEST = [process.execPath, "--test", "--test-reporter=spec"];
const TEST_ENDING = ".test.mjs";

/**
 * The path of a file or a folder from the root of the repository, as Git names it.
 * @param {string} location - The absolute path.
 * @returns {string} The relative one, without a slash at its end.
 */
const inRepository = (location) => path.relative(REPOSITORY_ROOT, location);

// Folders that several steps name, each with the slash at its end that makes it stand for all of its files.
const FIXTURES = `${inRepository(FIXTURES_PATH)}/`;
const PLUGIN_GO = `${inRepository(PLUGIN_GO_PATH)}/`;

/**
 * Reads a file of the repository.
 * @param {string} file - Its path from the root.
 * @returns {Promise<string>} The text; an empty one for a file that does not exist, whose importers are found all the same.
 */
const readText = async (file) => {
  try {
    return await readFile(path.join(REPOSITORY_ROOT, file), "utf8");
  } catch {
    return "";
  }
};

/**
 * Joins what several parts of a step read.
 * @param {readonly Partial<Inputs>[]} parts - The parts.
 * @returns {Inputs} Their files and packages.
 */
const join = (parts) => {
  return {
    files: parts.flatMap(({ files = [] }) => files),
    packages: parts.flatMap(({ packages = [] }) => packages),
  };
};

/**
 * What a JavaScript file imports.
 * @param {string} file - The file.
 * @returns {Promise<{ readonly files: string[], readonly packages: string[] }>} The files of the repository and the npm packages.
 */
const importsOf = async (file) => {
  const text = await readText(file);
  const modules = Array.from(
    text.matchAll(MODULE),
    ({ groups }) => groups?.fixed ?? groups?.dynamic ?? "",
  ).filter((name) => !name.startsWith("node:"));
  const own = modules.filter((name) => /^[.#]/u.test(name));
  const files = own.map((name) => {
    return name.startsWith(OWN_SCRIPTS)
      ? name.replace(OWN_SCRIPTS, "scripts/")
      : path.join(path.dirname(file), name);
  });
  const others = modules.filter((name) => PACKAGE.test(name));
  return { files, packages: others.map((name) => PACKAGE.exec(name)?.groups?.name ?? "") };
};

/**
 * What JavaScript files read by their imports, and by the imports of those.
 * @param {readonly string[]} files - The files.
 * @param {ReadonlySet<string>} [known] - Those that are already read, so their imports are not followed.
 * @returns {Promise<{ readonly files: string[], readonly packages: string[] }>} Every file, the given ones too, and the npm packages.
 */
const moduleInputs = async (files, known = new Set()) => {
  const imports = await Promise.all(files.map(async (file) => importsOf(file)));
  const read = known.union(new Set(files));
  const imported = new Set(imports.flatMap((one) => one.files));
  const added = imported.difference(read);
  const packages = imports.flatMap((one) => one.packages);
  if (added.size === EMPTY_LENGTH) {
    return { files: [...read], packages };
  }
  const rest = await moduleInputs([...added], read);
  return { files: rest.files, packages: [...packages, ...rest.packages] };
};

export { FIXTURES, NODE_TEST, PLUGIN_GO, TEST_ENDING, inRepository, join, moduleInputs, readText };
