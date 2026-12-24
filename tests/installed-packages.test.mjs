// Tests of scripts/installed-packages.mjs through scripts/audit.mjs, against a fake registry: a lock file is refused when npm installs something else from it than it states, although each of its entries is right.
import {
  ARCHIVE,
  REPAIRED,
  VERSION,
  VULNERABLE,
  addressOf,
  startRegistry,
} from "./audit-registry.mjs";
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import { MEMBER, entryOf, lockFileWith, withCheckout } from "./audit-checkout.mjs";
import { NOT_CHECKED, audit } from "#scripts/audit.mjs";
import { symlink, writeFile } from "node:fs/promises";
import assert from "node:assert/strict";
import path from "node:path";
import { runCaptured } from "#scripts/child-process.mjs";
import { test } from "node:test";

const [LOCK_FILE] = LOCK_FILES;
const VULNERABLE_ADDRESS = addressOf(VULNERABLE, VERSION);
const LINK = { link: true, resolved: MEMBER };
const ROOT = "the root project";
const OWN_PACKAGE = `${MEMBER}/package.json`;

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
 * Checks a project from which npm installs something else for the package tool.
 * @param {Readonly<Record<string, string>>} files - The files that differ.
 * @param {string} cause - What is asked for instead, and who asks.
 */
const assertReplaced = async (files, cause) => {
  const { report, status } = await check(files);
  assert.equal(status, NOT_CHECKED);
  assert.match(report, /^ {2}\S*node_modules\/tool: the lock file has .*, and npm installs /mu);
  assert.ok(report.includes(`, because of ${cause}`), report);
};

/**
 * What asks for a package.
 * @param {string} source - What is asked for.
 * @param {string} dependent - Who asks.
 * @returns {string} The words of the report.
 */
const causeOf = (source, dependent) => `${JSON.stringify(source)} from ${dependent}`;

// The archive holds the package VULNERABLE in the version VERSION. The name of the second one looks like a version.
const ARCHIVES = ["file:tool.tgz", `${VERSION}-a.tgz`];

await test("a dependency on an archive, an address or a folder fails", async (context) => {
  await Promise.all(
    ARCHIVES.map(async (source) => {
      await context.test(source, async () => {
        const project = JSON.stringify({ dependencies: { tool: source } });
        const { report, status } = await check({ "package.json": project }, async (root) => {
          await writeFile(path.join(root, source.replace("file:", "")), ARCHIVE);
        });
        assert.equal(status, NOT_CHECKED);
        assert.ok(report.includes(`, because of ${causeOf(source, ROOT)}`), report);
      });
    }),
  );
  await Promise.all(
    [VULNERABLE_ADDRESS, `./${MEMBER}`].map(async (source) => {
      await context.test(source, async () => {
        const project = JSON.stringify({ dependencies: { tool: source } });
        await assertReplaced({ "package.json": project }, causeOf(source, ROOT));
      });
    }),
  );
});

await test("a dependency on a repository fails", async () => {
  const { report, status } = await check({}, async (root) => {
    const author = "-c user.name=test -c user.email=test@example.org";
    const script = `git ${author} commit --quiet --message test`;
    const commit = await runCaptured("sh", ["-c", script], { directory: root });
    assert.equal(commit.status, SUCCESS, commit.output);
    const project = JSON.stringify({ dependencies: { tool: `git+file://${root}` } });
    await writeFile(path.join(root, "package.json"), project);
  });
  assert.equal(status, NOT_CHECKED);
  assert.match(
    report,
    /node_modules\/tool: .* npm installs .*"git\+file:.* because of "git\+file:/u,
  );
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
        await assertReplaced(files, causeOf(tag, ROOT));
      });
    }),
  );
});

const FIELDS = ["dependencies", "devDependencies", "optionalDependencies"];

await test("each field of the package.json of the project and of a linked folder is read", async (context) => {
  await Promise.all(
    FIELDS.map(async (field) => {
      await context.test(field, async () => {
        const text = JSON.stringify({ [field]: { tool: VULNERABLE_ADDRESS }, name: MEMBER });
        await assertReplaced({ "package.json": text }, causeOf(VULNERABLE_ADDRESS, ROOT));
        await assertReplaced({ [OWN_PACKAGE]: text }, causeOf(VULNERABLE_ADDRESS, MEMBER));
      });
    }),
  );
});

