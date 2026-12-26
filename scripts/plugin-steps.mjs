// The steps that run the plugin: one for each fixture, for each case of the renaming test and for each example, the test of the output folder and the test of the bundled solver, each with what it reads.
import { FIXTURES, NODE_TEST, TEST_ENDING, join, moduleInputs, readText } from "./step-inputs.mjs";
import { KNOWN_HOLE_PREFIX, REPOSITORY_ROOT, TESTS_PATH } from "./settings.mjs";
import path from "node:path";
import { pathToFileURL } from "node:url";

/**
 * What a step reads.
 * @typedef {import("./step-inputs.mjs").Inputs} Inputs
 */

/**
 * A step without its surroundings.
 * @typedef {import("./step-inputs.mjs").BareStep} BareStep
 */

/**
 * What these steps are made from: the files of the repository, what the plugin is built from, and the npm packages that the root depends on.
 * @typedef {{ readonly files: readonly string[], readonly plugin: Inputs, readonly dependencies: readonly string[] }} Sources
 */

/**
 * One test of a test file: the name and the item of its step, its title, and what it reads besides the plugin and the test file.
 * @typedef {{ readonly name: string, readonly item: string, readonly title: string, readonly inputs: Partial<Inputs> }} OneTest
 */

const EXAMPLES = "examples/";
const LIBRARY_FOLDER = "packages/types/";
const SOLVER = "solver";
// The test reads the description of every example before it runs the one that it was asked for.
const DESCRIPTIONS = /^examples\/[^/]+\/example\.json$/u;
// Where Vite looks for the settings of TypeScript and of PostCSS above the folder of a project.
const ABOVE_VITE = [
  "tsconfig.json",
  /^examples\/[jt]sconfig\.json$/u,
  /^(?:examples\/)?(?:\.postcssrc|postcss\.config)(?:\.|$)/u,
];

/**
 * What an example reads besides its own folder and the plugin.
 * @type {Readonly<Record<string, Inputs["files"]>>}
 */
const EXAMPLE_DATA = {
  // Next.js also looks for the settings of Browserslist in the folders above.
  nextjs: [/^examples\/\.?browserslist(?:rc)?$/u],
  "react-vite": ABOVE_VITE,
  "vanilla-vite": ABOVE_VITE,
};
/**
 * What a fixture reads besides its own folder and the plugin.
 * @type {Readonly<Record<string, Inputs["files"]>>}
 */
const FIXTURE_DATA = {
  // Its moduleSuffixes make TypeScript look for the declarations of the library under a second name.
  [`${KNOWN_HOLE_PREFIX}silent-resolution-modules`]: [
    /^packages\/types\/(?:index|internal)\.fake\.(?:d\.)?tsx?$/u,
  ],
};
// What the renaming test copies of a fixture.
const RENAMED_FILES = ["src/main.ts", "tsconfig.json"];

/**
 * The step that runs one test of a test file.
 * @param {OneTest} selected - The test.
 * @param {Inputs} plugin - What the plugin is built from.
 * @returns {Promise<BareStep>} The step.
 */
const oneTest = async ({ inputs, item, name, title }, plugin) => {
  const file = `tests/${name}${TEST_ENDING}`;
  return {
    command: [...NODE_TEST, `--test-name-pattern=^${title}$`, file],
    directory: REPOSITORY_ROOT,
    inputs: join([plugin, await moduleInputs([file]), inputs]),
    // A case of the renaming test compiles several copies side by side itself.
    isParallel: name !== "renaming" && name !== SOLVER,
    item,
    name,
    needsZ3: true,
  };
};

/**
 * The names of the folders in a folder, by the files of the repository.
 * @param {readonly string[]} files - The files.
 * @param {string} folder - The folder, with a slash at its end.
 * @returns {string[]} The names, each once.
 */
const foldersIn = (files, folder) => {
  const inside = files.filter((file) => file.startsWith(folder));
  const paths = inside.map((file) => file.slice(folder.length));
  const nested = paths.filter((file) => file.includes("/"));
  return [...new Set(nested.map((file) => file.replace(/\/.*$/u, "")))];
};

/**
 * The packages of the root that the files of a fixture name, with the packages that hold their types.
 * @param {readonly string[]} files - The files of the fixture.
 * @param {readonly string[]} dependencies - The packages that the root depends on.
 * @returns {Promise<string[]>} Their names.
 */
