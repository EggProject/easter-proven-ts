// The steps that run the test files of tests/, except those of the plugin (scripts/plugin-steps.mjs), and the tests of the scripts of the skills, each with what it reads.
import {
  BINARIES_PATH,
  LOCK_FILES,
  NPM_SETTINGS_FILE,
  RELEASE_TOOLS_PATH,
  REPOSITORY_ROOT,
  WORKFLOWS_PATH,
} from "./settings.mjs";
import {
  FIXTURES,
  NODE_TEST,
  PLUGIN_GO,
  TEST_ENDING,
  inRepository,
  join,
  moduleInputs,
} from "./step-inputs.mjs";
import { GO_MODULE_FILES } from "./go-steps.mjs";
import path from "node:path";

/**
 * What a step reads.
 * @typedef {import("./step-inputs.mjs").Inputs} Inputs
 */

/**
 * A step without its surroundings.
 * @typedef {import("./step-inputs.mjs").BareStep} BareStep
 */

const SKILLS = ".agents/skills/";
const SKILL_TEST = /^\.agents\/skills\/(?<skill>[^/]+)\/scripts\/test\/[^/]+\.test\.mjs$/u;
const TESTS = "tests/";
const WORKFLOWS = `${inRepository(WORKFLOWS_PATH)}/`;
const PROBES = new RegExp(`^${FIXTURES}(?:coverage|known-hole)-[^/]+/src/`, "u");
const PROBE_RESULTS = new RegExp(
  String.raw`^${FIXTURES}(?:coverage|known-hole)-[^/]+/expect\.json$`,
  "u",
);
const TEXT_FILES = /\.(?:[cm]?js|go|html|json|md|mod|sh|tsx?|yml)$|^(?:\.gitignore|Dockerfile)$/u;
const VERSIONED_FILES = /\.(?:json|md|mjs|cjs|go|yml)$/u;
const EVERY_FILE = /^/u;
// What npm reads of each project of the repository, besides the one at its root.
const NPM_FILES = new RegExp(
  `^(?:examples|packages|scripts)/[^/]+/(?:${["package.json", ...LOCK_FILES, NPM_SETTINGS_FILE].map((name) => RegExp.escape(name)).join("|")})$`,
  "u",
);
// Two tests copy these modules into a repository of their own.
const COPIED_REPOSITORY = {
  files: [/^(?:scripts|tests)\/[^/]+\.mjs$/u, "package.json", "package-lock.json"],
};

const EVIDENCE_CHECK = ["scripts/evidence-check.mjs", "scripts/evidence-text.mjs"];

/**
 * What a test of tests/ or of the scripts of a skill reads besides its modules.
 * @type {Readonly<Record<string, Partial<Inputs> & { readonly isGeneral?: boolean }>>}
 */
const TEST_DATA = {
  "affected.test.mjs": COPIED_REPOSITORY,
  // It checks this repository, with a fake npm.
  "audit-program.test.mjs": {
    files: [
      `${WORKFLOWS}audit.yml`,
      `${WORKFLOWS}daily-audit.yml`,
      "package.json",
      "package-lock.json",
      NPM_FILES,
    ],
  },
  "audit.test.mjs": { files: ["package.json", "package-lock.json"] },
  "caches.test.mjs": { files: [".github/actions/", WORKFLOWS] },
  "container.test.mjs": { files: ["scripts/"] },
  "coverage.test.mjs": { files: ["docs/coverage.md", "docs/coverage/", PROBES, PROBE_RESULTS] },
  "elements.test.mjs": { files: ["docs/coverage-elements/", PROBES] },
  "evidence-check.test.mjs": { files: EVIDENCE_CHECK },
  "evidence-title.test.mjs": { files: [...EVIDENCE_CHECK, `${WORKFLOWS}title.yml`] },
  "home-folder-check.test.mjs": { files: ["scripts/home-folder-check.mjs"] },
  "home-folder-hooks.test.mjs": {
    files: [...EVIDENCE_CHECK, "scripts/home-folder-check.mjs", "lefthook.yml"],
    packages: ["lefthook"],
  },
  "home-folder-places.test.mjs": {
    files: [
      "scripts/home-folder-check.mjs",
      `${WORKFLOWS}ci.yml`,
      `${WORKFLOWS}main.yml`,
      `${WORKFLOWS}text.yml`,
      `${WORKFLOWS}title.yml`,
    ],
  },
  "home-folder-reviews.test.mjs": {
    files: ["scripts/home-folder-check.mjs", `${WORKFLOWS}reviews.yml`, `${WORKFLOWS}text.yml`],
  },
  "home-folder-submodules.test.mjs": { files: ["scripts/home-folder-check.mjs"] },
  "linters.test.mjs": {
    files: [".golangci.yml", ".oxlintrc.json"],
    packages: ["eslint-plugin-jsdoc", "eslint-plugin-unicorn", "oxlint", "oxlint-tsgolint", "ttsc"],
  },
  "release-runs.test.mjs": {
    files: [
      `${WORKFLOWS}release.yml`,
      `${WORKFLOWS}title.yml`,
      ".releaserc.json",
      // Where semantic-release looks for its settings too.
      ".config/",
      "scripts/publish-missing-release.mjs",
      `${inRepository(RELEASE_TOOLS_PATH)}/`,
    ],
  },
  "release.test.mjs": { files: [VERSIONED_FILES, ".releaserc.json"], isGeneral: true },
  "run.test.mjs": COPIED_REPOSITORY,
  "scripts.test.mjs": {
    files: [
      // Oxlint names its rules only after it has looked into the folders that it would lint.
      ".claude/skills",
      ".gitignore",
      ".oxlintrc.json",
      "LICENSE",
      "packages/plugin/",
      "packages/types/",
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
      inRepository(BINARIES_PATH),
      "package.json",
      "packages/plugin/package.json",
      /^packages\/z3-/u,
    ],
  },
  "steps.test.mjs": { files: [EVERY_FILE], isGeneral: true },
  "text-files.test.mjs": { files: [EVERY_FILE], isGeneral: true },
  // A page can link to every file and every folder.
  "wiki.test.mjs": { files: [EVERY_FILE], isGeneral: true },
  "workflows.test.mjs": { files: [EVERY_FILE], isGeneral: true },
  // It compiles the programs with the types of the library, and runs them.
  "wrong-programs.test.mjs": {
    files: ["packages/types/", "tests/wrong-programs/"],
    packages: ["typescript"],
  },
};

