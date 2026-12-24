// Tests of scripts/lock-files.mjs through scripts/audit.mjs, against a fake registry: a lock file whose entries do not state what is installed is not taken for one without a vulnerability.
import {
  CONTAINERS,
  LATEST,
  REPAIRED,
  VERSION,
  VULNERABLE,
  addressOf,
  digestOf,
  startRegistry,
} from "./audit-registry.mjs";
import { FOUND, NOT_CHECKED, audit } from "#scripts/audit.mjs";
import { LOCK_FILES, SUCCESS } from "#scripts/settings.mjs";
import { lockFileWith, withCheckout } from "./audit-checkout.mjs";
import assert from "node:assert/strict";
import { runCaptured } from "#scripts/child-process.mjs";
import { startServer } from "./fake-server.mjs";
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

const UNUSED_REGISTRY = "http://127.0.0.1/";

/**
 * Makes Git track an empty file that is not on the disk, where another spelling of its path can stand for the same file.
 * @param {string} root - The checkout.
 * @param {string} file - The path of the file.
 */
const track = async (root, file) => {
  const script = `git update-index --add --cacheinfo "100644,$(git hash-object -w --stdin < /dev/null),${file}"`;
  const { output, status } = await runCaptured("sh", ["-c", script], { directory: root });
  assert.equal(status, SUCCESS, output);
};

const NOT_KNOWN = "the registry answers 404 for this name and version";
const TOOL_ADDRESS = `the registry has it at ${addressOf("tool", VERSION)}`;
const CONTAINER = "it brings other packages with it";
const OTHER_LETTERS = VULNERABLE.toUpperCase();
const HIDDEN_NAME = `./${VULNERABLE}`;
const HIDDEN_VERSION = `${VERSION}.tgz?ignored=`;
const UNJUDGED_LOCK_FILES = {
  "a digest of another package": changed(
    `the registry states the digest ${digestOf("tool", VERSION)}`,
    "tool",
    { integrity: digestOf(VULNERABLE, VERSION) },
  ),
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
  "no digest": changed("the registry states the digest", "tool", { integrity: MISSING }),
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
  const integrity = digestOf(VULNERABLE, VERSION);
  const changes = { integrity, name: VULNERABLE, resolved: VULNERABLE_ADDRESS };
  await withCheckout({ [LOCK_FILE]: lockFileWith("tool", changes) }, async (root) => {
    const { status } = await audit(root, registry.address);
    assert.equal(status, FOUND);
  });
});

// A computer that ignores the case of letters reads each of these files as another one.
const LONG_S = "\u{17F}";
const KELVIN = "\u{212A}";
const OTHER_SPELLINGS = [
  "folder/NPM-SHRINKWRAP.JSON",
  `npm-${LONG_S}hrinkwrap.json`,
  `folder/pac${KELVIN}age.json`,
  ".NPMRC",
];

await test("a name that a computer can take for a file of npm fails", async (context) => {
  await Promise.all(
    OTHER_SPELLINGS.map(async (name) => {
      await context.test(name, async () => {
        await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
          await track(root, name);
          await assert.rejects(audit(root, UNUSED_REGISTRY), (error) => {
            assert.ok(String(error).endsWith(`takes these paths for others: ${name}`));
            return true;
          });
        });
      });
    }),
  );
});

await test("two paths that differ only in the case of letters fail", async () => {
  await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
    await track(root, "folder/first");
    await track(root, "Folder/second");
    await assert.rejects(audit(root, UNUSED_REGISTRY), /for others: Folder, folder$/u);
  });
});

const LINK = { link: true, resolved: `node_modules/${VULNERABLE}` };

await test("a link does not hide the package that it leads to", async () => {
  using registry = await startRegistry("high");
  const files = {
    [LOCK_FILE]: lockFileWith(VULNERABLE, {}, { "node_modules/other": LINK }),
    [`node_modules/${VULNERABLE}/package.json`]: "{}",
  };
  await withCheckout(files, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, FOUND, lines.join("\n"));
  });
});

await test("a folder of our own is not taken for the package of the registry with its name", async () => {
  using registry = await startRegistry("high");
  const others = {
    [VULNERABLE]: { version: VERSION },
    [`node_modules/${VULNERABLE}`]: { link: true, resolved: VULNERABLE },
  };
  const files = {
    [LOCK_FILE]: lockFileWith("tool", {}, others),
    [`${VULNERABLE}/package.json`]: "{}",
  };
  await withCheckout(files, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, SUCCESS, lines.join("\n"));
  });
});

// About a missing package.json of a linked folder npm says nothing, and about one that it cannot read neither.
const BROKEN_FOLDERS = {
  "folder/node_modules/own": "ENOENT",
  own: "SyntaxError",
};

await test("a linked folder without a usable package.json fails", async (context) => {
  using registry = await startRegistry("high");
  await Promise.all(
    Object.entries(BROKEN_FOLDERS).map(async ([folder, reason]) => {
      await context.test(reason, async () => {
        const link = { link: true, resolved: folder };
        const others = { [folder]: { version: VERSION }, "node_modules/own": link };
        const files = {
          [LOCK_FILE]: lockFileWith("tool", {}, others),
          "own/package.json": "{",
        };
        await withCheckout(files, async (root) => {
          const { lines, status } = await audit(root, registry.address);
          assert.equal(status, NOT_CHECKED, lines.join("\n"));
          assert.ok(lines.join("\n").includes(reason), lines.join("\n"));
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
const NOTHING = /** @type {unknown} */ (JSON.parse("null"));
const UNUSABLE = {
  "a refusal": { body: {}, status: 403 },
  "a text that is no JSON": { body: "<html>", status: 200 },
  "an answer without the files": { body: { name: "tool" }, status: 200 },
  "an error of the registry": { body: {}, status: 503 },
  "no content": { body: NOTHING, status: 200 },
  "no question in time": { body: {}, status: 408 },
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

await test("an answer that the version is none says that npm audit cannot judge it", async () => {
  const { address, close } = await startServer(() => ({ body: {}, status: 405 }));
  try {
    await withCheckout({ [LOCK_FILE]: lockFileWith("tool") }, async (root) => {
      const { lines, status } = await audit(root, `${address}/`);
      assert.equal(status, NOT_CHECKED);
      assert.ok(lines.join("\n").includes("the registry answers 405"), lines.join("\n"));
    });
  } finally {
    close();
  }
});

await test("the registry is asked once about a package that two lock files have", async () => {
  using registry = await startRegistry("high");
  const files = { [LOCK_FILE]: lockFileWith("tool"), [`other/${LOCK_FILE}`]: lockFileWith("tool") };
  await withCheckout(files, async (root) => {
    const { lines, status } = await audit(root, registry.address);
    assert.equal(status, SUCCESS, lines.join("\n"));
  });
  // The program npm asks other questions by itself.
  const calls = registry.calls.filter((call) => call.includes("/tool"));
  assert.deepEqual(calls, [`GET /tool/${VERSION}`]);
});
