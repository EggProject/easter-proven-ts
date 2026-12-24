// Tests of scripts/package-sources.mjs through scripts/audit.mjs, against a fake registry: a dependency that npm takes from another place than the registry is refused, wherever it is stated.
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import {
  MEMBER,
  VERSION,
  VULNERABLE,
  addressOf,
  digestOf,
  lockFileWith,
  startRegistry,
  withCheckout,
} from "./audit-registry.mjs";
import { NOT_CHECKED, audit } from "#scripts/audit.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { test } from "node:test";

const [LOCK_FILE] = LOCK_FILES;
const VULNERABLE_ADDRESS = addressOf(VULNERABLE, VERSION);

// The installation takes the package from there, whatever address the lock file states.
const OTHER_SOURCES = [
  VULNERABLE_ADDRESS,
  "github:owner/tool#1.0.0",
  "owner/tool",
  "git+ssh://git@example.org/tool.git",
  "https://example.org/tool?npm:",
  // The address is read without the line break.
  "\nhttps://example.org/tool.git",
  "git\n+https://example.org/tool.git",
  "file:tool.tgz",
  "tool.TAR",
  "tool.tar.gz",
  "file:folder",
  "./folder",
  ".folder",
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

// The path of each one is the path of a linked folder, and npm does not read it as one.
const NO_FOLDERS = ["owner/tool", "https://example.org/tool", "file:tool.tgz"];

await test("a repository, an address or an archive with the path of a linked folder fails", async (context) => {
  await Promise.all(
    NO_FOLDERS.map(async (source) => {
      await context.test(source, async () => {
        const folder = path.normalize(source.replace("file:", ""));
        const link = { link: true, resolved: folder };
        const files = {
          [LOCK_FILE]: lockFileWith("tool", {}, { "node_modules/own": link }),
          [`${folder}/package.json`]: "{}",
          "package.json": JSON.stringify({ dependencies: { tool: source } }),
        };
        await assertOtherSource(files, `package.json takes it from ${source}`);
      });
    }),
  );
});

// The entry of a package that depends on the tool.
const OTHER = {
  integrity: digestOf("other", VERSION),
  resolved: addressOf("other", VERSION),
  version: VERSION,
};

await test("each field of each package.json of ours and of each entry is read", async (context) => {
  await Promise.all(
    FIELDS.map(async (field) => {
      await context.test(field, async () => {
        const project = { [field]: { tool: VULNERABLE_ADDRESS } };
        const text = JSON.stringify(project);
        const own = `${MEMBER}/package.json`;
        const reason = `takes it from ${VULNERABLE_ADDRESS}`;
        const lockFile = lockFileWith(
          "tool",
          {},
          { "node_modules/other": { ...OTHER, ...project } },
        );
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

await test("the package.json of a linked folder is read, whatever the folder is called", async (context) => {
  await Promise.all(
    ["my_node_modules/own", "folder/node_modules/own"].map(async (folder) => {
      await context.test(folder, async () => {
        const link = { link: true, resolved: folder };
        const own = `${folder}/package.json`;
        const files = {
          [LOCK_FILE]: lockFileWith("tool", {}, { "node_modules/own": link }),
          [own]: JSON.stringify({ dependencies: { tool: VULNERABLE_ADDRESS } }),
        };
        await assertOtherSource(files, `${own} takes it from ${VULNERABLE_ADDRESS}`);
      });
    }),
  );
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
