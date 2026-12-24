// Tests of scripts/replaced-packages.mjs through scripts/audit.mjs, against a fake registry: a package that the installation replaces, although its entry in the lock file stays right, is refused.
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
import { writeFile } from "node:fs/promises";

const [LOCK_FILE] = LOCK_FILES;
const VULNERABLE_ADDRESS = addressOf(VULNERABLE, VERSION);
const LINK = { link: true, resolved: MEMBER };
const ROOT = "the root project";
const OWN_PACKAGE = `${MEMBER}/package.json`;

/**
 * What npm writes about a package.
 * @param {string} name - The name of the package.
 * @returns {Readonly<Record<string, unknown>>} The entry.
 */
const entryOf = (name) => {
  const [integrity, resolved] = [digestOf(name, VERSION), addressOf(name, VERSION)];
  return { integrity, resolved, version: VERSION };
};

/**
 * Checks a project.
 * @param {Readonly<Record<string, string>>} files - The files that differ from the lock file with the package tool.
 * @param {(root: string) => Promise<void>} [prepare] - What happens to the checkout before.
 * @returns {Promise<{ readonly report: string, readonly status: number }>} The result.
 */
const check = async (files, prepare) => {
  using registry = await startRegistry("high");
  const results = { report: "", status: NOT_CHECKED };
  await withCheckout({ [LOCK_FILE]: lockFileWith("tool"), ...files }, async (root) => {
    await prepare?.(root);
    const { lines, status } = await audit(root, registry.address);
    Object.assign(results, { report: lines.join("\n"), status });
  });
  return results;
};

/**
 * Checks a project whose installation replaces the package tool.
 * @param {Readonly<Record<string, string>>} files - The files that differ.
 * @param {string} source - What is asked for instead.
 * @param {string} dependent - Who asks for it.
 */
const assertReplaced = async (files, source, dependent) => {
  const { report, status } = await check(files);
  const reason = `  tool: it is not what is asked for: ${JSON.stringify(source)} from ${dependent}`;
  assert.equal(status, NOT_CHECKED);
  assert.ok(report.includes(reason), report);
};

// The installation takes the package from there, whatever its entry in the lock file states.
const OTHER_SOURCES = [
  VULNERABLE_ADDRESS,
  "github:owner/tool#1.0.0",
  "owner/tool",
  "git+ssh://git@example.org/tool.git",
  "https://example.org/tool?npm:",
  "\nhttps://example.org/tool.git",
  "git\n+https://example.org/tool.git",
  "file:tool.tgz",
  "tool.TAR",
  "tool.tar.gz",
  "file:folder",
  "./folder",
  ".folder",
];

await test("a dependency that does not come from the registry fails", async (context) => {
  await Promise.all(
    OTHER_SOURCES.map(async (source) => {
      await context.test(source, async () => {
        const project = JSON.stringify({ dependencies: { tool: source } });
        await assertReplaced({ "package.json": project }, source, ROOT);
      });
    }),
  );
});

// The version of a tag stands in no lock file, so npm asks the registry instead of taking the linked folder.
const TAGS = [
  "latest",
  "2-stable",
  "x-legacy",
  "1.stable",
  "1.x.0",
  "12345678901234567890",
  "npm:tool@latest",
];

await test("a tag for a package that the lock file has as a link fails", async (context) => {
  const lockFile = lockFileWith("other", {}, { "node_modules/tool": LINK });
  await Promise.all(
    TAGS.map(async (tag) => {
      await context.test(tag, async () => {
        const files = {
          [LOCK_FILE]: lockFile,
          "package.json": JSON.stringify({ dependencies: { tool: tag } }),
        };
        await assertReplaced(files, tag, ROOT);
      });
    }),
  );
});

const FIELDS = ["dependencies", "devDependencies", "optionalDependencies", "peerDependencies"];

await test("each field of the package.json of the project and of a linked folder is read", async (context) => {
  await Promise.all(
    FIELDS.map(async (field) => {
      await context.test(field, async () => {
        const text = JSON.stringify({ [field]: { tool: VULNERABLE_ADDRESS } });
        await assertReplaced({ "package.json": text }, VULNERABLE_ADDRESS, ROOT);
        await assertReplaced({ [OWN_PACKAGE]: text }, VULNERABLE_ADDRESS, MEMBER);
      });
    }),
  );
});