const packagesImportedIn = async (files, dependencies) => {
  const texts = await Promise.all(files.map(async (file) => readText(file)));
  return dependencies.filter((dependency) => {
    // The types: tsconfig.json and an import name those of a package by the package, and those of Node.js by "node", which is no package.
    const name = dependency.replace(/^@types\//u, "");
    // The name in any quotation marks, alone or with a file or a module after it: no formatter changes a fixture, and tsconfig.json can name a package too.
    const quoted = new RegExp(`["'\`]${RegExp.escape(name)}["'\`/:]`, "u");
    return texts.some((text) => quoted.test(text));
  });
};

/**
 * The step of a fixture.
 * @param {string} item - The name of the fixture.
 * @param {Sources} sources - What the steps are made from.
 * @returns {Promise<BareStep>} The step.
 */
const fixtureStep = async (item, { dependencies, files, plugin }) => {
  const folder = `${FIXTURES}${item}/`;
  const own = files.filter((file) => file.startsWith(folder));
  const packages = await packagesImportedIn(own, dependencies);
  const inputs = { files: [folder, ...(FIXTURE_DATA[item] ?? [])], packages };
  return oneTest({ inputs, item, name: "fixtures", title: `fixture ${item}` }, plugin);
};

/**
 * The fixtures of the renaming test. Its cases are data of that test alone, so they are read here without an import that would make them a part of the runner.
 * @returns {Promise<string[]>} Their names.
 */
const renamedFixtures = async () => {
  const location = pathToFileURL(path.join(TESTS_PATH, "renaming-cases.mjs")).href;
  const { renamingCases } = /** @type {typeof import("../tests/renaming-cases.mjs")} */ (
    await import(location)
  );
  return renamingCases.map(({ fixture }) => fixture);
};

/**
 * The step of a case of the renaming test.
 * @param {string} item - The name of the fixture that the case renames.
 * @param {Sources} sources - What the steps are made from.
 * @returns {Promise<BareStep>} The step.
 */
const renamingStep = async (item, { plugin }) => {
  const inputs = { files: RENAMED_FILES.map((file) => `${FIXTURES}${item}/${file}`) };
  return oneTest({ inputs, item, name: "renaming", title: `${item} .*` }, plugin);
};

/**
 * The step of an example.
 * @param {string} item - The name of the example.
 * @param {Sources} sources - What the steps are made from.
 * @returns {Promise<BareStep>} The step.
 */
const exampleStep = async (item, { plugin }) => {
  const files = [
    `${EXAMPLES}${item}/`,
    DESCRIPTIONS,
    // The program npm installs the library as a link to its folder.
    LIBRARY_FOLDER,
    ...(EXAMPLE_DATA[item] ?? []),
  ];
  const inputs = { files };
  // An example has a ttsc and a TypeScript of its own, by its lock file.
  const built = { files: plugin.files, packages: [] };
  return oneTest({ inputs, item, name: "examples", title: `example ${item}` }, built);
};

/**
 * The step that runs the whole test of the bundled solver.
 * @param {Sources} sources - What the steps are made from.
 * @returns {Promise<BareStep>} The step.
 */
const solverStep = async ({ plugin }) => {
  const inputs = { files: [`${FIXTURES}steel-thread-buggy/`] };
  return oneTest({ inputs, item: "", name: SOLVER, title: ".*" }, plugin);
};

/**
 * The step that runs the test of the folder into which ttsc writes. It makes its project itself.
 * @param {Sources} sources - What the steps are made from.
 * @returns {Promise<BareStep>} The step.
 */
const outputFolderStep = async ({ plugin }) => {
  const file = `tests/output-folder${TEST_ENDING}`;
  return {
    command: [...NODE_TEST, file],
    directory: REPOSITORY_ROOT,
    inputs: join([plugin, await moduleInputs([file])]),
    isParallel: true,
    item: "output-folder",
    name: "fixtures",
    needsZ3: true,
  };
};

/**
 * The steps that run the plugin.
 * @param {Sources} sources - What the steps are made from.
 * @returns {Promise<BareStep[]>} The steps.
 */
const pluginSteps = async (sources) => {
  const { files } = sources;
  const renamed = await renamedFixtures();
  return Promise.all([
    ...foldersIn(files, FIXTURES).map(async (name) => fixtureStep(name, sources)),
    ...renamed.map(async (name) => renamingStep(name, sources)),
    outputFolderStep(sources),
    solverStep(sources),
    ...foldersIn(files, EXAMPLES).map(async (name) => exampleStep(name, sources)),
  ]);
};

export { pluginSteps };
