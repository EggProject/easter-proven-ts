// Tests of refuseFailures and findDoubts in scripts/installed-packages.mjs through scripts/audit.mjs, against a fake registry: a peer dependency in whose place another package stands. When npm cannot get it, npm keeps the other package without a word.
import {
  LATEST,
  OPTIONAL_PEER,
  REPAIRED,
  VERSION,
  VULNERABLE,
  WITHOUT_LIST,
  WITH_ONE_VERSION,
  WITH_OPTIONAL_PEER,
  addressOf,
} from "./audit-registry.mjs";
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import { MEMBER, checkProject, entryOf, lockFileWith } from "./audit-checkout.mjs";
import { NOT_CHECKED } from "#scripts/audit.mjs";
import assert from "node:assert/strict";
import { test } from "node:test";

const [LOCK_FILE] = LOCK_FILES;
const PEER = "peer";
const VULNERABLE_ADDRESS = addressOf(VULNERABLE, VERSION);

/**
 * Entries of a lock file.
 * @typedef {Readonly<Record<string, import("./audit-checkout.mjs").Entry>>} Entries
 */

/**
 * The entries of a package that asks for any version of other ones, and of a package below it that asks for certain ones. npm keeps those that the project asks for.
 * @param {{ readonly peerDependencies: Readonly<Record<string, string>>, readonly peerDependenciesMeta?: unknown }} fields - How the package below asks for them.
 * @returns {Entries} The entries.
 */
const conflictOf = (fields) => {
  const any = Object.keys(fields.peerDependencies).map(
    (name) => /** @type {const} */ ([name, "*"]),
  );
  const outer = { dependencies: { inner: VERSION }, peerDependencies: Object.fromEntries(any) };
  return {
    "node_modules/outer": { ...entryOf("outer"), ...outer },
    "node_modules/outer/node_modules/inner": { ...entryOf("inner"), ...fields },
  };
};

/**
 * Checks a project with a package that has another package in the place of its peer dependency.
 * @param {string} source - What is asked for.
 * @param {Entries} [others] - Other entries of the lock file.
 * @returns {Promise<string>} The report.
 */
const reportAbout = async (source, others) => {
  const asking = { ...entryOf("other"), peerDependencies: { tool: source } };
  const entries = {
    ...others,
    "node_modules/other": asking,
    "node_modules/other/node_modules/tool": entryOf("tool"),
  };
  const lockFile = lockFileWith("third", {}, entries);
  const { report, status } = await checkProject({ [LOCK_FILE]: lockFile });
  assert.equal(status, NOT_CHECKED, report);
  return report;
};

await test("a peer dependency that npm cannot get fails, although npm goes on", async () => {
  const conflict = conflictOf({ peerDependencies: { [PEER]: `npm:tool@${REPAIRED}` } });
  // With it npm also asks the registry about the package tool, and the registry has the version REPAIRED of it. So only the source is reported.
  const others = { ...conflict, [`node_modules/${PEER}`]: entryOf(PEER) };
  await Promise.all(
    // No version of the registry fits the last three, but one can be published.
    [
      VULNERABLE_ADDRESS,
      "github:example/tool",
      "^9.0.0",
      "npm:second@^9.0.0",
      `npm:${WITH_ONE_VERSION}@${REPAIRED}`,
    ].map(async (source) => {
      const reports = await Promise.all([reportAbout(source), reportAbout(source, others)]);
      for (const report of reports) {
        const lines = report.split("\n").filter((line) => line.includes("npm installs without"));
        assert.deepEqual(lines, [`  npm installs without "${source}" from node_modules/other`]);
      }
    }),
  );
});

await test("a question that the registry does not answer fails, although npm goes on", async () => {
  const report = await reportAbout(`npm:${WITHOUT_LIST}@${VERSION}`);
  assert.match(report, /The registry gave npm no usable answer\..*\/without-list$/mu);
});

// The package eslint-plugin-jsdoc is such a case in this repository: it asks for any TypeScript, and a package below it for an older one.
await test("a peer dependency on another version passes, as npm installs it", async (context) => {
  const cases = {
    "a tag": { peerDependencies: { [PEER]: LATEST } },
    "a version": { peerDependencies: { [PEER]: REPAIRED } },
    "an optional one": {
      peerDependencies: { [PEER]: REPAIRED },
      peerDependenciesMeta: { [PEER]: { optional: true } },
    },
    "another package": { peerDependencies: { [PEER]: `npm:tool@${REPAIRED}` } },
  };
  await Promise.all(
    Object.entries(cases).map(async ([name, fields]) => {
      await context.test(name, async () => {
        const lockFile = lockFileWith(PEER, {}, conflictOf(fields));
        const { report, status } = await checkProject({ [LOCK_FILE]: lockFile });
        assert.equal(status, SUCCESS, report);
      });
    }),
  );
});

await test("a folder outside of the project passes, because npm asks for nothing in it", async () => {
  const text = JSON.stringify({ peerDependencies: { absent: VERSION } });
  const link = { link: true, resolved: "../outside" };
  const others = { "../outside": {}, "node_modules/outside": link };
  const { report, status } = await checkProject({
    "outside/package.json": text,
    [`project/${LOCK_FILE}`]: lockFileWith("tool", {}, others),
  });
  assert.equal(status, SUCCESS, report);
});

// The field bundleDependencies makes npm compare the entry with what the package outer asks for, and not with the field overrides. So npm looks for the package again, and for its optional peer dependency.
await test("an optional peer dependency on an address fails when npm looks for it", async () => {
  const outer = { ...entryOf("outer"), dependencies: { [WITH_OPTIONAL_PEER]: "^9.0.0" } };
  const inner = { ...entryOf(WITH_OPTIONAL_PEER), ...OPTIONAL_PEER };
  const lockFile = lockFileWith(
    "tool",
    {},
    { "node_modules/outer": outer, [`node_modules/${WITH_OPTIONAL_PEER}`]: inner },
  );
  const project = {
    bundleDependencies: [WITH_OPTIONAL_PEER],
    dependencies: { outer: VERSION, tool: VERSION },
    overrides: { [WITH_OPTIONAL_PEER]: { ".": VERSION, tool: VULNERABLE_ADDRESS } },
    workspaces: [MEMBER],
  };
  const { report, status } = await checkProject({
    [LOCK_FILE]: lockFile,
    "package.json": JSON.stringify(project),
  });
  assert.equal(status, NOT_CHECKED, report);
  assert.ok(report.includes(`npm installs without "${VULNERABLE_ADDRESS}"`), report);
});
