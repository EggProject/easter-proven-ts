// Every step that checks the repository, with what it reads: the steps of "npm test", the linters and the check of the format. scripts/test.mjs runs them, scripts/affected.mjs selects the steps that read something a change touches. The trace of a step proves its inputs (scripts/trace.mjs): the CI fails when a step reads a file that it does not state here, and when it states one that it does not read.
//
// It uses only what Node.js brings, because in the CI it runs before "npm ci".
import {
  EMPTY_LENGTH,
  FILES_ADDRESS,
  PLUGIN_GO_PATH,
  REPOSITORY_ROOT,
  TESTS_PATH,
  WIKI_PATH,
} from "./settings.mjs";
import { PROGRAM_PACKAGE, goInputs, goPackages, moduleInputs, readText } from "./step-inputs.mjs";
import { currentPlatform } from "./build-solver-packages.mjs";
import path from "node:path";
import { pathToFileURL } from "node:url";

/**
 * What a step reads.
 * @typedef {import("./step-inputs.mjs").Inputs} Inputs
 */

/**
 * One step: the name that selects it together with others, what tells it apart from those, its command (go is the program that npm installs), the folder it runs in, and what it reads. Its surroundings are what it does not read itself: the program that runs it, and how the CI does that. A general step reads files of every kind, so it does not count as the check that knows a file. The parallel steps of a name run side by side.
 * @typedef {{ readonly name: string, readonly item: string, readonly command: readonly string[], readonly directory: string, readonly inputs: Inputs, readonly surroundings: Inputs, readonly isCheck?: boolean, readonly isGeneral?: boolean, readonly isParallel?: boolean, readonly needsZ3?: boolean }} Step
 */

// The program of the Go steps: scripts/test.mjs puts the path of the one that npm installs in its place.
const GO = "go";
const NODE = [process.execPath, "--test", "--test-reporter=spec"];
const SKILLS = ".agents/skills/";
const TESTS = "tests/";
// How the CI runs the steps. No step reads these files, but a change of them can break the run of each one.
const RUN_BY = [".github/workflows/ci.yml", ".github/actions/"];
const LIBRARY = [
  "packages/types/index.d.ts",
  "packages/types/internal.d.ts",
  "packages/types/package.json",
];
const COVERAGE_FIXTURES = /^tests\/fixtures\/(?:coverage|known-hole)-/u;
const FIXTURE_FILES = "tests/fixtures/";
// The files that Oxlint lints. .oxlintrc.json leaves out the rest.
const LINTED =
  /^(?!tests\/fixtures\/|examples\/node-cli\/broken\/|\.agents\/).*\.(?:[cm]?js|tsx?)$/u;
const GO_FILES = /^packages\/plugin\/go\/.*(?:\.go|go\.mod|binaries\.json)$/u;
const TEXT_FILES = /\.(?:[cm]?js|go|html|json|md|mod|sh|tsx?|yml)$|^(?:\.gitignore|Dockerfile)$/u;
const VERSIONED_FILES = /\.(?:json|md|mjs|cjs|go|yml)$/u;
const EVERY_FILE = /^/u;

/**
 * A step without its surroundings, which are added to all steps at once.
 * @typedef {Omit<Step, "surroundings">} BareStep
 */

/**
 * What a test of tests/ or of the scripts of a skill reads besides its modules.
 * @type {Readonly<Record<string, Partial<Inputs> & { readonly isGeneral?: boolean }>>}
 */
