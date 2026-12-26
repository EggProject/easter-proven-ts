// Where a traced step may differ from what scripts/steps.mjs states, each with the reason. scripts/trace.mjs applies them.
import { FIXTURES, PLUGIN_GO } from "./step-inputs.mjs";
import { KNOWN_HOLE_PREFIX } from "./settings.mjs";

const PACKAGE_MODULES = `${KNOWN_HOLE_PREFIX}silent-package-modules`;

/**
 * What a step reads, of the repository or of an npm package, although a change of it cannot change its result: every step, or those that the entry names.
 * @type {readonly { readonly file: RegExp, readonly reason: string, readonly step?: RegExp }[]}
 */
const READ_WITHOUT_EFFECT = [
  {
    file: /^package(?:-lock)?\.json$/u,
    reason: "scripts/changes.mjs judges them by what changed in them",
  },
  {
    file: new RegExp(String.raw`^${PLUGIN_GO}.*_test\.go$`, "u"),
    reason:
      "Go and ttsc list the test files of every package, and compile only those of the tested one",
  },
  {
    file: /^(?:scripts|tests)\/[^/]+\.mjs$/u,
    reason: "Oxlint looks into the folders for settings of its own before it names its rules",
    step: /^scripts scripts$/u,
  },
  {
    file: /^node_modules\/ms\//u,
    reason:
      "Vite looks for ms in every folder above and uses its own function when there is none; it only writes the times in the output for DEBUG",
    step: /^examples .*vite$/u,
  },
];

/**
 * Files and npm packages that select a step although it does not read them.
 * @type {readonly { readonly step: RegExp, readonly used: RegExp, readonly reason: string }[]}
 */
const STATED_WITHOUT_USE = [
  {
    reason: "it runs for every change, because a page can link to every file and every folder",
    step: /^scripts wiki$/u,
    used: /^/u,
  },
  {
    reason: "it runs for every change, because Oxfmt decides itself which files it formats",
    step: /^format$/u,
    used: /^(?!oxfmt$)/u,
  },
  {
    reason:
      "ttsc reads the version in its package.json, and starts its program only for some builds",
    step: /^(?:fixtures|renaming|solver)/u,
    used: /^typescript$/u,
  },
  {
    reason: "it proves that the plugin does not run, so no file of it is read while it passes",
    step: /^fixtures config-disabled$/u,
    used: /^packages\/(?:plugin|z3-[^/]+)\//u,
  },
  {
    reason: "a few fixtures use no type of the library, and all of them are stated alike",
    step: /^fixtures /u,
    used: /^packages\/types\//u,
  },
  {
    reason: "it belongs to a package of the fixture, of which only the declarations are read",
    step: /^fixtures /u,
    used: new RegExp(String.raw`^${FIXTURES}[^/]+/vendor/.+\.js$`, "u"),
  },
  {
    reason: "the declaration beside it says what it exports, and only that is read",
    step: /^fixtures coverage-calls$/u,
    used: new RegExp(String.raw`^${FIXTURES}coverage-calls/declared/lowest\.js$`, "u"),
  },
  {
    reason:
      "a bundler would use it in place of the package, and the fixture shows that the plugin does not see that",
    step: new RegExp(`^fixtures ${PACKAGE_MODULES}$`, "u"),
    used: new RegExp(String.raw`^${FIXTURES}${PACKAGE_MODULES}/own/.+\.mjs$`, "u"),
  },
  {
    reason:
      "it imports the package.json, and the trace cannot tell that from the look of TypeScript into the one of every package",
    step: /^fixtures coverage-ecmascript-modules$/u,
    used: /^effect$/u,
  },
  {
    reason: "it is compiled and does not run, so only the types of the package are read",
    step: new RegExp(
      `^fixtures (?:coverage-jsx-and-packages|ownership-inferred|${PACKAGE_MODULES})$`,
      "u",
    ),
    used: /^react$/u,
  },
];

export { READ_WITHOUT_EFFECT, STATED_WITHOUT_USE };