await test("what an entry of the lock file and the field overrides ask for is read", async () => {
  const dependent = "node_modules/other";
  const asking = { ...entryOf("other"), dependencies: { tool: VULNERABLE_ADDRESS } };
  const lockFile = lockFileWith("tool", {}, { [dependent]: asking });
  await assertReplaced({ [LOCK_FILE]: lockFile }, VULNERABLE_ADDRESS, dependent);

  const honest = { ...entryOf("other"), dependencies: { tool: VERSION } };
  const project = { dependencies: { other: VERSION }, overrides: { tool: VULNERABLE_ADDRESS } };
  const files = {
    [LOCK_FILE]: lockFileWith("tool", {}, { [dependent]: honest }),
    "package.json": JSON.stringify(project),
  };
  await assertReplaced(files, VULNERABLE_ADDRESS, dependent);
});

const FOLDERS = ["my_node_modules/own", "folder/node_modules/own"];

await test("the package.json of a linked folder is read, wherever the folder is", async (context) => {
  const text = JSON.stringify({ dependencies: { tool: VULNERABLE_ADDRESS } });
  await Promise.all(
    FOLDERS.map(async (folder) => {
      await context.test(folder, async () => {
        const link = { link: true, resolved: folder };
        const others = { [folder]: entryOf("own"), "node_modules/own": link };
        const files = {
          [LOCK_FILE]: lockFileWith("tool", {}, others),
          [`${folder}/package.json`]: text,
        };
        await assertReplaced(files, VULNERABLE_ADDRESS, folder);
      });
    }),
  );
  await context.test("an absolute path", async () => {
    const { report, status } = await check({ [OWN_PACKAGE]: text }, async (root) => {
      const link = { link: true, resolved: path.join(root, MEMBER) };
      const lockFile = lockFileWith("tool", {}, { [`node_modules/${MEMBER}`]: link });
      await writeFile(path.join(root, LOCK_FILE), lockFile);
    });
    assert.equal(status, NOT_CHECKED);
    assert.match(report, /tool: it is not what is asked for: .* from member/u);
  });
});

await test("versions, other names, tags and linked folders pass", async () => {
  const dependencies = {
    alias: "npm:@scope/tool@1.0.0",
    file: `file:${MEMBER}`,
    folder: `./${MEMBER}/`,
    range: ">=1.0.0 <2 || ^3.0.0",
    tag: "latest",
    tool: VERSION,
  };
  const others = {
    "node_modules/alias": { name: "@scope/tool", ...entryOf("@scope/tool") },
    "node_modules/file": LINK,
    "node_modules/folder": LINK,
    "node_modules/range": entryOf("range"),
    "node_modules/tag": entryOf("tag"),
  };
  const { report, status } = await check({
    [LOCK_FILE]: lockFileWith("tool", {}, others),
    [OWN_PACKAGE]: JSON.stringify({ dependencies: { missing: VERSION } }),
    "package.json": JSON.stringify({ dependencies, overrides: { tool: "$tool" } }),
  });
  assert.equal(status, SUCCESS, report);
});

// The installation takes another version for them, and refuses it, because the lock file states VERSION.
const OTHER_VERSIONS = ["2.0.0", ">=2.0.0 <3", "^2.1 || ~3.0.0-beta.1"];

await test("a range that excludes the version of the lock file passes", async () => {
  await Promise.all(
    OTHER_VERSIONS.map(async (range) => {
      const project = JSON.stringify({ peerDependencies: { tool: range } });
      const { report, status } = await check({ "package.json": project });
      assert.equal(status, SUCCESS, report);
    }),
  );
});

await test("a project that npm ls cannot judge fails", async (context) => {
  await context.test("it has settings of npm", async () => {
    const { report, status } = await check({ ".npmrc": "omit=dev" });
    assert.equal(status, NOT_CHECKED);
    assert.ok(report.includes("The folder has the file .npmrc."), report);
  });
  await context.test("npm refuses it", async () => {
    const project = { dependencies: { tool: VERSION }, overrides: { tool: VULNERABLE_ADDRESS } };
    const { report, status } = await check({ "package.json": JSON.stringify(project) });
    assert.equal(status, NOT_CHECKED);
    assert.match(report, /npm ls gave no usable answer:[^]*EOVERRIDE/u);
  });
  await context.test("a linked folder has no package.json", async () => {
    const others = {
      "node_modules/own": { link: true, resolved: "node_modules/tool" },
    };
    const { report, status } = await check({ [LOCK_FILE]: lockFileWith("tool", {}, others) });
    assert.equal(status, NOT_CHECKED);
    assert.match(report, /ENOENT/u);
  });
});