const TEST_DATA = {
  "affected.test.mjs": { files: [EVERY_FILE], isGeneral: true },
  "container.test.mjs": { files: ["scripts/"] },
  "coverage.test.mjs": { files: ["docs/coverage.md", "docs/coverage/", COVERAGE_FIXTURES] },
  "elements.test.mjs": { files: ["docs/coverage-elements/", COVERAGE_FIXTURES] },
  "home-folder-check.test.mjs": { files: ["scripts/home-folder-check.mjs"] },
  "home-folder-hooks.test.mjs": {
    files: ["scripts/home-folder-check.mjs", "lefthook.yml"],
    packages: ["lefthook"],
  },
  "home-folder-places.test.mjs": {
    files: [
      "scripts/home-folder-check.mjs",
      ".github/workflows/ci.yml",
      ".github/workflows/text.yml",
      ".github/workflows/title.yml",
    ],
  },
  "home-folder-submodules.test.mjs": { files: ["scripts/home-folder-check.mjs"] },
  "linters.test.mjs": {
    files: [".golangci.yml", ".oxlintrc.json"],
    packages: ["eslint-plugin-jsdoc", "eslint-plugin-unicorn", "oxlint", "oxlint-tsgolint", "ttsc"],
  },
  "release-runs.test.mjs": {
    files: [
      ".github/workflows/release.yml",
      ".github/workflows/title.yml",
      ".releaserc.json",
      "scripts/publish-missing-release.mjs",
      "scripts/release/",
    ],
  },
  "release.test.mjs": { files: [VERSIONED_FILES, ".releaserc.json"], isGeneral: true },
  "scripts.test.mjs": {
    files: [
      ".github/workflows/",
      ".oxlintrc.json",
      "LICENSE",
      "packages/plugin/",
      "packages/types/",
      "scripts/test.mjs",
    ],
    packages: ["eslint-plugin-jsdoc", "oxlint"],
  },
  "settings.test.mjs": { files: [TEXT_FILES], isGeneral: true },
  "setup.test.mjs": {
    files: [
      "scripts/container-entrypoint.sh",
      "scripts/install-golangci-lint.mjs",
      "scripts/setup.sh",
    ],
  },
  "solver-packages.test.mjs": {
    files: [
      "packages/plugin/go/solvers/binaries.json",
      "packages/plugin/package.json",
      /^packages\/z3-/u,
    ],
  },
  "text-files.test.mjs": { files: [EVERY_FILE], isGeneral: true },
  "wiki.test.mjs": {
    files: [
      ".agents/skills/wiki/scripts/",
      "docs/wiki/",
      "packages/plugin/go/diagnostic/diagnostic.go",
      /^examples\/.*\.(?:mjs|tsx?)$/u,
      /^tests\/fixtures\/.*(?:\/src\/.+\.tsx?|expect\.json)$/u,
    ],
  },
};

/**
 * What the Go tests of a package read besides the Go files.
 * @type {Readonly<Record<string, readonly string[]>>}
 */
const GO_TEST_DATA = { diagnostic: ["README.md"] };

const WIKI_TEST = "wiki.test.mjs";
const TEST_ENDING = ".test.mjs";
const WHOLE_SKILL = "engineering-principles";
// These have one step for each fixture or example.
const SPLIT_TESTS = new Set([
  "examples.test.mjs",
  "fixtures.test.mjs",
  "renaming.test.mjs",
  "solver.test.mjs",
]);

/**
 * Joins what several parts of a step read.
 * @param {readonly Partial<Inputs>[]} parts - The parts.
 * @returns {Inputs} Their files and packages.
 */
const join = (parts) => ({
  files: parts.flatMap(({ files = [] }) => files),
  packages: parts.flatMap(({ packages = [] }) => packages),
});

/**
 * What every step of "npm test" reads because scripts/test.mjs runs it.
 * @returns {Promise<Readonly<Record<"any" | "go" | "z3", Inputs>>>} The modules of the runner itself, and those it needs only for the Go toolchain or for z3.
 */
const runnerInputs = async () => {
  const [runner, go, z3] = await Promise.all(
    ["scripts/test.mjs", "scripts/go-environment.mjs", "scripts/build-solver-packages.mjs"].map(
      async (file) => moduleInputs([file]),
    ),
  );
  const special = new Set([...go.files, ...z3.files]);
  return {
    any: { files: runner.files.filter((file) => !special.has(file)), packages: [] },
    go,
    z3,
  };
};

/**
 * The names in the folder of a path of the repository, each once.
 * @param {readonly string[]} files - The files of the repository.
 * @param {string} folder - The folder, with a slash at its end.
 * @returns {string[]} The names of the folders in it.
 */
const foldersIn = (files, folder) => [
  ...new Set(
    files
      .filter((file) => file.startsWith(folder))
      .map((file) => file.slice(folder.length).split("/"))
      .filter(([, ...rest]) => rest.length > 0)
      .map(([name]) => name),
  ),
];

/**
 * The packages of the root that the sources of a fixture name, with their types: the plugin reads those too.
 * @param {readonly string[]} files - The files of the fixture.
 * @param {readonly string[]} dependencies - The packages that the root depends on.
 * @returns {Promise<string[]>} Their names.
 */
const packagesNamedIn = async (files, dependencies) => {
  const texts = await Promise.all(files.map(async (file) => readText(file)));
  const named = dependencies.filter((name) =>
    texts.some((text) => text.includes(`"${name}"`) || text.includes(`"${name}/`)),
  );
  const types = named.map((name) => `@types/${name}`);
  return [...named, ...types.filter((name) => dependencies.includes(name))];
};

/**
 * The files that the pages of the wiki link to: tests/wiki.test.mjs looks whether they exist.
 * @param {readonly string[]} files - The files of the repository.
 * @returns {Promise<string[]>} Their paths.
 */
