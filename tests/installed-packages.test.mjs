// Tests of scripts/installed-packages.mjs through scripts/audit.mjs, against a fake registry: a lock file is refused when npm installs something else from it than it states, although each of its entries is right.
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import { MEMBER, checkProject, entryOf, lockFileWith, withCheckout } from "./audit-checkout.mjs";
import { NOT_CHECKED, audit } from "#scripts/audit.mjs";
import { VERSION, VULNERABLE, addressOf, startRegistry } from "./audit-registry.mjs";
import assert from "node:assert/strict";
import path from "node:path";
import { symlink } from "node:fs/promises";
import { test } from "node:test";

const [LOCK_FILE] = LOCK_FILES;
const VULNERABLE_ADDRESS = addressOf(VULNERABLE, VERSION);
const LINK = { link: true, resolved: MEMBER };
const ROOT = "the root project";
const OWN_PACKAGE = `${MEMBER}/package.json`;

/**
 * Checks a project from which npm installs something else for the package tool.
 * @param {Readonly<Record<string, string>>} files - The files that differ.
 * @param {string} cause - What is asked for instead.
 */
const assertReplaced = async (files, cause) => {
  const { report, status } = await checkProject(files);
  assert.equal(status, NOT_CHECKED);
  assert.match(report, /^ {2}\S*node_modules\/tool: the lock file has .*, and npm installs /mu);
  assert.ok(report.includes(`, because of ${cause}`), report);
};

/**
 * What the report says when our project itself asks for a package.
 * @param {string} source - What it asks for.
 * @returns {string} The words.
 */
const causeOf = (source) => `"${source}" from ${ROOT}`;

/**
 * Checks a project whose package tool npm would fetch from outside of the registry.
 * @param {Readonly<Record<string, string>>} files - The files that differ.
 * @param {string} place - Who asks for it.
 * @param {string} [kind] - What npm calls such a source.
 */
const assertNotFetched = async (files, place, kind = "remote") => {
  const { report, status } = await checkProject(files);
  assert.equal(status, NOT_CHECKED);
  const reason = `Fetching packages of type "${kind}" have been disabled tool@`;
  assert.ok(report.includes(`npm cannot get what ${place} asks for.`), report);
  assert.ok(report.includes(reason), report);
};

const COMMIT = "0123456789abcdef0123456789abcdef01234567";
// The name of the first archive looks like a version. For a repository with a commit npm runs the installation scripts in it.
const SOURCES = {
  [VULNERABLE_ADDRESS]: "remote",
  [`${VERSION}-a.tgz`]: "file",
  "file:tool.tgz": "file",
  "git+file:///repository": "git",
  [`github:example/tool#${COMMIT}`]: "git",
};

await test("a dependency on an archive, an address or a repository fails, and is not fetched", async (context) => {
  await Promise.all(
    Object.entries(SOURCES).map(async ([source, kind]) => {
      await context.test(source, async () => {
        const project = JSON.stringify({ dependencies: { tool: source } });
        await assertNotFetched({ "package.json": project }, ROOT, kind);
      });
    }),
  );
});

await test("a dependency on a folder fails, when the lock file has a package of the registry", async () => {
  const project = JSON.stringify({ dependencies: { tool: `./${MEMBER}` } });
  await assertReplaced({ "package.json": project }, causeOf(`./${MEMBER}`));
});

// The version of a tag stands in no lock file, so npm asks the registry instead of taking the linked folder.
const TAGS = ["latest", "npm:tool@latest"];

await test("a tag for a package that the lock file has as a link fails", async (context) => {
  const lockFile = lockFileWith("other", {}, { "node_modules/tool": LINK });
  await Promise.all(
    TAGS.map(async (tag) => {
      await context.test(tag, async () => {
        const files = {
          [LOCK_FILE]: lockFile,
          "package.json": JSON.stringify({ dependencies: { tool: tag } }),
        };
        await assertReplaced(files, causeOf(tag));
      });
    }),
  );
});

const FIELDS = ["dependencies", "devDependencies", "optionalDependencies", "peerDependencies"];

await test("each field of the package.json of the project and of a linked folder is read", async (context) => {
  await Promise.all(
    FIELDS.map(async (field) => {
      await context.test(field, async () => {
        const text = JSON.stringify({ [field]: { tool: VULNERABLE_ADDRESS }, name: MEMBER });
        await assertNotFetched({ "package.json": text }, ROOT);
        await assertNotFetched({ [OWN_PACKAGE]: text }, MEMBER);
      });
    }),
  );
});

