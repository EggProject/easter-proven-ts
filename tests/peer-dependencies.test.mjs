// Tests of findDoubts in scripts/installed-packages.mjs through scripts/audit.mjs, against a fake registry: a peer dependency in whose place another package stands. When npm cannot get it, npm keeps the other package without a word.
import {
  LATEST,
  REPAIRED,
  VERSION,
  VULNERABLE,
  WITHOUT_LIST,
  addressOf,
} from "./audit-registry.mjs";
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import { checkProject, entryOf, lockFileWith } from "./audit-checkout.mjs";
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
 * The entries of a package that asks for any version of the package PEER, and of a package below it that asks for a certain one. npm keeps the one that the project asks for.
 * @param {Readonly<Record<string, unknown>>} fields - How the package below asks for it.
 * @returns {Entries} The entries.
 */
const conflictOf = (fields) => {
  const outer = { dependencies: { inner: VERSION }, peerDependencies: { [PEER]: "*" } };
  return {
    "node_modules/outer": { ...entryOf("outer"), ...outer },
    "node_modules/outer/node_modules/inner": { ...entryOf("inner"), ...fields },
  };
};

/**
 * Checks a project with a package that has another package in the place of its peer dependency.
 * @param {string} name - The name of the dependency.
 * @param {string} source - What is asked for.
 * @param {Entries} [others] - Other entries of the lock file.
 */
const assertDoubted = async (name, source, others) => {
  const dependent = "node_modules/other";
  const lockFile = lockFileWith(
    "third",
    {},
    {
      ...others,
      [`${dependent}/node_modules/${name}`]: entryOf(name),
      [dependent]: { ...entryOf("other"), peerDependencies: { [name]: source } },
    },
  );
  const { report, status } = await checkProject({ [LOCK_FILE]: lockFile });
  assert.equal(status, NOT_CHECKED);
  assert.ok(report.includes(`npm installs without "${source}" from ${dependent}`), report);
};

await test("a peer dependency that npm cannot get fails, although npm goes on", async () => {
  await assertDoubted("tool", VULNERABLE_ADDRESS);
  await assertDoubted(WITHOUT_LIST, VERSION);
  await assertDoubted("tool", `npm:${WITHOUT_LIST}@${VERSION}`);
  // No version of the registry fits, but one can be published.
  await assertDoubted("tool", "^9.0.0");
});

await test("an answer of the registry about another package does not count", async () => {
  const conflict = conflictOf({ peerDependencies: { [PEER]: `npm:tool@${REPAIRED}` } });
  const others = { ...conflict, [`node_modules/${PEER}`]: entryOf(PEER) };
  await assertDoubted("tool", VULNERABLE_ADDRESS, others);
  await assertDoubted("tool", "github:example/tool", others);
  await assertDoubted(WITHOUT_LIST, VERSION, others);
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

await test("a folder outside of the project passes, because npm installs nothing for it", async () => {
  const text = JSON.stringify({ peerDependencies: { absent: VERSION } });
  const link = { link: true, resolved: "../outside" };
  const others = { "../outside": {}, "node_modules/outside": link };
  const { report, status } = await checkProject({
    "outside/package.json": text,
    [`project/${LOCK_FILE}`]: lockFileWith("tool", {}, others),
  });
  assert.equal(status, SUCCESS, report);
});