const filesLinkedInWiki = async (files) => {
  const folder = `${path.relative(REPOSITORY_ROOT, WIKI_PATH)}/`;
  const pages = files.filter((file) => file.startsWith(folder));
  const texts = await Promise.all(pages.map(async (file) => readText(file)));
  const linked = texts.flatMap((text) =>
    text
      .split(FILES_ADDRESS)
      .slice(1)
      .map((rest) => /^[^)#>\s]*/u.exec(rest)?.[0] ?? ""),
  );
  return [...new Set(linked)];
};

/**
 * The steps that run the test files of tests/ and the tests of the scripts of the skills.
 * @param {readonly string[]} files - The files of the repository.
 * @returns {Promise<BareStep[]>} The steps.
 */
const scriptSteps = async (files) => {
  const tests = files.filter((file) => /^tests\/[^/]+\.test\.mjs$/u.test(file));
  const own = tests
    .map((file) => path.basename(file))
    .filter((name) => !SPLIT_TESTS.has(name))
    .map(async (name) => {
      const { isGeneral = false, ...data } = TEST_DATA[name] ?? {};
      const linked = name === WIKI_TEST ? await filesLinkedInWiki(files) : [];
      const step = {
        command: [...NODE, `tests/${name}`],
        directory: REPOSITORY_ROOT,
        inputs: join([await moduleInputs([`tests/${name}`]), data, { files: linked }]),
        isGeneral,
        item: name.replace(TEST_ENDING, ""),
        name: "scripts",
      };
      return step;
    });
  const skills = foldersIn(files, SKILLS)
    .map((skill) => ({
      skill,
      tests: files.filter(
        (file) => file.startsWith(`${SKILLS}${skill}/scripts/test/`) && file.endsWith(TEST_ENDING),
      ),
    }))
    .filter(({ tests: found }) => found.length > EMPTY_LENGTH)
    .map(({ skill, tests: found }) => ({
      command: [...NODE, ...found],
      directory: REPOSITORY_ROOT,
      inputs: {
        // The test of this skill copies its whole folder.
        files: [`${SKILLS}${skill}/${skill === WHOLE_SKILL ? "" : "scripts/"}`],
        packages: [],
      },
      item: `skill ${skill}`,
      name: "scripts",
    }));
  return [...(await Promise.all(own)), ...skills];
};

/**
 * The steps that run the Go toolchain on each package of the plugin.
 * @param {ReadonlyMap<string, import("./step-inputs.mjs").GoPackage>} packages - The packages.
 * @returns {BareStep[]} The steps: go vet for every package, and go test for those that have tests.
 */
const goSteps = (packages) =>
  [...packages].flatMap(([name, { hasTests }]) => {
    const compiled = { files: goInputs(packages, name, { hasTests: true }), packages: ["ttsc"] };
    const step = { directory: PLUGIN_GO_PATH, isParallel: true, item: name };
    const vet = { ...step, command: [GO, "vet", `./${name}`], inputs: compiled, name: "vet" };
    if (!hasTests) {
      return [vet];
    }
    const inputs = join([compiled, { files: GO_TEST_DATA[name] }]);
    const command = [GO, "test", "-count=1", "-v", `./${name}`];
    return [vet, { ...step, command, inputs, name: "go", needsZ3: true }];
  });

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
 * The steps that run the plugin: the fixtures, the renaming test, the test of the solver and the examples.
 * @param {readonly string[]} files - The files of the repository.
 * @param {Inputs} plugin - What the plugin is built from.
 * @param {readonly string[]} dependencies - The packages that the root depends on.
 * @returns {Promise<BareStep[]>} The steps.
 */
const pluginSteps = async (files, plugin, dependencies) => {
  const [fixtureTest, renamingTest, solverTest, exampleTest] = await Promise.all(
    ["fixtures", "renaming", "solver", "examples"].map(async (name) =>
      moduleInputs([`${TESTS}${name}${TEST_ENDING}`]),
    ),
  );
  /**
   * Describes a step that runs one test of a test file.
   * @param {{ readonly name: string, readonly item: string }} selected - The step.
   * @param {string} title - The title of the test.
   * @param {readonly Partial<Inputs>[]} inputs - What it reads besides the plugin.
   * @returns {BareStep} The step.
   */
  const oneTest = ({ item, name }, title, inputs) => ({
    command: [...NODE, `--test-name-pattern=^${title}$`, `${TESTS}${name}${TEST_ENDING}`],
    directory: REPOSITORY_ROOT,
    inputs: join([plugin, ...inputs]),
    isParallel: name === "fixtures",
    item,
    name,
    needsZ3: true,
  });
  const fixtures = await Promise.all(
    foldersIn(files, FIXTURE_FILES).map(async (item) => {
      const folder = `${FIXTURE_FILES}${item}/`;
      const own = files.filter((file) => file.startsWith(folder));
      const packages = await packagesNamedIn(own, dependencies);
      return oneTest({ item, name: "fixtures" }, `fixture ${item}`, [
        fixtureTest,
        { files: [folder], packages },
      ]);
    }),
  );
  const cases = await renamedFixtures();
  const renaming = cases.map((item) =>
    oneTest({ item, name: "renaming" }, `${item} .*`, [
      renamingTest,
      { files: ["src/main.ts", "tsconfig.json"].map((file) => `${FIXTURE_FILES}${item}/${file}`) },
    ]),
  );
  const solver = {
    command: [...NODE, `${TESTS}solver${TEST_ENDING}`],
    directory: REPOSITORY_ROOT,
    inputs: join([plugin, solverTest, { files: [`${FIXTURE_FILES}steel-thread-buggy/`] }]),
    item: "solver",
    name: "solver",
    needsZ3: true,
  };
  const examples = foldersIn(files, "examples/").map((item) =>
    oneTest({ item, name: "examples" }, `example ${item}`, [
      exampleTest,
      { files: [`examples/${item}/`] },
    ]),
  );
  return [...fixtures, ...renaming, solver, ...examples];
};

/**
 * The checks beside the tests: "npm test" runs them only by their name.
 * @returns {Promise<BareStep[]>} The linters and the check of the format.
 */
const checkSteps = async () => {
  const [lintTypeScript, lintGo] = await Promise.all(
    ["scripts/lint-ts.mjs", "scripts/lint-go.mjs"].map(async (file) => moduleInputs([file])),
  );
  const step = { directory: REPOSITORY_ROOT, isCheck: true, item: "" };
  return [
    {
      ...step,
      command: ["npm", "run", "format:check"],
      inputs: { files: [EVERY_FILE], packages: ["oxfmt"] },
      isGeneral: true,
      name: "format",
    },
    {
      ...step,
      command: ["npm", "run", "lint:ts"],
      inputs: join([
        lintTypeScript,
        {
          files: [
            LINTED,
            ".oxlintrc.json",
            "tsconfig.json",
            ...LIBRARY,
            /^examples\/[^/]+\/(?:example|package|package-lock|tsconfig(?:\.[a-z]+)?)\.json$/u,
          ],
          packages: [
            "@types/node",
            "eslint",
            "eslint-plugin-jsdoc",
            "eslint-plugin-unicorn",
            "oxlint",
            "oxlint-tsgolint",
            "typescript",
            "yaml",
          ],
        },
      ]),
      name: "lint-typescript",
    },
    {
      ...step,
      command: ["npm", "run", "lint:go"],
      inputs: join([lintGo, { files: [GO_FILES, ".golangci.yml"], packages: ["ttsc"] }]),
      name: "lint-go",
    },
  ];
};

/**
 * Every step of the repository as it stands.
 * @param {readonly string[]} files - The files of the repository.
 * @returns {Promise<Step[]>} The steps, in the order they run.
 */
const allSteps = async (files) => {
  const [packages, runner, manifest] = await Promise.all([
    goPackages(files),
    runnerInputs(),
    readText("package.json"),
  ]);
  const { devDependencies, optionalDependencies } =
    /** @type {Record<string, Readonly<Record<string, string>>>} */ (JSON.parse(manifest));
  const plugin = {
    files: [
      ...goInputs(packages, PROGRAM_PACKAGE, { hasTests: false }),
      ...LIBRARY,
      "packages/plugin/package.json",
      "packages/plugin/plugin.cjs",
      `packages/z3-${currentPlatform()}/package.json`,
    ],
    packages: ["ttsc", "typescript"],
  };
  const [scripts, plugins, checks] = await Promise.all([
    scriptSteps(files),
    pluginSteps(files, plugin, Object.keys({ ...devDependencies, ...optionalDependencies })),
    checkSteps(),
  ]);
  const tests = [...goSteps(packages), ...scripts, ...plugins].map((step) => ({
    ...step,
    surroundings: join([
      { files: RUN_BY },
      runner.any,
      ...(step.command[0] === GO ? [runner.go] : []),
      ...((step.needsZ3 ?? false) ? [runner.z3] : []),
    ]),
  }));
  return [
    ...tests,
    ...checks.map((step) => ({ ...step, surroundings: join([{ files: RUN_BY }, runner.any]) })),
  ];
};

export { GO, allSteps };
