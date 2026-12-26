// The steps that run the Go toolchain on each package of the plugin, and what a package is compiled from: its files, those it embeds, and the packages of the plugin it imports. The Go files are read here, because "go list" needs what "npm ci" installs; the trace of a step compares the result with what Go reads (scripts/trace.mjs).
import {
  EMPTY_LENGTH,
  FIXTURES_PATH,
  GO_TEST_TIMEOUT,
  PLUGIN_GO_PATH,
  REPOSITORY_ROOT,
} from "./settings.mjs";
import { join, readText } from "./step-inputs.mjs";
import { currentPlatform } from "./build-solver-packages.mjs";
import path from "node:path";
import { reachable } from "./reachable.mjs";

/**
 * What a step reads.
 * @typedef {import("./step-inputs.mjs").Inputs} Inputs
 */

/**
 * A step without its surroundings.
 * @typedef {import("./step-inputs.mjs").BareStep} BareStep
 */

/**
 * What a Go package needs: the packages of the plugin that it imports, those that only its tests import, the files it embeds, and whether it has tests.
 * @typedef {{ readonly embedded: readonly string[], readonly hasTests: boolean, readonly imports: readonly string[], readonly testImports: readonly string[] }} GoPackage
 */

// The program of these steps: scripts/test.mjs puts the path of the one that npm installs in its place.
const GO = "go";
const GO_SOURCES = path.relative(REPOSITORY_ROOT, PLUGIN_GO_PATH);
const GO_IMPORT = String.raw`"[^"\s]+/${GO_SOURCES}/(?<name>[^"\s]+)"`;
const GO_EMBEDDED = String.raw`^//go:embed (?<patterns>.+)$`;
const GO_TEST_ENDING = "_test.go";
// The files that tell Go where a module begins and what it needs, and the profile it would build the program with. Go looks for them in every folder up to the root, so a new one counts too.
const GO_MODULE_FILES =
  /^(?:packages\/(?:plugin\/(?:go\/(?:.+\/)?)?)?)?(?:go\.(?:mod|sum|work|work\.sum)|default\.pgo)$/u;
// The package of the program itself, in the root of the Go sources.
const PROGRAM_PACKAGE = ".";
const Z3_PACKAGE = `packages/z3-${currentPlatform()}/package.json`;
// Node.js looks for the package of z3 from the package of the plugin.
const Z3_PLACE = ["packages/plugin/package.json", Z3_PACKAGE];

// The fixtures whose programs a Go test analyses one by one (TestEachProgramIsJudgedOnItsOwn).
const JUDGED_FIXTURES = [
  "argument-changes",
  "library-members-replaced-harmlessly",
  "library-runs-by-name",
  "library-runs-hidden-function",
  "library-runs-nothing-harmful",
  "library-runs-project-code",
  "ownership-hidden-calls-wrong",
  "ownership-holders-wrong",
  "ownership-left-early",
  "ownership-library-callbacks",
  "ownership-method-taken",
  "ownership-proxy-traps",
  "ownership-stored-parts",
  "shared-results",
].map((name) => `${path.relative(REPOSITORY_ROOT, path.join(FIXTURES_PATH, name))}/src/`);

/**
 * What the Go tests of a package read besides the Go files. By the convention of Go, the programs in a folder testdata/ belong to the tests beside it.
 * @type {Readonly<Partial<Record<string, readonly string[]>>>}
 */
const TEST_DATA = {
  [PROGRAM_PACKAGE]: Z3_PLACE,
  // The folder tests/go-virtual-project/ is that of a project that the test makes up; it has no files, but the program looks for them.
  analyze: [
    `${GO_SOURCES}/analyze/testdata/`,
    "packages/types/",
    "tests/go-virtual-project/",
    "tests/library-runs/programs.json",
    "tests/wrong-programs/programs.json",
    ...JUDGED_FIXTURES,
    ...Z3_PLACE,
  ],
  diagnostic: ["README.md"],
  predicate: ["packages/types/index.d.ts"],
  smt: Z3_PLACE,
  solvers: Z3_PLACE,
};

/**
 * The npm packages of the root that the programs of the Go tests of a package import; only their types are read.
 * @type {Readonly<Partial<Record<string, readonly string[]>>>}
 */
const TEST_PACKAGES = { analyze: ["@types/react"] };

