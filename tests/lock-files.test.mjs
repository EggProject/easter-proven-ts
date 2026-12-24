// Tests of scripts/lock-files.mjs through scripts/audit.mjs, against a fake registry: a lock file whose entries do not state what is installed is not taken for one without a vulnerability.
import {
  CONTAINERS,
  LATEST,
  MEMBER,
  REPAIRED,
  VERSION,
  VULNERABLE,
  addressOf,
  lockFileWith,
  startRegistry,
  withCheckout,
} from "./audit-registry.mjs";
import { FOUND, NOT_CHECKED, audit } from "#scripts/audit.mjs";
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import assert from "node:assert/strict";
import { startServer } from "./fake-server.mjs";
import { test } from "node:test";

const [LOCK_FILE, SHRINKWRAP] = LOCK_FILES;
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
const CONTAINER = "it brings other packages with it";
const OTHER_LETTERS = VULNERABLE.toUpperCase();
const HIDDEN_NAME = `./${VULNERABLE}`;
const HIDDEN_VERSION = `${VERSION}.tgz?ignored=`;
const UNJUDGED_LOCK_FILES = {
  "a lock file of npm 6": { reason: "has no field packages", text: "{}" },
  "a lock file that is no JSON": { reason: "SyntaxError", text: "{" },
  "a name in other letters": changed(`the registry calls it ${VULNERABLE} ${VERSION}`, "tool", {
    name: OTHER_LETTERS,
    resolved: VULNERABLE_ADDRESS,
  }),
  "a name that the address does not keep": changed(NOT_KNOWN, "tool", {
    name: HIDDEN_NAME,
    resolved: addressOf(HIDDEN_NAME, VERSION),
  }),
  "a package with its own lock file": changed(CONTAINER, "tool", { hasShrinkwrap: 1 }),
  "a package with its own lock file, otherwise spelled": changed(CONTAINER, "tool", {
    _hasShrinkwrap: 1,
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
  ...Object.fromEntries(
    Object.keys(CONTAINERS).map((name) => {
      const lockFile = changed(CONTAINER, name, {});
      return [`the package ${name}`, lockFile];
    }),
  ),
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

// The installation takes the package from there, whatever address the lock file states.
const OTHER_SOURCES = [
  VULNERABLE_ADDRESS,
  "github:owner/tool#1.0.0",
  "owner/tool",
  "git+ssh://git@example.org/tool.git",
  // The address is read without the line break.
  "\nhttps://example.org/tool.git",
  "git\n+https://example.org/tool.git",
  "file:tool.tgz",
  "tool.TAR",
  "tool.tar.gz",
  "file:folder",
  "./folder",
];
const FIELDS = [
  "dependencies",
  "devDependencies",
  "optionalDependencies",
  "overrides",
  "peerDependencies",
];

/**
 * Checks a project that takes the dependency tool from elsewhere than its entry in the lock file states.
 * @param {Readonly<Record<string, string>>} files - The files that differ.
 * @param {string} reason - The reason in the report.
 */
const assertOtherSource = async (files, reason) => {
  using registry = await startRegistry("high");
  await withCheckout({ [LOCK_FILE]: lockFileWith("tool"), ...files }, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, NOT_CHECKED);
    assert.ok(lines.join("\n").includes(`  tool: ${reason}`), lines.join("\n"));
  });
};

await test("a dependency that does not come from the registry fails", async (context) => {
  await Promise.all(
    OTHER_SOURCES.map(async (source) => {
      await context.test(source, async () => {
        const project = JSON.stringify({ dependencies: { tool: source } });
        await assertOtherSource(
          { "package.json": project },
          `package.json takes it from ${source}`,
        );
      });
    }),
  );
});

await test("each field of each package.json of ours and of each entry is read", async (context) => {
  await Promise.all(
    FIELDS.map(async (field) => {
      await context.test(field, async () => {
        const project = { [field]: { tool: VULNERABLE_ADDRESS } };
        const text = JSON.stringify(project);
        const own = `${MEMBER}/package.json`;
        const reason = `takes it from ${VULNERABLE_ADDRESS}`;
        const entry = { ...project, resolved: addressOf("other", VERSION), version: VERSION };
        const lockFile = lockFileWith("tool", {}, { "node_modules/other": entry });
        const entryReason = `the entry "node_modules/other" of the lock file ${reason}`;
        await assertOtherSource({ "package.json": text }, `package.json ${reason}`);
        await assertOtherSource({ [own]: text }, `${own} ${reason}`);
        await assertOtherSource({ [LOCK_FILE]: lockFile }, entryReason);
      });
    }),
  );
  await context.test("a group inside of overrides", async () => {
    const project = JSON.stringify({ overrides: { other: { tool: VULNERABLE_ADDRESS } } });
    const reason = `package.json takes it from ${VULNERABLE_ADDRESS}`;
    await assertOtherSource({ "package.json": project }, reason);
  });
});

await test("a lock file whose name has other letters is checked too", async () => {
  using registry = await startRegistry("high");
  const files = { [LOCK_FILE]: lockFileWith("tool") };
  const name = `folder/${SHRINKWRAP.toUpperCase()}`;
  await withCheckout({ ...files, [name]: lockFileWith(VULNERABLE) }, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, FOUND, lines.join("\n"));
  });
});

