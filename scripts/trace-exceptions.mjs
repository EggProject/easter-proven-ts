// Where a traced task may differ from what turbo.json states, each with the reason. scripts/trace.mjs applies them.
import { FIXTURES_PATH, KNOWN_HOLE_PREFIX, PLUGIN_GO_PATH, REPOSITORY_ROOT } from "./settings.mjs";
import path from "node:path";

const FIXTURES = `${path.relative(REPOSITORY_ROOT, FIXTURES_PATH)}/`;
const PLUGIN = path.relative(REPOSITORY_ROOT, PLUGIN_GO_PATH);
const PACKAGE_MODULES = "loophole-package-modules";
const LINKED_BY_NAME = [
  `${KNOWN_HOLE_PREFIX}silent-resolution-modules`,
  "loophole-side-effect-import",
];

/**
 * What a task reads although a change of it cannot change its result: every task, or those that the entry names.
 * @type {readonly { readonly file: RegExp, readonly reason: string, readonly task?: RegExp }[]}
 */
const READ_WITHOUT_EFFECT = [
  {
    file: /^package(?:-lock)?\.json$/u,
    reason:
      "Turborepo runs what a change of their packages and commands affects, and scripts/cache-key.mjs has the rest of package.json",
  },
  {
    file: new RegExp(String.raw`^${PLUGIN}/.*_test\.go$`, "u"),
    reason: "Go lists the test files of every package, and compiles only those of the tested one",
    task: /#check:(?:go:|scripts:language-programs$)/u,
  },
  {
    file: /^\.claude\/(?:skills)?$/u,
    reason:
      "a link to the skills: Oxlint and Go see it and leave out what it leads to, and Turborepo would count every file of the skills for it",
  },
  {
    file: /^(?:scripts|tests)\/[^/]+\.mjs$/u,
    reason: "Oxlint looks into the folders for settings of its own before it names its rules",
    task: /#check:scripts:documentation$/u,
  },
  {
    file: new RegExp(String.raw`^${FIXTURES}[^/]+/package\.json$`, "u"),
    reason:
      "npm looks at every package of the root to see whether the example is one of them, and a new one changes the package.json of the root",
    task: /#check:(?:examples:.+|lint-typescript)$/u,
  },
  {
    file: /^anon_inode:/u,
    reason:
      "lsof looks for a file with the name that Linux gives to what another process has open and what is no file",
    task: /#check:scripts:skill-clean$/u,
  },
  {
    file: new RegExp(String.raw`^${FIXTURES}(?:${LINKED_BY_NAME.join("|")})/`, "u"),
    reason:
      "the plugin looks for files in the folder of the packages, where these two have a link without a scope, and a link is asked where it leads; whoever renames one changes package-lock.json too",
    task: /#check:(?:fixtures|go:analyze|scripts:language-programs)$/u,
  },
  {
    file: new RegExp(String.raw`^${FIXTURES}[^/]+/$`, "u"),
    reason:
      "a fixture that imports a function of the library makes the plugin look at the folder of our packages in node_modules, where npm has a link to every fixture, and a link is asked where it leads; whoever adds or renames one changes package-lock.json too",
    task: /#check:fixtures$/u,
  },
];

/**
 * Files that run a task again although it does not read them.
 * @type {readonly { readonly task: RegExp, readonly used: RegExp, readonly reason: string }[]}
 */
const STATED_WITHOUT_USE = [
  {
    reason: "they run for every change, because a page can link to every file and every folder",
    task: /#check:scripts:repository$/u,
    used: /^/u,
  },
  {
    reason: "it runs for every change, because Oxfmt decides itself which files it formats",
    task: /#check:format$/u,
    used: /^/u,
  },
  {
    reason:
      "mise reads them to choose golangci-lint, unless the folder of the chosen one already stands in the PATH",
    task: /#check:(?:lint-go|scripts:linters)$/u,
    used: /^mise\.(?:lock|toml)$/u,
  },
  {
    reason: "a few fixtures use no type of the library, and all of them are stated alike",
    task: /#check:fixtures$/u,
    used: /^packages\/types\//u,
  },
  {
    reason:
      "a fixture without an import that a bundler can lead elsewhere asks for no configuration above its own, and all of them are stated alike",
    task: /#check:fixtures$/u,
    used: /^tsconfig\.json$/u,
  },
  {
    reason: "it belongs to a package of the fixture, of which only the declarations are read",
    task: /#check:fixtures$/u,
    used: new RegExp(String.raw`^${FIXTURES}[^/]+/vendor/.+\.js$`, "u"),
  },
  {
    reason: "the declaration beside it says what it exports, and only that is read",
    task: /\/fixture-coverage-calls#check:fixtures$/u,
    used: new RegExp(String.raw`^${FIXTURES}coverage-calls/declared/lowest\.js$`, "u"),
  },
  {
    reason:
      "a bundler would run it in place of the package: the plugin refuses the import because the file exists, and does not read it",
    task: new RegExp(`/fixture-${PACKAGE_MODULES}#check:fixtures$`, "u"),
    used: new RegExp(String.raw`^${FIXTURES}${PACKAGE_MODULES}/own/.+\.mjs$`, "u"),
  },
];

export { READ_WITHOUT_EFFECT, STATED_WITHOUT_USE };