/**
 * The names that an expression finds in the texts of Go files.
 * @param {readonly string[]} files - The files.
 * @param {string} pattern - The expression, with one named group.
 * @returns {Promise<string[]>} What the group holds, for each match.
 */
const namesIn = async (files, pattern) => {
  const texts = await Promise.all(files.map(async (file) => readText(file)));
  return texts.flatMap((text) => {
    return Array.from(text.matchAll(new RegExp(pattern, "gmu")), ({ groups }) =>
      Object.values(groups ?? {}).join(""),
    );
  });
};

/**
 * Reads a package of the plugin.
 * @param {string} folder - Its folder, from the root of the repository.
 * @param {readonly string[]} files - The Go files in it.
 * @returns {Promise<readonly [string, GoPackage]>} Its name, which is its folder in the Go sources, and what it needs.
 */
const readPackage = async (folder, files) => {
  const own = files.filter((file) => !file.endsWith(GO_TEST_ENDING));
  const testFiles = files.filter((file) => file.endsWith(GO_TEST_ENDING));
  const [imports, testImports, patterns] = await Promise.all([
    namesIn(own, GO_IMPORT),
    namesIn(testFiles, GO_IMPORT),
    namesIn(own, GO_EMBEDDED),
  ]);
  const embedded = patterns.flatMap((names) => names.split(" "));
  const needs = {
    embedded: embedded.map((name) => path.join(folder, name)),
    hasTests: testFiles.length > EMPTY_LENGTH,
    imports,
    testImports,
  };
  return [path.relative(GO_SOURCES, folder) || PROGRAM_PACKAGE, needs];
};

/**
 * Reads the packages of the plugin.
 * @param {readonly string[]} files - The files of the repository.
 * @returns {Promise<ReadonlyMap<string, GoPackage>>} The packages, by their name; the program itself is ".".
 */
const goPackages = async (files) => {
  const sources = files.filter((file) => file.startsWith(`${GO_SOURCES}/`) && file.endsWith(".go"));
  const folders = Map.groupBy(sources, (file) => path.dirname(file));
  return new Map(
    await Promise.all(Array.from(folders, async ([folder, own]) => readPackage(folder, own))),
  );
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
 * What a Go package and its tests are compiled from: its own files and those of the packages it needs, without the tests of these.
 * @param {ReadonlyMap<string, GoPackage>} packages - The packages.
 * @param {string} name - The package.
 * @returns {Inputs["files"]} The files.
 */
const goInputs = (packages, name) => {
  const testImports = packages.get(name)?.testImports ?? [];
  const needed = [
    ...reachable(new Set([name, ...testImports]), (one) => packages.get(one)?.imports ?? []),
  ];
  return [
    GO_MODULE_FILES,
    ...needed.map((one) => goFilesOf(one, String.raw`(?<!_test)\.go`)),
    ...needed.flatMap((one) => packages.get(one)?.embedded ?? []),
    goFilesOf(name, String.raw`_test\.go`),
  ];
};

/**
 * The steps of every package.
 * @param {ReadonlyMap<string, GoPackage>} packages - The packages.
 * @returns {BareStep[]} The steps: go vet for each one, and go test for those that have tests.
 */
const goSteps = (packages) => {
  return Array.from(packages, ([item, { hasTests }]) => {
    const inputs = { files: goInputs(packages, item), packages: ["ttsc"] };
    const data = TEST_DATA[item] ?? [];
    const testPackages = TEST_PACKAGES[item] ?? [];
    const step = { directory: PLUGIN_GO_PATH, isParallel: true, item };
    const vet = { ...step, command: [GO, "vet", `./${item}`], inputs, name: "vet" };
    // Without -count=1 Go answers from its cache of test results. It does not see the files of z3 there, which stand outside of the Go module, so it kept the old result when another z3 stood in their place.
    const run = {
      ...step,
      command: [GO, "test", "-count=1", `-timeout=${GO_TEST_TIMEOUT}`, "-v", `./${item}`],
      inputs: join([inputs, { files: data, packages: testPackages }]),
      name: "go",
      // A test that asks z3 skips itself when there is none, and the others run.
      usesZ3: data.includes(Z3_PACKAGE),
    };
    return hasTests ? [vet, run] : [vet];
  }).flat();
};

export { GO, GO_MODULE_FILES, Z3_PACKAGE, goPackages, goSteps };
