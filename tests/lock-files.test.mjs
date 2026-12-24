// Tests of scripts/lock-files.mjs through scripts/audit.mjs, against a fake registry: a lock file whose entries do not state what is installed is not taken for one without a vulnerability.
import {
  CONTAINER,
  LATEST,
  REPAIRED,
  VERSION,
  VULNERABLE,
  addressOf,
  lockFileWith,
  startRegistry,
  withCheckout,
} from "./audit-registry.mjs";
import { FOUND, NOT_CHECKED, audit } from "#scripts/audit.mjs";
import { LOCK_FILES } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import { test } from "node:test";

const [LOCK_FILE] = LOCK_FILES;
const FIRST = 0;
const VULNERABLE_ADDRESS = addressOf(VULNERABLE, VERSION);
// A field with this value is not written.
const { MISSING } = /** @type {Readonly<Record<string, undefined>>} */ ({});
/**
 * A lock file whose only package has a changed entry.
 * @param {string} reason - The reason why npm audit cannot judge the entry.
 * @param {string} tool - The name of the package.
 * @param {Readonly<Record<string, unknown>>} changes - The fields that differ from what npm writes.
 * @returns {{ readonly reason: string, readonly text: string }} The reason and the text of the lock file.
 */
const changed = (reason, tool, changes) => {
  const text = lockFileWith(tool, changes);
  return { reason: `node_modules/${tool}: ${reason}`, text };
};

const NOT_KNOWN = "the registry answers 404 for this name and version";
const TOOL_ADDRESS = `the registry has it at ${addressOf("tool", VERSION)}`;
const HIDDEN_NAME = `./${VULNERABLE}`;
const HIDDEN_VERSION = `${VERSION}.tgz?ignored=`;
const UNJUDGED_LOCK_FILES = {
  "a link to an installed package": {
    reason: "node_modules/tool: it links to an installed package",
    text: lockFileWith(
      "tool",
      { link: true, resolved: `node_modules/${VULNERABLE}` },
      { [`node_modules/${VULNERABLE}`]: { resolved: VULNERABLE_ADDRESS, version: VERSION } },
    ),
  },
  "a lock file that is no JSON": { reason: "SyntaxError", text: "{" },
  "a lock file without a package": { reason: "names no package", text: "{}" },
  "a name that the address does not keep": changed(NOT_KNOWN, "tool", {
    name: HIDDEN_NAME,
    resolved: addressOf(HIDDEN_NAME, VERSION),
  }),
  "a package that contains others": changed("it contains other packages", CONTAINER, {}),
  "a package with its own lock file": changed("it brings a lock file of its own", "tool", {
    hasShrinkwrap: true,
  }),
  "a tag instead of a version": changed(
    `the registry calls it ${VULNERABLE} ${REPAIRED}`,
    VULNERABLE,
    { resolved: addressOf(VULNERABLE, REPAIRED), version: LATEST },
  ),
  "a version that the address does not keep": changed(NOT_KNOWN, VULNERABLE, {
    resolved: addressOf(VULNERABLE, HIDDEN_VERSION),
    version: HIDDEN_VERSION,
  }),
  "an address of another package": changed(TOOL_ADDRESS, "tool", { resolved: VULNERABLE_ADDRESS }),
  "an address of another registry": changed(TOOL_ADDRESS, "tool", {
    resolved: `https://registry.example/tool/-/tool-${VERSION}.tgz`,
  }),
  "an address of another version": changed(
    `the registry has it at ${addressOf(VULNERABLE, REPAIRED)}`,
    VULNERABLE,
    { version: REPAIRED },
  ),
  "no address": changed(TOOL_ADDRESS, "tool", { resolved: MISSING }),
  "no version": changed(NOT_KNOWN, VULNERABLE, { version: MISSING }),
};

await test("a lock file that npm audit cannot judge fails, and not as a finding", async (context) => {
  using registry = await startRegistry("high");
  await Promise.all(
    Object.entries(UNJUDGED_LOCK_FILES).map(async ([name, { reason, text }]) => {
      await context.test(name, async () => {
        await withCheckout({ [LOCK_FILE]: text }, async (root) => {
          const { lines, status } = await audit(root, registry.address);
          assert.equal(status, NOT_CHECKED);
          assert.equal(lines.at(FIRST), `${LOCK_FILE}: NOT CHECKED`);
          assert.ok(lines.join("\n").includes(reason), lines.join("\n"));
        });
      });
    }),
  );
  assert.deepEqual(registry.asked, []);
});

await test("a package under another name is found by its own name", async () => {
  using registry = await startRegistry("high");
  const changes = { name: VULNERABLE, resolved: VULNERABLE_ADDRESS };
  await withCheckout({ [LOCK_FILE]: lockFileWith("tool", changes) }, async (root) => {
    const { status } = await audit(root, registry.address);
    assert.equal(status, FOUND);
  });
});
