// Every step that checks the repository, with what it reads: the steps of "npm test", the linters and the check of the format. scripts/test.mjs runs them, and scripts/affected.mjs selects those that read something a change touches. The trace of a step proves what stands here (scripts/trace.mjs): in the CI a step fails when it reads a file that is not stated, and when one is stated that it does not read.
//
// It uses only what Node.js brings, because in the CI it runs before "npm ci".
import { FIXTURES, PLUGIN_GO, inRepository, join, moduleInputs, readText } from "./step-inputs.mjs";
import {
  GIT_ATTRIBUTES_FILE,
  NPM_SETTINGS_FILE,
  REPOSITORY_ROOT,
  WORKFLOWS_PATH,
} from "./settings.mjs";
import { GO, GO_MODULE_FILES, Z3_PACKAGE, goPackages, goSteps } from "./go-steps.mjs";
import { pluginSteps } from "./plugin-steps.mjs";
import { scriptSteps } from "./script-steps.mjs";

/**
 * What a step reads.
 * @typedef {import("./step-inputs.mjs").Inputs} Inputs
 */

/**
 * A step.
 * @typedef {import("./step-inputs.mjs").Step} Step
 */

/**
 * A step without its surroundings.
 * @typedef {import("./step-inputs.mjs").BareStep} BareStep
 */

/**
 * What a step reads because of how it runs: every one, one that uses the Go toolchain, and one that needs z3.
 * @typedef {Readonly<Record<"every" | "go" | "z3", Inputs>>} Runner
 */

// What the runner uses only for a step with the Go toolchain, and only for one that needs z3.
const GO_ENVIRONMENT = "scripts/go-environment.mjs";
const SOLVER_PACKAGES = "scripts/build-solver-packages.mjs";
// How the CI runs the steps, and how Git writes the files that they read: .gitattributes can change the line ends of every file in its folder. No step reads these files, so no trace shows them, but a change of them can break the run of each one.
const RUN_BY = [
  `${inRepository(WORKFLOWS_PATH)}/ci.yml`,
  ".github/actions/",
  new RegExp(String.raw`(?:^|/)${RegExp.escape(GIT_ATTRIBUTES_FILE)}$`, "u"),
];
// What ttsc builds the plugin from. It reads the whole folder to tell whether it has to build again.
const PLUGIN = /^packages\/plugin\/(?!.*_test\.go$)/u;
// The declarations of the library, by every name under which TypeScript looks for them.
const LIBRARY = [
  /^packages\/types\/(?:index|internal)\.(?:d\.)?tsx?$/u,
  "packages/types/package.json",
];
// Oxfmt knows many kinds of files, and which ones changes with its version. The check takes a moment, so it runs for every change.
const FORMATTED = /^/u;
// The files that Oxlint lints. .oxlintrc.json leaves out the rest.
const NOT_LINTED = String.raw`(?!${FIXTURES}|examples/node-cli/broken/|\.agents/)`;
const LINTED = new RegExp(String.raw`^${NOT_LINTED}.*\.[cm]?[jt]sx?$`, "u");
// Oxlint looks for its settings in each folder.
const LINT_SETTINGS = [
  // Also in the folders that it does not lint.
  /(?:^|\/)(?:\.oxlintrc\.jsonc?|oxlint\.config\.[cm]?[jt]s)$/u,
  new RegExp(String.raw`^(?!\.idea/)${NOT_LINTED}(?:.*/)?\.gitignore$`, "u"),
  "tsconfig.json",
  // Oxlint sees this link and leaves out what it leads to.
  ".claude/skills",
];
// What the type-aware rules read besides: the settings of TypeScript, how the packages of an example are installed, the package that a module belongs to, and a module by a name without an ending, which is how an example imports it.
const LINT_CONTEXT = [
  new RegExp(
    String.raw`^examples/[^/]+/(?:.+/)?(?:example\.json|${RegExp.escape(NPM_SETTINGS_FILE)}|npm-shrinkwrap\.json|package(?:-lock)?\.json|yarn\.lock)$`,
    "u",
  ),
  /^(?:examples\/[^/]+|packages\/(?:plugin|types))\/(?:.+\/)?binding\.gyp$/u,
  /^(?:examples|packages\/(?:plugin|types)|scripts)\/(?:.+\/)?(?:[jt]sconfig\.json|\.?browsers?list(?:rc)?)$/u,
  /^(?:packages\/plugin|scripts)\/package\.json$/u,
  /^(?:examples|packages\/types)\/(?:.+\/)?[^./]+$/u,
];