await test("a peer dependency on an address fails", async () => {
  const project = JSON.stringify({ peerDependencies: { tool: VULNERABLE_ADDRESS } });
  await assertReplaced({ "package.json": project }, causeOf(VULNERABLE_ADDRESS, ROOT));
});

await test("what an entry of the lock file and the field overrides ask for is read", async () => {
  const dependent = "node_modules/other";
  const cause = causeOf(VULNERABLE_ADDRESS, dependent);
  const asking = { ...entryOf("other"), dependencies: { tool: VULNERABLE_ADDRESS } };
  await assertReplaced({ [LOCK_FILE]: lockFileWith("tool", {}, { [dependent]: asking }) }, cause);

  const honest = { ...entryOf("other"), dependencies: { tool: VERSION } };
  const project = { dependencies: { other: VERSION }, overrides: { tool: VULNERABLE_ADDRESS } };
  const files = {
    [LOCK_FILE]: lockFileWith("tool", {}, { [dependent]: honest }),
    "package.json": JSON.stringify(project),
  };
  await assertReplaced(files, cause);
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
        await assertReplaced(files, causeOf(VULNERABLE_ADDRESS, folder));
      });
    }),
  );
});

await test("a peer dependency inside the package that asks for it fails", async () => {
  const dependent = "node_modules/other";
  const asking = { ...entryOf("other"), peerDependencies: { tool: VULNERABLE_ADDRESS } };
  const others = { [dependent]: asking, [`${dependent}/node_modules/tool`]: entryOf("tool") };
  const { report, status } = await check({ [LOCK_FILE]: lockFileWith("third", {}, others) });
  assert.equal(status, NOT_CHECKED);
  assert.ok(report.includes(causeOf(VULNERABLE_ADDRESS, dependent)), report);
});

await test("an optional dependency that npm cannot get fails, because it can get it later", async () => {
  const source = "http://127.0.0.1:9/tool.tgz";
  const project = JSON.stringify({ optionalDependencies: { tool: source } });
  const { report, status } = await check({ "package.json": project });
  assert.equal(status, NOT_CHECKED);
  assert.ok(report.includes(`  npm installs without ${causeOf(source, ROOT)}`), report);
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
        const { report, status } = await check(files);
        assert.equal(status, NOT_CHECKED);
        for (const reason of reasons) {
          assert.ok(report.includes(reason), report);
        }
      });
    }),
  );
});

// The package eslint-plugin-jsdoc is such a case in this repository: it asks for any TypeScript, and a package below it for an older one. npm keeps the one that the project asks for.
await test("a package that asks for another version of its peer passes, as npm installs it", async (context) => {
  await Promise.all(
    [REPAIRED, `npm:tool@${REPAIRED}`].map(async (source) => {
      await context.test(source, async () => {
        const outer = { dependencies: { inner: VERSION }, peerDependencies: { tool: "*" } };
        const inner = { ...entryOf("inner"), peerDependencies: { tool: source } };
        const others = {
          "node_modules/other": { ...entryOf("other"), ...outer },
          "node_modules/other/node_modules/inner": inner,
        };
        const { report, status } = await check({ [LOCK_FILE]: lockFileWith("tool", {}, others) });
        assert.equal(status, SUCCESS, report);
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
  const { report, status } = await check({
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
    const { report, status } = await check({ ".npmrc": "omit=dev" });
    assert.equal(status, NOT_CHECKED);
    assert.ok(report.includes("The folder has the file .npmrc."), report);
  });
  await context.test("it has settings of npm behind a link that leads nowhere", async () => {
    const { report, status } = await check({}, async (root) => {
      await symlink("nowhere", path.join(root, ".npmrc"));
    });
    assert.equal(status, NOT_CHECKED);
    assert.ok(report.includes("The folder has the file .npmrc."), report);
  });
  await context.test("npm refuses it", async () => {
    const project = { dependencies: { tool: VERSION }, overrides: { tool: VULNERABLE_ADDRESS } };
    const { report, status } = await check({ "package.json": JSON.stringify(project) });
    assert.equal(status, NOT_CHECKED);
    assert.match(report, /Override for tool@1\.0\.0 conflicts with direct dependency/u);
  });
});
