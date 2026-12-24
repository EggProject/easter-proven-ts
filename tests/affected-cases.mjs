// The cases of tests/affected.test.mjs: changes of the disposable repository, and the steps that each one selects.
import { changeJson, directory, reset, upgrade, write } from "./affected-repository.mjs";
import { git } from "./home-folder-repository.mjs";

/**
 * A change, and the steps it selects besides those that every change selects. A name alone means every step of that name.
 * @typedef {{ readonly file: string, readonly selects: readonly string[] }} Case
 */

/**
 * A change that cannot be judged: what it is, how it is made, and the commit to compare with, if it is another one than that of main.
 * @typedef {{ readonly title: string, readonly make: () => Promise<void>, readonly base?: string }} Unjudged
 */

// These read files of every kind, so every change selects them. The check of the format reads every file that Oxfmt can format.
const ALWAYS = ["scripts workflows", "scripts affected", "scripts settings", "scripts text-files"];
// This one reads every file that can state our version.
const VERSIONED = "scripts release";
const PLUGIN = ["examples", "fixtures", "renaming", "solver"];
const GO_NAMES = ["go", "vet"];
const CHECKS = ["format", "lint-go", "lint-typescript"];
const EVERYTHING = [...CHECKS, ...GO_NAMES, ...PLUGIN, "scripts"];
const EXAMPLE_SOURCE = "examples/node-cli/src/cart.ts";
const FIXTURE_SOURCE = "tests/fixtures/config-disabled/src/discount.ts";

/**
 * One case for each kind of change that docs/ci.md names.
 * @type {readonly Case[]}
 */
const cases = [
  { file: "docs/performance.md", selects: ["format", VERSIONED, "scripts wiki"] },
  { file: "docs/coverage.md", selects: ["format", VERSIONED, "scripts coverage", "scripts wiki"] },
  { file: "README.md", selects: ["format", VERSIONED, "go diagnostic", "scripts wiki"] },
  { file: "docs/wiki/Home.md", selects: ["format", VERSIONED, "scripts wiki"] },
  {
    file: FIXTURE_SOURCE,
    selects: ["format", "fixtures config-disabled", "scripts wiki"],
  },
  {
    file: "tests/fixtures/steel-thread-buggy/src/discount.ts",
    selects: ["format", "fixtures steel-thread-buggy", "scripts wiki", "solver"],
  },
  {
    file: "tests/fixtures/coverage-calls/src/recursion.ts",
    selects: [
      "format",
      "fixtures coverage-calls",
      "scripts coverage",
      "scripts elements",
      "scripts wiki",
    ],
  },
  {
    file: EXAMPLE_SOURCE,
    selects: ["format", "examples node-cli", "lint-typescript", "scripts wiki"],
  },
  {
    file: "examples/node-cli/package-lock.json",
    selects: ["format", VERSIONED, "examples node-cli", "lint-typescript"],
  },
  {
    file: "packages/plugin/go/analyze/new_test.go",
    selects: [VERSIONED, "go analyze", "lint-go", "scripts scripts", "vet analyze"],
  },
  {
    file: "tests/setup.test.mjs",
    selects: ["format", VERSIONED, "lint-typescript", "scripts setup", "scripts wiki"],
  },
  { file: ".golangci.yml", selects: ["format", VERSIONED, "lint-go", "scripts linters"] },
  {
    file: ".oxlintrc.json",
    selects: ["format", VERSIONED, "lint-typescript", "scripts linters", "scripts scripts"],
  },
  { file: ".oxfmtrc.json", selects: ["format", VERSIONED] },
  { file: "scripts/setup.sh", selects: ["scripts container", "scripts setup", "scripts wiki"] },
  {
    file: ".agents/skills/clean/scripts/clean-inventory.mjs",
    selects: [VERSIONED, "scripts skill clean"],
  },
  { file: ".agents/skills/clean/SKILL.md", selects: [VERSIONED] },
  {
    file: ".agents/skills/engineering-principles/SKILL.md",
    selects: [VERSIONED, "scripts skill engineering-principles"],
  },
  { file: ".github/workflows/codeql.yml", selects: ["format", VERSIONED] },
];

/**
 * Files whose change touches every step.
 * @type {readonly string[]}
 */
const readByEverything = [
  ".github/actions/setup/action.yml",
  ".github/workflows/ci.yml",
  "scripts/affected.mjs",
  "scripts/test.mjs",
];

/**
 * Changes that select every step because it is unknown what they affect.
 * @type {readonly Unjudged[]}
 */
const unjudged = [
  { make: async () => write("unknown.file"), title: "a file that no step knows" },
  {
    make: async () => changeJson("package.json", (content) => ({ ...content, type: "module" })),
    title: "a field of package.json that is no dependency",
  },
  { make: async () => upgrade("nobody-needs-this"), title: "a package that nothing needs" },
  {
    make: async () => {
      await upgrade("new-dependency");
      await upgrade("oxlint", { dependencies: { "new-dependency": "999.0.0" } });
    },
    title: "a new package that a linter needs",
  },
  { base: "missing", make: reset, title: "a commit that Git does not have" },
  {
    make: async () => {
      await git(directory, ["checkout", "--quiet", "--orphan", "unrelated"]);
      await git(directory, ["commit", "--quiet", "--message", "unrelated"]);
    },
    title: "a history without a common commit",
  },
];

/**
 * An npm package, steps that its new version selects, and whether it selects those that run the plugin.
 * @type {readonly { readonly name: string, readonly selects: readonly string[], readonly isPlugin: boolean }[]}
 */
const packages = [
  { isPlugin: false, name: "@types/react", selects: ["fixtures coverage-jsx-and-packages"] },
  { isPlugin: false, name: "oxfmt", selects: ["format"] },
  { isPlugin: false, name: "oxlint", selects: ["lint-typescript", "scripts linters"] },
  // The linter needs it, and the root does not name it.
  { isPlugin: false, name: "@oxlint-tsgolint/linux-x64", selects: ["lint-typescript"] },
  { isPlugin: true, name: "ttsc", selects: [...GO_NAMES, "lint-go"] },
];

export {
  ALWAYS,
  EVERYTHING,
  EXAMPLE_SOURCE,
  FIXTURE_SOURCE,
  GO_NAMES,
  PLUGIN,
  cases,
  packages,
  readByEverything,
  unjudged,
};
