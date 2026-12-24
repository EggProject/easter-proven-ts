// What a test reads because of an import: the modules of a JavaScript file with the npm packages they name, and the files of a Go package with those of the packages it needs. scripts/steps.mjs adds what a test reads in another way. It reads the text of the files, because it runs before "npm ci" brings the Go toolchain; tests/affected.test.mjs compares the Go packages with "go list".
import { EMPTY_LENGTH, PLUGIN_GO_PATH, REPOSITORY_ROOT } from "./settings.mjs";
import path from "node:path";
import { readFile } from "node:fs/promises";

/**
 * What a step reads: files, each by its path or all that match an expression, and npm packages that the root depends on.
 * @typedef {{ readonly files: readonly (string | RegExp)[], readonly packages: readonly string[] }} Inputs
 */

/**
 * What a Go package needs: the packages of the plugin that it imports, those that only its tests import, the files it embeds, and whether it has tests.
 * @typedef {{ readonly embedded: readonly string[], readonly hasTests: boolean, readonly imports: readonly string[], readonly testImports: readonly string[] }} GoPackage
 */

const MODULE =
  /^(?:import|\}|export) (?:.*from )?"(?<fixed>[^"]+)";$|\bawait import\("(?<dynamic>[^"]+)"\)/gmu;
const OWN_SCRIPTS = "#scripts/";
const GO_SOURCES = path.relative(REPOSITORY_ROOT, PLUGIN_GO_PATH);
const GO_IMPORT = new RegExp(String.raw`"[^"\s]+/${GO_SOURCES}/(?<name>[^"\s]+)"`, "gu");
const GO_EMBEDDED = /^\/\/go:embed (?<patterns>.+)$/gmu;
// The files that tell Go where a module begins and what it needs, and the profile it would build the program with. Go looks for them in every folder up to the root.
const GO_MODULE_FILES =
  /^(?:packages\/(?:plugin\/(?:go\/(?:.+\/)?)?)?)?(?:go\.(?:mod|sum|work|work\.sum)|default\.pgo)$/u;
const GO_TEST_FILE = /_test\.go$/u;
// The package of the program itself, in the root of the Go sources.
const PROGRAM_PACKAGE = ".";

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
 * The modules that a JavaScript file imports.
 * @param {string} file - The file.
 * @returns {Promise<Inputs>} The files of the repository and the npm packages.
 */
const importsOf = async (file) => {
  const text = await readText(file);
  const specifiers = Array.from(
    text.matchAll(MODULE),
    ({ groups }) => groups?.fixed ?? groups?.dynamic ?? "",
  ).filter((specifier) => !specifier.startsWith("node:"));
  const own = specifiers.filter((specifier) => /^[.#]/u.test(specifier));
  return {
    files: own.map((specifier) =>
      specifier.startsWith(OWN_SCRIPTS)
        ? specifier.replace(OWN_SCRIPTS, "scripts/")
        : path.join(path.dirname(file), specifier),
    ),
    // The name of a package is its first part, or the first two when it begins with a scope.
    packages: specifiers.flatMap(
      (specifier) => /^(?:@[^/]+\/)?[^./#][^/]*/u.exec(specifier)?.[0] ?? [],
    ),
  };
};

/**
 * What JavaScript files read by their imports, and by the imports of those.
 * @param {readonly string[]} files - The files.
 * @returns {Promise<{ files: string[], packages: string[] }>} Every file, the given ones too, and the npm packages.
 */
const moduleInputs = async (files) => {
  const found = new Set(files);
  /**
   * The packages found so far.
   * @type {Set<string>}
   */
  const packages = new Set();
  // A set also visits what is added while it is read.
  for (const file of found) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- the imports of a file name the next ones
    const imports = await importsOf(file);
    for (const imported of imports.files) {
      found.add(String(imported));
    }
    for (const name of imports.packages) {
      packages.add(name);
    }
  }
  return { files: [...found], packages: [...packages] };
};

/**
 * The names that an expression finds in the texts of Go files.
 * @param {readonly string[]} files - The files.
 * @param {RegExp} pattern - The expression, with one named group.
 * @returns {Promise<string[]>} What the group holds, for each match.
 */
const namesIn = async (files, pattern) => {
  const texts = await Promise.all(files.map(async (file) => readText(file)));
  return texts.flatMap((text) =>
    Array.from(text.matchAll(pattern), ({ groups }) => Object.values(groups ?? {}).join("")),
  );
};

/**
 * Reads the packages of the plugin from the Go files.
 * @param {readonly string[]} repositoryFiles - The files of the repository.
 * @returns {Promise<Map<string, GoPackage>>} The packages, by their folder in the Go sources; the program itself is ".".
 */
const goPackages = async (repositoryFiles) => {
  const sources = repositoryFiles.filter(
    (file) => file.startsWith(`${GO_SOURCES}/`) && file.endsWith(".go"),
  );
  const folders = Map.groupBy(sources, (file) => path.dirname(file));
  const packages = await Promise.all(
    Array.from(folders, async ([folder, files]) => {
      const own = files.filter((file) => !GO_TEST_FILE.test(file));
      const testFiles = files.filter((file) => GO_TEST_FILE.test(file));
      const [imports, testImports, embedded] = await Promise.all([
        namesIn(own, GO_IMPORT),
        namesIn(testFiles, GO_IMPORT),
        namesIn(own, GO_EMBEDDED),
      ]);
      return /** @type {const} */ ([
        path.relative(GO_SOURCES, folder) || PROGRAM_PACKAGE,
        {
          embedded: embedded
            .flatMap((patterns) => patterns.split(" "))
            .map((name) => path.join(folder, name)),
          hasTests: testFiles.length > EMPTY_LENGTH,
          imports,
          testImports,
        },
      ]);
    }),
  );
  return new Map(packages);
};

/**
 * The Go files directly in the folder of a package, by an expression, so that it also names a file that a change deletes.
 * @param {string} name - The package.
 * @param {string} ending - How the names of the files end, as an expression.
 * @returns {RegExp} The expression.
 */
const goFilesOf = (name, ending) =>
  new RegExp(`^${RegExp.escape(path.join(GO_SOURCES, name))}/[^/]+${ending}$`, "u");

/**
 * What a Go package is compiled from: its own files and those of the packages it needs, without the tests of these.
 * @param {ReadonlyMap<string, GoPackage>} packages - The packages.
 * @param {string} name - The package.
 * @param {{ readonly hasTests: boolean }} options - Whether its tests are compiled too.
 * @returns {(string | RegExp)[]} The files.
 */
const goInputs = (packages, name, { hasTests }) => {
  const needed = new Set([name, ...(hasTests ? (packages.get(name)?.testImports ?? []) : [])]);
  // A set also visits what is added while it is read.
  for (const current of needed) {
    for (const imported of packages.get(current)?.imports ?? []) {
      needed.add(imported);
    }
  }
  return [
    GO_MODULE_FILES,
    ...[...needed].map((current) => goFilesOf(current, String.raw`(?<!_test)\.go`)),
    ...[...needed].flatMap((current) => packages.get(current)?.embedded ?? []),
    ...(hasTests ? [goFilesOf(name, String.raw`_test\.go`)] : []),
  ];
};

export { GO_SOURCES, PROGRAM_PACKAGE, goInputs, goPackages, moduleInputs, readText };