await test("versions, other names and linked folders pass", async () => {
  using registry = await startRegistry("high");
  const dependencies = {
    alias: "npm:@scope/tool@1.0.0",
    file: `file:${MEMBER}`,
    folder: `./${MEMBER}/`,
    range: ">=1.0.0 <2 || ^3.0.0",
    tag: "latest",
  };
  const overrides = { tool: "$tool" };
  const files = {
    [LOCK_FILE]: lockFileWith("tool"),
    [`${MEMBER}/package.json`]: JSON.stringify({ dependencies: { itself: `file:../${MEMBER}` } }),
    "package.json": JSON.stringify({ dependencies, overrides }),
  };
  await withCheckout(files, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, SUCCESS, lines.join("\n"));
  });
});

const LINKS = {
  "a link in the folder of the packages": "node_modules/other",
  "a link outside of it": "documents",
};

await test("a link does not hide the package that it leads to", async (context) => {
  using registry = await startRegistry("high");
  await Promise.all(
    Object.entries(LINKS).map(async ([name, location]) => {
      await context.test(name, async () => {
        const link = { link: 1, resolved: `node_modules/${VULNERABLE}` };
        const text = lockFileWith(VULNERABLE, {}, { [location]: link });
        await withCheckout({ [LOCK_FILE]: text }, async (root) => {
          const { lines, status } = await audit(root, registry.address);
          assert.equal(status, FOUND, lines.join("\n"));
        });
      });
    }),
  );
});

await test("a project without a dependency passes", async () => {
  using registry = await startRegistry("high");
  const text = JSON.stringify({ lockfileVersion: 3, packages: { "": { name: "project" } } });
  await withCheckout({ [LOCK_FILE]: text }, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, SUCCESS, lines.join("\n"));
  });
});

// The answers of the registry that say nothing about the package.
const UNUSABLE = {
  "a text that is no JSON": { body: "<html>", status: 200 },
  "an error of the registry": { body: {}, status: 503 },
  "too many questions": { body: {}, status: 429 },
};

await test("an unusable answer about a package says that the check can run again", async (context) => {
  await Promise.all(
    Object.entries(UNUSABLE).map(async ([name, answer]) => {
      await context.test(name, async () => {
        const { address, close } = await startServer(() => answer);
        try {
          await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
            const { lines, status } = await audit(root, `${address}/`);
            assert.equal(status, NOT_CHECKED);
            const reason = `The registry gave no usable answer about tool ${VERSION}. Run the check again.`;
            assert.ok(lines.join("\n").includes(reason), lines.join("\n"));
          });
        } finally {
          close();
        }
      });
    }),
  );
});