// Go tools leave out the folders testdata/, which hold the programs of the tests.
const LINTED_GO = new RegExp(String.raw`^${PLUGIN_GO}(?!(?:.+/)?testdata/)`, "u");

/**
 * The checks beside the tests.
 * @returns {Promise<BareStep[]>} The check of the format and the linters.
 */
const checkSteps = async () => {
  const [typescript, go] = await Promise.all([
    moduleInputs(["scripts/lint-ts.mjs"]),
    moduleInputs(["scripts/lint-go.mjs"]),
  ]);
  const step = { directory: REPOSITORY_ROOT, isCheck: true, item: "" };
  const typescriptFiles = [LINTED, ...LINT_SETTINGS, ...LINT_CONTEXT, ...LIBRARY];
  const typescriptPackages = [
    "@types/node",
    "eslint",
    "eslint-plugin-jsdoc",
    "eslint-plugin-unicorn",
    "oxlint",
    "oxlint-tsgolint",
    "ttsc",
    "typescript",
    "yaml",
  ];
  const goFiles = [LINTED_GO, GO_MODULE_FILES, ".golangci.yml"];
  return [
    {
      ...step,
      command: ["npm", "run", "format:check"],
      inputs: { files: [FORMATTED], packages: ["oxfmt"] },
      isGeneral: true,
      name: "format",
    },
    {
      ...step,
      command: ["npm", "run", "lint:ts"],
      inputs: join([typescript, { files: typescriptFiles, packages: typescriptPackages }]),
      name: "lint-typescript",
    },
    {
      ...step,
      command: ["npm", "run", "lint:go"],
      inputs: join([go, { files: goFiles, packages: ["ttsc"] }]),
      name: "lint-go",
    },
  ];
};

/**
 * What the steps read because scripts/test.mjs runs them.
 * @returns {Promise<Runner>} The modules of the runner itself, and those it needs only for the Go toolchain or for z3.
 */
const runnerInputs = async () => {
  const [runner, go, z3] = await Promise.all([
    moduleInputs(["scripts/test.mjs"], new Set([GO_ENVIRONMENT, SOLVER_PACKAGES])),
    moduleInputs([GO_ENVIRONMENT]),
    moduleInputs([SOLVER_PACKAGES]),
  ]);
  const own = runner.files.filter((file) => file !== GO_ENVIRONMENT && file !== SOLVER_PACKAGES);
  return { every: { files: [...RUN_BY, ...own], packages: [] }, go, z3 };
};

/**
 * Adds to a step what it reads because of how it runs.
 * @param {BareStep} step - The step.
 * @param {Runner} runner - What the steps read because scripts/test.mjs runs them.
 * @returns {Step} The step with its surroundings.
 */
const withSurroundings = (step, runner) => {
  const [program] = step.command;
  const go = program === GO ? [runner.go] : [];
  const z3 = (step.needsZ3 ?? step.usesZ3 ?? false) ? [runner.z3] : [];
  return { ...step, surroundings: join([runner.every, ...go, ...z3]) };
};

/**
 * The packages that the root depends on.
 * @returns {Promise<string[]>} Their names.
 */
const rootDependencies = async () => {
  const manifest = await readText("package.json");
  const { devDependencies, optionalDependencies } =
    /** @type {Record<string, Readonly<Record<string, string>>>} */ (JSON.parse(manifest));
  return Object.keys({ ...devDependencies, ...optionalDependencies });
};

/**
 * Every step of the repository as it stands.
 * @param {readonly string[]} files - The files of the repository.
 * @returns {Promise<Step[]>} The steps, in the order they run.
 */
const allSteps = async (files) => {
  const packages = await goPackages(files);
  const plugin = {
    files: [PLUGIN, ...LIBRARY, GO_MODULE_FILES, Z3_PACKAGE],
    packages: ["ttsc", "typescript"],
  };
  const [runner, dependencies] = await Promise.all([runnerInputs(), rootDependencies()]);
  const steps = await Promise.all([
    scriptSteps(files),
    pluginSteps({ dependencies, files, plugin }),
    checkSteps(),
  ]);
  return [...goSteps(packages), ...steps.flat()].map((step) => withSurroundings(step, runner));
};

export { allSteps };