/**
 * What the tests of a skill read, where it is something else than the scripts of the skill.
 * @type {Readonly<Record<string, Partial<Inputs> & { readonly modules?: readonly string[] }>>}
 */
const SKILL_DATA = {
  // The test copies the whole folder.
  "engineering-principles": { files: [`${SKILLS}engineering-principles/`] },
  // One test builds the package that asks z3, with a file of the script beside it.
  prover: {
    files: [
      `${SKILLS}prover/scripts/`,
      GO_MODULE_FILES,
      new RegExp(String.raw`^${PLUGIN_GO}(?!.*_test\.go$)`, "u"),
    ],
    modules: ["scripts/container.mjs", "scripts/ttsc-diagnostics.mjs"],
    packages: ["ttsc"],
  },
  // Without the programs that record what the linter is compared with, and a file that the linter must not see.
  "skill-authoring": {
    files: [
      /^\.agents\/skills\/skill-authoring\/scripts\/(?!.*(?:\/support\/record-|\/\.hidden\/))/u,
    ],
  },
};
// The steps of these stand in scripts/plugin-steps.mjs.
const PLUGIN_TESTS = new Set([
  "examples.test.mjs",
  "fixtures.test.mjs",
  "output-folder.test.mjs",
  "renaming.test.mjs",
  "solver.test.mjs",
]);

/**
 * The step that runs a test file of tests/.
 * @param {string} name - The name of the file.
 * @returns {Promise<BareStep>} The step.
 */
const testStep = async (name) => {
  const file = `${TESTS}${name}`;
  const { isGeneral = false, ...data } = TEST_DATA[name] ?? {};
  return {
    command: [...NODE_TEST, file],
    directory: REPOSITORY_ROOT,
    inputs: join([await moduleInputs([file]), data]),
    isGeneral,
    isParallel: true,
    item: name.replace(TEST_ENDING, ""),
    name: "scripts",
  };
};

/**
 * The step that runs the tests of the scripts of a skill.
 * @param {string} skill - The name of the skill.
 * @param {readonly string[]} tests - The test files.
 * @returns {Promise<BareStep>} The step.
 */
const skillStep = async (skill, tests) => {
  const { modules = [], ...data } = SKILL_DATA[skill] ?? { files: [`${SKILLS}${skill}/scripts/`] };
  return {
    command: [...NODE_TEST, ...tests],
    directory: REPOSITORY_ROOT,
    inputs: join([data, await moduleInputs(modules)]),
    isParallel: true,
    item: `skill ${skill}`,
    name: "scripts",
  };
};

/**
 * The steps that run the tests of the scripts.
 * @param {readonly string[]} files - The files of the repository.
 * @returns {Promise<BareStep[]>} The steps: one for each test file of tests/, and one for each skill with tests.
 */
const scriptSteps = async (files) => {
  const names = files
    .filter((file) => path.dirname(file) === path.dirname(`${TESTS}file`))
    .map((file) => path.basename(file))
    .filter((name) => name.endsWith(TEST_ENDING) && !PLUGIN_TESTS.has(name));
  const tests = await Promise.all(names.map(async (name) => testStep(name)));
  const skills = Map.groupBy(
    files.filter((file) => SKILL_TEST.test(file)),
    (file) => SKILL_TEST.exec(file)?.groups?.skill ?? "",
  );
  const skillTests = Array.from(skills, async ([skill, own]) => skillStep(skill, own));
  return [...tests, ...(await Promise.all(skillTests))];
};

export { scriptSteps };