await test("what an entry of the lock file and the field overrides ask for is read", async () => {
  const dependent = "node_modules/other";
  const asking = { ...entryOf("other"), dependencies: { tool: VULNERABLE_ADDRESS } };
  const lockFile = lockFileWith("tool", {}, { [dependent]: asking });
  await assertNotFetched({ [LOCK_FILE]: lockFile }, dependent);

  const honest = { ...asking, dependencies: { tool: VERSION } };
  const project = { dependencies: { other: VERSION }, overrides: { tool: VULNERABLE_ADDRESS } };
  const text = lockFileWith("tool", {}, { [dependent]: honest });
  await assertNotFetched({ [LOCK_FILE]: text, "package.json": JSON.stringify(project) }, dependent);
});

const FOLDERS = ["my_node_modules/own", "folder/node_modules/own", "folder/own"];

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
        await assertNotFetched(files, folder);
      });
    }),
  );
});

await test("an optional dependency that npm cannot get fails, because it can get it later", async () => {
  const project = { devDependencies: { tool: VERSION }, optionalDependencies: { other: "^9.0.0" } };
  const { report, status } = await checkProject({ "package.json": JSON.stringify(project) });
  assert.equal(status, NOT_CHECKED);
  assert.ok(report.includes(`npm cannot get what ${ROOT} asks for.`), report);
  assert.ok(report.includes("No matching version found for other@^9.0.0."), report);
});

await test("a lock file that npm would write in another way fails", async (context) => {
  /**
   * The files that differ, and what the report says.
   * @type {Readonly<Record<string, readonly [Readonly<Record<string, string>>, ...string[]]>>}
   */
  const lines = {
    "a package that nobody asks for": [
      { [LOCK_FILE]: lockFileWith("tool"), "package.json": "{}" },
      "node_modules/tool: the lock file has {",
      "and npm installs nothing",
    ],
    "a package that the lock file does not have": [
      { "package.json": JSON.stringify({ dependencies: { other: VERSION, tool: VERSION } }) },
      "node_modules/other: the lock file has nothing, and npm installs {",
    ],
    "a separator of Windows": [
      { [LOCK_FILE]: lockFileWith("tool", {}, { "node_modules\\other": entryOf("other") }) },
      String.raw`node_modules\other: the lock file has a folder, and npm installs nothing`,
      "node_modules/other: the lock file has nothing, and npm installs {",
    ],
  };
  await Promise.all(
    Object.entries(lines).map(async ([name, [files, ...reasons]]) => {
      await context.test(name, async () => {
        const { report, status } = await checkProject(files);
        assert.equal(status, NOT_CHECKED);
        for (const reason of reasons) {
          assert.ok(report.includes(reason), report);
        }
      });
    }),
  );
});

await test("versions, other names, tags, ranges and linked folders pass", async () => {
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
  const { report, status } = await checkProject({
    [LOCK_FILE]: lockFileWith("tool", {}, others),
    "package.json": JSON.stringify({
      dependencies,
      overrides: { tool: "$tool" },
      workspaces: [MEMBER],
    }),
  });
  assert.equal(status, SUCCESS, report);
});

await test("a project behind a link passes, although npm names its folder in another way", async () => {
  using registry = await startRegistry("high");
  await withCheckout({ [`project/${LOCK_FILE}`]: lockFileWith("tool") }, async (root) => {
    const link = path.join(root, "link");
    await symlink(root, link);
    const { lines, status } = await audit(link, registry.address);
    assert.equal(status, SUCCESS, lines.join("\n"));
  });
});

await test("a project that npm cannot judge fails", async (context) => {
  await context.test("it has settings of npm", async () => {
    const { report, status } = await checkProject({ ".npmrc": "omit=dev" });
    assert.equal(status, NOT_CHECKED);
    assert.ok(report.includes("The folder has the file .npmrc."), report);
  });
  await context.test("it has settings of npm behind a link that leads nowhere", async () => {
    const { report, status } = await checkProject({}, async (root) => {
      await symlink("nowhere", path.join(root, ".npmrc"));
    });
    assert.equal(status, NOT_CHECKED);
    assert.ok(report.includes("The folder has the file .npmrc."), report);
  });
  await context.test("npm refuses it", async () => {
    const project = { dependencies: { tool: VERSION }, overrides: { tool: VULNERABLE_ADDRESS } };
    const { report, status } = await checkProject({ "package.json": JSON.stringify(project) });
    assert.equal(status, NOT_CHECKED);
    assert.match(
      report,
      /npm cannot work out what it installs: Override for tool@1\.0\.0 conflicts with direct dependency/u,
    );
  });
});
