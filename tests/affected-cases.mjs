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

// These read files of every kind, so every change selects them. The check of the format knows itself which files it formats.
const ALWAYS = [
  "format",
  "scripts workflows",
  "scripts settings",
  "scripts steps",
  "scripts text-files",
  "scripts wiki",
];
// This one reads every file that can state our version.
const VERSIONED = "scripts release";
const PLUGIN = ["examples", "fixtures", "renaming", "solver"];
// Those of them that take the compiler from the root.
const COMPILED = PLUGIN.filter((name) => name !== "examples");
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
  { file: "docs/performance.md", selects: [VERSIONED] },
  { file: "docs/coverage.md", selects: [VERSIONED, "scripts coverage"] },
  { file: "README.md", selects: [VERSIONED, "go diagnostic"] },
  { file: "docs/wiki/Home.md", selects: [VERSIONED] },
  {
    file: FIXTURE_SOURCE,
    selects: ["fixtures config-disabled"],
  },
  {
    file: "tests/fixtures/steel-thread-buggy/src/discount.ts",
    selects: ["fixtures steel-thread-buggy", "solver"],
  },
  {
    file: "tests/fixtures/coverage-calls/src/recursion.ts",
    selects: ["fixtures coverage-calls", "scripts coverage", "scripts elements"],
  },
  {
    file: "tests/fixtures/loops-wrong/src/main.ts",
    selects: ["fixtures loops-wrong", "renaming loops-wrong"],
  },
  {
    file: EXAMPLE_SOURCE,
    selects: ["examples node-cli", "lint-typescript"],
  },
  // The test of the examples reads the description of every one.
  {
    file: "examples/node-cli/example.json",
    selects: [VERSIONED, "examples", "lint-typescript"],
  },
  {
    file: "examples/node-cli/package-lock.json",
    selects: ["scripts audit-program", VERSIONED, "examples node-cli", "lint-typescript"],
  },
  {
    file: "packages/plugin/go/analyze/new_test.go",
    selects: [VERSIONED, "go analyze", "lint-go", "scripts scripts", "vet analyze"],
  },
  {
    file: "tests/setup.test.mjs",
    selects: [VERSIONED, "lint-typescript", "scripts affected", "scripts run", "scripts setup"],
  },
  { file: ".golangci.yml", selects: [VERSIONED, "lint-go", "scripts linters"] },
  {
    file: ".oxlintrc.json",
    selects: [VERSIONED, "lint-typescript", "scripts linters", "scripts scripts"],
  },
  { file: ".oxfmtrc.json", selects: [VERSIONED] },
  { file: "scripts/setup.sh", selects: ["scripts container", "scripts setup"] },
  {
    file: ".agents/skills/clean/scripts/clean-inventory.mjs",
    selects: [VERSIONED, "scripts skill clean"],
  },
  { file: ".agents/skills/clean/SKILL.md", selects: [VERSIONED] },
  {
    file: ".agents/skills/wiki/scripts/wiki-text-lint.mjs",
    selects: [VERSIONED, "scripts skill wiki"],
  },
  {
    file: ".agents/skills/engineering-principles/SKILL.md",
    selects: [VERSIONED, "scripts skill engineering-principles"],
  },
  { file: ".github/workflows/codeql.yml", selects: [VERSIONED, "scripts caches"] },
];

/**
 * Files whose change touches every step.
 * @type {readonly string[]}
 */
const readByEverything = [
  // Git applies it to other files when it checks them out, in the folder where it stands.
  ".gitattributes",
  ".github/actions/setup/action.yml",
  ".github/workflows/ci.yml",
  "examples/node-cli/.gitattributes",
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
  {
    make: async () => {
      await changeJson("package.json", ({ devDependencies, optionalDependencies, ...content }) => {
        const groups = /** @type {readonly object[]} */ ([devDependencies, optionalDependencies]);
        const together = Object.fromEntries(groups.flatMap((group) => Object.entries(group)));
        return { ...content, devDependencies: together };
      });
    },
    title: "the solver packages in another field of package.json",
  },
  {
    make: async () => {
      await changeJson("package-lock.json", (content) => ({ ...content, lockfileVersion: 1 }));
    },
    title: "a field of the lock file that is no package",
  },
  {
    make: async () => {
      await changeJson("package-lock.json", (content) => {
        const locked = /** @type {object} */ (content.packages);
        return { ...content, packages: { ...locked, "packages/types": { license: "none" } } };
      });
    },
    title: "the entry of a package of ours in the lock file",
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

// These read the text of the lock file, so a new version of any package selects them.
const LOCKED = [
  "scripts affected",
  "scripts audit",
  "scripts audit-program",
  "scripts run",
  VERSIONED,
];
// The linter for TypeScript and the test that runs both linters.
const LINTED = ["lint-typescript", "scripts linters"];

/**
 * An npm package, and the steps that its new version selects besides those that every change of the lock file selects.
 * @type {readonly { readonly name: string, readonly selects: readonly string[] }[]}
 */
const packages = [
  // A fixture names these types by "node", in tsconfig.json or by a module.
  {
    name: "@types/node",
    selects: ["fixtures loops-wrong", "fixtures steel-thread-buggy", "lint-typescript"],
  },
  { name: "@types/react", selects: ["fixtures coverage-jsx-and-packages", "go analyze"] },
  { name: "oxfmt", selects: [] },
  { name: "oxlint", selects: [...LINTED, "scripts scripts"] },
  // The linter needs it, and the root does not name it.
  { name: "@oxlint-tsgolint/linux-x64", selects: [...LINTED, "scripts scripts"] },
  { name: "ttsc", selects: [...GO_NAMES, ...COMPILED, ...LINTED, "lint-go"] },
  // The compiler ttsc needs it, so it selects what uses ttsc. The examples have a TypeScript of their own.
  {
    name: "typescript",
    selects: [
      ...GO_NAMES,
      ...COMPILED,
      ...LINTED,
      "lint-go",
      "scripts elements",
      "scripts scripts",
      "scripts wrong-programs",
    ],
  },
];

export {
  ALWAYS,
  EVERYTHING,
  EXAMPLE_SOURCE,
  FIXTURE_SOURCE,
  LOCKED,
  PLUGIN,
  cases,
  packages,
  readByEverything,
  unjudged,
};
